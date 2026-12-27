// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package server

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/extruma/kumiki-deck/internal/config"
	"github.com/extruma/kumiki-deck/internal/engine"
	"github.com/extruma/kumiki-deck/internal/ha"
	"github.com/extruma/kumiki-deck/internal/logx"
	"github.com/extruma/kumiki-deck/internal/obs"
	"github.com/extruma/kumiki-deck/internal/platform"
	"github.com/extruma/kumiki-deck/internal/relay"
	"github.com/extruma/kumiki-deck/internal/remote"
	"github.com/extruma/kumiki-deck/internal/sender"
	"github.com/extruma/kumiki-deck/internal/sprite"
	"github.com/extruma/kumiki-deck/internal/twitch"
	"github.com/extruma/kumiki-deck/internal/ui"
	"github.com/extruma/kumiki-deck/internal/update"
	"github.com/extruma/kumiki-deck/internal/youtube"
)

// MaxAssetSize ist die maximale Größe hochgeladener Bilder.
const MaxAssetSize = 2 << 20

// OBSInfo ist der von der UI genutzte Teil des OBS-Clients.
type OBSInfo interface {
	State() obs.State
	Scenes(ctx context.Context) ([]string, error)
	Sources(ctx context.Context, scene string) ([]string, error)
	Inputs(ctx context.Context) ([]string, error)
}

// HAInfo ist der von der UI genutzte Teil des HA-Clients.
type HAInfo interface {
	Status() (enabled, ok bool)
	Entities(ctx context.Context) ([]ha.Entity, error)
}

// RelayInfo ist der von der UI genutzte Teil des Relais.
type RelayInfo interface {
	Status() relay.Status
}

// SenderInfo ist der von der UI genutzte Teil des Sender-Publishers.
type SenderInfo interface {
	Status() sender.Status
	Test(ctx context.Context) (sender.Result, error)
}

// SessionHeader trägt das Sitzungstoken (API.md, Version 0.2).
const SessionHeader = "X-Kumiki-Session"

// NewSessionToken erzeugt ein zufälliges Sitzungstoken (128 Bit, hex).
func NewSessionToken() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// UI ist der UI-Server (API.md).
type UI struct {
	Store       *config.Store
	Engine      *engine.Engine
	Device      *Device
	OBS         OBSInfo     // darf nil sein
	HA          HAInfo      // darf nil sein
	Twitch      TwitchInfo  // darf nil sein
	YouTube     YouTubeInfo // darf nil sein
	Platform    platform.Platform
	Log         *logx.Logger
	Fingerprint string
	Version     string
	ExePath     string
	AssetsDir   string
	Port        int                                                    // tatsächlicher Port (für Host-/Origin-Prüfung)
	Session     string                                                 // Sitzungstoken; alle /api/-Anfragen brauchen es
	Relay       RelayInfo                                              // darf nil sein
	Sender      SenderInfo                                             // darf nil sein
	Sprites     *sprite.Cache                                          // für /api/sprite?asset=
	Update      *update.Checker                                        // darf nil sein
	Restart     func(exe string)                                       // beendet die App und startet die (neue) EXE; nil = nicht möglich
	Senders     *sender.Group                                          // Sender weiterer Kumikis (darf nil sein)
	PCClient    *remote.Client                                         // Aktionen auf weiteren PCs
	Pin         *remote.Pin                                            // Kopplungs-PIN dieses PCs (Zweitrechner)
	Scan        func(ctx context.Context, port int) []remote.Candidate // Suche im Heimnetz (nil = alle eigenen /24-Netze; Tests)

	auth uiAuth
	api  http.Handler // API ohne Schutzprüfungen (für gekoppelte PCs, Haupt-PC)

	linkMu sync.Mutex // vergibt Link-Tokens nacheinander

	fontsMu sync.Mutex
	fonts   []string
}

