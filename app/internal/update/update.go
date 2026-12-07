// Copyright 2026 Yannik Blees / Extruma. MIT License.

// Package update prüft, ob es eine neuere Version der App gibt. Es wird nur eine
// kleine JSON-Datei gelesen – nichts heruntergeladen oder installiert.
//
// Unterstützte Antworten:
//   - GitHub-Releases (…/releases/latest): {"tag_name":"v0.4.5","html_url":"…","body":"…"}
//   - eigene Datei (z. B. auf extruma.de):  {"version":"0.4.5","url":"…","notes":"…"}
package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// DefaultURL ist die Release-Seite des Projekts.
const DefaultURL = "https://api.github.com/repos/extruma/kumiki-deck/releases/latest"

// Info beschreibt die neueste verfügbare Version.
type Info struct {
	Checked   string `json:"checked"`   // RFC3339 der letzten Prüfung
	Latest    string `json:"latest"`    // z. B. "0.4.5"
	URL       string `json:"url"`       // Download-/Release-Seite
	Notes     string `json:"notes"`     // gekürzte Änderungen
	Available bool   `json:"available"` // Latest > aktuelle Version
	Error     string `json:"error,omitempty"`
}

// Checker prüft periodisch.
type Checker struct {
	Current string
	URL     string
	HTTP    *http.Client
	OnNew   func(Info) // einmal je neuer Version

	mu       sync.Mutex
	info     Info
	notified string
}

// Info liefert das letzte Ergebnis.
func (c *Checker) Info() Info {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.info
}

// SetURL ändert die Update-Quelle (threadsicher).
func (c *Checker) SetURL(u string) {
	c.mu.Lock()
	c.URL = u
	c.mu.Unlock()
}

// Check fragt jetzt nach.
func (c *Checker) Check(ctx context.Context) Info {
	c.mu.Lock()
	url := c.URL
	c.mu.Unlock()
	if url == "" {
		url = DefaultURL
	}
	cl := c.HTTP
	if cl == nil {
		cl = &http.Client{Timeout: 10 * time.Second}
	}
	in := Info{Checked: time.Now().Format(time.RFC3339)}
	latest, link, notes, err := fetch(ctx, cl, url)
	if err != nil {
		in.Error = err.Error()
	} else {
		in.Latest, in.URL, in.Notes = latest, link, notes
		in.Available = Newer(latest, c.Current)
	}
	c.mu.Lock()
	c.info = in
	notify := in.Available && c.notified != in.Latest
	if notify {
		c.notified = in.Latest
	}
	c.mu.Unlock()
	if notify && c.OnNew != nil {
		c.OnNew(in)
	}
	return in
}

// Run prüft nach kurzer Wartezeit und dann täglich, bis ctx endet.
func (c *Checker) Run(ctx context.Context, enabled func() bool) {
	t := time.NewTimer(15 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if enabled == nil || enabled() {
			cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
			c.Check(cctx)
			cancel()
		}
		t.Reset(24 * time.Hour)
	}
}

func fetch(ctx context.Context, cl *http.Client, url string) (version, link, notes string, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", "", "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json, application/json")
	req.Header.Set("User-Agent", "KumikiDeck-Updatecheck")
	resp, err := cl.Do(req)
	if err != nil {
		return "", "", "", errors.New("Update-Server nicht erreichbar")
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return "", "", "", errors.New("noch keine Version veröffentlicht")
	}
	if resp.StatusCode != http.StatusOK {
		return "", "", "", fmt.Errorf("Update-Server antwortet mit HTTP %d", resp.StatusCode)
	}
	var r struct {
		Tag     string `json:"tag_name"`
		HTML    string `json:"html_url"`
		Body    string `json:"body"`
		Version string `json:"version"`
		URL     string `json:"url"`
		Notes   string `json:"notes"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 256<<10)).Decode(&r); err != nil {
		return "", "", "", errors.New("Antwort des Update-Servers nicht lesbar")
	}
	version, link, notes = r.Version, r.URL, r.Notes
	if version == "" {
		version, link, notes = r.Tag, r.HTML, r.Body
	}
	version = strings.TrimPrefix(strings.TrimSpace(version), "v")
	if version == "" {
		return "", "", "", errors.New("keine Versionsangabe gefunden")
	}
	if !strings.HasPrefix(link, "https://") {
		link = ""
	}
	if r := []rune(notes); len(r) > 400 {
		notes = string(r[:400]) + "…"
	}
	return version, link, notes, nil
}

// Newer meldet, ob a eine höhere Version als b ist (Zahlen durch Punkte getrennt).
func Newer(a, b string) bool {
	pa, pb := parts(a), parts(b)
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		if x != y {
			return x > y
		}
	}
	return false
}

func parts(v string) []int {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if i := strings.IndexAny(v, "-+ "); i >= 0 {
		v = v[:i]
	}
	var out []int
	for _, p := range strings.Split(v, ".") {
		n, _ := strconv.Atoi(p)
		out = append(out, n)
	}
	return out
}
