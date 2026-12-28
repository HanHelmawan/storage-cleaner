//go:build windows

package winsys

import (
	"fmt"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	shell32                 = syscall.NewLazyDLL("shell32.dll")
	procSHFileOperation     = shell32.NewProc("SHFileOperationW")
	procSHEmptyRecycleBin   = shell32.NewProc("SHEmptyRecycleBinW")
)

const (
	foDelete = 3

	fofSilent         = 0x0004
	fofNoConfirmation = 0x0010
	fofAllowUndo      = 0x0040
	fofNoErrorUI      = 0x0400

	sherbNoConfirmation = 0x0001
	sherbNoProgressUI   = 0x0002
	sherbNoSound        = 0x0004
)

// shFileOpStruct adalah SHFILEOPSTRUCTW (64-bit dan 32-bit layout cocok dengan Go).
type shFileOpStruct struct {
	hwnd                  uintptr
	wFunc                 uint32
	pFrom                 *uint16
	pTo                   *uint16
	fFlags                uint16
	fAnyOperationsAborted int32
	hNameMappings         uintptr
	lpszProgressTitle     *uint16
}

// doubleNullUTF16 membuat buffer UTF-16 dengan dua terminator NUL (pFrom SHFileOperation).
func doubleNullUTF16(s string) ([]uint16, error) {
	u, err := windows.UTF16FromString(s)
	if err != nil {
		return nil, err
	}
	return append(u, 0), nil
}

// MoveToRecycleBin memindahkan file atau folder ke Recycle Bin (FOF_ALLOWUNDO).
func MoveToRecycleBin(path string) error {
	if path == "" {
		return fmt.Errorf("path kosong")
	}
	from, err := doubleNullUTF16(path)
	if err != nil {
		return fmt.Errorf("path tidak valid: %w", err)
	}

	op := shFileOpStruct{
		wFunc:  foDelete,
		pFrom:  &from[0],
		fFlags: fofSilent | fofNoConfirmation | fofNoErrorUI | fofAllowUndo,
	}

	ret, _, _ := procSHFileOperation.Call(uintptr(unsafe.Pointer(&op)))
	if ret != 0 {
		return fmt.Errorf("SHFileOperation gagal (kode 0x%x): %s", ret, path)
	}
	if op.fAnyOperationsAborted != 0 {
		return fmt.Errorf("operasi dibatalkan: %s", path)
	}
	return nil
}

// EmptyRecycleBin mengosongkan Recycle Bin. drive kosong berarti semua drive.
func EmptyRecycleBin(drive string) error {
	var root *uint16
	if drive != "" {
		u, err := syscall.UTF16PtrFromString(drive)
		if err != nil {
			return fmt.Errorf("drive tidak valid: %w", err)
		}
		root = u
	}
	flags := uintptr(sherbNoConfirmation | sherbNoProgressUI | sherbNoSound)
	ret, _, _ := procSHEmptyRecycleBin.Call(0, uintptr(unsafe.Pointer(root)), flags)
	// S_OK (0) atau S_FALSE (1, sudah kosong) dianggap sukses.
	if ret != 0 && ret != 1 {
		return fmt.Errorf("SHEmptyRecycleBin gagal (kode 0x%x)", ret)
	}
	return nil
}
