//go:build !windows

package scanner

import "strings"

// isHidden fallback untuk platform non-Windows (hanya konvensi dotfile).
func isHidden(name, fullPath string) bool {
	return strings.HasPrefix(name, ".")
}
