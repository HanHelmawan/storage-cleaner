package rules

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExpandEnvPercentVars(t *testing.T) {
	l := NewLoaderWithTestRoot(`D:\fake-root`)

	cases := []struct {
		in   string
		want string
	}{
		{`%TEMP%`, `D:\fake-root\Temp`},
		{`%LOCALAPPDATA%\npm-cache`, `D:\fake-root\AppData\Local\npm-cache`},
		{`%APPDATA%\Code\Cache`, `D:\fake-root\AppData\Roaming\Code\Cache`},
		{`%SystemRoot%\Temp`, `D:\fake-root\Windows\Temp`},
		{`%ProgramData%\Microsoft\Windows\WER`, `D:\fake-root\ProgramData\Microsoft\Windows\WER`},
		{`C:\Static\Path`, `C:\Static\Path`},
	}

	for _, tc := range cases {
		got := l.expandEnv(tc.in)
		if !strings.EqualFold(filepath.Clean(got), filepath.Clean(tc.want)) {
			t.Errorf("expandEnv(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestLoaderWithTestRootLoadsMatchingTargets(t *testing.T) {
	root := t.TempDir()
	// Buat beberapa target folder di profil virtual test-root.
	for _, rel := range []string{
		"Temp",
		filepath.Join("AppData", "Local", "npm-cache"),
		filepath.Join("AppData", "Roaming", "Code", "Cache"),
	} {
		if err := os.MkdirAll(filepath.Join(root, rel), 0o755); err != nil {
			t.Fatalf("MkdirAll: %v", err)
		}
	}

	l := NewLoaderWithTestRoot(root)
	items, err := l.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(items) < 3 {
		t.Fatalf("diharapkan minimal 3 target termuat, dapat %d", len(items))
	}

	// Semua path hasil Load() pada mode test-root HARUS berada di dalam root
	// (path statis host seperti C:\$Recycle.Bin atau C:\WUDownloadCache disaring).
	lowerRoot := strings.ToLower(filepath.Clean(root)) + "\\"
	foundTemp := false
	for _, item := range items {
		for _, p := range item.Paths {
			lp := strings.ToLower(filepath.Clean(p))
			if !strings.HasPrefix(lp, lowerRoot) && lp != strings.TrimSuffix(lowerRoot, "\\") {
				t.Errorf("target %s memuat path di luar test-root: %s", item.ID, p)
			}
		}
		if item.ID == "user-temp" {
			foundTemp = true
		}
	}
	if !foundTemp {
		t.Error("target user-temp tidak termuat")
	}
}
