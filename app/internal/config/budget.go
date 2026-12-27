// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package config

import (
	"fmt"
	"net"
	"net/url"
	"strings"

	"github.com/extruma/kumiki-deck/internal/sprite"
)

// Grenzen einer Canvas-Szene (PROTOCOL.md §0/§3).
const (
	MaxSceneEntries = 32
	StatusEntries   = 1 // Statuszeile mindestens 1 Eintrag (bei vollen Seiten kompakt, sonst 4)
	MaxScenePixels  = 4096
	SpritePixels    = sprite.Size * sprite.Size
)

// Budget beschreibt, was eine Seite auf dem Kumiki braucht. Entries/Pixels gelten für
// die volle Darstellung (Rechteck + Symbol + Label je Taste, plus 1 Eintrag Statuszeile – bei Platz zeichnet das Widget sie mit 4 Einträgen);
// Mode ist die Darstellung, die passt: "voll", "symbol" (Label entfällt bei Tasten mit
// Symbol) oder "label" (zusätzlich entfällt das Symbol bei Tasten mit Label).
type Budget struct {
	Entries int    `json:"entries"`
	Pixels  int    `json:"pixels"`
	Mode    string `json:"mode"`
}

// HasIcon meldet, ob eine Taste (in einem ihrer Zustände) ein Symbol zeigt.
func (b *Button) HasIcon() bool {
	known := func(icon, image string) bool {
		if sprite.IsRasterAsset(image) {
			return true
		}
		_, ok := sprite.Glyph(icon, "")
		return ok
	}
	if b.IconShown(false) && known(b.Style.Icon, b.Style.Image) {
		return true
	}
	return b.IconShown(true) && (known(b.On.Icon, b.On.Image) || known(b.Style.Icon, b.Style.Image))
}

// HasLabel meldet, ob eine Taste (in einem ihrer Zustände) eine Beschriftung zeigt.
func (b *Button) HasLabel() bool {
	return b.Style.ShowLabel && (b.Style.Label != "" || b.On.Label != "")
}

// PageBudget berechnet das Seitenbudget.
func PageBudget(pg *Page) Budget {
	full, reduced, pxFull, pxLabel := StatusEntries, StatusEntries, 0, 0
	for i := range pg.Buttons {
		b := &pg.Buttons[i]
		ic, lb := b.HasIcon(), b.HasLabel()
		full++
		reduced++
		if ic {
			full++
			pxFull += SpritePixels
			if !lb {
				pxLabel += SpritePixels
			}
		}
		if lb {
			full++
			if b.Style.Label2 != "" || b.On.Label2 != "" || strings.Contains(b.Style.Label+b.On.Label, "{br}") {
				full++ // zweite Zeile
				reduced++
			}
		}
		if ic || lb {
			reduced++
		}
	}
	bud := Budget{Entries: full, Pixels: pxFull, Mode: "voll"}
	switch {
	case full <= MaxSceneEntries && pxFull <= MaxScenePixels:
	case reduced <= MaxSceneEntries && pxFull <= MaxScenePixels:
		bud.Mode = "symbol"
	default:
		bud.Mode = "label"
		_ = pxLabel
	}
	return bud
}

// Warnings liefert Hinweise, die das Speichern nicht verhindern (Seitenbudget).
func (c *Config) Warnings() []ValidationError {
	var out []ValidationError
	if h := c.Integrations.HomeAssistant; h.Enabled && h.Token != "" {
		if u, err := url.Parse(h.URL); err == nil && u.Scheme == "http" && !isLoopback(u.Hostname()) {
			out = append(out, ValidationError{Path: "integrations.homeassistant.url", Msg: "Home Assistant läuft über http:// – das Token geht unverschlüsselt durchs Netz. Wenn möglich https:// verwenden."})
		}
	}
	for i := range c.Profiles {
		for j := range c.Profiles[i].Pages {
			pg := &c.Profiles[i].Pages[j]
			b := PageBudget(pg)
			path := fmt.Sprintf("profiles[%d].pages[%d]", i, j)
			switch b.Mode {
			case "symbol":
				out = append(out, ValidationError{Path: path, Msg: fmt.Sprintf(
					"Seite „%s“ braucht %d von %d Zeichen-Einträgen – auf dem Kumiki entfällt bei Tasten mit Symbol die Beschriftung",
					pg.Name, b.Entries, MaxSceneEntries)})
			case "label":
				out = append(out, ValidationError{Path: path, Msg: fmt.Sprintf(
					"Seite „%s“ ist zu voll für den Kumiki (%d Einträge, %d Symbol-Pixel) – Symbole entfallen bei Tasten mit Beschriftung",
					pg.Name, b.Entries, b.Pixels)})
			}
		}
	}
	return out
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// lineCount zählt die Zeilen eines Labels (getrennt durch {br}, plus „2. Zeile“; höchstens 4).
func lineCount(l, l2 string) int {
	n := 0
	for _, p := range append(strings.Split(l, "{br}"), l2) {
		if strings.TrimSpace(p) != "" {
			n++
		}
	}
	return min(n, 4)
}
