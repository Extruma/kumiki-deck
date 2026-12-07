// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"strings"
	"time"
)

// backups: GET /api/backups → Liste der Sicherungen (neueste zuerst).
func (u *UI) backups(w http.ResponseWriter, r *http.Request) {
	list, err := u.Store.Backups()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Sicherungen nicht lesbar: "+err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"backups": list})
}

// backupNow: POST /api/backups → jetzt sichern.
func (u *UI) backupNow(w http.ResponseWriter, r *http.Request) {
	name, err := u.Store.Backup("manuell")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Sicherung fehlgeschlagen: "+err.Error())
		return
	}
	u.Log.Infof("Konfiguration gesichert: %s", name)
	u.backups(w, r)
}

// backupRestore: POST /api/backups/restore {"name":…} → Sicherung zurückholen (die aktuelle
// Konfiguration wird vorher selbst gesichert; Zugangsdaten bleiben die aktuellen).
func (u *UI) backupRestore(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "Ungültige Anfrage")
		return
	}
	c, err := u.Store.ReadBackup(in.Name)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "Sicherung nicht lesbar: "+err.Error())
		return
	}
	if _, err := u.Store.Backup("vor-wiederherstellung"); err != nil {
		u.Log.Errorf("Sicherung vor Wiederherstellung: %v", err)
	}
	c.KeepSecrets(u.Store.Current())
	u.Log.Infof("Sicherung %s wiederhergestellt", in.Name)
	u.saveAndRespond(w, c)
}

// report: GET /api/report → Fehlerbericht als Textdatei (ohne Geheimnisse).
func (u *UI) report(w http.ResponseWriter, r *http.Request) {
	var b strings.Builder
	now := time.Now()
	fmt.Fprintf(&b, "Kumiki Deck – Fehlerbericht\n===========================\n\n")
	fmt.Fprintf(&b, "Erstellt:      %s\n", now.Format("02.01.2006 15:04:05 MST"))
	fmt.Fprintf(&b, "App-Version:   %s\n", u.Version)
	fmt.Fprintf(&b, "System:        %s/%s\n", runtime.GOOS, runtime.GOARCH)
	ws := u.widgetState()
	fmt.Fprintf(&b, "Widget:        auf dem Kumiki %s, in der App %s (erreichbar: %v)\n", orDash(ws.Installed), ws.Bundled, ws.Reachable)
	if u.Device != nil {
		ds := u.Device.Status()
		fmt.Fprintf(&b, "Kumiki:        verbunden %v, IP %s, letzter Kontakt %s\n", ds.Connected, orDash(ds.IP), orDash(ds.LastSeen))
	}
	if u.OBS != nil {
		st := u.OBS.State()
		fmt.Fprintf(&b, "OBS:           aktiv %v, verbunden %v\n", st.Enabled, st.Connected)
	}
	if u.HA != nil {
		en, ok := u.HA.Status()
		fmt.Fprintf(&b, "Home Assistant: aktiv %v, erreichbar %v\n", en, ok)
	}
	up := u.updateInfo()
	fmt.Fprintf(&b, "Update:        neueste %s, verfügbar %v %s\n", orDash(up.Latest), up.Available, up.Error)
	fmt.Fprintf(&b, "\nWarnungen der Konfiguration:\n")
	for _, wn := range u.Store.Current().Warnings() {
		fmt.Fprintf(&b, "- %s (%s)\n", wn.Msg, wn.Path)
	}
	fmt.Fprintf(&b, "\nProtokoll (neueste zuletzt, Geheimnisse maskiert):\n")
	for _, l := range u.Log.Lines() {
		b.WriteString(l + "\n")
	}
	cfg, _ := json.MarshalIndent(u.Store.Current().WithoutSecrets(), "", "  ")
	fmt.Fprintf(&b, "\nKonfiguration (ohne Passwörter, Tokens und Schlüssel):\n%s\n", cfg)
	name := "kumikideck-fehlerbericht-" + u.Version + "-" + now.Format("20060102-1504") + ".txt"
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	_, _ = io.WriteString(w, b.String())
}

func orDash(s string) string {
	if s == "" {
		return "–"
	}
	return s
}
