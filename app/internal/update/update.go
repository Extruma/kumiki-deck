// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

// Package update prüft, ob es eine neuere Version der App gibt (kleine JSON-Datei) und
// installiert sie auf Wunsch (install.go: Download, SHA-256-Prüfung, EXE austauschen).
//
// Unterstützte Antworten:
//   - GitHub-Releases (…/releases/latest): {"tag_name":"v0.4.5","html_url":"…","body":"…",
//     "assets":[{"name":"kumikideck-0.4.5.exe","browser_download_url":"…"},
//     {"name":"SHA256SUMS-0.4.5.txt","browser_download_url":"…"}]}
//   - eigene Datei (z. B. auf extruma.de):  {"version":"0.4.5","url":"…","notes":"…",
//     "download":"https://…/kumikideck-0.4.5.exe","sha256":"<hex>"}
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
const DefaultURL = "https://api.github.com/repos/Extruma/kumiki-deck/releases/latest"

// Info beschreibt die neueste verfügbare Version.
type Info struct {
	Checked   string `json:"checked"`   // RFC3339 der letzten Prüfung
	Latest    string `json:"latest"`    // z. B. "0.4.5"
	URL       string `json:"url"`       // Download-/Release-Seite
	Notes     string `json:"notes"`     // gekürzte Änderungen
	Available bool   `json:"available"` // Latest > aktuelle Version
	Error     string `json:"error,omitempty"`
	Download  string `json:"download,omitempty"` // direkte EXE (für die Installation aus der App)
	Sums      string `json:"-"`                  // SHA256SUMS-Datei des Releases
	SHA256    string `json:"-"`                  // oder Prüfsumme direkt (eigene Datei)
	Source    string `json:"-"`                  // abgefragte Update-Adresse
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
	in := Info{Checked: time.Now().Format(time.RFC3339), Source: url}
	r, err := fetch(ctx, cl, url)
	if err != nil {
		in.Error = err.Error()
	} else {
		in.Latest, in.URL, in.Notes = r.version, r.link, r.notes
		in.Download, in.Sums, in.SHA256 = r.download, r.sums, r.sha
		in.Available = Newer(r.version, c.Current)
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

type release struct{ version, link, notes, download, sums, sha string }

func fetch(ctx context.Context, cl *http.Client, url string) (release, error) {
	var out release
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return out, err
	}
	req.Header.Set("Accept", "application/vnd.github+json, application/json")
	req.Header.Set("User-Agent", "KumikiDeck-Updatecheck")
	resp, err := cl.Do(req)
	if err != nil {
		return out, errors.New("Update-Server nicht erreichbar")
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return out, errors.New("noch keine Version veröffentlicht")
	}
	if resp.StatusCode != http.StatusOK {
		return out, fmt.Errorf("Update-Server antwortet mit HTTP %d", resp.StatusCode)
	}
	var r struct {
		Tag      string `json:"tag_name"`
		HTML     string `json:"html_url"`
		Body     string `json:"body"`
		Version  string `json:"version"`
		URL      string `json:"url"`
		Notes    string `json:"notes"`
		Download string `json:"download"`
		SHA256   string `json:"sha256"`
		Assets   []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 512<<10)).Decode(&r); err != nil {
		return out, errors.New("Antwort des Update-Servers nicht lesbar")
	}
	out.version, out.link, out.notes, out.download, out.sha = r.Version, r.URL, r.Notes, r.Download, strings.ToLower(strings.TrimSpace(r.SHA256))
	if out.version == "" {
		out.version, out.link, out.notes = r.Tag, r.HTML, r.Body
	}
	out.version = strings.TrimPrefix(strings.TrimSpace(out.version), "v")
	if out.version == "" {
		return out, errors.New("keine Versionsangabe gefunden")
	}
	for _, a := range r.Assets {
		switch strings.ToLower(a.Name) {
		case "kumikideck-" + out.version + ".exe":
			out.download = a.URL
		case "sha256sums-" + out.version + ".txt":
			out.sums = a.URL
		}
	}
	for _, u := range []*string{&out.link, &out.download, &out.sums} {
		if !strings.HasPrefix(*u, "https://") {
			*u = ""
		}
	}
	if r := []rune(out.notes); len(r) > 400 {
		out.notes = string(r[:400]) + "…"
	}
	return out, nil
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
