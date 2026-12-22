package safety

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Guard melakukan validasi path apakah aman atau terlindungi
type Guard struct {
	testRoot      string // Jika diset, path di luar ini ditolak (mode test)
	protectedList []ProtectedPath
}

// ProtectedPath menyimpan satu jalur yang terlindungi
type ProtectedPath struct {
	Prefix   string
	Reason   string
	AllowDel bool // true jika isi boleh dihapus (misal %SystemRoot%\Temp)
}

// NewGuard membuat guard baru
func NewGuard() *Guard {
	return &Guard{
		protectedList: buildProtectedList(),
	}
}

// NewGuardWithTestRoot membuat guard dengan mode test
func NewGuardWithTestRoot(testRoot string) *Guard {
	g := &Guard{
		testRoot:      testRoot,
		protectedList: buildProtectedList(),
	}
	return g
}

// Status mengembalikan status path: "safe", "protected", atau error
func (g *Guard) Status(path string) (status string, err error) {
	// Normalisasi
	normPath, err := g.normalizePath(path)
	if err != nil {
		return "", err
	}

	// Mode test: tolak path di luar testRoot
	if g.testRoot != "" {
		normTestRoot := filepath.Clean(strings.ToLower(g.testRoot))
		if !strings.HasPrefix(normPath, normTestRoot) {
			return "", fmt.Errorf("path di luar test-root: %s", path)
		}
	}

	// Periksa daftar terlindungi - check longer prefixes first
	bestMatch := ""
	bestAllowDel := false

	for _, pp := range g.protectedList {
		if strings.HasPrefix(normPath, pp.Prefix) {
			// Keep track of longest matching prefix
			if len(pp.Prefix) > len(bestMatch) {
				bestMatch = pp.Prefix
				bestAllowDel = pp.AllowDel
			}
		}
	}

	if bestMatch != "" {
		if bestAllowDel {
			return "safe", nil // Isi boleh dihapus
		}
		return "protected", nil
	}

	return "safe", nil
}

// Check melakukan pengecekan lengkap: normalisasi, test-root, daftar terlindungi
// Mengembalikan error jika path tidak aman
func (g *Guard) Check(path string) error {
	status, err := g.Status(path)
	if err != nil {
		return err
	}
	if status == "protected" {
		return fmt.Errorf("path terlindungi: %s", path)
	}
	return nil
}

// normalizePath menormalisasi path: Clean, lowercase, absolute
func (g *Guard) normalizePath(path string) (string, error) {
	if path == "" {
		return "", fmt.Errorf("path kosong")
	}

	path = filepath.Clean(path)
	path = strings.ToLower(path)

	// Periksa path punya drive (absolute)
	if len(path) < 2 || path[1] != ':' {
		return "", fmt.Errorf("path relatif atau tidak punya drive: %s", path)
	}

	// Panjang minimal
	if len(path) == 2 {
		return "", fmt.Errorf("path hanya drive: %s", path)
	}

	return path, nil
}

// buildProtectedList membuat daftar path terlarang
func buildProtectedList() []ProtectedPath {
	systemDrive := getSystemDrive()

	return []ProtectedPath{
		// Akar Windows
		{Prefix: systemDrive + "\\windows\\", Reason: "Windows system folder"},
		{Prefix: systemDrive + "\\program files\\", Reason: "Program Files"},
		{Prefix: systemDrive + "\\program files (x86)\\", Reason: "Program Files (x86)"},
		{Prefix: systemDrive + "\\programdata\\", Reason: "ProgramData"},

		// User profile (akar saja; subfolder aman jika di rules)
		{Prefix: systemDrive + "\\users\\", Reason: "User profile root"},

		// User Documents/Desktop/Pictures (jangan sentuh)
		{Prefix: "documents", Reason: "Documents folder"},
		{Prefix: "desktop", Reason: "Desktop folder"},
		{Prefix: "pictures", Reason: "Pictures folder"},
		{Prefix: "videos", Reason: "Videos folder"},
		{Prefix: "music", Reason: "Music folder"},
		{Prefix: "downloads", Reason: "Downloads folder"},

		// OneDrive
		{Prefix: "onedrive", Reason: "OneDrive folder"},

		// System folder khusus
		{Prefix: "$recycle.bin", Reason: "Recycle Bin metadata"},
		{Prefix: "system volume information", Reason: "System Volume Information"},
		{Prefix: "recovery", Reason: "Recovery partition"},
		{Prefix: "$windows.~bt", Reason: "Windows boot files"},
		{Prefix: "$windows.~ws", Reason: "Windows working set"},

		// Game & launcher
		{Prefix: "steam", Reason: "Steam folder"},
		{Prefix: "steamlibrary", Reason: "Steam Library"},
		{Prefix: "epicgames", Reason: "Epic Games folder"},
		{Prefix: "battlenet", Reason: "Battle.net folder"},
		{Prefix: "riotgames", Reason: "Riot Games folder"},
		{Prefix: "goggames", Reason: "GOG Games folder"},

		// Proyek dev
		{Prefix: "source", Reason: "Source folder (dev project)"},
		{Prefix: "src", Reason: "Src folder (dev project)"},
		{Prefix: "studioprojects", Reason: "Studio Projects"},

		// Developer config
		{Prefix: ".ssh", Reason: ".ssh folder (SSH keys)"},
		{Prefix: ".vscode\\extensions", Reason: "VS Code extensions"},
		{Prefix: "code\\user", Reason: "VS Code user settings"},

		// Browser data penting
		{Prefix: "login data", Reason: "Browser login data"},
		{Prefix: "passwords", Reason: "Stored passwords"},
		{Prefix: "cookies", Reason: "Cookies database"},

		// System files
		{Prefix: "pagefile.sys", Reason: "Virtual memory file"},
		{Prefix: "hiberfil.sys", Reason: "Hibernation file"},
		{Prefix: "swapfile.sys", Reason: "Swap file"},
		{Prefix: "efipartition", Reason: "EFI partition"},
		{Prefix: "msr partition", Reason: "MSR partition"},

		// Allowed del (isi boleh dihapus) - perlu check dulu sebelum protected
		{Prefix: systemDrive + "\\windows\\temp\\", Reason: "Windows Temp", AllowDel: true},
		{Prefix: systemDrive + "\\programdata\\microsoft\\windows\\wer\\", Reason: "Windows Error Reporting", AllowDel: true},
	}
}

// getSystemDrive mengembalikan drive sistem (default C:)
func getSystemDrive() string {
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = "C:\\Windows"
	}
	root = filepath.Clean(strings.ToLower(root))
	if len(root) >= 2 {
		return root[:2] // "c:"
	}
	return "c:"
}
