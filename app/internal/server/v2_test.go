// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package server

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
	"time"

	"github.com/extruma/kumiki-deck/internal/config"
	"github.com/extruma/kumiki-deck/internal/sender"
	"github.com/extruma/kumiki-deck/internal/sender/sendertest"
)

func TestUIRelayEndpoints(t *testing.T) {
	e := newEnv(t)
	h := e.ui.Handler()
	old := e.store.Current().Relay.Topic
	w := uiReq(t, h, "POST", "/api/relay/topic", nil, nil)
	var r RelayJSON
	json.Unmarshal(w.Body.Bytes(), &r)
	if w.Code != 200 || r.Topic == old || !strings.HasPrefix(r.Topic, "kd-") || r.Topic != e.store.Current().Relay.Topic {
		t.Fatalf("neues Topic: %d %s", w.Code, w.Body)
	}
	w = uiReq(t, h, "PUT", "/api/relay", strings.NewReader(`{"enabled":true,"server":"https://ntfy.example.de/","topic":"kd-eigenes","token":"tk_123"}`), nil)
	json.Unmarshal(w.Body.Bytes(), &r)
	c := e.store.Current().Relay
	if w.Code != 200 || !r.TokenSet || strings.Contains(w.Body.String(), "tk_123") || c.Server != "https://ntfy.example.de" || c.Token != "tk_123" || c.Topic != "kd-eigenes" {
		t.Fatalf("PUT relay: %d %s %+v", w.Code, w.Body, c)
	}
	// maskiertes Token bleibt, fehlende Felder bleiben
	w = uiReq(t, h, "PUT", "/api/relay", strings.NewReader(`{"enabled":false,"token":"••••"}`), nil)
	if c := e.store.Current().Relay; w.Code != 200 || c.Enabled || c.Token != "tk_123" || c.Topic != "kd-eigenes" {
		t.Fatalf("Maske: %d %+v", w.Code, c)
	}
	w = uiReq(t, h, "PUT", "/api/relay", strings.NewReader(`{"enabled":true,"topic":"mit/schrägstrich"}`), nil)
	var ve struct{ Error, Path string }
	json.Unmarshal(w.Body.Bytes(), &ve)
	if w.Code != 400 || ve.Path != "relay.topic" {
		t.Fatalf("Validierung: %d %s", w.Code, w.Body)
	}
	// /api/config maskiert das Relais-Token, PUT ohne relay-Abschnitt (alte UI) behält es
	w = uiReq(t, h, "GET", "/api/config", nil, nil)
	if strings.Contains(w.Body.String(), "tk_123") {
		t.Fatal("Relais-Token im Klartext")
	}
	var raw map[string]json.RawMessage
	json.Unmarshal(w.Body.Bytes(), &raw)
	delete(raw, "relay")
	delete(raw, "sender")
	b, _ := json.Marshal(raw)
	if w := uiReq(t, h, "PUT", "/api/config", bytes.NewReader(b), nil); w.Code != 200 || e.store.Current().Relay.Token != "tk_123" || e.store.Current().Relay.Topic != "kd-eigenes" {
		t.Fatalf("PUT ohne relay: %d %s", w.Code, w.Body)
	}
}

