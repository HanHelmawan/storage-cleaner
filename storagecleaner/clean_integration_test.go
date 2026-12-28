package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// TestM3IntegrationLockedFileInTestRoot menguji alur lengkap mode --test-root:
// scan fase cepat menemukan file di folder Temp virtual, satu file dikunci,
// lalu RunClean berdasarkan ID tetap menghapus file lain dan melaporkan 1 dilewati.
// Semua operasi hanya terjadi di dalam testdata/ (tidak menyentuh data nyata).
func TestM3IntegrationLockedFileInTestRoot(t *testing.T) {
	root := makeTestRoot(t, 0)
	tempDir := filepath.Join(root, "Temp")
	if err := os.MkdirAll(tempDir, 0o755); err != nil {
		t.Fatalf("MkdirAll Temp: %v", err)
	}
	names := []string{"a.tmp", "locked.tmp", "c.tmp"}
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(tempDir, n), []byte("data-"+n), 0o644); err != nil {
			t.Fatalf("WriteFile %s: %v", n, err)
		}
	}
	lockedPath := filepath.Join(tempDir, "locked.tmp")

	svc := NewAppService(root)
	res := runScanAndWait(t, svc, StartScanOptions{
		Drive:      "C",
		PhaseQuick: true,
		PhaseDeep:  false,
		TopNCount:  50,
	})
	if res.Error != "" {
		t.Fatalf("scan error: %s", res.Error)
	}

	var ids []string
	for _, it := range svc.GetResults(GetResultsOptions{Limit: 100}) {
		if strings.EqualFold(filepath.Dir(it.Path), tempDir) {
			ids = append(ids, it.ID)
		}
	}
	if len(ids) != len(names) {
		t.Fatalf("item Temp ditemukan %d, want %d", len(ids), len(names))
	}

	// Kunci satu file tanpa FILE_SHARE_DELETE.
	locked, err := windows.CreateFile(
		windows.StringToUTF16Ptr(lockedPath),
		windows.GENERIC_READ,
		0,
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_ATTRIBUTE_NORMAL,
		0,
	)
	if err != nil {
		t.Fatalf("lock file: %v", err)
	}
	defer windows.CloseHandle(locked)

	// ID tak dikenal ditolak dan tidak dihitung berhasil.
	report := svc.RunClean(append(ids, "id-tidak-dikenal"), "permanent", false)

	if report.Simulated {
		t.Error("RunClean nyata tidak boleh ditandai simulasi")
	}
	if report.Deleted != 2 {
		t.Errorf("Deleted = %d, want 2 (%+v)", report.Deleted, report)
	}
	if report.Skipped != 2 {
		t.Errorf("Skipped = %d, want 2 (1 terkunci + 1 ID tak dikenal) (%+v)", report.Skipped, report)
	}
	if report.Failed != 0 {
		t.Errorf("Failed = %d, want 0 (%+v)", report.Failed, report)
	}
	if _, err := os.Stat(lockedPath); err != nil {
		t.Errorf("file terkunci tidak boleh terhapus: %v", err)
	}
	for _, n := range []string{"a.tmp", "c.tmp"} {
		if _, err := os.Stat(filepath.Join(tempDir, n)); err == nil {
			t.Errorf("file %s harus terhapus", n)
		}
	}

	// Log aksi berada di dalam test-root dan mencatat file terkunci.
	logPath := filepath.Join(root, "AppData", "Local", "StorageCleanerPro", "cleaner.log")
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("baca cleaner.log: %v", err)
	}
	if !strings.Contains(string(data), "locked.tmp") || !strings.Contains(string(data), "skipped") {
		t.Errorf("cleaner.log tidak mencatat file terkunci/skipped: %s", data)
	}
}
