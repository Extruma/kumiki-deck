// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/extruma/kumiki-deck/internal/config"
	"github.com/extruma/kumiki-deck/internal/obs"
	"github.com/extruma/kumiki-deck/internal/platform"
	"github.com/extruma/kumiki-deck/internal/relay"
	"github.com/extruma/kumiki-deck/internal/twitch"
	"github.com/extruma/kumiki-deck/internal/youtube"
)

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) Now() time.Time      { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) Add(d time.Duration) { c.mu.Lock(); c.t = c.t.Add(d); c.mu.Unlock() }

type fakeOBS struct {
	mu    sync.Mutex
	st    obs.State
	calls []string
}

func (f *fakeOBS) State() obs.State { f.mu.Lock(); defer f.mu.Unlock(); return f.st }
func (f *fakeOBS) rec(s string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.st.Connected {
		return obs.ErrNotConnected
	}
	f.calls = append(f.calls, s)
	return nil
}
func (f *fakeOBS) SetScene(_ context.Context, s string) error {
	if err := f.rec("scene " + s); err != nil {
		return err
	}
	f.mu.Lock()
	f.st.Scene = s
	f.mu.Unlock()
	return nil
}
func (f *fakeOBS) Request(_ context.Context, typ string, data any) (json.RawMessage, error) {
	b, _ := json.Marshal(data)
	if err := f.rec(typ + " " + string(b)); err != nil {
		return nil, err
	}
	if typ == "GetStudioModeEnabled" {
		return json.RawMessage(`{"studioModeEnabled":true}`), nil
	}
	return json.RawMessage(`{}`), nil
}
func (f *fakeOBS) Stream(_ context.Context, do string) error { return f.rec("stream " + do) }
func (f *fakeOBS) Record(_ context.Context, do string) error { return f.rec("record " + do) }
func (f *fakeOBS) Source(_ context.Context, sc, so, do string) error {
	return f.rec("source " + sc + "/" + so + " " + do)
}

type recNotifier struct {
	mu    sync.Mutex
	kinds []string
}

func (r *recNotifier) Notify(k string) { r.mu.Lock(); r.kinds = append(r.kinds, k); r.mu.Unlock() }
func (r *recNotifier) count(k string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, x := range r.kinds {
		if x == k {
			n++
		}
	}
	return n
}

func setup(t *testing.T, mod func(c *config.Config)) (*Engine, *platform.Fake, *fakeOBS, *clock) {
	t.Helper()
	c := config.Default()
	c.Device.Token = strings.Repeat("a", 32)
	if mod != nil {
		mod(c)
	}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	st := config.NewMemStore("", c)
	pf := &platform.Fake{}
	o := &fakeOBS{}
	ck := &clock{t: time.Date(2026, 12, 3, 14, 5, 0, 0, time.Local)}
	e := New(Options{Store: st, Platform: pf, OBS: o, Now: ck.Now, Notifier: &recNotifier{}})
	return e, pf, o, ck
}

