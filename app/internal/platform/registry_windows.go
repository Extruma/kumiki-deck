// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

//go:build windows

package platform

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"unsafe"
)

var (
	procRegOpenKeyExW    = modAdvapi32.NewProc("RegOpenKeyExW")
	procRegCloseKey      = modAdvapi32.NewProc("RegCloseKey")
	procRegSetValueExW   = modAdvapi32.NewProc("RegSetValueExW")
	procRegQueryValueExW = modAdvapi32.NewProc("RegQueryValueExW")
	procRegDeleteValueW  = modAdvapi32.NewProc("RegDeleteValueW")
	procRegEnumValueW    = modAdvapi32.NewProc("RegEnumValueW")
)

const (
	hkeyCurrentUser  = 0x80000001
	hkeyLocalMachine = 0x80000002

	keyQueryValue = 0x0001
	keySetValue   = 0x0002

	regSZ = 1

	errorFileNotFound = 2
	errorMoreData     = 234
	errorNoMoreItems  = 259

	runKeyPath   = `Software\Microsoft\Windows\CurrentVersion\Run`
	runValueName = "KumikiDeck"
	fontsKeyPath = `SOFTWARE\Microsoft\Windows NT\CurrentVersion\Fonts`
)

// regCode converts a registry LONG return value (0 = success) into an error.
func regCode(what string, r1 uintptr, callErr error) error {
	if callErr != nil && r1 == 0 {
		// lookup failure of the export itself
		var en syscall.Errno
		if !errors.As(callErr, &en) {
			return fail(what, callErr)
		}
	}
	if code := int32(r1); code != 0 {
		return fmt.Errorf("%s fehlgeschlagen: %w", what, syscall.Errno(uint32(code)))
	}
	return nil
}

func regOpen(root uintptr, sub string, access uint32) (uintptr, uint32, error) {
	sp, err := wstr(sub)
	if err != nil {
		return 0, 0, err
	}
	h := new(uintptr)
	r1, cerr := call(procRegOpenKeyExW, root, uintptr(unsafe.Pointer(sp)), 0, uintptr(access), uintptr(unsafe.Pointer(h)))
	runtime.KeepAlive(sp)
	if e := regCode("Registry-Schlüssel öffnen", r1, cerr); e != nil {
		return 0, uint32(int32(r1)), e
	}
	return *h, 0, nil
}

func regClose(h uintptr) { _, _ = call(procRegCloseKey, h) }

// regReadString returns (value, exists, error) for a REG_SZ/REG_EXPAND_SZ value.
func regReadString(h uintptr, name string) (string, bool, error) {
	np, err := wstr(name)
	if err != nil {
		return "", false, err
	}
	size := new(uint32)
	r1, cerr := call(procRegQueryValueExW, h, uintptr(unsafe.Pointer(np)), 0, 0, 0, uintptr(unsafe.Pointer(size)))
	if int32(r1) == errorFileNotFound {
		return "", false, nil
	}
	if int32(r1) != 0 && int32(r1) != errorMoreData {
		return "", false, regCode("Registry-Wert lesen", r1, cerr)
	}
	buf := make([]uint16, int(*size)/2+2)
	*size = uint32(len(buf) * 2)
	r1, cerr = call(procRegQueryValueExW, h, uintptr(unsafe.Pointer(np)), 0, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(size)))
	runtime.KeepAlive(np)
	if e := regCode("Registry-Wert lesen", r1, cerr); e != nil {
		return "", false, e
	}
	return syscall.UTF16ToString(buf), true, nil
}

func (w *winPlatform) Autostart() (bool, error) {
	h, code, err := regOpen(hkeyCurrentUser, runKeyPath, keyQueryValue)
	if err != nil {
		if code == errorFileNotFound {
			return false, nil
		}
		return false, err
	}
	defer regClose(h)
	v, exists, err := regReadString(h, runValueName)
	if err != nil {
		return false, err
	}
	return exists && strings.TrimSpace(v) != "", nil
}