// NewUIServer erzeugt den http.Server an 127.0.0.1:port.
func NewUIServer(u *UI) *http.Server {
	return &http.Server{
		Addr:              net.JoinHostPort("127.0.0.1", strconv.Itoa(u.Port)),
		Handler:           u.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
}

// Handler liefert den gesamten UI-Handler inkl. Schutzprüfungen.
func (u *UI) Handler() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /api/config", u.getConfig)
	m.HandleFunc("PUT /api/config", u.putConfig)
	m.HandleFunc("GET /api/status", u.status)
	m.HandleFunc("GET /api/device", u.device)
	m.HandleFunc("POST /api/device/token", u.newToken)
	m.HandleFunc("POST /api/press", u.press)
	m.HandleFunc("POST /api/page", u.page)
	m.HandleFunc("GET /api/model", func(w http.ResponseWriter, r *http.Request) {
		b := u.Engine.ModelUI()
		sum := sha256.Sum256(b)
		etag := `"` + hex.EncodeToString(sum[:8]) + `"`
		w.Header().Set("ETag", etag)
		if r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		writeModel(w, b)
	})
	m.HandleFunc("POST /api/relay/topic", u.newRelayTopic)
	m.HandleFunc("PUT /api/relay", u.putRelay)
	m.HandleFunc("POST /api/sender", u.postSender)
	m.HandleFunc("DELETE /api/sender", u.deleteSender)
	m.HandleFunc("POST /api/sender/test", u.testSender)
	m.HandleFunc("GET /api/widget", u.widgetInfo)
	m.HandleFunc("GET /api/apps", u.apps)
	m.HandleFunc("POST /api/update/check", u.updateCheck)
	m.HandleFunc("POST /api/update/install", u.updateInstall)
	m.HandleFunc("POST /api/widget/update", u.widgetUpdate)
	m.HandleFunc("POST /api/widget/grant", u.widgetGrant)
	m.HandleFunc("GET /api/setup", u.setupStatus)
	m.HandleFunc("GET /api/auth", u.authState)
	m.HandleFunc("POST /api/login", u.login)
	m.HandleFunc("POST /api/uipass", u.setUIPass)
	m.HandleFunc("POST /api/setup", u.setupStart)
	m.HandleFunc("GET /api/sprite", u.getSprite)
	m.HandleFunc("GET /api/fonts", u.getFonts)
	m.HandleFunc("GET /api/icons", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"icons": config.Icons})
	})
	m.HandleFunc("POST /api/assets", u.upload)
	m.HandleFunc("POST /api/drop", u.drop)
	m.HandleFunc("POST /api/appicon", u.appIcon)
	m.HandleFunc("POST /api/pickfolder", u.pickFolder)
	m.HandleFunc("POST /api/background/stop", u.backgroundStop)
	m.HandleFunc("GET /api/remote", u.remoteInfo)
	m.HandleFunc("POST /api/welcome", u.welcome)
	m.HandleFunc("POST /api/reset", u.reset)
	m.HandleFunc("POST /api/firewall/fix", u.firewallFix)
	m.HandleFunc("POST /api/firewall/check", u.firewallCheck)
	m.HandleFunc("POST /api/remote", u.remoteSet)
	m.HandleFunc("POST /api/pcs", u.pcAdd)
	m.HandleFunc("POST /api/pcs/remove", u.pcRemove)
	m.HandleFunc("POST /api/pcs/test", u.pcTest)
	m.HandleFunc("POST /api/pcs/pin", u.pcPin)
	m.HandleFunc("POST /api/link/remove", u.linkRemove)
	m.HandleFunc("GET /assets/{id}", u.asset)
	m.HandleFunc("GET /api/obs/scenes", u.obsScenes)
	m.HandleFunc("GET /api/obs/sources", u.obsSources)
	m.HandleFunc("GET /api/obs/inputs", u.obsInputs)
	m.HandleFunc("GET /api/running", u.running)
	m.HandleFunc("GET /api/backups", u.backups)
	m.HandleFunc("POST /api/backups", u.backupNow)
	m.HandleFunc("POST /api/backups/restore", u.backupRestore)
	m.HandleFunc("GET /api/report", u.report)
	m.HandleFunc("POST /api/kumikis", u.kumikiSave)
	m.HandleFunc("POST /api/kumikis/remove", u.kumikiRemove)
	m.HandleFunc("GET /api/ha/entities", u.haEntities)
	m.HandleFunc("POST /api/autostart", u.autostart)
	m.HandleFunc("GET /api/log", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"lines": u.Log.Lines()})
	})
	m.HandleFunc("GET /api/export", u.export)
	m.HandleFunc("POST /api/import", u.importCfg)
	m.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeErr(w, http.StatusNotFound, "Unbekannter API-Pfad oder falsche Methode")
	})
	m.Handle("/", ui.Handler())
	u.api = m
	return u.guard(u.linkProxy(m))
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

