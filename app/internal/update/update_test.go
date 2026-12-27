// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package update

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"0.4.5", "0.4.4", true}, {"v0.5.0", "0.4.9", true}, {"0.4.4", "0.4.4", false}, {"0.4.10", "0.4.9", true}, {"0.4", "0.4.1", false}, {"1.0.0-beta", "0.9.9", true}} {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("%s > %s: %v", c.a, c.b, got)
		}
	}
}

func TestCheckFormats(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/gh" {
			w.Write([]byte(`{"tag_name":"v0.5.0","html_url":"https://github.com/x/y/releases/tag/v0.5.0","body":"Neu"}`))
			return
		}
		if r.URL.Path == "/own" {
			w.Write([]byte(`{"version":"0.4.4","url":"https://extruma.de/kumiki-deck"}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	n := 0
	c := &Checker{Current: "0.4.4", URL: srv.URL + "/gh", OnNew: func(Info) { n++ }}
	in := c.Check(context.Background())
	if !in.Available || in.Latest != "0.5.0" || in.URL == "" || n != 1 {
		t.Fatalf("%+v n=%d", in, n)
	}
	c.Check(context.Background())
	if n != 1 {
		t.Fatal("doppelt benachrichtigt")
	}
	c.URL = srv.URL + "/own"
	if in := c.Check(context.Background()); in.Available || in.Latest != "0.4.4" {
		t.Fatalf("%+v", in)
	}
	c.URL = srv.URL + "/nix"
	if in := c.Check(context.Background()); in.Error == "" {
		t.Fatal("404 ohne Fehler")
	}
}

func TestDownloadVerifiesSum(t *testing.T) {
	exe := append([]byte("MZ"), bytes.Repeat([]byte{1}, 1000)...)
	sum := sha256.Sum256(exe)
	var srvURL string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest":
			fmt.Fprintf(w, `{"tag_name":"v9.9.9","html_url":"%[1]s/rel","assets":[{"name":"kumikideck-9.9.9.exe","browser_download_url":"%[1]s/kumikideck-9.9.9.exe"},{"name":"SHA256SUMS-9.9.9.txt","browser_download_url":"%[1]s/sums"}]}`, srvURL)
		case "/sums":
			fmt.Fprintf(w, "%x  kumikideck-9.9.9.exe\n%x  extruma-deck-widget-9.9.9.zip\n", sum, sum)
		case "/kumikideck-9.9.9.exe":
			w.Write(exe)
		}
	}))
	defer srv.Close()
	srvURL = srv.URL
	c := &Checker{Current: "0.5.5", URL: srv.URL + "/latest", HTTP: srv.Client()}
	in := c.Check(context.Background())
	if !in.Available || in.Download == "" || in.Sums == "" {
		t.Fatalf("%+v", in)
	}
	dir := t.TempDir()
	dst := filepath.Join(dir, "new.exe")
	if v, err := c.Download(context.Background(), dst); err != nil || v != "9.9.9" {
		t.Fatal(v, err)
	}
	if b, _ := os.ReadFile(dst); !bytes.Equal(b, exe) {
		t.Fatal("Inhalt")
	}
	// falsche Prüfsumme → Abbruch
	c.mu.Lock()
	c.info.Sums, c.info.SHA256 = "", strings.Repeat("0", 64)
	c.mu.Unlock()
	if _, err := c.Download(context.Background(), dst); err == nil || !strings.Contains(err.Error(), "Prüfsumme") {
		t.Fatal(err)
	}
	// fremder Host → nicht erlaubt
	c.mu.Lock()
	c.info.SHA256, c.info.Download, c.info.Source = hex.EncodeToString(sum[:]), "https://evil.example/x.exe", srv.URL
	c.mu.Unlock()
	if _, err := c.Download(context.Background(), dst); err == nil || !strings.Contains(err.Error(), "nicht erlaubt") {
		t.Fatal(err)
	}
}

func TestReplace(t *testing.T) {
	dir := t.TempDir()
	exe, nw := filepath.Join(dir, "app.exe"), filepath.Join(dir, "app.exe.new")
	os.WriteFile(exe, []byte("alt"), 0o755)
	os.WriteFile(nw, []byte("neu"), 0o755)
	if err := Replace(exe, nw); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "neu" {
		t.Fatal(string(b))
	}
	if b, _ := os.ReadFile(exe + ".old"); string(b) != "alt" {
		t.Fatal("old")
	}
	Cleanup(context.Background(), exe)
	if _, err := os.Stat(exe + ".old"); !os.IsNotExist(err) {
		t.Fatal("old nicht entfernt")
	}
}

func TestCleanupOld(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"kumikideck-0.6.9.exe", "kumikideck-0.6.12.exe", "kumikideck-0.6.13.exe", "kumikideck.exe", "andere.exe", "kumikideck-0.7.0.exe"} {
		os.WriteFile(filepath.Join(dir, n), []byte("x"), 0o600)
	}
	exe := filepath.Join(dir, "kumikideck.exe")
	CleanupOld(context.Background(), exe, "0.6.13", nil)
	for n, want := range map[string]bool{"kumikideck-0.6.9.exe": false, "kumikideck-0.6.12.exe": false, "kumikideck-0.6.13.exe": true, "kumikideck.exe": true, "andere.exe": true, "kumikideck-0.7.0.exe": true} {
		_, err := os.Stat(filepath.Join(dir, n))
		if (err == nil) != want {
			t.Errorf("%s: vorhanden=%v, erwartet %v", n, err == nil, want)
		}
	}
	if StableName(filepath.Join(dir, "kumikideck-0.6.13.exe")) != exe {
		t.Fatal("StableName")
	}
}