func decode(t *testing.T, b []byte) Model {
	t.Helper()
	var m Model
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func notifier(e *Engine) *recNotifier { return e.notifier.(*recNotifier) }

// stateOf liefert das aktuelle Zustandsereignis als Struktur.
type stateEv struct {
	K string
	Q int64
	M int
	L int
	R int
	O map[string]string
	F []int
	X string
}

func stateOf(t *testing.T, e *Engine) stateEv {
	t.Helper()
	var s stateEv
	v := e.SenderValue("st")
	if len(v) > 384 {
		t.Fatalf("Zustand zu groß: %d", len(v))
	}
	if err := json.Unmarshal([]byte(v), &s); err != nil {
		t.Fatal(err, v)
	}
	return s
}

// press simuliert einen Relais-Tastendruck auf der aktuellen seq und wartet auf die Rückmeldung.
func press(t *testing.T, e *Engine, page, cell int) stateEv {
	t.Helper()
	e.mu.Lock()
	before := e.ds("").fbN
	e.mu.Unlock()
	e.HandleRelay(relay.Press{Seq: e.Seq(), Page: page, Cell: cell, ID: 1})
	deadline := time.Now().Add(500 * time.Millisecond)
	for {
		e.mu.Lock()
		n := e.ds("").fbN
		e.mu.Unlock()
		if n != before {
			break
		}
		if time.Now().After(deadline) {
			break // z. B. Bestätigung nötig oder leere Zelle
		}
		time.Sleep(2 * time.Millisecond)
	}
	return stateOf(t, e)
}

func TestModelShape(t *testing.T) {
	e, _, _, _ := setup(t, func(c *config.Config) {
		c.Profiles[0].Pages[0].Buttons[3].Style.Label = "Überlänge-Beschriftung"
		c.Profiles[0].Pages[0].Buttons = c.Profiles[0].Pages[0].Buttons[:7] // b8 weg
		c.Profiles[0].Pages[0].Buttons[6].ColSpan = 2                       // b7 über 2 Spalten
		c.Profiles[0].Pages[1].Buttons[2].Style.ShowLabel = false           // Licht ohne Label
	})
	b := e.Model()
	if len(b) > MaxModelBytes {
		t.Fatalf("Modell zu groß: %d", len(b))
	}
	var m Model
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	if m.V != 2 || m.Seq != e.Seq() || m.Pg != 0 || m.Ac != "F57A1F" || m.Snd != 1 || len(m.Pages) != 2 {
		t.Fatalf("Kopf falsch: %+v", m)
	}
	p0, p1 := m.Pages[0], m.Pages[1]
	if p0.N != "Streaming" || p0.R != 2 || p0.C != 4 || len(p0.B) != 7 || p1.N != "Home Office" || p1.C != 3 || p0.Budget != nil {
		t.Fatalf("Seiten: %+v", m.Pages)
	}
	if p0.B[3].L != "Überlänge-Be" || p0.B[3].N != 4 || p0.B[4].N != 5 || p0.B[4].Y != 1 || p0.B[6].W != 2 {
		t.Errorf("Tasten: %+v", p0.B)
	}
	mic := p0.B[0]
	if mic.L != "Mikro" || mic.I != "mic" || mic.Ol != "Stumm" || mic.Oi != "mic-off" || mic.Obg != "E5484D" || mic.Ofg != "" || mic.On != 0 {
		t.Errorf("Mikro: %+v", mic)
	}
	// Licht: an = schwarze Schrift → Glyphe in 1E1E24 als eigene Variante
	light := p1.B[2]
	if light.L != "" || light.Ol != "" || light.I != "light" || light.Oi != "light.1E1E24" || light.Ofg != "1E1E24" {
		t.Errorf("Licht: %+v", light)
	}
	if s := m.Icons["light.1E1E24"]; len(s.D) != 16 || s.P[0] != "1E1E24" {
		t.Errorf("Variante fehlt: %+v", s)
	}
	// Symbole dedupliziert: mic kommt auf beiden Seiten vor, steht aber einmal in icons
	if s := m.Icons["mic"]; len(s.D) != 16 || len(s.P) != 1 || s.P[0] != "FFFFFF" {
		t.Errorf("mic: %+v", s)
	}
	if !strings.HasPrefix(string(b), `{"v":2,"seq":`) || !strings.Contains(string(b), `"b":[{"n":1,"x":0,"y":0,"w":1,"h":1,"l":"Mikro","i":"mic","bg":"30A46C","fg":"FFFFFF","on":0,"ol":"Stumm","oi":"mic-off","obg":"E5484D","ofg":""}`) {
		t.Errorf("JSON-Form: %s", b)
	}
	// seq ändert sich nicht beim Abrufen
	if decodeSeq(t, e.Model()) != m.Seq {
		t.Error("seq darf sich beim Abruf nicht ändern")
	}
	// UI-Modell mit Budget
	var mu Model
	json.Unmarshal(e.ModelUI(), &mu)
	if bud := mu.Pages[0].Budget; bud == nil || bud.Mode != "voll" || bud.Entries != config.StatusEntries+7*3 || bud.Pixels != 7*256 {
		t.Fatalf("Budget: %+v", bud)
	}
}

func decodeSeq(t *testing.T, b []byte) int64 {
	var m struct{ Seq int64 }
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m.Seq
}

func TestModelSizeLimit(t *testing.T) {
	e, _, _, _ := setup(t, func(c *config.Config) {
		base := c.Profiles[0].Pages[0]
		c.Profiles[0].Pages = nil
		n := 0
		for pi := 0; pi < 12; pi++ {
			pg := config.Page{ID: "p" + strconv.Itoa(pi), Name: "Seite " + strconv.Itoa(pi), Rows: 3, Cols: 5}
			for i := 0; i < 15; i++ {
				b := base.Buttons[0]
				b.ID, b.Row, b.Col = "b"+strconv.Itoa(i), i/5, i%5
				b.Style.FG = fmt.Sprintf("%06X", 0x100000+n*977) // jede Taste andere Farbe → eigene Variante
				n++
				pg.Buttons = append(pg.Buttons, b)
			}
			c.Profiles[0].Pages = append(c.Profiles[0].Pages, pg)
		}
	})
	b := e.Model()
	if len(b) > MaxModelBytes {
		t.Fatalf("Modell %d Bytes", len(b))
	}
	var m Model
	json.Unmarshal(b, &m)
	if len(m.Icons) != 0 || m.Pages[3].B[4].I != "" || len(m.Pages) != 12 {
		t.Fatalf("Symbole hätten wegfallen müssen: %d", len(m.Icons))
	}
	// Zustand bleibt ≤ 384 Bytes (o nur aktuelle Seite)
	s := stateOf(t, e)
	if len(s.O) == 0 {
		t.Fatal("o leer")
	}
}

func TestRelayPressMicFeedback(t *testing.T) {
	e, pf, _, _ := setup(t, nil)
	s := press(t, e, 0, 1)
	if got := pf.Calls(); len(got) != 1 || got[0] != "SetMicMuted true" {
		t.Fatalf("Aufrufe %v", got)
	}
	if s.K != "st" || s.Q != e.Seq() || s.M != 1 || s.O["0"] != "10000000" || s.O["1"] != "100000" || fmt.Sprint(s.F) != "[0 1 1]" {
		t.Fatalf("Zustand: %+v", s)
	}
	var m Model
	json.Unmarshal(e.Model(), &m)
	if m.Pages[0].B[0].On != 1 || m.St.M != 1 {
		t.Fatal("Modell kennt den Zustand nicht")
	}
	// Änderung erkannt → st gemeldet
	e.pushState()
	if notifier(e).count("st") != 1 {
		t.Fatal("st fehlt")
	}
	e.pushState()
	if notifier(e).count("st") != 1 {
		t.Fatal("st ohne Änderung")
	}
}

func TestRelaySeqMismatchAndEmptyCell(t *testing.T) {
	e, pf, _, _ := setup(t, nil)
	e.HandleRelay(relay.Press{Seq: e.Seq() - 1, Page: 0, Cell: 1, ID: 1})
	time.Sleep(20 * time.Millisecond)
	if len(pf.Calls()) != 0 || notifier(e).count("rl") != 1 {
		t.Fatalf("veraltete seq ausgeführt: %v rl=%d", pf.Calls(), notifier(e).count("rl"))
	}
	e.HandleRelay(relay.Press{Seq: e.Seq(), Page: 5, Cell: 1, ID: 2}) // Seite gibt es nicht
	e.HandleRelay(relay.Press{Seq: e.Seq(), Page: 1, Cell: 9, ID: 3}) // leere Zelle (2×3)
	time.Sleep(20 * time.Millisecond)
	if len(pf.Calls()) != 0 || notifier(e).count("rl") != 2 {
		t.Fatalf("%v", pf.Calls())
	}
}

func TestPagesConfirmReload(t *testing.T) {
	e, pf, _, ck := setup(t, nil)
	seq0 := e.Seq()
	press(t, e, 0, 8) // Aktion page next
	if e.Seq() != seq0 {
		t.Fatal("Seitenwechsel darf kein neues Modell erzwingen")
	}
	var st map[string]any
	if json.Unmarshal([]byte(e.SenderValue("st")), &st) != nil || st["j"] != float64(1) || st["jn"] != float64(1) {
		t.Fatalf("Zustand ohne Seitensprung: %s", e.SenderValue("st"))
	}
	var m Model
	json.Unmarshal(e.Model(), &m)
	if m.Pg != 1 {
		t.Fatalf("pg %d", m.Pg)
	}
	// Sperren (Seite 1, Zelle 5) braucht Bestätigung
	s := press(t, e, 1, 5)
	if len(pf.Calls()) != 0 || s.X != "Nochmal tippen!" {
		t.Fatalf("Bestätigung fehlt: %v %+v", pf.Calls(), s)
	}
	ck.Add(500 * time.Millisecond)
	s = press(t, e, 1, 5)
	if c := pf.Calls(); len(c) != 1 || !strings.HasPrefix(c[0], "RunCommand rundll32.exe") || fmt.Sprint(s.F) != "[1 5 1]" {
		t.Fatalf("nach Bestätigung: %v %+v", c, s)
	}
	// zu langsam → erneut Bestätigung
	pf.ResetCalls()
	ck.Add(3 * time.Second)
	press(t, e, 1, 5)
	ck.Add(3 * time.Second)
	press(t, e, 1, 5)
	if len(pf.Calls()) != 0 {
		t.Fatal("Bestätigung nach Ablauf")
	}
	// Konfigänderung → neue seq + rl
	seq1, rl := e.Seq(), notifier(e).count("rl")
	if _, err := e.store.Update(func(c *config.Config) error { c.Theme.Accent = "112233"; return nil }); err != nil {
		t.Fatal(err)
	}
	if e.Seq() <= seq1 || notifier(e).count("rl") != rl+1 {
		t.Fatal("Konfigänderung ohne rl")
	}
	json.Unmarshal(e.Model(), &m)
	if m.Ac != "112233" {
		t.Fatal("ac")
	}
}

func TestOBSErrorsAndStatus(t *testing.T) {
	e, _, o, ck := setup(t, nil)
	s := press(t, e, 0, 5) // Szene Kamera, OBS getrennt
	if fmt.Sprint(s.F) != "[0 5 0]" || s.X != "OBS nicht erreichbar" {
		t.Fatalf("Fehler-Rückmeldung: %+v", s)
	}
	ck.Add(6 * time.Second)
	if s := stateOf(t, e); s.F != nil || s.X != "" {
		t.Fatalf("f/x laufen nicht ab: %+v", s)
	}
	o.mu.Lock()
	o.st = obs.State{Connected: true, Streaming: true}
	o.mu.Unlock()
	s = press(t, e, 0, 5)
	if s.O["0"] != "01001000" || s.L != 1 || s.X != "" || fmt.Sprint(s.F) != "[0 5 1]" {
		t.Fatalf("Status: %+v", s)
	}
}

func TestToggleMultiDelayUnknown(t *testing.T) {
	e, pf, _, _ := setup(t, func(c *config.Config) {
		b := &c.Profiles[0].Pages[0].Buttons[3]
		b.Mode = "toggle"
		b.Tap = []config.Action{{Type: "hotkey", Keys: "f13"}, {Type: "delay", MS: 20}, {Type: "text", Text: "Hallo ✓"}}
		b.TapAlt = []config.Action{{Type: "hotkey", Keys: "f14"}}
		b.On = config.OnStyle{Label: "An"}
	})
	if s := press(t, e, 0, 4); s.O["0"][3] != '1' {
		t.Fatalf("Toggle an: %+v", s)
	}
	if s := press(t, e, 0, 4); s.O["0"][3] != '0' {
		t.Fatal("Toggle aus")
	}
	want := []string{"SendHotkey f13", "TypeText Hallo ✓", "SendHotkey f14"}
	if got := pf.Calls(); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("Aufrufe %v", got)
	}
	// unbekannter Typ: Rest läuft weiter (Konfig-Validierung umgangen)
	pf.ResetCalls()
	err := e.runActions(context.Background(), "standard", []config.Action{{Type: "quatsch"}, {Type: "media", Key: "next"}})
	if err == nil || shortMsg(err) != "Unbekannte Aktion" {
		t.Fatalf("Fehler erwartet: %v", err)
	}
	if c := pf.Calls(); len(c) != 1 || c[0] != "MediaKey next" {
		t.Fatalf("Rest lief nicht: %v", c)
	}
}