// guard prüft Host (gegen DNS-Rebinding), bei schreibenden Anfragen zusätzlich
// X-Kumiki-UI: 1 und Origin.
func (u *UI) guard(next http.Handler) http.Handler {
	p := strconv.Itoa(u.Port)
	hosts := map[string]bool{"127.0.0.1:" + p: true, "localhost:" + p: true}
	origins := map[string]bool{"http://127.0.0.1:" + p: true, "http://localhost:" + p: true}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !hosts[strings.ToLower(r.Host)] {
			writeErr(w, http.StatusForbidden, "Zugriff verweigert (falscher Host)")
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			got := r.Header.Get(SessionHeader)
			if u.Session == "" || subtle.ConstantTimeCompare([]byte(got), []byte(u.Session)) != 1 {
				writeErr(w, http.StatusUnauthorized, "Sitzung abgelaufen – bitte über das Tray-Symbol öffnen")
				return
			}
			if !u.authOK(r) {
				writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "Bitte mit dem Passwort anmelden", "login": true})
				return
			}
		}
		switch r.Method {
		case http.MethodGet, http.MethodHead:
		default:
			if r.Header.Get("X-Kumiki-UI") != "1" {
				writeErr(w, http.StatusForbidden, "Zugriff verweigert (Header X-Kumiki-UI fehlt)")
				return
			}
			if o := r.Header.Get("Origin"); o != "" && !origins[strings.ToLower(o)] {
				writeErr(w, http.StatusForbidden, "Zugriff verweigert (fremde Herkunft)")
				return
			}
			if o := r.Header.Get("Origin"); o == "" {
				if s := r.Header.Get("Sec-Fetch-Site"); s != "" && s != "same-origin" && s != "none" {
					writeErr(w, http.StatusForbidden, "Zugriff verweigert (fremde Herkunft)")
					return
				}
			}
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

func decodeBody(w http.ResponseWriter, r *http.Request, v any, max int64) error {
	r.Body = http.MaxBytesReader(w, r.Body, max)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("Ungültiges JSON: %v", err)
	}
	return nil
}

func (u *UI) getConfig(w http.ResponseWriter, r *http.Request) {
	writeConfig(w, u.Store.Current())
}

// writeConfig liefert die maskierte Konfig mit "_rev" (Fingerabdruck der Decks, siehe DeckRev).
func writeConfig(w http.ResponseWriter, c *config.Config) {
	b, err := json.Marshal(c.Masked())
	if err != nil || len(b) < 2 {
		writeJSON(w, 200, c.Masked())
		return
	}
	rev, _ := json.Marshal(c.DeckRev())
	out := append([]byte(`{"_rev":`), rev...)
	if len(b) > 2 {
		out = append(out, ',')
	}
	out = append(out, b[1:]...)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(200)
	_, _ = w.Write(out)
}

func (u *UI) saveAndRespond(w http.ResponseWriter, c *config.Config) {
	if err := u.Store.Save(c); err != nil {
		var ve *config.ValidationError
		if errors.As(err, &ve) {
			writeJSON(w, http.StatusBadRequest, ve)
			return
		}
		u.Log.Errorf("Konfiguration speichern: %v", err)
		writeErr(w, http.StatusInternalServerError, "Speichern fehlgeschlagen: "+err.Error())
		return
	}
	writeConfig(w, c)
}

// decodeConfig liest eine Konfig; fehlen relay/sender (UI oder Datei aus 0.1), bleiben
// die aktuellen Werte erhalten.
// ErrStale: Die Decks wurden inzwischen woanders gespeichert.
var ErrStale = errors.New("Die Decks wurden inzwischen an einem anderen PC geändert – bitte die Seite neu laden (F5). Deine letzten Änderungen hier wurden nicht gespeichert, damit nichts überschrieben wird.")

func decodeConfig(w http.ResponseWriter, r *http.Request, cur *config.Config, checkRev bool) (*config.Config, error) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	b, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, errors.New("Konfiguration zu groß")
	}
	var c config.Config
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("Ungültiges JSON: %v", err)
	}
	var keys map[string]json.RawMessage
	_ = json.Unmarshal(b, &keys)
	if _, ok := keys["relay"]; !ok {
		c.Relay = cur.Relay
	}
	if _, ok := keys["sender"]; !ok {
		c.Sender = cur.Sender
	}
	if raw, ok := keys["_rev"]; ok && checkRev {
		var rev string
		if json.Unmarshal(raw, &rev) == nil && rev != cur.DeckRev() {
			return nil, ErrStale
		}
	}
	return &c, nil
}

