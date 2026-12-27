// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package server

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/extruma/kumiki-deck/internal/platform"
)

var fwState struct {
	sync.Mutex
	state string // "", "ok", "blocked", "unknown"
}

func (u *UI) firewallState() string {
	fwState.Lock()
	defer fwState.Unlock()
	return fwState.state
}

// CheckFirewall prüft die Windows-Firewall-Regeln für Kumiki Deck.
func (u *UI) CheckFirewall() string {
	fw, ok := u.Platform.(platform.Firewall)
	if !ok {
		return ""
	}
	st, err := fw.FirewallState(u.ExePath, u.Store.Current().Device.Port)
	if err != nil && u.Log != nil {
		u.Log.Errorf("Firewall: %v", err)
	}
	fwState.Lock()
	changed := fwState.state != st
	fwState.state = st
	fwState.Unlock()
	if changed && st == "blocked" && u.Log != nil {
		u.Log.Errorf("Die Windows-Firewall blockiert Kumiki Deck – der Kumiki kann den PC nicht erreichen. Einstellungen → Kumiki koppeln → „Firewall-Freigabe einrichten“.")
	}
	return st
}

// RunFirewallCheck prüft kurz nach dem Start und danach alle 30 Minuten.
func (u *UI) RunFirewallCheck(ctx context.Context) {
	t := time.NewTimer(5 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			u.CheckFirewall()
			t.Reset(30 * time.Minute)
		}
	}
}

var fwMu sync.Mutex

// firewallFix: POST /api/firewall/fix → Sperrregeln entfernen, Freigabe anlegen (UAC-Abfrage).
func (u *UI) firewallFix(w http.ResponseWriter, r *http.Request) {
	fw, ok := u.Platform.(platform.Firewall)
	if !ok {
		writeErr(w, http.StatusNotImplemented, "Nur unter Windows möglich.")
		return
	}
	if !fwMu.TryLock() {
		writeErr(w, http.StatusConflict, "Die Freigabe wird gerade eingerichtet.")
		return
	}
	defer fwMu.Unlock()
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(4 * time.Minute))
	if err := fw.FixFirewall(u.Store.Current().Device.Port); err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	u.Log.Infof("Firewall-Freigabe für Kumiki Deck eingerichtet")
	writeJSON(w, 200, map[string]string{"firewall": u.CheckFirewall()})
}

// firewallCheck: POST /api/firewall/check → jetzt prüfen.
func (u *UI) firewallCheck(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]string{"firewall": u.CheckFirewall()})
}
