// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package widgetup

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// fakeKumiki bildet die Geräte-API nach: Installation setzt Werte und Freigaben zurück.
type fakeKumiki struct {
	mu        sync.Mutex
	version   string
	enabled   bool
	rev       int
	values    map[string]any
	grants    map[string]any
	installed []byte
	posted    map[string]any
}

func (f *fakeKumiki) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Method == http.MethodPost && r.Header.Get("X-Buddy-Action") != "1" {
		http.Error(w, "forbidden", 403)
		return
	}
	switch {
	case r.Method == "GET" && r.URL.Path == "/api/widgets":
		json.NewEncoder(w).Encode([]any{map[string]any{"id": WidgetID, "version": f.version, "enabled": f.enabled}})
	case r.Method == "GET" && r.URL.Path == "/api/widgets/settings":
		json.NewEncoder(w).Encode(map[string]any{"id": WidgetID, "revision": f.rev, "values": f.values, "grants": f.grants, "senders": []any{map[string]any{"name": "PC"}}})
	case r.URL.Path == "/api/widgets/install":
		file, _, err := r.FormFile("file")
		if err != nil {
			http.Error(w, "no file", 400)
			return
		}
		f.installed, _ = io.ReadAll(file)
		f.version = BundledVersion()
		f.rev++
		f.values = map[string]any{"sound": true}
		f.grants = emptyGrants()
	case r.URL.Path == "/api/widgets/settings":
		var b map[string]any
		json.NewDecoder(r.Body).Decode(&b)
		if int(b["revision"].(float64)) != f.rev {
			http.Error(w, "conflict", 409)
			return
		}
		// wie die Firmware: nur bekannte auth-Werte, Token wird zu hasToken
		g := b["grants"].(map[string]any)
		loc := g["local"].(map[string]any)
		out := map[string]any{}
		for k, v := range loc {
			m := v.(map[string]any)
			if a := m["auth"]; a != "bearer" && a != "" {
				http.Error(w, `{"error":"Einstellung oder Freigabe ist ungültig."}`, 400)
				return
			}
			out[k] = map[string]any{"origin": m["origin"], "allowed": m["allowed"], "fingerprint": m["fingerprint"], "auth": m["auth"], "hasToken": m["token"] != nil}
		}
		f.posted = b
		for k, v := range b["values"].(map[string]any) {
			f.values[k] = v
		}
		f.grants = map[string]any{"speaker": g["speaker"], "local": out}
	case r.URL.Path == "/api/widgets/enable":
		f.enabled = r.FormValue("enabled") == "true"
	default:
		http.NotFound(w, r)
	}
}

func TestUpdateRestoresSettings(t *testing.T) {
	fk := &fakeKumiki{version: "0.2.0", enabled: true, rev: 1,
		values: map[string]any{"sound": false},
		grants: emptyGrants()}
	srv := httptest.NewServer(fk)
	defer srv.Close()
	c := &Client{Base: srv.URL, HTTP: srv.Client()}
	snd := true
	rep := c.Update(context.Background(), nil, Params{DeviceIP: "172.16.1.158", PCAddr: "https://172.16.1.20:8765",
		Fingerprint: "AB:CD", DeviceToken: "tok123", Sound: &snd})
	if !rep.OK {
		t.Fatalf("Update nicht ok: %+v", rep)
	}
	if rep.From != "0.2.0" || rep.To == "" {
		t.Fatalf("Versionen: %q → %q", rep.From, rep.To)
	}
	if len(fk.installed) != len(Bundled()) {
		t.Fatal("ZIP nicht vollständig übertragen")
	}
	if fk.values["sound"] != true {
		t.Fatalf("Werte: %v", fk.values)
	}
	for _, key := range Resources {
		m := fk.grants["local"].(map[string]any)[key].(map[string]any)
		if m["origin"] != "https://172.16.1.20:8765" || m["fingerprint"] != "AB:CD" || m["hasToken"] != true || m["allowed"] != true || m["auth"] != "bearer" {
			t.Fatalf("Freigabe %s: %v", key, m)
		}
	}
	if !fk.enabled {
		t.Fatal("Widget nicht aktiv")
	}
}

