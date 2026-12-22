package rules

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"storagecleaner/internal/model"
)

// RulesFile adalah struktur root rules.json
type RulesFile struct {
	Version int           `json:"version"`
	Targets []TargetRule  `json:"targets"`
}

// TargetRule adalah satu target dari rules.json
type TargetRule struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Paths      []string `json:"paths"`
	Kind       string   `json:"kind"`
	Risk       string   `json:"risk"`
	Note       string   `json:"note"`
	Processes  []string `json:"processes"`
	NeedsAdmin bool     `json:"needsAdmin"`
}

// Loader memuat dan memparsing rules.json dengan ekspansi ENV
type Loader struct {
	envMap map[string]string
}

// NewLoader membuat loader baru dengan pemetaan ENV
func NewLoader() *Loader {
	return &Loader{
		envMap: buildEnvMap(),
	}
}

// NewLoaderWithTestRoot membuat loader dengan override ENV untuk mode test
func NewLoaderWithTestRoot(testRoot string) *Loader {
	loader := &Loader{
		envMap: buildEnvMap(),
	}
	// Override variabel lingkungan ke profil virtual di testRoot
	loader.envMap["TEMP"] = filepath.Join(testRoot, "Temp")
	loader.envMap["TMP"] = filepath.Join(testRoot, "Temp")
	loader.envMap["LOCALAPPDATA"] = filepath.Join(testRoot, "AppData", "Local")
	loader.envMap["APPDATA"] = filepath.Join(testRoot, "AppData", "Roaming")
	loader.envMap["USERPROFILE"] = filepath.Join(testRoot, "User")
	loader.envMap["SystemRoot"] = filepath.Join(testRoot, "Windows")
	loader.envMap["ProgramData"] = filepath.Join(testRoot, "ProgramData")
	return loader
}

// Load memuat rules.json dan mengembalikan daftar Item
// Mencari rules.json di direktori aplikasi atau path executable
func (l *Loader) Load() ([]model.Item, error) {
	// Cari rules.json
	rulesPath := findRulesJSON()
	if rulesPath == "" {
		return nil, fmt.Errorf("rules.json tidak ditemukan")
	}

	data, err := os.ReadFile(rulesPath)
	if err != nil {
		return nil, fmt.Errorf("baca rules.json: %w", err)
	}

	var rf RulesFile
	if err := json.Unmarshal(data, &rf); err != nil {
		return nil, fmt.Errorf("parse rules.json: %w", err)
	}

	var items []model.Item
	for _, target := range rf.Targets {
		// Ekspansi path
		expandedPaths, err := l.expandPaths(target.Paths)
		if err != nil {
			return nil, fmt.Errorf("expand paths for %s: %w", target.ID, err)
		}

		// Filter path yang ada
		validPaths := []string{}
		for _, p := range expandedPaths {
			if _, err := os.Stat(p); err == nil {
				validPaths = append(validPaths, p)
			}
			// Path yang tidak ada di-skip diam-diam (normal saat dev)
		}

		// Skip target jika tidak ada path yang valid
		if len(validPaths) == 0 {
			continue
		}

		item := model.Item{
			ID:         target.ID,
			Name:       target.Name,
			Path:       validPaths[0], // display path
			Paths:      validPaths,
			Kind:       target.Kind,
			Risk:       model.Risk(target.Risk),
			Note:       target.Note,
			Processes:  target.Processes,
			NeedsAdmin: target.NeedsAdmin,
		}

		items = append(items, item)
	}

	return items, nil
}

// expandPaths mengganti %VAR% dengan nilai dari envMap
func (l *Loader) expandPaths(paths []string) ([]string, error) {
	var result []string
	for _, p := range paths {
		expanded := l.expandEnv(p)
		result = append(result, expanded)
	}
	return result, nil
}

// expandEnv mengganti %VAR% dengan nilai dari envMap atau os.Getenv
func (l *Loader) expandEnv(s string) string {
	return os.Expand(s, func(key string) string {
		// Coba dari envMap dulu (untuk test-root override)
		if val, ok := l.envMap[key]; ok {
			return val
		}
		// Jika tidak ada, coba dari lingkungan sistem
		return os.Getenv(key)
	})
}

// buildEnvMap membuat pemetaan default variabel lingkungan Windows
func buildEnvMap() map[string]string {
	m := make(map[string]string)
	
	// Ambil dari OS
	for _, key := range []string{
		"TEMP", "TMP", "LOCALAPPDATA", "APPDATA", "USERPROFILE",
		"SystemRoot", "ProgramData", "ProgramFiles", "ProgramFiles(x86)",
	} {
		if val := os.Getenv(key); val != "" {
			m[key] = val
		}
	}
	
	// Default fallback
	if m["TEMP"] == "" {
		m["TEMP"] = os.TempDir()
	}
	if m["TMP"] == "" {
		m["TMP"] = m["TEMP"]
	}
	if m["SystemRoot"] == "" {
		m["SystemRoot"] = "C:\\Windows"
	}
	
	return m
}

// findRulesJSON mencari file rules.json di lokasi yang diketahui
func findRulesJSON() string {
	// Coba dari direktori kerja saat ini
	candidates := []string{
		"rules/rules.json",
		"./rules/rules.json",
		"../rules/rules.json",
		"../../rules/rules.json",
	}

	for _, candidate := range candidates {
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}

	return ""
}
