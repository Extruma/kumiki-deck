// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

// Package widgetup installiert das mitgelieferte Widget auf dem Kumiki und richtet
// danach die Einstellungen wieder ein, die die Firmware bei einem Paketwechsel
// zurücksetzt (README "Konfiguration aus eigenen Werkzeugen", LOKALE-DIENSTE.md).
//
// Ablauf: Einstellungen lesen → ZIP installieren → Einstellungen + Freigaben
// zurückschreiben → prüfen. Die Firmware-Schnittstelle:
//
//	GET  /api/widgets                       installierte Widgets
//	GET  /api/widgets/settings?id=…        Felder, Nicht-Geheimwerte, Freigaben, revision
//	POST /api/widgets/settings              {"id","revision","values","grants"}
//	POST /api/widgets/install               multipart, Feld "file"
//	POST /api/widgets/enable                id, enabled=true
//
// Zustandsändernde Aufrufe tragen X-Buddy-Action: 1.
//
// ANNAHME: Das genaue JSON-Format der Freigaben (grants) ist im SDK nicht
// dokumentiert. Wir schreiben die vorherigen Freigaben unverändert zurück und
// füllen bekannte Feldnamen (Adresse, Fingerabdruck, Token) der Ressource "model"
// aus der App-Konfiguration. Was danach noch fehlt, meldet der Bericht, und die
// Rohdaten landen im Log, damit die Zuordnung angepasst werden kann.
package widgetup

import (
	"archive/zip"
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// WidgetID ist die ID aus widget.json.
const WidgetID = "extruma.deck"

//go:embed extruma-deck.zip
var bundled []byte

// Bundled liefert die mitgelieferte Widget-ZIP.
func Bundled() []byte { return bundled }

// BundledVersion liest die Version aus widget.json in der mitgelieferten ZIP.
func BundledVersion() string {
	zr, err := zip.NewReader(bytes.NewReader(bundled), int64(len(bundled)))
	if err != nil {
		return ""
	}
	for _, f := range zr.File {
		if f.Name != "widget.json" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return ""
		}
		defer rc.Close()
		var m struct {
			Version string `json:"version"`
		}
		if json.NewDecoder(io.LimitReader(rc, 8192)).Decode(&m) != nil {
			return ""
		}
		return m.Version
	}
	return ""
}

// Params enthält, was nach der Installation wieder eingetragen wird.
type Params struct {
	DeviceIP    string // Adresse des Kumiki (aus der Senderdatei)
	PCAddr      string // https://<PC-IP>:<Port>; leer = automatisch ermitteln
	Port        int    // Port des Geräteservers der App
	Fingerprint string // SHA-256-Fingerabdruck AB:CD:…
	DeviceToken string // Bearer-Token für /api/deck/model
	Sound       *bool  // nil = alten Wert behalten
}

// Step ist ein Schritt im Bericht.
type Step struct {
	Name string `json:"name"`
	OK   bool   `json:"ok"`
	Msg  string `json:"msg,omitempty"`
}

// Report fasst ein Update zusammen.
type Report struct {
	OK          bool     `json:"ok"`
	From        string   `json:"from"`
	To          string   `json:"to"`
	Steps       []Step   `json:"steps"`
	Manual      []string `json:"manual,omitempty"` // was der Nutzer noch selbst tun muss
	RawBefore   string   `json:"-"`
	RawAfter    string   `json:"-"`
	RawVerified string   `json:"-"`
}

func (r *Report) add(name string, ok bool, msg string) {
	r.Steps = append(r.Steps, Step{Name: name, OK: ok, Msg: msg})
}

// Client spricht mit der lokalen Geräte-Webseite des Kumiki.
type Client struct {
	Base     string // http://<ip>
	HTTP     *http.Client
	Session  string // X-Kumiki-Session nach dem Entsperren (leer = Seite ungesperrt)
	Password string // Passwort der Geräteseite: bei „gesperrt“ wird automatisch entsperrt
}

// ErrLocked: Die Geräteseite ist gesperrt (HTTP 401 „Bitte entsperre die Geräteseite“).
var ErrLocked = errors.New("Die Geräteseite des Kumiki ist gesperrt – Passwort eingeben")

