package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

type capturedEvent struct {
	name string
	data any
}

// makeTestRoot membuat folder uji di dalam folder proyek (bukan %TEMP%,
// karena C:\Users dilindungi guard) beserta beberapa file bersarang.
func makeTestRoot(t *testing.T, files int) string {
	t.Helper()

	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}

	base := filepath.Join(wd, "testdata")
	if err := os.MkdirAll(base, 0o755); err != nil {
		t.Fatalf("MkdirAll testdata: %v", err)
	}

	root, err := os.MkdirTemp(base, "appservice-")
	if err != nil {
		t.Fatalf("MkdirTemp: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })

	for i := 0; i < files; i++ {
		dir := filepath.Join(root, "folder", fmt.Sprintf("%02d", i%10))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("MkdirAll: %v", err)
		}
		name := filepath.Join(dir, fmt.Sprintf("file-%03d.bin", i))
		data := make([]byte, 1024*(i%7+1))
		if err := os.WriteFile(name, data, 0o644); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}
	}

	return root
}

func TestAppServiceScanTestMode(t *testing.T) {
	root := makeTestRoot(t, 300)

	svc := NewAppService(root)

	var mu sync.Mutex
	var events []capturedEvent
	done := make(chan ScanDoneEvent, 1)

	svc.emit = func(name string, data any) {
		mu.Lock()
		events = append(events, capturedEvent{name: name, data: data})
		mu.Unlock()

		if name == "scan:done" {
			if d, ok := data.(ScanDoneEvent); ok {
				select {
				case done <- d:
				default:
				}
			}
		}
	}

	start := time.Now()
	if err := svc.StartScan(StartScanOptions{Drive: "C", TopNCount: 50}); err != nil {
		t.Fatalf("StartScan: %v", err)
	}

	var result ScanDoneEvent
	select {
	case result = <-done:
	case <-time.After(15 * time.Second):
		t.Fatal("timeout menunggu scan:done")
	}
	elapsed := time.Since(start)

	if result.Cancelled {
		t.Fatalf("scan dibatalkan tanpa diminta: %+v", result)
	}
	if result.Error != "" {
		t.Fatalf("scan error: %s", result.Error)
	}
	if result.ItemCount == 0 {
		t.Fatal("tidak ada item hasil scan")
	}

	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	t.Logf("scan %d file dalam %v; HeapAlloc=%.1f MB, TotalAlloc=%.1f MB",
		300, elapsed, float64(ms.HeapAlloc)/(1024*1024), float64(ms.TotalAlloc)/(1024*1024))

	mu.Lock()
	defer mu.Unlock()

	itemEvents := 0
	progressEvents := 0
	for _, e := range events {
		switch e.name {
		case "scan:items":
			itemEvents++
		case "scan:progress":
			progressEvents++
		}
	}

	// Throttle: progres maksimal ~10/detik (+ toleransi ticker).
	maxProgress := int(elapsed/time.Millisecond/100) + 2
	if progressEvents > maxProgress {
		t.Errorf("progres tidak di-throttle: %d event dalam %v", progressEvents, elapsed)
	}

	// Batch: 300 file tidak boleh menghasilkan 15 event (batch lama = 20 file/event).
	if itemEvents > 3 {
		t.Errorf("event item tidak di-batch: %d event untuk 300 file", itemEvents)
	}

	// Semua path hasil scan harus berada di bawah test-root.
	results := svc.GetResults(GetResultsOptions{Limit: 1000})
	if len(results) == 0 {
		t.Fatal("GetResults kosong")
	}
	if len(results) > 50 {
		t.Errorf("currentResults melebihi TopNCount: %d > 50", len(results))
	}
	lowerRoot := strings.ToLower(root)
	for _, item := range results {
		if !strings.HasPrefix(strings.ToLower(item.Path), lowerRoot) {
			t.Errorf("path di luar test-root: %s", item.Path)
		}
	}

	// Sort by size harus menurun.
	for i := 1; i < len(results); i++ {
		if results[i-1].SizeBytes < results[i].SizeBytes {
			t.Errorf("hasil tidak terurut menurun pada index %d", i)
			break
		}
	}

	// Limit harus dihormati.
	if limited := svc.GetResults(GetResultsOptions{Limit: 5}); len(limited) > 5 {
		t.Errorf("Limit tidak dihormati: %d > 5", len(limited))
	}

	// ID tak dikenal tidak boleh membuka apa pun.
	if err := svc.OpenInExplorer("id-yang-tidak-ada"); err == nil {
		t.Error("OpenInExplorer harus error untuk ID tak dikenal")
	}
}

func TestAppServiceCancelWithoutScan(t *testing.T) {
	svc := NewAppService("")
	if err := svc.CancelScan(); err == nil {
		t.Error("CancelScan tanpa scan harus mengembalikan error")
	}
}
