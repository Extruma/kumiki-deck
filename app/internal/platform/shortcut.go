// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package platform

import (
	"encoding/binary"
	"errors"
	"strings"
	"unicode/utf16"
)

// Shortcut ist der Inhalt einer Windows-Verknüpfung (.lnk).
type Shortcut struct {
	Target string // Zielpfad ("" bei Store-Apps, die nur eine ID-Liste haben)
	Args   string
	Dir    string
	Icon   string // Symbolquelle (Pfad, ggf. mit Umgebungsvariablen)
}

var errLnk = errors.New("keine gültige Verknüpfung")

// ParseLnk liest eine .lnk-Datei (MS-SHLLINK). Nur Lesen, keine Auflösung im Dateisystem.
func ParseLnk(b []byte) (Shortcut, error) {
	var s Shortcut
	le := binary.LittleEndian
	if len(b) < 0x4C || le.Uint32(b) != 0x4C || le.Uint32(b[4:]) != 0x00021401 {
		return s, errLnk
	}
	flags := le.Uint32(b[0x14:])
	p := 0x4C
	if flags&0x01 != 0 { // LinkTargetIDList
		if p+2 > len(b) {
			return s, errLnk
		}
		p += 2 + int(le.Uint16(b[p:]))
	}
	if flags&0x02 != 0 { // LinkInfo
		if p+0x1C > len(b) {
			return s, errLnk
		}
		li := b[p:]
		size := int(le.Uint32(li))
		if size < 0x1C || size > len(li) {
			return s, errLnk
		}
		li = li[:size]
		hdr, liFlags := le.Uint32(li[4:]), le.Uint32(li[8:])
		if liFlags&1 != 0 { // VolumeIDAndLocalBasePath
			base := lnkCstr(li, int(le.Uint32(li[0x10:])))
			suffix := lnkCstr(li, int(le.Uint32(li[0x18:])))
			if hdr >= 0x24 && len(li) >= 0x24 {
				if u := lnkWstr(li, int(le.Uint32(li[0x1C:]))); u != "" {
					base = u
				}
				if u := lnkWstr(li, int(le.Uint32(li[0x20:]))); u != "" {
					suffix = u
				}
			}
			s.Target = base + suffix
		}
		p += size
	}
	uni := flags&0x80 != 0
	read := func() string {
		if p+2 > len(b) {
			p = len(b)
			return ""
		}
		n := int(le.Uint16(b[p:]))
		p += 2
		if uni {
			n *= 2
		}
		if p+n > len(b) {
			p = len(b)
			return ""
		}
		v := b[p : p+n]
		p += n
		if uni {
			return lnkU16(v)
		}
		return string(v)
	}
	var rel string
	for i, bit := range []uint32{0x04, 0x08, 0x10, 0x20, 0x40} { // Name, RelPath, WorkDir, Args, Icon
		if flags&bit == 0 {
			continue
		}
		v := read()
		switch i {
		case 1:
			rel = v
		case 2:
			s.Dir = v
		case 3:
			s.Args = v
		case 4:
			s.Icon = v
		}
	}
	// ExtraData: EnvironmentVariableDataBlock (Ziel mit %Variablen%)
	for p+8 <= len(b) {
		size := int(le.Uint32(b[p:]))
		if size < 8 || p+size > len(b) {
			break
		}
		if le.Uint32(b[p+4:]) == 0xA0000001 && size >= 0x314 && s.Target == "" {
			if u := lnkWstr(b[p:p+size], 0x108); u != "" {
				s.Target = u
			} else {
				s.Target = lnkCstr(b[p:p+size], 8)
			}
		}
		p += size
	}
	if s.Target == "" && rel != "" && (strings.Contains(rel, `:\`) || strings.HasPrefix(rel, `\\`)) {
		s.Target = rel
	}
	return s, nil
}

func lnkCstr(b []byte, off int) string {
	if off <= 0 || off >= len(b) {
		return ""
	}
	e := off
	for e < len(b) && b[e] != 0 {
		e++
	}
	return string(b[off:e])
}

func lnkWstr(b []byte, off int) string {
	if off <= 0 || off+1 >= len(b) {
		return ""
	}
	e := off
	for e+1 < len(b) && (b[e] != 0 || b[e+1] != 0) {
		e += 2
	}
	return lnkU16(b[off:e])
}

func lnkU16(b []byte) string {
	w := make([]uint16, len(b)/2)
	for i := range w {
		w[i] = binary.LittleEndian.Uint16(b[2*i:])
	}
	return strings.TrimRight(string(utf16.Decode(w)), "\x00")
}

// ParseURLFile liest die Adresse aus einer Internetverknüpfung (.url, INI-Format).
func ParseURLFile(b []byte) string {
	sec := ""
	for _, ln := range strings.Split(strings.ReplaceAll(string(b), "\r", ""), "\n") {
		ln = strings.TrimSpace(ln)
		if strings.HasPrefix(ln, "[") {
			sec = strings.ToLower(ln)
			continue
		}
		if sec == "[internetshortcut]" && len(ln) > 4 && strings.EqualFold(ln[:4], "url=") {
			return strings.TrimSpace(ln[4:])
		}
	}
	return ""
}
