// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package platform

import (
	"encoding/binary"
	"testing"
	"unicode/utf16"
)

// testLnk baut eine minimale .lnk: LinkInfo mit lokalem Pfad, Unicode-Strings für Argumente und Symbol.
func testLnk(base, args, icon string) []byte {
	le := binary.LittleEndian
	b := make([]byte, 0x4C)
	le.PutUint32(b, 0x4C)
	le.PutUint32(b[4:], 0x00021401)
	le.PutUint32(b[0x14:], 0x02|0x20|0x40|0x80) // LinkInfo, Args, Icon, Unicode
	li := make([]byte, 0x1C)
	le.PutUint32(li[4:], 0x1C)
	le.PutUint32(li[8:], 1)
	le.PutUint32(li[0x10:], 0x1C) // LocalBasePath
	li = append(li, base...)
	li = append(li, 0)
	le.PutUint32(li[0x18:], uint32(len(li))) // CommonPathSuffix (leer)
	li = append(li, 0)
	le.PutUint32(li, uint32(len(li)))
	b = append(b, li...)
	for _, s := range []string{args, icon} {
		u := utf16.Encode([]rune(s))
		b = binary.LittleEndian.AppendUint16(b, uint16(len(u)))
		for _, c := range u {
			b = binary.LittleEndian.AppendUint16(b, c)
		}
	}
	return append(b, 0, 0, 0, 0) // Terminal Block
}

func TestParseLnk(t *testing.T) {
	s, err := ParseLnk(testLnk(`C:\Program Files\Discord\Update.exe`, `--processStart Discord.exe`, `C:\Users\Y\AppData\Local\Discord\app.ico`))
	if err != nil || s.Target != `C:\Program Files\Discord\Update.exe` || s.Args != "--processStart Discord.exe" || s.Icon == "" {
		t.Fatalf("%+v %v", s, err)
	}
	for _, bad := range [][]byte{nil, []byte("hallo"), testLnk("x", "", "")[:0x50]} {
		if _, err := ParseLnk(bad); err == nil && len(bad) < 0x4C {
			t.Fatal("kaputte Datei akzeptiert")
		}
	}
	// abgeschnittene Dateien dürfen nicht abstürzen
	full := testLnk(`C:\a.exe`, "x", "y")
	for i := range full {
		ParseLnk(full[:i])
	}
}

func TestParseURLFile(t *testing.T) {
	if u := ParseURLFile([]byte("[{000214A0-0000-0000-C000-000000000046}]\r\nProp3=19,0\r\n[InternetShortcut]\r\nIDList=\r\nURL=steam://rungameid/730\r\n")); u != "steam://rungameid/730" {
		t.Fatal(u)
	}
	if ParseURLFile([]byte("URL=https://x")) != "" {
		t.Fatal("URL ohne Abschnitt übernommen")
	}
}
