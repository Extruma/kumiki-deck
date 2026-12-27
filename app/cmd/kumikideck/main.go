// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

// Kumiki Deck – Companion-App für den Kumiki als Touch-Stream-Deck.
//
// Windows-Build als GUI-Programm (ohne Konsolenfenster):
//
//	GOOS=windows GOARCH=amd64 go build -ldflags "-H windowsgui" -o kumikideck.exe ./cmd/kumikideck
//
// Flags: -no-tray (ohne Tray, Log auf stderr, Ende mit Strg+C), -config <dir>, -version.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/extruma/kumiki-deck/internal/config"
	"github.com/extruma/kumiki-deck/internal/engine"
	"github.com/extruma/kumiki-deck/internal/ha"
	"github.com/extruma/kumiki-deck/internal/logx"
	"github.com/extruma/kumiki-deck/internal/obs"
	"github.com/extruma/kumiki-deck/internal/platform"
	"github.com/extruma/kumiki-deck/internal/relay"
	"github.com/extruma/kumiki-deck/internal/remote"
	"github.com/extruma/kumiki-deck/internal/sender"
	"github.com/extruma/kumiki-deck/internal/server"
	"github.com/extruma/kumiki-deck/internal/sprite"
	"github.com/extruma/kumiki-deck/internal/twitch"
	"github.com/extruma/kumiki-deck/internal/update"
	"github.com/extruma/kumiki-deck/internal/youtube"
)

// Version der App (per -ldflags "-X main.Version=…" überschreibbar).
var Version = "0.8.1"

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "Kumiki Deck:", err)
		os.Exit(1)
	}
}

