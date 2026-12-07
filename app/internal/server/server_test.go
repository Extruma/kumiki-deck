// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package server

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/extruma/kumiki-deck/internal/config"
	"github.com/extruma/kumiki-deck/internal/engine"
	"github.com/extruma/kumiki-deck/internal/logx"
	"github.com/extruma/kumiki-deck/internal/platform"
	"github.com/extruma/kumiki-deck/internal/sprite"
)

const testSession = "0123456789abcdef0123456789abcdef"

type env struct {
	store *config.Store
	eng   *engine.Engine
	plat  *platform.Fake
	dev   *Device
	ui    *UI
	dir   string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	dir := t.TempDir()
	st, _, err := config.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.Update(func(c *config.Config) error { c.Integrations.OBS.Password = "obs-geheim"; return nil }); err != nil {
		t.Fatal(err)
	}
	pf := &platform.Fake{}
	log := logx.Discard()
	eng := engine.New(engine.Options{Store: st, Platform: pf, Log: log, Sprites: &sprite.Cache{Dir: dir + "/assets"}})
	dev := &Device{Store: st, Engine: eng, Log: log}
	u := &UI{Store: st, Engine: eng, Device: dev, Platform: pf, Log: log, Fingerprint: "AA:BB",
		Version: "0.2.0", AssetsDir: dir + "/assets", Port: 8766, Session: testSession,
		Sprites: &sprite.Cache{Dir: dir + "/assets"}}
	return &env{st, eng, pf, dev, u, dir}
}

