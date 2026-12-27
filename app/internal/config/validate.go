// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package config

import (
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strings"

	"github.com/extruma/kumiki-deck/internal/relay"
)

// ValidationError ist ein Validierungsfehler mit deutschem Text und JSON-Pfad.
type ValidationError struct {
	Msg  string `json:"error"`
	Path string `json:"path"`
}

func (e *ValidationError) Error() string {
	if e.Path == "" {
		return e.Msg
	}
	return e.Path + ": " + e.Msg
}

func verr(path, format string, a ...any) error {
	return &ValidationError{Msg: fmt.Sprintf(format, a...), Path: path}
}

// Icons sind die Glyphen-IDs aus PROTOCOL.md §4.
var Icons = []string{"mic", "mic-off", "rec", "live", "play", "pause", "next", "prev",
	"vol-up", "vol-down", "mute", "scene", "cam", "light", "home", "chat", "text", "app",
	"link", "folder", "back", "lock", "power", "timer", "star"}

func isHex(s string) bool {
	if len(s) != 6 {
		return false
	}
	for _, c := range s {
		if !strings.ContainsRune("0123456789abcdefABCDEF", c) {
			return false
		}
	}
	return true
}

func checkColor(path, s string, allowEmpty bool) error {
	if s == "" && allowEmpty {
		return nil
	}
	if !isHex(s) {
		return verr(path, "Farbe %q ist ungültig – erwartet werden 6 Hex-Ziffern ohne #, z. B. 30A46C", s)
	}
	return nil
}

// Validate prüft die Konfiguration. Der erste Fehler wird zurückgegeben.
var kumikiIDRe = regexp.MustCompile(`^k[0-9]{1,2}$`)
var pcIDRe = regexp.MustCompile(`^pc[0-9]{1,2}$`)

