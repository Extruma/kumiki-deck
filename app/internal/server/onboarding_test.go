// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package server

import (
	"strings"
	"testing"

	"github.com/extruma/kumiki-deck/internal/config"
)

func TestResetAndWelcome(t *testing.T) {
	e := newEnv(t)
	h := e.ui.Handler()
	oldTok := e.store.Current().Device.Token
	e.store.Update(func(c *config.Config) error {
		c.Integrations.OBS.Password = "geheim"
		c.Profiles[0].Name = "Meins"
		return nil
	})
	w := uiReq(t, h, "POST", "/api/reset", strings.NewReader(`{"device":false}`), nil)
	c := e.store.Current()
	if w.Code != 200 || !c.General.Welcome || c.Device.Token == oldTok || c.Integrations.OBS.Password != "" || c.Profiles[0].Name == "Meins" {
		t.Fatalf("zurücksetzen: %d %s", w.Code, w.Body)
	}
	if bs, _ := e.store.Backups(); len(bs) == 0 {
		t.Fatal("keine Sicherung vor dem Zurücksetzen")
	}
	w = uiReq(t, h, "POST", "/api/welcome", strings.NewReader(`{"samples":false}`), nil)
	c = e.store.Current()
	if w.Code != 200 || c.General.Welcome || len(c.Profiles) != 1 || len(c.Profiles[0].Pages) != 1 || len(c.Profiles[0].Pages[0].Buttons) != 0 {
		t.Fatalf("willkommen: %d %s", w.Code, w.Body)
	}
}