func (w *winPlatform) SetAutostart(enabled bool, exePath string) error {
	h, _, err := regOpen(hkeyCurrentUser, runKeyPath, keySetValue)
	if err != nil {
		return fmt.Errorf("Autostart-Eintrag nicht zugänglich: %w", err)
	}
	defer regClose(h)
	np, err := wstr(runValueName)
	if err != nil {
		return err
	}
	if !enabled {
		r1, cerr := call(procRegDeleteValueW, h, uintptr(unsafe.Pointer(np)))
		runtime.KeepAlive(np)
		if int32(r1) == errorFileNotFound {
			return nil // already absent
		}
		return regCode("Autostart-Eintrag entfernen", r1, cerr)
	}
	if exePath == "" {
		exe, err := os.Executable()
		if err != nil {
			return fmt.Errorf("Pfad der Programmdatei unbekannt: %w", err)
		}
		exePath = exe
	}
	if strings.ContainsRune(exePath, '"') {
		return errors.New("Pfad der Programmdatei enthält Anführungszeichen")
	}
	data, err := syscall.UTF16FromString(`"` + exePath + `"`)
	if err != nil {
		return errors.New("Pfad der Programmdatei enthält ein NUL-Zeichen")
	}
	r1, cerr := call(procRegSetValueExW, h, uintptr(unsafe.Pointer(np)), 0, regSZ,
		uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)*2))
	runtime.KeepAlive(np)
	runtime.KeepAlive(data)
	return regCode("Autostart-Eintrag schreiben", r1, cerr)
}

// ---- fonts ----

func enumValueNames(root uintptr) ([]string, error) {
	h, _, err := regOpen(root, fontsKeyPath, keyQueryValue)
	if err != nil {
		return nil, err
	}
	defer regClose(h)
	buf := make([]uint16, 16384) // maximum value name length + NUL
	var names []string
	for i := 0; i < 100000; i++ {
		n := new(uint32)
		*n = uint32(len(buf))
		r1, _ := call(procRegEnumValueW, h, uintptr(i), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(n)), 0, 0, 0, 0)
		switch int32(r1) {
		case 0:
			names = append(names, syscall.UTF16ToString(buf[:*n]))
		case errorNoMoreItems:
			return names, nil
		default:
			// e.g. ERROR_MORE_DATA: skip this entry
		}
	}
	return names, nil
}

var styleWords = map[string]bool{
	"bold": true, "italic": true, "oblique": true, "regular": true, "light": true,
	"semilight": true, "semibold": true, "demibold": true, "thin": true,
	"extralight": true, "extrabold": true, "ultralight": true,
}

// familiesFromValueName turns "Arial Bold Italic (TrueType)" into ["Arial"]; names such
// as "Cambria & Cambria Math (TrueType)" yield several families.
func familiesFromValueName(v string) []string {
	v = strings.TrimSpace(v)
	if i := strings.LastIndex(v, "("); i > 0 && strings.HasSuffix(v, ")") {
		v = strings.TrimSpace(v[:i]) // "(TrueType)", "(OpenType)", "(All res)", ...
	}
	var out []string
	for _, part := range strings.Split(v, " & ") {
		words := strings.Fields(part)
		for len(words) > 1 && styleWords[strings.ToLower(words[len(words)-1])] {
			words = words[:len(words)-1]
		}
		if f := strings.Join(words, " "); f != "" {
			out = append(out, f)
		}
	}
	return out
}

func (w *winPlatform) Fonts() ([]string, error) {
	seen := map[string]bool{}
	var out []string
	var firstErr error
	ok := false
	for _, root := range []uintptr{hkeyLocalMachine, hkeyCurrentUser} {
		names, err := enumValueNames(root)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		ok = true
		for _, n := range names {
			for _, f := range familiesFromValueName(n) {
				if !seen[f] {
					seen[f] = true
					out = append(out, f)
				}
			}
		}
	}
	if !ok {
		return nil, fmt.Errorf("Schriftenliste nicht lesbar: %w", firstErr)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := strings.ToLower(out[i]), strings.ToLower(out[j])
		if a != b {
			return a < b
		}
		return out[i] < out[j]
	})
	return out, nil
}
