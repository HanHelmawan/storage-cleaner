//go:build windows

package winsys

import (
	"fmt"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// listProcessNames mengembalikan nama executable semua proses yang sedang berjalan.
func listProcessNames() ([]string, error) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, fmt.Errorf("snapshot proses: %w", err)
	}
	defer windows.CloseHandle(snapshot)

	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	if err := windows.Process32First(snapshot, &entry); err != nil {
		return nil, fmt.Errorf("baca proses pertama: %w", err)
	}

	var names []string
	for {
		names = append(names, windows.UTF16ToString(entry.ExeFile[:]))
		if err := windows.Process32Next(snapshot, &entry); err != nil {
			if err == windows.ERROR_NO_MORE_FILES {
				break
			}
			return names, fmt.Errorf("baca proses berikutnya: %w", err)
		}
	}
	return names, nil
}

// normalizeProcName menormalkan nama proses: huruf kecil, tanpa akhiran .exe.
func normalizeProcName(name string) string {
	n := strings.ToLower(strings.TrimSpace(name))
	return strings.TrimSuffix(n, ".exe")
}

// RunningProcesses mengembalikan subset dari names yang sedang berjalan.
func RunningProcesses(names []string) []string {
	if len(names) == 0 {
		return nil
	}
	procs, err := listProcessNames()
	if err != nil {
		return nil
	}
	running := make(map[string]bool, len(procs))
	for _, p := range procs {
		running[normalizeProcName(p)] = true
	}

	var found []string
	seen := make(map[string]bool)
	for _, name := range names {
		key := normalizeProcName(name)
		if key == "" || seen[key] {
			continue
		}
		if running[key] {
			seen[key] = true
			found = append(found, name)
		}
	}
	return found
}

// IsProcessRunning mengecek apakah satu proses dengan nama itu sedang berjalan.
func IsProcessRunning(name string) bool {
	return len(RunningProcesses([]string{name})) > 0
}