func (u *UI) putConfig(w http.ResponseWriter, r *http.Request) {
	cur := u.Store.Current()
	c, err := decodeConfig(w, r, cur, true)
	if errors.Is(err, ErrStale) {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	// Relais, Sender und Kumiki-Adresse haben eigene Endpunkte; eine (evtl. ältere) Kopie
	// aus dem Editor darf sie nicht zurücksetzen.
	c.Relay, c.Sender, c.Device.Kumiki, c.Device.KumikiPass, c.UI.PassHash = cur.Relay, cur.Sender, cur.Device.Kumiki, cur.Device.KumikiPass, cur.UI.PassHash
	c.Kumikis = cur.Kumikis               // weitere Kumikis: eigene Endpunkte (/api/kumikis)
	c.Remote, c.PCs = cur.Remote, cur.PCs // weitere PCs: eigene Endpunkte (/api/remote, /api/pcs)
	c.General.Welcome = cur.General.Welcome
	c.Unmask(cur)
	if c.Device.Port != cur.Device.Port || c.UI.Port != cur.UI.Port {
		u.Log.Infof("Port geändert – wirkt nach einem Neustart der App")
	}
	u.saveAndRespond(w, c)
}

func (u *UI) status(w http.ResponseWriter, r *http.Request) { u.writeStatus(w, nil) }

// writeStatus schreibt /api/status. main ist der Zustand des Haupt-PCs (gekoppelter PC):
// Kumikis, Profile und Seiten kommen von dort, Version, Updates und Firewall von hier.
func (u *UI) writeStatus(w http.ResponseWriter, main map[string]any) {
	st := u.statusMap()
	st["pcsDown"] = u.Engine.PCDown()
	st["deckRev"] = u.Store.Current().DeckRev()
	if link := u.linkInfo(); link != nil {
		if main != nil {
			for _, k := range []string{"version", "update", "winget", "os", "firewall", "background"} {
				main[k] = st[k]
			}
			st = main
		} else {
			st["device"] = DeviceStatus{}
			st["kumikis"] = []any{}
		}
		st["link"] = link
	}
	writeJSON(w, 200, st)
}

func (u *UI) statusMap() map[string]any {
	es := u.Engine.Status()
	var obsSt obs.State
	if u.OBS != nil {
		obsSt = u.OBS.State()
	}
	var haEn, haOK bool
	if u.HA != nil {
		haEn, haOK = u.HA.Status()
	}
	relaySt := relay.Status{Enabled: u.Store.Current().Relay.Enabled}
	if u.Relay != nil {
		relaySt = u.Relay.Status()
	}
	senderSt := sender.Status{}
	if u.Sender != nil {
		senderSt = u.Sender.Status()
	}
	warnings := u.Store.Current().Warnings()
	if warnings == nil {
		warnings = []config.ValidationError{}
	}
	return map[string]any{
		"device":        u.Device.Status(),
		"kumikis":       u.kumikiStatus(),
		"obs":           obsSt,
		"ha":            map[string]bool{"enabled": haEn, "ok": haOK},
		"twitch":        u.twitchStatus(),
		"youtube":       u.youtubeStatus(),
		"mic":           map[string]bool{"muted": es.MicMuted, "supported": es.MicSupported},
		"activeProfile": es.ActiveProfile,
		"page":          map[string]any{"profile": es.PageProfile, "index": es.PageIndex},
		"version":       u.Version,
		"update":        u.updateInfo(),
		"winget":        IsWinget(u.ExePath),
		"widget":        u.widgetState(),
		"spotify":       map[string]string{"song": es.Song},
		"tags":          u.Engine.TagValues(),
		"os":            runtime.GOOS,
		"relay":         relaySt,
		"sender":        senderSt,
		"warnings":      warnings,
		"background":    platform.Background(),
		"firewall":      u.firewallState(),
	}
}

// Resource ist die am Gerät einzutragende Ressource (Manifest permissions.local).
type Resource struct {
	Key      string `json:"key"`
	Path     string `json:"path"`
	Interval int    `json:"interval,omitempty"`
	Method   string `json:"method,omitempty"`
}

// Resources liefert die lokalen Ressourcen des Widgets: model (GET) und press (POST).
func Resources() []Resource {
	return []Resource{{Key: "model", Path: "/api/deck/model", Interval: 5}, {Key: "press", Path: "/api/deck/press", Method: "POST"}}
}

// RelayJSON ist die Relais-Darstellung für die UI (Token nie im Klartext).
type RelayJSON struct {
	Enabled  bool   `json:"enabled"`
	Server   string `json:"server"`
	Topic    string `json:"topic"`
	TokenSet bool   `json:"tokenSet"`
}

func relayJSON(c *config.Config) RelayJSON {
	return RelayJSON{Enabled: c.Relay.Enabled, Server: c.Relay.Server, Topic: c.Relay.Topic, TokenSet: c.Relay.Token != ""}
}

// SenderJSON ist die Sender-Darstellung für die UI (ohne Schlüssel).
type SenderJSON struct {
	Configured bool   `json:"configured"`
	Device     string `json:"device"`
	Topic      string `json:"topic"`
}

func senderJSON(c *config.Config) SenderJSON {
	return SenderJSON{Configured: !c.Sender.Empty() && c.Sender.Validate() == nil, Device: c.Sender.Device, Topic: c.Sender.Topic}
}

func (u *UI) device(w http.ResponseWriter, r *http.Request) {
	c := u.Store.Current()
	addrs := LocalIPv4()
	if addrs == nil {
		addrs = []string{}
	}
	writeJSON(w, 200, map[string]any{
		"addresses":   addrs,
		"port":        c.Device.Port,
		"fingerprint": u.Fingerprint,
		"token":       c.Device.Token,
		"kumiki":      kumikiIP(c),
		"kumikiPass":  c.Device.KumikiPass != "",
		"hostname":    DefaultSenderName(),
		"resources":   Resources(),
		"relay":       relayJSON(c),
		"sender":      senderJSON(c),
	})
}

// updateAndRespond speichert per Store.Update und antwortet mit out(c) bzw. dem Fehler.
func (u *UI) updateAndRespond(w http.ResponseWriter, f func(*config.Config) error, out func(*config.Config) any) {
	c, err := u.Store.Update(f)
	if err != nil {
		var ve *config.ValidationError
		if errors.As(err, &ve) {
			writeJSON(w, http.StatusBadRequest, ve)
			return
		}
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, 200, out(c))
}

func (u *UI) newRelayTopic(w http.ResponseWriter, r *http.Request) {
	u.updateAndRespond(w, func(c *config.Config) error {
		t, err := relay.NewTopic()
		if err != nil {
			return errors.New("Topic konnte nicht erzeugt werden")
		}
		c.Relay.Topic = t
		u.Log.Infof("Neues Relais-Topic erzeugt – im Widget am Kumiki neu eintragen")
		return nil
	}, func(c *config.Config) any { return relayJSON(c) })
}

func (u *UI) putRelay(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled *bool   `json:"enabled"`
		Server  *string `json:"server"`
		Topic   *string `json:"topic"`
		Token   *string `json:"token"`
	}
	if err := decodeBody(w, r, &req, 4096); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	u.updateAndRespond(w, func(c *config.Config) error {
		if req.Enabled != nil {
			c.Relay.Enabled = *req.Enabled
			c.Relay.Keep = *req.Enabled
		}
		if req.Server != nil {
			c.Relay.Server = strings.TrimRight(strings.TrimSpace(*req.Server), "/")
		}
		if req.Topic != nil {
			c.Relay.Topic = strings.TrimSpace(*req.Topic)
		}
		if req.Token != nil && *req.Token != config.Mask {
			c.Relay.Token = strings.TrimSpace(*req.Token)
		}
		return nil
	}, func(c *config.Config) any { return relayJSON(c) })
}

