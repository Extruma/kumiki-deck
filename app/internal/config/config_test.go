// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func validCfg(t *testing.T) *Config {
	t.Helper()
	c := Default()
	tok, err := NewToken()
	if err != nil {
		t.Fatal(err)
	}
	c.Device.Token = tok
	return c
}

func TestDefaultValid(t *testing.T) {
	c := validCfg(t)
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	if len(c.Device.Token) != 32 {
		t.Fatal("Token-Länge")
	}
	if c.Profiles[0].Pages[0].Name != "Streaming" || c.Profiles[0].Pages[1].Name != "Home Office" {
		t.Fatal("Seiten")
	}
	for _, p := range c.Profiles[0].Pages {
		for _, b := range p.Buttons {
			if n := len([]rune(b.Style.Label)); n > 12 {
				t.Errorf("Label zu lang: %s", b.Style.Label)
			}
		}
	}
}

func TestValidateErrors(t *testing.T) {
	cases := []struct {
		mod  func(c *Config)
		path string
	}{
		{func(c *Config) { c.Profiles[0].Pages[0].Rows = 4 }, "profiles[0].pages[0].rows"},
		{func(c *Config) { c.Profiles[0].Pages[0].Buttons[1].Col = 0 }, "profiles[0].pages[0].buttons[1]"},
		{func(c *Config) { c.Profiles[0].Pages[1].Buttons[2].ColSpan = 2 }, "profiles[0].pages[1].buttons[2]"},
		{func(c *Config) { c.Profiles[0].Pages[0].Buttons[0].Style.BG = "#fff" }, "profiles[0].pages[0].buttons[0].style.bg"},
		{func(c *Config) { c.Profiles[0].Pages[0].Buttons[0].Tap[0].Type = "foo" }, "profiles[0].pages[0].buttons[0].tap[0].type"},
		{func(c *Config) { c.Profiles[0].Pages[0].Buttons[0].Tap = []Action{{Type: "delay", MS: 20000}} }, "profiles[0].pages[0].buttons[0].tap[0].ms"},
		{func(c *Config) { c.ActiveProfile = "x" }, "activeProfile"},
		{func(c *Config) { c.Profiles[0].Pages[0].Buttons[0].Status = "abc" }, "profiles[0].pages[0].buttons[0].status"},
	}
	for i, tc := range cases {
		c := validCfg(t)
		tc.mod(c)
		err := c.Validate()
		var ve *ValidationError
		if !errors.As(err, &ve) || ve.Path != tc.path {
			t.Errorf("Fall %d: %v", i, err)
		}
	}
}

func TestMaskUnmask(t *testing.T) {
	c := validCfg(t)
	c.Integrations.OBS.Password = "pw"
	m := c.Masked()
	if m.Device.Token != Mask || m.Integrations.OBS.Password != Mask || m.Integrations.HomeAssistant.Token != "" {
		t.Fatal("Maskierung")
	}
	m.Unmask(c)
	if m.Device.Token != c.Device.Token || m.Integrations.OBS.Password != "pw" {
		t.Fatal("Unmask")
	}
	e := c.WithoutSecrets()
	b, _ := json.Marshal(e)
	if strings.Contains(string(b), c.Device.Token) || strings.Contains(string(b), `"pw"`) {
		t.Fatal("Export enthält Geheimnisse")
	}
}

func TestShowLabelDefault(t *testing.T) {
	var s Style
	if err := json.Unmarshal([]byte(`{"label":"x"}`), &s); err != nil || !s.ShowLabel {
		t.Fatal("showLabel default")
	}
	if err := json.Unmarshal([]byte(`{"showLabel":false}`), &s); err != nil || s.ShowLabel {
		t.Fatal("showLabel false")
	}
}

func TestStoreSaveLoad(t *testing.T) {
	dir := t.TempDir()
	s, res, err := Load(dir)
	if err != nil || !res.Created {
		t.Fatal(err, res)
	}
	p := filepath.Join(dir, FileName)
	if runtime.GOOS != "windows" {
		st, _ := os.Stat(p)
		if st.Mode().Perm() != 0o600 {
			t.Fatalf("Rechte %v", st.Mode())
		}
	}
	called := 0
	s.Subscribe(func(*Config) { called++ })
	if _, err := s.Update(func(c *Config) error { c.General.ClickSound = false; return nil }); err != nil {
		t.Fatal(err)
	}
	if called != 1 {
		t.Fatal("Subscriber")
	}
	if _, err := os.Stat(p + ".bak"); err != nil {
		t.Fatal("kein Backup")
	}
	s2, res2, err := Load(dir)
	if err != nil || res2.Created || s2.Current().General.ClickSound {
		t.Fatal("Neu laden", err)
	}
	// ungültige Änderung wird nicht gespeichert
	if _, err := s.Update(func(c *Config) error { c.Profiles = nil; return nil }); err == nil {
		t.Fatal("ungültige Konfig gespeichert")
	}
	// defekte Datei → Backup
	os.WriteFile(p, []byte("{kaputt"), 0o600)
	s3, res3, err := Load(dir)
	if err != nil || res3.Recovered == "" || s3.Current() == nil {
		t.Fatal("Recovery", err)
	}
	if _, err := os.Stat(p + ".defekt"); err != nil {
		t.Fatal("defekt-Datei fehlt")
	}
}