func (c *Config) Validate() error {
	if c.Version != 1 { // 0.2 ändert das Format nur additiv (relay, sender) → weiter Version 1
		return verr("version", "Version %d wird nicht unterstützt (erwartet: 1)", c.Version)
	}
	if c.Device.Port < 1 || c.Device.Port > 65535 {
		return verr("device.port", "Port muss zwischen 1 und 65535 liegen")
	}
	if c.UI.Port < 1 || c.UI.Port > 65535 {
		return verr("ui.port", "Port muss zwischen 1 und 65535 liegen")
	}
	if c.UI.Port == c.Device.Port {
		return verr("ui.port", "UI-Port und Geräte-Port dürfen nicht gleich sein")
	}
	if len(c.Device.Token) < 16 {
		return verr("device.token", "Token muss mindestens 16 Zeichen lang sein")
	}
	if len(c.Kumikis) > 8 {
		return verr("kumikis", "Höchstens 8 weitere Kumikis")
	}
	kids, kips := map[string]bool{}, map[string]bool{}
	for i, k := range c.Kumikis {
		f := fmt.Sprintf("kumikis[%d]", i)
		if !kumikiIDRe.MatchString(k.ID) || kids[k.ID] {
			return verr(f+".id", "Ungültige oder doppelte ID %q", k.ID)
		}
		if net.ParseIP(k.IP) == nil || kips[k.IP] || k.IP == c.Device.Kumiki {
			return verr(f+".ip", "Ungültige oder doppelte IP-Adresse %q", k.IP)
		}
		kids[k.ID], kips[k.IP] = true, true
	}
	if len(c.PCs) > 8 {
		return verr("pcs", "Höchstens 8 weitere PCs")
	}
	pcIDs := map[string]bool{}
	for i, p := range c.PCs {
		f := fmt.Sprintf("pcs[%d]", i)
		if !pcIDRe.MatchString(p.ID) || pcIDs[p.ID] {
			return verr(f+".id", "Ungültige oder doppelte ID %q", p.ID)
		}
		if len(p.Hosts) == 0 || p.Port < 1 || p.Port > 65535 || len(p.Fingerprint) != 95 {
			return verr(f, "PC %q ist unvollständig – bitte neu koppeln", p.Name)
		}
		pcIDs[p.ID] = true
	}
	pcOK := func(id string) bool { return id == LocalPC || pcIDs[id] }
	for pi := range c.Profiles {
		if pc := c.Profiles[pi].PC; pc != "" && !pcIDs[pc] {
			return verr(fmt.Sprintf("profiles[%d].pc", pi), "Profil „%s“ nutzt als Standard einen PC, den es nicht mehr gibt – bitte einen anderen wählen", c.Profiles[pi].Name)
		}
		for gi := range c.Profiles[pi].Pages {
			for bi, b := range c.Profiles[pi].Pages[gi].Buttons {
				for _, l := range [][]Action{b.Tap, b.TapAlt} {
					for _, a := range l {
						bad := a.PC != "" && !pcOK(a.PC)
						for _, id := range a.PCs {
							bad = bad || !pcOK(id)
						}
						if bad {
							return verr(fmt.Sprintf("profiles[%d].pages[%d].buttons[%d]", pi, gi, bi), "Taste nutzt einen PC, den es nicht mehr gibt – bitte unter „Aktionen“ einen PC wählen")
						}
					}
				}
			}
		}
	}
	if strings.ContainsAny(c.Device.Token, " \t\r\n&?#") {
		return verr("device.token", "Token enthält unzulässige Zeichen")
	}
	if err := checkColor("theme.bg", c.Theme.BG, false); err != nil {
		return err
	}
	if err := checkColor("theme.fg", c.Theme.FG, false); err != nil {
		return err
	}
	if err := checkColor("theme.accent", c.Theme.Accent, false); err != nil {
		return err
	}
	if o := c.Integrations.OBS; o.Enabled {
		u, err := url.Parse(o.URL)
		if err != nil || (u.Scheme != "ws" && u.Scheme != "wss") || u.Host == "" {
			return verr("integrations.obs.url", "OBS-Adresse muss mit ws:// oder wss:// beginnen, z. B. ws://127.0.0.1:4455")
		}
	}
	if h := c.Integrations.HomeAssistant; h.Enabled {
		u, err := url.Parse(h.URL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return verr("integrations.homeassistant.url", "Home-Assistant-Adresse muss mit http:// oder https:// beginnen")
		}
	}
	if err := c.validateRelaySender(); err != nil {
		return err
	}
	if len(c.Profiles) == 0 {
		return verr("profiles", "Es muss mindestens ein Profil geben")
	}
	profIDs := map[string]bool{}
	for i := range c.Profiles {
		if c.Profiles[i].ID == "" {
			return verr(fmt.Sprintf("profiles[%d].id", i), "Profil braucht eine ID")
		}
		if profIDs[c.Profiles[i].ID] {
			return verr(fmt.Sprintf("profiles[%d].id", i), "Profil-ID %q ist doppelt", c.Profiles[i].ID)
		}
		profIDs[c.Profiles[i].ID] = true
	}
	if !profIDs[c.ActiveProfile] {
		return verr("activeProfile", "Aktives Profil %q gibt es nicht", c.ActiveProfile)
	}
	for i := range c.Profiles {
		if err := c.validateProfile(fmt.Sprintf("profiles[%d]", i), &c.Profiles[i], profIDs); err != nil {
			return err
		}
	}
	return nil
}

func (c *Config) validateProfile(path string, p *Profile, profIDs map[string]bool) error {
	if strings.TrimSpace(p.Name) == "" {
		return verr(path+".name", "Profil braucht einen Namen")
	}
	if len(p.Pages) == 0 {
		return verr(path+".pages", "Profil %q braucht mindestens eine Seite", p.Name)
	}
	pageIDs := map[string]bool{}
	for j, pg := range p.Pages {
		pp := fmt.Sprintf("%s.pages[%d]", path, j)
		if pg.ID == "" {
			return verr(pp+".id", "Seite braucht eine ID")
		}
		if pageIDs[pg.ID] {
			return verr(pp+".id", "Seiten-ID %q ist doppelt", pg.ID)
		}
		pageIDs[pg.ID] = true
	}
	for j := range p.Pages {
		if err := validatePage(fmt.Sprintf("%s.pages[%d]", path, j), &p.Pages[j], pageIDs, profIDs, c.General.Portrait); err != nil {
			return err
		}
	}
	return nil
}