func (u *UI) postSender(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	b, err := io.ReadAll(r.Body)
	if err != nil {
		writeErr(w, http.StatusRequestEntityTooLarge, "Senderdatei zu groß")
		return
	}
	cred, err := sender.ParseCredential(b)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	u.updateAndRespond(w, func(c *config.Config) error {
		c.Sender = cred
		return nil
	}, func(c *config.Config) any {
		u.Log.Infof("Lokaler Sender eingerichtet (Kumiki %s, Topic %s)", c.Sender.Device, c.Sender.Topic)
		return senderJSON(c)
	})
}

func (u *UI) deleteSender(w http.ResponseWriter, r *http.Request) {
	u.updateAndRespond(w, func(c *config.Config) error {
		c.Sender = config.Sender{}
		return nil
	}, func(c *config.Config) any { return senderJSON(c) })
}

func (u *UI) testSender(w http.ResponseWriter, r *http.Request) {
	if u.Sender == nil {
		writeJSON(w, 200, map[string]any{"ok": false, "status": 0, "msg": "Sender nicht verfügbar"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	res, err := u.Sender.Test(ctx)
	if err != nil {
		writeJSON(w, 200, map[string]any{"ok": false, "status": res.Status, "msg": err.Error()})
		return
	}
	msg := "Ereignis angenommen."
	if res.Duplicate {
		msg = "Bereits angenommen."
	}
	writeJSON(w, 200, map[string]any{"ok": true, "status": res.Status, "msg": msg})
}

var hexColor = regexp.MustCompile(`^[0-9A-Fa-f]{6}$`)

func (u *UI) getSprite(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	switch {
	case q.Get("asset") != "":
		if u.Sprites == nil {
			writeErr(w, http.StatusNotFound, "Bild nicht gefunden")
			return
		}
		s, err := u.Sprites.Asset(q.Get("asset"))
		switch {
		case errors.Is(err, sprite.ErrSVG):
			writeErr(w, http.StatusUnsupportedMediaType, err.Error())
		case errors.Is(err, sprite.ErrNotFound):
			writeErr(w, http.StatusNotFound, "Bild nicht gefunden")
		case err != nil:
			writeErr(w, http.StatusUnprocessableEntity, err.Error())
		default:
			writeJSON(w, 200, s)
		}
	case q.Get("icon") != "":
		fg := q.Get("fg")
		if fg != "" && !hexColor.MatchString(fg) {
			writeErr(w, http.StatusBadRequest, "fg muss 6 Hex-Ziffern haben, z. B. FFFFFF")
			return
		}
		s, ok := sprite.Glyph(q.Get("icon"), fg)
		if !ok {
			writeErr(w, http.StatusNotFound, "Symbol nicht gefunden")
			return
		}
		writeJSON(w, 200, s)
	default:
		writeErr(w, http.StatusBadRequest, "Parameter icon oder asset fehlt")
	}
}

func (u *UI) newToken(w http.ResponseWriter, r *http.Request) {
	_, err := u.Store.Update(func(c *config.Config) error {
		t, err := config.NewToken()
		c.Device.Token = t
		return err
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Token konnte nicht erzeugt werden: "+err.Error())
		return
	}
	u.Log.Infof("Neues Geräte-Token erzeugt – am Kumiki neu eintragen")
	u.device(w, r)
}

func (u *UI) press(w http.ResponseWriter, r *http.Request) {
	var req struct{ Profile, Page, Button string }
	if err := decodeBody(w, r, &req, 4096); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	ok, msg, err := u.Engine.PressButton(req.Profile, req.Page, req.Button)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": ok, "msg": msg})
}

func (u *UI) page(w http.ResponseWriter, r *http.Request) {
	var req struct{ Profile, Page string }
	if err := decodeBody(w, r, &req, 4096); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := u.Engine.SetPage(req.Profile, req.Page); err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (u *UI) getFonts(w http.ResponseWriter, r *http.Request) {
	u.fontsMu.Lock()
	defer u.fontsMu.Unlock()
	if u.fonts == nil {
		f, err := u.Platform.Fonts()
		if err != nil && !errors.Is(err, platform.ErrUnsupported) {
			u.Log.Errorf("Schriften lesen: %v", err)
		}
		if err == nil {
			u.fonts = f
		}
		if f == nil {
			f = []string{}
		}
		writeJSON(w, 200, map[string]any{"fonts": f})
		return
	}
	writeJSON(w, 200, map[string]any{"fonts": u.fonts})
}

var assetID = regexp.MustCompile(`^[a-f0-9]{16}\.(png|jpg|gif|svg)$`)

// sniffImage erkennt PNG/JPG/GIF/SVG an den ersten Bytes; "" = nicht erlaubt.
func sniffImage(b []byte) string {
	switch {
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		return "png"
	case bytes.HasPrefix(b, []byte{0xFF, 0xD8, 0xFF}):
		return "jpg"
	case bytes.HasPrefix(b, []byte("GIF87a")), bytes.HasPrefix(b, []byte("GIF89a")):
		return "gif"
	}
	head := b
	if len(head) > 2048 {
		head = head[:2048]
	}
	head = bytes.TrimPrefix(head, []byte("\xEF\xBB\xBF"))
	head = bytes.ToLower(bytes.TrimSpace(head))
	if (bytes.HasPrefix(head, []byte("<?xml")) || bytes.HasPrefix(head, []byte("<svg")) ||
		bytes.HasPrefix(head, []byte("<!--")) || bytes.HasPrefix(head, []byte("<!doctype svg"))) &&
		bytes.Contains(head, []byte("<svg")) {
		return "svg"
	}
	return ""
}

func (u *UI) upload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, MaxAssetSize+64<<10)
	if err := r.ParseMultipartForm(MaxAssetSize + 64<<10); err != nil {
		writeErr(w, http.StatusRequestEntityTooLarge, "Datei zu groß oder ungültig (max. 2 MB)")
		return
	}
	defer r.MultipartForm.RemoveAll()
	f, hdr, err := r.FormFile("file")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "Feld „file“ fehlt")
		return
	}
	defer f.Close()
	if hdr.Size > MaxAssetSize {
		writeErr(w, http.StatusRequestEntityTooLarge, "Datei zu groß (max. 2 MB)")
		return
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxAssetSize+1))
	if err != nil || len(data) > MaxAssetSize {
		writeErr(w, http.StatusRequestEntityTooLarge, "Datei zu groß (max. 2 MB)")
		return
	}
	ext := sniffImage(data)
	if ext == "" {
		writeErr(w, http.StatusUnsupportedMediaType, "Nur PNG, JPG, GIF oder SVG erlaubt")
		return
	}
	id, err := u.saveAsset(data, ext)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, 200, map[string]string{"id": id})
}

