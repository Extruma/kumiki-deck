// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package config

import "github.com/extruma/kumiki-deck/internal/relay"

// newRelay liefert ein (ab Widget 0.3.0 standardmäßig ausgeschaltetes) Relais mit zufälligem Topic (bei Zufallsfehler
// ausgeschaltet; Load/Migrate versucht es dann erneut).
func newRelay() Relay {
	t, err := relay.NewTopic()
	if err != nil {
		return Relay{Server: relay.DefaultServer}
	}
	return Relay{Enabled: false, Server: relay.DefaultServer, Topic: t}
}

func st(label, icon, bg string) Style {
	return Style{Label: label, Icon: icon, BG: bg, FG: "FFFFFF", Shape: "rounded",
		Radius: 12, FontSize: 14, ShowLabel: true}
}

func btn(id string, row, col int, s Style, tap ...Action) Button {
	return Button{ID: id, Row: row, Col: col, RowSpan: 1, ColSpan: 1, Style: s,
		Mode: "normal", Tap: tap, TapAlt: []Action{}}
}

// Default liefert eine sinnvolle Beispielkonfiguration mit zwei Seiten
// („Streaming“ 2×4 und „Home Office“ 2×3) und neuem Relais-Topic. Das Token muss der
// Aufrufer setzen.
func Default() *Config {
	mic := btn("b1", 0, 0, st("Mikro", "mic", "30A46C"), Action{Type: "mic.toggle"})
	mic.On = OnStyle{Label: "Stumm", Icon: "mic-off", BG: "E5484D"}
	mic.Status = "mic.muted"

	live := btn("b2", 0, 1, st("Live", "live", "3A3A44"), Action{Type: "obs.stream", Do: "toggle"})
	live.On = OnStyle{Label: "Live!", BG: "E5484D"}
	live.Status = "obs.streaming"
	live.Confirm = true

	rec := btn("b3", 0, 2, st("Aufnahme", "rec", "3A3A44"), Action{Type: "obs.record", Do: "toggle"})
	rec.On = OnStyle{Label: "Nimmt auf", BG: "E5484D"}
	rec.Status = "obs.recording"

	chat := btn("b4", 0, 3, st("Chat", "chat", "6E56CF"), Action{Type: "url", URL: "https://dashboard.twitch.tv/"})

	cam := btn("b5", 1, 0, st("Kamera", "cam", "0091FF"), Action{Type: "obs.scene", Scene: "Kamera"})
	cam.On = OnStyle{BG: "F57A1F"}
	cam.Status = "obs.scene:Kamera"

	pause := btn("b6", 1, 1, st("Pause", "pause", "0091FF"), Action{Type: "obs.scene", Scene: "Pause"})
	pause.On = OnStyle{BG: "F57A1F"}
	pause.Status = "obs.scene:Pause"

	music := btn("b7", 1, 2, st("Musik", "play", "3A3A44"), Action{Type: "media", Key: "playpause"})
	nextPg := btn("b8", 1, 3, st("Büro", "next", "1E1E24"), Action{Type: "page", To: "next"})

	hoMic := btn("b1", 0, 0, st("Mikro", "mic", "30A46C"), Action{Type: "mic.toggle"})
	hoMic.On = OnStyle{Label: "Stumm", Icon: "mic-off", BG: "E5484D"}
	hoMic.Status = "mic.muted"

	teams := btn("b2", 0, 1, st("Teams-Mute", "mute", "4B53BC"), Action{Type: "hotkey", Keys: "ctrl+shift+m"})

	light := btn("b3", 0, 2, st("Licht", "light", "3A3A44"),
		Action{Type: "ha.service", Domain: "light", Service: "toggle", Entity: "light.buero"})
	light.On = OnStyle{Label: "Licht an", BG: "F5D90A", FG: "1E1E24"}
	light.Status = "ha.on:light.buero"

	desk := btn("b4", 1, 0, st("Desktop", "home", "3A3A44"), Action{Type: "hotkey", Keys: "win+d"})

	lock := btn("b5", 1, 1, st("Sperren", "lock", "3A3A44"),
		Action{Type: "run", Cmd: "rundll32.exe user32.dll,LockWorkStation", Hidden: true})
	lock.Confirm = true

	back := btn("b6", 1, 2, st("Streaming", "back", "1E1E24"), Action{Type: "page", To: "home"})

	return &Config{
		Version: 1,
		Device:  Device{Port: 8765},
		UI:      UI{Port: 8766, OpenOnStart: true},
		General: General{Autostart: false, ClickSound: true},
		Theme:   Theme{BG: "1E1E24", FG: "FFFFFF", Radius: 12, Font: "Segoe UI", Accent: "F57A1F"},
		Integrations: Integrations{
			OBS:           OBS{URL: "ws://127.0.0.1:4455"},
			HomeAssistant: HomeAssistant{URL: "http://homeassistant.local:8123"},
		},
		Relay:         newRelay(),
		ActiveProfile: "standard",
		Profiles: []Profile{{
			ID: "standard", Name: "Standard", Match: []string{},
			Pages: []Page{
				{ID: "p1", Name: "Streaming", Rows: 2, Cols: 4,
					Buttons: []Button{mic, live, rec, chat, cam, pause, music, nextPg}},
				{ID: "p2", Name: "Home Office", Rows: 2, Cols: 3,
					Buttons: []Button{hoMic, teams, light, desk, lock, back}},
			},
		}},
	}
}
