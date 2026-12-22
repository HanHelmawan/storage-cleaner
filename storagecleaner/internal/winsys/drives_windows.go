//go:build windows

package winsys

import (
	"fmt"
	"syscall"
	"unsafe"

	"storagecleaner/internal/model"
)

var (
	kernel32            = syscall.NewLazyDLL("kernel32.dll")
	procGetDiskFreeSpaceEx = kernel32.NewProc("GetDiskFreeSpaceExW")
)

// GetDrives mengembalikan daftar drive fixed di sistem Windows
func GetDrives() ([]model.DriveInfo, error) {
	var drives []model.DriveInfo

	// Enumerate drive A-Z
	for drive := 'C'; drive <= 'Z'; drive++ {
		letter := string(rune(drive))
		path := letter + ":\\"

		freeBytesUser := int64(0)
		totalBytes := int64(0)
		freeBytes := int64(0)

		// Call GetDiskFreeSpaceEx
		pathPtr, err := syscall.UTF16PtrFromString(path)
		if err != nil {
			continue
		}
		ret, _, err := procGetDiskFreeSpaceEx.Call(
			uintptr(unsafe.Pointer(pathPtr)),
			uintptr(unsafe.Pointer(&freeBytesUser)),
			uintptr(unsafe.Pointer(&totalBytes)),
			uintptr(unsafe.Pointer(&freeBytes)),
		)

		if ret == 0 {
			// Drive tidak ada atau error; skip
			continue
		}

		usedBytes := totalBytes - freeBytes
		usedPercent := 0.0
		if totalBytes > 0 {
			usedPercent = float64(usedBytes) * 100.0 / float64(totalBytes)
		}

		status := "ok"
		if usedPercent >= 90 {
			status = "critical"
		} else if usedPercent >= 70 {
			status = "warning"
		}

		drive := model.DriveInfo{
			Letter:      letter,
			Label:       letter + ":",
			FileSystem:  "NTFS", // TODO: query actual filesystem
			TotalBytes:  totalBytes,
			UsedBytes:   usedBytes,
			FreeBytes:   freeBytes,
			UsedPercent: usedPercent,
			Status:      status,
		}

		drives = append(drives, drive)
	}

	if len(drives) == 0 {
		return nil, fmt.Errorf("no fixed drives found")
	}

	return drives, nil
}
