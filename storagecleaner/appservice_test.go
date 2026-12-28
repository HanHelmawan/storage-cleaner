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

// runScanAndWait menjalankan scan dan menunggu scan:done.
func runScanAndWait(t *testing.T, svc *AppService, opts StartScanOptions) ScanDoneEvent {
	t.Helper()
	done := make(chan ScanDoneEvent, 1)
	svc.emit = func(name string, data any) {
		if name == "scan:done" {
			if d, ok := data.(ScanDoneEvent); ok {
				select {
				case done <- d:
				default:
				}
			}
		}
	}
	if err := svc.StartScan(opts); err != nil {
		t.Fatalf("StartScan: %v", err)
	}
	select {
	case result := <-done:
		return result
	case <-time.After(15 * time.Second):
		t.Fatal("timeout menunggu scan:done")
		return ScanDoneEvent{}
	}
}

func TestAppServiceGetResultsSortAndFilter(t *testing.T) {
	root := makeTestRoot(t, 60)
	svc := NewAppService(root)

	result := runScanAndWait(t, svc, StartScanOptions{
		Drive:      "C",
		PhaseDeep:  true,
		TopNCount:  100,
		MinFileSize: 1,
	})
	if result.Error != "" {
		t.Fatalf("scan error: %s", result.Error)
	}

	// Sort by name harus menaik (case-insensitive).
	byName := svc.GetResults(GetResultsOptions{SortBy: "name", Limit: 100})
	for i := 1; i < len(byName); i++ {
		if strings.ToLower(byName[i-1].Name) > strings.ToLower(byName[i].Name) {
			t.Errorf("sort by name tidak menaik pada index %d", i)
			break
		}
	}

	// Sort by date harus menurun.
	byDate := svc.GetResults(GetResultsOptions{SortBy: "date", Limit: 100})
	for i := 1; i < len(byDate); i++ {
		if byDate[i-1].LastModUnix < byDate[i].LastModUnix {
			t.Errorf("sort by date tidak menurun pada index %d", i)
			break
		}
	}

	// Filter by category: hanya item dengan kategori itu.
	all := svc.GetResults(GetResultsOptions{Limit: 100})
	if len(all) == 0 {
		t.Fatal("tidak ada hasil")
	}
	cat := all[0].Category
	filtered := svc.GetResults(GetResultsOptions{Category: cat, Limit: 100})
	for _, item := range filtered {
		if item.Category != cat {
			t.Errorf("filter category gagal: %s != %s", item.Category, cat)
		}
	}

	// Filter by risk: hanya item dengan risk itu.
	risk := string(all[0].Risk)
	byRisk := svc.GetResults(GetResultsOptions{Risk: risk, Limit: 100})
	for _, item := range byRisk {
		if string(item.Risk) != risk {
			t.Errorf("filter risk gagal: %s != %s", item.Risk, risk)
		}
	}

	// Offset pagination: halaman 2 tidak boleh sama dengan halaman 1.
	page1 := svc.GetResults(GetResultsOptions{Limit: 5, Offset: 0})
	page2 := svc.GetResults(GetResultsOptions{Limit: 5, Offset: 5})
	if len(page1) > 0 && len(page2) > 0 && page1[0].ID == page2[0].ID {
		t.Error("offset pagination tidak bekerja: halaman 1 dan 2 sama")
	}

	// Offset melebihi jumlah hasil harus mengembalikan slice kosong.
	empty := svc.GetResults(GetResultsOptions{Limit: 10, Offset: 999999})
	if len(empty) != 0 {
		t.Errorf("offset di luar batas harus kosong, dapat %d", len(empty))
	}
}

