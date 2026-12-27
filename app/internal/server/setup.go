// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/extruma/kumiki-deck/internal/config"
	"github.com/extruma/kumiki-deck/internal/sender"
	"github.com/extruma/kumiki-deck/internal/widgetup"
)

// SetupStep ist ein sichtbarer Schritt des Einrichtungsassistenten.
type SetupStep struct {
	Name  string `json:"name"`
	State string `json:"state"` // wait, run, ok, skip, fail
	Msg   string `json:"msg,omitempty"`
}

type setupJob struct {
	mu      sync.Mutex
	Running bool        `json:"running"`
	Done    bool        `json:"done"`
	OK      bool        `json:"ok"`
	Steps   []SetupStep `json:"steps"`
	Other   string      `json:"other,omitempty"` // Kumiki ist schon mit diesem anderen PC verbunden (abgebrochen)
}

var setup setupJob

func (j *setupJob) snapshot() setupJob {
	j.mu.Lock()
	defer j.mu.Unlock()
	return setupJob{Running: j.Running, Done: j.Done, OK: j.OK, Other: j.Other, Steps: append([]SetupStep(nil), j.Steps...)}
}

func (j *setupJob) set(i int, state, msg string) {
	j.mu.Lock()
	j.Steps[i].State, j.Steps[i].Msg = state, msg
	j.mu.Unlock()
}

// setupStatus: GET /api/setup → Fortschritt des Assistenten.
func (u *UI) setupStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, setup.snapshot())
}

// setupStart: POST /api/setup {"ip","password","name","topic"} → richtet alles ein:
// entsperren, Widget installieren, Sender koppeln und importieren, Freigaben eintragen, testen.
func (u *UI) setupStart(w http.ResponseWriter, r *http.Request) {
	var in struct {
		IP       string `json:"ip"`
		Password string `json:"password"`
		Name     string `json:"name"`   // Name des Senders am Kumiki (Standard: Rechnername)
		Kumiki   string `json:"kumiki"` // ID eines weiteren Kumiki ("" = Haupt-Kumiki)
		Force    bool   `json:"force"`  // auch wenn der Kumiki schon mit einem anderen PC verbunden ist
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&in)
	in.IP = strings.TrimSpace(in.IP)
	if in.Kumiki != "" {
		k := u.Store.Current().Kumiki(in.Kumiki)
		if k == nil {
			writeErr(w, http.StatusBadRequest, "Diesen Kumiki gibt es nicht.")
			return
		}
		in.IP = k.IP
	} else if in.IP == "" {
		in.IP = kumikiIP(u.Store.Current()) // z. B. aus „Widget-Update“
	}
	if _, err := widgetup.NewClient(in.IP); err != nil {
		writeErr(w, http.StatusBadRequest, "Bitte die IP-Adresse des Kumiki eintragen (z. B. 172.16.1.158).")
		return
	}
	setup.mu.Lock()
	if setup.Running {
		setup.mu.Unlock()
		writeErr(w, http.StatusConflict, "Die Einrichtung läuft bereits.")
		return
	}
	names := []string{"Kumiki erreichen", "Geräteseite entsperren", "Widget installieren", "Sender koppeln und importieren", "Freigaben und Ton eintragen", "Verbindung testen"}
	setup.Steps = make([]SetupStep, len(names))
	for i, n := range names {
		setup.Steps[i] = SetupStep{Name: n, State: "wait"}
	}
	setup.Running, setup.Done, setup.OK, setup.Other = true, false, false, ""
	setup.mu.Unlock()

	// IP und (falls neu eingegeben) Passwort merken
	_, _ = u.Store.Update(func(c *config.Config) error {
		pw := in.Password != "" && in.Password != config.Mask
		if k := c.Kumiki(in.Kumiki); k != nil {
			if pw {
				k.Pass = in.Password
			}
			return nil
		}
		c.Device.Kumiki = in.IP
		if pw {
			c.Device.KumikiPass = in.Password
		}
		return nil
	})
	go u.runSetup(in.IP, senderName(in.Name), in.Kumiki, in.Force)
	writeJSON(w, 202, setup.snapshot())
}

