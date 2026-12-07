// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

//go:build windows

package platform

import (
	"errors"
	"fmt"
	"syscall"
)

// Lazily loaded system DLLs. Nothing is resolved until first use, so a missing
// export surfaces as a normal error instead of a panic.
var (
	modUser32   = syscall.NewLazyDLL("user32.dll")
	modKernel32 = syscall.NewLazyDLL("kernel32.dll")
	modShell32  = syscall.NewLazyDLL("shell32.dll")
	modAdvapi32 = syscall.NewLazyDLL("advapi32.dll")
	modOle32    = syscall.NewLazyDLL("ole32.dll")
	modGdi32    = syscall.NewLazyDLL("gdi32.dll")
)

// call invokes a DLL export. The returned error is the thread's last-error value
// (or a lookup error); it is only meaningful when r1 signals failure, because
// Windows leaves stale values behind after successful calls.
//
// uintptrescapes: arguments of the form uintptr(unsafe.Pointer(p)) keep their
// objects alive and unmoved for the duration of the call, as with LazyProc.Call
// (the unsafe.Pointer rule only covers direct syscall.SyscallN calls otherwise).
//
//go:uintptrescapes
func call(p *syscall.LazyProc, args ...uintptr) (uintptr, error) {
	if err := p.Find(); err != nil {
		return 0, err
	}
	r1, _, e := syscall.SyscallN(p.Addr(), args...)
	if e != 0 {
		return r1, e
	}
	return r1, nil
}

// fail formats a German error message that always wraps the cause when known.
func fail(what string, cause error) error {
	if cause == nil {
		return fmt.Errorf("%s fehlgeschlagen", what)
	}
	return fmt.Errorf("%s fehlgeschlagen: %w", what, cause)
}

// wstr converts a Go string to a NUL-terminated UTF-16 string.
func wstr(s string) (*uint16, error) {
	p, err := syscall.UTF16PtrFromString(s)
	if err != nil {
		return nil, errors.New("Text enthält ein unzulässiges NUL-Zeichen")
	}
	return p, nil
}

// hresultErr turns a negative HRESULT into an error.
func hresultErr(what string, hr uintptr) error {
	if int32(hr) >= 0 {
		return nil
	}
	return fmt.Errorf("%s fehlgeschlagen (HRESULT 0x%08X)", what, uint32(hr))
}
