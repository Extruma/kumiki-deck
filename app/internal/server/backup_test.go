// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package server

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/extruma/kumiki-deck/internal/config"
)

func TestUIBackupAndReport(t *testing.T) {
	e := newEnv(t)
	h := e.ui.Handler()
	var r struct{ Backups []config.Backup }
	w := uiReq(t, h, "POST", "/api/backups", nil, nil)
	json.Unmarshal(w.Body.Bytes(), &r)
	if w.Code != 200 || len(r.Backups) != 1 || !strings.HasSuffix(r.Backups[0].Name, "-manuell.json") {
		t.Fatalf("sichern: %d %s", w.Code, w.Body)
	}
	name := r.Backups[0].Name
	// ändern, dann zurückholen
	e.store.Update(func(c *config.Config) error { c.Profiles[0].Name = "Geändert"; return nil })
	w = uiReq(t, h, "POST", "/api/backups/restore", strings.NewReader(`{"name":"`+name+`"}`), nil)
	if w.Code != 200 || e.store.Current().Profiles[0].Name == "Geändert" {
		t.Fatalf("zurückholen: %d %s", w.Code, w.Body)
	}
	if e.store.Current().Integrations.OBS.Password != "obs-geheim" {
		t.Fatal("Zugangsdaten verloren")
	}
	// Pfad-Tricks werden abgewiesen
	for _, n := range []string{"../config.json", `..\\config.json`, "config-x/../../a.json", ""} {
		if w := uiReq(t, h, "POST", "/api/backups/restore", strings.NewReader(`{"name":"`+n+`"}`), nil); w.Code != 400 {
			t.Fatalf("%q: %d", n, w.Code)
		}
	}
	// Fehlerbericht ohne Geheimnisse
	w = uiReq(t, h, "GET", "/api/report", nil, nil)
	body := w.Body.String()
	if w.Code != 200 || !strings.Contains(w.Header().Get("Content-Disposition"), "kumikideck-fehlerbericht-") || !strings.Contains(body, "0.2.0") {
		t.Fatalf("Bericht: %d %s", w.Code, w.Header())
	}
	for _, s := range []string{"obs-geheim", e.store.Current().Device.Token} {
		if strings.Contains(body, s) {
			t.Fatalf("Geheimnis im Bericht: %q", s)
		}
	}
}
