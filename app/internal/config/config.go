// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

// Package config enthält das Datenmodell aus docs/CONFIG.md sowie Laden, Speichern
// (atomar, mit Backup, Rechte 0600), Validierung, Maskierung und Token-Erzeugung.
package config

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"net/url"
	"regexp"
	"strings"

	"github.com/extruma/kumiki-deck/internal/relay"
	"github.com/extruma/kumiki-deck/internal/sender"
)

// Mask ist der Platzhalter für Geheimnisse in der UI (API.md).
const Mask = "••••"

// Config ist die gesamte Konfiguration (CONFIG.md).
type Config struct {
	Version       int          `json:"version"`
	Device        Device       `json:"device"`
	UI            UI           `json:"ui"`
	General       General      `json:"general"`
	Theme         Theme        `json:"theme"`
	Integrations  Integrations `json:"integrations"`
	Relay         Relay        `json:"relay"`
	Sender        Sender       `json:"sender"`
	Kumikis       []Kumiki     `json:"kumikis,omitempty"` // weitere Kumikis (der erste steht in device/sender)
	Remote        Remote       `json:"remote,omitempty"`  // dieser PC lässt sich von einem anderen PC steuern
	PCs           []PC         `json:"pcs,omitempty"`     // weitere PCs, auf denen Tasten Aktionen ausführen
	ActiveProfile string       `json:"activeProfile"`
	Profiles      []Profile    `json:"profiles"`
}

// Remote: Dieser PC nimmt Aktionen von einem anderen Kumiki-Deck-PC an (Zweitrechner).
type Remote struct {
	Enabled bool      `json:"enabled,omitempty"`
	Token   string    `json:"token,omitempty"` // geheim
	Main    *MainLink `json:"main,omitempty"`  // Haupt-PC, dessen Decks dieser PC bearbeitet (nil = eigene Decks)
}

// MainLink: Verbindung eines gekoppelten PCs zum Haupt-PC. Ist sie gesetzt, zeigt und
// bearbeitet die Oberfläche dieses PCs die Decks des Haupt-PCs (alle Kumikis hängen dort).
type MainLink struct {
	Name        string   `json:"name"`
	Hosts       []string `json:"hosts"`
	Port        int      `json:"port"`
	Token       string   `json:"token"`       // geheim (Link-Token, vom Haupt-PC vergeben)
	Fingerprint string   `json:"fingerprint"` // SHA-256 des Zertifikats des Haupt-PCs
	Self        string   `json:"self"`        // ID dieses PCs in der Liste des Haupt-PCs
}

// PC ist ein weiterer Rechner mit Kumiki Deck, auf dem Aktionen laufen können.
type PC struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Hosts       []string `json:"hosts"` // IP-Adressen und Rechnername, in dieser Reihenfolge versucht
	Port        int      `json:"port"`
	Token       string   `json:"token"`          // geheim
	Fingerprint string   `json:"fingerprint"`    // SHA-256 des Zertifikats (AB:CD:…)
	Link        string   `json:"link,omitempty"` // geheim: damit bearbeitet dieser PC die Decks hier
}

// DeckRev ist ein Fingerabdruck der Decks (Profile, aktives Profil, Theme). Die Oberfläche
// schickt ihn beim Speichern mit; passt er nicht mehr, hat inzwischen jemand anderes (z. B. ein
// gekoppelter PC) gespeichert – dann wird nicht überschrieben.
func (c *Config) DeckRev() string {
	b, _ := json.Marshal(struct {
		P []Profile
		A string
		T Theme
	}{c.Profiles, c.ActiveProfile, c.Theme})
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:8])
}

// PCByLink sucht den PC mit diesem Link-Token (zeitkonstanter Vergleich, nil = keiner).
func (c *Config) PCByLink(tok string) *PC {
	var hit *PC
	for i := range c.PCs {
		l := c.PCs[i].Link
		if l != "" && len(l) == len(tok) && subtle.ConstantTimeCompare([]byte(l), []byte(tok)) == 1 {
			hit = &c.PCs[i]
		}
	}
	return hit
}

