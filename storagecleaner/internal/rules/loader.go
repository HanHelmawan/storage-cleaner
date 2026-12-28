package rules

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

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
	What       string   `json:"what"`
	Safe       string   `json:"safe"`
	Processes  []string `json:"processes"`
	NeedsAdmin bool     `json:"needsAdmin"`
}

// Loader memuat dan memparsing rules.json dengan ekspansi ENV
type Loader struct {
	envMap   map[string]string
	testRoot string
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
		envMap:   buildEnvMap(),
		testRoot: filepath.Clean(testRoot),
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

// Load memuat rules.json (embedded) dan mengembalikan daftar Item
func (l *Loader) Load() ([]model.Item, error) {
	// Ambil rules.json dari embed (compiled ke binary)
	data := RulesJSON
	if len(data) == 0 {
		return nil, fmt.Errorf("rules.json embedded tidak ditemukan")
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

		// Filter path yang ada (dan di mode test-root, wajib berada di dalam testRoot)
		validPaths := []string{}
		for _, p := range expandedPaths {
			if l.testRoot != "" && !isUnderTestRoot(p, l.testRoot) {
				continue
			}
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
			What:       target.What,
			Safe:       target.Safe,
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
	// os.Expand hanya mendukung $VAR / ${VAR}, sedangkan rules.json memakai
	// sintaks Windows %VAR%. Konversi dulu %VAR% -> ${VAR}.
	converted := convertPercentVars(s)
	return os.Expand(converted, func(key string) string {
		// Coba dari envMap dulu (untuk test-root override)
		if val, ok := l.envMap[key]; ok {
			return val
		}
		// Jika tidak ada, coba dari lingkungan sistem
		return os.Getenv(key)
	})
}

// isUnderTestRoot memastikan path tetap di dalam testRoot (dengan pemisah path).
func isUnderTestRoot(path, root string) bool {
	np := strings.ReplaceAll(strings.ToLower(filepath.Clean(path)), "/", "\\")
	nr := strings.ReplaceAll(strings.ToLower(filepath.Clean(root)), "/", "\\")
	if !strings.HasSuffix(nr, "\\") {
		nr += "\\"
	}
	return strings.HasPrefix(np, nr) || np == strings.TrimSuffix(nr, "\\")
}

// convertPercentVars mengubah %VAR% menjadi ${VAR} agar bisa diproses os.Expand.
func convertPercentVars(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '%' {
			// Cari penutup '%'
			j := strings.IndexByte(s[i+1:], '%')
			if j > 0 {
				name := s[i+1 : i+1+j]
				b.WriteString("${")
				b.WriteString(name)
				b.WriteString("}")
				i = i + 1 + j
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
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
