// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

// Package e2e prüft den Weg Kumiki → Relais (ntfy) → Engine → Plattform und zurück
// Engine → lokaler Sender (HMAC) → Kumiki mit nachgebauten Servern.
package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/extruma/kumiki-deck/internal/config"
	"github.com/extruma/kumiki-deck/internal/engine"
	"github.com/extruma/kumiki-deck/internal/platform"
	"github.com/extruma/kumiki-deck/internal/relay"
	"github.com/extruma/kumiki-deck/internal/sender"
	"github.com/extruma/kumiki-deck/internal/sender/sendertest"
)

// fakeNtfy streamt pro Abo eine open-Zeile und danach alles, was über send kommt.
type fakeNtfy struct {
	topic string
	msgs  chan string
	mu    sync.Mutex
	auth  []string
}

func (f *fakeNtfy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet || r.URL.Path != "/"+f.topic+"/json" {
		http.NotFound(w, r)
		return
	}
	f.mu.Lock()
	f.auth = append(f.auth, r.Header.Get("Authorization"))
	f.mu.Unlock()
	w.Header().Set("Content-Type", "application/x-ndjson")
	fl := w.(http.Flusher)
	fmt.Fprintf(w, `{"id":"open1","time":%d,"event":"open","topic":%q}`+"\n", time.Now().Unix(), f.topic)
	fl.Flush()
	n := 0
	for {
		select {
		case <-r.Context().Done():
			return
		case body := <-f.msgs:
			n++
			fmt.Fprintf(w, `{"id":"msg%d","time":%d,"event":"message","topic":%q,"message":%q}`+"\n", n, time.Now().Unix(), f.topic, body)
			fl.Flush()
		}
	}
}

func TestRelayToActionToSender(t *testing.T) {
	cred := sender.Credential{Sender: "00112233445566778899aabb", Topic: "deck",
		Secret: strings.Repeat("5a", 32), Device: "192.168.1.20"}
	ntfy := &fakeNtfy{topic: "kd-e2etestabcdefghijklmnopqr", msgs: make(chan string, 4)}
	ns := httptest.NewServer(ntfy)
	defer ns.Close()
	kumiki := sendertest.New(t, cred) // prüft Challenge + HMAC, 1 Ereignis/s

	c := config.Default()
	c.Device.Token = strings.Repeat("t", 32)
	c.Relay = config.Relay{Enabled: true, Server: ns.URL, Topic: ntfy.topic, Token: "tk_relay"}
	c.Sender = cred
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	store := config.NewMemStore("", c)
	plat := &platform.Fake{}
	pub := &sender.Publisher{Client: kumiki.Client()}
	eng := engine.New(engine.Options{Store: store, Platform: plat, Notifier: pub})
	pub.SetSource(eng)
	pub.SetCredential(c.Sender)
	sub := &relay.Subscriber{OnPress: eng.HandleRelay}
	sub.Configure(relay.Settings{Enabled: true, Server: c.Relay.Server, Topic: c.Relay.Topic, Token: c.Relay.Token})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var wg sync.WaitGroup
	for _, f := range []func(context.Context){eng.Run, pub.Run, sub.Run} {
		wg.Add(1)
		go func(f func(context.Context)) { defer wg.Done(); f(ctx) }(f)
	}
	defer wg.Wait()
	defer cancel()

	wait := func(what string, cond func() bool) {
		t.Helper()
		deadline := time.Now().Add(8 * time.Second)
		for !cond() {
			if time.Now().After(deadline) {
				t.Fatal("Zeitüberschreitung: " + what)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	wait("Relais verbunden", func() bool { return sub.Status().Connected })

	// Kumiki tippt Zelle 1 auf Seite 0 (Mikro), Widget-Zähler 7
	seq := eng.Seq()
	ntfy.msgs <- fmt.Sprintf("kd2|%d|0|1|7", seq)

	wait("Aktion im Fake-Platform", func() bool {
		for _, c := range plat.Calls() {
			if c == "SetMicMuted true" {
				return true
			}
		}
		return false
	})
	var got map[string]any
	wait("st-Ereignis mit f=[0,1,1] am Kumiki", func() bool {
		for _, ev := range kumiki.Events() {
			var v map[string]any
			if json.Unmarshal([]byte(ev.Value), &v) == nil && v["k"] == "st" && fmt.Sprint(v["f"]) == "[0 1 1]" {
				got = v
				return true
			}
		}
		return false
	})
	if q, _ := got["q"].(float64); int64(q) != seq || got["m"] != float64(1) {
		t.Fatalf("Zustand passt nicht: %v (seq %d)", got, seq)
	}
	o, _ := got["o"].(map[string]any)
	if o["0"] != "10000000" {
		t.Fatalf("o: %v", o)
	}
	ntfy.mu.Lock()
	auth := ntfy.auth[0]
	ntfy.mu.Unlock()
	if auth != "Bearer tk_relay" {
		t.Fatalf("Relais ohne Token: %q", auth)
	}
	// Ereignisse: zuerst rl (App-Start), alle mit gültiger Signatur angenommen, Abstand ≥ 1 s
	ev := kumiki.Events()
	if ev[0].Value != sender.EncodeReload(seq) {
		t.Fatalf("erstes Ereignis %q", ev[0].Value)
	}
	for i := 1; i < len(ev); i++ {
		if d := ev[i].At.Sub(ev[i-1].At); d < 950*time.Millisecond {
			t.Fatalf("Rate verletzt: %s", d)
		}
	}
	if kumiki.Rejected429() != 0 || kumiki.BadHeaders() != 0 {
		t.Fatalf("429=%d Header=%d", kumiki.Rejected429(), kumiki.BadHeaders())
	}

	// Veraltete seq → nichts ausführen, rl senden
	plat.ResetCalls()
	n := len(kumiki.Events())
	ntfy.msgs <- fmt.Sprintf("kd2|%d|0|1|8", seq-5)
	wait("rl nach veralteter seq", func() bool {
		e := kumiki.Events()
		return len(e) > n && e[len(e)-1].Value == sender.EncodeReload(seq)
	})
	if len(plat.Calls()) != 0 {
		t.Fatalf("veraltete seq ausgeführt: %v", plat.Calls())
	}
}
