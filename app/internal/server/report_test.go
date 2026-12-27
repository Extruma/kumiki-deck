// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package server

import (
	"strings"
	"testing"

	"github.com/extruma/kumiki-deck/internal/config"
)

// Der Fehlerbericht darf kein Passwort, Token oder Schlüssel enthalten – auch nicht aus dem
// Protokoll, aus Adressen, Kopfzeilen, getipptem Text oder Befehlen.
func TestReportHasNoSecrets(t *testing.T) {
	e := newEnv(t)
	secrets := map[string]string{}
	add := func(name, v string) string { secrets[name] = v; return v }
	_, uerr := e.store.Update(func(c *config.Config) error {
		c.Device.Token = add("device", "DEVTOKEN-aaaaaaaaaaaaaaaaaaaaaaaaaaaa")
		c.Device.KumikiPass = add("kumikipass", "KUMIKI-pass-9876")
		c.Integrations.OBS.Password = add("obs", "OBS-pw-5555")
		c.Integrations.OBS.URL = "ws://obsuser:" + add("obsurl", "OBSURLPW-77") + "@127.0.0.1:4455"
		c.Integrations.HomeAssistant.Token = add("ha", "HATOKEN-eyJhbGciOiJIUzI1NiJ9")
		c.Integrations.HomeAssistant.URL = "http://ha.local:8123/?token=" + add("haurl", "HAURLTOKEN-1")
		c.Integrations.Twitch.Secret = add("twitch", "TWITCHSECRET-1")
		c.Integrations.YouTube.APIKey = add("yt", "AIzaYOUTUBEKEY-1")
		c.Relay.Token = add("relay", "RELAYTOKEN-1")
		c.Relay.Topic = add("topic", "RELAYTOPIC-geheim-1")
		c.Remote.Token = add("remote", "REMOTETOKEN-abcdefabcdefabcdef")
		c.Kumikis = []config.Kumiki{{ID: "k2", Name: "Büro", IP: "192.168.1.50", Pass: add("k2pass", "K2PASS-1")}}
		c.PCs = []config.PC{{ID: "pc1", Name: "Laptop", Hosts: []string{"192.168.1.60"}, Port: 8765, Token: add("pc", "PCTOKEN-123456789"), Fingerprint: strings.Repeat("AB:", 31) + "AB"}}
		b := &c.Profiles[0].Pages[0].Buttons[0]
		b.Tap = []config.Action{
			{Type: "http", Method: "POST", URL: "https://api.example.com/x?api_key=" + add("urlkey", "URLKEY-1"), Body: `{"password":"` + add("body", "BODYPW-1") + `"}`, Headers: map[string]string{"X-Auth": add("hdr", "HEADERVAL-1")}},
			{Type: "text", Text: add("typed", "MeinPasswort!2026")},
			{Type: "run", Cmd: "net use Z: \\\\nas\\share " + add("cmd", "CMDPW-1") + " /user:ich"},
		}
		return nil
	})
	if uerr != nil {
		t.Fatal(uerr)
	}
	// Geheimnisse, die ins Protokoll geraten sind (z. B. aus einer Fehlermeldung)
	e.ui.Log.Infof("Verbindung mit Authorization: Bearer %s fehlgeschlagen", "LOGBEARER-xyz123")
	e.ui.Log.Infof("Adresse https://x.local/?token=%s", "LOGTOKEN-xyz123")
	e.ui.Log.Infof("Gerät meldet password=%s", "LOGPW-xyz123")
	secrets["logbearer"], secrets["logtoken"], secrets["logpw"] = "LOGBEARER-xyz123", "LOGTOKEN-xyz123", "LOGPW-xyz123"
	if len(e.ui.Session) >= 4 {
		secrets["session"] = e.ui.Session
	}

	w := uiReq(t, e.ui.Handler(), "GET", "/api/report", nil, nil)
	body := w.Body.String()
	if w.Code != 200 || !strings.Contains(body, "Fehlerbericht") {
		t.Fatalf("%d", w.Code)
	}
	for name, v := range secrets {
		if strings.Contains(body, v) {
			t.Errorf("Geheimnis %q (%s) steht im Fehlerbericht", name, v)
		}
	}
	// Diagnose-Werte bleiben lesbar
	for _, keep := range []string{"Büro", "Laptop", `"type": "http"`, "api.example.com"} {
		if !strings.Contains(body, keep) {
			t.Errorf("%q fehlt im Bericht", keep)
		}
	}
}
