// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

//go:build cgo

package platform

/*
#include <Carbon/Carbon.h>
#include <IOKit/hidsystem/ev_keymap.h>
#include "native_darwin.h"
*/
import "C"

import (
	"fmt"
	"strings"
	"unicode/utf16"
	"unsafe"
)

var macModifiers = map[string]C.uint{
	"ctrl": C.kCGEventFlagMaskControl, "control": C.kCGEventFlagMaskControl, "strg": C.kCGEventFlagMaskControl,
	"shift": C.kCGEventFlagMaskShift,
	"alt":   C.kCGEventFlagMaskAlternate, "option": C.kCGEventFlagMaskAlternate,
	"cmd": C.kCGEventFlagMaskCommand, "command": C.kCGEventFlagMaskCommand,
	"win": C.kCGEventFlagMaskCommand, "windows": C.kCGEventFlagMaskCommand,
	"meta": C.kCGEventFlagMaskCommand, "super": C.kCGEventFlagMaskCommand,
}

var macKeys = map[string]C.int{
	"a": C.kVK_ANSI_A, "b": C.kVK_ANSI_B, "c": C.kVK_ANSI_C, "d": C.kVK_ANSI_D, "e": C.kVK_ANSI_E,
	"f": C.kVK_ANSI_F, "g": C.kVK_ANSI_G, "h": C.kVK_ANSI_H, "i": C.kVK_ANSI_I, "j": C.kVK_ANSI_J,
	"k": C.kVK_ANSI_K, "l": C.kVK_ANSI_L, "m": C.kVK_ANSI_M, "n": C.kVK_ANSI_N, "o": C.kVK_ANSI_O,
	"p": C.kVK_ANSI_P, "q": C.kVK_ANSI_Q, "r": C.kVK_ANSI_R, "s": C.kVK_ANSI_S, "t": C.kVK_ANSI_T,
	"u": C.kVK_ANSI_U, "v": C.kVK_ANSI_V, "w": C.kVK_ANSI_W, "x": C.kVK_ANSI_X, "y": C.kVK_ANSI_Y, "z": C.kVK_ANSI_Z,
	"0": C.kVK_ANSI_0, "1": C.kVK_ANSI_1, "2": C.kVK_ANSI_2, "3": C.kVK_ANSI_3, "4": C.kVK_ANSI_4,
	"5": C.kVK_ANSI_5, "6": C.kVK_ANSI_6, "7": C.kVK_ANSI_7, "8": C.kVK_ANSI_8, "9": C.kVK_ANSI_9,
	"f1": C.kVK_F1, "f2": C.kVK_F2, "f3": C.kVK_F3, "f4": C.kVK_F4, "f5": C.kVK_F5,
	"f6": C.kVK_F6, "f7": C.kVK_F7, "f8": C.kVK_F8, "f9": C.kVK_F9, "f10": C.kVK_F10,
	"f11": C.kVK_F11, "f12": C.kVK_F12, "f13": C.kVK_F13, "f14": C.kVK_F14, "f15": C.kVK_F15,
	"f16": C.kVK_F16, "f17": C.kVK_F17, "f18": C.kVK_F18, "f19": C.kVK_F19, "f20": C.kVK_F20,
	"enter": C.kVK_Return, "return": C.kVK_Return, "esc": C.kVK_Escape, "escape": C.kVK_Escape,
	"tab": C.kVK_Tab, "space": C.kVK_Space, "backspace": C.kVK_Delete, "delete": C.kVK_ForwardDelete, "del": C.kVK_ForwardDelete,
	"home": C.kVK_Home, "end": C.kVK_End, "pageup": C.kVK_PageUp, "pagedown": C.kVK_PageDown,
	"up": C.kVK_UpArrow, "down": C.kVK_DownArrow, "left": C.kVK_LeftArrow, "right": C.kVK_RightArrow,
	"-": C.kVK_ANSI_Minus, "=": C.kVK_ANSI_Equal, "[": C.kVK_ANSI_LeftBracket, "]": C.kVK_ANSI_RightBracket,
	";": C.kVK_ANSI_Semicolon, "'": C.kVK_ANSI_Quote, ",": C.kVK_ANSI_Comma, ".": C.kVK_ANSI_Period,
	"/": C.kVK_ANSI_Slash, "\\": C.kVK_ANSI_Backslash, "`": C.kVK_ANSI_Grave,
	"num0": C.kVK_ANSI_Keypad0, "num1": C.kVK_ANSI_Keypad1, "num2": C.kVK_ANSI_Keypad2, "num3": C.kVK_ANSI_Keypad3,
	"num4": C.kVK_ANSI_Keypad4, "num5": C.kVK_ANSI_Keypad5, "num6": C.kVK_ANSI_Keypad6,
	"num7": C.kVK_ANSI_Keypad7, "num8": C.kVK_ANSI_Keypad8, "num9": C.kVK_ANSI_Keypad9,
	"numadd": C.kVK_ANSI_KeypadPlus, "num-": C.kVK_ANSI_KeypadMinus, "num*": C.kVK_ANSI_KeypadMultiply,
	"num/": C.kVK_ANSI_KeypadDivide, "num.": C.kVK_ANSI_KeypadDecimal,
}

