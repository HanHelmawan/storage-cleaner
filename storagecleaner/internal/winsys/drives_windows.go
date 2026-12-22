//go:build windows

package winsys

import (
	"fmt"
	"syscall"
	"unsafe"

	"storagecleaner/internal/model"
)

var (
	kernel32                 = syscall.NewLazyDLL("kernel32.dll")
	procGetDiskFreeSpaceEx   = kernel32.NewProc("GetDiskFreeSpaceExW")
	procGetDriveType         = kernel32.NewProc("GetDriveTypeW")
	procGetVolumeInformation = kernel32.NewProc("GetVolumeInformationW")
)

const driveFixed = 3 // DRIVE_FIXED

// GetDrives mengembalikan daftar drive fixed di sistem Windows
func GetDrives() ([]model.DriveInfo, error) {
	var drives []model.DriveInfo

	// Enumerate drive C-Z
	for drive := 'C'; drive <= 'Z'; drive++ {
		letter := string(rune(drive))
		path := letter + ":\\"

		pathPtr, err := syscall.UTF16PtrFromString(path)
		if err != nil {
			continue
		}

		// Hanya drive fixed (bukan network, USB, CD-ROM)
		driveType, _, _ := procGetDriveType.Call(uintptr(unsafe.Pointer(pathPtr)))
		if driveType != driveFixed {
			continue
		}

		freeBytesUser := int64(0)
		totalBytes := int64(0)
		freeBytes := int64(0)

		// Call GetDiskFreeSpaceEx
		ret, _, _ := procGetDiskFreeSpaceEx.Call(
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

		label, fileSystem := getVolumeInfo(path)
		if label == "" {
			label = "Disk Lokal"
		}

		drives = append(drives, model.DriveInfo{
			Letter:      letter,
			Label:       label,
			FileSystem:  fileSystem,
			TotalBytes:  totalBytes,
			UsedBytes:   usedBytes,
			FreeBytes:   freeBytes,
			UsedPercent: usedPercent,
			Status:      status,
		})
	}

	if len(drives) == 0 {
		return nil, fmt.Errorf("no fixed drives found")
	}

	return drives, nil
}

// getVolumeInfo membaca label volume dan nama filesystem dari Windows.
func getVolumeInfo(root string) (label, fileSystem string) {
	pathPtr, err := syscall.UTF16PtrFromString(root)
	if err != nil {
		return "", ""
	}

	var volumeName [256]uint16
	var fsName [256]uint16
	var serialNumber, maxComponentLength, fsFlags uint32

	ret, _, _ := procGetVolumeInformation.Call(
		uintptr(unsafe.Pointer(pathPtr)),
		uintptr(unsafe.Pointer(&volumeName[0])),
		uintptr(len(volumeName)),
		uintptr(unsafe.Pointer(&serialNumber)),
		uintptr(unsafe.Pointer(&maxComponentLength)),
		uintptr(unsafe.Pointer(&fsFlags)),
		uintptr(unsafe.Pointer(&fsName[0])),
		uintptr(len(fsName)),
	)
	if ret == 0 {
		return "", ""
	}

	return syscall.UTF16ToString(volumeName[:]), syscall.UTF16ToString(fsName[:])
}
