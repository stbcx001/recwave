package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	comdlg32             = windows.NewLazySystemDLL("comdlg32.dll")
	procGetOpenFileNameW = comdlg32.NewProc("GetOpenFileNameW")
	procGetSaveFileNameW = comdlg32.NewProc("GetSaveFileNameW")
	shell32              = windows.NewLazySystemDLL("shell32.dll")
	procShellExecuteW    = shell32.NewProc("ShellExecuteW")
)

// openFileName 对应 Win32 OPENFILENAMEW 结构。
type openFileName struct {
	lStructSize       uint32
	hwndOwner         windows.Handle
	hInstance         windows.Handle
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
	pvReserved        unsafe.Pointer
	dwReserved        uint32
	flagsEx           uint32
}

const (
	ofnOverwritePrompt = 0x00000002
	ofnNoChangeDir     = 0x00000008
	ofnPathMustExist   = 0x00000800
	ofnFileMustExist   = 0x00001000
	ofnExplorer        = 0x00080000
)

func utf16Ptr(s string) *uint16 {
	if s == "" {
		return nil
	}
	p, _ := windows.UTF16PtrFromString(s)
	return p
}

func commonFileDialog(save bool, title, initialDir, defaultName, filter string) (string, error) {
	buf := make([]uint16, 4096)
	if defaultName != "" {
		copy(buf, windows.StringToUTF16(defaultName))
	}
	ofn := openFileName{
		lStructSize:     uint32(unsafe.Sizeof(openFileName{})),
		lpstrFilter:     utf16Ptr(filter),
		nFilterIndex:    1,
		lpstrFile:       &buf[0],
		nMaxFile:        uint32(len(buf)),
		lpstrInitialDir: utf16Ptr(initialDir),
		lpstrTitle:      utf16Ptr(title),
		flags:           ofnExplorer | ofnNoChangeDir | ofnPathMustExist,
	}
	if save {
		ofn.flags |= ofnOverwritePrompt
		r, _, _ := procGetSaveFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
		if r == 0 {
			return "", nil
		}
	} else {
		ofn.flags |= ofnFileMustExist
		r, _, _ := procGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
		if r == 0 {
			return "", nil
		}
	}
	return windows.UTF16ToString(buf), nil
}

// pickCfgFile 打开文件选择对话框，选择 COMTRADE .cfg 文件。
func pickCfgFile(startDir string) (string, error) {
	filter := "COMTRADE 录波配置文件 (*.cfg)\x00*.cfg\x00所有文件 (*.*)\x00*.*\x00\x00"
	p, err := commonFileDialog(false, "选择录波文件 (.cfg)", startDir, "", filter)
	if err != nil {
		return "", err
	}
	if p != "" && !strings.EqualFold(filepath.Ext(p), ".cfg") {
		return "", fmt.Errorf("请选择 .cfg 格式的 COMTRADE 配置文件")
	}
	return p, nil
}

// saveFileDialog 打开保存对话框。
func saveFileDialog(title, startDir, defaultName, filter string) (string, error) {
	return commonFileDialog(true, title, startDir, defaultName, filter)
}

// openWithShell 用系统默认程序打开文件或文件夹。
func openWithShell(path string) {
	p := utf16Ptr(path)
	op := utf16Ptr("open")
	_, _, _ = procShellExecuteW.Call(0, uintptr(unsafe.Pointer(op)), uintptr(unsafe.Pointer(p)), 0, 0, 1)
}