func parseMacHotkey(combo string) (C.int, C.uint, error) {
	var modifiers C.uint
	key := C.int(-1)
	for _, token := range strings.Split(strings.ToLower(combo), "+") {
		token = strings.TrimSpace(token)
		if modifier, ok := macModifiers[token]; ok {
			modifiers |= modifier
			continue
		}
		code, ok := macKeys[token]
		if !ok {
			return 0, 0, fmt.Errorf("unbekannte macOS-Taste %q", token)
		}
		if key != -1 {
			return 0, 0, fmt.Errorf("Tastenkombination enthält mehrere Haupttasten")
		}
		key = code
	}
	if key == -1 {
		return 0, 0, fmt.Errorf("Tastenkombination benötigt eine Haupttaste")
	}
	return key, modifiers, nil
}

func checkMacInput() error {
	if C.kd_can_post() == 0 {
		return fmt.Errorf("Kumiki Deck benötigt Zugriff unter Systemeinstellungen → Datenschutz & Sicherheit → Bedienungshilfen")
	}
	return nil
}

func (p *macPlatform) SendHotkey(combo string) error {
	key, modifiers, err := parseMacHotkey(combo)
	if err != nil {
		return err
	}
	if err := checkMacInput(); err != nil {
		return err
	}
	if C.kd_hotkey(key, modifiers) == 0 {
		return fmt.Errorf("Tastaturereignis konnte nicht erstellt werden")
	}
	return nil
}

func (p *macPlatform) TypeText(text string) error {
	if text == "" {
		return nil
	}
	if err := checkMacInput(); err != nil {
		return err
	}
	units := utf16.Encode([]rune(text))
	for len(units) > 0 {
		n := min(len(units), 20)
		if n < len(units) && utf16.IsSurrogate(rune(units[n-1])) && units[n-1] < 0xDC00 {
			n--
		}
		if C.kd_type((*C.uint16_t)(unsafe.Pointer(&units[0])), C.int(n)) == 0 {
			return fmt.Errorf("Textereignis konnte nicht erstellt werden")
		}
		units = units[n:]
	}
	return nil
}

func (p *macPlatform) MediaKey(key string) error {
	keys := map[string]C.int{
		"playpause": C.NX_KEYTYPE_PLAY, "next": C.NX_KEYTYPE_NEXT, "prev": C.NX_KEYTYPE_PREVIOUS,
		"volup": C.NX_KEYTYPE_SOUND_UP, "voldown": C.NX_KEYTYPE_SOUND_DOWN, "mute": C.NX_KEYTYPE_MUTE,
	}
	code, ok := keys[strings.ToLower(strings.TrimSpace(key))]
	if !ok {
		return fmt.Errorf("unbekannte macOS-Medientaste %q", key)
	}
	if err := checkMacInput(); err != nil {
		return err
	}
	if C.kd_media(code) == 0 {
		return fmt.Errorf("Medienereignis konnte nicht erstellt werden")
	}
	return nil
}
