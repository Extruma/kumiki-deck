// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

// Package server enthält den Geräte-Server (HTTPS, PROTOCOL.md) und den
// UI-Server (127.0.0.1, API.md).
package server

import (
	"context"
	"crypto/subtle"
	"crypto/tls"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/extruma/kumiki-deck/internal/config"
	"github.com/extruma/kumiki-deck/internal/engine"
	"github.com/extruma/kumiki-deck/internal/logx"
	"github.com/extruma/kumiki-deck/internal/relay"
	"github.com/extruma/kumiki-deck/internal/remote"
	"github.com/extruma/kumiki-deck/internal/sender"
)

// ConnectedWindow: so lange nach der letzten Anfrage bzw. dem letzten Relais-Tastendruck
// gilt das Gerät als verbunden (ANNAHME: ohne Sender lädt das Widget alle 60 s, mit Sender
// nur nach „neu laden“ – daher großzügig).
const ConnectedWindow = 3 * time.Minute

// Device ist der Geräte-Server.
type Device struct {
	Store  *config.Store
	Engine *engine.Engine
	Log    *logx.Logger
	Pin    *remote.Pin // Kopplungs-PIN (Zweitrechner); nil = Kopplung per PIN aus

	mu       sync.Mutex
	lastSeen time.Time
	lastIP   string
	lastFail time.Time
	seen     map[string]time.Time // weitere Kumikis: ID → letzter Kontakt
	ui       *UI                  // für Oberflächen-Anfragen gekoppelter PCs (Haupt-PC)
}

// SetUI verbindet den Geräte-Server mit der Oberfläche (für gekoppelte PCs).
func (d *Device) SetUI(u *UI) {
	d.mu.Lock()
	d.ui = u
	d.mu.Unlock()
}

// SeenAt liefert den letzten Kontakt eines weiteren Kumiki (Null, wenn nie).
func (d *Device) SeenAt(id string) time.Time {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.seen[id]
}

// DeviceStatus für /api/status.
type DeviceStatus struct {
	Connected bool   `json:"connected"`
	LastSeen  string `json:"lastSeen"`
	IP        string `json:"ip"`
}

// Status liefert Verbindungsdaten des Geräts.
func (d *Device) Status() DeviceStatus {
	d.mu.Lock()
	defer d.mu.Unlock()
	s := DeviceStatus{IP: d.lastIP}
	if !d.lastSeen.IsZero() {
		s.LastSeen = d.lastSeen.Format(time.RFC3339)
		s.Connected = time.Since(d.lastSeen) <= ConnectedWindow
	}
	return s
}

func (d *Device) authorized(r *http.Request) bool {
	want := d.Store.Current().Device.Token
	if want == "" {
		return false
	}
	// Nur der Authorization-Header: ein Token in der URL landet leicht in Logs und Verläufen.
	got := ""
	if h := r.Header.Get("Authorization"); len(h) > 7 && strings.EqualFold(h[:7], "Bearer ") {
		got = strings.TrimSpace(h[7:])
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

func writeModel(w http.ResponseWriter, b []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(b)
}

func jsonErr(w http.ResponseWriter, code int, body string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_, _ = w.Write([]byte(body))
}

// Seen markiert das Gerät als aktiv (z. B. nach einem Relais-Tastendruck).
func (d *Device) Seen() {
	d.mu.Lock()
	d.lastSeen = time.Now()
	d.mu.Unlock()
}

// ServeHTTP implementiert GET /api/deck/model (PROTOCOL.md §3) und ab Firmware 0.24
// POST /api/deck/press (kumiki.local_post, PROTOCOL.md §2a).
func (d *Device) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimSuffix(r.URL.Path, "/")
	switch {
	case path == remote.PathRun || path == remote.PathPing || path == remote.PathLink || path == remote.PathUnlink:
		d.remoteCall(w, r, path)
		return
	case path == remote.PathHello || path == remote.PathPair:
		if r.Method != http.MethodPost {
			jsonErr(w, http.StatusMethodNotAllowed, `{"err":"method"}`)
			return
		}
		if path == remote.PathHello {
			d.hello(w)
		} else {
			d.pair(w, r)
		}
		return
	case strings.HasPrefix(path, remote.PathUI+"/"):
		d.linked(w, r)
		return
	}
	isPress := path == "/api/deck/press"
	if isPress && r.Method != http.MethodPost || !isPress && r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", map[bool]string{true: "POST", false: "GET"}[isPress])
		jsonErr(w, http.StatusMethodNotAllowed, `{"err":"method"}`)
		return
	}
	if !d.authorized(r) {
		d.mu.Lock()
		logIt := time.Since(d.lastFail) > time.Minute // nicht fluten
		d.lastFail = time.Now()
		d.mu.Unlock()
		if logIt {
			d.Log.Errorf("Gerät: falsches Token von %s", clientIP(r))
		}
		jsonErr(w, http.StatusUnauthorized, `{"err":"token"}`)
		return
	}
	ip := clientIP(r)
	dev := d.Store.Current().KumikiByIP(ip) // weiterer Kumiki? (sonst Haupt-Kumiki)
	d.mu.Lock()
	if dev == "" {
		d.lastSeen, d.lastIP = time.Now(), ip
	} else {
		if d.seen == nil {
			d.seen = map[string]time.Time{}
		}
		d.seen[dev] = time.Now()
	}
	d.mu.Unlock()

	if isPress {
		d.press(w, r, dev)
		return
	}
	if path != "/api/deck/model" {
		jsonErr(w, http.StatusNotFound, `{"err":"path"}`)
		return
	}
	writeModel(w, d.Engine.ModelFor(dev))
}