func TestPlatformErrorAndUI(t *testing.T) {
	e, pf, _, _ := setup(t, nil)
	pf.SetErr(platform.ErrUnsupported)
	ok, msg, err := e.PressButton("standard", "p2", "b2")
	if err != nil || ok || msg != "Nicht unterstützt" {
		t.Fatalf("%v %q %v", ok, msg, err)
	}
	if s := stateOf(t, e); fmt.Sprint(s.F) != "[1 2 0]" {
		t.Fatalf("Rückmeldung aus der UI: %+v", s)
	}
	pf.SetErr(nil)
	ok, _, err = e.PressButton("standard", "p2", "b5") // confirm in UI nicht nötig
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	if _, _, err := e.PressButton("standard", "p2", "nix"); err == nil {
		t.Fatal("unbekannte Taste")
	}
	seq := e.Seq()
	if err := e.SetPage("standard", "p2"); err != nil {
		t.Fatal(err)
	}
	// gleiches Profil: Seitensprung ohne neues Modell, Ziel im Modell (j/jn)
	if s := e.Status(); s.PageIndex != 1 || s.ActiveProfile != "standard" || e.Seq() != seq {
		t.Fatalf("%+v", s)
	}
	if m := decode(t, e.Model()); m.J != 1 || m.JN < 1 {
		t.Fatalf("Modell ohne Sprung: j=%d jn=%d", m.J, m.JN)
	}
}

