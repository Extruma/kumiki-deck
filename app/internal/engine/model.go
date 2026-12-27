// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package engine

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"github.com/extruma/kumiki-deck/internal/config"
	"github.com/extruma/kumiki-deck/internal/sender"
	"github.com/extruma/kumiki-deck/internal/sprite"
)

// MaxModelBytes ist die Obergrenze des Modells (PROTOCOL.md §3: ≤ 30 KiB).
const MaxModelBytes = 30 << 10

// Model ist das Modell v2 laut PROTOCOL.md §3 (Feldreihenfolge wie dort).
type Model struct {
	V     int                      `json:"v"`
	Seq   int64                    `json:"seq"`
	Ac    string                   `json:"ac"`
	Snd   int                      `json:"snd"`
	Pg    int                      `json:"pg"`
	Pn    string                   `json:"pn"`           // Profilname (Statuszeile)
	Hk    int                      `json:"hk,omitempty"` // 1 = hochkant (320×480), sonst quer
	J     int                      `json:"j"`            // Zielseite des letzten Seitensprungs
	JN    int                      `json:"jn"`           // Zähler der Seitensprünge (Widget springt bei Änderung)
	St    ModelStatus              `json:"st"`
	Pages []ModelPage              `json:"pages"`
	Icons map[string]sprite.Sprite `json:"icons"`
}

// ModelStatus: Mikro stumm, live, Aufnahme (je 0/1).
type ModelStatus struct {
	M int `json:"m"`
	L int `json:"l"`
	R int `json:"r"`
}

// ModelPage ist eine Seite. Budget nur in /api/model (UI).
type ModelPage struct {
	N      string         `json:"n"`
	R      int            `json:"r"`
	C      int            `json:"c"`
	B      []ModelBtn     `json:"b"`
	Budget *config.Budget `json:"budget,omitempty"`
}

// ModelBtn ist eine Taste. ol/oi/obg/ofg = Darstellung „an“ ("" = erbt).
type ModelBtn struct {
	N   int    `json:"n"`
	X   int    `json:"x"`
	Y   int    `json:"y"`
	W   int    `json:"w"`
	H   int    `json:"h"`
	L   string `json:"l"`
	I   string `json:"i"`
	Bg  string `json:"bg"`
	Fg  string `json:"fg"`
	On  int    `json:"on"`
	Ol  string `json:"ol"`
	Oi  string `json:"oi"`
	Obg string `json:"obg"`
	Ofg string `json:"ofg"`
	Sp  int    `json:"sp,omitempty"` // Laufschrift-Tempo (Pixel/Sekunde), 0 = kürzen
}

