//go:build windows

package winsys

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunningProcessesFindsSelf(t *testing.T) {
	name := strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe")
	found := RunningProcesses([]string{name})
	if len(found) == 0 {
		t.Errorf("proses saat ini %q tidak terdeteksi berjalan", name)
	}
	if got := RunningProcesses([]string{"proses-yang-pasti-tidak-ada-xyz123"}); len(got) != 0 {
		t.Errorf("proses tidak ada terdeteksi: %v", got)
	}
}

func TestDoubleNullUTF16(t *testing.T) {
	buf, err := doubleNullUTF16(`C:\Temp`)
	if err != nil {
		t.Fatalf("doubleNullUTF16: %v", err)
	}
	if len(buf) < 3 || buf[len(buf)-1] != 0 || buf[len(buf)-2] != 0 {
		t.Errorf("buffer tidak diakhiri dua NUL: %v", buf)
	}
}
