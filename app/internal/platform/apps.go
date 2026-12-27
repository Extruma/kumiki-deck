// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package platform

import "strings"

// App ist ein startbarer Eintrag aus dem Startmenü (auch Microsoft-Store-Apps).
type App struct {
	Name string `json:"name"`
	ID   string `json:"id"`   // AppUserModelID oder Programmpfad
	Path string `json:"path"` // Wert für die Aktion „Programm starten“
}

// AppLister ist optional: Plattformen, die installierte Apps auflisten können.
type AppLister interface {
	Apps() ([]App, error)
}

// AppPath macht aus einer Startmenü-ID einen Pfad, den ShellExecute starten kann.
// Store-Apps (z. B. „SpotifyAB.SpotifyMusic_zpdnekdrzrea0!Spotify“) laufen über
// shell:AppsFolder\<ID>; echte Pfade bleiben unverändert.
func AppPath(id string) string {
	id = strings.TrimSpace(id)
	if id == "" || strings.HasPrefix(strings.ToLower(id), "shell:") || strings.Contains(id, `:\`) {
		return id
	}
	return `shell:AppsFolder\` + id
}

// IconExtractor ist optional: Plattformen, die Programmsymbole als PNG liefern können.
type IconExtractor interface {
	IconPNG(src string, index int) ([]byte, error)
}

// FolderPicker ist optional: Plattformen, die einen Ordner-Auswahldialog zeigen können.
// Leerer Pfad ohne Fehler = abgebrochen.
type FolderPicker interface {
	PickFolder(start string) (string, error)
}

// Firewall ist optional: Plattformen, die die Firewall-Freigabe prüfen und einrichten können.
type Firewall interface {
	// FirewallState: "ok", "blocked" (eine Regel blockiert die App) oder "unknown".
	FirewallState(exe string, port int) (string, error)
	// FixFirewall entfernt Sperrregeln für Kumiki Deck und erlaubt den Port im Heimnetz
	// (fragt per Windows-Dialog nach Administratorrechten).
	FixFirewall(port int) error
}
