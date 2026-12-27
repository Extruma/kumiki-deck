// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package server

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
	"time"

	"github.com/extruma/kumiki-deck/internal/config"
	"github.com/extruma/kumiki-deck/internal/remote"
)

// remoteInfo: GET /api/remote → {enabled, code} (Kopplungscode, nur wenn freigegeben).
func (u *UI) remoteInfo(w http.ResponseWriter, r *http.Request) {
	cfg := u.Store.Current()
	out := map[string]any{"enabled": cfg.Remote.Enabled, "pairing": u.pinState(), "link": u.linkInfo()}
	if cfg.Remote.Enabled && cfg.Remote.Token != "" {
		name, _ := os.Hostname()
		hosts := LocalIPv4()
		if name != "" {
			hosts = append(hosts, name)
		}
		out["code"] = remote.Code{Name: name, Hosts: hosts, Port: cfg.Device.Port, Token: cfg.Remote.Token, Fingerprint: u.Fingerprint}.Encode()
	}
	writeJSON(w, 200, out)
}

// remoteSet: POST /api/remote {enabled, renew} → Freigabe ein/aus, neues Token.
func (u *UI) remoteSet(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Enabled bool `json:"enabled"`
		Renew   bool `json:"renew"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 1024)).Decode(&in)
	_, err := u.Store.Update(func(c *config.Config) error {
		c.Remote.Enabled = in.Enabled
		if in.Enabled && (c.Remote.Token == "" || in.Renew) {
			b := make([]byte, 24)
			if _, err := rand.Read(b); err != nil {
				return errors.New("Zufallszahl fehlgeschlagen")
			}
			c.Remote.Token = hex.EncodeToString(b)
		}
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	u.remoteInfo(w, r)
}

// pcAdd: POST /api/pcs {code} → weiteren PC koppeln (nach erfolgreichem Test).
func (u *UI) pcAdd(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Code string `json:"code"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&in)
	code, err := remote.Decode(in.Code)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if m := u.Store.Current().Remote.Main; m != nil {
		writeErr(w, http.StatusConflict, "Dieser PC ist selbst mit „"+m.Name+"“ gekoppelt – PCs koppelst du am Haupt-PC.")
		return
	}
	if code.Fingerprint == u.Fingerprint {
		writeErr(w, http.StatusBadRequest, "Das ist der Code dieses PCs – bitte den Code vom anderen PC einfügen.")
		return
	}
	pc := config.PC{Name: strings.TrimSpace(code.Name), Hosts: code.Hosts, Port: code.Port, Token: code.Token, Fingerprint: code.Fingerprint}
	if pc.Name == "" {
		pc.Name = code.Hosts[0]
	}
	if r := []rune(pc.Name); len(r) > 30 {
		pc.Name = string(r[:30])
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	if _, err := u.PCClient.Ping(ctx, pc); err != nil {
		writeErr(w, http.StatusBadGateway, "Verbindung zu „"+pc.Name+"“ fehlgeschlagen: "+err.Error()+". Läuft Kumiki Deck dort, und lässt die Windows-Firewall den Zugriff zu?")
		return
	}
	c, err := u.Store.Update(func(c *config.Config) error {
		for i := range c.PCs { // gleicher PC (Zertifikat) → aktualisieren
			if c.PCs[i].Fingerprint == pc.Fingerprint {
				pc.ID = c.PCs[i].ID
				c.PCs[i] = pc
				return nil
			}
		}
		if len(c.PCs) >= 8 {
			return errors.New("Höchstens 8 weitere PCs.")
		}
		ids := map[string]bool{}
		for _, p := range c.PCs {
			ids[p.ID] = true
		}
		for n := 1; ; n++ {
			if id := "pc" + strconv.Itoa(n); !ids[id] {
				pc.ID = id
				break
			}
		}
		c.PCs = append(c.PCs, pc)
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if added := pcByFingerprint(c, pc.Fingerprint); added != nil && added.Link == "" {
		go func(p config.PC) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			u.linkOld(ctx, p)
		}(*added)
	}
	writeJSON(w, 200, c.Masked())
}

// pcRemove: POST /api/pcs/remove {id}.
func (u *UI) pcRemove(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 1024)).Decode(&in)
	gone := u.Store.Current().PC(in.ID)
	c, err := u.Store.Update(func(c *config.Config) error {
		used, profs := 0, []string{}
		for _, p := range c.Profiles {
			if p.PC == in.ID {
				profs = append(profs, "„"+p.Name+"“")
			}
			for _, g := range p.Pages {
				for _, b := range g.Buttons {
					for _, a := range append(append([]config.Action{}, b.Tap...), b.TapAlt...) {
						if a.UsesPC(in.ID) {
							used++
						}
					}
				}
			}
		}
		if len(profs) > 0 {
			return errors.New("Dieser PC ist Standard-PC von Profil " + strings.Join(profs, ", ") + " – dort zuerst einen anderen Standard-PC wählen und speichern.")
		}
		if used > 0 {
			return errors.New("Dieser PC wird noch von " + strconv.Itoa(used) + " Aktion(en) genutzt – dort zuerst „Ausführen auf“ ändern und speichern.")
		}
		for i, p := range c.PCs {
			if p.ID == in.ID {
				c.PCs = append(c.PCs[:i], c.PCs[i+1:]...)
				return nil
			}
		}
		return errors.New("Diesen PC gibt es nicht.")
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if gone != nil && gone.Link != "" { // dort wieder eigene Decks
		go func(p config.PC) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			_ = u.PCClient.Unlink(ctx, p)
		}(*gone)
	}
	writeJSON(w, 200, c.Masked())
}

// pcTest: POST /api/pcs/test {id} → Verbindung prüfen.
func (u *UI) pcTest(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 1024)).Decode(&in)
	pc := u.Store.Current().PC(in.ID)
	if pc == nil {
		writeErr(w, http.StatusBadRequest, "Diesen PC gibt es nicht.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	if _, err := u.PCClient.Ping(ctx, *pc); err != nil {
		writeErr(w, http.StatusBadGateway, pc.Name+": "+err.Error())
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}
