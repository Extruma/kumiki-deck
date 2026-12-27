// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

//go:build windows

// platformcheck ruft die Windows-Plattformschicht Schritt für Schritt auf.
// Ohne Schalter nur harmlose Lese-Aufrufe; Schalter aktivieren sichtbare Aktionen.
package main

import (
	"flag"
	"fmt"
	"strings"
	"time"

	"github.com/extruma/kumiki-deck/internal/platform"
)

func report(name string, err error) {
	if err != nil {
		fmt.Printf("[FEHLER] %-22s %v\n", name, err)
		return
	}
	fmt.Printf("[ok]     %-22s\n", name)
}

func countdown(sec int, what string) {
	fmt.Printf("... %s in %d s (Fenster fokussieren) ...\n", what, sec)
	time.Sleep(time.Duration(sec) * time.Second)
}

func main() {
	input := flag.Bool("input", false, "Tastatur: F13, Text tippen, Lautstärke +/-")
	launch := flag.Bool("launch", false, "OpenURL, Launch (notepad), RunCommand")
	autostart := flag.Bool("autostart", false, "Autostart an- und wieder ausschalten (ändert HKCU)")
	tray := flag.Bool("tray", false, "Tray-Symbol 60 s anzeigen, Ballon-Hinweis")
	flag.Parse()

	p := platform.New()
	fmt.Println("Name:", p.Name())

	ok, err := p.SingleInstance("KumikiDeckPlatformCheck")
	report("SingleInstance", err)
	fmt.Println("  erste Instanz:", ok)

	muted, err := p.MicMuted()
	report("MicMuted", err)
	fmt.Println("  stumm:", muted)
	if err == nil {
		report("SetMicMuted(unverändert)", p.SetMicMuted(muted))
	}

	countdown(3, "ForegroundProcess")
	proc, err := p.ForegroundProcess()
	report("ForegroundProcess", err)
	fmt.Println("  Prozess:", proc)

	fonts, err := p.Fonts()
	report("Fonts", err)
	if len(fonts) > 10 {
		fmt.Printf("  %d Familien, erste 10: %s\n", len(fonts), strings.Join(fonts[:10], ", "))
	} else {
		fmt.Printf("  %d Familien: %s\n", len(fonts), strings.Join(fonts, ", "))
	}

	on, err := p.Autostart()
	report("Autostart lesen", err)
	fmt.Println("  aktiv:", on)

	p.Notify("Kumiki Deck", "Test ohne Tray (no-op)")
	report("Notify (ohne Tray)", nil)

	if *input {
		countdown(5, "Tastatur-Test (Editor fokussieren)")
		report("SendHotkey f13", p.SendHotkey("f13"))
		report("SendHotkey ctrl+shift+m", p.SendHotkey("ctrl+shift+m"))
		report("SendHotkey fehlerhaft", p.SendHotkey("ctrl+xyz"))
		report("TypeText", p.TypeText("Kumiki äöüß € 😀\nzweite Zeile"))
		report("MediaKey volup", p.MediaKey("volup"))
		report("MediaKey voldown", p.MediaKey("voldown"))
	}
	if *launch {
		report("OpenURL", p.OpenURL("https://example.com"))
		report("Launch notepad", p.Launch("notepad.exe", ""))
		report("RunCommand (hidden)", p.RunCommand(`echo hallo > "%TEMP%\kumikideck-check.txt"`, platform.RunOpts{Hidden: true}))
		report("RunCommand (sichtbar)", p.RunCommand(`echo sichtbar & pause`, platform.RunOpts{}))
	}
	if *autostart {
		report("SetAutostart(true)", p.SetAutostart(true, ""))
		on, err = p.Autostart()
		report("Autostart lesen", err)
		fmt.Println("  aktiv:", on)
		report("SetAutostart(false)", p.SetAutostart(false, ""))
		on, err = p.Autostart()
		report("Autostart lesen", err)
		fmt.Println("  aktiv:", on)
	}
	if *tray {
		go func() {
			time.Sleep(3 * time.Second)
			p.Notify("Kumiki Deck", "Ballon-Hinweis funktioniert.")
			time.Sleep(57 * time.Second)
			p.Quit()
		}()
		cb := platform.TrayCallbacks{
			OnOpen:      func() { fmt.Println("Tray: Einstellungen öffnen") },
			OnAutostart: func(v bool) { report(fmt.Sprintf("Tray: Autostart=%v", v), p.SetAutostart(v, "")) },
			Autostart:   func() bool { v, _ := p.Autostart(); return v },
			OnQuit:      func() { p.Quit() },
			Tooltip:     func() string { return "Kumiki Deck – Test " + time.Now().Format("15:04:05") },
		}
		fmt.Println("Tray läuft 60 s (Rechtsklick/Linksklick/Doppelklick testen) ...")
		report("RunTray", p.RunTray(cb))
	}
}
