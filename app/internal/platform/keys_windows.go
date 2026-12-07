// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

//go:build windows

package platform

import (
	"fmt"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var (
	procSendInput  = modUser32.NewProc("SendInput")
	procVkKeyScanW = modUser32.NewProc("VkKeyScanW")
)

const (
	inputKeyboard = 1

	keyeventfExtendedKey = 0x0001
	keyeventfKeyUp       = 0x0002
	keyeventfUnicode     = 0x0004

	vkBack   = 0x08
	vkTab    = 0x09
	vkReturn = 0x0D
	vkShift  = 0x10
	vkCtrl   = 0x11
	vkAlt    = 0x12 // VK_MENU
	vkLWin   = 0x5B
)

// keybdInput mirrors KEYBDINPUT (winuser.h). uintptr makes dwExtraInfo 4 or 8 bytes.
type keybdInput struct {
	vk    uint16
	scan  uint16
	flags uint32
	time  uint32
	extra uintptr
}

// keyInput mirrors INPUT (winuser.h): DWORD type + union{MOUSEINPUT, KEYBDINPUT,
// HARDWAREINPUT}. The union is as large as MOUSEINPUT, which is 8 bytes bigger
// than KEYBDINPUT on every Windows architecture (32 vs 24 bytes on 64-bit,
// 24 vs 16 on 32-bit), hence the 8 byte tail. Resulting sizes: 40 (amd64/arm64),
// 28 (386). Go's natural alignment puts the union at offset 8 resp. 4.
type keyInput struct {
	typ uint32
	ki  keybdInput
	_   [8]byte
}

func keyEvent(vk, scan uint16, flags uint32) keyInput {
	return keyInput{typ: inputKeyboard, ki: keybdInput{vk: vk, scan: scan, flags: flags}}
}

// sendInputs sends events in chunks; each chunk is a single atomic SendInput call.
func sendInputs(in []keyInput, chunk int) error {
	for len(in) > 0 {
		n := len(in)
		if n > chunk {
			n = chunk
		}
		part := in[:n]
		r1, err := call(procSendInput, uintptr(n), uintptr(unsafe.Pointer(&part[0])), unsafe.Sizeof(part[0]))
		runtime.KeepAlive(part)
		if int(r1) != n {
			// 0 events usually means the input was blocked (UIPI, e.g. an elevated window).
			return fail("Tastatureingabe (SendInput, evtl. durch ein Fenster mit Administratorrechten blockiert)", err)
		}
		in = in[n:]
	}
	return nil
}

type keyDef struct {
	vk  uint16
	ext bool
}

var namedKeys = map[string]keyDef{
	"enter": {vkReturn, false}, "return": {vkReturn, false},
	"esc": {0x1B, false}, "escape": {0x1B, false},
	"tab": {vkTab, false}, "space": {0x20, false}, "backspace": {vkBack, false},
	"delete": {0x2E, true}, "del": {0x2E, true}, "insert": {0x2D, true}, "ins": {0x2D, true},
	"home": {0x24, true}, "end": {0x23, true},
	"pageup": {0x21, true}, "pagedown": {0x22, true},
	"up": {0x26, true}, "down": {0x28, true}, "left": {0x25, true}, "right": {0x27, true},
	"printscreen": {0x2C, true}, "prtsc": {0x2C, true},
	// Names produced by the settings UI's key recorder (util.js CODE_MAP).
	"pause": {0x13, false}, "menu": {0x5D, true},
	"numadd": {0x6B, false}, "num-": {0x6D, false}, "num*": {0x6A, false},
	"num/": {0x6F, true}, "num.": {0x6E, false},
}

var modifierKeys = map[string]keyDef{
	"ctrl": {vkCtrl, false}, "control": {vkCtrl, false}, "strg": {vkCtrl, false},
	"shift": {vkShift, false},
	"alt":   {vkAlt, false},
	"win":   {vkLWin, true}, "windows": {vkLWin, true}, "meta": {vkLWin, true}, "super": {vkLWin, true},
}

// lookupKey resolves a main key name (a-z, 0-9, f1-f24, num0-num9, named keys, other
// single characters via the keyboard layout). shift is the VkKeyScan shift state
// (1 = Shift, 2 = Ctrl, 4 = Alt) needed to produce a character, else 0.
func lookupKey(name string) (k keyDef, shift uint8, ok bool) {
	if len(name) == 1 {
		c := name[0]
		switch {
		case c >= 'a' && c <= 'z':
			return keyDef{vk: uint16(c - 'a' + 'A')}, 0, true
		case c >= '0' && c <= '9':
			return keyDef{vk: uint16(c)}, 0, true
		}
	}
	if len(name) == 4 && strings.HasPrefix(name, "num") && name[3] >= '0' && name[3] <= '9' {
		return keyDef{vk: uint16(0x60 + name[3] - '0')}, 0, true // VK_NUMPAD0 ... VK_NUMPAD9
	}
	if len(name) >= 2 && name[0] == 'f' {
		if n, err := strconv.Atoi(name[1:]); err == nil && n >= 1 && n <= 24 {
			return keyDef{vk: uint16(0x70 + n - 1)}, 0, true // VK_F1 = 0x70 ... VK_F24 = 0x87
		}
	}
	if k, ok := namedKeys[name]; ok {
		return k, 0, true
	}
	return scanChar(name)
}

// scanChar maps a single character (e.g. "-", "/", "ü" from the UI recorder) to its
// virtual key on the current keyboard layout (VkKeyScanW). The returned shift state
// (Shift/Ctrl/Alt needed to produce the character) is added as modifiers.
func scanChar(name string) (keyDef, uint8, bool) {
	r := []rune(name)
	if len(r) != 1 || r[0] > 0xFFFF || procVkKeyScanW.Find() != nil {
		return keyDef{}, 0, false
	}
	res, _, _ := syscall.SyscallN(procVkKeyScanW.Addr(), uintptr(r[0]))
	v := uint16(res)
	if v == 0xFFFF { // -1: no key produces this character on the current layout
		return keyDef{}, 0, false
	}
	return keyDef{vk: v & 0xFF}, uint8(v >> 8), true
}

// parseCombo parses "ctrl+shift+m" into modifiers plus at most one main key.
func parseCombo(combo string) (mods []keyDef, key *keyDef, err error) {
	if strings.TrimSpace(combo) == "" {
		return nil, nil, fmt.Errorf("leere Tastenkombination")
	}
	seen := map[uint16]bool{}
	var keyShift uint8
	// "+" separates keys, so the numpad plus ("num+" from the UI recorder) is rewritten first.
	combo = strings.ToLower(combo)
	if strings.HasSuffix(combo, "num+") {
		combo = strings.TrimSuffix(combo, "num+") + "numadd"
	}
	combo = strings.ReplaceAll(combo, "num++", "numadd+")
	for _, part := range strings.Split(combo, "+") {
		name := strings.ToLower(strings.TrimSpace(part))
		if name == "" {
			return nil, nil, fmt.Errorf("ungültige Tastenkombination %q (leerer Teil)", combo)
		}
		if m, ok := modifierKeys[name]; ok {
			if !seen[m.vk] {
				seen[m.vk] = true
				mods = append(mods, m)
			}
			continue
		}
		k, sh, ok := lookupKey(name)
		if !ok {
			return nil, nil, fmt.Errorf("unbekannte Taste %q in %q", part, combo)
		}
		if key != nil {
			return nil, nil, fmt.Errorf("mehrere Haupttasten in %q – erlaubt ist nur eine", combo)
		}
		kk := k
		key = &kk
		keyShift = sh
	}
	for i, m := range []keyDef{modifierKeys["shift"], modifierKeys["ctrl"], modifierKeys["alt"]} {
		if keyShift&(1<<i) != 0 && !seen[m.vk] {
			seen[m.vk] = true
			mods = append(mods, m)
		}
	}
	return mods, key, nil
}

func (w *winPlatform) SendHotkey(combo string) error {
	mods, key, err := parseCombo(combo)
	if err != nil {
		return err
	}
	flagsFor := func(k keyDef, up bool) uint32 {
		var f uint32
		if k.ext {
			f |= keyeventfExtendedKey
		}
		if up {
			f |= keyeventfKeyUp
		}
		return f
	}
	var in []keyInput
	for _, m := range mods {
		in = append(in, keyEvent(m.vk, 0, flagsFor(m, false)))
	}
	if key != nil {
		in = append(in, keyEvent(key.vk, 0, flagsFor(*key, false)), keyEvent(key.vk, 0, flagsFor(*key, true)))
	}
	for i := len(mods) - 1; i >= 0; i-- {
		in = append(in, keyEvent(mods[i].vk, 0, flagsFor(mods[i], true)))
	}
	return sendInputs(in, 256)
}

func (w *winPlatform) TypeText(text string) error {
	var in []keyInput
	runes := []rune(text)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		switch r {
		case '\r':
			if i+1 < len(runes) && runes[i+1] == '\n' {
				continue
			}
			fallthrough
		case '\n':
			in = append(in, keyEvent(vkReturn, 0, 0), keyEvent(vkReturn, 0, keyeventfKeyUp))
		case '\t':
			in = append(in, keyEvent(vkTab, 0, 0), keyEvent(vkTab, 0, keyeventfKeyUp))
		default:
			// KEYEVENTF_UNICODE: one event per UTF-16 unit, so surrogate pairs
			// are sent as two consecutive down/up pairs (high, then low).
			for _, u := range utf16.Encode([]rune{r}) {
				in = append(in, keyEvent(0, u, keyeventfUnicode), keyEvent(0, u, keyeventfUnicode|keyeventfKeyUp))
			}
		}
	}
	if len(in) == 0 {
		return nil
	}
	return sendInputs(in, 200) // even chunk size keeps down/up pairs together
}

var mediaKeys = map[string]uint16{
	"playpause": 0xB3, // VK_MEDIA_PLAY_PAUSE
	"next":      0xB0, // VK_MEDIA_NEXT_TRACK
	"prev":      0xB1, // VK_MEDIA_PREV_TRACK
	"stop":      0xB2, // VK_MEDIA_STOP
	"volup":     0xAF, // VK_VOLUME_UP
	"voldown":   0xAE, // VK_VOLUME_DOWN
	"mute":      0xAD, // VK_VOLUME_MUTE
}

func (w *winPlatform) MediaKey(key string) error {
	vk, ok := mediaKeys[strings.ToLower(strings.TrimSpace(key))]
	if !ok {
		return fmt.Errorf("unbekannte Medientaste %q (erlaubt: playpause, next, prev, stop, volup, voldown, mute)", key)
	}
	return sendInputs([]keyInput{keyEvent(vk, 0, 0), keyEvent(vk, 0, keyeventfKeyUp)}, 2)
}
