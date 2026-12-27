// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

// Package engine führt Tastenaktionen aus (CONFIG.md), verwaltet Seiten-/Profilzustand
// und Statusquellen, erzeugt das Modell v2 für das Gerät (PROTOCOL.md §3) und die
// Ereignisse für den lokalen Sender (§4).
package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/extruma/kumiki-deck/internal/config"
	"github.com/extruma/kumiki-deck/internal/ha"
	"github.com/extruma/kumiki-deck/internal/logx"
	"github.com/extruma/kumiki-deck/internal/obs"
	"github.com/extruma/kumiki-deck/internal/platform"
	"github.com/extruma/kumiki-deck/internal/relay"
	"github.com/extruma/kumiki-deck/internal/sender"
	"github.com/extruma/kumiki-deck/internal/sprite"
	"github.com/extruma/kumiki-deck/internal/twitch"
	"github.com/extruma/kumiki-deck/internal/youtube"
)

// Zeitkonstanten (in Tests überschreibbar).
var (
	ActionTimeout  = 5 * time.Second // je Einzelaktion
	ConfirmWindow  = 2 * time.Second
	FeedbackWindow = 5 * time.Second // so lange steht f (Rückmeldung zur letzten Taste) im Zustand
	MsgDuration    = 5 * time.Second
	PollInterval   = time.Second
	TotalRunBudget = 60 * time.Second
)

// OBS ist der von der Engine genutzte Teil des OBS-Clients.
type OBS interface {
	State() obs.State
	Request(ctx context.Context, typ string, data any) (json.RawMessage, error)
	SetScene(ctx context.Context, scene string) error
	Stream(ctx context.Context, do string) error
	Record(ctx context.Context, do string) error
	Source(ctx context.Context, scene, source, do string) error
}

// HA ist der von der Engine genutzte Teil des Home-Assistant-Clients.
type HA interface {
	OnState(entity string) (on, known bool)
	Value(entity string) (string, bool)
	CallService(ctx context.Context, domain, service, entity string, data map[string]any) error
}

// Twitch ist der von der Engine genutzte Teil des Twitch-Clients.
type Twitch interface {
	Stream(login string) (twitch.Stream, bool)
}

// YouTube ist der von der Engine genutzte Teil des YouTube-Clients.
type YouTube interface {
	Stream(channel string) (youtube.Stream, bool)
}

// Notifier nimmt Ereignisse für den lokalen Sender entgegen (sender.Publisher):
// "st" = Zustand geändert, "rl" = Modell neu laden. Darf nicht blockieren.
type Notifier interface {
	Notify(kind string)
}

type noopNotifier struct{}

func (noopNotifier) Notify(string) {}

// Options für New.
type Options struct {
	Store     *config.Store
	Platform  platform.Platform
	OBS       OBS     // darf nil sein
	HA        HA      // darf nil sein
	Twitch    Twitch  // darf nil sein
	YouTube   YouTube // darf nil sein
	Log       *logx.Logger
	Notifier  Notifier      // darf nil sein
	Sprites   *sprite.Cache // eigene Bilder; nil = nur Glyphen
	Now       func() time.Time
	OnRelayed func() // nach jedem gültigen Relais-Tastendruck (Gerät gilt als verbunden)
	Remote    Remote // Aktionen auf anderen PCs; nil = nicht möglich
}

// Remote führt eine Aktion auf einem anderen PC aus.
type Remote interface {
	Run(ctx context.Context, pcID string, a config.Action) error
}

// Engine ist die Aktions-Engine.
type Engine struct {
	store     *config.Store
	plat      platform.Platform
	obs       OBS
	ha        HA
	twitch    Twitch
	youtube   YouTube
	log       *logx.Logger
	notifier  Notifier
	sprites   *sprite.Cache
	remote    Remote
	now       func() time.Time
	http      *http.Client
	onRelayed func()

	ctx    context.Context
	cancel context.CancelFunc
	pushCh chan struct{}

	mu            sync.Mutex
	lastActive    string
	manualProfile string
	autoProfile   string
	lastFg        string
	pageIdx       map[string]int
	toggles       map[string]bool
	confirmKey    string
	confirmAt     time.Time
	devs          map[string]*devState // je Kumiki ("" = Haupt-Kumiki): Rückmeldung und Seitensprung
	msg           string
	msgAt         time.Time
	msgN          int
	mic           bool
	micSupported  bool
	seq           int64
	cfgSig        string               // Signatur der modellrelevanten Konfiguration
	hist          map[string]histModel // ausgelieferte Modelle je Kumiki und seq: Zelle → Taste
	lastStateSig  string
	warned        map[string]bool // Log-Warnungen nur einmal je Anlass
	twitchSig     string          // zuletzt ins Modell geschriebene dynamische Labels ({viewers}, {song} …)
	song          string          // Spotify: „Künstler - Titel“ ("" = nichts läuft)
	ex            extras          // Systemwerte, Lautstärke, Timer (extras.go)
	songTick      int
	pcDown        map[string]bool // weitere PCs, die gerade nicht erreichbar sind (Tasten rot)
}