// saveAsset legt ein Bild unter einer zufälligen ID im Ordner assets ab.
func (u *UI) saveAsset(data []byte, ext string) (string, error) {
	rb := make([]byte, 8)
	if _, err := rand.Read(rb); err != nil {
		return "", errors.New("Zufallszahl fehlgeschlagen")
	}
	id := hex.EncodeToString(rb) + "." + ext
	if err := os.MkdirAll(u.AssetsDir, 0o700); err != nil {
		return "", errors.New("Ordner assets konnte nicht angelegt werden")
	}
	if err := os.WriteFile(filepath.Join(u.AssetsDir, id), data, 0o600); err != nil {
		return "", errors.New("Speichern fehlgeschlagen")
	}
	return id, nil
}

func (u *UI) asset(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !assetID.MatchString(id) {
		writeErr(w, http.StatusNotFound, "Bild nicht gefunden")
		return
	}
	b, err := os.ReadFile(filepath.Join(u.AssetsDir, id))
	if err != nil {
		writeErr(w, http.StatusNotFound, "Bild nicht gefunden")
		return
	}
	ct := map[string]string{"png": "image/png", "jpg": "image/jpeg", "gif": "image/gif", "svg": "image/svg+xml"}[id[strings.LastIndexByte(id, '.')+1:]]
	w.Header().Set("Content-Type", ct)
	// SVG kann Skripte enthalten → in Sandbox ausliefern.
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src data:; sandbox")
	w.Header().Set("Cache-Control", "private, max-age=86400")
	_, _ = w.Write(b)
}

