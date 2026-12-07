// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

// Package sprite erzeugt die 16×16-Symbole für das Modell v2 (PROTOCOL.md §3):
// eingebaute Glyphen (einfarbig, Palette = Vordergrundfarbe der Taste) und eigene
// Bilder des Nutzers (PNG/JPEG/GIF, skaliert per Flächenmittel, ≤ 15 Farben).
package sprite

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/gif"  // Decoder registrieren
	_ "image/jpeg" // Decoder registrieren
	_ "image/png"  // Decoder registrieren
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// Size ist Kantenlänge eines Symbols in Pixeln.
const Size = 16

// MaxColors ist die größte Palette (Firmware: 1–F).
const MaxColors = 15

// Sprite ist ein Symbol im Modell: Palette (Hex ohne #) und 16 Zeilen à 16 Zeichen
// ('0' transparent, '1'–'F' Palettenindex).
type Sprite struct {
	P []string `json:"p"`
	D []string `json:"d"`
}

// Pixels liefert die Pixelzahl (für das Seitenbudget).
func (s Sprite) Pixels() int { return len(s.D) * Size }

// ErrSVG: SVG-Dateien kann der PC nicht rastern (keine Fremdbibliothek).
var ErrSVG = errors.New("SVG-Bilder werden auf dem Kumiki nicht unterstützt – bitte PNG, JPG oder GIF verwenden")

// ErrNotFound: Glyphe oder Bild gibt es nicht.
var ErrNotFound = errors.New("Symbol nicht gefunden")