func validatePage(path string, pg *Page, pageIDs, profIDs map[string]bool, portrait bool) error {
	if strings.TrimSpace(pg.Name) == "" {
		return verr(path+".name", "Seite braucht einen Namen")
	}
	maxR, maxC := 3, 5 // quer
	if portrait {
		maxR, maxC = 5, 3 // hochkant
	}
	if pg.Rows < 1 || pg.Rows > maxR {
		return verr(path+".rows", "Zeilen müssen zwischen 1 und %d liegen", maxR)
	}
	if pg.Cols < 1 || pg.Cols > maxC {
		return verr(path+".cols", "Spalten müssen zwischen 1 und %d liegen", maxC)
	}
	occ := make([]string, pg.Rows*pg.Cols)
	ids := map[string]bool{}
	for k := range pg.Buttons {
		b := &pg.Buttons[k]
		bp := fmt.Sprintf("%s.buttons[%d]", path, k)
		if b.ID == "" {
			return verr(bp+".id", "Taste braucht eine ID")
		}
		if ids[b.ID] {
			return verr(bp+".id", "Tasten-ID %q ist doppelt", b.ID)
		}
		ids[b.ID] = true
		if b.RowSpan < 1 || b.ColSpan < 1 {
			return verr(bp, "Spannweite muss mindestens 1 sein")
		}
		if b.Row < 0 || b.Col < 0 || b.Row+b.RowSpan > pg.Rows || b.Col+b.ColSpan > pg.Cols {
			return verr(bp, "Taste „%s“ ragt über das Raster (%d×%d) hinaus", b.Style.Label, pg.Rows, pg.Cols)
		}
		for r := b.Row; r < b.Row+b.RowSpan; r++ {
			for cc := b.Col; cc < b.Col+b.ColSpan; cc++ {
				if o := occ[r*pg.Cols+cc]; o != "" {
					return verr(bp, "Taste „%s“ überlappt mit Taste %q (Zeile %d, Spalte %d)", b.Style.Label, o, r+1, cc+1)
				}
				occ[r*pg.Cols+cc] = b.ID
			}
		}
		if err := validateButton(bp, b, pageIDs, profIDs); err != nil {
			return err
		}
	}
	return nil
}

func validateButton(bp string, b *Button, pageIDs, profIDs map[string]bool) error {
	if err := checkColor(bp+".style.bg", b.Style.BG, true); err != nil {
		return err
	}
	if err := checkColor(bp+".style.fg", b.Style.FG, true); err != nil {
		return err
	}
	if err := checkColor(bp+".style.border", b.Style.Border, true); err != nil {
		return err
	}
	if err := checkColor(bp+".on.bg", b.On.BG, true); err != nil {
		return err
	}
	if err := checkColor(bp+".on.fg", b.On.FG, true); err != nil {
		return err
	}
	switch b.Style.Shape {
	case "", "rounded", "square", "circle", "pill":
	default:
		return verr(bp+".style.shape", "Form %q ist unbekannt (rounded, square, circle, pill)", b.Style.Shape)
	}
	switch b.On.IconMode {
	case "", "show", "hide":
	default:
		return verr(bp+".on.iconMode", "Symbolmodus %q ist unbekannt (show oder hide)", b.On.IconMode)
	}
	switch b.Mode {
	case "", "normal", "toggle":
	default:
		return verr(bp+".mode", "Modus %q ist unbekannt (normal oder toggle)", b.Mode)
	}
	if err := validateStatus(bp+".status", b.Status); err != nil {
		return err
	}
	for i := range b.Tap {
		if err := validateAction(fmt.Sprintf("%s.tap[%d]", bp, i), &b.Tap[i], pageIDs, profIDs); err != nil {
			return err
		}
	}
	for i := range b.TapAlt {
		if err := validateAction(fmt.Sprintf("%s.tapAlt[%d]", bp, i), &b.TapAlt[i], pageIDs, profIDs); err != nil {
			return err
		}
	}
	return nil
}