func (u *UI) obsScenes(w http.ResponseWriter, r *http.Request) {
	scenes := []string{}
	if u.OBS != nil && u.OBS.State().Connected {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		if s, err := u.OBS.Scenes(ctx); err == nil {
			scenes = s
		}
	}
	writeJSON(w, 200, map[string]any{"scenes": scenes, "connected": u.OBS != nil && u.OBS.State().Connected})
}

// obsSources: GET /api/obs/sources?scene=… → Quellen der Szene (leer ohne Verbindung).
func (u *UI) obsSources(w http.ResponseWriter, r *http.Request) {
	src := []string{}
	if sc := r.URL.Query().Get("scene"); sc != "" && u.OBS != nil && u.OBS.State().Connected {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		if s, err := u.OBS.Sources(ctx, sc); err == nil {
			src = s
		}
	}
	writeJSON(w, 200, map[string]any{"sources": src})
}

// running: GET /api/running → laufende Programme (mit Ton / mit Fenster) für Vorschläge.
func (u *UI) running(w http.ResponseWriter, r *http.Request) {
	audio, wins := []string{}, []string{}
	if u.Platform != nil {
		a, ws, _ := u.Platform.RunningApps()
		if a != nil {
			audio = a
		}
		if ws != nil {
			wins = ws
		}
	}
	writeJSON(w, 200, map[string]any{"audio": audio, "windows": wins})
}

