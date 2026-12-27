// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package server

// Geteilte Decks: Alle Kumikis hängen am Haupt-PC. Gekoppelte PCs zeigen und bearbeiten
// dieselben Decks – ihre Oberfläche leitet die Anfragen an den Haupt-PC weiter
// (HTTPS, Zertifikat festgenagelt, Link-Token). Kopplung per wechselndem 6-stelligem PIN.

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/extruma/kumiki-deck/internal/config"
	"github.com/extruma/kumiki-deck/internal/remote"
)

// localOnly sind Oberflächen-Pfade, die immer dieser PC selbst beantwortet (nie
// weitergeleitet). Der Haupt-PC lehnt sie für gekoppelte PCs ebenso ab.
var localOnly = []string{
	"/api/auth", "/api/login", "/api/uipass", "/api/remote", "/api/link",
	"/api/update/", "/api/autostart", "/api/firewall/", "/api/log", "/api/report",
	"/api/welcome", "/api/reset", "/api/apps", "/api/pickfolder", "/api/background/",
	"/api/backups", "/api/export", "/api/import",
}

func isLocalOnly(path string) bool {
	for _, p := range localOnly {
		if path == p || strings.HasSuffix(p, "/") && strings.HasPrefix(path, p) || strings.HasPrefix(path, p+"/") {
			return true
		}
	}
	return false
}

// forwardable: was ein gekoppelter PC an den Haupt-PC weiterreicht.
func forwardable(path string) bool {
	return (strings.HasPrefix(path, "/api/") || strings.HasPrefix(path, "/assets/")) && !isLocalOnly(path)
}

func newSecret() (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", errors.New("Zufallszahl fehlgeschlagen")
	}
	return hex.EncodeToString(b), nil
}

// selfLink: Zugang zu diesem PC (Haupt-PC) für einen gekoppelten PC.
func (u *UI) selfLink(token, self string) config.MainLink {
	name, _ := os.Hostname()
	hosts := LocalIPv4()
	if name != "" {
		hosts = append(hosts, name)
	}
	return config.MainLink{Name: name, Hosts: hosts, Port: u.Store.Current().Device.Port, Token: token, Fingerprint: u.Fingerprint, Self: self}
}

// ---------- gekoppelter PC: Weiterleitung an den Haupt-PC ----------