// PC liefert den weiteren PC mit dieser ID (nil, wenn unbekannt).
func (c *Config) PC(id string) *PC {
	for i := range c.PCs {
		if c.PCs[i].ID == id {
			return &c.PCs[i]
		}
	}
	return nil
}

// Device beschreibt den Geräte-Server.
type Device struct {
	Port       int    `json:"port"`
	Token      string `json:"token"`
	Kumiki     string `json:"kumiki,omitempty"`     // IP des Kumiki (für Widget-Update/Freigaben)
	KumikiPass string `json:"kumikiPass,omitempty"` // Passwort der Geräteseite (geheim)
}

// UI beschreibt den UI-Server.
type UI struct {
	Port        int    `json:"port"`
	OpenOnStart bool   `json:"openOnStart"`
	PassHash    string `json:"passHash,omitempty"` // PBKDF2-Hash des Passworts für diese Oberfläche (optional)
}

// General enthält allgemeine Einstellungen.
type General struct {
	Autostart  bool   `json:"autostart"`
	ClickSound bool   `json:"clickSound"`
	Portrait   bool   `json:"portrait"`            // Kumiki hochkant (Standard) oder quer (Halterung)
	OrientSet  bool   `json:"orientSet,omitempty"` // Ausrichtung wurde einmal festgelegt (Migration 0.4)
	NoUpdates  bool   `json:"noUpdates,omitempty"` // keine tägliche Update-Prüfung
	UpdateURL  string `json:"updateUrl,omitempty"` // eigene Update-Quelle (leer = GitHub-Releases)
	Welcome    bool   `json:"welcome,omitempty"`   // erster Start: Willkommensfenster zeigen
}

// Theme ist das Standard-Aussehen.
type Theme struct {
	BG     string `json:"bg"`
	FG     string `json:"fg"`
	Radius int    `json:"radius"`
	Font   string `json:"font"`
	Accent string `json:"accent"`
}

// Integrations bündelt OBS und Home Assistant.
type Integrations struct {
	OBS           OBS           `json:"obs"`
	HomeAssistant HomeAssistant `json:"homeassistant"`
	Twitch        Twitch        `json:"twitch"`
	YouTube       YouTube       `json:"youtube"`
}

// YouTube: Live-Status von Kanälen über die öffentliche Kanalseite; optional mit eigenem
// API-Schlüssel (YouTube Data API v3) für genauere Zuschauerzahlen.
type YouTube struct {
	APIKey string `json:"apiKey,omitempty"` // geheim
}

// Twitch: Live-Status von Kanälen. Mit ClientID+Secret über die offizielle Twitch-API
// (Helix, App-Token), sonst über den öffentlichen Dienst decapi.me (nur Kanalname).
type Twitch struct {
	ClientID string `json:"clientId,omitempty"`
	Secret   string `json:"secret,omitempty"` // geheim
}

// OBS = obs-websocket v5.
type OBS struct {
	Enabled  bool   `json:"enabled"`
	URL      string `json:"url"`
	Password string `json:"password"`
}

// HomeAssistant = REST-API mit Long-Lived-Token.
type HomeAssistant struct {
	Enabled bool   `json:"enabled"`
	URL     string `json:"url"`
	Token   string `json:"token"`
}

// Relay ist das Relais für Tastendrücke (PROTOCOL.md §2).
type Relay struct {
	Enabled bool   `json:"enabled"`
	Server  string `json:"server"`
	Topic   string `json:"topic"`
	Token   string `json:"token"`          // geheim
	Keep    bool   `json:"keep,omitempty"` // vom Nutzer bewusst eingeschaltet (nicht automatisch abschalten)
}

// Sender ist die importierte Senderdatei des Kumiki (PROTOCOL.md §4); Secret ist geheim.
type Sender = sender.Credential

