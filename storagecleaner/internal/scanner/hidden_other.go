//go:build !windows

package scanner

import "strings"

// IsHidden fallback untuk platform non-Windows (hanya konvensi dotfile).
func IsHidden(name, fullPath string) bool {
	return strings.HasPrefix(name, ".")
}

func isHidden(name, fullPath string) bool {
	return IsHidden(name, fullPath)
}