func TestMigrateFrom01(t *testing.T) {
	dir := t.TempDir()
	c := validCfg(t)
	b, _ := json.Marshal(c)
	// 0.1-Datei: ohne relay/sender
	var raw map[string]any
	json.Unmarshal(b, &raw)
	delete(raw, "relay")
	delete(raw, "sender")
	b, _ = json.Marshal(raw)
	if err := os.WriteFile(filepath.Join(dir, FileName), b, 0o600); err != nil {
		t.Fatal(err)
	}
	s, res, err := Load(dir)
	if err != nil || !res.Migrated {
		t.Fatalf("%v %+v", err, res)
	}
	r := s.Current().Relay
	if !r.Enabled || r.Server != "https://ntfy.sh" || len(r.Topic) != 29 || !strings.HasPrefix(r.Topic, "kd-") {
		t.Fatalf("Relais %+v", r)
	}
	// gespeichert: zweites Laden migriert nicht erneut, Topic bleibt
	s2, res2, err := Load(dir)
	if err != nil || res2.Migrated || s2.Current().Relay.Topic != r.Topic {
		t.Fatalf("%v %+v", err, res2)
	}
	// ausgeschaltetes Relais bleibt aus
	s2.Update(func(c *Config) error { c.Relay.Enabled = false; return nil })
	s3, _, _ := Load(dir)
	if s3.Current().Relay.Enabled {
		t.Fatal("Relais wieder eingeschaltet")
	}
}

func TestRelaySenderSecrets(t *testing.T) {
	c := validCfg(t)
	c.Relay.Token = "tk_geheim"
	c.Sender = Sender{Sender: strings.Repeat("a", 24), Topic: "deck", Secret: strings.Repeat("b", 64), Device: "192.168.1.9"}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	m := c.Masked()
	if m.Relay.Token != Mask || m.Sender.Secret != Mask || m.Relay.Topic != c.Relay.Topic || m.Sender.Sender != c.Sender.Sender {
		t.Fatalf("Maskierung %+v %+v", m.Relay, m.Sender)
	}
	m.Unmask(c)
	if m.Relay.Token != "tk_geheim" || m.Sender.Secret != c.Sender.Secret {
		t.Fatal("Unmask")
	}
	x := c.WithoutSecrets()
	if x.Relay.Token != "" || x.Relay.Topic != "" || !x.Sender.Empty() {
		t.Fatal("Export")
	}
	x.KeepSecrets(c)
	if x.Relay.Topic != c.Relay.Topic || x.Sender != c.Sender || x.Relay.Token != "tk_geheim" {
		t.Fatal("Import")
	}
	for i, mod := range []func(*Config){
		func(c *Config) { c.Relay.Topic = "a/b" },
		func(c *Config) { c.Relay.Server = "ftp://x" },
		func(c *Config) { c.Relay.Token = "a b" },
		func(c *Config) { c.Sender.Device = "8.8.8.8" },
		func(c *Config) { c.Sender.Secret = "xyz" },
	} {
		d := c.Clone()
		mod(d)
		if d.Validate() == nil {
			t.Errorf("Fall %d müsste ungültig sein", i)
		}
	}
}

