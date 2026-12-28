package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"storagecleaner/internal/model"
)

const maxHistoryEntries = 100

var fileMu sync.Mutex

// SettingsPath mengembalikan lokasi settings.json di folder data.
func SettingsPath(dataDir string) string {
	return filepath.Join(dataDir, "settings.json")
}

// HistoryPath mengembalikan lokasi history.json di folder data.
func HistoryPath(dataDir string) string {
	return filepath.Join(dataDir, "history.json")
}

// LastScanPath mengembalikan lokasi lastscan.json di folder data.
func LastScanPath(dataDir string) string {
	return filepath.Join(dataDir, "lastscan.json")
}

// normalizeSettings mengisi nilai default yang aman untuk field kosong/tidak valid.
func normalizeSettings(s model.Settings) model.Settings {
	def := model.DefaultSettings()
	if s.Language == "" {
		s.Language = def.Language
	}
	if s.BigFileThresholdBytes <= 0 {
		s.BigFileThresholdBytes = def.BigFileThresholdBytes
	}
	return s
}

// LoadSettings membaca settings.json. Bila file belum ada, mengembalikan default
// tanpa error. Bila file rusak, mengembalikan default beserta error.
func LoadSettings(dataDir string) (model.Settings, error) {
	fileMu.Lock()
	defer fileMu.Unlock()

	def := model.DefaultSettings()
	data, err := os.ReadFile(SettingsPath(dataDir))
	if err != nil {
		if os.IsNotExist(err) {
			return def, nil
		}
		return def, err
	}
	var s model.Settings
	if err := json.Unmarshal(data, &s); err != nil {
		return def, fmt.Errorf("settings.json rusak: %w", err)
	}
	return normalizeSettings(s), nil
}

// SaveSettings menulis settings.json secara atomik.
func SaveSettings(dataDir string, s model.Settings) error {
	fileMu.Lock()
	defer fileMu.Unlock()
	return writeJSONLocked(SettingsPath(dataDir), normalizeSettings(s))
}

// LoadHistory membaca history.json. File tidak ada/rusak menghasilkan daftar kosong.
func LoadHistory(dataDir string) []model.HistoryEntry {
	fileMu.Lock()
	defer fileMu.Unlock()

	data, err := os.ReadFile(HistoryPath(dataDir))
	if err != nil {
		return []model.HistoryEntry{}
	}
	var entries []model.HistoryEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		return []model.HistoryEntry{}
	}
	if entries == nil {
		return []model.HistoryEntry{}
	}
	return entries
}

// AppendHistory menambahkan entri terbaru di awal dan membatasi jumlah entri.
func AppendHistory(dataDir string, entry model.HistoryEntry) error {
	fileMu.Lock()
	defer fileMu.Unlock()

	entries := []model.HistoryEntry{}
	if data, err := os.ReadFile(HistoryPath(dataDir)); err == nil {
		var existing []model.HistoryEntry
		if json.Unmarshal(data, &existing) == nil && existing != nil {
			entries = existing
		}
	}
	entries = append([]model.HistoryEntry{entry}, entries...)
	if len(entries) > maxHistoryEntries {
		entries = entries[:maxHistoryEntries]
	}
	return writeJSONLocked(HistoryPath(dataDir), entries)
}

// LoadLastScan membaca lastscan.json. File tidak ada/rusak menghasilkan nil.
func LoadLastScan(dataDir string) *model.LastScanSummary {
	fileMu.Lock()
	defer fileMu.Unlock()

	data, err := os.ReadFile(LastScanPath(dataDir))
	if err != nil {
		return nil
	}
	var summary model.LastScanSummary
	if err := json.Unmarshal(data, &summary); err != nil {
		return nil
	}
	return &summary
}

// SaveLastScan menulis ringkasan scan terakhir (tanpa daftar file).
func SaveLastScan(dataDir string, summary model.LastScanSummary) error {
	fileMu.Lock()
	defer fileMu.Unlock()
	return writeJSONLocked(LastScanPath(dataDir), summary)
}

// writeJSONLocked menulis JSON secara atomik (tulis file sementara lalu rename).
func writeJSONLocked(path string, v any) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}
