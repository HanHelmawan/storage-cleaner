package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"storagecleaner/internal/model"
)

// makeDataDir membuat folder data uji di dalam testdata/ proyek (tidak menyentuh profil nyata).
func makeDataDir(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	base := filepath.Join(wd, "..", "..", "testdata")
	if err := os.MkdirAll(base, 0o755); err != nil {
		t.Fatalf("MkdirAll testdata: %v", err)
	}
	root, err := os.MkdirTemp(base, "store-")
	if err != nil {
		t.Fatalf("MkdirTemp: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	return filepath.Join(root, "AppData", "Local", "StorageCleanerPro")
}

func TestSettingsDefaultsAndRoundTrip(t *testing.T) {
	dir := makeDataDir(t)

	got, err := LoadSettings(dir)
	if err != nil {
		t.Fatalf("LoadSettings default: %v", err)
	}
	if !got.SimulateByDefault {
		t.Error("default SimulateByDefault harus true")
	}
	if got.AdvancedMode {
		t.Error("default AdvancedMode harus false")
	}
	if got.Language != "id" {
		t.Errorf("default Language = %q, want id", got.Language)
	}

	want := model.Settings{
		AdvancedMode:          true,
		SimulateByDefault:     false,
		BigFileThresholdBytes: 5 * 1024 * 1024,
		Language:              "id",
		OnboardingDone:        true,
	}
	if err := SaveSettings(dir, want); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}
	got, err = LoadSettings(dir)
	if err != nil {
		t.Fatalf("LoadSettings: %v", err)
	}
	if got != want {
		t.Errorf("settings round-trip = %+v, want %+v", got, want)
	}
}

func TestSettingsCorruptFallsBackToDefault(t *testing.T) {
	dir := makeDataDir(t)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(SettingsPath(dir), []byte("{bukan json"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := LoadSettings(dir)
	if err == nil {
		t.Error("settings rusak seharusnya mengembalikan error")
	}
	if !got.SimulateByDefault || got.AdvancedMode {
		t.Errorf("fallback harus default aman, dapat %+v", got)
	}
}

func TestHistoryAppendOrderAndLimit(t *testing.T) {
	dir := makeDataDir(t)
	if h := LoadHistory(dir); len(h) != 0 {
		t.Fatalf("history awal harus kosong, dapat %d", len(h))
	}
	for i := 0; i < maxHistoryEntries+5; i++ {
		if err := AppendHistory(dir, model.HistoryEntry{
			Mode:       "recycle",
			Deleted:    i,
			ItemCount:  i,
			Simulated:  i%2 == 0,
			FreedBytes: int64(i * 10),
		}); err != nil {
			t.Fatalf("AppendHistory %d: %v", i, err)
		}
	}
	h := LoadHistory(dir)
	if len(h) != maxHistoryEntries {
		t.Errorf("jumlah riwayat = %d, want %d", len(h), maxHistoryEntries)
	}
	if len(h) == 0 || h[0].Deleted != maxHistoryEntries+4 {
		t.Errorf("entri terbaru harus di awal, dapat %+v", h[0])
	}
}

func TestHistoryCorruptReturnsEmpty(t *testing.T) {
	dir := makeDataDir(t)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(HistoryPath(dir), []byte("not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if h := LoadHistory(dir); len(h) != 0 {
		t.Errorf("history rusak harus mengembalikan kosong, dapat %d", len(h))
	}
}

func TestLastScanRoundTripHasNoFileList(t *testing.T) {
	dir := makeDataDir(t)
	if s := LoadLastScan(dir); s != nil {
		t.Fatalf("lastscan awal harus nil, dapat %+v", s)
	}
	want := model.LastScanSummary{
		Time:      "2026-12-28T10:00:00Z",
		Drive:     "C",
		ItemCount: 42,
		TotalSize: 123456,
		TestMode:  true,
	}
	if err := SaveLastScan(dir, want); err != nil {
		t.Fatalf("SaveLastScan: %v", err)
	}
	got := LoadLastScan(dir)
	if got == nil || *got != want {
		t.Fatalf("lastscan = %+v, want %+v", got, want)
	}
	raw, err := os.ReadFile(LastScanPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	body := string(raw)
	for _, forbidden := range []string{"Path", "Details", "Items"} {
		if strings.Contains(body, forbidden) {
			t.Errorf("lastscan.json tidak boleh berisi daftar file (%s): %s", forbidden, body)
		}
	}
}

func TestDataDirTestRootStaysInsideRoot(t *testing.T) {
	dir := DataDir(`D:\fake-root`)
	if !strings.HasPrefix(dir, `D:\fake-root`) {
		t.Errorf("DataDir test-root = %q, harus di dalam test-root", dir)
	}
}