func TestPageBudget(t *testing.T) {
	c := validCfg(t)
	pg := &c.Profiles[0].Pages[0] // 8 Tasten mit Symbol und Label
	if b := PageBudget(pg); b.Mode != "voll" || b.Entries != StatusEntries+8*3 || b.Pixels != 8*256 {
		t.Fatalf("%+v", b)
	}
	if len(c.Warnings()) != 0 {
		t.Fatal("keine Warnung erwartet")
	}
	// 3×5 = 15 Tasten mit Symbol + Label → 46 Einträge → Modus symbol (31)
	pg.Rows, pg.Cols = 3, 5
	pg.Buttons = nil
	for i := 0; i < 15; i++ {
		b := btn("x"+string(rune('a'+i)), i/5, i%5, st("T", "star", "3A3A44"))
		pg.Buttons = append(pg.Buttons, b)
	}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	if b := PageBudget(pg); b.Mode != "symbol" || b.Entries != 46 {
		t.Fatalf("%+v", b)
	}
	w := c.Warnings()
	if len(w) != 1 || w[0].Path != "profiles[0].pages[0]" || !strings.Contains(w[0].Msg, "Beschriftung") {
		t.Fatalf("%+v", w)
	}
	// SVG-Bild zählt nicht als Symbol, PNG schon
	b := Button{Style: Style{Image: "0123456789abcdef.svg"}}
	if b.HasIcon() {
		t.Fatal("SVG")
	}
	b.Style.Image = "0123456789abcdef.png"
	if !b.HasIcon() {
		t.Fatal("PNG")
	}
}

func TestTransposeAndPortraitMigration(t *testing.T) {
	c := Default()
	c.General.Portrait, c.General.OrientSet = false, false
	c.Profiles[0].Pages[0].Rows, c.Profiles[0].Pages[0].Cols = 3, 5
	b := &c.Profiles[0].Pages[0].Buttons[0]
	b.Row, b.Col, b.RowSpan, b.ColSpan = 1, 3, 1, 2
	if _, err := c.Migrate(); err != nil {
		t.Fatal(err)
	}
	pg := c.Profiles[0].Pages[0]
	if !c.General.Portrait || pg.Rows != 5 || pg.Cols != 3 {
		t.Fatalf("nicht gedreht: %v %dx%d", c.General.Portrait, pg.Rows, pg.Cols)
	}
	if b := pg.Buttons[0]; b.Row != 3 || b.Col != 1 || b.RowSpan != 2 || b.ColSpan != 1 {
		t.Fatalf("Taste: %+v", b)
	}
	if ch, _ := c.Migrate(); ch {
		t.Fatal("zweite Migration darf nichts ändern")
	}
}

func TestMigrateLabel2(t *testing.T) {
	c := validCfg(t)
	b := &c.Profiles[0].Pages[0].Buttons[0]
	b.Style.Label, b.Style.Label2 = "CPU", "{cpu}"
	b.On.Label, b.On.Label2 = "", "{title}"
	if ch, err := c.Migrate(); err != nil || !ch {
		t.Fatal(ch, err)
	}
	if b.Style.Label != "CPU{br}{cpu}" || b.Style.Label2 != "" || b.On.Label != "{title}" || b.On.Label2 != "" {
		t.Fatalf("%+v %+v", b.Style, b.On)
	}
}

func TestPCTargetsValidate(t *testing.T) {
	base := func() *Config {
		c := Default()
		c.Device.Token = strings.Repeat("a", 32)
		c.PCs = []PC{{ID: "pc1", Name: "Laptop", Hosts: []string{"10.0.0.2"}, Port: 8765, Token: "t", Fingerprint: strings.Repeat("A", 95)}}
		return c
	}
	c := base()
	c.Profiles[0].PC = "pc1"
	c.Profiles[0].Pages[0].Buttons[0].Tap = []Action{{Type: "hotkey", Keys: "F1", PCs: []string{"local", "pc1"}}}
	if err := c.Validate(); err != nil {
		t.Fatalf("gültig erwartet: %v", err)
	}
	c = base()
	c.Profiles[0].PC = "pc9"
	if err := c.Validate(); err == nil {
		t.Fatal("unbekannter Profil-PC muss abgelehnt werden")
	}
	c = base()
	c.Profiles[0].Pages[0].Buttons[0].Tap = []Action{{Type: "hotkey", Keys: "F1", PCs: []string{"pc1", "pc1"}}}
	if err := c.Validate(); err == nil {
		t.Fatal("doppelter PC muss abgelehnt werden")
	}
	c = base()
	c.Profiles[0].Pages[0].Buttons[0].Tap = []Action{{Type: "page", To: c.Profiles[0].Pages[0].ID, PCs: []string{"pc1"}}}
	if err := c.Validate(); err == nil {
		t.Fatal("Navigation auf anderem PC muss abgelehnt werden")
	}
	if got := (Action{Type: "hotkey"}).Targets(&Profile{PC: "pc1"}); len(got) != 1 || got[0] != "pc1" {
		t.Fatalf("Targets = %v", got)
	}
	if got := (Action{Type: "page"}).Targets(&Profile{PC: "pc1"}); len(got) != 1 || got[0] != "" {
		t.Fatalf("Navigation Targets = %v", got)
	}
}