// Ende-zu-Ende: echter HTTPS-Server mit erzeugtem Zertifikat und Fake-Plattform.
func TestEndToEndHTTPS(t *testing.T) {
	e := newEnv(t)
	cert, err := LoadOrCreateCert(e.dir)
	if err != nil {
		t.Fatal(err)
	}
	fp, _ := Fingerprint(cert)
	if len(fp) != 95 || strings.ToUpper(fp) != fp || fp[2] != ':' {
		t.Fatalf("Fingerabdruck %q", fp)
	}
	cert2, err := LoadOrCreateCert(e.dir) // wird wiederverwendet
	if fp2, _ := Fingerprint(cert2); err != nil || fp2 != fp {
		t.Fatal("Zertifikat nicht wiederverwendet")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := NewDeviceServer(e.dev, cert, 0)
	go srv.ServeTLS(ln, "", "")
	defer srv.Close()
	base := "https://" + ln.Addr().String()
	cl := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	tok := e.store.Current().Device.Token

	do := func(method, path, auth string) (int, []byte) {
		req, _ := http.NewRequest(method, base+path, nil)
		if auth != "" {
			req.Header.Set("Authorization", "Bearer "+auth)
		}
		resp, err := cl.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		if resp.StatusCode == 200 && resp.Header.Get("Content-Type") != "application/json" {
			t.Errorf("Content-Type %q", resp.Header.Get("Content-Type"))
		}
		if resp.TLS == nil {
			t.Error("kein TLS")
		} else if got := resp.TLS.PeerCertificates[0]; got == nil {
			t.Error("kein Zertifikat")
		}
		return resp.StatusCode, b
	}

	code, b := do("GET", "/api/deck/model", "falsch")
	if code != 401 || string(b) != `{"err":"token"}` {
		t.Fatalf("401 erwartet: %d %s", code, b)
	}
	code, b = do("GET", "/api/deck/model", tok)
	if code != 200 {
		t.Fatalf("model: %d %s", code, b)
	}
	var m engine.Model
	if err := json.Unmarshal(b, &m); err != nil || m.V != 2 || len(m.Pages) != 2 || len(m.Pages[0].B) != 8 || m.Seq != e.eng.Seq() || len(m.Icons) == 0 {
		t.Fatalf("Modell: %s", b)
	}
	if m.Pages[0].Budget != nil {
		t.Fatal("Budget gehört nicht ins Gerätemodell")
	}
	code, _ = do("GET", "/api/deck/model?token="+tok, "")
	if code != 401 {
		t.Fatalf("Token in der URL darf nicht gelten: %d", code)
	}
	for _, p := range []string{"/api/deck/press/1", "/api/deck/page/next"} {
		if code, _ = do("GET", p, tok); code != 404 {
			t.Fatalf("%s muss entfallen sein: %d", p, code)
		}
	}
	if code, _ = do("POST", "/api/deck/model", tok); code != 405 {
		t.Fatal("POST")
	}
	if len(e.plat.Calls()) != 0 {
		t.Fatal("Modellabruf darf nichts ausführen")
	}
	if s := e.dev.Status(); !s.Connected || s.IP != "127.0.0.1" {
		t.Fatalf("Status %+v", s)
	}
}

func uiReq(t *testing.T, h http.Handler, method, path string, body io.Reader, hdr map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, path, body)
	r.Host = "127.0.0.1:8766"
	r.Header.Set(SessionHeader, testSession)
	if method != "GET" {
		r.Header.Set("X-Kumiki-UI", "1")
		r.Header.Set("Origin", "http://127.0.0.1:8766")
	}
	for k, v := range hdr {
		if v == "" {
			r.Header.Del(k)
		} else if k == "Host" {
			r.Host = v
		} else {
			r.Header.Set(k, v)
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestUIGuard(t *testing.T) {
	e := newEnv(t)
	h := e.ui.Handler()
	if w := uiReq(t, h, "GET", "/api/status", nil, map[string]string{"Host": "evil.com:8766"}); w.Code != 403 {
		t.Fatal("Host-Prüfung")
	}
	if w := uiReq(t, h, "GET", "/api/status", nil, map[string]string{"Host": "localhost:8766"}); w.Code != 200 {
		t.Fatal("localhost erlaubt")
	}
	if w := uiReq(t, h, "POST", "/api/page", strings.NewReader(`{}`), map[string]string{"X-Kumiki-UI": ""}); w.Code != 403 {
		t.Fatal("Header-Prüfung")
	}
	if w := uiReq(t, h, "POST", "/api/page", strings.NewReader(`{}`), map[string]string{"Origin": "http://evil.com"}); w.Code != 403 {
		t.Fatal("Origin-Prüfung")
	}
	if w := uiReq(t, h, "GET", "/", nil, nil); w.Code != 200 || !strings.Contains(w.Body.String(), "Kumiki") {
		t.Fatalf("Startseite %d", w.Code)
	}
	if w := uiReq(t, h, "GET", "/api/nix", nil, nil); w.Code != 404 || !strings.Contains(w.Body.String(), `"error"`) {
		t.Fatal("404 JSON")
	}
	// Sitzungstoken: fehlt/falsch → 401 auf allen /api/-Pfaden, Startseite und Bilder frei
	for _, sess := range []string{"", "falsch"} {
		hdr := map[string]string{SessionHeader: sess}
		if sess == "" {
			hdr[SessionHeader] = ""
		}
		for _, p := range []string{"/api/status", "/api/config", "/api/device"} {
			w := uiReq(t, h, "GET", p, nil, hdr)
			if w.Code != 401 || !strings.Contains(w.Body.String(), "Sitzung abgelaufen") {
				t.Fatalf("%s ohne Sitzung: %d %s", p, w.Code, w.Body)
			}
		}
		if w := uiReq(t, h, "POST", "/api/press", strings.NewReader(`{}`), hdr); w.Code != 401 {
			t.Fatal("POST ohne Sitzung")
		}
		if w := uiReq(t, h, "GET", "/", nil, hdr); w.Code != 200 {
			t.Fatal("Startseite braucht keine Sitzung")
		}
	}
	e.ui.Session = ""
	if w := uiReq(t, e.ui.Handler(), "GET", "/api/status", nil, map[string]string{SessionHeader: ""}); w.Code != 401 {
		t.Fatal("leeres Sitzungstoken darf nie passen")
	}
}

func TestUIConfig(t *testing.T) {
	e := newEnv(t)
	h := e.ui.Handler()
	tok := e.store.Current().Device.Token
	w := uiReq(t, h, "GET", "/api/config", nil, nil)
	if strings.Contains(w.Body.String(), tok) || strings.Contains(w.Body.String(), "obs-geheim") || !strings.Contains(w.Body.String(), config.Mask) {
		t.Fatal("Geheimnisse nicht maskiert")
	}
	// zurückschreiben mit Änderung, maskierte Werte bleiben erhalten
	body := strings.Replace(w.Body.String(), `"clickSound":true`, `"clickSound":false`, 1)
	w = uiReq(t, h, "PUT", "/api/config", strings.NewReader(body), nil)
	if w.Code != 200 {
		t.Fatalf("PUT: %d %s", w.Code, w.Body)
	}
	c := e.store.Current()
	if c.General.ClickSound || c.Device.Token != tok || c.Integrations.OBS.Password != "obs-geheim" {
		t.Fatal("PUT übernimmt nicht korrekt")
	}
	// Validierungsfehler mit Pfad
	bad := regexp.MustCompile(`"rows": ?\d`).ReplaceAllString(body, `"rows":9`)
	w = uiReq(t, h, "PUT", "/api/config", strings.NewReader(bad), nil)
	var ve struct{ Error, Path string }
	json.Unmarshal(w.Body.Bytes(), &ve)
	if w.Code != 400 || ve.Path != "profiles[0].pages[0].rows" || ve.Error == "" {
		t.Fatalf("Validierung: %d %s", w.Code, w.Body)
	}
	// Export ohne Geheimnisse, Import behält sie
	w = uiReq(t, h, "GET", "/api/export", nil, nil)
	if strings.Contains(w.Body.String(), tok) || strings.Contains(w.Body.String(), "obs-geheim") || !strings.Contains(w.Header().Get("Content-Disposition"), "attachment") {
		t.Fatal("Export")
	}
	w = uiReq(t, h, "POST", "/api/import", bytes.NewReader(w.Body.Bytes()), nil)
	if w.Code != 200 || e.store.Current().Device.Token != tok || e.store.Current().Integrations.OBS.Password != "obs-geheim" {
		t.Fatalf("Import: %d %s", w.Code, w.Body)
	}
	// neues Token
	w = uiReq(t, h, "POST", "/api/device/token", nil, nil)
	var d struct {
		Token     string
		Port      int
		Resources []Resource
		Relay     RelayJSON
		Sender    SenderJSON
	}
	json.Unmarshal(w.Body.Bytes(), &d)
	if w.Code != 200 || d.Token == tok || len(d.Token) != 32 || d.Token != e.store.Current().Device.Token || len(d.Resources) != 2 || d.Resources[1].Key != "press" || d.Resources[1].Method != "POST" ||
		d.Resources[0] != (Resource{Key: "model", Path: "/api/deck/model", Interval: 5}) || d.Port != 8765 ||
		d.Relay.Topic != e.store.Current().Relay.Topic || d.Relay.Enabled || d.Sender.Configured {
		t.Fatalf("Token: %d %s", w.Code, w.Body)
	}
}

func TestUIActions(t *testing.T) {
	e := newEnv(t)
	h := e.ui.Handler()
	w := uiReq(t, h, "POST", "/api/press", strings.NewReader(`{"profile":"standard","page":"p2","button":"b2"}`), nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"ok":true`) {
		t.Fatalf("press: %d %s", w.Code, w.Body)
	}
	if c := e.plat.Calls(); len(c) != 1 || c[0] != "SendHotkey ctrl+shift+m" {
		t.Fatalf("%v", c)
	}
	if w := uiReq(t, h, "POST", "/api/page", strings.NewReader(`{"profile":"standard","page":"p2"}`), nil); w.Code != 200 {
		t.Fatal("page")
	}
	w = uiReq(t, h, "GET", "/api/model", nil, nil)
	if !strings.Contains(w.Body.String(), `"pg":1`) || !strings.Contains(w.Body.String(), `"budget":{"entries":25,"pixels":2048,"mode":"voll"}`) {
		t.Fatalf("model: %s", w.Body)
	}
	w = uiReq(t, h, "GET", "/api/status", nil, nil)
	for _, k := range []string{`"device"`, `"obs"`, `"ha"`, `"mic"`, `"activeProfile":"standard"`, `"version":"0.2.0"`, `"index":1`,
		`"relay":{"enabled":false,"connected":false,"lastMessage":""}`, `"sender":{"configured":false,"lastOk":"","lastError":""}`, `"warnings":[]`} {
		if !strings.Contains(w.Body.String(), k) {
			t.Errorf("status ohne %s: %s", k, w.Body)
		}
	}
	w = uiReq(t, h, "POST", "/api/autostart", strings.NewReader(`{"enabled":true}`), nil)
	if w.Code != 200 || !e.store.Current().General.Autostart {
		t.Fatalf("autostart %d %s", w.Code, w.Body)
	}
	for _, p := range []string{"/api/fonts", "/api/icons", "/api/obs/scenes", "/api/ha/entities", "/api/log"} {
		if w := uiReq(t, h, "GET", p, nil, nil); w.Code != 200 {
			t.Errorf("%s: %d", p, w.Code)
		}
	}
}

func upload(t *testing.T, h http.Handler, data []byte) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "bild.png")
	fw.Write(data)
	mw.Close()
	return uiReq(t, h, "POST", "/api/assets", &buf, map[string]string{"Content-Type": mw.FormDataContentType()})
}

func TestUIAssets(t *testing.T) {
	e := newEnv(t)
	h := e.ui.Handler()
	png := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 100)...)
	w := upload(t, h, png)
	var r struct{ ID string }
	json.Unmarshal(w.Body.Bytes(), &r)
	if w.Code != 200 || !assetID.MatchString(r.ID) || !strings.HasSuffix(r.ID, ".png") {
		t.Fatalf("Upload: %d %s", w.Code, w.Body)
	}
	g := uiReq(t, h, "GET", "/assets/"+r.ID, nil, nil)
	if g.Code != 200 || g.Header().Get("Content-Type") != "image/png" || !bytes.Equal(g.Body.Bytes(), png) {
		t.Fatal("Abruf")
	}
	if w := upload(t, h, []byte("MZ\x90\x00 keine Grafik")); w.Code != 415 {
		t.Fatalf("Typprüfung: %d", w.Code)
	}
	if w := upload(t, h, []byte(`<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg"></svg>`)); w.Code != 200 || !strings.Contains(w.Body.String(), ".svg") {
		t.Fatalf("SVG: %d %s", w.Code, w.Body)
	}
	big := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, MaxAssetSize)...)
	if w := upload(t, h, big); w.Code != 413 {
		t.Fatalf("Größe: %d", w.Code)
	}
	if g := uiReq(t, h, "GET", "/assets/..%2fconfig.json", nil, nil); g.Code != 404 {
		t.Fatalf("Pfad-Traversal: %d", g.Code)
	}
}

// POST /api/deck/press (kumiki.local_post ab Firmware 0.24): führt aus und antwortet mit Zustand.
func TestDevicePress(t *testing.T) {
	e := newEnv(t)
	tok := e.store.Current().Device.Token
	post := func(body, auth string) (int, string) {
		req := httptest.NewRequest("POST", "/api/deck/press", strings.NewReader(body))
		if auth != "" {
			req.Header.Set("Authorization", "Bearer "+auth)
		}
		req.Header.Set("X-Kumiki-Widget", "extruma.deck")
		w := httptest.NewRecorder()
		e.dev.ServeHTTP(w, req)
		return w.Code, w.Body.String()
	}
	seq := e.eng.Seq()
	if c, _ := post(fmt.Sprintf("kd2|%d|0|1|1", seq), "falsch"); c != 401 {
		t.Fatalf("ohne Token: %d", c)
	}
	if c, _ := post("unsinn", tok); c != 400 {
		t.Fatalf("Format: %d", c)
	}
	if c, _ := post(strings.Repeat("x", 300), tok); c != 413 {
		t.Fatalf("zu lang: %d", c)
	}
	c, b := post(fmt.Sprintf("kd2|%d|0|1|1", seq), tok)
	if c != 200 || !strings.HasPrefix(b, `{"k":"st"`) || len(b) > 512 {
		t.Fatalf("Antwort: %d %s", c, b)
	}
	var st map[string]any
	if err := json.Unmarshal([]byte(b), &st); err != nil || st["q"] == nil {
		t.Fatalf("Zustand: %s", b)
	}
	if len(e.plat.Calls()) == 0 {
		t.Fatal("Taste wurde nicht ausgeführt")
	}
	c, b = post(fmt.Sprintf("kd2|%d|0|1|2", seq-1), tok)
	if c != 200 || !strings.HasPrefix(b, `{"k":"rl"`) {
		t.Fatalf("veraltetes Modell: %d %s", c, b)
	}
	req := httptest.NewRequest("GET", "/api/deck/press", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	e.dev.ServeHTTP(w, req)
	if w.Code != 405 {
		t.Fatalf("GET press: %d", w.Code)
	}
}

// Optionaler Passwortschutz der Oberfläche.
func TestUIPassword(t *testing.T) {
	e := newEnv(t)
	h := e.ui.Handler()
	if w := uiReq(t, h, "GET", "/api/config", nil, nil); w.Code != 200 {
		t.Fatalf("ohne Passwort: %d", w.Code)
	}
	if w := uiReq(t, h, "POST", "/api/uipass", strings.NewReader(`{"new":"kurz"}`), nil); w.Code != 400 {
		t.Fatalf("zu kurz: %d", w.Code)
	}
	w := uiReq(t, h, "POST", "/api/uipass", strings.NewReader(`{"new":"geheim123"}`), nil)
	var r struct{ Token string }
	json.Unmarshal(w.Body.Bytes(), &r)
	if w.Code != 200 || r.Token == "" || !strings.HasPrefix(e.store.Current().UI.PassHash, "pbkdf2-sha256$") {
		t.Fatalf("setzen: %d %s", w.Code, w.Body)
	}
	if w := uiReq(t, h, "GET", "/api/config", nil, nil); w.Code != 401 || !strings.Contains(w.Body.String(), `"login":true`) {
		t.Fatalf("ohne Anmeldung: %d %s", w.Code, w.Body)
	}
	if w := uiReq(t, h, "GET", "/api/config", nil, map[string]string{AuthHeader: r.Token}); w.Code != 200 || strings.Contains(w.Body.String(), "pbkdf2") {
		t.Fatalf("mit Token: %d (Hash darf nicht in der Antwort stehen)", w.Code)
	}
	for i := 0; i < 5; i++ {
		if w := uiReq(t, h, "POST", "/api/login", strings.NewReader(`{"password":"falsch"}`), nil); w.Code != 401 {
			t.Fatalf("falsch: %d", w.Code)
		}
	}
	if w := uiReq(t, h, "POST", "/api/login", strings.NewReader(`{"password":"geheim123"}`), nil); w.Code != 429 {
		t.Fatalf("Sperre nach 5 Fehlversuchen: %d", w.Code)
	}
	e.ui.auth.mu.Lock()
	e.ui.auth.lockedTo = time.Time{}
	e.ui.auth.mu.Unlock()
	w = uiReq(t, h, "POST", "/api/login", strings.NewReader(`{"password":"geheim123"}`), nil)
	json.Unmarshal(w.Body.Bytes(), &r)
	if w.Code != 200 || r.Token == "" {
		t.Fatalf("Anmeldung: %d", w.Code)
	}
	// PUT /api/config darf den Hash nicht löschen
	cfgW := uiReq(t, h, "GET", "/api/config", nil, map[string]string{AuthHeader: r.Token})
	if w := uiReq(t, h, "PUT", "/api/config", strings.NewReader(cfgW.Body.String()), map[string]string{AuthHeader: r.Token}); w.Code != 200 || e.store.Current().UI.PassHash == "" {
		t.Fatalf("PUT entfernt Passwort: %d", w.Code)
	}
	// entfernen braucht das aktuelle Passwort
	if w := uiReq(t, h, "POST", "/api/uipass", strings.NewReader(`{"current":"x","new":""}`), map[string]string{AuthHeader: r.Token}); w.Code != 403 {
		t.Fatalf("entfernen ohne richtiges Passwort: %d", w.Code)
	}
	if w := uiReq(t, h, "POST", "/api/uipass", strings.NewReader(`{"current":"geheim123","new":""}`), map[string]string{AuthHeader: r.Token}); w.Code != 200 || e.store.Current().UI.PassHash != "" {
		t.Fatalf("entfernen: %d", w.Code)
	}
}
