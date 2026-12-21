//go:build windows

package app

import (
	"syscall"
	"unsafe"
)

var (
	shell32DLL         = syscall.NewLazyDLL("shell32.dll")
	procShellExecuteW  = shell32DLL.NewProc("ShellExecuteW")
	comdlg32DLL        = syscall.NewLazyDLL("comdlg32.dll")
	procGetOpenFileNmW = comdlg32DLL.NewProc("GetOpenFileNameW")
)

const (
	swShowNormal     = 1
	ofnPathMustExist = 0x00000800
	ofnFileMustExist = 0x00001000
	ofnNoChangeDir   = 0x00000008
	ofnExplorer      = 0x00080000
)

type openFileNameW struct {
	lStructSize       uint32
	hwndOwner         uintptr
	hInstance         uintptr
	lpstrFilter       *uint16
	lpstrCustomFilter *uint16
	nMaxCustFilter    uint32
	nFilterIndex      uint32
	lpstrFile         *uint16
	nMaxFile          uint32
	lpstrFileTitle    *uint16
	nMaxFileTitle     uint32
	lpstrInitialDir   *uint16
	lpstrTitle        *uint16
	flags             uint32
	nFileOffset       uint16
	nFileExtension    uint16
	lpstrDefExt       *uint16
	lCustData         uintptr
	lpfnHook          uintptr
	lpTemplateName    *uint16
	pvReserved        uintptr
	dwReserved        uint32
	flagsEx           uint32
}

func openBrowserURL(rawURL string) error {
	if rawURL == "" {
		return nil
	}
	verb, err := syscall.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	target, err := syscall.UTF16PtrFromString(rawURL)
	if err != nil {
		return err
	}
	r, _, callErr := procShellExecuteW.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(target)), 0, 0, swShowNormal)
	if r <= 32 {
		return callErr
	}
	return nil
}

func pickSubtitleFile() (string, error) {
	// Double-NUL terminated filter string required by GetOpenFileNameW.
	filterUTF16 := []uint16{}
	appendUTF16 := func(s string) {
		u, _ := syscall.UTF16FromString(s)
		filterUTF16 = append(filterUTF16, u...)
	}
	appendUTF16("Subtitle Files (*.srt;*.vtt)")
	appendUTF16("*.srt;*.vtt")
	appendUTF16("All Files (*.*)")
	appendUTF16("*.*")
	filterUTF16 = append(filterUTF16, 0)

	title, _ := syscall.UTF16PtrFromString("انتخاب فایل زیرنویس (.srt / .vtt)")
	buf := make([]uint16, 1024)

	var ofn openFileNameW
	ofn.lStructSize = uint32(unsafe.Sizeof(ofn))
	ofn.lpstrFilter = &filterUTF16[0]
	ofn.nFilterIndex = 1
	ofn.lpstrFile = &buf[0]
	ofn.nMaxFile = uint32(len(buf))
	ofn.lpstrTitle = title
	ofn.flags = ofnPathMustExist | ofnFileMustExist | ofnNoChangeDir | ofnExplorer

	r, _, _ := procGetOpenFileNmW.Call(uintptr(unsafe.Pointer(&ofn)))
	if r == 0 {
		// User cancelled dialog or no file selected.
		return "", nil
	}
	return syscall.UTF16ToString(buf), nil
}
