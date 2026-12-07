// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package server

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestUIKumikis(t *testing.T) {
	e := newEnv(t)
	h := e.ui.Handler()
	w := uiReq(t, h, "POST", "/api/kumikis", strings.NewReader(`{"name":"Büro","ip":"192.168.1.50","pass":"geheim1"}`), nil)
	if w.Code != 200 || strings.Contains(w.Body.String(), "geheim1") {
		t.Fatalf("anlegen: %d %s", w.Code, w.Body)
	}
	ks := e.store.Current().Kumikis
	if len(ks) != 1 || ks[0].ID != "k2" || ks[0].Pass != "geheim1" || ks[0].Name != "Büro" {
		t.Fatalf("gespeichert: %+v", ks)
	}
	// doppelte IP, ungültige IP, unbekanntes Profil
	for _, b := range []string{`{"ip":"192.168.1.50"}`, `{"ip":"8.8.8.8x"}`, `{"ip":"192.168.1.51","profile":"gibtsnicht"}`} {
		if w := uiReq(t, h, "POST", "/api/kumikis", strings.NewReader(b), nil); w.Code != 400 {
			t.Fatalf("%s: %d", b, w.Code)
		}
	}
	// ändern: maskiertes Passwort bleibt
	w = uiReq(t, h, "POST", "/api/kumikis", strings.NewReader(`{"id":"k2","name":"Office","ip":"192.168.1.50","pass":"••••"}`), nil)
	if k := e.store.Current().Kumiki("k2"); w.Code != 200 || k.Name != "Office" || k.Pass != "geheim1" {
		t.Fatalf("ändern: %d %+v", w.Code, k)
	}
	// PUT /api/config darf die Liste nicht verändern
	var raw map[string]json.RawMessage
	json.Unmarshal(uiReq(t, h, "GET", "/api/config", nil, nil).Body.Bytes(), &raw)
	raw["kumikis"] = json.RawMessage(`[]`)
	b, _ := json.Marshal(raw)
	if w := uiReq(t, h, "PUT", "/api/config", strings.NewReader(string(b)), nil); w.Code != 200 || len(e.store.Current().Kumikis) != 1 {
		t.Fatalf("PUT config: %d %s", w.Code, w.Body)
	}
	// Gerät mit dieser IP bekommt sein Modell, Status erscheint
	req := httptest.NewRequest("GET", "/api/deck/model", nil)
	req.RemoteAddr = "192.168.1.50:5555"
	req.Header.Set("Authorization", "Bearer "+e.store.Current().Device.Token)
	req.Header.Set("X-Kumiki-Widget", "extruma.deck")
	rw := httptest.NewRecorder()
	e.dev.ServeHTTP(rw, req)
	if rw.Code != 200 || e.dev.SeenAt("k2").IsZero() {
		t.Fatalf("Modell: %d", rw.Code)
	}
	if st := uiReq(t, h, "GET", "/api/status", nil, nil).Body.String(); !strings.Contains(st, `"id":"k2","connected":true`) {
		t.Fatalf("Status: %s", st)
	}
	// entfernen
	if w := uiReq(t, h, "POST", "/api/kumikis/remove", strings.NewReader(`{"id":"k2"}`), nil); w.Code != 200 || len(e.store.Current().Kumikis) != 0 {
		t.Fatalf("entfernen: %d", w.Code)
	}
}

func TestIsWinget(t *testing.T) {
	if !IsWinget(`C:\Users\Y\AppData\Local\Microsoft\WinGet\Packages\Extruma.KumikiDeck_Microsoft.Winget.Source_8wekyb3d8bbwe\kumikideck.exe`) || IsWinget(`C:\Users\Y\Downloads\kumikideck.exe`) {
		t.Fatal("IsWinget")
	}
}
