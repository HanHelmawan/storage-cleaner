package safety

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Guard mengvalidasi path terhadap daftar terlarang dan aturan keamanan.
// Disimpan sebagai singleton untuk satu sesi scan dengan mode uji opsional.
type Guard struct {
	testRoot string // Jika diisi, hanya path di dalam folder ini yang diizinkan
	envMap   map[string]string // Untuk mode uji: mapping lingkungan virtual
}

// NewGuard membuat guard baru. Jika testRoot tidak kosong, aktifkan mode uji.
func NewGuard(testRoot string, envMap map[string]string) *Guard {
	g := &Guard{
		testRoot: testRoot,
		envMap:   envMap,
	}
	if g.testRoot != "" {
		g.testRoot = normalizePath(g.testRoot)
	}
	return g
}

// normalizePath mengonversi path ke bentuk normal (clean, lowercase, full path).
func normalizePath(p string) string {
	if p == "" {
		return ""
	}
	// Gunakan filepath.Abs untuk konversi relatif ke absolut
	abs, err := filepath.Abs(p)
	if err != nil {
		return ""
	}
	// Clean untuk menghapus .. dan .
	clean := filepath.Clean(abs)
	// Lowercase untuk perbandingan case-insensitive
	return strings.ToLower(clean)
}

// Check memvalidasi path. Kembalikan error jika path terlarang.
// Validation order: normalisasi → panjang min → mode uji → pengecualian eksplisit → daftar terlarang.
func (g *Guard) Check(p string) error {
	if p == "" {
		return fmt.Errorf("path kosong")
	}

	norm := normalizePath(p)
	if norm == "" {
		return fmt.Errorf("path tidak valid: %q", p)
	}

	// Path terlalu pendek (hanya drive letter atau root)
	if len(norm) <= 3 {
		return fmt.Errorf("path terlalu pendek: %q", p)
	}

	// Tolak path berisi .. (updir) setelah normalisasi (defense in depth)
	if strings.Contains(norm, "..") {
		return fmt.Errorf("path tidak boleh berisi ..: %q", p)
	}

	// Mode uji: hanya izinkan path di dalam test-root
	if g.testRoot != "" {
		inTestRoot := norm == g.testRoot || strings.HasPrefix(norm, g.testRoot+string(filepath.Separator))
		if !inTestRoot {
			return fmt.Errorf("mode uji: path %q di luar test-root %q", p, g.testRoot)
		}
		// Dalam test-root, skip check blocked paths karena path virtual tidak ada di sistem real
		return nil
	}

	// Pengecualian eksplisit: path yang boleh dihapus isinya (hanya di mode normal)
	for _, allowed := range allowedPaths() {
		allowedNorm := normalizePath(allowed)
		if allowedNorm == "" {
			continue
		}
		if norm == allowedNorm || strings.HasPrefix(norm, allowedNorm+string(filepath.Separator)) {
			return nil
		}
	}

	// Path exact-match yang terlarang (akar profil, dsb).
	// Ini diblokir HANYA jika path persis sama, bukan prefix,
	// supaya subfolder cache di dalam profil tetap boleh dibersihkan.
	for _, exact := range exactBlockedPaths() {
		exactNorm := normalizePath(exact)
		if exactNorm == "" {
			continue
		}
		if norm == exactNorm {
			return fmt.Errorf("path terlindungi: %q", p)
		}
	}

	// Daftar terlarang: prefix matching (hanya di mode normal)
	for _, blocked := range blockedPaths() {
		blockedNorm := normalizePath(blocked)
		if blockedNorm == "" {
			continue
		}
		if norm == blockedNorm || strings.HasPrefix(norm, blockedNorm+string(filepath.Separator)) {
			return fmt.Errorf("path terlindungi: %q", p)
		}
	}

	return nil
}

// exactBlockedPaths mengembalikan path yang diblokir hanya jika persis sama
// (bukan prefix). Dipakai untuk akar profil pengguna supaya subfolder cache tetap bisa dibersihkan.
func exactBlockedPaths() []string {
	return []string{
		os.Getenv("USERPROFILE"), // Akar profil diblokir
	}
}

// allowedPaths mengembalikan daftar pengecualian eksplisit (path yang boleh dibersihkan).
// Ini adalah whitelist untuk daftar terlarang umum.
func allowedPaths() []string {
	return []string{
		os.Getenv("TEMP"),                                           // User Temp folder
		filepath.Join(os.Getenv("SystemRoot"), "Temp"),              // Windows Temp
		filepath.Join(os.Getenv("ProgramData"), "Microsoft", "Windows", "WER"), // WER reports
	}
}

