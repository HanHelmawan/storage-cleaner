package scanner

import (
	"storagecleaner/internal/model"
)

// AggregateFolder menyimpan agregat ukuran satu folder (tree ringkas).
type AggregateFolder struct {
	Path       string
	TotalBytes int64
	FileCount  int64
}

// FileEntry adalah entry satu file dalam top-N atau scan result.
type FileEntry struct {
	ID          string // Stabil per sesi
	Name        string
	Path        string
	SizeBytes   int64
	Category    string // Dari categorize
	Hidden      bool
	LastModUnix int64
	Risk        model.Risk
	Note        string
}

// ScanResult menyimpan hasil akhir scan.
type ScanResult struct {
	Items               []model.Item      // Items siap untuk UI
	Aggregates          []AggregateFolder // Top folders
	TopNFiles           []*FileEntry      // Top-N files
	FilesScanned        int64
	BytesSeen           int64
	Categories          map[string]int64  // Category -> total bytes
	Cancelled           bool
	Error               error
}

// ScanOptions mengatur parameter scan.
type ScanOptions struct {
	PhaseQuick      bool      // Jalankan fase quick (dari rules)
	PhaseDeep       bool      // Jalankan fase deep
	TopNCount       int       // Jumlah top-N files (default 500)
	MinFileSizeTop  int64     // Minimum size untuk top-N (default 100MB)
	Drive           string    // Drive untuk deep scan (misal "C")
	RulesItems      []model.Item // Items dari rules (untuk quick phase)
	Guard           any       // *safety.Guard untuk validasi
	TestMode        bool      // Mode uji
}
