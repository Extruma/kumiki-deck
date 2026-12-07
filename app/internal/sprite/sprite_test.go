// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package sprite

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func checkShape(t *testing.T, s Sprite) {
	t.Helper()
	if len(s.D) != Size || len(s.P) == 0 || len(s.P) > MaxColors {
		t.Fatalf("Form: %d Zeilen, %d Farben", len(s.D), len(s.P))
	}
	for _, r := range s.D {
		if len(r) != Size {
			t.Fatalf("Zeile %q", r)
		}
		for _, ch := range r {
			idx := strings.IndexRune("0123456789ABCDEF", ch)
			if idx < 0 || idx > len(s.P) {
				t.Fatalf("Pixel %q außerhalb der Palette (%d)", ch, len(s.P))
			}
		}
	}
}

func TestGlyphs(t *testing.T) {
	if len(Names()) != 45 {
		t.Fatalf("%d Glyphen", len(Names()))
	}
	for _, n := range Names() {
		s, ok := Glyph(n, "30a46c")
		if !ok {
			t.Fatal(n)
		}
		checkShape(t, s)
		if s.P[0] != "30A46C" {
			t.Fatal("Palette = fg")
		}
		set := strings.Count(strings.Join(s.D, ""), "1")
		if set < 20 || set > 200 {
			t.Errorf("%s: %d gesetzte Pixel – unplausibel", n, set)
		}
	}
	if _, ok := Glyph("gibtsnicht", ""); ok {
		t.Fatal("unbekannte Glyphe")
	}
}

func TestFromImageScaleAndAlpha(t *testing.T) {
	// 64×32, links rot, rechts halbtransparent blau (Alpha 40 % → transparent)
	img := image.NewNRGBA(image.Rect(0, 0, 64, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 64; x++ {
			if x < 32 {
				img.Set(x, y, color.NRGBA{255, 0, 0, 255})
			} else {
				img.Set(x, y, color.NRGBA{0, 0, 255, 102})
			}
		}
	}
	s := FromImage(img)
	checkShape(t, s)
	if len(s.P) != 1 || s.P[0] != "FF0000" {
		t.Fatalf("Palette %v", s.P)
	}
	// Seitenverhältnis 2:1 → 16×8, zentriert in Zeilen 4–11
	for y, r := range s.D {
		want := "0000000000000000"
		if y >= 4 && y < 12 {
			want = "1111111100000000"
		}
		if r != want {
			t.Fatalf("Zeile %d: %s (erwartet %s)", y, r, want)
		}
	}
}

func TestQuantizeManyColors(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 40, 40))
	for y := 0; y < 40; y++ {
		for x := 0; x < 40; x++ {
			img.Set(x, y, color.RGBA{uint8(x * 6), uint8(y * 6), uint8((x + y) * 3), 255})
		}
	}
	s := FromImage(img)
	checkShape(t, s)
	if len(s.P) != MaxColors {
		t.Fatalf("%d Farben", len(s.P))
	}
	if strings.Contains(strings.Join(s.D, ""), "0") {
		t.Fatal("voll deckendes Bild darf keine transparenten Pixel haben")
	}
}

func TestDecodeAndCache(t *testing.T) {
	dir := t.TempDir()
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	var buf bytes.Buffer
	png.Encode(&buf, img)
	id := "0123456789abcdef.png"
	os.WriteFile(filepath.Join(dir, id), buf.Bytes(), 0o600)
	os.WriteFile(filepath.Join(dir, "0123456789abcdef.svg"), []byte("<svg></svg>"), 0o600)
	c := &Cache{Dir: dir}
	s, err := c.Asset(id)
	if err != nil || s.P[0] != "FFFFFF" || s.D[0] != strings.Repeat("1", 16) {
		t.Fatalf("%v %+v", err, s)
	}
	if s2, _ := c.Asset(id); s2.P[0] != s.P[0] {
		t.Fatal("Cache")
	}
	if _, err := c.Asset("0123456789abcdef.svg"); !errors.Is(err, ErrSVG) {
		t.Fatal("SVG-Hinweis fehlt")
	}
	if _, err := c.Asset("../config.json"); !errors.Is(err, ErrNotFound) {
		t.Fatal("ID-Prüfung")
	}
	if _, err := Decode([]byte("kaputt")); err == nil {
		t.Fatal("kaputtes Bild")
	}
}