func (u *UI) runSetup(ip, name, dev string, force bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	if _, err := u.Store.Backup("vor-einrichtung"); err != nil {
		u.Log.Errorf("Sicherung vor Einrichtung: %v", err)
	}
	ok := false
	defer func() {
		setup.mu.Lock()
		setup.Running, setup.Done, setup.OK = false, true, ok
		setup.mu.Unlock()
		go u.CheckWidget(context.Background()) // Versionsanzeige in der Übersicht auffrischen
	}()
	fail := func(i int, err error) {
		setup.set(i, "fail", err.Error())
		for j := i + 1; j < len(setup.Steps); j++ {
			setup.set(j, "skip", "")
		}
		u.Log.Errorf("Einrichtung: %s: %v", setup.Steps[i].Name, err)
	}
	cfg := u.Store.Current()
	c, _ := u.kumiki(ip)

	// 1. erreichen (entsperrt bei Bedarf automatisch mit dem hinterlegten Passwort)
	setup.set(0, "run", "")
	ver, _, err := c.Installed(ctx)
	if errors.Is(err, widgetup.ErrLocked) {
		setup.set(0, "ok", ip)
		msg := "Die Geräteseite ist gesperrt – bitte das Passwort des Kumiki eingeben"
		if c.Password != "" {
			msg = "Passwort falsch oder Entsperren abgelehnt"
		}
		fail(1, errors.New(msg))
		return
	}
	if err != nil {
		fail(0, err)
		return
	}
	setup.set(0, "ok", ip)

	// 2. entsperren
	if c.Session != "" {
		setup.set(1, "ok", "mit Passwort entsperrt")
	} else {
		setup.set(1, "skip", "Geräteseite nicht gesperrt")
	}

	// Schon mit einem anderen PC verbunden? Dann nicht stillschweigend umhängen
	// (sonst verliert der andere PC den Kumiki) – lieber diesen PC dort koppeln.
	if !force && ver != "" {
		if h := c.GrantedHost(ctx); h != "" && !isOwnHost(h) {
			setup.mu.Lock()
			setup.Other = h
			setup.mu.Unlock()
			fail(2, errors.New("Dieser Kumiki ist schon mit dem PC "+h+" verbunden. Koppel diesen PC lieber mit dem anderen (Einstellungen → Weitere PCs) – dann siehst du hier dieselben Decks."))
			return
		}
	}

	// 3. Widget installieren (nur wenn nötig)
	setup.set(2, "run", "")
	want := widgetup.BundledVersion()
	if ver == want {
		setup.set(2, "skip", "Version "+ver+" ist schon installiert")
	} else {
		if err := c.Install(ctx, nil); err != nil {
			fail(2, err)
			return
		}
		setup.set(2, "ok", "Version "+want)
	}

	// 4. Sender koppeln und importieren
	setup.set(3, "run", "")
	raw, err := c.PairSender(ctx, name, "deck")
	if err != nil {
		fail(3, err)
		return
	}
	var m map[string]any
	if json.Unmarshal(raw, &m) == nil {
		if d, _ := m["device"].(string); d == "" {
			m["device"] = ip // Senderdatei enthält evtl. keine Adresse
		}
		raw, _ = json.Marshal(m)
	}
	{
		var dbg map[string]any
		if json.Unmarshal(raw, &dbg) == nil {
			delete(dbg, "secret")
			if d, _ := json.Marshal(dbg); d != nil {
				u.Log.Infof("Einrichtung: Senderdatei vom Kumiki (ohne Schlüssel): %s", d)
			}
		}
	}
	cred, err := sender.ParseCredential(raw)
	if err != nil {
		fail(3, err)
		return
	}
	if _, err := u.Store.Update(func(c *config.Config) error {
		if k := c.Kumiki(dev); k != nil {
			k.Sender = cred
		} else {
			c.Sender = cred
		}
		return nil
	}); err != nil {
		fail(3, err)
		return
	}
	u.Log.Infof("Lokaler Sender automatisch gekoppelt (Kumiki %s, Topic %s)", cred.Device, cred.Topic)
	setup.set(3, "ok", "Name "+name+", Topic "+cred.Topic)

	// 5. Freigaben
	setup.set(4, "run", "")
	cfg = u.Store.Current()
	snd := cfg.General.ClickSound
	rep := c.Configure(ctx, widgetup.Params{DeviceIP: ip, Port: cfg.Device.Port, Fingerprint: u.Fingerprint, DeviceToken: cfg.Device.Token, Sound: &snd})
	open := []string{}
	for _, m := range rep.Manual {
		if !strings.Contains(m, "Lokaler Sender") {
			open = append(open, m)
		}
	}
	if len(open) > 0 || !stepsOK(rep.Steps) {
		msg := strings.Join(open, " ")
		for _, s := range rep.Steps {
			if !s.OK {
				msg = s.Name + ": " + s.Msg + " " + msg
			}
		}
		fail(4, errors.New(strings.TrimSpace(msg)))
		return
	}
	if err := c.Enable(ctx); err != nil {
		fail(4, errors.New("Widget einschalten: "+err.Error()))
		return
	}
	setup.set(4, "ok", "model, press, Ton – Widget eingeschaltet")

	// 6. testen
	setup.set(5, "run", "")
	pub := u.Sender
	if dev != "" && u.Senders != nil {
		pub = u.Senders.Get(dev)
	}
	if pub != nil {
		// Nach dem Speichern startet das Widget neu – kurz warten und bis zu dreimal versuchen.
		var terr error
		for try := 0; try < 3; try++ {
			time.Sleep(time.Duration(1500+try*1500) * time.Millisecond)
			if _, terr = pub.Test(ctx); terr == nil {
				break
			}
		}
		if terr != nil {
			u.Log.Infof("Einrichtung: Widget-Einstellungen beim Sender-Fehler: %s", trunc(c.Settings(ctx)))
			fail(5, errors.New("Sender-Test: "+terr.Error()))
			return
		}
	}
	setup.set(5, "ok", "Sender-Ereignis angenommen")
	ok = true
	u.Log.Infof("Einrichtung abgeschlossen (Kumiki %s)", ip)
}

