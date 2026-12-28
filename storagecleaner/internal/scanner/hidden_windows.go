//go:build windows

package scanner

import (
	"strings"

	"golang.org/x/sys/windows"
)

// IsHidden mendeteksi file tersembunyi dari atribut Hidden/System Windows,
// ditambah konvensi dotfile gaya Unix.
func IsHidden(name, fullPath string) bool {
	if strings.HasPrefix(name, ".") {
		return true
	}
	p, err := windows.UTF16PtrFromString(fullPath)
	if err != nil {
		return false
	}
	attrs, err := windows.GetFileAttributes(p)
	if err != nil {
		return false
	}
	return attrs&windows.FILE_ATTRIBUTE_HIDDEN != 0 || attrs&windows.FILE_ATTRIBUTE_SYSTEM != 0
}

func isHidden(name, fullPath string) bool {
	return IsHidden(name, fullPath)
}
