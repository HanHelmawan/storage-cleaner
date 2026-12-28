package model

// Risk menunjukkan tingkat risiko penghapusan sebuah item.
type Risk string

const (
	RiskSafe      Risk = "safe"      // Aman dihapus; cache/temp yang dibuat ulang
	RiskReview    Risk = "review"    // Periksa dulu; file besar, arsip, installer
	RiskHidden    Risk = "hidden"    // Tersembunyi; perlu periksa lebih teliti
	RiskProtected Risk = "protected" // Terlindungi; jangan dihapus; checkbox nonaktif
)

// DriveInfo menyimpan informasi satu drive fixed.
type DriveInfo struct {
	Letter      string  // "C", "D", dll.
	Label       string  // Label drive (misal "Lokal Disk")
	FileSystem  string  // "NTFS", "FAT32", dll.
	TotalBytes  int64
	UsedBytes   int64
	FreeBytes   int64
	UsedPercent float64 // 0–100
	Status      string  // "ok", "warning", "critical"
}

// Item mewakili satu target pembersihan atau file/folder besar.
type Item struct {
	ID          string   // ID stabil untuk sesi scan ini; dikirim UI saat hapus
	Name        string   // Nama tampilan
	Path        string   // Jalur (hanya untuk ditampilkan)
	Paths       []string // Jalur sebenarnya; untuk target multi-path; tidak dikirim UI balik
	Kind        string   // "contents" (folder, hapus isinya), "file", "folder", "recyclebin"
	SizeBytes   int64
	Risk        Risk
	Category    string // "video", "app", "doc", "cache", "other"
	Hidden      bool   // Atribut Hidden
	LastModUnix int64  // Unix timestamp terakhir diubah
	Note        string // Penjelasan awam
	What        string // "Apa ini?" dalam bahasa awam
	Safe        string // "Aman dihapus?" dalam bahasa awam
	Processes   []string // Proses yang harus ditutup untuk pembersihan berhasil
	NeedsAdmin  bool   // Butuh Administrator
}

// ScanProgress melacak progres scan.
type ScanProgress struct {
	Phase        string // "quick", "deep"
	FilesScanned int64
	BytesSeen    int64
	CurrentDir   string // Direktori saat ini (hanya untuk log/debug)
	Done         bool
	Cancelled    bool
}

// CleanDetail menyimpan detail satu item di laporan pembersihan.
type CleanDetail struct {
	ItemID string
	Path   string
	Status string // "success", "skipped", "failed", "simulated"
	Reason string
}

// CleanReport adalah ringkasan hasil pembersihan.
type CleanReport struct {
	Simulated  bool
	Mode       string // "recycle" atau "permanent"
	FreedBytes int64
	Deleted    int
	Skipped    int
	Failed     int
	Details    []CleanDetail
}

// Settings adalah pengaturan aplikasi yang disimpan di settings.json.
type Settings struct {
	AdvancedMode          bool   `json:"advancedMode"`
	SimulateByDefault     bool   `json:"simulateByDefault"`
	BigFileThresholdBytes int64  `json:"bigFileThresholdBytes"`
	Language              string `json:"language"`
	OnboardingDone        bool   `json:"onboardingDone"`
}

// DefaultSettings mengembalikan pengaturan awal yang aman.
func DefaultSettings() Settings {
	return Settings{
		AdvancedMode:          false,
		SimulateByDefault:     true,
		BigFileThresholdBytes: 100 * 1024 * 1024,
		Language:              "id",
		OnboardingDone:        false,
	}
}

// HistoryEntry adalah ringkasan satu aksi pembersihan untuk riwayat.
type HistoryEntry struct {
	Time       string `json:"time"` // RFC3339
	Mode       string `json:"mode"`
	Simulated  bool   `json:"simulated"`
	FreedBytes int64  `json:"freedBytes"`
	Deleted    int    `json:"deleted"`
	Skipped    int    `json:"skipped"`
	Failed     int    `json:"failed"`
	ItemCount  int    `json:"itemCount"`
	DurationMs int64  `json:"durationMs"`
}

// LastScanSummary adalah ringkasan scan terakhir (bukan daftar file).
type LastScanSummary struct {
	Time      string `json:"time"` // RFC3339
	Drive     string `json:"drive"`
	ItemCount int    `json:"itemCount"`
	TotalSize int64  `json:"totalSize"`
	TestMode  bool   `json:"testMode"`
}