// DownBG ist die Tastenfarbe, wenn ein Ziel-PC der Taste nicht erreichbar ist.
const DownBG = "B3261E"

// SetPCDown meldet, welche weiteren PCs gerade nicht erreichbar sind. Ändert sich das,
// bekommt der Kumiki ein neues Modell (betroffene Tasten rot).
func (e *Engine) SetPCDown(down map[string]bool) {
	e.mu.Lock()
	same := len(down) == len(e.pcDown)
	for k := range down {
		if !e.pcDown[k] {
			same = false
		}
	}
	e.pcDown = down
	e.mu.Unlock()
	if !same {
		e.Reload()
	}
}

// PCDown liefert die IDs der nicht erreichbaren PCs.
func (e *Engine) PCDown() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := []string{}
	for k := range e.pcDown {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// btnDown: Zeigt eine Aktion der Taste auf einen nicht erreichbaren PC?
func btnDown(down map[string]bool, p *config.Profile, b *config.Button) bool {
	if len(down) == 0 {
		return false
	}
	for _, list := range [][]config.Action{b.Tap, b.TapAlt} {
		for _, a := range list {
			for _, id := range a.Targets(p) {
				if down[id] {
					return true
				}
			}
		}
	}
	return false
}

// New erzeugt die Engine. Start mit Run.
func New(o Options) *Engine {
	if o.Log == nil {
		o.Log = logx.Discard()
	}
	if o.Notifier == nil {
		o.Notifier = noopNotifier{}
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	ctx, cancel := context.WithCancel(context.Background())
	e := &Engine{
		store: o.Store, plat: o.Platform, obs: o.OBS, ha: o.HA, twitch: o.Twitch, youtube: o.YouTube, log: o.Log, notifier: o.Notifier,
		sprites: o.Sprites, remote: o.Remote, now: o.Now, onRelayed: o.OnRelayed,
		http:   &http.Client{Timeout: 5 * time.Second},
		ctx:    ctx,
		cancel: cancel,
		pushCh: make(chan struct{}, 1),
		// seq startet bei der Unix-Zeit in ms, damit es nach einem Neustart der App größer
		// ist als zuvor und das Widget ein altes Modell sicher erkennt.
		seq:     o.Now().UnixMilli(),
		pageIdx: map[string]int{},
		toggles: map[string]bool{},
		warned:  map[string]bool{},
	}
	cfg := e.store.Current()
	e.lastActive = cfg.ActiveProfile
	e.manualProfile = cfg.ActiveProfile
	e.cfgSig = modelSig(cfg)
	e.store.Subscribe(e.onConfig)
	return e
}

// SetNotifier setzt den Ereignis-Empfänger (vor Run aufrufen).
func (e *Engine) SetNotifier(n Notifier) {
	e.mu.Lock()
	e.notifier = n
	e.mu.Unlock()
}

func (e *Engine) notify(kind string) {
	e.mu.Lock()
	n := e.notifier
	e.mu.Unlock()
	n.Notify(kind)
}

func (e *Engine) onConfig(cfg *config.Config) {
	e.mu.Lock()
	if cfg.ActiveProfile != e.lastActive || cfg.Profile(e.manualProfile) == nil {
		e.manualProfile = cfg.ActiveProfile
	}
	e.lastActive = cfg.ActiveProfile
	if e.autoProfile != "" && cfg.Profile(e.autoProfile) == nil {
		e.autoProfile = ""
	}
	e.lastFg = "" // Zuordnung neu prüfen (match könnte sich geändert haben)
	e.warned = map[string]bool{}
	e.mu.Unlock()
	// Nur ein neues Modell (neue seq), wenn sich Tasten, Seiten oder Aussehen geändert
	// haben – nicht bei Zugangsdaten, Relais, Sender oder OBS-/HA-Verbindung.
	sig := modelSig(cfg)
	e.mu.Lock()
	same := e.cfgSig != "" && e.cfgSig == sig
	e.cfgSig = sig
	e.mu.Unlock()
	if same {
		e.Changed()
		return
	}
	for _, w := range cfg.Warnings() {
		e.log.Infof("Hinweis: %s (%s)", w.Msg, w.Path)
	}
	e.Reload()
}

// Reload vergibt eine neue seq und meldet „neu laden“ an das Widget (nach Konfig-
// änderung, Profil- oder Seitenwechsel vom PC aus).
func (e *Engine) Reload() {
	e.mu.Lock()
	n := e.now().UnixMilli()
	if n <= e.seq {
		n = e.seq + 1
	}
	e.seq = n
	e.mu.Unlock()
	e.notify(sender.KindReload)
	e.Changed()
}

// LiveChanged wird nach jeder Twitch- oder YouTube-Abfrage mit Änderung aufgerufen. Ändert sich ein
// Label mit {viewers}, wird das Modell neu geladen (höchstens einmal je Abfrage, also
// etwa einmal pro Minute); sonst genügt ein Zustandsereignis (an/aus).
func (e *Engine) LiveChanged() {
	sig := e.twitchLabelSig(e.store.Current())
	e.mu.Lock()
	same := sig == e.twitchSig
	e.twitchSig = sig
	e.mu.Unlock()
	if same {
		e.Changed()
		return
	}
	e.Reload()
}

func (e *Engine) twitchLabelSig(cfg *config.Config) string {
	var sb strings.Builder
	for _, p := range cfg.Profiles {
		for _, pg := range p.Pages {
			for i := range pg.Buttons {
				b := &pg.Buttons[i]
				for _, l := range []string{b.Style.Label, b.On.Label, b.Style.Label2, b.On.Label2} {
					if hasTag(l) {
						sb.WriteString(b.ID + "=" + e.dynLabel(l, b.Status) + ";")
					}
				}
			}
		}
	}
	return sb.String()
}

// Platzhalter in Labels: {viewers} (Twitch/YouTube), {song}, {title}, {artist} (Spotify),
// {cpu}, {ram}, {gpu}, {volume}, {volume:<programm.exe>}, {ha:<entity_id>}, {uptime} (OBS),
// {timer} bzw. {timer:<name>}.
var tagRe = regexp.MustCompile(`\{(viewers|song|title|artist|cpu|ram|gpu|uptime|volume(?::[^{}]+)?|ha:[^{}]+|timer(?::[^{}]+)?)\}`)

func hasTag(l string) bool { return strings.Contains(l, "{") && tagRe.MatchString(l) }

// dynLabel ersetzt die Platzhalter eines Labels.
func (e *Engine) dynLabel(l, status string) string {
	if !hasTag(l) {
		return l
	}
	e.mu.Lock()
	song := e.song
	e.mu.Unlock()
	artist, title := "", song
	if i := strings.Index(song, " - "); i >= 0 {
		artist, title = song[:i], song[i+3:]
	}
	if song == "" {
		song, title = "–", "–"
	}
	return tagRe.ReplaceAllStringFunc(l, func(t string) string {
		name, arg, _ := strings.Cut(t[1:len(t)-1], ":")
		switch name {
		case "viewers":
			return e.viewersText(status)
		case "song":
			return song
		case "title":
			return title
		case "artist":
			return artist
		}
		return e.extraText(name, arg)
	})
}

// ViewersTag wird in Labels durch die Zuschauerzahl ersetzt.
const ViewersTag = "{viewers}"

func isLiveStatus(s string) bool {
	return strings.HasPrefix(s, "twitch.live:") || strings.HasPrefix(s, "youtube.live:")
}

// liveInfo liefert für twitch.live:<kanal> bzw. youtube.live:<kanal> (live, Zuschauer, bekannt).
func (e *Engine) liveInfo(status string) (live bool, viewers int, known bool) {
	if l, ok := strings.CutPrefix(status, "twitch.live:"); ok && e.twitch != nil {
		s, k := e.twitch.Stream(l)
		return s.Live, s.Viewers, k
	}
	if ch, ok := strings.CutPrefix(status, "youtube.live:"); ok && e.youtube != nil {
		s, k := e.youtube.Stream(ch)
		return s.Live, s.Viewers, k
	}
	return false, 0, false
}

// viewersText liefert die Zuschauerzahl für eine Live-Statusquelle (Twitch/YouTube).
func (e *Engine) viewersText(status string) string {
	if !isLiveStatus(status) {
		return ""
	}
	live, n, known := e.liveInfo(status)
	switch {
	case !known:
		return "…"
	case !live:
		return "offline"
	}
	return twitch.FormatViewers(n)
}

// Seq liefert die seq des aktuellen Modells.
func (e *Engine) Seq() int64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.seq
}

// Changed signalisiert eine Zustandsänderung (z. B. aus OBS/HA); löst ggf. ein
// Zustandsereignis aus.
func (e *Engine) Changed() {
	select {
	case e.pushCh <- struct{}{}:
	default:
	}
}

// Run betreibt Polling (Vordergrundprozess, Mikrofon; 1 s) und Zustandsereignisse, bis ctx endet.
func (e *Engine) Run(ctx context.Context) {
	defer e.cancel()
	t := time.NewTicker(PollInterval)
	defer t.Stop()
	e.poll(ctx)
	e.notify(sender.KindReload) // nach App-Start: Widget soll das neue Modell holen
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			e.poll(ctx)
		case <-e.pushCh:
			e.pushState()
		}
	}
}

