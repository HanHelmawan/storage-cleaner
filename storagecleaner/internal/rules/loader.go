package rules

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"changeme/internal/model"
	"changeme/internal/safety"
)

// RuleTarget mewakili satu target pembersihan dari rules.json.
type RuleTarget struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Paths     []string `json:"paths"`
	Kind      string   `json:"kind"` // "contents", "file", "folder", "recyclebin"
	Risk      string   `json:"risk"` // "safe", "review", "hidden", "protected"
	Note      string   `json:"note"`
	Processes []string `json:"processes"`
	NeedsAdmin bool   `json:"needsAdmin"`
}

// RulesDocument adalah struktur root dari rules.json.
type RulesDocument struct {
	Version int           `json:"version"`
	Targets []RuleTarget `json:"targets"`
}

// Loader memuat dan mengelola rules dari embedded rules.json.
type Loader struct {
	mu      sync.RWMutex
	targets []RuleTarget
	guard   *safety.Guard
}

// NewLoader membuat loader baru. Guard diperlukan untuk validasi path.
func NewLoader(guard *safety.Guard) *Loader {
	return &Loader{
		guard: guard,
	}
}

// Load membaca dan memproses rules.json (embedded), ekspansi variabel lingkungan,
// validasi dengan guard, dan buang path yang tidak ada.
func (l *Loader) Load(rulesData []byte) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	var doc RulesDocument
	if err := json.Unmarshal(rulesData, &doc); err != nil {
		return fmt.Errorf("failed to parse rules.json: %w", err)
	}

	if doc.Version != 1 {
		return fmt.Errorf("unsupported rules version: %d", doc.Version)
	}

	// Proses tiap target
	var validTargets []RuleTarget
	for _, target := range doc.Targets {
		// Ekspansi path dengan variabel lingkungan dan mode uji
		expandedPaths, err := expandPaths(target.Paths, l.guard)
		if err != nil {
			// Jika ekspansi gagal atau path terlarang, skip target ini
			continue
		}

		if len(expandedPaths) == 0 {
			// Tidak ada path yang valid setelah ekspansi/filter
			continue
		}

		// Guard check pada startup: tolak target terlarang → gagal keras
		for _, p := range expandedPaths {
			if err := l.guard.Check(p); err != nil {
				return fmt.Errorf("target %q (%q) failed guard check: %w", target.ID, p, err)
			}
		}

		// Update target dengan expanded paths
		target.Paths = expandedPaths

		validTargets = append(validTargets, target)
	}

	l.targets = validTargets
	return nil
}

// GetItems mengembalikan slice Item dari targets yang dimuat.
// Tiap target menjadi satu Item. ID stabil per sesi (dari target.ID).
func (l *Loader) GetItems() []model.Item {
	l.mu.RLock()
	defer l.mu.RUnlock()

	var items []model.Item
	for _, t := range l.targets {
		item := model.Item{
			ID:       t.ID,
			Name:     t.Name,
			Path:     t.Paths[0], // Display path
			Paths:    t.Paths,
			Kind:     t.Kind,
			Risk:     model.Risk(t.Risk),
			Note:     t.Note,
			Processes: t.Processes,
			NeedsAdmin: t.NeedsAdmin,
			Category: categorizeFromPath(t.Paths[0]),
		}
		items = append(items, item)
	}
	return items
}

// GetItemByID mengembalikan Item dengan ID tertentu, atau nil jika tidak ditemukan.
func (l *Loader) GetItemByID(id string) *model.Item {
	items := l.GetItems()
	for i := range items {
		if items[i].ID == id {
			return &items[i]
		}
	}
	return nil
}