// linkProxy leitet Oberflächen-Anfragen an den Haupt-PC weiter, solange dieser PC
// gekoppelt ist. /api/status wird zusammengesetzt (Kumiki-Zustand vom Haupt-PC,
// Version, Updates und Firewall von hier).
func (u *UI) linkProxy(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m := u.Store.Current().Remote.Main
		if m == nil || u.PCClient == nil || !forwardable(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		var body []byte
		if r.Body != nil {
			b, err := io.ReadAll(io.LimitReader(r.Body, remote.MaxProxyBody+1))
			if err != nil || len(b) > remote.MaxProxyBody {
				writeErr(w, http.StatusRequestEntityTooLarge, "Anfrage zu groß")
				return
			}
			body = b
		}
		pq := r.URL.Path
		if r.URL.RawQuery != "" {
			pq += "?" + r.URL.RawQuery
		}
		// Unverändertes Modell nicht erneut übertragen (ETag; die Vorschau fragt alle 2 s)
		cacheable := r.Method == http.MethodGet && r.URL.Path == "/api/model"
		var etag string
		var cached []byte
		if cacheable {
			proxyCache.Lock()
			etag, cached = proxyCache.etag, proxyCache.body
			proxyCache.Unlock()
		}
		// Status und Vorschau fragt die Oberfläche alle 2 s: kurz warten und bei einem gerade nicht
		// erreichbaren Haupt-PC sofort antworten – sonst stauen sich die Anfragen im Browser
		// (höchstens 6 gleichzeitig) und die ganze Oberfläche wirkt tot.
		poll := r.Method == http.MethodGet && (r.URL.Path == "/api/status" || r.URL.Path == "/api/model")
		limit := 25 * time.Second
		if poll {
			limit = 6 * time.Second
			mainOnline.Lock()
			down := !mainOnline.ok && !mainOnline.at.IsZero() && time.Since(mainOnline.at) < 10*time.Second
			mainOnline.Unlock()
			if down {
				if r.URL.Path == "/api/status" {
					u.writeStatus(w, nil)
				} else {
					writeErr(w, http.StatusBadGateway, "Haupt-PC „"+m.Name+"“ ist nicht erreichbar.")
				}
				return
			}
		}
		pctx, cancel := context.WithTimeout(r.Context(), limit)
		defer cancel()
		resp, err := u.PCClient.Proxy(pctx, *m, r.Method, pq, r.Header.Get("Content-Type"), etag, body)
		if err == nil && cacheable {
			if resp.Status == http.StatusNotModified && cached != nil {
				resp = remote.ProxyResponse{Status: 200, ContentType: "application/json", Body: cached}
			} else if resp.Status == http.StatusOK && resp.ETag != "" {
				proxyCache.Lock()
				proxyCache.etag, proxyCache.body = resp.ETag, resp.Body
				proxyCache.Unlock()
			}
		}
		if err != nil {
			u.setMainOnline(false)
			if r.URL.Path == "/api/status" { // Oberfläche bleibt bedienbar und zeigt den Hinweis
				u.writeStatus(w, nil)
				return
			}
			writeErr(w, http.StatusBadGateway, "Haupt-PC „"+m.Name+"“ ist nicht erreichbar ("+err.Error()+"). Ist er an und läuft Kumiki Deck dort?")
			return
		}
		u.setMainOnline(true)
		if resp.Status == http.StatusUnauthorized {
			writeErr(w, http.StatusBadGateway, "Der Haupt-PC „"+m.Name+"“ kennt diesen PC nicht mehr – unter Einstellungen → Weitere PCs die Verbindung lösen und neu koppeln.")
			return
		}
		if r.URL.Path == "/api/status" && resp.Status == http.StatusOK {
			var st map[string]any
			if json.Unmarshal(resp.Body, &st) == nil {
				u.writeStatus(w, st)
				return
			}
		}
		// Nur JSON und Bilder durchreichen (nie HTML/Skripte vom anderen PC in diese Oberfläche).
		ct := strings.ToLower(resp.ContentType)
		if !strings.HasPrefix(ct, "application/json") && !strings.HasPrefix(ct, "image/") {
			ct = "application/octet-stream"
		}
		w.Header().Set("Content-Type", ct)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(resp.Status)
		_, _ = w.Write(resp.Body)
	})
}

var proxyCache struct {
	sync.Mutex
	etag string
	body []byte
}

var mainOnline struct {
	sync.Mutex
	ok bool
	at time.Time
}

func (u *UI) setMainOnline(ok bool) {
	mainOnline.Lock()
	mainOnline.ok, mainOnline.at = ok, time.Now()
	mainOnline.Unlock()
}

// linkInfo beschreibt die Kopplung dieses PCs für die Oberfläche (nil = eigener Haupt-PC).
func (u *UI) linkInfo() map[string]any {
	m := u.Store.Current().Remote.Main
	if m == nil {
		return nil
	}
	mainOnline.Lock()
	ok := mainOnline.ok
	mainOnline.Unlock()
	return map[string]any{"name": m.Name, "self": m.Self, "online": ok}
}

// ---------- Haupt-PC: Oberflächen-API für gekoppelte PCs ----------

// ServeLinked beantwortet eine Oberflächen-Anfrage eines gekoppelten PCs (Pfad ohne PathUI).
func (u *UI) ServeLinked(w http.ResponseWriter, r *http.Request, pc *config.PC) {
	p := strings.TrimPrefix(r.URL.Path, remote.PathUI)
	if !forwardable(p) {
		writeErr(w, http.StatusForbidden, "Das geht nur direkt an diesem PC.")
		return
	}
	if u.Store.Current().Remote.Main != nil {
		writeErr(w, http.StatusConflict, "Dieser PC ist selbst mit einem Haupt-PC gekoppelt.")
		return
	}
	r2 := r.Clone(r.Context())
	r2.URL.Path, r2.URL.RawPath = p, ""
	r2.RequestURI = ""
	r2.Body = io.NopCloser(io.LimitReader(r.Body, remote.MaxProxyBody))
	u.api.ServeHTTP(w, r2)
}

// ---------- Kopplung per PIN ----------

