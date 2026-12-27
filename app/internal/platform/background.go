// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package platform

import (
	"errors"
	"os/exec"
	"sort"
	"sync"
	"time"
)

// RunOpts steuert „Befehl ausführen“.
type RunOpts struct {
	Hidden bool          // ohne Fenster
	Keep   bool          // Fenster nach dem Ende offen lassen (Windows: cmd /K)
	Limit  time.Duration // Höchstlaufzeit ohne Fenster (0 = DefaultLimit)
}

// Schutz für Befehle ohne Fenster: Man sieht sie nicht und kann sie nicht schließen.
// Deshalb startet derselbe Befehl nicht doppelt, wird nach Limit beendet und beim
// Beenden der App mit beendet.
const (
	DefaultLimit = 5 * time.Minute
	MaxLimit     = 24 * time.Hour
)

// BgRun ist ein laufender Befehl ohne Fenster.
type BgRun struct {
	Cmd   string    `json:"cmd"`
	Since time.Time `json:"since"`
	Until time.Time `json:"until"`
}

type bgEntry struct {
	run  BgRun
	c    *exec.Cmd
	stop chan struct{}
}

var bg = struct {
	sync.Mutex
	m map[string]*bgEntry
}{m: map[string]*bgEntry{}}

// OnBackgroundKill wird aufgerufen, wenn ein Befehl wegen der Höchstlaufzeit beendet wurde.
var OnBackgroundKill func(cmd string, after time.Duration)

var errRunning = errors.New("läuft noch im Hintergrund – nicht doppelt gestartet (unter Einstellungen → Protokoll lässt er sich beenden)")

// startBackground startet c, überwacht die Laufzeit und beendet ihn mit kill (ganzer Prozessbaum).
func startBackground(key string, c *exec.Cmd, limit time.Duration, kill func(*exec.Cmd)) error {
	if limit <= 0 {
		limit = DefaultLimit
	}
	limit = min(limit, MaxLimit)
	bg.Lock()
	if _, ok := bg.m[key]; ok {
		bg.Unlock()
		return errRunning
	}
	if err := c.Start(); err != nil {
		bg.Unlock()
		return err
	}
	now := time.Now()
	e := &bgEntry{run: BgRun{Cmd: key, Since: now, Until: now.Add(limit)}, c: c, stop: make(chan struct{})}
	bg.m[key] = e
	bg.Unlock()
	done := make(chan struct{})
	go func() { _ = c.Wait(); close(done) }()
	go func() {
		t := time.NewTimer(limit)
		defer t.Stop()
		select {
		case <-done:
		case <-t.C:
			kill(c)
			<-done
			if OnBackgroundKill != nil {
				OnBackgroundKill(key, limit)
			}
		case <-e.stop:
			kill(c)
			<-done
		}
		bg.Lock()
		if bg.m[key] == e {
			delete(bg.m, key)
		}
		bg.Unlock()
	}()
	return nil
}

// Background liefert die laufenden Befehle ohne Fenster.
func Background() []BgRun {
	bg.Lock()
	defer bg.Unlock()
	out := make([]BgRun, 0, len(bg.m))
	for _, e := range bg.m {
		out = append(out, e.run)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Since.Before(out[j].Since) })
	return out
}

// StopBackground beendet einen (cmd != "") oder alle Befehle ohne Fenster und wartet kurz.
func StopBackground(cmd string) bool {
	bg.Lock()
	var list []*bgEntry
	for k, e := range bg.m {
		if cmd == "" || k == cmd {
			list = append(list, e)
		}
	}
	bg.Unlock()
	for _, e := range list {
		select {
		case <-e.stop:
		default:
			close(e.stop)
		}
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		bg.Lock()
		left := 0
		for _, e := range list {
			if bg.m[e.run.Cmd] == e {
				left++
			}
		}
		bg.Unlock()
		if left == 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	return len(list) > 0
}