// expandPaths mengekspansi variabel lingkungan (%ENV%) dan filter path.
// - Jika mode uji aktif, ganti %ENV% dengan path virtual di test-root
// - Buang path yang tidak ada atau kosong setelah ekspansi
// - Cek duplikat
func expandPaths(paths []string, guard *safety.Guard) ([]string, error) {
	var expanded []string
	seen := make(map[string]bool)

	for _, p := range paths {
		if p == "" {
			continue
		}

		// Ekspansi variabel lingkungan
		exp, err := expandEnv(p, guard)
		if err != nil {
			// Skip path yang gagal ekspansi
			continue
		}

		if exp == "" {
			continue
		}

		// Normalize untuk comparison
		exp = filepath.Clean(exp)
		if seen[strings.ToLower(exp)] {
			continue // Duplikat
		}

		// Check apakah path ada (untuk mode normal) atau valid dalam test-root
		if _, err := os.Stat(exp); err != nil && !guard.IsTestMode() {
			// Mode normal: skip path yang tidak ada
			continue
		}
		// Mode uji: izinkan path virtual yang belum dibuat

		seen[strings.ToLower(exp)] = true
		expanded = append(expanded, exp)
	}

	return expanded, nil
}

// expandEnv mengekspansi satu path dengan variabel lingkungan.
// Mendukung mode uji: %TEMP% → <test-root>\Temp, dll.
func expandEnv(p string, guard *safety.Guard) (string, error) {
	if p == "" {
		return "", nil
	}

	result := p

	// Mapping variabel lingkungan standar
	envVars := map[string]string{
		"%TEMP%":          os.Getenv("TEMP"),
		"%LOCALAPPDATA%":  os.Getenv("LOCALAPPDATA"),
		"%APPDATA%":       os.Getenv("APPDATA"),
		"%USERPROFILE%":   os.Getenv("USERPROFILE"),
		"%ProgramData%":   os.Getenv("ProgramData"),
		"%SystemRoot%":    os.Getenv("SystemRoot"),
		"%ProgramFiles%":  os.Getenv("ProgramFiles"),
		"%ProgramFiles(x86)%": os.Getenv("ProgramFiles(x86)"),
	}

	// Mode uji: replace dengan path virtual
	if guard.IsTestMode() {
		testRoot := guard.TestRoot()
		envMap := guard.EnvMap()
		if envMap != nil {
			envVars = envMap
		} else {
			// Generate virtual environment paths
			envVars = map[string]string{
				"%TEMP%":        filepath.Join(testRoot, "Temp"),
				"%LOCALAPPDATA%": filepath.Join(testRoot, "AppData", "Local"),
				"%APPDATA%":     filepath.Join(testRoot, "AppData", "Roaming"),
				"%USERPROFILE%": filepath.Join(testRoot, "User"),
				"%ProgramData%": filepath.Join(testRoot, "ProgramData"),
				"%SystemRoot%":  filepath.Join(testRoot, "Windows"),
				"%ProgramFiles%": filepath.Join(testRoot, "Program Files"),
				"%ProgramFiles(x86)%": filepath.Join(testRoot, "Program Files (x86)"),
			}
		}
	}

	// Replace variabel dalam urutan tertentu (longest dulu untuk menghindari overlap)
	for varName, varValue := range envVars {
		if varValue != "" {
			result = strings.ReplaceAll(result, varName, varValue)
		}
	}

	return result, nil
}

// categorizeFromPath menentukan kategori dari path.
func categorizeFromPath(p string) string {
	lower := strings.ToLower(p)

	// Cache/Temp indicators
	if strings.Contains(lower, "cache") || strings.Contains(lower, "temp") ||
		strings.Contains(lower, "log") || strings.Contains(lower, "dump") ||
		strings.Contains(lower, "htmlcache") {
		return "cache"
	}

	// Aplikasi
	if strings.Contains(lower, "steam") || strings.Contains(lower, "discord") ||
		strings.Contains(lower, "chrome") || strings.Contains(lower, "edge") ||
		strings.Contains(lower, "code") || strings.Contains(lower, "arduino") {
		return "app"
	}

	return "other"
}