func validateStatus(path, s string) error {
	switch {
	case s == "", s == "mic.muted", s == "obs.streaming", s == "obs.recording", s == "toggle", s == "spotify.playing":
		return nil
	case strings.HasPrefix(s, "obs.scene:") && len(s) > len("obs.scene:"):
		return nil
	case strings.HasPrefix(s, "ha.on:") && strings.Contains(s[len("ha.on:"):], "."):
		return nil
	case strings.HasPrefix(s, "twitch.live:") && TwitchLogin.MatchString(s[len("twitch.live:"):]):
		return nil
	case s == "timer.running", strings.HasPrefix(s, "timer.running:") && len(s) > len("timer.running:"):
		return nil
	case strings.HasPrefix(s, "youtube.live:") && youTubeChannel.MatchString(s[len("youtube.live:"):]):
		return nil
	}
	return verr(path, "Statusquelle %q ist unbekannt", s)
}

// TwitchLogin ist ein gültiger Twitch-Kanalname (klein, 3–25 Zeichen).
var TwitchLogin = regexp.MustCompile(`^[a-z0-9_]{3,25}$`)

// youTubeChannel: @handle oder Kanal-ID (wie youtube.Valid).
var youTubeChannel = regexp.MustCompile(`^(@[A-Za-z0-9._-]{3,30}|UC[A-Za-z0-9_-]{22})$`)

func oneOf(s string, list ...string) bool {
	for _, x := range list {
		if s == x {
			return true
		}
	}
	return false
}

// remoteOK sind Aktionen, die auf einem anderen PC laufen dürfen (keine Navigation/Pause).
var remoteOK = map[string]bool{"hotkey": true, "text": true, "launch": true, "url": true, "media": true,
	"mic.toggle": true, "mic.mute": true, "mic.unmute": true, "volume": true, "focus": true, "folder": true,
	"spotify": true, "run": true, "obs.scene": true, "obs.stream": true, "obs.record": true, "obs.source": true,
	"obs.replay": true, "obs.vcam": true, "obs.studio": true, "obs.mute": true, "http": true}

// RemoteOK meldet, ob ein Aktionstyp auf einem anderen PC ausgeführt werden kann.
func RemoteOK(t string) bool { return remoteOK[t] }

