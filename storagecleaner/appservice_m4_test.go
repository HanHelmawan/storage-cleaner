package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"storagecleaner/internal/model"
	"storagecleaner/internal/store"
)

func TestAppServiceSettingsRoundTripTestMode(t *testing.T) {
	root := makeTestRoot(t, 0)
	svc := NewAppService(root)

	got := svc.GetSettings()
	if !got.SimulateByDefault || got.AdvancedMode {
		t.Fatalf("default settings tidak aman: %+v", got)
	}
	got.AdvancedMode = true
	got.BigFileThresholdBytes = 42 * 1024 * 1024
	if err := svc.SaveSettings(got); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}

	// Service baru membaca kembali dari settings.json di test-root.
	svc2 := NewAppService(root)
	got2 := svc2.GetSettings()
	if !got2.AdvancedMode || got2.BigFileThresholdBytes != 42*1024*1024 {
		t.Errorf("settings tidak dimuat ulang: %+v", got2)
	}

	if err := svc2.CompleteOnboarding(); err != nil {
		t.Fatalf("CompleteOnboarding: %v", err)
	}
	if !NewAppService(root).GetSettings().OnboardingDone {
		t.Error("OnboardingDone tidak tersimpan")
	}

	// Tidak boleh menulis ke data nyata: settings ada di dalam root.
	settingsPath := filepath.Join(root, "AppData", "Local", "StorageCleanerPro", "settings.json")
	if _, err := os.Stat(settingsPath); err != nil {
		t.Errorf("settings.json harus ada di test-root: %v", err)
	}
}

func TestAppServiceRunCleanAppendsHistory(t *testing.T) {
	root := makeTestRoot(t, 0)
	tempDir := filepath.Join(root, "Temp")
	if err := os.MkdirAll(tempDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tempDir, "a.tmp"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	svc := NewAppService(root)
	res := runScanAndWait(t, svc, StartScanOptions{Drive: "C", PhaseQuick: true, TopNCount: 50})
	if res.Error != "" {
		t.Fatalf("scan error: %s", res.Error)
	}
	items := svc.GetResults(GetResultsOptions{Limit: 100})
	if len(items) != 1 {
		t.Fatalf("item = %d, want 1", len(items))
	}
	if h := svc.GetHistory(); len(h) != 0 {
		t.Fatalf("history awal harus kosong, dapat %d", len(h))
	}

	report := svc.RunClean([]string{items[0].ID}, "permanent", true)
	if !report.Simulated || report.Mode != "permanent" {
		t.Fatalf("mode bukan seperti yang diharapkan (laporan: %+v)", report)
	}

	h := svc.GetHistory()
	if len(h) != 1 {
		t.Fatalf("history setelah clean = %d, want 1", len(h))
	}
	e := h[0]
	if !e.Simulated || e.Mode != "permanent" || e.Deleted != 1 || e.ItemCount != 1 || e.FreedBytes != 5 {
		t.Errorf("entri history tidak sesuai laporan: %+v", e)
	}
	if e.Time == "" || e.DurationMs < 0 {
		t.Errorf("time/duration tidak valid: %+v", e)
	}

	// Riwayat harus berada di dalam test-root, terbaru di awal.
	raw, err := os.ReadFile(store.HistoryPath(filepath.Join(root, "AppData", "Local", "StorageCleanerPro")))
	if err != nil {
		t.Fatalf("baca history.json: %v", err)
	}
	var entries []model.HistoryEntry
	if err := json.Unmarshal(raw, &entries); err != nil || len(entries) != 1 {
		t.Errorf("history.json tidak valid: %v, %s", err, raw)
	}
}

func TestAppServiceScanSavesLastScanSummary(t *testing.T) {
	root := makeTestRoot(t, 0)
	tempDir := filepath.Join(root, "Temp")
	if err := os.MkdirAll(tempDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tempDir, "a.tmp"), []byte("1234567"), 0o644); err != nil {
		t.Fatal(err)
	}

	svc := NewAppService(root)
	if l := svc.GetLastScan(); l != nil {
		t.Fatalf("lastscan awal harus nil, dapat %+v", l)
	}
	res := runScanAndWait(t, svc, StartScanOptions{Drive: "C", PhaseQuick: true, TopNCount: 50})
	if res.Error != "" {
		t.Fatalf("scan error: %s", res.Error)
	}

	summary := svc.GetLastScan()
	if summary == nil {
		t.Fatal("lastscan.json tidak tersimpan")
	}
	if summary.ItemCount != 1 || summary.TotalSize != 7 || !summary.TestMode || summary.Time == "" {
		t.Errorf("ringkasan tidak sesuai: %+v", summary)
	}

	raw, err := os.ReadFile(store.LastScanPath(filepath.Join(root, "AppData", "Local", "StorageCleanerPro")))
	if err != nil {
		t.Fatalf("baca lastscan.json: %v", err)
	}
	if strings.Contains(string(raw), "a.tmp") {
		t.Errorf("lastscan.json tidak boleh berisi nama/path file: %s", raw)
	}
}
