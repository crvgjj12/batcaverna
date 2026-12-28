//go:build windows

package main

import (
	"os"
	"syscall"
	"unsafe"
)

var (
	kernel32               = syscall.NewLazyDLL("kernel32.dll")
	procGetDiskFreeSpaceEx = kernel32.NewProc("GetDiskFreeSpaceExW")
)

func espacoLivre(pasta string) (livre, total uint64) {
	p := pasta
	for {
		if _, err := os.Stat(p); err == nil {
			break
		}
		mae := pastaMae(p)
		if mae == "" || mae == p {
			return 0, 0
		}
		p = mae
	}
	ptr, err := syscall.UTF16PtrFromString(p)
	if err != nil {
		return 0, 0
	}
	var livreBytes, totalBytes, totalLivre uint64
	r1, _, _ := procGetDiskFreeSpaceEx.Call(
		uintptr(unsafe.Pointer(ptr)),
		uintptr(unsafe.Pointer(&livreBytes)),
		uintptr(unsafe.Pointer(&totalBytes)),
		uintptr(unsafe.Pointer(&totalLivre)),
	)
	if r1 == 0 {
		return 0, 0
	}
	return livreBytes, totalBytes
}

func pastaMae(p string) string {
	i := len(p) - 1
	for i >= 0 && (p[i] == '\\' || p[i] == '/') {
		i--
	}
	for i >= 0 && p[i] != '\\' && p[i] != '/' {
		i--
	}
	if i < 0 {
		return ""
	}
	if i == 2 && len(p) > 1 && p[1] == ':' {
		return p[:3]
	}
	return p[:i]
}