// pinState: GET /api/remote liefert zusätzlich PIN und Ablauf (Zweitrechner).
func (u *UI) pinState() map[string]any {
	if u.Pin == nil || !u.Store.Current().Remote.Enabled {
		return nil
	}
	pin, until := u.Pin.Current()
	left := int(time.Until(until).Seconds() + 0.999)
	if pin == "" {
		return map[string]any{"pin": "", "locked": left}
	}
	return map[string]any{"pin": pin, "left": left, "life": int(remote.PinLifetime / time.Second)}
}

// pcPin: POST /api/pcs/pin {pin} → PC mit diesem PIN im Heimnetz suchen und koppeln.
func (u *UI) pcPin(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Pin string `json:"pin"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 1024)).Decode(&in)
	pin := strings.TrimSpace(strings.ReplaceAll(in.Pin, " ", ""))
	if len(pin) != 6 || strings.Trim(pin, "0123456789") != "" {
		writeErr(w, http.StatusBadRequest, "Bitte den 6-stelligen PIN vom anderen PC eingeben.")
		return
	}
	cur := u.Store.Current()
	if cur.Remote.Main != nil {
		writeErr(w, http.StatusConflict, "Dieser PC ist selbst mit „"+cur.Remote.Main.Name+"“ gekoppelt – PCs koppelst du am Haupt-PC.")
		return
	}
	if len(cur.PCs) >= 8 {
		writeErr(w, http.StatusBadRequest, "Höchstens 8 weitere PCs.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	self := LocalIPv4()
	scan := u.Scan
	if scan == nil {
		scan = func(ctx context.Context, port int) []remote.Candidate { return remote.Scan(ctx, self, port, self) }
	}
	cands := scan(ctx, cur.Device.Port)
	if len(cands) == 0 {
		writeErr(w, http.StatusNotFound, "Kein PC mit offener Kopplung gefunden. Ist am anderen PC Kumiki Deck gestartet und „Von anderem PC steuern lassen“ eingeschaltet? Beide PCs müssen im selben Heimnetz sein (die Windows-Firewall muss Kumiki Deck erlauben).")
		return
	}
	link, err := newSecret()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	id := nextPCID(cur)
	for _, c := range cands {
		if c.Fingerprint == u.Fingerprint {
			continue
		}
		if old := pcByFingerprint(cur, c.Fingerprint); old != nil {
			id = old.ID
		}
		rep, err := remote.Pair(ctx, c, remote.PairRequest{Pin: pin, Main: u.selfLink(link, id)})
		if errors.Is(err, remote.ErrWrongPin) {
			continue
		}
		if err != nil {
			u.Log.Infof("Koppeln mit %s (%s): %v", c.Name, c.Host, err)
			continue
		}
		name := strings.TrimSpace(rep.Name)
		if name == "" {
			name = c.Name
		}
		if r := []rune(name); len(r) > 30 {
			name = string(r[:30])
		}
		hosts := append([]string{c.Host}, rep.Hosts...)
		pc := config.PC{ID: id, Name: name, Hosts: dedupe(hosts, 8), Port: c.Port, Token: rep.Token, Fingerprint: c.Fingerprint, Link: link}
		cfg, err := u.Store.Update(func(cf *config.Config) error { return putPC(cf, pc) })
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		u.Log.Infof("PC „%s“ (%s) per PIN gekoppelt", name, c.Host)
		writeJSON(w, 200, map[string]any{"name": name, "config": cfg.Masked()})
		return
	}
	writeErr(w, http.StatusForbidden, "PIN falsch oder abgelaufen – bitte den aktuellen PIN vom anderen PC eingeben.")
}

func dedupe(in []string, max int) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if s != "" && !seen[s] && len(out) < max {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func nextPCID(c *config.Config) string {
	ids := map[string]bool{}
	for _, p := range c.PCs {
		ids[p.ID] = true
	}
	for n := 1; ; n++ {
		if id := "pc" + strconv.Itoa(n); !ids[id] {
			return id
		}
	}
}

func pcByFingerprint(c *config.Config, fp string) *config.PC {
	for i := range c.PCs {
		if c.PCs[i].Fingerprint == fp {
			return &c.PCs[i]
		}
	}
	return nil
}

// putPC fügt pc hinzu oder ersetzt den PC mit gleicher ID bzw. gleichem Zertifikat.
func putPC(c *config.Config, pc config.PC) error {
	for i := range c.PCs {
		if c.PCs[i].ID == pc.ID || c.PCs[i].Fingerprint == pc.Fingerprint {
			pc.ID = c.PCs[i].ID
			c.PCs[i] = pc
			return nil
		}
	}
	if len(c.PCs) >= 8 {
		return errors.New("Höchstens 8 weitere PCs.")
	}
	c.PCs = append(c.PCs, pc)
	return nil
}

// linkRemove: POST /api/link/remove → diesen PC vom Haupt-PC lösen (eigene Decks wieder).
func (u *UI) linkRemove(w http.ResponseWriter, r *http.Request) {
	_, err := u.Store.Update(func(c *config.Config) error { c.Remote.Main = nil; return nil })
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	u.Log.Infof("Verbindung zum Haupt-PC gelöst – dieser PC zeigt wieder seine eigenen Decks")
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// EnsureLinks gibt gekoppelten PCs ohne Link (Kopplung vor 0.8) den Zugang zu den Decks
// und prüft regelmäßig, welche PCs erreichbar sind (für rote Tasten). Läuft bis ctx endet.
func (u *UI) EnsureLinks(ctx context.Context) {
	t := time.NewTicker(10 * time.Second)
	defer t.Stop()
	fails := map[string]int{}
	for {
		cfg := u.Store.Current()
		down := map[string]bool{}
		var mu sync.Mutex
		var wg sync.WaitGroup
		for _, pc := range cfg.PCs {
			wg.Add(1)
			go func(pc config.PC) {
				defer wg.Done()
				cctx, cancel := context.WithTimeout(ctx, 6*time.Second)
				defer cancel()
				_, err := u.PCClient.Ping(cctx, pc)
				mu.Lock()
				if err != nil {
					fails[pc.ID]++
				} else {
					fails[pc.ID] = 0
				}
				if fails[pc.ID] >= 2 { // zweimal hintereinander → nicht erreichbar
					down[pc.ID] = true
				}
				mu.Unlock()
				if err == nil && pc.Link == "" && cfg.Remote.Main == nil {
					u.linkOld(cctx, pc)
				}
			}(pc)
		}
		wg.Wait()
		for id := range fails {
			if cfg.PC(id) == nil {
				delete(fails, id)
			}
		}
		if u.Engine != nil {
			u.Engine.SetPCDown(down)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (u *UI) linkOld(ctx context.Context, pc config.PC) {
	u.linkMu.Lock() // nie zwei Link-Tokens gleichzeitig vergeben
	defer u.linkMu.Unlock()
	if p := u.Store.Current().PC(pc.ID); p == nil || p.Link != "" {
		return
	}
	link, err := newSecret()
	if err != nil {
		return
	}
	if err := u.PCClient.Link(ctx, pc, u.selfLink(link, pc.ID)); err != nil {
		return // ältere Version dort – später erneut
	}
	_, _ = u.Store.Update(func(c *config.Config) error {
		if p := c.PC(pc.ID); p != nil {
			p.Link = link // genau das Token, das der PC jetzt hat
		}
		return nil
	})
	u.Log.Infof("„%s“ bearbeitet jetzt dieselben Decks wie dieser PC", pc.Name)
}

// ---------- Zweitrechner: Geräte-Server-Endpunkte ----------

// hello: POST PathHello (ohne Token) – nur Name und ob die Kopplung offen ist.
func (d *Device) hello(w http.ResponseWriter) {
	name, _ := os.Hostname()
	writeJSONDev(w, remote.Hello{App: "kumiki-deck", Name: name, Pairing: d.Store.Current().Remote.Enabled && d.Pin != nil})
}

// pair: POST PathPair {pin, main} – PIN prüfen, Zugang zum Haupt-PC merken, eigenen Zugang zurückgeben.
func (d *Device) pair(w http.ResponseWriter, r *http.Request) {
	var in remote.PairRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&in); err != nil {
		jsonErr(w, http.StatusBadRequest, `{"err":"Ungültige Anfrage"}`)
		return
	}
	cur := d.Store.Current()
	if !cur.Remote.Enabled || d.Pin == nil {
		jsonErr(w, http.StatusForbidden, `{"err":"Kopplung ist an diesem PC aus"}`)
		return
	}
	if !d.Pin.Check(in.Pin) {
		d.Log.Infof("Kopplung: falscher PIN von %s", clientIP(r))
		jsonErr(w, http.StatusForbidden, `{"err":"pin"}`)
		return
	}
	if len(cur.PCs) > 0 {
		jsonErr(w, http.StatusConflict, `{"err":"Dieser PC ist selbst Haupt-PC (hat gekoppelte PCs) – bitte andersherum koppeln."}`)
		return
	}
	m := in.Main
	if len(m.Token) < 16 || len(m.Fingerprint) != 95 || m.Port < 1 || m.Port > 65535 || len(m.Hosts) == 0 {
		jsonErr(w, http.StatusBadRequest, `{"err":"Ungültige Anfrage"}`)
		return
	}
	m.Hosts = dedupe(append([]string{clientIP(r)}, m.Hosts...), 8)
	cfg, err := d.Store.Update(func(c *config.Config) error {
		c.Remote.Main = &m
		return nil
	})
	if err != nil {
		jsonErr(w, http.StatusInternalServerError, `{"err":"Speichern fehlgeschlagen"}`)
		return
	}
	d.Log.Infof("Mit Haupt-PC „%s“ gekoppelt – Einstellungen zeigen jetzt dessen Decks", m.Name)
	name, _ := os.Hostname()
	hosts := LocalIPv4()
	if name != "" {
		hosts = append(hosts, name)
	}
	writeJSONDev(w, remote.PairReply{Name: name, Hosts: hosts, Port: cfg.Device.Port, Token: cfg.Remote.Token})
}

// link/unlink: der Haupt-PC (mit dem Remote-Token dieses PCs) setzt bzw. löscht den Zugang.
func (d *Device) link(w http.ResponseWriter, r *http.Request, path string) {
	if path == remote.PathUnlink {
		cur := d.Store.Current()
		if cur.Remote.Main != nil {
			_, _ = d.Store.Update(func(c *config.Config) error { c.Remote.Main = nil; return nil })
			d.Log.Infof("Haupt-PC hat diesen PC entfernt – eigene Decks wieder aktiv")
		}
		writeJSONDev(w, map[string]bool{"ok": true})
		return
	}
	var m config.MainLink
	if err := json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&m); err != nil || len(m.Token) < 16 || len(m.Fingerprint) != 95 || len(m.Hosts) == 0 {
		jsonErr(w, http.StatusBadRequest, `{"err":"Ungültige Anfrage"}`)
		return
	}
	if len(d.Store.Current().PCs) > 0 {
		jsonErr(w, http.StatusConflict, `{"err":"Dieser PC ist selbst Haupt-PC"}`)
		return
	}
	m.Hosts = dedupe(append([]string{clientIP(r)}, m.Hosts...), 8)
	if _, err := d.Store.Update(func(c *config.Config) error { c.Remote.Main = &m; return nil }); err != nil {
		jsonErr(w, http.StatusInternalServerError, `{"err":"Speichern fehlgeschlagen"}`)
		return
	}
	d.Log.Infof("Mit Haupt-PC „%s“ verbunden – Einstellungen zeigen jetzt dessen Decks", m.Name)
	writeJSONDev(w, map[string]bool{"ok": true})
}

// linked: Oberflächen-Anfrage eines gekoppelten PCs (Haupt-PC-Seite).
func (d *Device) linked(w http.ResponseWriter, r *http.Request) {
	got := ""
	if h := r.Header.Get("Authorization"); len(h) > 7 && strings.EqualFold(h[:7], "Bearer ") {
		got = strings.TrimSpace(h[7:])
	}
	pc := d.Store.Current().PCByLink(got)
	d.mu.Lock()
	ui := d.ui
	d.mu.Unlock()
	if pc == nil || ui == nil || ui.api == nil {
		d.mu.Lock()
		logIt := time.Since(d.lastFail) > time.Minute
		d.lastFail = time.Now()
		d.mu.Unlock()
		if logIt {
			d.Log.Errorf("Gekoppelter PC: Zugriff von %s abgelehnt", clientIP(r))
		}
		jsonErr(w, http.StatusUnauthorized, `{"err":"token"}`)
		return
	}
	ui.ServeLinked(w, r, pc)
}
