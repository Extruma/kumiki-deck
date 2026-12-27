// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package update

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// MaxExeBytes begrenzt den Download der EXE.
const MaxExeBytes = 64 << 20

// allowedHost: nur GitHub (Releases und dessen Download-Server) oder der Server der
// eingestellten Update-Quelle.
func allowedHost(u *url.URL, source string) bool {
	if u.Scheme != "https" {
		return false
	}
	h := strings.ToLower(u.Hostname())
	if h == "github.com" || strings.HasSuffix(h, ".githubusercontent.com") {
		return true
	}
	if s, err := url.Parse(source); err == nil && s.Scheme == "https" && strings.EqualFold(s.Hostname(), h) && !strings.EqualFold(h, "api.github.com") {
		return true
	}
	return false
}

func (c *Checker) client(source string) *http.Client {
	cl := &http.Client{Timeout: 5 * time.Minute}
	if c.HTTP != nil && c.HTTP.Transport != nil {
		cl.Transport = c.HTTP.Transport
	}
	cl.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) > 5 {
			return errors.New("zu viele Weiterleitungen")
		}
		if !allowedHost(req.URL, source) {
			return fmt.Errorf("Weiterleitung zu %s nicht erlaubt", req.URL.Hostname())
		}
		return nil
	}
	return cl
}

func get(ctx context.Context, cl *http.Client, raw, source string, max int64) ([]byte, error) {
	u, err := url.Parse(raw)
	if err != nil || !allowedHost(u, source) {
		return nil, fmt.Errorf("Download-Adresse nicht erlaubt: %s", raw)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "KumikiDeck-Update")
	resp, err := cl.Do(req)
	if err != nil {
		return nil, fmt.Errorf("Download fehlgeschlagen: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Download: HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, max+1))
	if err != nil {
		return nil, fmt.Errorf("Download abgebrochen: %v", err)
	}
	if int64(len(b)) > max {
		return nil, errors.New("Download zu groß")
	}
	return b, nil
}

// sumFor sucht in einer SHA256SUMS-Datei ("<hex>  <name>") die Prüfsumme für name.
func sumFor(sums []byte, name string) string {
	sc := bufio.NewScanner(bytes.NewReader(sums))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name && len(f[0]) == 64 {
			return strings.ToLower(f[0])
		}
	}
	return ""
}

// Download lädt die neue EXE der zuletzt gefundenen Version, prüft die SHA-256-Summe
// (Pflicht) und schreibt sie nach dst. Liefert die installierte Version.
func (c *Checker) Download(ctx context.Context, dst string) (string, error) {
	in := c.Info()
	if !in.Available {
		return "", errors.New("keine neuere Version gefunden – erst „Jetzt prüfen“")
	}
	if in.Download == "" {
		return "", errors.New("diese Version hat keine EXE zum Herunterladen – bitte über die Release-Seite aktualisieren")
	}
	cl := c.client(in.Source)
	want := in.SHA256
	if want == "" && in.Sums != "" {
		sums, err := get(ctx, cl, in.Sums, in.Source, 64<<10)
		if err != nil {
			return "", err
		}
		u, _ := url.Parse(in.Download)
		want = sumFor(sums, path.Base(u.Path))
	}
	if len(want) != 64 {
		return "", errors.New("keine Prüfsumme zur neuen Version gefunden – Installation abgebrochen")
	}
	b, err := get(ctx, cl, in.Download, in.Source, MaxExeBytes)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	if hex.EncodeToString(sum[:]) != want {
		return "", errors.New("Prüfsumme stimmt nicht – Datei beschädigt oder verändert, Installation abgebrochen")
	}
	if len(b) < 2 || b[0] != 'M' || b[1] != 'Z' {
		return "", errors.New("Download ist keine Windows-Programmdatei")
	}
	if err := os.WriteFile(dst, b, 0o755); err != nil {
		return "", fmt.Errorf("neue Version kann nicht gespeichert werden: %v", err)
	}
	return in.Latest, nil
}

// Replace tauscht exe gegen newFile: die laufende Datei wird zu exe+".old" umbenannt
// (unter Windows erlaubt), die neue an ihre Stelle gesetzt. Bei einem Fehler wird
// zurückgerollt.
func Replace(exe, newFile string) error {
	old := exe + ".old"
	_ = os.Remove(old)
	if err := os.Rename(exe, old); err != nil {
		return fmt.Errorf("alte Version kann nicht beiseitegelegt werden: %v", err)
	}
	if err := os.Rename(newFile, exe); err != nil {
		_ = os.Rename(old, exe)
		return fmt.Errorf("neue Version kann nicht eingesetzt werden: %v", err)
	}
	return nil
}

// Cleanup entfernt die beiseitegelegte alte Version (nach dem Neustart; ggf. mehrmals,
// bis der alte Prozess beendet ist).
func Cleanup(ctx context.Context, exe string) {
	old := exe + ".old"
	for i := 0; i < 30; i++ {
		if err := os.Remove(old); err == nil || errors.Is(err, os.ErrNotExist) {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}

// StableName ist der feste Dateiname der App im Ordner der laufenden EXE. Heruntergeladene
// Dateien heißen kumikideck-<Version>.exe; nach einem Update liegt dort nur noch kumikideck.exe.
func StableName(exe string) string {
	return filepath.Join(filepath.Dir(exe), "kumikideck.exe")
}

var versionedRe = regexp.MustCompile(`(?i)^kumikideck-(\d+\.\d+\.\d+)\.exe$`)

// CleanupOld löscht im Ordner der EXE ältere Fassungen (kumikideck-<Version>.exe mit
// kleinerer Version als current).
// Läuft eine alte Fassung noch (gerade beendet), wird einige Sekunden lang erneut versucht.
func CleanupOld(ctx context.Context, exe, current string, logf func(string, ...any)) {
	dir := filepath.Dir(exe)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	var del []string
	for _, e := range entries {
		p := filepath.Join(dir, e.Name())
		if e.IsDir() || strings.EqualFold(p, exe) {
			continue
		}
		if m := versionedRe.FindStringSubmatch(e.Name()); m != nil && Newer(current, m[1]) {
			del = append(del, p)
		}
	}
	for _, p := range del {
		for i := 0; i < 20; i++ {
			if err := os.Remove(p); err == nil || errors.Is(err, os.ErrNotExist) {
				if logf != nil {
					logf("Alte Fassung gelöscht: %s", filepath.Base(p))
				}
				break
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(500 * time.Millisecond):
			}
		}
	}
}
