// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package server

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/extruma/kumiki-deck/internal/config"
	"github.com/extruma/kumiki-deck/internal/remote"
)

// linkEnv startet den Geräte-Server (HTTPS, 127.0.0.1) einer Testumgebung.
func linkEnv(t *testing.T) (*env, http.Handler, int) {
	t.Helper()
	e := newEnv(t)
	cert, err := LoadOrCreateCert(e.dir)
	if err != nil {
		t.Fatal(err)
	}
	fp, _ := Fingerprint(cert)
	e.ui.Fingerprint = fp
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	if _, err := e.store.Update(func(c *config.Config) error { c.Device.Port = port; return nil }); err != nil {
		t.Fatal(err)
	}
	e.ui.PCClient = &remote.Client{Store: e.store}
	e.ui.Pin = &remote.Pin{}
	e.dev.Pin = e.ui.Pin
	h := e.ui.Handler()
	e.dev.SetUI(e.ui)
	srv := NewDeviceServer(e.dev, cert, 0)
	go srv.ServeTLS(ln, "", "")
	t.Cleanup(func() { srv.Close() })
	return e, h, port
}

func TestPairByPinAndSharedDecks(t *testing.T) {
	main, mh, _ := linkEnv(t)
	sec, sh, secPort := linkEnv(t)
	main.ui.Scan = func(ctx context.Context, port int) []remote.Candidate {
		return remote.Scan(ctx, []string{"127.0.0.1"}, secPort, nil)
	}
	// Ohne „steuern lassen“ wird nichts gefunden
	if w := uiReq(t, mh, "POST", "/api/pcs/pin", strings.NewReader(`{"pin":"123456"}`), nil); w.Code != http.StatusNotFound {
		t.Fatalf("ohne Freigabe: %d %s", w.Code, w.Body)
	}
	if w := uiReq(t, sh, "POST", "/api/remote", strings.NewReader(`{"enabled":true}`), nil); w.Code != 200 {
		t.Fatalf("Freigabe: %d %s", w.Code, w.Body)
	}
	// Falscher PIN
	pin, _ := sec.ui.Pin.Current()
	wrong := "000000"
	if pin == wrong {
		wrong = "000001"
	}
	// Loopback wird von Scan übersprungen → für den Test direkt die Adresse erlauben
	if w := uiReq(t, mh, "POST", "/api/pcs/pin", strings.NewReader(`{"pin":"`+wrong+`"}`), nil); w.Code != http.StatusForbidden {
		t.Fatalf("falscher PIN: %d %s", w.Code, w.Body)
	}
	pin, _ = sec.ui.Pin.Current()
	w := uiReq(t, mh, "POST", "/api/pcs/pin", strings.NewReader(`{"pin":"`+pin+`"}`), nil)
	if w.Code != 200 {
		t.Fatalf("Koppeln: %d %s", w.Code, w.Body)
	}
	mc := main.store.Current()
	if len(mc.PCs) != 1 || mc.PCs[0].Link == "" || mc.PCs[0].Token != sec.store.Current().Remote.Token {
		t.Fatalf("Haupt-PC: %+v", mc.PCs)
	}
	m := sec.store.Current().Remote.Main
	if m == nil || m.Token != mc.PCs[0].Link || m.Self != mc.PCs[0].ID || m.Fingerprint != main.ui.Fingerprint {
		t.Fatalf("Zweitrechner: %+v", m)
	}
	if strings.Contains(w.Body.String(), mc.PCs[0].Link) {
		t.Fatal("Link-Token in der Antwort")
	}
	// PIN ist verbraucht
	if sec.ui.Pin.Check(pin) {
		t.Fatal("PIN zweimal nutzbar")
	}

	// Der Zweitrechner zeigt die Decks des Haupt-PCs …
	if _, err := main.store.Update(func(c *config.Config) error { c.Profiles[0].Name = "Vom Haupt-PC"; return nil }); err != nil {
		t.Fatal(err)
	}
	g := uiReq(t, sh, "GET", "/api/config", nil, nil)
	if g.Code != 200 || !strings.Contains(g.Body.String(), "Vom Haupt-PC") {
		t.Fatalf("Konfig über Zweitrechner: %d %s", g.Code, g.Body)
	}
	if strings.Contains(g.Body.String(), mc.PCs[0].Token) || strings.Contains(g.Body.String(), mc.PCs[0].Link) {
		t.Fatal("Geheimnisse sichtbar")
	}
	// … und speichert dort
	var c map[string]any
	_ = json.Unmarshal(g.Body.Bytes(), &c)
	c["profiles"].([]any)[0].(map[string]any)["name"] = "Vom Zweitrechner"
	b, _ := json.Marshal(c)
	if p := uiReq(t, sh, "PUT", "/api/config", strings.NewReader(string(b)), nil); p.Code != 200 {
		t.Fatalf("Speichern über Zweitrechner: %d %s", p.Code, p.Body)
	}
	if n := main.store.Current().Profiles[0].Name; n != "Vom Zweitrechner" {
		t.Fatalf("Haupt-PC hat %q", n)
	}
	if sec.store.Current().Profiles[0].Name == "Vom Zweitrechner" {
		t.Fatal("eigene Konfig des Zweitrechners geändert")
	}
	if main.store.Current().PCs[0].Token == "" || main.store.Current().PCs[0].Link == "" {
		t.Fatal("Geheimnisse beim Speichern verloren")
	}
	// Veraltete Ansicht (z. B. die eigenen Decks des Zweitrechners von vor der Kopplung) überschreibt nichts
	if p := uiReq(t, sh, "PUT", "/api/config", strings.NewReader(string(b)), nil); p.Code != http.StatusConflict {
		t.Fatalf("veraltete Ansicht: %d %s", p.Code, p.Body)
	}
	if n := main.store.Current().Profiles[0].Name; n != "Vom Zweitrechner" {
		t.Fatalf("Haupt-PC hat %q", n)
	}
	// Modell: zweiter Abruf kommt per ETag aus dem Zwischenspeicher (304 vom Haupt-PC)
	m1 := uiReq(t, sh, "GET", "/api/model", nil, nil)
	proxyCache.Lock()
	cachedTag := proxyCache.etag
	proxyCache.Unlock()
	m2 := uiReq(t, sh, "GET", "/api/model", nil, nil)
	if m1.Code != 200 || m2.Code != 200 || m1.Body.String() != m2.Body.String() || cachedTag == "" {
		t.Fatalf("Modell über Zweitrechner: %d/%d etag=%q", m1.Code, m2.Code, cachedTag)
	}
	// Status: Kopplung sichtbar
	st := uiReq(t, sh, "GET", "/api/status", nil, nil)
	if !strings.Contains(st.Body.String(), `"link":{`) || !strings.Contains(st.Body.String(), `"online":true`) {
		t.Fatalf("Status: %s", st.Body)
	}
	// Nur lokal: Protokoll und Zurücksetzen kommen nie vom Haupt-PC
	for _, p := range []string{"/api/log", "/api/report"} {
		if !isLocalOnly(p) || forwardable(p) {
			t.Fatalf("%s wird weitergeleitet", p)
		}
	}
	// Haupt-PC lehnt lokale Pfade auch direkt ab
	req, _ := http.NewRequest("GET", "/api/remote/ui/api/log", nil)
	req.Header.Set("Authorization", "Bearer "+mc.PCs[0].Link)
	rec := httptest.NewRecorder()
	main.dev.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("lokaler Pfad: %d", rec.Code)
	}
	req, _ = http.NewRequest("GET", "/api/remote/ui/api/config", nil)
	req.Header.Set("Authorization", "Bearer falsch-falsch-falsch-falsch")
	rec = httptest.NewRecorder()
	main.dev.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("falsches Link-Token: %d", rec.Code)
	}

	// Entfernen am Haupt-PC → Zweitrechner zeigt wieder eigene Decks
	if r := uiReq(t, mh, "POST", "/api/pcs/remove", strings.NewReader(`{"id":"`+mc.PCs[0].ID+`"}`), nil); r.Code != 200 {
		t.Fatalf("Entfernen: %d %s", r.Code, r.Body)
	}
	deadline := time.Now().Add(5 * time.Second)
	for sec.store.Current().Remote.Main != nil && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if sec.store.Current().Remote.Main != nil {
		t.Fatal("Zweitrechner noch gekoppelt")
	}
}

