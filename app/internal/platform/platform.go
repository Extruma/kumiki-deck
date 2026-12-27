// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

// Package platform kapselt alles Betriebssystem-Spezifische.
// Windows: platform_windows.go. Andere Systeme: platform_other.go (Stubs).
// Dieses Interface ist der Vertrag zwischen Kern und Plattform-Schicht.
package platform

import "errors"

// ErrUnsupported wird zurückgegeben, wenn eine Funktion auf diesem System fehlt.
var ErrUnsupported = errors.New("auf diesem Betriebssystem nicht unterstützt")

// TrayCallbacks werden vom Tray-Menü aufgerufen.
type TrayCallbacks struct {
	OnOpen      func()        // "Einstellungen öffnen" / Doppelklick
	OnAutostart func(bool)    // Haken "Mit Windows starten" umgeschaltet
	Autostart   func() bool   // aktueller Haken-Zustand
	OnQuit      func()        // "Beenden"
	Tooltip     func() string // z. B. "Kumiki Deck – verbunden"
}

// Platform ist die Betriebssystem-Schicht.
type Platform interface {
	// Name liefert z. B. "windows".
	Name() string

	// SendHotkey drückt eine Kombination wie "ctrl+shift+m", "win+d", "f13", "alt+tab".
	// Tasten: ctrl, shift, alt, win, a–z, 0–9, f1–f24, enter, esc, tab, space, backspace,
	// delete, insert, home, end, pageup, pagedown, up, down, left, right, printscreen.
	SendHotkey(combo string) error
	// TypeText tippt beliebigen Unicode-Text.
	TypeText(text string) error
	// MediaKey: playpause, next, prev, stop, volup, voldown, mute.
	MediaKey(key string) error

	// Launch startet ein Programm oder öffnet eine Datei mit Argumenten.
	Launch(path, args string) error
	// OpenURL öffnet eine URL im Standardbrowser.
	OpenURL(url string) error
	// RunCommand startet einen Shell-Befehl (Windows: cmd /C bzw. /K). Wartet NICHT auf das
	// Ende (kein Exit-Code); Fehler nur, wenn der Start scheitert oder er ohne Fenster noch läuft.
	RunCommand(cmd string, o RunOpts) error

	// MicMuted / SetMicMuted betreffen das Standard-Aufnahmegerät.
	MicMuted() (bool, error)
	SetMicMuted(muted bool) error

	// ForegroundProcess liefert den Prozessnamen des Vordergrundfensters, z. B. "obs64.exe".
	ForegroundProcess() (string, error)
	// NowPlaying liefert den laufenden Spotify-Titel („Künstler - Titel“) und ob gerade
	// etwas spielt (aus dem Fenstertitel der Spotify-App; pausiert = "", false).
	NowPlaying() (song string, playing bool, err error)

	// SystemStats liefert die Auslastung in Prozent: CPU, Arbeitsspeicher und Grafikkarte
	// (gpu = -1, wenn nicht messbar).
	SystemStats() (cpu, ram, gpu int, err error)
	// Volume liefert die Lautstärke in Prozent: app = "" für die Gesamtlautstärke, sonst
	// ein Programm (z. B. "Spotify.exe"); -1 wenn das Programm gerade keinen Ton hat.
	Volume(app string) (int, error)
	// SetVolume ändert die Lautstärke: do = "set" (auf value %), "up"/"down" (um value %),
	// "mute" (stumm umschalten).
	SetVolume(app, do string, value int) error
	// FocusWindow holt das Fenster eines laufenden Programms (z. B. "Spotify.exe") nach
	// vorne; false, wenn das Programm kein sichtbares Fenster hat.
	FocusWindow(exe string) (bool, error)
	// RunningApps liefert laufende Programme (EXE-Namen, sortiert): audio = mit Ton im
	// Lautstärkemixer, windows = mit sichtbarem Fenster.
	RunningApps() (audio, windows []string, err error)

	// Autostart für den aktuellen Nutzer (Windows: HKCU\...\Run, Wert "KumikiDeck").
	Autostart() (bool, error)
	SetAutostart(enabled bool, exePath string) error

	// Fonts liefert die Familiennamen installierter Schriften (sortiert, ohne Duplikate).
	Fonts() ([]string, error)

	// Notify zeigt eine kurze Systembenachrichtigung (darf no-op sein).
	Notify(title, message string)

	// SingleInstance gibt false zurück, wenn die App schon läuft.
	SingleInstance(name string) (bool, error)

	// RunTray blockiert und betreibt das Tray-Symbol bis Quit (muss im Haupt-Goroutine
	// laufen). Auf Systemen ohne Tray: blockiert, bis Quit() aufgerufen wird.
	RunTray(cb TrayCallbacks) error
	// Quit beendet RunTray.
	Quit()
}

// New liefert die Plattform-Implementierung für das aktuelle System.
// Implementiert in platform_windows.go bzw. platform_other.go.
func New() Platform { return newPlatform() }
