// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package engine

import (
	"context"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/extruma/kumiki-deck/internal/config"
	"github.com/extruma/kumiki-deck/internal/platform"
)

type fakeRemote struct {
	mu   sync.Mutex
	runs []string
}

func (f *fakeRemote) Run(_ context.Context, id string, a config.Action) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if a.PC != "" || len(a.PCs) > 0 {
		f.runs = append(f.runs, "LEAK")
	}
	f.runs = append(f.runs, id+":"+a.Type)
	return nil
}

func (f *fakeRemote) got() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := append([]string(nil), f.runs...)
	sort.Strings(out)
	return out
}

func testPC(id, name string) config.PC {
	return config.PC{ID: id, Name: name, Hosts: []string{"10.0.0.2"}, Port: 8765, Token: "t", Fingerprint: strings.Repeat("A", 95)}
}

func setupPCs(t *testing.T, profPC string) (*Engine, *platform.Fake, *fakeRemote) {
	t.Helper()
	c := config.Default()
	c.Device.Token = strings.Repeat("a", 32)
	c.PCs = []config.PC{testPC("pc1", "Laptop"), testPC("pc2", "Wohnzimmer")}
	c.Profiles[0].PC = profPC
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	pf := &platform.Fake{}
	rm := &fakeRemote{}
	e := New(Options{Store: config.NewMemStore("", c), Platform: pf, OBS: &fakeOBS{}, Now: time.Now, Notifier: &recNotifier{}, Remote: rm})
	return e, pf, rm
}

func TestTargetsProfileDefault(t *testing.T) {
	e, pf, rm := setupPCs(t, "pc1")
	pid := e.store.Current().Profiles[0].ID
	acts := []config.Action{
		{Type: "hotkey", Keys: "CTRL+A"},                              // Profil-Standard → Laptop
		{Type: "hotkey", Keys: "CTRL+B", PC: "local"},                 // ausdrücklich hier
		{Type: "hotkey", Keys: "CTRL+C", PC: "pc2"},                   // ausdrücklich Wohnzimmer
		{Type: "page", To: e.store.Current().Profiles[0].Pages[0].ID}, // Navigation bleibt immer hier
	}
	if err := e.runActions(context.Background(), pid, acts); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(rm.got(), ","); got != "pc1:hotkey,pc2:hotkey" {
		t.Fatalf("remote = %s", got)
	}
	if calls := strings.Join(pf.Calls(), "|"); !strings.Contains(calls, "SendHotkey CTRL+B") || strings.Contains(calls, "CTRL+A") {
		t.Fatalf("lokal = %s", calls)
	}
}

func TestTargetsMultiple(t *testing.T) {
	e, pf, rm := setupPCs(t, "")
	pid := e.store.Current().Profiles[0].ID
	a := config.Action{Type: "launch", Path: `C:\Spiel.exe`, PCs: []string{"local", "pc1", "pc2"}}
	if err := e.runActions(context.Background(), pid, []config.Action{a}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(rm.got(), ","); got != "pc1:launch,pc2:launch" {
		t.Fatalf("remote = %s", got)
	}
	if calls := strings.Join(pf.Calls(), "|"); !strings.Contains(calls, `Launch C:\Spiel.exe`) {
		t.Fatalf("lokal = %s", calls)
	}
	// Ohne Profil-Standard läuft eine Aktion ohne Auswahl hier (wie bisher)
	pf.ResetCalls()
	if err := e.runActions(context.Background(), pid, []config.Action{{Type: "hotkey", Keys: "F1"}}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(pf.Calls(), "|"), "SendHotkey F1") {
		t.Fatal("F1 nicht lokal ausgeführt")
	}
}

func TestRunRemoteStaysLocal(t *testing.T) {
	e, pf, rm := setupPCs(t, "pc1")
	if err := e.RunRemote(context.Background(), config.Action{Type: "hotkey", Keys: "F2", PCs: []string{"pc2"}}); err != nil {
		t.Fatal(err)
	}
	if len(rm.got()) != 0 || !strings.Contains(strings.Join(pf.Calls(), "|"), "SendHotkey F2") {
		t.Fatalf("remote=%v lokal=%v", rm.got(), pf.Calls())
	}
}

func TestDownPCButtonRed(t *testing.T) {
	e, _, _ := setupPCs(t, "pc1") // Standard-PC des Profils: pc1
	m0 := e.BuildModel(false)
	var hot int // Tasten mit Aktion, die auf einem anderen PC laufen kann
	prof := e.store.Current().Profiles[0]
	for _, b := range prof.Pages[0].Buttons {
		for _, a := range b.Tap {
			if config.RemoteOK(a.Type) {
				hot++
				break
			}
		}
	}
	if hot == 0 {
		t.Skip("Standardprofil ohne PC-fähige Taste")
	}
	for _, b := range m0.Pages[0].B {
		if b.Bg == DownBG {
			t.Fatal("rot, obwohl alle PCs erreichbar")
		}
	}
	seq := e.Seq()
	e.SetPCDown(map[string]bool{"pc1": true})
	if e.Seq() == seq {
		t.Fatal("kein neues Modell")
	}
	red := 0
	for _, b := range e.BuildModel(false).Pages[0].B {
		if b.Bg == DownBG {
			red++
		}
	}
	if red != hot {
		t.Fatalf("%d rote Tasten, erwartet %d", red, hot)
	}
	if got := e.PCDown(); len(got) != 1 || got[0] != "pc1" {
		t.Fatalf("PCDown %v", got)
	}
	seq = e.Seq()
	e.SetPCDown(map[string]bool{"pc1": true}) // unverändert → kein neues Modell
	if e.Seq() != seq {
		t.Fatal("neues Modell ohne Änderung")
	}
	e.SetPCDown(map[string]bool{})
	for _, b := range e.BuildModel(false).Pages[0].B {
		if b.Bg == DownBG {
			t.Fatal("noch rot")
		}
	}
}
