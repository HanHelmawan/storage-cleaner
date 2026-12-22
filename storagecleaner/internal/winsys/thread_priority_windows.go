//go:build windows

package winsys

import (
	"fmt"
	"runtime"
	"syscall"

	"golang.org/x/sys/windows"
)

var (
	kernel32           = syscall.NewLazyDLL("kernel32.dll")
	procSetThreadPriority = kernel32.NewProc("SetThreadPriority")
)

// SetLowThreadPriority locks the goroutine to an OS thread and sets it to below-normal priority
// to prevent UI stall during heavy I/O. Must be called from the worker goroutine.
func SetLowThreadPriority() error {
	// Lock this goroutine to the current OS thread
	runtime.LockOSThread()

	// Get current thread handle
	handle, err := windows.GetCurrentThread()
	if err != nil {
		return fmt.Errorf("GetCurrentThread: %w", err)
	}

	// THREAD_PRIORITY_BELOW_NORMAL = -1
	// Cast -1 as int32 first, then to uintptr
	priority := int32(-1)

	// Call SetThreadPriority(hThread, THREAD_PRIORITY_BELOW_NORMAL)
	ret, _, err := procSetThreadPriority.Call(uintptr(handle), uintptr(priority))
	if ret == 0 {
		return fmt.Errorf("SetThreadPriority: %w", err)
	}

	return nil
}

// RestoreThreadPriority restores normal thread priority and unlocks the OS thread.
func RestoreThreadPriority() error {
	// Restore to normal priority
	const THREAD_PRIORITY_NORMAL = 0

	handle, err := windows.GetCurrentThread()
	if err != nil {
		return fmt.Errorf("GetCurrentThread: %w", err)
	}

	ret, _, err := procSetThreadPriority.Call(uintptr(handle), uintptr(THREAD_PRIORITY_NORMAL))
	if ret == 0 {
		return fmt.Errorf("SetThreadPriority restore: %w", err)
	}

	// Unlock OS thread
	runtime.UnlockOSThread()

	return nil
}