func TestPinRotationAndLock(t *testing.T) {
	now := time.Unix(1000, 0)
	p := &remote.Pin{}
	remote.SetPinClock(p, func() time.Time { return now })
	a, until := p.Current()
	if len(a) != 6 || until.Sub(now) != remote.PinLifetime {
		t.Fatalf("PIN %q bis %v", a, until)
	}
	if b, _ := p.Current(); b != a {
		t.Fatal("PIN wechselt zu früh")
	}
	now = now.Add(remote.PinLifetime)
	if b, _ := p.Current(); b == a && b != "" {
		// sehr selten gleich – dann reicht es, dass ein neuer erzeugt wurde
		t.Log("gleicher PIN gewürfelt")
	}
	// drei Fehlversuche → neuer PIN
	cur, _ := p.Current()
	bad := "999999"
	if cur == bad {
		bad = "999998"
	}
	for i := 0; i < 3; i++ {
		if p.Check(bad) {
			t.Fatal("falscher PIN angenommen")
		}
	}
	if p.Check(cur) {
		t.Fatal("alter PIN nach drei Fehlversuchen noch gültig")
	}
	// zehn Fehlversuche in 5 Minuten → Sperre
	for i := 0; i < 12; i++ {
		c, _ := p.Current()
		b := "999999"
		if c == b {
			b = "999998"
		}
		p.Check(b)
	}
	if c, _ := p.Current(); c != "" {
		t.Fatal("keine Sperre nach vielen Fehlversuchen")
	}
	now = now.Add(5*time.Minute + time.Second)
	if c, _ := p.Current(); c == "" {
		t.Fatal("Sperre endet nicht")
	}
}