func (e *Engine) poll(ctx context.Context) {
	var fg string
	fgErr := e.call(ctx, 2*time.Second, func() (err error) { fg, err = e.plat.ForegroundProcess(); return })
	var muted bool
	micErr := e.call(ctx, 2*time.Second, func() (err error) { muted, err = e.plat.MicMuted(); return })

	e.mu.Lock()
	e.songTick++
	askSong := e.songTick%2 == 1
	e.mu.Unlock()
	song, songErr := "", error(nil)
	if askSong {
		songErr = e.call(ctx, 2*time.Second, func() (err error) { song, _, err = e.plat.NowPlaying(); return })
	}

	cfg := e.store.Current()
	changed, profile, songChanged := false, false, false
	e.mu.Lock()
	if askSong && songErr == nil && song != e.song {
		e.song, songChanged = song, true
	}
	if micErr == nil {
		changed = changed || !e.micSupported || e.mic != muted
		e.mic, e.micSupported = muted, true
	} else if e.micSupported {
		e.micSupported = false
		changed = true
	}
	if fgErr == nil && fg != e.lastFg {
		e.lastFg = fg
		auto := matchProfile(cfg, fg)
		if auto != e.autoProfile {
			e.autoProfile = auto
			profile = true
			if auto != "" {
				e.log.Infof("Profil automatisch gewechselt: %s (%s)", auto, fg)
			}
		}
	}
	e.mu.Unlock()
	e.pollExtras(ctx)
	if profile {
		e.Reload()
	} else if songChanged {
		e.LiveChanged()
	} else if changed {
		e.Changed()
	}
}