// Kumiki ist ein weiterer Kumiki an diesem PC. Er wird an seiner IP-Adresse erkannt und
// zeigt ein fest zugeordnetes Profil (leer = dasselbe wie der Haupt-Kumiki).
type Kumiki struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	IP      string `json:"ip"`
	Profile string `json:"profile,omitempty"`
	Pass    string `json:"pass,omitempty"` // Passwort der Geräteseite (geheim)
	Sender  Sender `json:"sender"`         // eigener lokaler Sender (Secret ist geheim)
}

// Kumiki sucht einen weiteren Kumiki per ID.
func (c *Config) Kumiki(id string) *Kumiki {
	for i := range c.Kumikis {
		if c.Kumikis[i].ID == id {
			return &c.Kumikis[i]
		}
	}
	return nil
}

// KumikiByIP liefert die ID des weiteren Kumiki mit dieser IP ("" = Haupt-Kumiki).
func (c *Config) KumikiByIP(ip string) string {
	for _, k := range c.Kumikis {
		if k.IP != "" && k.IP == ip {
			return k.ID
		}
	}
	return ""
}

// Profile ist ein Satz Seiten, optional automatisch per Vordergrundprozess aktiv.
type Profile struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Match []string `json:"match"`
	// PC: Standard-Ziel für Aktionen dieses Profils, die „Standard des Profils“ nutzen
	// ("" = dieser PC, sonst ID eines gekoppelten PCs).
	PC    string `json:"pc,omitempty"`
	Pages []Page `json:"pages"`
}

// Page ist ein Raster mit Tasten.
type Page struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Rows    int      `json:"rows"`
	Cols    int      `json:"cols"`
	Buttons []Button `json:"buttons"`
}

// Button ist eine Taste.
type Button struct {
	ID      string   `json:"id"`
	Row     int      `json:"row"`
	Col     int      `json:"col"`
	RowSpan int      `json:"rowSpan"`
	ColSpan int      `json:"colSpan"`
	Style   Style    `json:"style"`
	On      OnStyle  `json:"on"`
	Status  string   `json:"status"`
	Mode    string   `json:"mode"`
	Confirm bool     `json:"confirm,omitempty"`
	Tap     []Action `json:"tap"`
	TapAlt  []Action `json:"tapAlt"`
}

// Style ist das Aussehen im Normalzustand.
type Style struct {
	Label     string `json:"label"`
	Icon      string `json:"icon"`
	BG        string `json:"bg"`
	FG        string `json:"fg"`
	Image     string `json:"image"`
	Shape     string `json:"shape"`
	Radius    int    `json:"radius"`
	Font      string `json:"font"`
	FontSize  int    `json:"fontSize"`
	Bold      bool   `json:"bold"`
	Border    string `json:"border"`
	ShowLabel bool   `json:"showLabel"`
	HideIcon  bool   `json:"hideIcon,omitempty"` // Symbol ausblenden (nur Text)
	Label2    string `json:"label2,omitempty"`   // zweite Zeile (nur ohne Symbol; mit Symbol: „Label | Zeile 2“)
	Scroll    int    `json:"scroll,omitempty"`   // Laufschrift in Pixel/Sekunde, wenn der Text nicht passt (0 = kürzen)
}

// UnmarshalJSON setzt showLabel standardmäßig auf true, wenn das Feld fehlt.
func (s *Style) UnmarshalJSON(b []byte) error {
	type plain Style
	p := plain{ShowLabel: true}
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*s = Style(p)
	return nil
}

// OnStyle überschreibt Style im Zustand „an“ (leere Felder = erben).
type OnStyle struct {
	Label  string `json:"label"`
	Label2 string `json:"label2,omitempty"`
	Icon   string `json:"icon"`
	BG     string `json:"bg"`
	FG     string `json:"fg"`
	Image  string `json:"image"`
	// Symbol im Zustand „an“: "" = wie normal, "show" = anzeigen, "hide" = ausblenden
	IconMode string `json:"iconMode,omitempty"`
}

// IconShown meldet, ob die Taste im Zustand on ein Symbol zeigen soll.
func (b *Button) IconShown(on bool) bool {
	if on && b.On.IconMode != "" {
		return b.On.IconMode == "show"
	}
	return !b.Style.HideIcon
}

