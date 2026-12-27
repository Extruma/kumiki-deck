// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package platform

import (
	"fmt"
	"sync"
)

// Fake ist eine Test-Implementierung von Platform. Sie führt nichts aus, sondern
// protokolliert alle Aufrufe (Calls). Felder vor Nebenläufigkeit nur über die
// Methoden ändern. Err != nil lässt alle Aktions-Methoden mit diesem Fehler scheitern.
type Fake struct {
	mu         sync.Mutex
	calls      []string
	muted      bool
	foreground string
	song       string
	cpu, ram   int
	volume     map[string]int
	autostart  bool
	err        error
	quit       chan struct{}
	quitOnce   sync.Once
}

var _ Platform = (*Fake)(nil)

func (f *Fake) rec(format string, a ...any) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, fmt.Sprintf(format, a...))
	return f.err
}

// Calls liefert eine Kopie der protokollierten Aufrufe.
func (f *Fake) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

// ResetCalls leert das Protokoll.
func (f *Fake) ResetCalls() {
	f.mu.Lock()
	f.calls = nil
	f.mu.Unlock()
}

// SetForeground setzt den simulierten Vordergrundprozess.
func (f *Fake) SetForeground(name string) {
	f.mu.Lock()
	f.foreground = name
	f.mu.Unlock()
}

// SetErr lässt künftige Aktionen mit err scheitern (nil = Erfolg).
func (f *Fake) SetErr(err error) {
	f.mu.Lock()
	f.err = err
	f.mu.Unlock()
}

// Name liefert "fake".
func (f *Fake) Name() string { return "fake" }

// SendHotkey protokolliert.
func (f *Fake) SendHotkey(combo string) error { return f.rec("SendHotkey %s", combo) }

// TypeText protokolliert.
func (f *Fake) TypeText(text string) error { return f.rec("TypeText %s", text) }

// MediaKey protokolliert.
func (f *Fake) MediaKey(key string) error { return f.rec("MediaKey %s", key) }

// Launch protokolliert.
func (f *Fake) Launch(path, args string) error { return f.rec("Launch %s %s", path, args) }

// OpenURL protokolliert.
func (f *Fake) OpenURL(url string) error { return f.rec("OpenURL %s", url) }

// RunCommand protokolliert.
func (f *Fake) RunCommand(cmd string, hidden, keep bool) error {
	return f.rec("RunCommand %s hidden=%v", cmd, hidden)
}

// MicMuted liefert den simulierten Zustand.
func (f *Fake) MicMuted() (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.muted, nil
}

// SetMicMuted setzt den simulierten Zustand.
func (f *Fake) SetMicMuted(muted bool) error {
	if err := f.rec("SetMicMuted %v", muted); err != nil {
		return err
	}
	f.mu.Lock()
	f.muted = muted
	f.mu.Unlock()
	return nil
}

// SetStats setzt simulierte Auslastung.
func (f *Fake) SetStats(cpu, ram int) { f.mu.Lock(); f.cpu, f.ram = cpu, ram; f.mu.Unlock() }

// SystemStats liefert die simulierten Werte (GPU nicht messbar).
func (f *Fake) SystemStats() (int, int, int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.cpu, f.ram, -1, nil
}

// Volume liefert die simulierte Lautstärke (Standard 50 %).
func (f *Fake) Volume(app string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if v, ok := f.volume[app]; ok {
		return v, nil
	}
	return 50, nil
}

// SetVolume protokolliert den Aufruf und ändert die simulierte Lautstärke.
func (f *Fake) SetVolume(app, do string, value int) error {
	if err := f.rec("volume %s %s %d", app, do, value); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.volume == nil {
		f.volume = map[string]int{}
	}
	v, ok := f.volume[app]
	if !ok {
		v = 50
	}
	switch do {
	case "set":
		v = value
	case "up":
		v += value
	case "down":
		v -= value
	}
	f.volume[app] = max(0, min(100, v))
	return nil
}

// RunningApps liefert feste Beispielprogramme.
func (f *Fake) RunningApps() ([]string, []string, error) {
	return []string{"Spotify.exe", "chrome.exe"}, []string{"Spotify.exe", "chrome.exe", "obs64.exe"}, nil
}

// FocusWindow protokolliert den Aufruf.
func (f *Fake) FocusWindow(exe string) (bool, error) { return true, f.rec("focus %s", exe) }

// SetSong setzt den simulierten Spotify-Titel ("" = nichts läuft).
func (f *Fake) SetSong(s string) { f.mu.Lock(); f.song = s; f.mu.Unlock() }

// NowPlaying liefert den simulierten Spotify-Titel.
func (f *Fake) NowPlaying() (string, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.song, f.song != "", nil
}

// ForegroundProcess liefert den simulierten Prozess.
func (f *Fake) ForegroundProcess() (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.foreground, nil
}

// Autostart liefert den simulierten Zustand.
func (f *Fake) Autostart() (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.autostart, nil
}

// SetAutostart setzt den simulierten Zustand.
func (f *Fake) SetAutostart(enabled bool, exePath string) error {
	_ = f.rec("SetAutostart %v", enabled)
	f.mu.Lock()
	f.autostart = enabled
	f.mu.Unlock()
	return nil
}

// Fonts liefert eine feste Liste.
func (f *Fake) Fonts() ([]string, error) { return []string{"Arial", "Segoe UI"}, nil }

// Notify protokolliert.
func (f *Fake) Notify(title, message string) { _ = f.rec("Notify %s: %s", title, message) }

// SingleInstance liefert immer true.
func (f *Fake) SingleInstance(name string) (bool, error) { return true, nil }

func (f *Fake) quitCh() chan struct{} {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.quit == nil {
		f.quit = make(chan struct{})
	}
	return f.quit
}

// RunTray blockiert bis Quit.
func (f *Fake) RunTray(cb TrayCallbacks) error {
	<-f.quitCh()
	return nil
}

// Quit beendet RunTray.
func (f *Fake) Quit() {
	ch := f.quitCh()
	f.quitOnce.Do(func() { close(ch) })
}

// Apps liefert feste Beispiel-Apps (für Tests).
func (f *Fake) Apps() ([]App, error) {
	return []App{
		{Name: "OBS Studio", ID: `{6D809377-6AF0-444B-8957-A3773F02200E}\obs-studio\bin\64bit\obs64.exe`, Path: `shell:AppsFolder\{6D809377-6AF0-444B-8957-A3773F02200E}\obs-studio\bin\64bit\obs64.exe`},
		{Name: "Spotify", ID: "SpotifyAB.SpotifyMusic_zpdnekdrzrea0!Spotify", Path: `shell:AppsFolder\SpotifyAB.SpotifyMusic_zpdnekdrzrea0!Spotify`},
	}, nil
}
