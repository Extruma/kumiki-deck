// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package server

import (
	"context"
	"encoding/json"
	"io"
	"strings"

	"github.com/extruma/kumiki-deck/internal/config"
	"net/http"
	"time"

	"github.com/extruma/kumiki-deck/internal/widgetup"
)

// widgetInfo: GET /api/widget → mitgelieferte und installierte Widget-Version.
func (u *UI) widgetInfo(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{"bundled": widgetup.BundledVersion(), "installed": "", "enabled": false, "reachable": false}
	ip := kumikiIP(u.Store.Current())
	if ip == "" {
		out["msg"] = "Kumiki-Adresse fehlt: unter „Kumiki koppeln“, Schritt 1 eintragen."
		writeJSON(w, 200, out)
		return
	}
	c, err := u.kumiki(ip)
	if err != nil {
		out["msg"] = err.Error()
		writeJSON(w, 200, out)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	v, en, err := c.Installed(ctx)
	if err != nil {
		out["msg"] = err.Error()
	} else {
		out["reachable"], out["installed"], out["enabled"] = true, v, en
	}
	writeJSON(w, 200, out)
}

// widgetUpdate: POST /api/widget/update → mitgelieferte ZIP installieren und
// Einstellungen + Freigabe wiederherstellen.
func (u *UI) widgetUpdate(w http.ResponseWriter, r *http.Request) {
	var in struct {
		IP string `json:"ip"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&in)
	if ip := strings.TrimSpace(in.IP); ip != "" && ip != u.Store.Current().Device.Kumiki {
		if _, err := widgetup.NewClient(ip); err == nil {
			_, _ = u.Store.Update(func(c *config.Config) error { c.Device.Kumiki = ip; return nil })
		}
	}
	cfg := u.Store.Current()
	c, err := u.kumiki(kumikiIP(cfg))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "Kumiki-Adresse fehlt oder ist ungültig: unter „Kumiki koppeln“, Schritt 1 eintragen.")
		return
	}
	snd := cfg.General.ClickSound
	p := widgetup.Params{
		DeviceIP:    kumikiIP(cfg),
		Port:        cfg.Device.Port,
		Fingerprint: u.Fingerprint,
		DeviceToken: cfg.Device.Token,
		Sound:       &snd,
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	rep := c.Update(ctx, nil, p)
	// Widget ab 0.3.0 nutzt local_post: das alte Internet-Relais wird nicht mehr gebraucht.
	if rep.OK && cfg.Relay.Enabled {
		if _, err := u.Store.Update(func(c *config.Config) error { c.Relay.Enabled = false; return nil }); err == nil {
			rep.Steps = append(rep.Steps, widgetup.Step{Name: "Altes Relais (ntfy.sh) ausschalten", OK: true})
		}
	}
	if u.Log != nil {
		u.Log.Infof("Widget-Update %s → %s ok=%v schritte=%v offen=%v", rep.From, rep.To, rep.OK, rep.Steps, rep.Manual)
		u.Log.Infof("Widget-Einstellungen vorher: %s", trunc(rep.RawBefore))
		u.Log.Infof("Widget-Einstellungen nach Installation: %s", trunc(rep.RawAfter))
		u.Log.Infof("Widget-Einstellungen geprüft: %s", trunc(rep.RawVerified))
	}
	// Sender kurz testen: zeigt, ob die Kopplung das Update überstanden hat.
	if u.Sender != nil {
		time.Sleep(1500 * time.Millisecond)
		tctx, tcancel := context.WithTimeout(r.Context(), 15*time.Second)
		_, terr := u.Sender.Test(tctx)
		tcancel()
		if terr != nil {
			rep.Steps = append(rep.Steps, widgetup.Step{Name: "Sender testen", OK: false, Msg: terr.Error()})
			rep.Manual = append(rep.Manual, "Falls der Sender-Test weiter fehlschlägt: in den Widget-Einstellungen am Kumiki den Sender neu koppeln.")
			rep.OK = false
		} else {
			rep.Steps = append(rep.Steps, widgetup.Step{Name: "Sender testen", OK: true})
		}
	}
	writeJSON(w, 200, rep)
}

// trunc kürzt Rohdaten fürs Log (GET liefert laut SDK keine Geheimnisse; der Logger maskiert bekannte Tokens zusätzlich).
func trunc(s string) string {
	if len(s) > 4000 {
		return s[:4000] + "…"
	}
	return s
}

// kumikiIP: eingetragene Kumiki-Adresse, sonst die aus der Senderdatei.
func kumikiIP(c *config.Config) string {
	if c.Device.Kumiki != "" {
		return c.Device.Kumiki
	}
	return c.Sender.Device
}

// widgetGrant: POST /api/widget/grant {"ip":"…"} → Freigaben „model“ und „press“ am
// Kumiki automatisch eintragen (kein Kopieren von Adresse, Fingerabdruck und Token).
func (u *UI) widgetGrant(w http.ResponseWriter, r *http.Request) {
	var in struct {
		IP string `json:"ip"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&in)
	cfg := u.Store.Current()
	ip := strings.TrimSpace(in.IP)
	if ip == "" {
		ip = kumikiIP(cfg)
	}
	c, err := u.kumiki(ip)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "Bitte die IP-Adresse des Kumiki eintragen (z. B. 172.16.1.158).")
		return
	}
	if ip != cfg.Device.Kumiki {
		if _, err := u.Store.Update(func(c *config.Config) error { c.Device.Kumiki = ip; return nil }); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	cfg = u.Store.Current()
	snd := cfg.General.ClickSound
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	rep := c.Configure(ctx, widgetup.Params{DeviceIP: ip, Port: cfg.Device.Port, Fingerprint: u.Fingerprint, DeviceToken: cfg.Device.Token, Sound: &snd})
	if u.Log != nil {
		u.Log.Infof("Freigaben eintragen ok=%v schritte=%v offen=%v", rep.OK, rep.Steps, rep.Manual)
		u.Log.Infof("Widget-Einstellungen vorher: %s", trunc(rep.RawBefore))
		u.Log.Infof("Widget-Einstellungen geprüft: %s", trunc(rep.RawVerified))
	}
	writeJSON(w, 200, rep)
}

// kumiki baut den Client zur Geräteseite; mit hinterlegtem Passwort entsperrt er bei Bedarf selbst.
func (u *UI) kumiki(ip string) (*widgetup.Client, error) {
	c, err := widgetup.NewClient(ip)
	if err != nil {
		return nil, err
	}
	cfg := u.Store.Current()
	c.Password = cfg.Device.KumikiPass
	if id := cfg.KumikiByIP(ip); id != "" { // weiterer Kumiki: eigenes Passwort
		c.Password = cfg.Kumiki(id).Pass
	}
	return c, nil
}