// Names liefert die eingebauten Glyphen (sortiert).
func Names() []string {
	out := make([]string, 0, len(glyphs))
	for n := range glyphs {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// Glyph liefert eine eingebaute Glyphe in der Farbe fg (Hex ohne #).
func Glyph(name, fg string) (Sprite, bool) {
	g, ok := glyphs[name]
	if !ok {
		return Sprite{}, false
	}
	if fg == "" {
		fg = "FFFFFF"
	}
	return Sprite{P: []string{strings.ToUpper(fg)}, D: append([]string(nil), g[:]...)}, true
}

// AssetID prüft eine Asset-ID (wie der UI-Server sie vergibt).
var AssetID = regexp.MustCompile(`^[a-f0-9]{16}\.(png|jpg|gif|svg)$`)

// IsRasterAsset meldet, ob die Asset-ID ein rasterbares Bild bezeichnet.
func IsRasterAsset(id string) bool { return AssetID.MatchString(id) && !strings.HasSuffix(id, ".svg") }

// Decode liest ein PNG/JPEG/GIF und erzeugt das Symbol.
func Decode(b []byte) (Sprite, error) {
	head := bytes.ToLower(bytes.TrimSpace(b[:min(len(b), 512)]))
	if bytes.Contains(head, []byte("<svg")) || bytes.HasPrefix(head, []byte("<?xml")) {
		return Sprite{}, ErrSVG
	}
	img, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return Sprite{}, fmt.Errorf("Bild nicht lesbar: %w", err)
	}
	return FromImage(img), nil
}

// FromImage skaliert img per Flächenmittel auf 16×16 (Seitenverhältnis bleibt, Rest
// transparent), Alpha < 50 % wird transparent, und reduziert auf ≤ 15 Farben (Median-Cut).
func FromImage(img image.Image) Sprite {
	px := scale(img)
	var opaque []rgb
	for _, p := range px {
		if p.a >= 0.5 {
			opaque = append(opaque, p.c)
		}
	}
	pal := quantize(opaque, MaxColors)
	s := Sprite{P: make([]string, len(pal)), D: make([]string, Size)}
	for i, c := range pal {
		s.P[i] = fmt.Sprintf("%02X%02X%02X", c.r, c.g, c.b)
	}
	const digits = "0123456789ABCDEF"
	for y := 0; y < Size; y++ {
		row := make([]byte, Size)
		for x := 0; x < Size; x++ {
			p := px[y*Size+x]
			if p.a < 0.5 || len(pal) == 0 {
				row[x] = '0'
				continue
			}
			row[x] = digits[nearest(pal, p.c)+1]
		}
		s.D[y] = string(row)
	}
	return s
}

type rgb struct{ r, g, b uint8 }

type pixel struct {
	c rgb
	a float64
}

// scale rechnet per Flächenmittel (vormultipliziertes Alpha) auf 16×16 um.
func scale(img image.Image) []pixel {
	out := make([]pixel, Size*Size)
	bnd := img.Bounds()
	w, h := bnd.Dx(), bnd.Dy()
	if w <= 0 || h <= 0 {
		return out
	}
	// Zielrechteck (Seitenverhältnis halten, zentriert)
	tw, th := Size, Size
	if w > h {
		th = max(1, int(float64(h)*Size/float64(w)+0.5))
	} else if h > w {
		tw = max(1, int(float64(w)*Size/float64(h)+0.5))
	}
	ox, oy := (Size-tw)/2, (Size-th)/2
	sx, sy := float64(w)/float64(tw), float64(h)/float64(th)

	// Quellpixel einmal als float lesen (vormultipliziert)
	src := make([][4]float64, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r, g, b, a := img.At(bnd.Min.X+x, bnd.Min.Y+y).RGBA() // bereits vormultipliziert, 16 bit
			src[y*w+x] = [4]float64{float64(r) / 65535, float64(g) / 65535, float64(b) / 65535, float64(a) / 65535}
		}
	}
	for ty := 0; ty < th; ty++ {
		y0, y1 := float64(ty)*sy, float64(ty+1)*sy
		for tx := 0; tx < tw; tx++ {
			x0, x1 := float64(tx)*sx, float64(tx+1)*sx
			var acc [4]float64
			area := 0.0
			for y := int(y0); y < h && float64(y) < y1; y++ {
				fy := minf(y1, float64(y+1)) - maxf(y0, float64(y))
				if fy <= 0 {
					continue
				}
				for x := int(x0); x < w && float64(x) < x1; x++ {
					fx := minf(x1, float64(x+1)) - maxf(x0, float64(x))
					if fx <= 0 {
						continue
					}
					wgt := fx * fy
					p := src[y*w+x]
					for i := range acc {
						acc[i] += p[i] * wgt
					}
					area += wgt
				}
			}
			if area == 0 {
				continue
			}
			a := acc[3] / area
			var c rgb
			if acc[3] > 0 {
				c = rgb{to8(acc[0] / acc[3]), to8(acc[1] / acc[3]), to8(acc[2] / acc[3])}
			}
			out[(oy+ty)*Size+ox+tx] = pixel{c: c, a: a}
		}
	}
	return out
}

func to8(v float64) uint8 {
	switch {
	case v <= 0:
		return 0
	case v >= 1:
		return 255
	}
	return uint8(v*255 + 0.5)
}