func matchProfile(cfg *config.Config, fg string) string {
	if fg == "" {
		return ""
	}
	base := strings.ToLower(filepath.Base(strings.ReplaceAll(fg, `\`, "/")))
	for _, p := range cfg.Profiles {
		for _, m := range p.Match {
			if m != "" && strings.ToLower(strings.TrimSpace(m)) == base {
				return p.ID
			}
		}
	}
	return ""
}

// pushState meldet ein Zustandsereignis, wenn sich der Zustand geändert hat.
func (e *Engine) pushState() {
	_, sig := e.state()
	e.mu.Lock()
	if sig == e.lastStateSig {
		e.mu.Unlock()
		return
	}
	e.lastStateSig = sig
	e.mu.Unlock()
	e.notify(sender.KindState)
}

// call führt f mit Timeout aus (Plattformaufrufe kennen keinen Context).
func (e *Engine) call(ctx context.Context, d time.Duration, f func() error) error {
	ctx, cancel := context.WithTimeout(ctx, d)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				done <- fmt.Errorf("interner Fehler: %v", r)
			}
		}()
		done <- f()
	}()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// current liefert das aktuelle Profil und den Seitenindex (unter e.mu aufrufen).
func (e *Engine) current(cfg *config.Config) (*config.Profile, int) { return e.currentFor(cfg, "") }

// currentFor liefert Profil und Seite für einen Kumiki: weitere Kumikis zeigen ihr fest
// zugeordnetes Profil (leer = wie der Haupt-Kumiki) mit eigener Seitenposition.
func (e *Engine) currentFor(cfg *config.Config, dev string) (*config.Profile, int) {
	if dev != "" {
		if k := cfg.Kumiki(dev); k != nil {
			p := cfg.Profile(k.Profile)
			if p == nil {
				p, _ = e.currentFor(cfg, "")
			}
			idx := e.pageIdx[pageKey(dev, p.ID)]
			if idx < 0 || idx >= len(p.Pages) {
				idx = 0
			}
			return p, idx
		}
	}
	p := cfg.Profile(e.autoProfile)
	if p == nil {
		p = cfg.Profile(e.manualProfile)
	}
	if p == nil {
		p = cfg.Profile(cfg.ActiveProfile)
	}
	if p == nil {
		p = &cfg.Profiles[0]
	}
	idx := e.pageIdx[p.ID]
	if idx < 0 || idx >= len(p.Pages) {
		idx = 0
	}
	return p, idx
}

// pageKey: Schlüssel der Seitenposition je Kumiki und Profil.
func pageKey(dev, pid string) string {
	if dev == "" {
		return pid
	}
	return dev + "|" + pid
}

// devState ist der Zustand je Kumiki, der nur dort angezeigt werden soll.
type devState struct {
	fb     []int // [seite, zelle, 1|0] der letzten Taste
	fbAt   time.Time
	fbN    int // zählt Rückmeldungen (gleiche Werte → trotzdem neues Ereignis)
	jump   int // Zielseite der letzten Aktion „page“
	jumpAt time.Time
	jumpN  int // zählt Seitensprünge
}

// ds liefert den Zustand eines Kumiki (unter e.mu).
func (e *Engine) ds(dev string) *devState {
	if e.devs == nil {
		e.devs = map[string]*devState{}
	}
	d := e.devs[dev]
	if d == nil {
		d = &devState{}
		e.devs[dev] = d
	}
	return d
}

type devCtxKey struct{}

func devOf(ctx context.Context) string { s, _ := ctx.Value(devCtxKey{}).(string); return s }

func histKey(dev string, seq int64) string { return dev + "#" + strconv.FormatInt(seq, 10) }

func btnKey(pid, pgid, bid string) string { return pid + "/" + pgid + "/" + bid }

// Cell liefert die Zellnummer (zeilenweise ab 1, Ankerzelle).
func Cell(pg *config.Page, b *config.Button) int { return b.Row*pg.Cols + b.Col + 1 }

func (e *Engine) setMsg(m string) {
	e.msg, e.msgAt = m, e.now()
	e.msgN++
}

// --- Gerät (Relais) ------------------------------------------------------------

// HandleRelay führt einen Tastendruck vom Kumiki aus (PROTOCOL.md §2). Passt seq nicht
// zum aktuellen Modell, wird nichts ausgeführt und „neu laden“ gesendet.
func (e *Engine) HandleRelay(p relay.Press) { e.HandlePress(p) }

// HandlePress führt einen Tastendruck aus (Relais oder local_post). Rückgabe: Kanal mit dem
// Ergebnis der Aktion, oder nil wenn nichts ausgeführt wurde (veraltetes Modell, leere Zelle).
func (e *Engine) HandlePress(p relay.Press) <-chan error { return e.HandlePressFrom("", p) }

// HandlePressFrom führt einen Tastendruck eines bestimmten Kumiki aus ("" = Haupt-Kumiki).
func (e *Engine) HandlePressFrom(dev string, p relay.Press) <-chan error {
	if e.onRelayed != nil {
		e.onRelayed()
	}
	cfg := e.store.Current()
	e.mu.Lock()
	if p.Seq != e.seq {
		h, known := e.hist[histKey(dev, p.Seq)]
		e.mu.Unlock()
		e.notify(sender.KindReload)
		// Das Widget zeigt noch ein älteres Modell (z. B. nach Speichern oder Profilwechsel).
		// Gibt es die Taste von damals noch, wird sie trotzdem ausgeführt.
		if known && p.Page >= 0 && p.Page < len(h.pages) {
			if bid, ok := h.pages[p.Page].cells[p.Cell]; ok {
				if prof := cfg.Profile(h.prof); prof != nil {
					if pi := prof.PageIndex(h.pages[p.Page].id); pi >= 0 {
						for _, b := range prof.Pages[pi].Buttons {
							if b.ID == bid {
								e.log.Infof("Tastendruck auf älterem Modell (seq %d): Taste %q ausgeführt, Kumiki lädt neu", p.Seq, bid)
								return e.trigger(dev, prof.ID, prof.Pages[pi].ID, b, []int{p.Page, p.Cell})
							}
						}
					}
				}
			}
		}
		e.log.Infof("Tastendruck auf veraltetem Modell (seq %d) ignoriert – Taste gibt es nicht mehr, Kumiki lädt neu", p.Seq)
		return nil
	}
	prof, _ := e.currentFor(cfg, dev)
	if p.Page < 0 || p.Page >= len(prof.Pages) {
		e.mu.Unlock()
		e.notify(sender.KindReload)
		return nil
	}
	e.pageIdx[pageKey(dev, prof.ID)] = p.Page // Seite, die das Widget gerade zeigt
	pg := &prof.Pages[p.Page]
	var btn *config.Button
	for i := range pg.Buttons {
		if Cell(pg, &pg.Buttons[i]) == p.Cell {
			btn = &pg.Buttons[i]
			break
		}
	}
	e.mu.Unlock()
	if btn == nil {
		return nil // leere Zelle
	}
	return e.trigger(dev, prof.ID, pg.ID, *btn, []int{p.Page, p.Cell})
}

// --- UI ----------------------------------------------------------------------

// PressButton führt eine Taste aus der UI aus (wartet bis zu 15 s auf das Ergebnis).
func (e *Engine) PressButton(pid, pgid, bid string) (ok bool, msg string, err error) {
	cfg := e.store.Current()
	p := cfg.Profile(pid)
	if p == nil {
		return false, "", fmt.Errorf("Profil %q gibt es nicht", pid)
	}
	i := p.PageIndex(pgid)
	if i < 0 {
		return false, "", fmt.Errorf("Seite %q gibt es nicht", pgid)
	}
	pg := &p.Pages[i]
	for _, b := range pg.Buttons {
		if b.ID == bid {
			b.Confirm = false // in der UI ist der Klick bereits bewusst
			done := e.trigger("", pid, pgid, b, []int{i, Cell(pg, &b)})
			t := time.NewTimer(15 * time.Second)
			defer t.Stop()
			select {
			case r := <-done:
				if r != nil {
					return false, shortMsg(r), nil
				}
				return true, "", nil
			case <-t.C:
				return true, "läuft noch", nil
			}
		}
	}
	return false, "", fmt.Errorf("Taste %q gibt es nicht", bid)
}

// SetPage setzt Profil und Seite (aus der UI). Ein automatisch gewähltes Profil wird
// bis zum nächsten Wechsel des Vordergrundprozesses übersteuert.
func (e *Engine) SetPage(pid, pgid string) error {
	cfg := e.store.Current()
	p := cfg.Profile(pid)
	if p == nil {
		return fmt.Errorf("Profil %q gibt es nicht", pid)
	}
	i := p.PageIndex(pgid)
	if i < 0 {
		return fmt.Errorf("Seite %q gibt es nicht", pgid)
	}
	e.mu.Lock()
	cur, _ := e.current(cfg)
	same := cur.ID == pid
	e.manualProfile, e.autoProfile = pid, ""
	e.pageIdx[pid] = i
	d := e.ds("")
	d.jump, d.jumpAt = i, e.now()
	d.jumpN++
	e.mu.Unlock()
	if same { // gleiches Profil: nur springen (Zustandsereignis + Modellfeld j/jn)
		e.notify(sender.KindState)
		e.Changed()
		return nil
	}
	e.Reload()
	return nil
}

// Status ist der Engine-Teil von /api/status.
type Status struct {
	ActiveProfile string
	PageProfile   string
	PageIndex     int
	MicMuted      bool
	MicSupported  bool
	Song          string // Spotify: „Künstler - Titel“ ("" = nichts läuft)
}

// Status liefert den aktuellen Zustand.
func (e *Engine) Status() Status {
	cfg := e.store.Current()
	e.mu.Lock()
	defer e.mu.Unlock()
	p, idx := e.current(cfg)
	return Status{ActiveProfile: p.ID, PageProfile: p.ID, PageIndex: idx,
		MicMuted: e.mic, MicSupported: e.micSupported, Song: e.song}
}

// --- Ausführung --------------------------------------------------------------

// trigger startet die Aktionen einer Taste. fb = [seite, zelle] für die Rückmeldung.
// Der Kanal liefert genau einen Wert (nil = Erfolg bzw. nichts ausgeführt) und wird nie
// blockierend beschrieben.
func (e *Engine) trigger(dev, pid, pgid string, b config.Button, fb []int) <-chan error {
	done := make(chan error, 1)
	key := btnKey(pid, pgid, b.ID)
	now := e.now()

	e.mu.Lock()
	if b.Confirm {
		if e.confirmKey != key || now.Sub(e.confirmAt) > ConfirmWindow {
			e.confirmKey, e.confirmAt = key, now
			e.setMsg("Nochmal tippen!")
			e.mu.Unlock()
			done <- nil
			e.Changed()
			return done
		}
	}
	e.confirmKey = ""
	actions := b.Tap
	switch {
	case b.Mode == "toggle":
		if e.toggles[key] {
			actions = b.TapAlt
		}
		e.toggles[key] = !e.toggles[key]
	case b.Status == "toggle":
		e.toggles[key] = !e.toggles[key]
	}
	e.mu.Unlock()

	go func() {
		ctx, cancel := context.WithTimeout(context.WithValue(e.ctx, devCtxKey{}, dev), TotalRunBudget)
		defer cancel()
		err := e.runActions(ctx, pid, actions)
		e.mu.Lock()
		ok := 1
		if err != nil {
			ok = 0
			e.setMsg(shortMsg(err))
		}
		d := e.ds(dev)
		d.fb, d.fbAt = []int{fb[0], fb[1], ok}, e.now()
		d.fbN++
		e.mu.Unlock()
		done <- err
		e.Changed()
	}()
	return done
}

func (e *Engine) runActions(ctx context.Context, pid string, actions []config.Action) error {
	var first error
	for i, a := range actions {
		if a.Type == "delay" {
			ms := a.MS
			if ms > 10000 {
				ms = 10000
			}
			t := time.NewTimer(time.Duration(ms) * time.Millisecond)
			select {
			case <-ctx.Done():
				t.Stop()
				return ctx.Err()
			case <-t.C:
			}
			continue
		}
		actx, cancel := context.WithTimeout(ctx, ActionTimeout)
		err := e.runAction(actx, pid, a)
		cancel()
		if err != nil {
			e.log.Errorf("Aktion %d (%s) fehlgeschlagen: %v", i+1, a.Type, err)
			if first == nil {
				first = err
			}
		}
	}
	return first
}

// UnknownActionError: unbekannter Aktionstyp.
type UnknownActionError struct{ Type string }

func (u *UnknownActionError) Error() string { return fmt.Sprintf("unbekannter Aktionstyp %q", u.Type) }

// RunRemote führt eine von einem anderen PC gesendete Aktion auf diesem PC aus.
func (e *Engine) RunRemote(ctx context.Context, a config.Action) error {
	if !config.RemoteOK(a.Type) {
		return fmt.Errorf("Aktion %q kann nicht von einem anderen PC ausgelöst werden", a.Type)
	}
	a.PC, a.PCs = config.LocalPC, nil // nie weiterreichen, immer hier
	e.log.Infof("Aktion %s von einem anderen PC", a.Type)
	return e.runAction(ctx, "", a)
}

// runAction führt a auf allen Ziel-PCs aus (Profil-Standard pid, Auswahl an der Aktion).
// Mehrere Ziele laufen gleichzeitig; gemeldet wird der erste Fehler.
func (e *Engine) runAction(ctx context.Context, pid string, a config.Action) error {
	var prof *config.Profile
	if pid != "" {
		prof = e.store.Current().Profile(pid)
	}
	targets := a.Targets(prof)
	if len(targets) == 1 {
		return e.runOn(ctx, pid, targets[0], a)
	}
	errs := make(chan error, len(targets))
	for _, t := range targets {
		go func(t string) { errs <- e.runOn(ctx, pid, t, a) }(t)
	}
	var first error
	for range targets {
		if err := <-errs; err != nil {
			e.log.Errorf("Aktion %s: %v", a.Type, err)
			if first == nil {
				first = err
			}
		}
	}
	return first
}

// runOn führt a auf dem PC id aus ("" = dieser PC).
func (e *Engine) runOn(ctx context.Context, pid, id string, a config.Action) error {
	if id != "" {
		if e.remote == nil {
			return errors.New("Aktionen auf anderen PCs sind nicht verfügbar")
		}
		a.PC, a.PCs = "", nil // Ziel nie an den anderen PC weiterreichen
		return e.remote.Run(ctx, id, a)
	}
	return e.runLocal(ctx, pid, a)
}

func (e *Engine) runLocal(ctx context.Context, pid string, a config.Action) error {
	plat := func(f func() error) error { return e.call(ctx, ActionTimeout, f) }
	switch a.Type {
	case "hotkey":
		return plat(func() error { return e.plat.SendHotkey(a.Keys) })
	case "text":
		return plat(func() error { return e.plat.TypeText(a.Text) })
	case "launch":
		return plat(func() error { return e.plat.Launch(a.Path, a.Args) })
	case "spotify": // Spotify öffnen, wenn es nicht läuft – sonst Play/Pause
		return plat(func() error {
			if _, wins, err := e.plat.RunningApps(); err == nil {
				for _, w := range wins {
					if strings.EqualFold(w, "Spotify.exe") {
						return e.plat.MediaKey("playpause")
					}
				}
			}
			return e.plat.OpenURL("spotify:")
		})
	case "folder":
		return plat(func() error {
			if st, err := os.Stat(a.Path); err != nil || !st.IsDir() {
				return fmt.Errorf("Ordner %q nicht gefunden", a.Path)
			}
			return e.plat.Launch(a.Path, "")
		})
	case "url":
		return plat(func() error { return e.plat.OpenURL(a.URL) })
	case "media":
		return plat(func() error { return e.plat.MediaKey(a.Key) })
	case "run":
		return plat(func() error {
			return e.plat.RunCommand(a.Cmd, platform.RunOpts{Hidden: a.Hidden && !a.Keep, Keep: a.Keep, Limit: time.Duration(a.Value) * time.Minute})
		})
	case "mic.toggle", "mic.mute", "mic.unmute":
		var target bool
		err := plat(func() error {
			switch a.Type {
			case "mic.toggle":
				m, err := e.plat.MicMuted()
				if err != nil {
					return err
				}
				target = !m
			case "mic.mute":
				target = true
			}
			return e.plat.SetMicMuted(target)
		})
		if err == nil {
			e.mu.Lock()
			e.mic, e.micSupported = target, true
			e.mu.Unlock()
		}
		return err
	case "obs.scene", "obs.stream", "obs.record", "obs.source":
		if e.obs == nil {
			return obs.ErrNotConnected
		}
		switch a.Type {
		case "obs.scene":
			return e.obs.SetScene(ctx, a.Scene)
		case "obs.stream":
			return e.obs.Stream(ctx, a.Do)
		case "obs.record":
			return e.obs.Record(ctx, a.Do)
		default:
			return e.obs.Source(ctx, a.Scene, a.Source, a.Do)
		}
	case "obs.replay", "obs.vcam", "obs.studio", "obs.mute":
		if e.obs == nil {
			return obs.ErrNotConnected
		}
		return e.obsExtra(ctx, a)
	case "volume":
		err := plat(func() error { return e.plat.SetVolume(a.Path, a.Do, a.Value) })
		if err == nil {
			e.refreshVolumes(true)
		}
		return err
	case "focus":
		var ok bool
		err := plat(func() (err error) { ok, err = e.plat.FocusWindow(a.Path); return })
		if err == nil && !ok {
			if strings.ContainsAny(a.Path, `\/`) { // nicht offen → starten
				return plat(func() error { return e.plat.Launch(a.Path, a.Args) })
			}
			return fmt.Errorf("%s ist nicht geöffnet", a.Path)
		}
		return err
	case "timer":
		e.timerAction(a)
		return nil
	case "ha.service":
		if e.ha == nil {
			return ha.ErrDisabled
		}
		return e.ha.CallService(ctx, a.Domain, a.Service, a.Entity, a.Data)
	case "http":
		return e.doHTTP(ctx, a)
	case "page":
		return e.gotoPage(devOf(ctx), pid, a.To)
	case "profile":
		return e.setProfile(a.To)
	default:
		return &UnknownActionError{Type: a.Type}
	}
}

func (e *Engine) doHTTP(ctx context.Context, a config.Action) error {
	m := strings.ToUpper(a.Method)
	if m == "" {
		m = http.MethodGet
		if a.Body != "" {
			m = http.MethodPost
		}
	}
	var body io.Reader
	if a.Body != "" {
		body = strings.NewReader(a.Body)
	}
	req, err := http.NewRequestWithContext(ctx, m, a.URL, body)
	if err != nil {
		return err
	}
	for k, v := range a.Headers {
		req.Header.Set(k, v)
	}
	resp, err := e.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 400 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return nil
}

func (e *Engine) gotoPage(dev, pid, to string) error {
	cfg := e.store.Current()
	p := cfg.Profile(pid)
	if p == nil {
		return fmt.Errorf("Profil %q gibt es nicht", pid)
	}
	n := len(p.Pages)
	e.mu.Lock()
	cur := e.pageIdx[pageKey(dev, pid)]
	if cur < 0 || cur >= n {
		cur = 0
	}
	switch to {
	case "next":
		cur = (cur + 1) % n
	case "prev":
		cur = (cur - 1 + n) % n
	case "home":
		cur = 0
	default:
		i := p.PageIndex(to)
		if i < 0 {
			e.mu.Unlock()
			return fmt.Errorf("Seite %q gibt es nicht", to)
		}
		cur = i
	}
	e.pageIdx[pageKey(dev, pid)] = cur
	// Seitenwechsel per Taste: kein neues Modell nötig – das Zustandsereignis bzw. die
	// Antwort auf den Tastendruck trägt die Zielseite (j) mit Zähler (jn).
	d := e.ds(dev)
	d.jump, d.jumpAt = cur, e.now()
	d.jumpN++
	e.mu.Unlock()
	e.notify(sender.KindState)
	return nil
}

func (e *Engine) setProfile(id string) error {
	if e.store.Current().Profile(id) == nil {
		return fmt.Errorf("Profil %q gibt es nicht", id)
	}
	e.mu.Lock()
	e.manualProfile, e.autoProfile = id, ""
	e.mu.Unlock()
	e.Reload()
	return nil
}

// shortMsg macht aus einem Fehler eine Rückmeldung ≤ 24 Zeichen für das Gerät.
func shortMsg(err error) string {
	var ua *UnknownActionError
	switch {
	case err == nil:
		return ""
	case errors.Is(err, obs.ErrNotConnected):
		return "OBS nicht erreichbar"
	case errors.Is(err, ha.ErrDisabled):
		return "HA nicht aktiviert"
	case errors.Is(err, ha.ErrUnreachable):
		return "HA nicht erreichbar"
	case errors.Is(err, platform.ErrUnsupported):
		return "Nicht unterstützt"
	case errors.Is(err, context.DeadlineExceeded):
		return "Zeitüberschreitung"
	case errors.As(err, &ua):
		return "Unbekannte Aktion"
	case strings.HasPrefix(err.Error(), "OBS"):
		return "OBS-Fehler"
	case strings.HasPrefix(err.Error(), "Home Assistant"):
		return "HA-Fehler"
	}
	return "Aktion fehlgeschlagen"
}

// modelSig fasst die Teile der Konfiguration zusammen, die das Gerätemodell bestimmen.
func modelSig(cfg *config.Config) string {
	b, _ := json.Marshal(struct {
		P  []config.Profile
		A  string
		T  config.Theme
		CS bool
		HK bool
	}{cfg.Profiles, cfg.ActiveProfile, cfg.Theme, cfg.General.ClickSound, cfg.General.Portrait})
	return string(b)
}