func TestAutoProfile(t *testing.T) {
	PollInterval = 10 * time.Millisecond
	defer func() { PollInterval = time.Second }()
	e, pf, _, _ := setup(t, func(c *config.Config) {
		p := c.Profiles[0]
		p.ID, p.Name, p.Match = "obs", "OBS", []string{"obs64.exe"}
		p.Pages = p.Pages[1:]
		c.Profiles = append(c.Profiles, p)
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go e.Run(ctx)
	pf.SetForeground(`C:\Program Files\obs-studio\bin\64bit\OBS64.exe`)
	deadline := time.Now().Add(2 * time.Second)
	for e.Status().ActiveProfile != "obs" {
		if time.Now().After(deadline) {
			t.Fatal("kein automatischer Profilwechsel")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if notifier(e).count("rl") < 2 { // Start + Profilwechsel
		t.Fatal("Profilwechsel ohne rl")
	}
	pf.SetForeground("notepad.exe")
	for e.Status().ActiveProfile != "standard" {
		if time.Now().After(deadline) {
			t.Fatal("kein Zurückwechseln")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// Tipp auf einem älteren, aber ausgelieferten Modell: Taste existiert noch → wird ausgeführt.
func TestPressOnOlderModel(t *testing.T) {
	e, pf, _, _ := setup(t, nil)
	e.Model() // Widget holt Modell
	old := e.Seq()
	time.Sleep(2 * time.Millisecond)
	e.Reload() // z. B. Konfig gespeichert
	if e.Seq() == old {
		t.Fatal("seq unverändert")
	}
	done := e.HandlePress(relay.Press{Seq: old, Page: 0, Cell: 1, ID: 1})
	if done == nil {
		t.Fatal("Taste auf älterem Modell nicht ausgeführt")
	}
	<-done
	if len(pf.Calls()) == 0 {
		t.Fatal("keine Aktion")
	}
	if e.HandlePress(relay.Press{Seq: 12345, Page: 0, Cell: 1, ID: 2}) != nil {
		t.Fatal("unbekannte seq darf nichts ausführen")
	}
}

// Änderungen ohne Einfluss auf die Tasten (Relais, Sender, OBS-Zugang) erzeugen kein neues Modell.
func TestNoReloadForNonModelConfig(t *testing.T) {
	e, _, _, ck := setup(t, nil)
	seq := e.Seq()
	ck.t = ck.t.Add(time.Second)
	if _, err := e.store.Update(func(c *config.Config) error {
		c.Relay.Enabled = !c.Relay.Enabled
		c.Integrations.OBS.Password = "x"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	if e.Seq() != seq {
		t.Fatal("Relais-Änderung hat ein neues Modell erzeugt")
	}
	ck.t = ck.t.Add(time.Second)
	if _, err := e.store.Update(func(c *config.Config) error { c.Profiles[0].Pages[0].Name = "Neu"; return nil }); err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	if e.Seq() == seq {
		t.Fatal("Tastenänderung ohne neues Modell")
	}
}

type fakeTwitch struct {
	mu sync.Mutex
	s  map[string]twitch.Stream
}

func (f *fakeTwitch) Stream(l string) (twitch.Stream, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	s, ok := f.s[l]
	return s, ok
}

func TestTwitchStatusAndViewers(t *testing.T) {
	e, _, _, _ := setup(t, func(c *config.Config) {
		b := &c.Profiles[0].Pages[0].Buttons[0]
		b.Status = "twitch.live:gronkh"
		b.Style.Label = "gronkh"
		b.On.Label = "{viewers}"
	})
	ft := &fakeTwitch{s: map[string]twitch.Stream{}}
	e.twitch = ft
	m := decode(t, e.Model())
	if b := m.Pages[0].B[0]; b.On != 0 || b.Ol != "…" || b.L != "gronkh" {
		t.Fatalf("unbekannt: %+v", b)
	}
	ft.s["gronkh"] = twitch.Stream{Live: true, Viewers: 4321}
	seq := e.Seq()
	e.LiveChanged()
	if e.Seq() == seq {
		t.Fatal("geändertes {viewers}-Label muss das Modell neu laden")
	}
	m = decode(t, e.Model())
	if b := m.Pages[0].B[0]; b.On != 1 || b.Ol != "4,3k" {
		t.Fatalf("live: %+v", b)
	}
	seq = e.Seq()
	e.LiveChanged() // gleiche Zahl → kein Neuladen
	if e.Seq() != seq {
		t.Fatal("unverändertes Label darf nicht neu laden")
	}
}

type fakeYT struct{ s map[string]youtube.Stream }

func (f *fakeYT) Stream(c string) (youtube.Stream, bool) { s, ok := f.s[c]; return s, ok }

func TestYouTubeStatus(t *testing.T) {
	e, _, _, _ := setup(t, func(c *config.Config) {
		b := &c.Profiles[0].Pages[0].Buttons[0]
		b.Status = "youtube.live:@gronkh"
		b.On.Label = "YT {viewers}"
	})
	e.youtube = &fakeYT{s: map[string]youtube.Stream{"@gronkh": {Live: true, Viewers: 870}}}
	m := decode(t, e.Model())
	if b := m.Pages[0].B[0]; b.On != 1 || b.Ol != "YT 870" {
		t.Fatalf("%+v", b)
	}
}

func TestSpotifySong(t *testing.T) {
	e, pf, _, _ := setup(t, func(c *config.Config) {
		b := &c.Profiles[0].Pages[0].Buttons[0]
		b.Status = "spotify.playing"
		b.Style.Label = "Spotify"
		b.On.Label = "{title}"
		b2 := &c.Profiles[0].Pages[0].Buttons[1]
		b2.Status = ""
		b2.Style.Label = "{artist}"
	})
	pf.SetSong("Daft Punk - One More Time")
	seq := e.Seq()
	e.poll(context.Background())
	if e.Seq() == seq {
		t.Fatal("neuer Titel muss das Modell neu laden")
	}
	m := decode(t, e.Model())
	if b := m.Pages[0].B[0]; b.On != 1 || b.Ol != "One More Time" {
		t.Fatalf("%+v", b)
	}
	if b := m.Pages[0].B[1]; b.L != "Daft Punk" {
		t.Fatalf("%+v", b)
	}
	pf.SetSong("")
	e.poll(context.Background()) // Abfrage nur jeden 2. Takt
	e.poll(context.Background())
	m = decode(t, e.Model())
	if b := m.Pages[0].B[0]; b.On != 0 {
		t.Fatalf("pausiert: %+v", b)
	}
}

func TestHideIconTwoLinesScroll(t *testing.T) {
	e, pf, _, _ := setup(t, func(c *config.Config) {
		b := &c.Profiles[0].Pages[0].Buttons[0]
		b.Status = "spotify.playing"
		b.Style.HideIcon = true
		b.Style.Scroll = 40
		b.On.Label, b.On.Label2 = "{artist}", "{title}"
		b2 := &c.Profiles[0].Pages[0].Buttons[1]
		b2.Style.Label, b2.Style.Label2 = "A", "B" // mit Symbol → eine Zeile
	})
	pf.SetSong("Daft Punk - One More Time")
	e.poll(context.Background())
	m := decode(t, e.Model())
	b := m.Pages[0].B[0]
	if b.I != "" || b.Oi != "" || b.Ol != "Daft Punk\nOne More Time" || b.Sp != 40 {
		t.Fatalf("%+v", b)
	}
	if b2 := m.Pages[0].B[1]; b2.L != "A\nB" {
		t.Fatalf("%+v", b2)
	}
}

type fakeHAv struct{}

func (fakeHAv) OnState(string) (bool, bool) { return false, false }
func (fakeHAv) Value(e string) (string, bool) {
	if e == "sensor.temp" {
		return "21.5 °C", true
	}
	return "", false
}
func (fakeHAv) CallService(context.Context, string, string, string, map[string]any) error { return nil }

func TestExtrasPlaceholders(t *testing.T) {
	SlowReload = 0
	defer func() { SlowReload = 10 * time.Second }()
	e, pf, o, ck := setup(t, func(c *config.Config) {
		bs := c.Profiles[0].Pages[0].Buttons
		bs[0].Style.Label = "CPU {cpu}"
		bs[1].Style.Label = "{ha:sensor.temp}"
		bs[2].Style.Label = "Vol {volume:spotify.exe}"
		bs[3].Style.Label = "{timer}"
		bs[3].Status = "timer.running"
		bs[4].Style.Label = "{uptime}"
	})
	e.ha = fakeHAv{}
	pf.SetStats(42, 60)
	o.mu.Lock()
	o.st = obs.State{Connected: true, Streaming: true, StreamSince: ck.Now().Add(-65 * time.Minute).UnixMilli()}
	o.mu.Unlock()
	if err := e.runAction(context.Background(), "standard", config.Action{Type: "timer", Do: "toggle", Value: 300}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 4; i++ {
		e.poll(context.Background())
	}
	m := decode(t, e.Model())
	got := []string{}
	for _, b := range m.Pages[0].B[:5] {
		got = append(got, b.L)
	}
	want := []string{"CPU 40 %", "21.5 °C", "Vol 50 %", "5 min", "1:05 h"}
	if got[0] != "CPU 42 %" || got[1] != want[1] || got[2] != want[2] || got[3] != want[3] || got[4] != want[4] {
		t.Fatalf("%q", got)
	}
	if b := m.Pages[0].B[3]; b.On != 1 {
		t.Fatal("timer.running muss an sein")
	}
	ck.Add(301 * time.Second)
	e.poll(context.Background())
	if b := decode(t, e.Model()).Pages[0].B[3]; b.On != 0 || b.L != "–" {
		t.Fatalf("Timer abgelaufen: %+v", b)
	}
	// Aktionen
	ctx := context.Background()
	for _, a := range []config.Action{
		{Type: "volume", Path: "Spotify.exe", Do: "up", Value: 10},
		{Type: "focus", Path: "Spotify.exe"},
		{Type: "obs.replay", Do: "save"},
		{Type: "obs.vcam", Do: "toggle"},
		{Type: "obs.studio", Do: "toggle"},
		{Type: "obs.mute", Source: "Mic/Aux", Do: "toggle"},
	} {
		if err := e.runAction(ctx, "standard", a); err != nil {
			t.Fatalf("%s: %v", a.Type, err)
		}
	}
	calls := strings.Join(o.calls, ";")
	for _, w := range []string{"SaveReplayBuffer", "ToggleVirtualCam", `SetStudioModeEnabled {"studioModeEnabled":false}`, `ToggleInputMute {"inputName":"Mic/Aux"}`} {
		if !strings.Contains(calls, w) {
			t.Fatalf("fehlt %s in %s", w, calls)
		}
	}
	if v, _ := pf.Volume("Spotify.exe"); v != 60 {
		t.Fatalf("Lautstärke %d", v)
	}
}

func TestBrTag(t *testing.T) {
	e, _, _, _ := setup(t, func(c *config.Config) {
		bs := c.Profiles[0].Pages[0].Buttons
		bs[0].Style.HideIcon = true
		bs[0].Style.Label = "Szene{br}Gaming"
		bs[1].Style.Label = "Licht{br}Büro{br}an{br}3{br}zu viel" // auch mit Symbol, höchstens 4 Zeilen
	})
	m := decode(t, e.Model())
	if b := m.Pages[0].B[0]; b.L != "Szene\nGaming" {
		t.Fatalf("%+v", b)
	}
	if b := m.Pages[0].B[1]; b.L != "Licht\nBüro\nan\n3" {
		t.Fatalf("%+v", b)
	}
}

// Weiterer Kumiki mit festem Profil: eigenes Modell, eigene Tastendrücke.
func TestMultiKumiki(t *testing.T) {
	e, _, o, _ := setup(t, func(c *config.Config) {
		p := c.Profiles[0]
		p.ID, p.Name = "buero", "Büro"
		p.Pages = append([]config.Page{}, p.Pages[1:]...)
		c.Profiles = append(c.Profiles, p)
		c.Kumikis = []config.Kumiki{{ID: "k2", Name: "Büro", IP: "192.168.1.50", Profile: "buero"}}
	})
	o.st.Connected = true
	main, extra := decode(t, e.Model()), decode(t, e.ModelFor("k2"))
	if main.Pn == extra.Pn || extra.Pn != "Büro" {
		t.Fatalf("Profilnamen: %q / %q", main.Pn, extra.Pn)
	}
	if len(extra.Pages) != len(main.Pages)-1 {
		t.Fatalf("Seiten: %d / %d", len(main.Pages), len(extra.Pages))
	}
	// Unbekannter Kumiki → Hauptmodell
	if decode(t, e.ModelFor("kx")).Pn != main.Pn {
		t.Fatal("unbekannter Kumiki bekommt nicht das Hauptmodell")
	}
	// Drücken auf dem weiteren Kumiki führt dessen Taste aus
	if len(extra.Pages[0].B) == 0 {
		t.Skip("Standardprofil ohne Tasten auf Seite 2")
	}
	cell := extra.Pages[0].B[0].N
	done := e.HandlePressFrom("k2", relay.Press{Seq: extra.Seq, Page: 0, Cell: cell, ID: 1})
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("keine Rückmeldung")
	}
	if fb := e.ds("k2").fb; len(fb) < 2 || fb[1] != cell {
		t.Fatalf("Rückmeldung nicht beim weiteren Kumiki: %v", fb)
	}
	if fb := e.ds("").fb; len(fb) != 0 {
		t.Fatalf("Haupt-Kumiki bekam Rückmeldung: %v", fb)
	}
}

func TestFolderAction(t *testing.T) {
	e, pf, _, _ := setup(t, nil)
	dir := t.TempDir()
	if err := e.runAction(context.Background(), "standard", config.Action{Type: "folder", Path: dir}); err != nil {
		t.Fatal(err)
	}
	if c := pf.Calls(); len(c) == 0 || !strings.Contains(c[len(c)-1], "Launch "+dir) {
		t.Fatalf("Aufrufe: %v", c)
	}
	if err := e.runAction(context.Background(), "standard", config.Action{Type: "folder", Path: dir + "/gibtsnicht"}); err == nil {
		t.Fatal("fehlender Ordner ohne Fehler")
	}
}

func TestOnIconMode(t *testing.T) {
	e, _, _, _ := setup(t, func(c *config.Config) {
		b := &c.Profiles[0].Pages[0].Buttons[0]
		b.Style.Icon, b.Style.Image, b.Style.HideIcon = "music", "", false
		b.On = config.OnStyle{Label: "{song}", IconMode: "hide"}
		b2 := &c.Profiles[0].Pages[0].Buttons[1]
		b2.Style.Icon, b2.Style.Image, b2.Style.HideIcon = "music", "", true
		b2.On = config.OnStyle{IconMode: "show"}
	})
	m := decode(t, e.Model())
	b, b2 := m.Pages[0].B[0], m.Pages[0].B[1]
	if b.I == "" || b.Oi != "-" {
		t.Fatalf("an ausblenden: i=%q oi=%q", b.I, b.Oi)
	}
	if b2.I != "" || b2.Oi == "" || b2.Oi == "-" {
		t.Fatalf("an anzeigen: i=%q oi=%q", b2.I, b2.Oi)
	}
	if err := e.runAction(context.Background(), "standard", config.Action{Type: "spotify"}); err != nil {
		t.Fatal(err)
	}
}
