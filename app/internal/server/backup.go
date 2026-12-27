// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package server

import (
	"encoding/json"
	"fmt"
	"github.com/extruma/kumiki-deck/internal/config"
	"io"
	"net/http"
	"regexp"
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
	cfg, _ := json.MarshalIndent(u.Store.Current().ForReport(), "", "  ")
	fmt.Fprintf(&b, "\nKonfiguration (ohne Passwörter, Tokens, Schlüssel, getippte Texte, Befehle und Kopfzeilen):\n%s\n", cfg)
	name := "kumikideck-fehlerbericht-" + u.Version + "-" + now.Format("20060102-1504") + ".txt"
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	_, _ = io.WriteString(w, redact(b.String(), u.reportSecrets()))
}

// reportSecrets: alle Geheimnisse, die im Bericht keinesfalls stehen dürfen.
func (u *UI) reportSecrets() []string {
	c := u.Store.Current()
	out := []string{u.Session, c.Device.Token, c.Device.KumikiPass, c.Integrations.OBS.Password, c.Integrations.HomeAssistant.Token,
		c.Integrations.Twitch.Secret, c.Integrations.YouTube.APIKey, c.Relay.Token, c.Relay.Topic, c.Sender.Secret, c.Remote.Token, c.UI.PassHash}
	for _, k := range c.Kumikis {
		out = append(out, k.Pass, k.Sender.Secret)
	}
	for _, p := range c.PCs {
		out = append(out, p.Token)
	}
	for _, p := range c.Profiles { // Kopfzeilen-Werte von HTTP-Aktionen
		for _, g := range p.Pages {
			for _, b := range g.Buttons {
				for _, a := range append(append([]config.Action{}, b.Tap...), b.TapAlt...) {
					for _, v := range a.Headers {
						out = append(out, v)
					}
				}
			}
		}
	}
	return out
}

var bearerRe = regexp.MustCompile(`(?i)(bearer\s+)[^\s"',;&]{4,}`)
var redactRe = regexp.MustCompile(`(?i)(authorization[:=]\s*(?:bearer\s+|basic\s+)?|(?:token|passwor[dt]|secret|apikey|api_key|access_token)["']?\s*[:=]\s*["']?)[^\s"',;&]{4,}`)

// redact entfernt bekannte Geheimnisse (ab 4 Zeichen) und typische Token-Muster aus dem Text.
func redact(s string, secrets []string) string {
	for _, x := range secrets {
		if len(x) >= 4 && x != config.Mask {
			s = strings.ReplaceAll(s, x, "••••")
		}
	}
	s = bearerRe.ReplaceAllString(s, "${1}••••")
	return redactRe.ReplaceAllString(s, "${1}••••")
}

func orDash(s string) string {
	if s == "" {
		return "–"
	}
	return s
}