func run() error {
	noTray := flag.Bool("no-tray", false, "ohne Tray-Symbol laufen (Tests/Linux), Ende mit Strg+C")
	cfgDir := flag.String("config", "", "Konfigurationsordner (Standard: %APPDATA%\\KumikiDeck)")
	showVersion := flag.Bool("version", false, "Version anzeigen")
	updated := flag.Bool("updated", false, "nach einem Update gestartet (wartet, bis die alte Instanz beendet ist)")
	flag.Parse()
	if *showVersion {
		fmt.Println("Kumiki Deck", Version)
		return nil
	}

	dir := *cfgDir
	if dir == "" {
		d, err := config.DefaultDir()
		if err != nil {
			return fmt.Errorf("Konfigurationsordner nicht gefunden: %w", err)
		}
		dir = d
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("Ordner %s kann nicht angelegt werden: %w", dir, err)
	}

	log, err := logx.New(filepath.Join(dir, "kumikideck.log"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "Log-Datei nicht beschreibbar:", err)
	}
	defer log.Close()
	platform.OnBackgroundKill = func(cmd string, d time.Duration) {
		log.Errorf("Befehl ohne Fenster nach %v automatisch beendet (Höchstlaufzeit, einstellbar an der Taste): %s", d, cmd)
	}
	if *noTray {
		log.SetEcho(os.Stderr)
	}

	plat := platform.New()
	sessionFile := filepath.Join(dir, "session.token")
	ok, err := plat.SingleInstance("KumikiDeck")
	for i := 0; *updated && err == nil && !ok && i < 40; i++ { // alte Version beendet sich noch
		time.Sleep(500 * time.Millisecond)
		ok, err = plat.SingleInstance("KumikiDeck")
	}
	if err == nil && !ok {
		// Läuft schon → nur die Oberfläche der laufenden Instanz öffnen (mit deren
		// Sitzungstoken; die Datei ist nur für den Nutzer lesbar).
		if s, _, err := config.Load(dir); err == nil {
			tok, _ := os.ReadFile(sessionFile)
			_ = plat.OpenURL(uiURL(s.Current().UI.Port, strings.TrimSpace(string(tok))))
		}
		return nil
	}
	session, err := server.NewSessionToken()
	if err != nil {
		return fmt.Errorf("Sitzungstoken: %w", err)
	}
	if err := os.WriteFile(sessionFile, []byte(session), 0o600); err != nil {
		fmt.Fprintln(os.Stderr, "Sitzungstoken nicht speicherbar:", err)
	}

	store, res, err := config.Load(dir)
	if err != nil {
		log.Errorf("Konfiguration: %v", err)
		plat.Notify("Kumiki Deck", "Konfiguration konnte nicht geladen werden.")
		return err
	}
	if res.Recovered != "" {
		log.Errorf("%s", res.Recovered)
		plat.Notify("Kumiki Deck", res.Recovered)
	}
	if res.Migrated {
		log.Infof("Konfiguration auf Version 0.2 ergänzt (Relais-Topic erzeugt)")
	}
	cfg := store.Current()
	// Ab Widget 0.3 (Firmware 0.24, local_post) wird das Internet-Relais nicht mehr gebraucht:
	// standardmäßig aus. Wer es für ein altes Widget braucht, schaltet es im Assistenten wieder ein.
	if cfg.Relay.Enabled && !cfg.Relay.Keep {
		if c2, err := store.Update(func(c *config.Config) error { c.Relay.Enabled = false; return nil }); err == nil {
			cfg = c2
			log.Infof("Altes Relais (ntfy.sh) ausgeschaltet – Tastendrücke laufen direkt im Heimnetz")
		}
	}
	log.SetSecrets(secrets(cfg)...)
	log.Infof("Kumiki Deck %s startet (%s/%s), Konfig: %s", Version, runtime.GOOS, runtime.GOARCH, dir)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	obsc := obs.New(log)
	hac := ha.New(log)
	twc := twitch.New(log)
	ytc := youtube.New(log)
	sprites := &sprite.Cache{Dir: filepath.Join(dir, "assets")}
	pub := &sender.Publisher{Log: log}
	group := &sender.Group{Log: log} // Sender weiterer Kumikis
	group.Start(ctx)
	pin := &remote.Pin{}
	dev := &server.Device{Store: store, Log: log, Pin: pin}
	pcs := &remote.Client{Store: store}
	eng := engine.New(engine.Options{Store: store, Remote: pcs, Platform: plat, OBS: obsc, HA: hac, Twitch: twc, YouTube: ytc, Log: log,
		Notifier: fanout{pub, group}, Sprites: sprites, OnRelayed: dev.Seen})
	dev.Engine = eng
	pub.SetSource(eng)
	group.Source = eng.SourceFor
	sub := relay.New(log, eng.HandleRelay)
	obsc.OnChange(eng.Changed)
	hac.OnChange(eng.Changed)
	twc.OnChange(eng.LiveChanged)
	ytc.OnChange(eng.LiveChanged)
	apply := func(c *config.Config) {
		log.SetSecrets(secrets(c)...)
		o := c.Integrations.OBS
		obsc.Configure(o.Enabled, o.URL, o.Password)
		h := c.Integrations.HomeAssistant
		hac.Configure(h.Enabled, h.URL, h.Token, c.Entities())
		t := c.Integrations.Twitch
		twc.Configure(t.ClientID, t.Secret, c.TwitchLogins())
		ytc.Configure(c.Integrations.YouTube.APIKey, c.YouTubeChannels())
		sub.Configure(relay.Settings{Enabled: c.Relay.Enabled, Server: c.Relay.Server, Topic: c.Relay.Topic, Token: c.Relay.Token})
		pub.SetCredential(c.Sender)
		creds := map[string]sender.Credential{}
		for _, k := range c.Kumikis {
			if !k.Sender.Empty() {
				creds[k.ID] = k.Sender
			}
		}
		group.Sync(creds)
	}
	apply(cfg)
	store.Subscribe(apply)

	upd := &update.Checker{Current: Version, URL: cfg.General.UpdateURL, OnNew: func(in update.Info) {
		log.Infof("Neue Version %s verfügbar (installiert: %s) – %s", in.Latest, Version, in.URL)
		plat.Notify("Kumiki Deck", "Version "+in.Latest+" ist verfügbar. Details in den Einstellungen.")
	}}
	store.Subscribe(func(c *config.Config) { upd.SetURL(c.General.UpdateURL) })
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { defer wg.Done(); upd.Run(ctx, func() bool { return !store.Current().General.NoUpdates }) }()
	for _, f := range []func(context.Context){obsc.Run, hac.Run, twc.Run, ytc.Run, eng.Run, sub.Run, pub.Run} {
		wg.Add(1)
		go func(f func(context.Context)) { defer wg.Done(); f(ctx) }(f)
	}

	exe, _ := os.Executable()
	go update.Cleanup(ctx, exe)                        // Rest eines Updates (kumikideck.exe.old) entfernen
	go update.CleanupOld(ctx, exe, Version, log.Infof) // ältere kumikideck-<Version>.exe im selben Ordner
	if store.Current().General.Autostart {             // Autostart auf die aktuelle EXE zeigen lassen
		if err := plat.SetAutostart(true, exe); err != nil {
			log.Errorf("Autostart aktualisieren: %v", err)
		}
	}
	restart := false

	// Geräte-Server (HTTPS)
	cert, err := server.LoadOrCreateCert(dir)
	if err != nil {
		log.Errorf("Zertifikat: %v", err)
		return err
	}
	fp, _ := server.Fingerprint(cert)
	log.Infof("Zertifikat-Fingerabdruck: %s", fp)
	devSrv := server.NewDeviceServer(dev, cert, cfg.Device.Port)
	devLn, err := net.Listen("tcp", devSrv.Addr)
	if err != nil {
		log.Errorf("Geräte-Server: Port %d belegt? %v", cfg.Device.Port, err)
		plat.Notify("Kumiki Deck", fmt.Sprintf("Port %d ist belegt – der Kumiki kann sich nicht verbinden.", cfg.Device.Port))
	} else {
		go func() {
			if err := devSrv.ServeTLS(devLn, "", ""); err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Errorf("Geräte-Server: %v", err)
			}
		}()
		log.Infof("Geräte-Server läuft auf Port %d (HTTPS)", cfg.Device.Port)
	}

	// UI-Server (nur 127.0.0.1)
	ui := &server.UI{Store: store, Engine: eng, Device: dev, OBS: obsc, HA: hac, Twitch: twc, YouTube: ytc, Platform: plat, Log: log,
		Fingerprint: fp, Version: Version, ExePath: exe, AssetsDir: filepath.Join(dir, "assets"), Port: cfg.UI.Port,
		Session: session, Relay: sub, Sender: pub, Senders: group, Sprites: sprites, Update: upd, PCClient: pcs, Pin: pin}
	restartExe := exe
	ui.Restart = func(p string) { restart, restartExe = true, p; cancel(); plat.Quit() }
	wg.Add(1)
	go func() { defer wg.Done(); ui.RunWidgetCheck(ctx) }()
	wg.Add(1)
	go func() { defer wg.Done(); ui.RunFirewallCheck(ctx) }()
	uiSrv := server.NewUIServer(ui)
	dev.SetUI(ui)
	wg.Add(1)
	go func() { defer wg.Done(); ui.EnsureLinks(ctx) }()
	uiLn, err := net.Listen("tcp", uiSrv.Addr)
	uiOK := err == nil
	if err != nil {
		log.Errorf("UI-Server: Port %d belegt? %v", cfg.UI.Port, err)
		plat.Notify("Kumiki Deck", fmt.Sprintf("Port %d ist belegt – die Einstellungen sind nicht erreichbar.", cfg.UI.Port))
	} else {
		go func() {
			if err := uiSrv.Serve(uiLn); err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Errorf("UI-Server: %v", err)
			}
		}()
		log.Infof("Einstellungen: %s (über das Tray-Symbol öffnen)", uiURL(cfg.UI.Port, ""))
	}

	open := func() {
		if err := plat.OpenURL(uiURL(cfg.UI.Port, session)); err != nil {
			log.Errorf("Browser öffnen: %v", err)
		}
	}
	// ANNAHME: ui.openOnStart öffnet bei jedem Start; beim allerersten Start immer.
	if uiOK && (res.Created || cfg.UI.OpenOnStart) && !*noTray {
		go open()
	}

	quit := func() {
		cancel()
		plat.Quit()
	}
	if *noTray {
		sctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
		<-sctx.Done()
		stop()
	} else {
		go func() { // Ctrl+C/SIGTERM auch im Tray-Modus sauber behandeln
			sctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
			defer stop()
			<-sctx.Done()
			plat.Quit()
		}()
		err := plat.RunTray(platform.TrayCallbacks{
			OnOpen: open,
			OnAutostart: func(on bool) {
				if _, err := server.ApplyAutostart(plat, store, exe, on); err != nil {
					log.Errorf("Autostart: %v", err)
					plat.Notify("Kumiki Deck", "Autostart konnte nicht geändert werden.")
				}
			},
			Autostart: func() bool { on, _ := plat.Autostart(); return on },
			OnQuit:    quit,
			Tooltip: func() string {
				if dev.Status().Connected {
					return "Kumiki Deck – verbunden"
				}
				return "Kumiki Deck – wartet auf Kumiki"
			},
		})
		if err != nil {
			log.Errorf("Tray: %v", err)
		}
	}

	log.Infof("Kumiki Deck wird beendet")
	platform.StopBackground("") // unsichtbare Befehle nicht weiterlaufen lassen
	cancel()
	sctx, scancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer scancel()
	_ = devSrv.Shutdown(sctx)
	_ = uiSrv.Shutdown(sctx)
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-sctx.Done():
	}
	if restart {
		args := []string{"-updated"}
		if *cfgDir != "" {
			args = append(args, "-config", *cfgDir)
		}
		if *noTray {
			args = append(args, "-no-tray")
		}
		if err := exec.Command(restartExe, args...).Start(); err != nil {
			log.Errorf("Neustart nach Update: %v", err)
		}
	}
	return nil
}

// uiURL liefert die Adresse der Oberfläche, mit Sitzungstoken als ?s= (API.md 0.2).
func uiURL(port int, session string) string {
	u := "http://127.0.0.1:" + strconv.Itoa(port) + "/"
	if session != "" {
		u += "?s=" + session
	}
	return u
}

// fanout verteilt Engine-Ereignisse an mehrere Empfänger (Haupt-Sender und weitere Kumikis).
type fanout []interface{ Notify(string) }

func (f fanout) Notify(kind string) {
	for _, n := range f {
		n.Notify(kind)
	}
}

func secrets(c *config.Config) []string {
	out := []string{}
	for _, k := range c.Kumikis {
		out = append(out, k.Pass, k.Sender.Secret)
	}
	for _, p := range c.PCs {
		out = append(out, p.Token)
	}
	out = append(out, c.Remote.Token)
	return append(out, c.Device.Token, c.Device.KumikiPass, c.Integrations.OBS.Password, c.Integrations.HomeAssistant.Token,
		c.Integrations.Twitch.Secret, c.Integrations.YouTube.APIKey, c.Relay.Token, c.Relay.Topic, c.Sender.Secret)
}