func TestAppServiceItemIDIsOpaque(t *testing.T) {
	root := makeTestRoot(t, 20)
	svc := NewAppService(root)

	result := runScanAndWait(t, svc, StartScanOptions{
		Drive:      "C",
		PhaseDeep:  true,
		TopNCount:  50,
		MinFileSize: 1,
	})
	if result.Error != "" {
		t.Fatalf("scan error: %s", result.Error)
	}

	results := svc.GetResults(GetResultsOptions{Limit: 100})
	if len(results) == 0 {
		t.Fatal("tidak ada hasil")
	}
	for _, item := range results {
		// ID tidak boleh mengandung path mentah (aturan #2).
		if strings.Contains(item.ID, "\\") || strings.Contains(item.ID, ":") {
			t.Errorf("ID membocorkan path: %q", item.ID)
		}
		if len(item.ID) != 16 {
			t.Errorf("ID harus 16 hex char, dapat %q (len %d)", item.ID, len(item.ID))
		}
	}
}

func TestAppServiceQuickPhaseOnly(t *testing.T) {
	root := makeTestRoot(t, 10)
	tempDir := filepath.Join(root, "Temp")
	if err := os.MkdirAll(tempDir, 0o755); err != nil {
		t.Fatalf("MkdirAll Temp: %v", err)
	}
	var wantBytes int64
	for i := 0; i < 15; i++ {
		data := make([]byte, 512*(i+1))
		wantBytes += int64(len(data))
		if err := os.WriteFile(filepath.Join(tempDir, fmt.Sprintf("t-%02d.tmp", i)), data, 0o644); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}
	}

	svc := NewAppService(root)
	result := runScanAndWait(t, svc, StartScanOptions{
		Drive:      "C",
		PhaseQuick: true,
		PhaseDeep:  false,
		TopNCount:  5,
	})
	if result.Error != "" {
		t.Fatalf("quick phase error: %s", result.Error)
	}
	if result.Cancelled {
		t.Fatal("quick phase dibatalkan tanpa diminta")
	}
	if result.TotalSize != wantBytes {
		t.Errorf("quick phase TotalSize = %d, want %d", result.TotalSize, wantBytes)
	}
	items := svc.GetResults(GetResultsOptions{Limit: 100})
	if len(items) == 0 {
		t.Fatal("quick phase seharusnya menemukan file di test-root/Temp")
	}
	if len(items) > 10 { // pruneResults menahan di <= 2*TopNCount
		t.Errorf("quick phase tidak membatasi hasil: %d", len(items))
	}
	for _, it := range items {
		if it.Kind != "file" {
			t.Errorf("expected Kind=file, got %q", it.Kind)
		}
		if it.Category != "cache" {
			t.Errorf("expected Category=cache for Temp file %s, got %q", it.Path, it.Category)
		}
	}
}

func TestAppServiceHiddenDetection(t *testing.T) {
	root := makeTestRoot(t, 5)
	hiddenPath := filepath.Join(root, ".secret-file")
	if err := os.WriteFile(hiddenPath, make([]byte, 2048), 0o644); err != nil {
		t.Fatalf("WriteFile hidden: %v", err)
	}

	svc := NewAppService(root)
	result := runScanAndWait(t, svc, StartScanOptions{
		Drive:       "C",
		PhaseQuick:  false,
		PhaseDeep:   true,
		TopNCount:   50,
		MinFileSize: 1,
	})
	if result.Error != "" {
		t.Fatalf("scan error: %s", result.Error)
	}

	foundHidden := false
	for _, it := range svc.GetResults(GetResultsOptions{Limit: 100}) {
		if it.Name == ".secret-file" {
			foundHidden = true
			if !it.Hidden {
				t.Errorf("file %s seharusnya terdeteksi Hidden=true", it.Name)
			}
		} else if it.Hidden {
			t.Errorf("file biasa %s seharusnya Hidden=false", it.Name)
		}
	}
	if !foundHidden {
		t.Error("file tersembunyi .secret-file tidak ditemukan di hasil scan")
	}
}

