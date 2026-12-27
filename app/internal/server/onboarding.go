// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/extruma/kumiki-deck/internal/config"
	"github.com/extruma/kumiki-deck/internal/platform"
)

// welcome: POST /api/welcome {samples} → Willkommen erledigt; ohne Beispiele eine leere Seite.
func (u *UI) welcome(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Samples bool `json:"samples"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 1024)).Decode(&in)
	c, err := u.Store.Update(func(c *config.Config) error {
		if !c.General.Welcome {
			return nil // schon erledigt
		}
		c.General.Welcome = false
		if !in.Samples && len(c.Profiles) > 0 {
			p := c.Profiles[0]
			pg := p.Pages[0]
			pg.Name, pg.Buttons = "Start", []config.Button{}
			p.Pages, p.Match = []config.Page{pg}, []string{}
			c.Profiles, c.ActiveProfile = []config.Profile{p}, p.ID
		}
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	u.Engine.Reload()
	writeJSON(w, 200, c.Masked())
}

// ResetStep ist ein Schritt beim Zurücksetzen.
type ResetStep struct {
	Name string `json:"name"`
	OK   bool   `json:"ok"`
	Msg  string `json:"msg,omitempty"`
}

// reset: POST /api/reset {device} → alles auf den ersten Start zurücksetzen. Vorher Sicherung;
// mit device=true wird Kumiki Deck auch von allen gekoppelten Kumikis entfernt
// (Widget, Einstellungen, Freigaben, Sender).
func (u *UI) reset(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Device bool `json:"device"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 1024)).Decode(&in)
	cur := u.Store.Current()
	var steps []ResetStep
	if name, err := u.Store.Backup("vor-zuruecksetzen"); err != nil {
		writeErr(w, http.StatusInternalServerError, "Sicherung fehlgeschlagen – nichts zurückgesetzt: "+err.Error())
		return
	} else {
		steps = append(steps, ResetStep{Name: "Sicherung angelegt (" + name + ")", OK: true})
	}
	if in.Device {
		ips := map[string]string{}
		if ip := kumikiIP(cur); ip != "" {
			ips[ip] = "Kumiki " + ip
		}
		for _, k := range cur.Kumikis {
			ips[k.IP] = k.Name + " (" + k.IP + ")"
		}
		if len(ips) == 0 {
			steps = append(steps, ResetStep{Name: "Kumiki", OK: true, Msg: "kein Kumiki eingetragen"})
		}
		for ip, label := range ips {
			ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
			c, err := u.kumiki(ip)
			if err == nil {
				if c.Password != "" {
					err = c.Unlock(ctx, c.Password)
				}
				if err == nil {
					err = c.Reset(ctx)
				}
			}
			cancel()
			st := ResetStep{Name: "Widget von " + label + " entfernt", OK: err == nil}
			if err != nil {
				st.Msg = err.Error() + " – am Kumiki unter Widgets „Kumiki Deck“ von Hand entfernen"
			}
			steps = append(steps, st)
		}
	}
	platform.StopBackground("")
	fresh, err := config.Fresh(cur)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if _, err := u.Store.Update(func(c *config.Config) error { *c = *fresh; return nil }); err != nil {
		writeErr(w, http.StatusInternalServerError, "Zurücksetzen fehlgeschlagen: "+err.Error())
		return
	}
	if u.AssetsDir != "" {
		_ = os.RemoveAll(u.AssetsDir)
	}
	if u.Platform != nil && u.ExePath != "" {
		if _, err := ApplyAutostart(u.Platform, u.Store, u.ExePath, fresh.General.Autostart); err != nil {
			steps = append(steps, ResetStep{Name: "Autostart", OK: false, Msg: err.Error()})
		}
	}
	steps = append(steps, ResetStep{Name: "Einstellungen der App zurückgesetzt", OK: true})
	u.Engine.Reload()
	u.Log.Infof("Kumiki Deck wurde zurückgesetzt (Gerät: %v)", in.Device)
	writeJSON(w, 200, map[string]any{"steps": steps})
}