func validateAction(path string, a *Action, pageIDs, profIDs map[string]bool) error {
	if ((a.PC != "" && a.PC != LocalPC) || len(a.PCs) > 0) && !remoteOK[a.Type] {
		return verr(path+".pc", "Diese Aktion kann nicht auf einem anderen PC laufen")
	}
	if len(a.PCs) > 0 {
		if a.PC != "" {
			return verr(path+".pc", "Entweder ein PC oder mehrere PCs wählen, nicht beides")
		}
		if len(a.PCs) > 9 {
			return verr(path+".pcs", "Höchstens 9 PCs gleichzeitig")
		}
		seen := map[string]bool{}
		for _, id := range a.PCs {
			if seen[id] {
				return verr(path+".pcs", "PC doppelt gewählt")
			}
			seen[id] = true
		}
	}
	need := func(field, val, what string) error {
		if strings.TrimSpace(val) == "" {
			return verr(path+"."+field, "%s fehlt", what)
		}
		return nil
	}
	switch a.Type {
	case "hotkey":
		return need("keys", a.Keys, "Tastenkombination")
	case "text":
		return need("text", a.Text, "Text")
	case "launch":
		return need("path", a.Path, "Programmpfad")
	case "spotify":
		return nil
	case "folder":
		return need("path", a.Path, "Ordner")
	case "url":
		u, err := url.Parse(a.URL)
		if err != nil || u.Scheme == "" {
			return verr(path+".url", "URL %q ist ungültig", a.URL)
		}
	case "media":
		if !oneOf(a.Key, "playpause", "next", "prev", "stop", "volup", "voldown", "mute") {
			return verr(path+".key", "Medientaste %q ist unbekannt", a.Key)
		}
	case "mic.toggle", "mic.mute", "mic.unmute":
	case "obs.scene":
		return need("scene", a.Scene, "Szenenname")
	case "obs.stream", "obs.record":
		if !oneOf(a.Do, "toggle", "start", "stop") {
			return verr(path+".do", "„do“ muss toggle, start oder stop sein")
		}
	case "obs.source":
		if err := need("scene", a.Scene, "Szenenname"); err != nil {
			return err
		}
		if err := need("source", a.Source, "Quellenname"); err != nil {
			return err
		}
		if !oneOf(a.Do, "toggle", "show", "hide") {
			return verr(path+".do", "„do“ muss toggle, show oder hide sein")
		}
	case "obs.replay":
		if !oneOf(a.Do, "toggle", "start", "stop", "save") {
			return verr(path+".do", "„do“ muss toggle, start, stop oder save sein")
		}
	case "obs.vcam":
		if !oneOf(a.Do, "toggle", "start", "stop") {
			return verr(path+".do", "„do“ muss toggle, start oder stop sein")
		}
	case "obs.studio":
		if !oneOf(a.Do, "toggle", "on", "off") {
			return verr(path+".do", "„do“ muss toggle, on oder off sein")
		}
	case "obs.mute":
		if err := need("source", a.Source, "Eingang (z. B. Mikrofon/AUX)"); err != nil {
			return err
		}
		if !oneOf(a.Do, "toggle", "mute", "unmute") {
			return verr(path+".do", "„do“ muss toggle, mute oder unmute sein")
		}
	case "volume":
		if !oneOf(a.Do, "set", "up", "down", "mute") {
			return verr(path+".do", "„do“ muss set, up, down oder mute sein")
		}
		if a.Value < 0 || a.Value > 100 {
			return verr(path+".value", "Lautstärke muss zwischen 0 und 100 %% liegen")
		}
	case "focus":
		return need("path", a.Path, "Programm")
	case "timer":
		if !oneOf(a.Do, "toggle", "start", "stop") {
			return verr(path+".do", "„do“ muss toggle, start oder stop sein")
		}
		if a.Value < 0 || a.Value > 86400 {
			return verr(path+".value", "Timer muss zwischen 0 und 86400 Sekunden liegen")
		}
	case "ha.service":
		if err := need("domain", a.Domain, "Domain"); err != nil {
			return err
		}
		return need("service", a.Service, "Dienst")
	case "http":
		if a.Method != "" && !oneOf(strings.ToUpper(a.Method), "GET", "POST", "PUT", "PATCH", "DELETE", "HEAD") {
			return verr(path+".method", "HTTP-Methode %q ist unbekannt", a.Method)
		}
		u, err := url.Parse(a.URL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return verr(path+".url", "URL muss mit http:// oder https:// beginnen")
		}
	case "run":
		return need("cmd", a.Cmd, "Befehl")
	case "page":
		if !oneOf(a.To, "next", "prev", "home") && !pageIDs[a.To] {
			return verr(path+".to", "Seite %q gibt es in diesem Profil nicht", a.To)
		}
	case "profile":
		if !profIDs[a.To] {
			return verr(path+".to", "Profil %q gibt es nicht", a.To)
		}
	case "delay":
		if a.MS < 0 || a.MS > 10000 {
			return verr(path+".ms", "Pause muss zwischen 0 und 10000 ms liegen")
		}
	default:
		// CONFIG.md: Unbekannte type → Fehler beim Ausführen, Rest läuft weiter.
		// Beim Speichern lehnen wir sie trotzdem ab, damit Tippfehler auffallen.
		return verr(path+".type", "Aktionstyp %q ist unbekannt", a.Type)
	}
	return nil
}

func (c *Config) validateRelaySender() error {
	r := c.Relay
	if r.Enabled || r.Server != "" {
		u, err := url.Parse(r.Server)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" {
			return verr("relay.server", "Relais-Server muss mit https:// beginnen, z. B. https://ntfy.sh")
		}
	}
	if r.Enabled || r.Topic != "" {
		if !relay.TopicPattern.MatchString(r.Topic) {
			return verr("relay.topic", "Relais-Topic ist ungültig (1–64 Zeichen: Buchstaben, Ziffern, - und _)")
		}
	}
	if strings.ContainsAny(r.Token, " \t\r\n") {
		return verr("relay.token", "Zugangstoken enthält Leerzeichen oder Zeilenumbrüche")
	}
	if !c.Sender.Empty() {
		if err := c.Sender.Validate(); err != nil {
			return verr("sender", "%s", err.Error())
		}
	}
	return nil
}
