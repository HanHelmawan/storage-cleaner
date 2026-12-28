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
		// Gunakan pathIsUnderRoot untuk check dengan proper separator handling
		if !pathIsUnderRoot(normPath, normTestRoot) {
			return "", fmt.Errorf("path di luar test-root: %s", path)
		}
	}

	// Periksa daftar terlindungi - check longer prefixes first
	bestMatch := ""
	bestAllowDel := false

	for _, pp := range g.protectedList {
		// Gunakan pathMatchesPrefix untuk check yang aman
		if pathMatchesPrefix(normPath, pp.Prefix) {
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

	// Periksa path punya drive (absolute) dengan minimal satu folder
	// C:\ menjadi c:\ (len=3), tapi kami ingin minimal C:\folder (len>=4)
	if len(path) < 4 || path[1] != ':' || path[2] != '\\' {
		return "", fmt.Errorf("path relatif atau tidak punya drive: %s", path)
	}

	return path, nil
}

// buildProtectedList membuat daftar path terlarang dengan absolute paths
func buildProtectedList() []ProtectedPath {
	systemDrive := getSystemDrive()
	userProfile := getUserProfilePath()

	return []ProtectedPath{
		// === Akar Windows (absolute paths) ===
		{Prefix: systemDrive + "\\windows\\", Reason: "Windows system folder"},
		{Prefix: systemDrive + "\\program files\\", Reason: "Program Files"},
		{Prefix: systemDrive + "\\program files (x86)\\", Reason: "Program Files (x86)"},
		{Prefix: systemDrive + "\\programdata\\", Reason: "ProgramData"},

		// === User Documents/Desktop/Pictures (absolute paths dari userProfile) ===
		{Prefix: userProfile + "\\documents\\", Reason: "Documents folder"},
		{Prefix: userProfile + "\\desktop\\", Reason: "Desktop folder"},
		{Prefix: userProfile + "\\pictures\\", Reason: "Pictures folder"},
		{Prefix: userProfile + "\\videos\\", Reason: "Videos folder"},
		{Prefix: userProfile + "\\music\\", Reason: "Music folder"},
		{Prefix: userProfile + "\\downloads\\", Reason: "Downloads folder"},

		// === OneDrive (berbagai varian path) ===
		{Prefix: userProfile + "\\onedrive\\", Reason: "OneDrive folder"},
		{Prefix: userProfile + "\\onedrive - ", Reason: "OneDrive folder (with account name)"},

		// === System folder khusus (absolute paths) ===
		{Prefix: systemDrive + "\\$recycle.bin\\", Reason: "Recycle Bin metadata"},
		{Prefix: systemDrive + "\\system volume information\\", Reason: "System Volume Information"},
		{Prefix: systemDrive + "\\recovery\\", Reason: "Recovery partition"},
		{Prefix: systemDrive + "\\$windows.~bt\\", Reason: "Windows boot files"},
		{Prefix: systemDrive + "\\$windows.~ws\\", Reason: "Windows working set"},
		{Prefix: systemDrive + "\\pagefile.sys", Reason: "Virtual memory file"},
		{Prefix: systemDrive + "\\hiberfil.sys", Reason: "Hibernation file"},
		{Prefix: systemDrive + "\\swapfile.sys", Reason: "Swap file"},

		// === Game & launcher (absolute paths di Program Files / user) ===
		{Prefix: systemDrive + "\\games\\", Reason: "Games folder"},
		{Prefix: systemDrive + "\\program files\\steam\\", Reason: "Steam folder"},
		{Prefix: systemDrive + "\\program files (x86)\\steam\\", Reason: "Steam folder (x86)"},
		{Prefix: systemDrive + "\\program files\\epic games\\", Reason: "Epic Games folder"},
		{Prefix: systemDrive + "\\program files (x86)\\epic games\\", Reason: "Epic Games folder (x86)"},
		{Prefix: userProfile + "\\appdata\\roaming\\steam\\", Reason: "Steam user folder"},
		{Prefix: userProfile + "\\appdata\\roaming\\epicgames\\", Reason: "Epic Games user folder"},
		{Prefix: "battlenet", Reason: "Battle.net folder"},
		{Prefix: "riotgames", Reason: "Riot Games folder"},
		{Prefix: "goggames", Reason: "GOG Games folder"},

		// === Proyek dev (absolute paths) ===
		{Prefix: userProfile + "\\source\\", Reason: "Source folder (dev project)"},
		{Prefix: userProfile + "\\src\\", Reason: "Src folder (dev project)"},
		{Prefix: userProfile + "\\documents\\studioprojects\\", Reason: "Studio Projects"},

		// === Developer config (absolute paths) ===
		{Prefix: userProfile + "\\.ssh\\", Reason: ".ssh folder (SSH keys)"},
		{Prefix: userProfile + "\\.vscode\\extensions\\", Reason: "VS Code extensions"},
		{Prefix: userProfile + "\\appdata\\roaming\\code\\user\\", Reason: "VS Code user settings"},
		{Prefix: userProfile + "\\appdata\\roaming\\code\\globalStorage\\", Reason: "VS Code global storage"},

		// === Browser data penting (absolute paths) ===
		{Prefix: userProfile + "\\appdata\\local\\google\\chrome\\user data\\", Reason: "Chrome user data"},
		{Prefix: userProfile + "\\appdata\\local\\microsoft\\edge\\user data\\", Reason: "Edge user data"},
		{Prefix: userProfile + "\\appdata\\roaming\\mozilla\\firefox\\", Reason: "Firefox profile"},

		// === Allowed del (isi boleh dihapus) - HARUS SETELAH protected check ===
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

// getUserProfilePath mengembalikan path user profile absolut
// Contoh: C:\Users\username
func getUserProfilePath() string {
	profile := os.Getenv("USERPROFILE")
	if profile == "" {
		systemDrive := getSystemDrive()
		return systemDrive + "\\users\\unknown"
	}
	return filepath.Clean(strings.ToLower(profile))
}

// pathIsUnderRoot mengecek apakah path berada di bawah root dengan proper separator handling
// Mencegah D:\testdata cocok dengan D:\testdata_evil
func pathIsUnderRoot(path, root string) bool {
	// Normalize semua dengan backslash dan lowercase
	path = strings.ReplaceAll(strings.ToLower(path), "/", "\\")
	root = strings.ReplaceAll(strings.ToLower(root), "/", "\\")

	// Tambahkan trailing backslash ke root agar check lebih akurat
	if !strings.HasSuffix(root, "\\") {
		root = root + "\\"
	}

	// Check prefix dengan trailing separator
	if strings.HasPrefix(path, root) {
		return true
	}

	// Jika path == root (tanpa trailing separator), juga dianggap valid
	rootNoTrail := strings.TrimSuffix(root, "\\")
	return path == rootNoTrail
}

// pathMatchesPrefix mengecek apakah path cocok dengan prefix yang diinginkan
// Memastikan "documents" tidak cocok dengan "documentssomething"
func pathMatchesPrefix(path, prefix string) bool {
	// Normalize dengan backslash dan lowercase
	path = strings.ReplaceAll(strings.ToLower(path), "/", "\\")
	prefix = strings.ReplaceAll(strings.ToLower(prefix), "/", "\\")

	// Tambahkan trailing backslash ke prefix agar check lebih akurat
	if !strings.HasSuffix(prefix, "\\") {
		prefix = prefix + "\\"
	}

	// Check prefix dengan separator
	if strings.HasPrefix(path, prefix) {
		return true
	}

	// Jika path == prefix (tanpa trailing separator), juga cocok
	prefixNoTrail := strings.TrimSuffix(prefix, "\\")
	return path == prefixNoTrail
}