func clientIP(r *http.Request) string {
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return h
}

// NewDeviceServer erzeugt den HTTPS-Server (alle Interfaces, Port aus Konfig).
func NewDeviceServer(d *Device, cert tls.Certificate, port int) *http.Server {
	return &http.Server{
		Addr:    net.JoinHostPort("", strconv.Itoa(port)),
		Handler: d,
		TLSConfig: &tls.Config{
			MinVersion:   tls.VersionTLS12,
			Certificates: []tls.Certificate{cert},
		},
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      20 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
		ErrorLog:          nil,
	}
}

// PressWait: so lange wartet die Antwort auf das Ergebnis der Aktion, damit sie den
// neuen Zustand enthält (die Firmware erlaubt 512 Bytes Antwort).
var PressWait = 1500 * time.Millisecond

// press nimmt einen Tastendruck per kumiki.local_post an und antwortet mit dem
// aktuellen Zustand im Format der Sender-Ereignisse ({"k":"st",...} oder {"k":"rl",...}).
func (d *Device) press(w http.ResponseWriter, r *http.Request, dev string) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1024))
	if err != nil || len(body) > 256 {
		jsonErr(w, http.StatusRequestEntityTooLarge, `{"err":"body"}`)
		return
	}
	p, err := relay.Parse(strings.TrimSpace(string(body)))
	if err != nil {
		jsonErr(w, http.StatusBadRequest, `{"err":"format"}`)
		return
	}
	// Ein Tastendruck per local_post zeigt: das Widget braucht das Internet-Relais nicht mehr.
	if cur := d.Store.Current(); cur.Relay.Enabled && !cur.Relay.Keep {
		if _, err := d.Store.Update(func(c *config.Config) error { c.Relay.Enabled = false; return nil }); err == nil {
			d.Log.Infof("Tastendrücke kommen direkt (local_post) – altes Relais (ntfy.sh) ausgeschaltet")
		}
	}
	done := d.Engine.HandlePressFrom(dev, p)
	if done != nil {
		t := time.NewTimer(PressWait)
		select {
		case <-done:
		case <-t.C:
		case <-r.Context().Done():
		}
		t.Stop()
	}
	kind := sender.KindState
	if p.Seq != d.Engine.Seq() {
		kind = sender.KindReload
	}
	out := d.Engine.SenderValueFor(dev, kind)
	if len(out) > 512 {
		out = d.Engine.SenderValueFor(dev, sender.KindReload)
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(out))
}

// remoteCall nimmt Aktionen eines anderen Kumiki-Deck-PCs an (nur wenn freigegeben).
func (d *Device) remoteCall(w http.ResponseWriter, r *http.Request, path string) {
	if r.Method != http.MethodPost {
		jsonErr(w, http.StatusMethodNotAllowed, `{"err":"method"}`)
		return
	}
	cfg := d.Store.Current()
	if !cfg.Remote.Enabled || !remote.Authorized(r, cfg.Remote.Token) {
		d.mu.Lock()
		logIt := time.Since(d.lastFail) > time.Minute
		d.lastFail = time.Now()
		d.mu.Unlock()
		if logIt {
			d.Log.Errorf("Anderer PC: Zugriff von %s abgelehnt (nicht freigegeben oder falsches Token)", clientIP(r))
		}
		jsonErr(w, http.StatusUnauthorized, `{"err":"token"}`)
		return
	}
	if path == remote.PathLink || path == remote.PathUnlink {
		d.link(w, r, path)
		return
	}
	if path == remote.PathPing {
		name, _ := os.Hostname()
		writeJSONDev(w, map[string]string{"name": name})
		return
	}
	var a config.Action
	if err := json.NewDecoder(io.LimitReader(r.Body, 16<<10)).Decode(&a); err != nil {
		jsonErr(w, http.StatusBadRequest, `{"err":"Ungültige Aktion"}`)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	if err := d.Engine.RunRemote(ctx, a); err != nil {
		b, _ := json.Marshal(map[string]string{"err": err.Error()})
		jsonErr(w, http.StatusUnprocessableEntity, string(b))
		return
	}
	writeJSONDev(w, map[string]bool{"ok": true})
}

func writeJSONDev(w http.ResponseWriter, v any) {
	b, _ := json.Marshal(v)
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(b)
}
