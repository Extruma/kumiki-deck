// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/extruma/kumiki-deck/internal/config"
	"github.com/extruma/kumiki-deck/internal/sender"
	"github.com/extruma/kumiki-deck/internal/widgetup"
)

// MaxKumikis begrenzt die weiteren Kumikis an einem PC.
const MaxKumikis = 8

// KumikiStatus ist der Zustand eines weiteren Kumiki für die UI.
type KumikiStatus struct {
	ID        string `json:"id"`
	Connected bool   `json:"connected"`
	LastSeen  string `json:"lastSeen"`
	Sender    bool   `json:"sender"` // Sender gekoppelt
}

func (u *UI) kumikiStatus() []KumikiStatus {
	out := []KumikiStatus{}
	for _, k := range u.Store.Current().Kumikis {
		st := KumikiStatus{ID: k.ID, Sender: !k.Sender.Empty()}
		if u.Device != nil {
			if t := u.Device.SeenAt(k.ID); !t.IsZero() {
				st.LastSeen, st.Connected = t.Format(time.RFC3339), time.Since(t) <= ConnectedWindow
			}
		}
		out = append(out, st)
	}
	return out
}

// kumikiSave: POST /api/kumikis {id?, name, ip, profile, pass?} → weiteren Kumiki anlegen/ändern.
func (u *UI) kumikiSave(w http.ResponseWriter, r *http.Request) {
	var in config.Kumiki
	if err := json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "Ungültige Anfrage")
		return
	}
	in.Name, in.IP = strings.TrimSpace(in.Name), strings.TrimSpace(in.IP)
	if _, err := widgetup.NewClient(in.IP); err != nil {
		writeErr(w, http.StatusBadRequest, "Bitte eine gültige IP-Adresse im Heimnetz eintragen (z. B. 192.168.178.43).")
		return
	}
	if in.Name == "" {
		in.Name = "Kumiki " + in.IP
	}
	if r := []rune(in.Name); len(r) > 30 {
		in.Name = string(r[:30])
	}
	c, err := u.Store.Update(func(c *config.Config) error {
		if in.IP == c.Device.Kumiki {
			return errors.New("Diese IP gehört zum Haupt-Kumiki.")
		}
		for _, k := range c.Kumikis {
			if k.IP == in.IP && k.ID != in.ID {
				return errors.New("Diese IP ist schon bei „" + k.Name + "“ eingetragen.")
			}
		}
		if in.Profile != "" && c.Profile(in.Profile) == nil {
			return errors.New("Das gewählte Profil gibt es nicht.")
		}
		if k := c.Kumiki(in.ID); k != nil {
			if k.IP != in.IP {
				k.Sender = sender.Credential{} // anderes Gerät → neu koppeln
			}
			k.Name, k.IP, k.Profile = in.Name, in.IP, in.Profile
			if in.Pass != "" && in.Pass != config.Mask {
				k.Pass = in.Pass
			}
			return nil
		}
		if len(c.Kumikis) >= MaxKumikis {
			return errors.New("Höchstens 8 weitere Kumikis.")
		}
		ids := map[string]bool{}
		for _, k := range c.Kumikis {
			ids[k.ID] = true
		}
		id := ""
		for n := 2; ; n++ {
			if id = "k" + strconv.Itoa(n); !ids[id] {
				break
			}
		}
		k := config.Kumiki{ID: id, Name: in.Name, IP: in.IP, Profile: in.Profile}
		if in.Pass != config.Mask {
			k.Pass = in.Pass
		}
		c.Kumikis = append(c.Kumikis, k)
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	u.Engine.Reload()
	writeJSON(w, 200, c.Masked())
}

// kumikiRemove: POST /api/kumikis/remove {id}.
func (u *UI) kumikiRemove(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&in)
	c, err := u.Store.Update(func(c *config.Config) error {
		for i, k := range c.Kumikis {
			if k.ID == in.ID {
				c.Kumikis = append(c.Kumikis[:i], c.Kumikis[i+1:]...)
				return nil
			}
		}
		return errors.New("Diesen Kumiki gibt es nicht.")
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, 200, c.Masked())
}