// Truncate kürzt s runen-sicher auf max Zeichen.
func Truncate(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

// BrTag im Label beginnt eine neue Zeile (bis zu MaxLines Zeilen; „2. Zeile“ hängt eine an).
const BrTag = "{br}"

// MaxLines ist die Zahl der Zeilen, die das Widget je Taste zeichnet.
const MaxLines = 4

// splitLines teilt ein Label an {br} und hängt l2 (Feld „2. Zeile“) als weitere Zeile an.
func splitLines(l, l2 string) []string {
	var out []string
	for _, p := range append(strings.Split(l, BrTag), l2) {
		if p = strings.TrimSpace(p); p != "" && len(out) < MaxLines {
			out = append(out, p)
		}
	}
	return out
}

func join(a, b string) string {
	if a != "" && b != "" {
		return a + " | " + b
	}
	return a + b
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func color(s, def string) string {
	if s == "" {
		return def
	}
	return strings.ToUpper(s)
}

func pick(over, base string) string {
	if over != "" {
		return over
	}
	return base
}

// Model liefert das Modell für das Gerät als JSON (≤ 30 KiB).
func (e *Engine) Model() []byte { return e.modelJSON(false, "") }

// ModelFor liefert das Modell für einen bestimmten Kumiki ("" = Haupt-Kumiki).
func (e *Engine) ModelFor(dev string) []byte { return e.modelJSON(false, dev) }

// ModelUI liefert das Modell für die UI (zusätzlich budget je Seite).
func (e *Engine) ModelUI() []byte { return e.modelJSON(true, "") }

// BuildModel liefert das Modell als Struktur (ohne Größenprüfung).
func (e *Engine) BuildModel(withBudget bool) Model { return e.build(withBudget, "") }

func (e *Engine) modelJSON(withBudget bool, dev string) []byte {
	m := e.build(withBudget, dev)
	b, err := json.Marshal(m)
	if err != nil { // kann bei diesen Typen nicht passieren
		return []byte(`{"v":2,"pages":[],"icons":{}}`)
	}
	if len(b) <= MaxModelBytes {
		return b
	}
	// Zu groß: erst eigene Bilder, dann alle Symbole weglassen.
	for _, all := range []bool{false, true} {
		stripIcons(&m, all)
		b, _ = json.Marshal(m)
		if len(b) <= MaxModelBytes {
			break
		}
	}
	e.warnOnce("size", "Modell ist größer als 30 KiB – Symbole werden auf dem Kumiki weggelassen (weniger Seiten oder eigene Bilder verwenden)")
	return b
}

func stripIcons(m *Model, all bool) {
	drop := func(k string) bool { return k != "" && (all || strings.HasPrefix(k, "a:")) }
	for i := range m.Pages {
		for j := range m.Pages[i].B {
			b := &m.Pages[i].B[j]
			if drop(b.I) {
				b.I = ""
			}
			if drop(b.Oi) {
				b.Oi = ""
			}
		}
	}
	for k := range m.Icons {
		if drop(k) {
			delete(m.Icons, k)
		}
	}
}

func (e *Engine) warnOnce(key, msg string) {
	e.mu.Lock()
	seen := e.warned[key]
	e.warned[key] = true
	e.mu.Unlock()
	if !seen {
		e.log.Errorf("%s", msg)
	}
}

// snapshot sind die externen Zustände (außerhalb von e.mu gelesen).
type snapshot struct {
	streaming, recording, obsOK bool
	scene                       string
}

func (e *Engine) snap() snapshot {
	var s snapshot
	if e.obs != nil {
		st := e.obs.State()
		s.streaming, s.recording, s.scene, s.obsOK = st.Streaming, st.Recording, st.Scene, st.Connected
	}
	return s
}

// isOn berechnet den Zustand „an“ einer Taste (unter e.mu aufrufen).
func (e *Engine) isOn(s snapshot, key string, b *config.Button) bool {
	switch {
	case b.Status == "mic.muted":
		return e.micSupported && e.mic
	case b.Status == "obs.streaming":
		return s.streaming
	case b.Status == "obs.recording":
		return s.recording
	case strings.HasPrefix(b.Status, "obs.scene:"):
		return s.obsOK && s.scene == strings.TrimPrefix(b.Status, "obs.scene:")
	case strings.HasPrefix(b.Status, "ha.on:"):
		if e.ha != nil {
			on, _ := e.ha.OnState(strings.TrimPrefix(b.Status, "ha.on:"))
			return on
		}
	case isLiveStatus(b.Status):
		live, _, _ := e.liveInfo(b.Status)
		return live
	case strings.HasPrefix(b.Status, "timer.running"):
		_, on := e.ex.timers[timerName(strings.TrimPrefix(strings.TrimPrefix(b.Status, "timer.running"), ":"))]
		return on
	case b.Status == "spotify.playing":
		return e.song != ""
	case b.Status == "toggle", b.Status == "" && b.Mode == "toggle":
		return e.toggles[key]
	}
	return false
}

// iconKey ermittelt den Symbol-Schlüssel für Bild/Glyphe in Farbe fg und legt das Sprite
// in icons ab. Eigene Bilder haben Vorrang; SVG/fehlende Bilder fallen auf die Glyphe zurück.
func (e *Engine) iconKey(icon, image, fg string, icons map[string]sprite.Sprite) string {
	if image != "" && e.sprites != nil && sprite.AssetID.MatchString(image) {
		key := "a:" + image
		if _, ok := icons[key]; ok {
			return key
		}
		s, err := e.sprites.Asset(image)
		if err == nil {
			icons[key] = s
			return key
		}
		if errors.Is(err, sprite.ErrSVG) {
			e.warnOnce("svg:"+image, "Bild "+image+": "+err.Error())
		} else {
			e.warnOnce("img:"+image, "Bild "+image+" für den Kumiki nicht nutzbar: "+err.Error())
		}
	}
	if icon == "" {
		return ""
	}
	key := icon
	if fg != "FFFFFF" {
		key = icon + "." + fg
	}
	if _, ok := icons[key]; ok {
		return key
	}
	s, ok := sprite.Glyph(icon, fg)
	if !ok {
		return ""
	}
	icons[key] = s
	return key
}

func (e *Engine) build(withBudget bool, dev string) Model {
	cfg := e.store.Current()
	s := e.snap()

	e.mu.Lock()
	p, idx := e.currentFor(cfg, dev)
	d := e.ds(dev)
	m := Model{
		V: 2, Seq: e.seq, Ac: color(cfg.Theme.Accent, "F57A1F"), Snd: b2i(cfg.General.ClickSound), Pg: idx, Pn: Truncate(p.Name, 16), Hk: b2i(cfg.General.Portrait), J: d.jump, JN: d.jumpN,
		St:    ModelStatus{M: b2i(e.micSupported && e.mic), L: b2i(s.streaming), R: b2i(s.recording)},
		Pages: make([]ModelPage, 0, len(p.Pages)),
		Icons: map[string]sprite.Sprite{},
	}
	if !withBudget { // Gerätemodell: Zuordnung Zelle → Taste merken
		h := histModel{prof: p.ID}
		for pi := range p.Pages {
			pg := &p.Pages[pi]
			hp := histPage{id: pg.ID, cells: map[int]string{}}
			for bi := range pg.Buttons {
				hp.cells[Cell(pg, &pg.Buttons[bi])] = pg.Buttons[bi].ID
			}
			h.pages = append(h.pages, hp)
		}
		if e.hist == nil {
			e.hist = map[string]histModel{}
		}
		h.seq = e.seq
		e.hist[histKey(dev, e.seq)] = h
		for len(e.hist) > 16 { // nur die jüngsten behalten
			old, oldSeq := "", int64(-1)
			for k, v := range e.hist {
				if oldSeq < 0 || v.seq < oldSeq {
					old, oldSeq = k, v.seq
				}
			}
			delete(e.hist, old)
		}
	}
	down := e.pcDown
	ons := map[string]bool{}
	for pi := range p.Pages {
		pg := &p.Pages[pi]
		for bi := range pg.Buttons {
			k := btnKey(p.ID, pg.ID, pg.Buttons[bi].ID)
			ons[k] = e.isOn(s, k, &pg.Buttons[bi])
		}
	}
	e.mu.Unlock()

	defFG := color(cfg.Theme.FG, "FFFFFF")
	long := false // dynamische Labels und Laufschrift dürfen länger sein
	label := func(l, status string) string {
		if hasTag(l) {
			return Truncate(e.dynLabel(l, status), 40)
		}
		if long {
			return Truncate(l, 40)
		}
		return Truncate(l, 12)
	}
	for pi := range p.Pages {
		pg := &p.Pages[pi]
		mp := ModelPage{N: Truncate(pg.Name, 16), R: pg.Rows, C: pg.Cols, B: make([]ModelBtn, 0, len(pg.Buttons))}
		if withBudget {
			bud := config.PageBudget(pg)
			mp.Budget = &bud
		}
		for bi := range pg.Buttons {
			b := &pg.Buttons[bi]
			fg := color(b.Style.FG, defFG)
			mb := ModelBtn{
				N: Cell(pg, b), X: b.Col, Y: b.Row, W: b.ColSpan, H: b.RowSpan,
				Bg: color(b.Style.BG, "3A3A44"), Fg: fg,
				On: b2i(ons[btnKey(p.ID, pg.ID, b.ID)]),
			}
			hide := b.Style.HideIcon
			long = b.Style.Scroll > 0
			if b.Style.ShowLabel {
				// Zeilen werden für das Widget mit "\n" verbunden (jede Zeile einzeln gekürzt).
				lines := func(l, l2 string) string {
					ls := splitLines(l, l2)
					for i := range ls {
						ls[i] = label(ls[i], b.Status)
					}
					return strings.Join(ls, "\n")
				}
				mb.L, mb.Ol = lines(b.Style.Label, b.Style.Label2), lines(b.On.Label, b.On.Label2)
				mb.Sp = max(0, min(b.Style.Scroll, 200))
			}
			if b.On.BG != "" {
				mb.Obg = strings.ToUpper(b.On.BG)
			}
			if b.On.FG != "" {
				mb.Ofg = strings.ToUpper(b.On.FG)
			}
			if !hide {
				mb.I = e.iconKey(b.Style.Icon, b.Style.Image, fg, m.Icons)
			}
			// Symbol „an“: eigenes oder geerbtes Symbol in der Farbe „an“; nur wenn es sich
			// vom normalen Symbol unterscheidet (sonst erbt das Widget). "-" = kein Symbol.
			if b.IconShown(true) {
				onIcon, onImage := b.On.Icon, b.On.Image
				if onIcon == "" && onImage == "" {
					onIcon, onImage = b.Style.Icon, b.Style.Image
				}
				if k := e.iconKey(onIcon, onImage, pick(mb.Ofg, fg), m.Icons); k != mb.I {
					mb.Oi = k
				}
			} else if mb.I != "" {
				mb.Oi = "-"
			}
			if btnDown(down, p, b) { // Ziel-PC nicht erreichbar → rot
				mb.Bg, mb.Obg = DownBG, DownBG
			}
			mp.B = append(mp.B, mb)
		}
		m.Pages = append(m.Pages, mp)
	}
	return m
}

// SenderValue liefert den Wert eines Ereignisses für den lokalen Sender (sender.Source).
func (e *Engine) SenderValue(kind string) string { return e.SenderValueFor("", kind) }

// SenderValueFor liefert den Ereigniswert für einen bestimmten Kumiki.
func (e *Engine) SenderValueFor(dev, kind string) string {
	if kind == sender.KindReload {
		return sender.EncodeReload(e.Seq())
	}
	v, _ := e.stateFor(dev)
	return v
}

// state liefert das Zustandsereignis und eine Signatur für die Änderungserkennung.
func (e *Engine) state() (string, string) {
	v, sig := e.stateFor("")
	for _, k := range e.store.Current().Kumikis {
		_, s2 := e.stateFor(k.ID)
		sig += "|" + s2
	}
	return v, sig
}

func (e *Engine) stateFor(dev string) (string, string) {
	cfg := e.store.Current()
	s := e.snap()
	now := e.now()

	e.mu.Lock()
	p, idx := e.currentFor(cfg, dev)
	d := e.ds(dev)
	st := sender.State{Seq: e.seq, Mic: e.micSupported && e.mic, Live: s.streaming, Rec: s.recording,
		On: map[int]string{}, CurPage: idx}
	for pi := range p.Pages {
		pg := &p.Pages[pi]
		bits := []byte(strings.Repeat("0", pg.Rows*pg.Cols))
		for bi := range pg.Buttons {
			b := &pg.Buttons[bi]
			if n := Cell(pg, b) - 1; n >= 0 && n < len(bits) && e.isOn(s, btnKey(p.ID, pg.ID, b.ID), b) {
				bits[n] = '1'
			}
		}
		st.On[pi] = string(bits)
	}
	fbN, msgN := 0, 0
	if d.fb != nil && now.Sub(d.fbAt) <= FeedbackWindow {
		st.Feedback = append([]int(nil), d.fb...)
		fbN = d.fbN
	}
	if e.msg != "" && now.Sub(e.msgAt) <= MsgDuration {
		st.Msg = e.msg
		msgN = e.msgN
	}
	if d.jumpN > 0 && now.Sub(d.jumpAt) <= FeedbackWindow {
		j := d.jump
		st.Jump, st.JumpN = &j, d.jumpN
	}
	e.mu.Unlock()
	v := sender.EncodeState(st)
	return v, v + "#" + strconv.Itoa(fbN) + "#" + strconv.Itoa(msgN)
}

// histModel merkt sich, welche Taste in einem ausgelieferten Modell wo lag.
type histModel struct {
	seq   int64
	prof  string
	pages []histPage
}

type histPage struct {
	id    string
	cells map[int]string // Zelle → Tasten-ID
}

// SourceFor liefert die Wertequelle des lokalen Senders eines weiteren Kumiki.
func (e *Engine) SourceFor(dev string) sender.Source { return devSource{e, dev} }

type devSource struct {
	e   *Engine
	dev string
}

func (d devSource) SenderValue(kind string) string { return d.e.SenderValueFor(d.dev, kind) }