func TestAppServicePreviewAndRunCleanTestMode(t *testing.T) {
	root := makeTestRoot(t, 6)
	svc := NewAppService(root)

	result := runScanAndWait(t, svc, StartScanOptions{
		Drive:       "C",
		PhaseQuick:  false,
		PhaseDeep:   true,
		TopNCount:   20,
		MinFileSize: 1,
	})
	if result.Error != "" {
		t.Fatalf("scan error: %s", result.Error)
	}

	items := svc.GetResults(GetResultsOptions{Limit: 10})
	if len(items) < 2 {
		t.Fatalf("butuh minimal 2 item hasil scan, dapat %d", len(items))
	}
	ids := []string{items[0].ID, items[1].ID}
	paths := []string{items[0].Path, items[1].Path}

	// Preview tidak mengubah file.
	preview := svc.PreviewClean(ids, "permanent")
	if !preview.Simulated {
		t.Error("PreviewClean harus Simulated=true")
	}
	if preview.Deleted != len(ids) {
		t.Errorf("preview Deleted = %d, want %d", preview.Deleted, len(ids))
	}
	for _, p := range paths {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("preview menghapus file %s: %v", p, err)
		}
	}

	// Run simulasi tidak mengubah file dan mengirim event progress/done.
	var mu sync.Mutex
	var events []string
	svc.emit = func(name string, data any) {
		mu.Lock()
		events = append(events, name)
		mu.Unlock()
	}

	sim := svc.RunClean(append(ids, "id-tak-dikenal"), "permanent", true)
	if !sim.Simulated {
		t.Error("RunClean simulate harus Simulated=true")
	}
	if sim.Skipped != 1 {
		t.Errorf("ID tak dikenal harus Skipped=1, dapat %d", sim.Skipped)
	}
	for _, p := range paths {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("simulasi menghapus file %s: %v", p, err)
		}
	}

	// Run nyata (permanen) di test-root menghapus file.
	real := svc.RunClean(ids, "permanent", false)
	if real.Simulated {
		t.Error("RunClean nyata tidak boleh Simulated")
	}
	if real.Deleted != len(ids) {
		t.Errorf("Deleted = %d, want %d (%+v)", real.Deleted, len(ids), real)
	}
	for _, p := range paths {
		if _, err := os.Stat(p); err == nil {
			t.Errorf("file %s masih ada setelah RunClean", p)
		}
	}

	// Log harus berada di dalam test-root.
	logPath := filepath.Join(root, "AppData", "Local", "StorageCleanerPro", "cleaner.log")
	if data, err := os.ReadFile(logPath); err != nil {
		t.Errorf("log pembersihan tidak tertulis: %v", err)
	} else if !strings.Contains(string(data), "mode=permanent") {
		t.Errorf("isi log tidak sesuai: %s", data)
	}

	mu.Lock()
	defer mu.Unlock()
	hasProgress, hasDone := false, false
	for _, e := range events {
		if e == "clean:progress" {
			hasProgress = true
		}
		if e == "clean:done" {
			hasDone = true
		}
	}
	if !hasProgress || !hasDone {
		t.Errorf("event clean tidak lengkap: progress=%v done=%v", hasProgress, hasDone)
	}
}

func TestAppServiceCancelActiveScan(t *testing.T) {
	root := makeTestRoot(t, 200)
	svc := NewAppService(root)

	done := make(chan ScanDoneEvent, 1)
	svc.emit = func(name string, data any) {
		if name == "scan:done" {
			if d, ok := data.(ScanDoneEvent); ok {
				select {
				case done <- d:
				default:
				}
			}
		}
	}

	if err := svc.StartScan(StartScanOptions{
		Drive:       "C",
		PhaseQuick:  false,
		PhaseDeep:   true,
		TopNCount:   200,
		MinFileSize: 1,
	}); err != nil {
		t.Fatalf("StartScan: %v", err)
	}

	// Batalkan segera; jika scan belum selesai, error harus nil dan merespons < 1s.
	_ = svc.CancelScan()
	cancelStart := time.Now()
	select {
	case ev := <-done:
		if elapsed := time.Since(cancelStart); elapsed >= time.Second {
			t.Errorf("respons pembatalan terlalu lambat: %v", elapsed)
		}
		if ev.Error != "" {
			t.Errorf("scan setelah cancel tidak boleh error: %s", ev.Error)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timeout menunggu scan:done setelah CancelScan")
	}

	// Setelah berhenti, CancelScan lagi harus mengembalikan error.
	if err := svc.CancelScan(); err == nil {
		t.Error("CancelScan setelah scan selesai harus error")
	}
}
