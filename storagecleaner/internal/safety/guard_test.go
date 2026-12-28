package safety

import (
	"strings"
	"testing"
)

func TestGuardNormalizePath(t *testing.T) {
	g := NewGuard()

	tests := []struct {
		name    string
		path    string
		wantErr bool
	}{
		{"valid path", "C:\\Users\\test\\file.txt", false},
		{"valid path lowercase", "c:\\users\\test\\file.txt", false},
		{"valid path uppercase", "C:\\USERS\\TEST\\FILE.TXT", false},
		{"valid path with forward slash", "C:/Users/test/file.txt", false},
		{"empty path", "", true},
		{"relative path", "Users\\test", true},
		{"relative path with dot", ".\\file", true},
		{"no drive", "\\test\\file", true},
		{"only drive", "C:", true},
		{"drive with backslash only", "C:\\", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := g.normalizePath(tt.path)
			if (err != nil) != tt.wantErr {
				t.Errorf("got error %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestGuardProtectedPaths(t *testing.T) {
	g := NewGuard()
	
	// Get actual user profile path untuk test
	userProfile := getUserProfilePath()
	systemDrive := getSystemDrive()

	tests := []struct {
		name       string
		path       string
		wantStatus string
		wantErr    bool
	}{
		// === Windows system (protected) ===
		{name: "windows system32", path: systemDrive + "\\Windows\\System32\\file.txt", wantStatus: "protected", wantErr: false},
		{name: "windows system32 lower", path: strings.ToLower(systemDrive) + "\\windows\\system32\\file.txt", wantStatus: "protected", wantErr: false},
		{name: "windows syswow64", path: systemDrive + "\\Windows\\SysWOW64\\file.txt", wantStatus: "protected", wantErr: false},
		{name: "program files", path: systemDrive + "\\Program Files\\App\\app.exe", wantStatus: "protected", wantErr: false},
		{name: "program files x86", path: systemDrive + "\\Program Files (x86)\\App\\app.exe", wantStatus: "protected", wantErr: false},
		{name: "programdata microsoft", path: systemDrive + "\\ProgramData\\Microsoft\\Search\\file.txt", wantStatus: "protected", wantErr: false},

		// === User profile specific protected folders (dynamic with actual profile) ===
		{name: "documents", path: userProfile + "\\Documents\\file.txt", wantStatus: "protected", wantErr: false},
		{name: "documents lowercase", path: strings.ToLower(userProfile) + "\\documents\\file.txt", wantStatus: "protected", wantErr: false},
		{name: "desktop", path: userProfile + "\\Desktop\\shortcut.lnk", wantStatus: "protected", wantErr: false},
		{name: "pictures", path: userProfile + "\\Pictures\\photo.jpg", wantStatus: "protected", wantErr: false},
		{name: "videos", path: userProfile + "\\Videos\\movie.mp4", wantStatus: "protected", wantErr: false},

		// === OneDrive ===
		{name: "onedrive basic", path: userProfile + "\\OneDrive\\file.txt", wantStatus: "protected", wantErr: false},
		{name: "onedrive business", path: userProfile + "\\OneDrive - Company\\file.txt", wantStatus: "protected", wantErr: false},

		// === Safe targets (allowed del) ===
		{name: "windows temp contents", path: systemDrive + "\\Windows\\Temp\\file.txt", wantStatus: "safe", wantErr: false},
		{name: "windows temp subfolder", path: systemDrive + "\\Windows\\Temp\\subfolder\\file.txt", wantStatus: "safe", wantErr: false},
		{name: "wer reporting", path: systemDrive + "\\ProgramData\\Microsoft\\Windows\\WER\\file.txt", wantStatus: "safe", wantErr: false},

		// === Safe paths (outside protected) ===
		{name: "user appdata local", path: userProfile + "\\AppData\\Local\\npm-cache\\file.txt", wantStatus: "safe", wantErr: false},
		{name: "user appdata roaming", path: userProfile + "\\AppData\\Roaming\\Code\\Cache\\file.txt", wantStatus: "safe", wantErr: false},
		{name: "user generic folder", path: userProfile + "\\MyFolder\\file.txt", wantStatus: "safe", wantErr: false},

		// === System volumes (protected) ===
		{name: "recycle bin", path: systemDrive + "\\$Recycle.Bin\\S-1-5-21\\file.txt", wantStatus: "protected", wantErr: false},
		{name: "system volume info", path: systemDrive + "\\System Volume Information\\MftMirr", wantStatus: "protected", wantErr: false},

		// === Game folders (protected) ===
		{name: "steam program files", path: systemDrive + "\\Program Files\\Steam\\steamapps\\file.txt", wantStatus: "protected", wantErr: false},
		{name: "epic games", path: systemDrive + "\\Program Files\\Epic Games\\Fortnite\\file.txt", wantStatus: "protected", wantErr: false},
		{name: "battle.net x86", path: systemDrive + "\\Program Files (x86)\\Battle.net\\Battle.net.exe", wantStatus: "protected", wantErr: false},
		{name: "riot games", path: systemDrive + "\\Riot Games\\VALORANT\\live.exe", wantStatus: "protected", wantErr: false},
		{name: "gog games", path: systemDrive + "\\GOG Games\\Game\\game.exe", wantStatus: "protected", wantErr: false},

		// === Dev folders (protected) ===
		{name: "source folder", path: userProfile + "\\source\\project\\file.txt", wantStatus: "protected", wantErr: false},
		{name: "src folder", path: userProfile + "\\src\\main.go", wantStatus: "protected", wantErr: false},

		// === VS Code (protected) ===
		{name: "vscode extensions", path: userProfile + "\\.vscode\\extensions\\plugin\\file.txt", wantStatus: "protected", wantErr: false},
		{name: "vscode user settings", path: userProfile + "\\AppData\\Roaming\\Code\\User\\settings.json", wantStatus: "protected", wantErr: false},

		// === Browser data (protected) vs cache (safe) ===
		{name: "chrome user data", path: userProfile + "\\AppData\\Local\\Google\\Chrome\\User Data\\Default\\Login Data", wantStatus: "protected", wantErr: false},
		{name: "chrome bookmarks", path: userProfile + "\\AppData\\Local\\Google\\Chrome\\User Data\\Default\\Bookmarks", wantStatus: "protected", wantErr: false},
		{name: "chrome cache allowed", path: userProfile + "\\AppData\\Local\\Google\\Chrome\\User Data\\Default\\Cache\\data_0", wantStatus: "safe", wantErr: false},
		{name: "chrome code cache allowed", path: userProfile + "\\AppData\\Local\\Google\\Chrome\\User Data\\Default\\Code Cache\\js\\a", wantStatus: "safe", wantErr: false},
		{name: "chrome gpu cache allowed", path: userProfile + "\\AppData\\Local\\Google\\Chrome\\User Data\\Default\\GPUCache\\data_1", wantStatus: "safe", wantErr: false},
		{name: "edge user data", path: userProfile + "\\AppData\\Local\\Microsoft\\Edge\\User Data\\Default\\Login Data", wantStatus: "protected", wantErr: false},
		{name: "edge cache allowed", path: userProfile + "\\AppData\\Local\\Microsoft\\Edge\\User Data\\Default\\Cache\\data_0", wantStatus: "safe", wantErr: false},
		{name: "firefox profile", path: userProfile + "\\AppData\\Roaming\\Mozilla\\Firefox\\Profiles\\file.txt", wantStatus: "protected", wantErr: false},

		// === Akar profil & Users (exact match) ===
		{name: "users root exact", path: systemDrive + "\\Users", wantStatus: "protected", wantErr: false},
		{name: "user profile root exact", path: userProfile, wantStatus: "protected", wantErr: false},
		{name: "saved games", path: userProfile + "\\Saved Games\\save.dat", wantStatus: "protected", wantErr: false},
		{name: "contacts", path: userProfile + "\\Contacts\\a.contact", wantStatus: "protected", wantErr: false},
		{name: "windowsapps", path: systemDrive + "\\Program Files\\WindowsApps\\pkg\\app.exe", wantStatus: "protected", wantErr: false},
		{name: "dumpstack sys file", path: systemDrive + "\\DumpStack.log.tmp", wantStatus: "protected", wantErr: false},
		{name: "pagefile sys", path: systemDrive + "\\pagefile.sys", wantStatus: "protected", wantErr: false},
		{name: "hiberfil sys", path: systemDrive + "\\hiberfil.sys", wantStatus: "protected", wantErr: false},
		{name: "swapfile sys", path: systemDrive + "\\swapfile.sys", wantStatus: "protected", wantErr: false},
		{name: "ssh keys", path: userProfile + "\\.ssh\\id_ed25519", wantStatus: "protected", wantErr: false},
		{name: "gnupg keys", path: userProfile + "\\.gnupg\\secring.gpg", wantStatus: "protected", wantErr: false},
		{name: "aws credentials", path: userProfile + "\\.aws\\credentials", wantStatus: "protected", wantErr: false},
		{name: "kube config", path: userProfile + "\\.kube\\config", wantStatus: "protected", wantErr: false},
		{name: "minecraft saves", path: userProfile + "\\AppData\\Roaming\\.minecraft\\saves\\world", wantStatus: "protected", wantErr: false},

		// === Traversal escape out of allowed folder ===
		{name: "temp dotdot to system32", path: systemDrive + "\\Windows\\Temp\\..\\System32\\cmd.exe", wantStatus: "protected", wantErr: false},
		{name: "chrome cache dotdot to login data", path: userProfile + "\\AppData\\Local\\Google\\Chrome\\User Data\\Default\\Cache\\..\\Login Data", wantStatus: "protected", wantErr: false},

		// === Non-system drive protection (D:, E:) ===
		{name: "d drive windows", path: "D:\\Windows\\System32\\a.dll", wantStatus: "protected", wantErr: false},
		{name: "d drive games", path: "D:\\Games\\MyGame\\game.exe", wantStatus: "protected", wantErr: false},
		{name: "d drive steamlibrary", path: "D:\\SteamLibrary\\steamapps\\app.acf", wantStatus: "protected", wantErr: false},
		{name: "d drive xboxgames", path: "D:\\XboxGames\\Game\\a.exe", wantStatus: "protected", wantErr: false},
		{name: "d drive documents", path: "D:\\Documents\\skripsi.docx", wantStatus: "protected", wantErr: false},
		{name: "d drive src", path: "D:\\src\\main.go", wantStatus: "protected", wantErr: false},
		{name: "d drive pagefile", path: "D:\\pagefile.sys", wantStatus: "protected", wantErr: false},

		// === Edge cases ===
		{name: "other drive d", path: "D:\\Data\\file.txt", wantStatus: "safe", wantErr: false},
		{name: "other drive e", path: "E:\\External\\file.txt", wantStatus: "safe", wantErr: false},
		{name: "unc path rejected", path: "\\\\server\\share\\file.txt", wantStatus: "", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, err := g.Status(tt.path)
			if (err != nil) != tt.wantErr {
				t.Errorf("got error %v, want %v", err, tt.wantErr)
			}
			if status != tt.wantStatus {
				t.Errorf("got status %q, want %q", status, tt.wantStatus)
			}
		})
	}
}

func TestGuardTestRoot(t *testing.T) {
	g := NewGuardWithTestRoot("D:\\testdata")

	tests := []struct {
		name    string
		path    string
		wantErr bool
	}{
		// === Inside test root ===
		{"inside test root", "D:\\testdata\\Temp", false},
		{"inside test root file", "D:\\testdata\\Temp\\file.txt", false},
		{"inside test root deep", "D:\\testdata\\AppData\\Local\\Cache\\file.txt", false},
		{"inside test root lower", "d:\\testdata\\file.txt", false},

		// === Outside test root (must reject) ===
		{"outside test root c drive", "C:\\Windows", true},
		{"outside test root e drive", "E:\\other", true},
		{"outside test root sibling", "D:\\testdata_evil\\file.txt", true},
		{"outside test root partial match", "D:\\testdata2\\file.txt", true},
		{"outside test root no separator", "D:\\testdatafile.txt", true},
		{"outside test root dotdot traversal", "D:\\testdata\\..\\secret\\file.txt", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := g.Check(tt.path)
			if (err != nil) != tt.wantErr {
				t.Errorf("got error %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestPathIsUnderRoot(t *testing.T) {
	tests := []struct {
		name     string
		path     string
		root     string
		wantBool bool
	}{
		{"simple inside", "D:\\testdata\\file.txt", "D:\\testdata", true},
		{"exact match", "D:\\testdata", "D:\\testdata", true},
		{"sibling not under", "D:\\testdata_evil\\file.txt", "D:\\testdata", false},
		{"partial match not under", "D:\\testdatafile.txt", "D:\\testdata", false},
		{"case insensitive", "d:\\testdata\\file.txt", "D:\\TESTDATA", true},
		{"forward slash handling", "D:/testdata/file.txt", "D:\\testdata", true},
		{"deep nesting", "D:\\testdata\\a\\b\\c\\file.txt", "D:\\testdata", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := pathIsUnderRoot(tt.path, tt.root)
			if got != tt.wantBool {
				t.Errorf("pathIsUnderRoot(%q, %q) = %v, want %v", tt.path, tt.root, got, tt.wantBool)
			}
		})
	}
}

func TestPathMatchesPrefix(t *testing.T) {
	tests := []struct {
		name     string
		path     string
		prefix   string
		wantBool bool
	}{
		{"exact match", "C:\\Windows", "C:\\Windows", true},
		{"prefix with separator", "C:\\Windows\\System32", "C:\\Windows", true},
		{"documents match", "C:\\Users\\test\\Documents\\file.txt", "C:\\Users\\test\\Documents", true},
		{"partial no separator", "C:\\Windowsx\\file.txt", "C:\\Windows", false},
		{"similar prefix reject", "C:\\Windows.old\\file.txt", "C:\\Windows", false},
		{"case insensitive", "c:\\windows\\system32", "C:\\WINDOWS", true},
		{"forward slash", "C:/Windows/System32", "C:\\Windows", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := pathMatchesPrefix(tt.path, tt.prefix)
			if got != tt.wantBool {
				t.Errorf("pathMatchesPrefix(%q, %q) = %v, want %v", tt.path, tt.prefix, got, tt.wantBool)
			}
		})
	}
}
