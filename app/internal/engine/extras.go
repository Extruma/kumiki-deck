// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/extruma/kumiki-deck/internal/config"
)

// SlowReload ist der Mindestabstand, in dem sich schnell ändernde Werte ({cpu}, {ram},
// {gpu}, {volume}, {ha:…}, {uptime}, {timer}) ein neues Modell auslösen. Jeder Reload
// baut die Tasten am Kumiki neu auf; öfter wäre am Gerät sichtbar unruhig.
var SlowReload = 10 * time.Second

// extras sind Werte für Platzhalter und Timer (unter e.mu).
type extras struct {
	cpu, ram, gpu int
	statsOK       bool
	vols          map[string]int // "" = Gesamtlautstärke, sonst programm.exe (klein)
	timers        map[string]*timer
	tick          int
	lastSlow      time.Time
	slowSig       string
	need          needs
	needSig       string
}

type timer struct {
	start time.Time
	end   time.Time // Null = Stoppuhr
}

// needs: welche Werte die Konfiguration überhaupt braucht (nur die werden abgefragt).
type needs struct {
	stats bool
	vols  []string
}

func timerName(n string) string {
	if n = strings.TrimSpace(n); n == "" {
		return "timer"
	}
	return strings.ToLower(n)
}

func scanNeeds(cfg *config.Config) needs {
	var n needs
	seen := map[string]bool{}
	for _, p := range cfg.Profiles {
		for _, pg := range p.Pages {
			for _, b := range pg.Buttons {
				for _, l := range []string{b.Style.Label, b.Style.Label2, b.On.Label, b.On.Label2} {
					for _, m := range tagRe.FindAllStringSubmatch(l, -1) {
						name, arg, _ := strings.Cut(m[1], ":")
						switch name {
						case "cpu", "ram", "gpu":
							n.stats = true
						case "volume":
							if a := strings.ToLower(strings.TrimSpace(arg)); !seen[a] {
								seen[a] = true
								n.vols = append(n.vols, a)
							}
						}
					}
				}
			}
		}
	}
	return n
}

// pollExtras läuft jede Sekunde in poll: Systemwerte/Lautstärke alle 2 s, Timer prüfen,
// bei geänderten Platzhalter-Werten höchstens alle SlowReload neu laden.
func (e *Engine) pollExtras(ctx context.Context) {
	cfg := e.store.Current()
	e.mu.Lock()
	if e.ex.timers == nil {
		e.ex.timers = map[string]*timer{}
	}
	if sig := e.cfgSig; sig != e.ex.needSig {
		e.ex.need, e.ex.needSig = scanNeeds(cfg), sig
	}
	e.ex.tick++
	ask := e.ex.tick%2 == 0
	need := e.ex.need
	now := e.now()
	var done []string
	for n, t := range e.ex.timers {
		if !t.end.IsZero() && !now.Before(t.end) {
			delete(e.ex.timers, n)
			done = append(done, n)
		}
	}
	e.mu.Unlock()
	for _, n := range done {
		if n == "timer" {
			e.setMsg("Timer abgelaufen")
		} else {
			e.setMsg("Timer „" + n + "“ abgelaufen")
		}
		e.log.Infof("Timer %s abgelaufen", n)
	}
	if len(done) > 0 {
		e.Changed()
	}
	if ask && need.stats {
		var c, r, g int
		if err := e.call(ctx, 2*time.Second, func() (err error) { c, r, g, err = e.plat.SystemStats(); return }); err == nil {
			e.mu.Lock()
			e.ex.cpu, e.ex.ram, e.ex.gpu, e.ex.statsOK = c, r, g, true
			e.mu.Unlock()
		}
	}
	if ask && len(need.vols) > 0 {
		e.refreshVolumes(false)
	}
	// Neu laden, wenn sich ein langsamer Wert geändert hat (gedrosselt).
	sig := e.twitchLabelSig(cfg)
	e.mu.Lock()
	changed := sig != e.ex.slowSig && sig != e.twitchSig
	due := now.Sub(e.ex.lastSlow) >= SlowReload
	if changed && due {
		e.ex.slowSig, e.ex.lastSlow = sig, now
	}
	e.mu.Unlock()
	if changed && due {
		e.LiveChanged()
	}
}

// refreshVolumes liest die benötigten Lautstärken (now = sofort neu laden, nach einer Taste).
func (e *Engine) refreshVolumes(now bool) {
	e.mu.Lock()
	apps := append([]string(nil), e.ex.need.vols...)
	e.mu.Unlock()
	vals := map[string]int{}
	for _, a := range apps {
		var v int
		if err := e.call(e.ctx, 2*time.Second, func() (err error) { v, err = e.plat.Volume(a); return }); err == nil {
			vals[a] = v
		}
	}
	e.mu.Lock()
	e.ex.vols = vals
	if now {
		e.ex.lastSlow = time.Time{} // nächster Takt darf sofort neu laden
	}
	e.mu.Unlock()
}