// NewClient prüft die Adresse (nur private IPv4) und baut den Client.
func NewClient(ip string) (*Client, error) {
	ip = strings.TrimSpace(ip)
	p := net.ParseIP(ip)
	if p == nil || p.To4() == nil || !p.IsPrivate() {
		return nil, fmt.Errorf("Kumiki-Adresse %q ist keine private IPv4-Adresse", ip)
	}
	return &Client{Base: "http://" + ip, HTTP: &http.Client{Timeout: 20 * time.Second,
		// Keine Weiterleitungen folgen: Passwort und Token sollen nur an diese Adresse gehen.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

// Installed liefert Version und Aktivierung des Widgets ("" wenn nicht installiert).
func (c *Client) Installed(ctx context.Context) (version string, enabled bool, err error) {
	var list any
	if _, err = c.getJSON(ctx, "/api/widgets", &list); err != nil {
		return "", false, err
	}
	var items []any
	switch v := list.(type) {
	case []any:
		items = v
	case map[string]any:
		for _, k := range []string{"widgets", "items", "installed"} {
			if a, ok := v[k].([]any); ok {
				items = a
				break
			}
		}
	}
	for _, it := range items {
		m, ok := it.(map[string]any)
		if !ok || m["id"] != WidgetID {
			continue
		}
		version, _ = m["version"].(string)
		enabled, _ = m["enabled"].(bool)
		return version, enabled, nil
	}
	return "", false, nil
}

// Update installiert zip (nil = mitgelieferte ZIP) und richtet alles wieder ein.
func (c *Client) Update(ctx context.Context, zipData []byte, p Params) Report {
	if zipData == nil {
		zipData = bundled
	}
	r := Report{To: BundledVersion()}
	from, wasEnabled, err := c.Installed(ctx)
	if err != nil {
		r.add("Kumiki erreichen", false, err.Error())
		return r
	}
	r.From = from
	r.add("Kumiki erreichen", true, "")

	// 1. alte Einstellungen sichern (nur wenn installiert)
	var before map[string]any
	if from != "" {
		raw, err := c.getJSON(ctx, "/api/widgets/settings?id="+url.QueryEscape(WidgetID), &before)
		r.RawBefore = raw
		if err != nil {
			r.add("Einstellungen sichern", false, err.Error())
		} else {
			r.add("Einstellungen sichern", true, "")
		}
	}

	// 2. installieren
	if err := c.install(ctx, zipData); err != nil {
		r.add("Widget installieren", false, err.Error())
		return r
	}
	r.add("Widget installieren", true, "")

	c.configure(ctx, &r, before, p, wasEnabled || from == "")
	return r
}

// Configure trägt Freigaben und Einstellungen ein, ohne neu zu installieren
// (Knopf „Freigaben automatisch eintragen“).
func (c *Client) Configure(ctx context.Context, p Params) Report {
	r := Report{To: BundledVersion()}
	from, _, err := c.Installed(ctx)
	if err != nil {
		r.add("Kumiki erreichen", false, err.Error())
		return r
	}
	r.From = from
	if from == "" {
		r.add("Widget auf dem Kumiki", false, "nicht installiert – zuerst „Widget-Update“ ausführen")
		return r
	}
	r.add("Kumiki erreichen", true, "")
	var before map[string]any
	raw, _ := c.getJSON(ctx, "/api/widgets/settings?id="+url.QueryEscape(WidgetID), &before)
	r.RawBefore = raw
	c.configure(ctx, &r, before, p, false)
	return r
}

func (c *Client) configure(ctx context.Context, rp *Report, before map[string]any, p Params, enable bool) {
	r := *rp
	defer func() { *rp = r }()
	// 3. neue Revision holen
	var after map[string]any
	raw, err := c.getJSON(ctx, "/api/widgets/settings?id="+url.QueryEscape(WidgetID), &after)
	r.RawAfter = raw
	if err != nil {
		r.add("Einstellungen lesen", false, err.Error())
		r.Manual = append(r.Manual, "Widget-Einstellungen am Kumiki von Hand eintragen.")
		return
	}

	// 4. Werte + Freigaben zurückschreiben
	if p.PCAddr == "" && p.Port > 0 {
		if ip := localIPFor(p.DeviceIP); ip != "" {
			p.PCAddr = "https://" + net.JoinHostPort(ip, strconv.Itoa(p.Port))
		}
	}
	var err2 error
	for _, v := range grantVariants(p.Fingerprint) {
		body := map[string]any{
			"id":       WidgetID,
			"revision": after["revision"],
			"values":   buildValues(before, p),
			"grants":   buildGrants(p, v),
		}
		if err2 = c.postJSON(ctx, "/api/widgets/settings", body); err2 == nil || !strings.Contains(err2.Error(), "HTTP 400") {
			break
		}
	}
	if err2 != nil {
		r.add("Einstellungen zurückschreiben", false, err2.Error())
		r.Manual = append(r.Manual, "Die Freigaben „model“ und „press“ für den PC am Kumiki neu eintragen.")
	} else {
		r.add("Einstellungen zurückschreiben", true, "")
	}

	// 5. aktivieren (Zustand bleibt laut SDK erhalten; schadet nicht)
	if enable {
		if err := c.postForm(ctx, "/api/widgets/enable", url.Values{"id": {WidgetID}, "enabled": {"true"}}); err != nil {
			r.add("Widget aktivieren", false, err.Error())
		} else {
			r.add("Widget aktivieren", true, "")
		}
	}

	// 6. prüfen
	var ver map[string]any
	raw, err = c.getJSON(ctx, "/api/widgets/settings?id="+url.QueryEscape(WidgetID), &ver)
	r.RawVerified = raw
	if err == nil {
		r.Manual = append(r.Manual, missing(ver, p)...)
	}
	r.OK = true
	for _, s := range r.Steps {
		if !s.OK {
			r.OK = false
		}
	}
	if len(r.Manual) > 0 {
		r.OK = false
	}
}

// buildValues: alte Nicht-Geheimwerte, ergänzt um Relais und Ton aus der App.
func buildValues(before map[string]any, p Params) map[string]any {
	v := map[string]any{}
	// Nur bekannte Nicht-Geheimfelder übernehmen; Geheimnisse liefert GET nicht.
	if old, ok := before["values"].(map[string]any); ok {
		for _, k := range []string{"sound"} {
			if x, ok := old[k]; ok {
				v[k] = x
			}
		}
	}
	if p.Sound != nil {
		v["sound"] = *p.Sound
	}
	return v
}

// Resources sind die lokalen Ressourcen des Widgets (widget.json).
var Resources = []string{"model", "press"}

// Format laut Kumiki-Firmware 0.24 (GET /api/widgets/settings):
//
//	"grants":{"network":false,"speaker":false,…,
//	  "local":{"model":{"origin":"","allowed":false,"fingerprint":"","auth":"","hasToken":false},…}}
//
// Zum Schreiben schicken wir dieselbe Struktur; das Token geht (wie bei Geheimnissen
// üblich) als Klartext im Feld "token" mit, zurück kommt nur hasToken.
// ANNAHME: Werte für auth – wir probieren die üblichen Schreibweisen, bis der Kumiki
// sie annimmt (HTTP 400 = ungültig).

// grantVariant ist eine Schreibweise für auth und Fingerabdruck.
type grantVariant struct{ auth, fp string }

func grantVariants(fp string) []grantVariant {
	plain := strings.ToLower(strings.ReplaceAll(fp, ":", ""))
	var out []grantVariant
	for _, a := range []string{"bearer", "Bearer", "bearer_token", "token"} {
		out = append(out, grantVariant{a, fp}, grantVariant{a, plain})
	}
	return out
}

// buildGrants erzeugt die Freigaben für beide Ressourcen und den Lautsprecher.
func buildGrants(p Params, v grantVariant) map[string]any {
	local := map[string]any{}
	for _, key := range Resources {
		g := map[string]any{"origin": p.PCAddr, "allowed": true, "fingerprint": v.fp}
		if p.DeviceToken != "" {
			g["auth"] = v.auth
			g["token"] = p.DeviceToken
		} else {
			g["auth"] = ""
		}
		local[key] = g
	}
	return map[string]any{"speaker": true, "local": local}
}

// missing prüft, ob beide Freigaben aktiv sind und ein Token haben.
func missing(ver map[string]any, p Params) []string {
	var out []string
	grants, _ := ver["grants"].(map[string]any)
	local, _ := grants["local"].(map[string]any)
	for _, key := range Resources {
		m, _ := local[key].(map[string]any)
		allowed, _ := m["allowed"].(bool)
		hasTok, _ := m["hasToken"].(bool)
		if !allowed || (p.DeviceToken != "" && !hasTok) {
			out = append(out, "Freigabe „"+key+"“ am Kumiki prüfen (Adresse "+p.PCAddr+", Fingerabdruck und Token aus der App).")
		}
	}
	if s, ok := ver["senders"].([]any); ok && len(s) == 0 {
		out = append(out, "Lokaler Sender fehlt am Kumiki (geht bei jedem Widget-Update verloren): am Kumiki unter „Lokale Sender“ neu anlegen (Name PC, Topic deck) und die Senderdatei in der App importieren.")
	}
	return out
}

// localIPFor ermittelt die eigene IPv4, über die der Kumiki erreichbar ist.
func localIPFor(deviceIP string) string {
	conn, err := net.Dial("udp4", net.JoinHostPort(deviceIP, "80"))
	if err != nil {
		return ""
	}
	defer conn.Close()
	if a, ok := conn.LocalAddr().(*net.UDPAddr); ok {
		return a.IP.String()
	}
	return ""
}

func (c *Client) getJSON(ctx context.Context, path string, out any) (string, error) {
	raw, err := c.getJSON1(ctx, path, out)
	if c.relock(ctx, err) {
		return c.getJSON1(ctx, path, out)
	}
	return raw, err
}

func (c *Client) getJSON1(ctx context.Context, path string, out any) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.Base+path, nil)
	if err != nil {
		return "", err
	}
	if c.Session != "" {
		req.Header.Set("X-Kumiki-Session", c.Session)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", fmt.Errorf("Kumiki nicht erreichbar: %w", err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
	if resp.StatusCode != 200 {
		return string(b), httpErr(resp.StatusCode, b)
	}
	if err := json.Unmarshal(b, out); err != nil {
		return string(b), fmt.Errorf("unerwartete Antwort von %s", path)
	}
	return string(b), nil
}

func (c *Client) do(ctx context.Context, path, ctype string, body []byte) error {
	_, err := c.post(ctx, path, ctype, body)
	return err
}

// post sendet einen zustandsändernden Aufruf (bei „gesperrt“ einmal entsperren und wiederholen).
func (c *Client) post(ctx context.Context, path, ctype string, body []byte) ([]byte, error) {
	out, err := c.post1(ctx, path, ctype, body)
	if c.relock(ctx, err) {
		return c.post1(ctx, path, ctype, body)
	}
	return out, err
}

func (c *Client) post1(ctx context.Context, path, ctype string, body []byte) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Base+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", ctype)
	req.Header.Set("X-Buddy-Action", "1")
	if c.Session != "" {
		req.Header.Set("X-Kumiki-Session", c.Session)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("Kumiki nicht erreichbar: %w", err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, httpErr(resp.StatusCode, b)
	}
	return b, nil
}

func (c *Client) postJSON(ctx context.Context, path string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return c.do(ctx, path, "application/json", b)
}

func (c *Client) postForm(ctx context.Context, path string, v url.Values) error {
	return c.do(ctx, path, "application/x-www-form-urlencoded", []byte(v.Encode()))
}

// Install installiert die ZIP (nil = mitgelieferte).
func (c *Client) Install(ctx context.Context, data []byte) error {
	if data == nil {
		data = bundled
	}
	return c.install(ctx, data)
}

// Unlock entsperrt die Geräteseite wie die Sperrseite des Kumiki:
// POST /api/access/login, Inhalt = Passwort, Antwort = Sitzung (X-Kumiki-Session).
func (c *Client) Unlock(ctx context.Context, password string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Base+"/api/access/login", strings.NewReader(password))
	if err != nil {
		return err
	}
	req.Header.Set("X-Buddy-Action", "1")
	req.Header.Set("Content-Type", "text/plain; charset=utf-8")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("Kumiki nicht erreichbar: %w", err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(b))
		if msg == "" {
			msg = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		return errors.New("Entsperren fehlgeschlagen: " + msg)
	}
	tok := strings.TrimSpace(string(b))
	if tok == "" || len(tok) > 512 {
		return errors.New("Entsperren: keine gültige Sitzung erhalten")
	}
	c.Session = tok
	return nil
}

// relock: einmal entsperren, wenn ein Passwort hinterlegt ist (true = erneut versuchen).
func (c *Client) relock(ctx context.Context, err error) bool {
	if !errors.Is(err, ErrLocked) || c.Password == "" {
		return false
	}
	return c.Unlock(ctx, c.Password) == nil
}

func (c *Client) install(ctx context.Context, data []byte) error {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	fw, err := w.CreateFormFile("file", "extruma-deck.zip")
	if err != nil {
		return err
	}
	if _, err := fw.Write(data); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.do(ctx, "/api/widgets/install", w.FormDataContentType(), buf.Bytes())
}

func httpErr(code int, body []byte) error {
	msg := strings.TrimSpace(string(body))
	if code == http.StatusUnauthorized {
		return ErrLocked
	}
	if len(msg) > 200 {
		msg = msg[:200]
	}
	switch code {
	case 409:
		return errors.New("Kumiki meldet geänderte Paketdaten (HTTP 409), bitte erneut versuchen")
	case 429, 503:
		return fmt.Errorf("Kumiki ist gerade beschäftigt (HTTP %d), bitte gleich erneut versuchen", code)
	}
	if msg != "" {
		return fmt.Errorf("HTTP %d: %s", code, msg)
	}
	return fmt.Errorf("HTTP %d", code)
}

// PairSender legt am Kumiki einen lokalen Sender an (wie „Sender koppeln“ auf der
// Geräteseite: POST /api/senders/manage {"action":"pair",…}) und liefert die
// Senderdatei als JSON. Ein vorhandener Sender mit gleichem Namen wird vorher
// entfernt, weil sein Schlüssel nur einmal ausgegeben wird.
func (c *Client) PairSender(ctx context.Context, name, topic string) ([]byte, error) {
	var st struct {
		Revision any `json:"revision"`
		Senders  []struct {
			Name, Sender, Topic string
		} `json:"senders"`
	}
	if _, err := c.getJSON(ctx, "/api/widgets/settings?id="+url.QueryEscape(WidgetID), &st); err != nil {
		return nil, err
	}
	for _, s := range st.Senders {
		if s.Name == name {
			if err := c.postJSON(ctx, "/api/senders/manage", map[string]any{"action": "revoke", "widget": WidgetID, "revision": st.Revision, "sender": s.Sender}); err != nil {
				return nil, fmt.Errorf("alten Sender entfernen: %w", err)
			}
			if _, err := c.getJSON(ctx, "/api/widgets/settings?id="+url.QueryEscape(WidgetID), &st); err != nil {
				return nil, err
			}
		}
	}
	b, err := json.Marshal(map[string]any{"action": "pair", "widget": WidgetID, "revision": st.Revision, "name": name, "topic": topic})
	if err != nil {
		return nil, err
	}
	return c.post(ctx, "/api/senders/manage", "application/json", b)
}

// Enable schaltet das Widget ein (deaktivierte Widgets nehmen keine Sender-Ereignisse an).
func (c *Client) Enable(ctx context.Context) error {
	return c.postForm(ctx, "/api/widgets/enable", url.Values{"id": {WidgetID}, "enabled": {"true"}})
}

// Settings liefert die Rohdaten von /api/widgets/settings (für Diagnose).
func (c *Client) Settings(ctx context.Context) string {
	var v any
	raw, _ := c.getJSON(ctx, "/api/widgets/settings?id="+url.QueryEscape(WidgetID), &v)
	return raw
}

// GrantedHost liefert die Adresse (Host), für die die Freigabe „model“ des Widgets
// eingetragen ist ("" = keine oder unbekannt).
func (c *Client) GrantedHost(ctx context.Context) string {
	var v map[string]any
	if _, err := c.getJSON(ctx, "/api/widgets/settings?id="+url.QueryEscape(WidgetID), &v); err != nil {
		return ""
	}
	grants, _ := v["grants"].(map[string]any)
	local, _ := grants["local"].(map[string]any)
	m, _ := local["model"].(map[string]any)
	if ok, _ := m["allowed"].(bool); !ok {
		return ""
	}
	o, _ := m["origin"].(string)
	u, err := url.Parse(o)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

// Reset entfernt Kumiki Deck vom Kumiki: erst alle Sender des Widgets (best effort), dann das
// Widget selbst mit seinen Einstellungen und Freigaben (POST /api/widgets/remove).
// Ist das Widget nicht installiert, ist das kein Fehler.
func (c *Client) Reset(ctx context.Context) error {
	ver, _, err := c.Installed(ctx)
	if err != nil {
		return err
	}
	if ver == "" { // nicht installiert
		return nil
	}
	var st struct {
		Revision any `json:"revision"`
		Senders  []struct {
			Sender string `json:"sender"`
		} `json:"senders"`
	}
	if _, err := c.getJSON(ctx, "/api/widgets/settings?id="+url.QueryEscape(WidgetID), &st); err == nil {
		for _, s := range st.Senders {
			_ = c.postJSON(ctx, "/api/senders/manage", map[string]any{"action": "revoke", "widget": WidgetID, "revision": st.Revision, "sender": s.Sender})
			_, _ = c.getJSON(ctx, "/api/widgets/settings?id="+url.QueryEscape(WidgetID), &st)
		}
	}
	return c.postForm(ctx, "/api/widgets/remove", url.Values{"id": {WidgetID}})
}
