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
	Simulated bool
	FreedBytes int64
	Deleted    int
	Skipped    int
	Failed     int
	Details    []CleanDetail
}
