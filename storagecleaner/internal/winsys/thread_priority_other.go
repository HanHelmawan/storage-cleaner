//go:build !windows

package winsys

// SetLowThreadPriority is a no-op on non-Windows platforms.
func SetLowThreadPriority() error {
	return nil
}

// RestoreThreadPriority is a no-op on non-Windows platforms.
func RestoreThreadPriority() error {
	return nil
}