// obsInputs: GET /api/obs/inputs → Eingänge (Mikrofon, Desktop-Audio …) für „Eingang stumm“.
func (u *UI) obsInputs(w http.ResponseWriter, r *http.Request) {
	in := []string{}
	if u.OBS != nil && u.OBS.State().Connected {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		if s, err := u.OBS.Inputs(ctx); err == nil {
			in = s
		}
	}
	writeJSON(w, 200, map[string]any{"inputs": in})
}

func (u *UI) haEntities(w http.ResponseWriter, r *http.Request) {
	ents := []ha.Entity{}
	if u.HA != nil {
		if en, _ := u.HA.Status(); en {
			ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
			defer cancel()
			if e, err := u.HA.Entities(ctx); err == nil {
				ents = e
			}
		}
	}
	writeJSON(w, 200, map[string]any{"entities": ents})
}

func (u *UI) autostart(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := decodeBody(w, r, &req, 1024); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	enabled, err := ApplyAutostart(u.Platform, u.Store, u.ExePath, req.Enabled)
	if err != nil {
		u.Log.Errorf("Autostart: %v", err)
		if errors.Is(err, platform.ErrUnsupported) {
			writeErr(w, http.StatusNotImplemented, "Autostart wird auf diesem System nicht unterstützt")
			return
		}
		writeErr(w, http.StatusInternalServerError, "Autostart konnte nicht gesetzt werden: "+err.Error())
		return
	}
	writeJSON(w, 200, map[string]bool{"enabled": enabled})
}

// ApplyAutostart setzt den Autostart im System und in general.autostart
// (auch vom Tray-Menü genutzt).
func ApplyAutostart(p platform.Platform, s *config.Store, exe string, enabled bool) (bool, error) {
	if err := p.SetAutostart(enabled, exe); err != nil {
		return false, err
	}
	if s.Current().General.Autostart != enabled {
		if _, err := s.Update(func(c *config.Config) error { c.General.Autostart = enabled; return nil }); err != nil {
			return enabled, err
		}
	}
	return enabled, nil
}

func (u *UI) export(w http.ResponseWriter, r *http.Request) {
	b, err := json.MarshalIndent(u.Store.Current().WithoutSecrets(), "", "  ")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Export fehlgeschlagen")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="kumikideck-config.json"`)
	_, _ = w.Write(b)
}

func (u *UI) importCfg(w http.ResponseWriter, r *http.Request) {
	cur := u.Store.Current()
	c, err := decodeConfig(w, r, cur, false)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	c.KeepSecrets(cur)
	if _, err := u.Store.Backup("vor-import"); err != nil {
		u.Log.Errorf("Sicherung vor Import: %v", err)
	}
	u.saveAndRespond(w, c)
}

func (u *UI) updateInfo() update.Info {
	if u.Update == nil {
		return update.Info{}
	}
	return u.Update.Info()
}

// IsWinget meldet, ob die EXE über winget installiert wurde (portable Paket unter
// %LOCALAPPDATA%\Microsoft\WinGet\Packages\…).
func IsWinget(exe string) bool {
	return strings.Contains(strings.ToLower(strings.ReplaceAll(exe, "/", `\`)), `\microsoft\winget\packages\`)
}

// updateCheck: POST /api/update/check → jetzt nach einer neuen Version suchen.
func (u *UI) updateCheck(w http.ResponseWriter, r *http.Request) {
	if u.Update == nil {
		writeErr(w, http.StatusServiceUnavailable, "Update-Prüfung nicht verfügbar")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	writeJSON(w, 200, u.Update.Check(ctx))
}

// TwitchInfo ist der von der UI genutzte Teil des Twitch-Clients.
type TwitchInfo interface {
	Status() (active, ok bool, source string)
	Streams() map[string]twitch.Stream
}

func (u *UI) twitchStatus() map[string]any {
	if u.Twitch == nil {
		return map[string]any{"active": false, "streams": map[string]twitch.Stream{}}
	}
	active, ok, src := u.Twitch.Status()
	return map[string]any{"active": active, "ok": ok, "source": src, "streams": u.Twitch.Streams()}
}

// YouTubeInfo ist der von der UI genutzte Teil des YouTube-Clients.
type YouTubeInfo interface {
	Status() (active, ok bool, source string)
	Streams() map[string]youtube.Stream
}

func (u *UI) youtubeStatus() map[string]any {
	if u.YouTube == nil {
		return map[string]any{"active": false, "streams": map[string]youtube.Stream{}}
	}
	active, ok, src := u.YouTube.Status()
	return map[string]any{"active": active, "ok": ok, "source": src, "streams": u.YouTube.Streams()}
}