// Action ist ein Eintrag in tap/tapAlt. Welche Felder gelten, hängt von Type ab.
type Action struct {
	Type string `json:"type"`
	Keys string `json:"keys,omitempty"`
	Text string `json:"text,omitempty"`
	Path string `json:"path,omitempty"`
	Name string `json:"name,omitempty"` // Anzeigename einer gewählten App (nur UI)
	Args string `json:"args,omitempty"`
	URL  string `json:"url,omitempty"`
	// PC: Ziel der Aktion. "" = Standard des Profils, "local" = dieser PC, sonst ID eines gekoppelten PCs.
	PC string `json:"pc,omitempty"`
	// PCs: mehrere Ziele gleichzeitig ("local" = dieser PC); hat Vorrang vor PC.
	PCs     []string          `json:"pcs,omitempty"`
	Key     string            `json:"key,omitempty"`
	Scene   string            `json:"scene,omitempty"`
	Source  string            `json:"source,omitempty"`
	Do      string            `json:"do,omitempty"`
	Domain  string            `json:"domain,omitempty"`
	Service string            `json:"service,omitempty"`
	Entity  string            `json:"entity,omitempty"`
	Data    map[string]any    `json:"data,omitempty"`
	Method  string            `json:"method,omitempty"`
	Body    string            `json:"body,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
	Cmd     string            `json:"cmd,omitempty"`
	Hidden  bool              `json:"hidden,omitempty"`
	Keep    bool              `json:"keep,omitempty"` // Befehl: Fenster nach dem Ende offen lassen (cmd /K)
	To      string            `json:"to,omitempty"`
	MS      int               `json:"ms,omitempty"`
	Value   int               `json:"value,omitempty"` // volume: Prozent; timer: Sekunden (0 = Stoppuhr)
}

// Clone liefert eine tiefe Kopie (über JSON; die Konfig ist klein).
func (c *Config) Clone() *Config {
	b, err := json.Marshal(c)
	if err != nil {
		return nil
	}
	var out Config
	if err := json.Unmarshal(b, &out); err != nil {
		return nil
	}
	return &out
}

// Profile sucht ein Profil per ID.
func (c *Config) Profile(id string) *Profile {
	for i := range c.Profiles {
		if c.Profiles[i].ID == id {
			return &c.Profiles[i]
		}
	}
	return nil
}

// PageIndex sucht eine Seite per ID; -1 wenn nicht gefunden.
func (p *Profile) PageIndex(id string) int {
	for i := range p.Pages {
		if p.Pages[i].ID == id {
			return i
		}
	}
	return -1
}

// Entities liefert alle in der Konfig referenzierten Home-Assistant-Entitäten
// (Statusquellen ha.on:* und ha.service-Aktionen), ohne Duplikate.
func (c *Config) Entities() []string {
	seen := map[string]bool{}
	var out []string
	add := func(e string) {
		if e != "" && !seen[e] {
			seen[e] = true
			out = append(out, e)
		}
	}
	for _, p := range c.Profiles {
		for _, pg := range p.Pages {
			for _, b := range pg.Buttons {
				if len(b.Status) > 6 && b.Status[:6] == "ha.on:" {
					add(b.Status[6:])
				}
				for _, l := range []string{b.Style.Label, b.Style.Label2, b.On.Label, b.On.Label2} {
					for _, m := range haTag.FindAllStringSubmatch(l, -1) {
						add(m[1])
					}
				}
				for _, a := range append(append([]Action{}, b.Tap...), b.TapAlt...) {
					if a.Type == "ha.service" {
						add(a.Entity)
					}
				}
			}
		}
	}
	return out
}

// YouTubeChannels liefert alle in Statusquellen (youtube.live:<kanal>) genutzten Kanäle.
func (c *Config) YouTubeChannels() []string { return c.statusArgs("youtube.live:") }

// haTag findet Platzhalter {ha:<entity_id>} in Labels.
var haTag = regexp.MustCompile(`\{ha:([a-z0-9_]+\.[a-z0-9_]+)\}`)

// TwitchLogins liefert alle in Statusquellen (twitch.live:<kanal>) genutzten Kanäle, ohne Duplikate.
func (c *Config) TwitchLogins() []string { return c.statusArgs("twitch.live:") }

func (c *Config) statusArgs(prefix string) []string {
	seen := map[string]bool{}
	var out []string
	for _, p := range c.Profiles {
		for _, pg := range p.Pages {
			for _, b := range pg.Buttons {
				if l, ok := strings.CutPrefix(b.Status, prefix); ok && l != "" && !seen[l] {
					seen[l] = true
					out = append(out, l)
				}
			}
		}
	}
	return out
}

const tokenAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789"

// NewToken erzeugt ein zufälliges Token mit 32 Zeichen (crypto/rand).
func NewToken() (string, error) { return randomString(32, tokenAlphabet) }

func randomString(n int, alphabet string) (string, error) {
	out := make([]byte, n)
	max := big.NewInt(int64(len(alphabet)))
	for i := range out {
		v, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		out[i] = alphabet[v.Int64()]
	}
	return string(out), nil
}

// Masked liefert eine Kopie mit maskierten Geheimnissen (für die UI).
func (c *Config) Masked() *Config {
	m := c.Clone()
	if m == nil {
		return nil
	}
	mask := func(s *string) {
		if *s != "" {
			*s = Mask
		}
	}
	mask(&m.Device.Token)
	mask(&m.Device.KumikiPass)
	m.UI.PassHash = "" // Hash nie an die Oberfläche
	mask(&m.Integrations.OBS.Password)
	mask(&m.Integrations.HomeAssistant.Token)
	mask(&m.Integrations.Twitch.Secret)
	mask(&m.Integrations.YouTube.APIKey)
	mask(&m.Relay.Token)
	mask(&m.Sender.Secret)
	for i := range m.Kumikis {
		mask(&m.Kumikis[i].Sender.Secret)
		mask(&m.Kumikis[i].Pass)
	}
	mask(&m.Remote.Token)
	if m.Remote.Main != nil {
		mask(&m.Remote.Main.Token)
	}
	for i := range m.PCs {
		mask(&m.PCs[i].Token)
		mask(&m.PCs[i].Link)
	}
	return m
}

// WithoutSecrets liefert eine Kopie ohne Geheimnisse (für den Export).
func (c *Config) WithoutSecrets() *Config {
	m := c.Clone()
	if m == nil {
		return nil
	}
	m.Device.Token = ""
	m.Device.KumikiPass = ""
	m.UI.PassHash = ""
	m.Integrations.OBS.Password = ""
	m.Integrations.HomeAssistant.Token = ""
	m.Integrations.Twitch.Secret = ""
	m.Integrations.YouTube.APIKey = ""
	m.Relay.Token = ""
	m.Relay.Topic = "" // das Topic ist das Passwort des Relais
	m.Sender = Sender{}
	for i := range m.Kumikis {
		m.Kumikis[i].Sender, m.Kumikis[i].Pass = Sender{}, ""
	}
	m.Remote.Token, m.Remote.Main = "", nil
	for i := range m.PCs {
		m.PCs[i].Token, m.PCs[i].Link = "", ""
	}
	return m
}

// Unmask ersetzt in c maskierte Geheimnisse ("••••") durch die Werte aus old.
func (c *Config) Unmask(old *Config) {
	keep := func(dst *string, src string) {
		if *dst == Mask {
			*dst = src
		}
	}
	keep(&c.Device.Token, old.Device.Token)
	keep(&c.Device.KumikiPass, old.Device.KumikiPass)
	keep(&c.Integrations.OBS.Password, old.Integrations.OBS.Password)
	keep(&c.Integrations.HomeAssistant.Token, old.Integrations.HomeAssistant.Token)
	keep(&c.Integrations.Twitch.Secret, old.Integrations.Twitch.Secret)
	keep(&c.Integrations.YouTube.APIKey, old.Integrations.YouTube.APIKey)
	keep(&c.Relay.Token, old.Relay.Token)
	keep(&c.Sender.Secret, old.Sender.Secret)
	for i := range c.Kumikis {
		if o := old.Kumiki(c.Kumikis[i].ID); o != nil {
			keep(&c.Kumikis[i].Sender.Secret, o.Sender.Secret)
			keep(&c.Kumikis[i].Pass, o.Pass)
		}
	}
	keep(&c.Remote.Token, old.Remote.Token)
	if c.Remote.Main != nil && old.Remote.Main != nil {
		keep(&c.Remote.Main.Token, old.Remote.Main.Token)
	}
	for i := range c.PCs {
		if o := old.PC(c.PCs[i].ID); o != nil {
			keep(&c.PCs[i].Token, o.Token)
			keep(&c.PCs[i].Link, o.Link)
		}
	}
}

// KeepSecrets übernimmt alle Geheimnisse aus old (Import: „Geheimnisse bleiben erhalten“).
func (c *Config) KeepSecrets(old *Config) {
	c.Device.Token = old.Device.Token
	c.Device.KumikiPass, c.Device.Kumiki = old.Device.KumikiPass, old.Device.Kumiki
	c.UI.PassHash = old.UI.PassHash // ein Import darf den Passwortschutz nicht abschalten
	c.Integrations.OBS.Password = old.Integrations.OBS.Password
	c.Integrations.HomeAssistant.Token = old.Integrations.HomeAssistant.Token
	c.Integrations.Twitch.Secret = old.Integrations.Twitch.Secret
	c.Integrations.YouTube.APIKey = old.Integrations.YouTube.APIKey
	c.Relay.Token = old.Relay.Token
	if c.Relay.Topic == "" {
		c.Relay.Topic = old.Relay.Topic
	}
	if c.Relay.Server == "" {
		c.Relay.Server = old.Relay.Server
	}
	c.Sender = old.Sender
	c.Kumikis = append([]Kumiki(nil), old.Kumikis...) // Geräte und ihre Sender gehören zu diesem PC
	c.Remote = old.Remote
	c.PCs = append([]PC(nil), old.PCs...)
}

// Migrate bringt eine Konfiguration von Version 0.1 auf 0.2: Relais mit neuem Topic
// (eingeschaltet, ntfy.sh), falls es fehlt. Liefert true, wenn sich etwas geändert hat.
func (c *Config) Migrate() (bool, error) {
	changed := false
	// 0.6.5: „2. Zeile“ wird Teil des Labels ({br}) – ein Eingabefeld weniger.
	for pi := range c.Profiles {
		for gi := range c.Profiles[pi].Pages {
			for bi := range c.Profiles[pi].Pages[gi].Buttons {
				b := &c.Profiles[pi].Pages[gi].Buttons[bi]
				for _, p := range [][2]*string{{&b.Style.Label, &b.Style.Label2}, {&b.On.Label, &b.On.Label2}} {
					if *p[1] != "" {
						if *p[0] != "" {
							*p[0] += "{br}"
						}
						*p[0] += *p[1]
						*p[1] = ""
						changed = true
					}
				}
			}
		}
	}
	// 0.4: hochkant ist Standard – bestehende (quer angelegte) Seiten werden gedreht.
	if !c.General.OrientSet {
		c.General.OrientSet = true
		if !c.General.Portrait {
			c.General.Portrait = true
			c.Transpose()
		}
		changed = true
	}
	if c.Relay.Server == "" && c.Relay.Topic == "" {
		c.Relay.Enabled = true // Abschnitt fehlte (Konfig aus 0.1)
	}
	if c.Relay.Server == "" {
		c.Relay.Server = relay.DefaultServer
		changed = true
	}
	if c.Relay.Topic == "" {
		t, err := relay.NewTopic()
		if err != nil {
			return changed, err
		}
		c.Relay.Topic = t
		changed = true
	}
	return changed, nil
}

// Transpose tauscht in allen Seiten Zeilen und Spalten (Wechsel quer ↔ hochkant):
// Raster 5×3 wird 3×5, jede Taste behält ihre Nachbarn.
func (c *Config) Transpose() {
	for pi := range c.Profiles {
		for gi := range c.Profiles[pi].Pages {
			pg := &c.Profiles[pi].Pages[gi]
			pg.Rows, pg.Cols = pg.Cols, pg.Rows
			for bi := range pg.Buttons {
				b := &pg.Buttons[bi]
				b.Row, b.Col = b.Col, b.Row
				b.RowSpan, b.ColSpan = b.ColSpan, b.RowSpan
			}
		}
	}
}

// ForReport liefert eine Kopie für den Fehlerbericht: ohne Geheimnisse (wie WithoutSecrets)
// und zusätzlich ohne Inhalte, in denen Passwörter oder Tokens stecken können – Kopfzeilen und
// Inhalt von HTTP-Aktionen, Daten von HA-Diensten, getippter Text, Befehle sowie Zugangsdaten
// und Parameter in Adressen.
func (c *Config) ForReport() *Config {
	m := c.WithoutSecrets()
	if m == nil {
		return nil
	}
	hide := func(s string) string {
		if s == "" {
			return ""
		}
		return fmt.Sprintf("(ausgeblendet, %d Zeichen)", len([]rune(s)))
	}
	m.Integrations.HomeAssistant.URL = ScrubURL(m.Integrations.HomeAssistant.URL)
	m.Integrations.OBS.URL = ScrubURL(m.Integrations.OBS.URL)
	m.General.UpdateURL = ScrubURL(m.General.UpdateURL)
	m.Relay.Server = ScrubURL(m.Relay.Server)
	for i := range m.PCs {
		m.PCs[i].Fingerprint = ""
	}
	scrub := func(l []Action) {
		for i := range l {
			a := &l[i]
			a.URL = ScrubURL(a.URL)
			a.Text, a.Body, a.Cmd = hide(a.Text), hide(a.Body), hide(a.Cmd)
			for k := range a.Headers {
				a.Headers[k] = "••••"
			}
			if len(a.Data) > 0 {
				a.Data = map[string]any{"ausgeblendet": len(a.Data)}
			}
		}
	}
	for pi := range m.Profiles {
		for gi := range m.Profiles[pi].Pages {
			for bi := range m.Profiles[pi].Pages[gi].Buttons {
				b := &m.Profiles[pi].Pages[gi].Buttons[bi]
				scrub(b.Tap)
				scrub(b.TapAlt)
			}
		}
	}
	return m
}

// ScrubURL entfernt Benutzer/Passwort, Parameter und Fragment aus einer Adresse.
func ScrubURL(raw string) string {
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "(ausgeblendet)"
	}
	if u.User != nil {
		u.User = url.User("••••")
	}
	if u.RawQuery != "" {
		u.RawQuery = "••••"
	}
	u.Fragment = ""
	return u.String()
}

// LocalPC steht in Action.PC/PCs für „dieser PC“.
const LocalPC = "local"

// Targets liefert die Ziel-PCs einer Aktion ("" = dieser PC), aufgelöst gegen den
// Profil-Standard prof (nil = keiner). Aktionen, die nicht auf anderen PCs laufen
// können, laufen immer hier.
func (a Action) Targets(prof *Profile) []string {
	norm := func(id string) string {
		if id == LocalPC {
			return ""
		}
		return id
	}
	if !RemoteOK(a.Type) {
		return []string{""}
	}
	if len(a.PCs) > 0 {
		out := make([]string, 0, len(a.PCs))
		seen := map[string]bool{}
		for _, id := range a.PCs {
			id = norm(id)
			if !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
		return out
	}
	if a.PC != "" {
		return []string{norm(a.PC)}
	}
	if prof != nil && prof.PC != "" {
		return []string{prof.PC}
	}
	return []string{""}
}

// UsesPC meldet, ob die Aktion den PC id ausdrücklich nutzt.
func (a Action) UsesPC(id string) bool {
	if a.PC == id {
		return true
	}
	for _, p := range a.PCs {
		if p == id {
			return true
		}
	}
	return false
}