func stepsOK(s []widgetup.Step) bool {
	for _, x := range s {
		if !x.OK {
			return false
		}
	}
	return true
}

// senderName macht aus einer Eingabe (oder dem Rechnernamen) einen gültigen Sendernamen:
// höchstens 40 Zeichen, nur druckbare Zeichen ohne Steuerzeichen.
func senderName(in string) string {
	n := strings.TrimSpace(in)
	if n == "" {
		n = DefaultSenderName()
	}
	var b strings.Builder
	for _, r := range n {
		if r >= 32 && r != 127 && b.Len() < 40 {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "PC"
	}
	return b.String()
}

// DefaultSenderName ist der Rechnername (z. B. „YANNIK-PC“), sonst „PC“.
func DefaultSenderName() string {
	h, err := os.Hostname()
	if err != nil || strings.TrimSpace(h) == "" {
		return "PC"
	}
	if i := strings.IndexByte(h, '.'); i > 0 {
		h = h[:i]
	}
	if len(h) > 40 {
		h = h[:40]
	}
	return h
}

// isOwnHost: Ist h eine Adresse oder der Name dieses PCs?
func isOwnHost(h string) bool {
	if h == "localhost" || h == "127.0.0.1" {
		return true
	}
	for _, a := range LocalIPv4() {
		if a == h {
			return true
		}
	}
	name, _ := os.Hostname()
	return name != "" && strings.EqualFold(name, h)
}