// extraText liefert den Text eines Platzhalters (außer Twitch/YouTube/Spotify).
func (e *Engine) extraText(name, arg string) string {
	switch name {
	case "ha":
		if e.ha == nil {
			return "–"
		}
		if v, ok := e.ha.Value(strings.TrimSpace(arg)); ok {
			return v
		}
		return "…"
	case "uptime":
		if e.obs == nil {
			return "–"
		}
		st := e.obs.State()
		if !st.Streaming || st.StreamSince == 0 {
			return "offline"
		}
		return fmtDur(e.now().Sub(time.UnixMilli(st.StreamSince)))
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	switch name {
	case "cpu", "ram", "gpu":
		if !e.ex.statsOK {
			return "…"
		}
		v := map[string]int{"cpu": e.ex.cpu, "ram": e.ex.ram, "gpu": e.ex.gpu}[name]
		if v < 0 {
			return "–"
		}
		return strconv.Itoa(v) + " %"
	case "volume":
		v, ok := e.ex.vols[strings.ToLower(strings.TrimSpace(arg))]
		if !ok {
			return "…"
		}
		if v < 0 {
			return "–"
		}
		return strconv.Itoa(v) + " %"
	case "timer":
		t, ok := e.ex.timers[timerName(arg)]
		if !ok {
			return "–"
		}
		if t.end.IsZero() {
			return fmtDur(e.now().Sub(t.start))
		}
		left := t.end.Sub(e.now())
		if left < time.Minute {
			return "< 1 min"
		}
		return fmtDur(left + time.Minute - time.Second) // aufgerundet
	}
	return ""
}

// fmtDur zeigt Minuten-genau: „45 min“, „1:05 h“.
func fmtDur(d time.Duration) string {
	m := int(d / time.Minute)
	if m < 60 {
		return strconv.Itoa(m) + " min"
	}
	return fmt.Sprintf("%d:%02d h", m/60, m%60)
}

// timerAction startet/stoppt einen Timer (Value = Sekunden, 0 = Stoppuhr; Name optional).
func (e *Engine) timerAction(a config.Action) {
	n := timerName(a.Name)
	e.mu.Lock()
	if e.ex.timers == nil {
		e.ex.timers = map[string]*timer{}
	}
	_, running := e.ex.timers[n]
	start := a.Do == "start" || (a.Do != "stop" && !running)
	if start {
		t := &timer{start: e.now()}
		if a.Value > 0 {
			t.end = t.start.Add(time.Duration(a.Value) * time.Second)
		}
		e.ex.timers[n] = t
	} else {
		delete(e.ex.timers, n)
	}
	e.ex.lastSlow = time.Time{}
	e.mu.Unlock()
	e.Changed()
}

// obsExtra: Replay-Buffer, virtuelle Kamera, Studio-Modus, Eingang stumm.
func (e *Engine) obsExtra(ctx context.Context, a config.Action) error {
	req := func(typ string, data any) error { _, err := e.obs.Request(ctx, typ, data); return err }
	verb := map[string]string{"toggle": "Toggle", "start": "Start", "stop": "Stop"}
	switch a.Type {
	case "obs.replay":
		if a.Do == "save" {
			return req("SaveReplayBuffer", nil)
		}
		return req(verb[a.Do]+"ReplayBuffer", nil)
	case "obs.vcam":
		return req(verb[a.Do]+"VirtualCam", nil)
	case "obs.studio":
		on := a.Do == "on"
		if a.Do == "toggle" {
			d, err := e.obs.Request(ctx, "GetStudioModeEnabled", nil)
			if err != nil {
				return err
			}
			var r struct {
				On bool `json:"studioModeEnabled"`
			}
			_ = json.Unmarshal(d, &r)
			on = !r.On
		}
		return req("SetStudioModeEnabled", map[string]any{"studioModeEnabled": on})
	case "obs.mute":
		if a.Do == "toggle" {
			return req("ToggleInputMute", map[string]any{"inputName": a.Source})
		}
		return req("SetInputMute", map[string]any{"inputName": a.Source, "inputMuted": a.Do == "mute"})
	}
	return &UnknownActionError{Type: a.Type}
}

// TagValues liefert die aktuellen Texte aller in der Konfiguration genutzten Platzhalter
// (außer {viewers}, das von der Statusquelle der Taste abhängt) – für die Vorschau der UI.
func (e *Engine) TagValues() map[string]string {
	out := map[string]string{}
	cfg := e.store.Current()
	for _, p := range cfg.Profiles {
		for _, pg := range p.Pages {
			for _, b := range pg.Buttons {
				for _, l := range []string{b.Style.Label, b.Style.Label2, b.On.Label, b.On.Label2} {
					for _, t := range tagRe.FindAllString(l, -1) {
						if t != ViewersTag {
							if _, ok := out[t]; !ok {
								out[t] = e.dynLabel(t, "")
							}
						}
					}
				}
			}
		}
	}
	return out
}