func TestBundledVersion(t *testing.T) {
	if v := BundledVersion(); !strings.HasPrefix(v, "0.") {
		t.Fatalf("Version %q", v)
	}
}

func TestNewClientRejectsPublic(t *testing.T) {
	if _, err := NewClient("8.8.8.8"); err == nil {
		t.Fatal("öffentliche Adresse akzeptiert")
	}
	if _, err := NewClient("172.16.1.158"); err != nil {
		t.Fatal(err)
	}
}

func TestConfigureOnly(t *testing.T) {
	fk := &fakeKumiki{version: "0.3.1", enabled: true, rev: 4, values: map[string]any{"sound": true},
		grants: emptyGrants()}
	srv := httptest.NewServer(fk)
	defer srv.Close()
	c := &Client{Base: srv.URL, HTTP: srv.Client()}
	rep := c.Configure(context.Background(), Params{DeviceIP: "172.16.1.158", PCAddr: "https://172.16.1.78:8765", Fingerprint: "AB", DeviceToken: "t"})
	if !rep.OK || fk.installed != nil {
		t.Fatalf("%+v", rep)
	}
	for _, k := range Resources {
		if m := fk.grants["local"].(map[string]any)[k].(map[string]any); m["origin"] != "https://172.16.1.78:8765" || m["allowed"] != true {
			t.Fatalf("%s: %v", k, m)
		}
	}
}

func emptyGrants() map[string]any {
	e := func() map[string]any {
		return map[string]any{"origin": "", "allowed": false, "fingerprint": "", "auth": "", "hasToken": false}
	}
	return map[string]any{"network": false, "speaker": false, "local": map[string]any{"model": e(), "press": e()}}
}

// Gesperrte Geräteseite: Login mit Passwort, danach Sender koppeln.
func TestUnlockAndPair(t *testing.T) {
	var pairs []map[string]any
	revoked := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/access/login" {
			b, _ := io.ReadAll(r.Body)
			if r.Header.Get("X-Buddy-Action") != "1" || string(b) != "geheim" {
				http.Error(w, "Passwort falsch", 403)
				return
			}
			w.Write([]byte("sitzung-1"))
			return
		}
		if r.Header.Get("X-Kumiki-Session") != "sitzung-1" {
			http.Error(w, "Bitte entsperre die Geräteseite.", 401)
			return
		}
		switch r.URL.Path {
		case "/api/widgets":
			json.NewEncoder(w).Encode([]any{map[string]any{"id": WidgetID, "version": "0.3.4", "enabled": true}})
		case "/api/widgets/settings":
			json.NewEncoder(w).Encode(map[string]any{"revision": "r1", "senders": []any{map[string]any{"name": "PC", "sender": "aaa", "topic": "PC"}}})
		case "/api/senders/manage":
			var m map[string]any
			json.NewDecoder(r.Body).Decode(&m)
			if m["action"] == "revoke" {
				revoked++
				w.Write([]byte("{}"))
				return
			}
			pairs = append(pairs, m)
			w.Write([]byte(`{"sender":"0123456789abcdef01234567","topic":"deck","secret":"` + strings.Repeat("a", 64) + `"}`))
		}
	}))
	defer srv.Close()
	c := &Client{Base: srv.URL, HTTP: srv.Client(), Password: "falsch"}
	if _, _, err := c.Installed(context.Background()); !errors.Is(err, ErrLocked) {
		t.Fatalf("falsches Passwort: %v", err)
	}
	c.Password = "geheim"
	if v, _, err := c.Installed(context.Background()); err != nil || v != "0.3.4" || c.Session != "sitzung-1" {
		t.Fatalf("entsperren: %v %q %q", err, v, c.Session)
	}
	raw, err := c.PairSender(context.Background(), "PC", "deck")
	if err != nil || !strings.Contains(string(raw), `"topic":"deck"`) {
		t.Fatalf("koppeln: %v %s", err, raw)
	}
	if revoked != 1 || len(pairs) != 1 || pairs[0]["widget"] != WidgetID || pairs[0]["revision"] != "r1" {
		t.Fatalf("revoked=%d pairs=%v", revoked, pairs)
	}
}