// blockedPaths mengembalikan daftar path terlarang (prefix matching).
// Diturunkan dari PowerShell Get-ProtectedStatic dan Test-Blocked.
func blockedPaths() []string {
	userHome := os.Getenv("USERPROFILE")
	programFiles := os.Getenv("ProgramFiles")
	programFilesX86 := os.Getenv("ProgramFiles(x86)")
	programData := os.Getenv("ProgramData")
	systemRoot := os.Getenv("SystemRoot")
	appData := os.Getenv("APPDATA")
	localAppData := os.Getenv("LOCALAPPDATA")

	blocked := []string{
		// Global paths (absolute, tidak per-drive)
		systemRoot,
		programFiles,
		programFilesX86,
		filepath.Join(programData, "Microsoft"),
		// Personal folders di dalam USERPROFILE
		filepath.Join(userHome, "Documents"),
		filepath.Join(userHome, "Desktop"),
		filepath.Join(userHome, "Pictures"),
		filepath.Join(userHome, "Downloads"),
		filepath.Join(userHome, "OneDrive"),
		filepath.Join(userHome, "source"),
		filepath.Join(userHome, "src"),
		filepath.Join(userHome, "StudioProjects"),
		filepath.Join(userHome, ".ssh"),
		filepath.Join(userHome, ".vscode", "extensions"),
		// AppData folders (tapi izinkan subfolder cache)
		filepath.Join(appData, "Code", "User"),
		filepath.Join(appData, ".minecraft"),
		filepath.Join(appData, ".tlauncher"),
		filepath.Join(appData, ".local"),
		// Chrome/Edge Login Data spesifik
		filepath.Join(localAppData, "Google", "Chrome", "User Data", "Default", "Login Data"),
		filepath.Join(localAppData, "Microsoft", "Edge", "User Data", "Default", "Login Data"),
	}

	// Per-drive paths (dari drive root C:\, D:\, etc.)
	// Ambil semua drive yang fixed
	drives := getFixedDrives()
	for _, drive := range drives {
		driveRoot := drive + ":"
		blocked = append(blocked,
			filepath.Join(driveRoot, "Windows"),
			filepath.Join(driveRoot, "Program Files"),
			filepath.Join(driveRoot, "Program Files (x86)"),
			filepath.Join(driveRoot, "ProgramData"),
			filepath.Join(driveRoot, "$Recycle.Bin"),
			filepath.Join(driveRoot, "System Volume Information"),
			filepath.Join(driveRoot, "Recovery"),
			filepath.Join(driveRoot, "WindowsApps"),
			filepath.Join(driveRoot, "Games"),
			filepath.Join(driveRoot, "Steam"),
			filepath.Join(driveRoot, "SteamLibrary"),
			filepath.Join(driveRoot, "XboxGames"),
			filepath.Join(driveRoot, "Epic Games"),
			filepath.Join(driveRoot, "Riot Games"),
			filepath.Join(driveRoot, "GOG Games"),
			filepath.Join(driveRoot, "Battle.net"),
			filepath.Join(driveRoot, "Documents"),
			filepath.Join(driveRoot, "Desktop"),
			filepath.Join(driveRoot, "Pictures"),
			filepath.Join(driveRoot, "Saved Games"),
			filepath.Join(driveRoot, "Contacts"),
			filepath.Join(driveRoot, "source"),
			filepath.Join(driveRoot, "src"),
			filepath.Join(driveRoot, "StudioProjects"),
			filepath.Join(driveRoot, "OneDrive"),
			// System files
			filepath.Join(driveRoot, "pagefile.sys"),
			filepath.Join(driveRoot, "hiberfil.sys"),
			filepath.Join(driveRoot, "swapfile.sys"),
			filepath.Join(driveRoot, "DumpStack.log.tmp"),
		)
	}

	// CATATAN: userHome HANYA diblokir jika exact match (di exactBlockedPaths()),
	// bukan prefix, supaya subfolder cache tetap bisa dibersihkan.

	return blocked
}

// getFixedDrives mengembalikan daftar drive fixed (C, D, E, ...).
func getFixedDrives() []string {
	var drives []string
	// Coba C sampai Z
	for i := 'C'; i <= 'Z'; i++ {
		drive := string(i)
		path := drive + ":\\"
		if _, err := os.Stat(path); err == nil {
			drives = append(drives, drive)
		}
	}
	if len(drives) == 0 {
		// Fallback: minimal C:
		drives = []string{"C"}
	}
	return drives
}

// IsTestMode mengembalikan true jika mode uji aktif.
func (g *Guard) IsTestMode() bool {
	return g.testRoot != ""
}

// TestRoot mengembalikan folder root mode uji.
func (g *Guard) TestRoot() string {
	return g.testRoot
}

// EnvMap mengembalikan mapping lingkungan virtual untuk mode uji.
func (g *Guard) EnvMap() map[string]string {
	return g.envMap
}
