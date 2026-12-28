package scanner

import (
	"path/filepath"
	"strings"
	"sync"
)

// Aggregate menyimpan agregat ukuran per folder
type Aggregate struct {
	mu      sync.Mutex
	folders map[string]int64 // path -> total bytes
}

// NewAggregate membuat agregat baru
func NewAggregate() *Aggregate {
	return &Aggregate{
		folders: make(map[string]int64),
	}
}

// Add menambahkan ukuran ke folder
func (a *Aggregate) Add(folderPath string, sizeBytes int64) {
	if sizeBytes <= 0 {
		return
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	a.folders[folderPath] += sizeBytes
}

// Get mengembalikan copy dari map
func (a *Aggregate) Get() map[string]int64 {
	a.mu.Lock()
	defer a.mu.Unlock()

	result := make(map[string]int64, len(a.folders))
	for k, v := range a.folders {
		result[k] = v
	}
	return result
}

// Total mengembalikan total bytes
func (a *Aggregate) Total() int64 {
	a.mu.Lock()
	defer a.mu.Unlock()

	var total int64
	for _, size := range a.folders {
		total += size
	}
	return total
}

// Categorizer menentukan kategori file dari ekstensi/path
type Categorizer struct {
	videoExts    map[string]bool
	appExts      map[string]bool
	docExts      map[string]bool
	cacheKeywords []string
}

// NewCategorizer membuat kategorizer baru
func NewCategorizer() *Categorizer {
	return &Categorizer{
		videoExts: map[string]bool{
			".mp4": true, ".mkv": true, ".avi": true, ".mov": true, ".flv": true, ".wmv": true, ".webm": true,
			".mp3": true, ".flac": true, ".wav": true, ".aac": true, ".m4a": true, ".opus": true,
			".jpg": true, ".jpeg": true, ".png": true, ".gif": true, ".bmp": true, ".webp": true, ".heic": true,
		},
		appExts: map[string]bool{
			".exe": true, ".dll": true, ".msi": true, ".appx": true,
		},
		docExts: map[string]bool{
			".pdf": true, ".docx": true, ".doc": true, ".xlsx": true, ".xls": true,
			".pptx": true, ".ppt": true, ".txt": true, ".rtf": true, ".odt": true,
		},
		cacheKeywords: []string{
			"cache", "temp", "temporary", "logs", "log", "crashdump",
			".cache", ".tmp", "staging",
		},
	}
}

// Categorize menentukan kategori file
func (c *Categorizer) Categorize(path, name string, sizeBytes int64) string {
	pathLower := strings.ToLower(path)

	// Check cache keywords terlebih dahulu
	for _, kw := range c.cacheKeywords {
		if strings.Contains(pathLower, kw) {
			return "cache"
		}
	}

	// Check ekstensi
	ext := strings.ToLower(filepath.Ext(name))

	if c.videoExts[ext] {
		return "video"
	}
	if c.appExts[ext] {
		return "app"
	}
	if c.docExts[ext] {
		return "doc"
	}

	// Check program files
	if strings.Contains(pathLower, "program files") {
		return "app"
	}

	return "other"
}

// CategoryStats menyimpan statistik per kategori
type CategoryStats struct {
	mu         sync.Mutex
	categories map[string]int64 // category -> total bytes
}

// NewCategoryStats membuat stats baru
func NewCategoryStats() *CategoryStats {
	return &CategoryStats{
		categories: make(map[string]int64),
	}
}

// Add menambahkan ke kategori
func (cs *CategoryStats) Add(category string, sizeBytes int64) {
	if sizeBytes <= 0 {
		return
	}

	cs.mu.Lock()
	defer cs.mu.Unlock()

	cs.categories[category] += sizeBytes
}

// Get mengembalikan copy dari map
func (cs *CategoryStats) Get() map[string]int64 {
	cs.mu.Lock()
	defer cs.mu.Unlock()

	result := make(map[string]int64, len(cs.categories))
	for k, v := range cs.categories {
		result[k] = v
	}
	return result
}

// Merge menggabungkan stats dari yang lain
func (cs *CategoryStats) Merge(other *CategoryStats) {
	otherData := other.Get()
	for cat, size := range otherData {
		cs.Add(cat, size)
	}
}