func TestUISenderEndpoints(t *testing.T) {
	e := newEnv(t)
	cred := sender.Credential{Sender: strings.Repeat("a", 24), Topic: "deck", Secret: strings.Repeat("c", 64), Device: "192.168.1.20"}
	k := sendertest.New(t, cred)
	pub := &sender.Publisher{Client: k.Client()}
	pub.SetSource(e.eng)
	e.store.Subscribe(func(c *config.Config) { pub.SetCredential(c.Sender) })
	e.ui.Sender = pub
	h := e.ui.Handler()

	if w := uiReq(t, h, "POST", "/api/sender/test", nil, nil); !strings.Contains(w.Body.String(), `"ok":false`) {
		t.Fatalf("Test ohne Sender: %s", w.Body)
	}
	bad := `{"sender":"xyz","topic":"deck","secret":"00","device":"192.168.1.20"}`
	if w := uiReq(t, h, "POST", "/api/sender", strings.NewReader(bad), nil); w.Code != 400 || !strings.Contains(w.Body.String(), "Ungültige Senderdatei") {
		t.Fatalf("ungültige Datei: %d %s", w.Code, w.Body)
	}
	pub2 := cred
	pub2.Device = "8.8.8.8"
	b, _ := json.Marshal(pub2)
	if w := uiReq(t, h, "POST", "/api/sender", bytes.NewReader(b), nil); w.Code != 400 || !strings.Contains(w.Body.String(), "private IPv4") {
		t.Fatalf("öffentliche IP: %d %s", w.Code, w.Body)
	}
	b, _ = json.Marshal(cred)
	w := uiReq(t, h, "POST", "/api/sender", bytes.NewReader(b), nil)
	if w.Code != 200 || w.Body.String() != `{"configured":true,"device":"192.168.1.20","topic":"deck"}`+"\n" {
		t.Fatalf("Senderdatei: %d %s", w.Code, w.Body)
	}
	if e.store.Current().Sender != cred {
		t.Fatal("nicht gespeichert")
	}
	w = uiReq(t, h, "GET", "/api/config", nil, nil)
	if strings.Contains(w.Body.String(), cred.Secret) {
		t.Fatal("Sender-Schlüssel im Klartext")
	}
	w = uiReq(t, h, "POST", "/api/sender/test", nil, nil)
	if w.Body.String() != `{"msg":"Ereignis angenommen.","ok":true,"status":202}`+"\n" {
		t.Fatalf("Test: %s", w.Body)
	}
	ev := k.Events()
	if len(ev) != 1 || !strings.HasPrefix(ev[0].Value, `{"k":"st","q":`) {
		t.Fatalf("Ereignis: %+v", ev)
	}
	w = uiReq(t, h, "GET", "/api/status", nil, nil)
	if !strings.Contains(w.Body.String(), `"sender":{"configured":true,"lastOk":"20`) {
		t.Fatalf("Status: %s", w.Body)
	}
	w = uiReq(t, h, "DELETE", "/api/sender", nil, nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"configured":false`) || !e.store.Current().Sender.Empty() {
		t.Fatalf("Löschen: %d %s", w.Code, w.Body)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, err := pub.Test(ctx); err == nil {
		t.Fatal("nach Löschen kein Sender mehr")
	}
}

func TestUISprite(t *testing.T) {
	e := newEnv(t)
	h := e.ui.Handler()
	w := uiReq(t, h, "GET", "/api/sprite?icon=mic&fg=30a46c", nil, nil)
	var s struct{ P, D []string }
	json.Unmarshal(w.Body.Bytes(), &s)
	if w.Code != 200 || len(s.D) != 16 || len(s.P) != 1 || s.P[0] != "30A46C" {
		t.Fatalf("Glyphe: %d %s", w.Code, w.Body)
	}
	if w := uiReq(t, h, "GET", "/api/sprite?icon=gibtsnicht", nil, nil); w.Code != 404 {
		t.Fatal("unbekannte Glyphe")
	}
	if w := uiReq(t, h, "GET", "/api/sprite?icon=mic&fg=rot", nil, nil); w.Code != 400 {
		t.Fatal("fg-Prüfung")
	}
	if w := uiReq(t, h, "GET", "/api/sprite", nil, nil); w.Code != 400 {
		t.Fatal("ohne Parameter")
	}
	// eigenes Bild: PNG hochladen → 16×16-Sprite
	img := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			img.Set(x, y, color.NRGBA{uint8(x * 8), 100, 200, 255})
		}
	}
	var buf bytes.Buffer
	png.Encode(&buf, img)
	up := upload(t, h, buf.Bytes())
	var r struct{ ID string }
	json.Unmarshal(up.Body.Bytes(), &r)
	w = uiReq(t, h, "GET", "/api/sprite?asset="+r.ID, nil, nil)
	json.Unmarshal(w.Body.Bytes(), &s)
	if w.Code != 200 || len(s.D) != 16 || len(s.P) == 0 || len(s.P) > 15 {
		t.Fatalf("Bild: %d %s", w.Code, w.Body)
	}
	svg := upload(t, h, []byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`))
	json.Unmarshal(svg.Body.Bytes(), &r)
	if w := uiReq(t, h, "GET", "/api/sprite?asset="+r.ID, nil, nil); w.Code != 415 || !strings.Contains(w.Body.String(), "SVG") {
		t.Fatalf("SVG-Hinweis: %d %s", w.Code, w.Body)
	}
	if w := uiReq(t, h, "GET", "/api/sprite?asset=..%2Fconfig.json", nil, nil); w.Code != 404 {
		t.Fatal("Pfad")
	}
	// Bild an einer Taste → Modell enthält a:<id>
	json.Unmarshal(up.Body.Bytes(), &r)
	if _, err := e.store.Update(func(c *config.Config) error {
		c.Profiles[0].Pages[0].Buttons[3].Style.Image = r.ID
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	w = uiReq(t, h, "GET", "/api/model", nil, nil)
	if !strings.Contains(w.Body.String(), `"i":"a:`+r.ID+`"`) || !strings.Contains(w.Body.String(), `"a:`+r.ID+`":{"p":[`) {
		t.Fatalf("Modell ohne eigenes Bild: %s", w.Body)
	}
}