func minf(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

func maxf(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

// quantize liefert ≤ n Farben per Median-Cut (bei ≤ n verschiedenen Farben exakt).
func quantize(cols []rgb, n int) []rgb {
	uniq := map[rgb]int{}
	for _, c := range cols {
		uniq[c]++
	}
	if len(uniq) <= n {
		out := make([]rgb, 0, len(uniq))
		for c := range uniq {
			out = append(out, c)
		}
		sortPalette(out, uniq)
		return out
	}
	boxes := [][]rgb{append([]rgb(nil), cols...)}
	for len(boxes) < n {
		// Box mit der größten Kanalspanne teilen
		bi, ch, best := -1, 0, -1
		for i, b := range boxes {
			if len(b) < 2 {
				continue
			}
			c, r := widest(b)
			if r > best {
				bi, ch, best = i, c, r
			}
		}
		if bi < 0 || best == 0 {
			break
		}
		b := boxes[bi]
		sort.Slice(b, func(i, j int) bool { return chanOf(b[i], ch) < chanOf(b[j], ch) })
		m := len(b) / 2
		boxes[bi] = b[:m]
		boxes = append(boxes, b[m:])
	}
	out := make([]rgb, 0, len(boxes))
	weight := map[rgb]int{}
	for _, b := range boxes {
		var r, g, bl int
		for _, c := range b {
			r += int(c.r)
			g += int(c.g)
			bl += int(c.b)
		}
		k := len(b)
		c := rgb{uint8((r + k/2) / k), uint8((g + k/2) / k), uint8((bl + k/2) / k)}
		if _, dup := weight[c]; !dup {
			out = append(out, c)
		}
		weight[c] += k
	}
	sortPalette(out, weight)
	return out
}

// sortPalette sortiert nach Häufigkeit (stabil, deterministisch).
func sortPalette(p []rgb, w map[rgb]int) {
	sort.Slice(p, func(i, j int) bool {
		if w[p[i]] != w[p[j]] {
			return w[p[i]] > w[p[j]]
		}
		a, b := p[i], p[j]
		if a.r != b.r {
			return a.r < b.r
		}
		if a.g != b.g {
			return a.g < b.g
		}
		return a.b < b.b
	})
}

func chanOf(c rgb, ch int) uint8 {
	switch ch {
	case 0:
		return c.r
	case 1:
		return c.g
	}
	return c.b
}

func widest(b []rgb) (ch, rng int) {
	lo := [3]int{255, 255, 255}
	hi := [3]int{}
	for _, c := range b {
		for i := 0; i < 3; i++ {
			v := int(chanOf(c, i))
			lo[i] = min(lo[i], v)
			hi[i] = max(hi[i], v)
		}
	}
	for i := 0; i < 3; i++ {
		if hi[i]-lo[i] > rng {
			ch, rng = i, hi[i]-lo[i]
		}
	}
	return
}

func nearest(pal []rgb, c rgb) int {
	best, bd := 0, -1
	for i, p := range pal {
		dr, dg, db := int(p.r)-int(c.r), int(p.g)-int(c.g), int(p.b)-int(c.b)
		d := 2*dr*dr + 4*dg*dg + 3*db*db
		if bd < 0 || d < bd {
			best, bd = i, d
		}
	}
	return best
}

// Cache hält aus Bildern erzeugte Symbole (Schlüssel: Datei + Änderungszeit + Größe).
type Cache struct {
	Dir string // Assets-Ordner

	mu sync.Mutex
	m  map[string]cacheEntry
}

type cacheEntry struct {
	mod  time.Time
	size int64
	s    Sprite
	err  error
}

// Asset liefert das Symbol zu einer Asset-ID aus dem Assets-Ordner.
func (c *Cache) Asset(id string) (Sprite, error) {
	if !AssetID.MatchString(id) {
		return Sprite{}, ErrNotFound
	}
	if strings.HasSuffix(id, ".svg") {
		return Sprite{}, ErrSVG
	}
	p := filepath.Join(c.Dir, id)
	fi, err := os.Stat(p)
	if err != nil {
		return Sprite{}, ErrNotFound
	}
	c.mu.Lock()
	if e, ok := c.m[id]; ok && e.mod.Equal(fi.ModTime()) && e.size == fi.Size() {
		c.mu.Unlock()
		return e.s, e.err
	}
	c.mu.Unlock()
	b, err := os.ReadFile(p)
	var s Sprite
	if err == nil {
		s, err = Decode(b)
	} else {
		err = ErrNotFound
	}
	c.mu.Lock()
	if c.m == nil {
		c.m = map[string]cacheEntry{}
	}
	c.m[id] = cacheEntry{mod: fi.ModTime(), size: fi.Size(), s: s, err: err}
	c.mu.Unlock()
	return s, err
}
