// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package platform

import (
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

var (
	procEnumWindows       = modUser32.NewProc("EnumWindows")
	procIsWindowVisible   = modUser32.NewProc("IsWindowVisible")
	procGetWindowTextW    = modUser32.NewProc("GetWindowTextW")
	procGetWindowTextLenW = modUser32.NewProc("GetWindowTextLengthW")
	enumMu                sync.Mutex
	enumTitles            []string
	enumCallback          uintptr
	enumOnce              sync.Once
	spotifyPID            uint32
)

// processName liefert den Dateinamen der EXE eines Prozesses ("" bei Fehler).
func processName(pid uint32) string {
	h, _ := call(procOpenProcess, processQueryLimitedInformation, 0, uintptr(pid))
	if h == 0 {
		return ""
	}
	defer syscall.CloseHandle(syscall.Handle(h))
	buf := make([]uint16, 1024)
	size := uint32(len(buf))
	if r1, _ := call(procQueryFullProcessImageName, h, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size))); r1 == 0 {
		return ""
	}
	return filepath.Base(syscall.UTF16ToString(buf[:size]))
}

// enumProc sammelt die Titel sichtbarer Fenster von Spotify.exe (unter enumMu aufgerufen).
func enumProc(hwnd, _ uintptr) uintptr {
	if v, _ := call(procIsWindowVisible, hwnd); v == 0 {
		return 1
	}
	var pid uint32
	call(procGetWindowThreadProcessID, hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 {
		return 1
	}
	if pid != spotifyPID {
		if !strings.EqualFold(processName(pid), "Spotify.exe") {
			return 1
		}
		spotifyPID = pid
	}
	n, _ := call(procGetWindowTextLenW, hwnd)
	if n == 0 || n > 1024 {
		return 1
	}
	buf := make([]uint16, n+1)
	call(procGetWindowTextW, hwnd, uintptr(unsafe.Pointer(&buf[0])), n+1)
	if t := strings.TrimSpace(syscall.UTF16ToString(buf)); t != "" {
		enumTitles = append(enumTitles, t)
	}
	return 1
}

// NowPlaying liest den Fenstertitel der Spotify-Desktop-App: während der Wiedergabe
// „Künstler - Titel“, pausiert „Spotify“, „Spotify Premium“ oder „Spotify Free“.
func (w *winPlatform) NowPlaying() (string, bool, error) {
	if err := procEnumWindows.Find(); err != nil {
		return "", false, fail("Fenster auflisten", err)
	}
	enumOnce.Do(func() { enumCallback = syscall.NewCallback(enumProc) })
	enumMu.Lock()
	defer enumMu.Unlock()
	enumTitles = enumTitles[:0]
	call(procEnumWindows, enumCallback, 0)
	for _, t := range enumTitles {
		if strings.Contains(t, " - ") {
			return t, true, nil
		}
	}
	return "", false, nil
}
