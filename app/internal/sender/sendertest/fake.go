// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

// Package sendertest stellt einen nachgebauten Sender-Eingang des Kumiki für Tests bereit
// (SENDER.md: Challenge, HMAC-Prüfung, 202/200 duplicate/403/429/503).
package sendertest

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/extruma/kumiki-deck/internal/sender"
)

// Event ist ein angenommenes Ereignis.
type Event struct {
	ID, Topic, Value string
	At               time.Time
}

// Kumiki ist der Fake-Sender-Eingang.
type Kumiki struct {
	srv  *httptest.Server
	cred sender.Credential

	mu         sync.Mutex
	challenges map[string]time.Time
	events     []Event
	recent     []string // letzte 8 angenommene IDs
	posts      map[string]int
	failNext   int
	minGap     time.Duration
	lastAccept time.Time
	badHeaders int
	rejected   int
}

// New startet den Fake. Standard: höchstens 1 Ereignis/s wie das Gerät.
func New(t testing.TB, c sender.Credential) *Kumiki {
	k := &Kumiki{cred: c, challenges: map[string]time.Time{}, posts: map[string]int{}, minGap: time.Second}
	k.srv = httptest.NewServer(http.HandlerFunc(k.serve))
	t.Cleanup(k.srv.Close)
	return k
}

// Close beendet den Server.
func (k *Kumiki) Close() { k.srv.Close() }

// Client liefert einen sender.Client, dessen Verbindungen (egal zu welcher privaten IP)
// beim Fake landen.
func (k *Kumiki) Client() *sender.Client {
	addr := k.srv.Listener.Addr().String()
	tr := &http.Transport{DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, network, addr)
	}}
	return &sender.Client{HTTP: &http.Client{Transport: tr, Timeout: 5 * time.Second}, RetryDelay: 20 * time.Millisecond}
}

// SetMinGap setzt den Mindestabstand zwischen angenommenen Ereignissen (sonst 429).
func (k *Kumiki) SetMinGap(d time.Duration) { k.mu.Lock(); k.minGap = d; k.mu.Unlock() }

// FailNext lässt den nächsten POST mit code scheitern.
func (k *Kumiki) FailNext(code int) { k.mu.Lock(); k.failNext = code; k.mu.Unlock() }

// Events liefert die angenommenen Ereignisse.
func (k *Kumiki) Events() []Event {
	k.mu.Lock()
	defer k.mu.Unlock()
	return append([]Event(nil), k.events...)
}

// Posts zählt POSTs mit dieser ID (auch abgelehnte).
func (k *Kumiki) Posts(id string) int { k.mu.Lock(); defer k.mu.Unlock(); return k.posts[id] }

// BadHeaders zählt POSTs ohne die Pflicht-Header.
func (k *Kumiki) BadHeaders() int { k.mu.Lock(); defer k.mu.Unlock(); return k.badHeaders }

// Rejected429 zählt wegen Rate abgelehnte Ereignisse.
func (k *Kumiki) Rejected429() int { k.mu.Lock(); defer k.mu.Unlock(); return k.rejected }

func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (k *Kumiki) serve(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/api/senders/challenge":
		if r.URL.Query().Get("sender") != k.cred.Sender {
			reply(w, 403, map[string]string{"error": "sender"})
			return
		}
		b := make([]byte, 16)
		_, _ = rand.Read(b)
		ch := hex.EncodeToString(b)
		k.mu.Lock()
		k.challenges[ch] = time.Now()
		k.mu.Unlock()
		reply(w, 200, map[string]string{"challenge": ch})
	case r.Method == http.MethodPost && r.URL.Path == "/api/senders/event":
		k.event(w, r)
	default:
		reply(w, 404, map[string]string{"error": "path"})
	}
}

func (k *Kumiki) event(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(io.LimitReader(r.Body, 4096))
	var ev struct{ Sender, Challenge, ID, Topic, Value, Mac string }
	_ = json.Unmarshal(body, &ev)
	k.mu.Lock()
	defer k.mu.Unlock()
	k.posts[ev.ID]++
	if r.Header.Get("X-Buddy-Action") != "1" || r.Header.Get("Content-Type") != "application/json" ||
		r.ContentLength != int64(len(body)) || len(r.TransferEncoding) > 0 {
		k.badHeaders++
		reply(w, 403, map[string]string{"error": "headers"})
		return
	}
	if code := k.failNext; code != 0 {
		k.failNext = 0
		reply(w, code, map[string]string{"error": "fail"})
		return
	}
	issued, ok := k.challenges[ev.Challenge]
	delete(k.challenges, ev.Challenge)
	want, _ := sender.Signature(k.cred.Secret, k.cred.Sender, ev.Challenge, ev.ID, ev.Topic, ev.Value)
	if !ok || time.Since(issued) > 30*time.Second || ev.Sender != k.cred.Sender || ev.Topic != k.cred.Topic ||
		!hmac.Equal([]byte(want), []byte(ev.Mac)) || sender.ValidValue(ev.Value) != nil || !sender.ValidEventID(ev.ID) {
		reply(w, 403, map[string]string{"error": "signature"})
		return
	}
	for _, id := range k.recent {
		if id == ev.ID {
			reply(w, 200, map[string]bool{"duplicate": true})
			return
		}
	}
	if !k.lastAccept.IsZero() && time.Since(k.lastAccept) < k.minGap {
		k.rejected++
		reply(w, 429, map[string]string{"error": "rate"})
		return
	}
	k.lastAccept = time.Now()
	k.recent = append(k.recent, ev.ID)
	if len(k.recent) > 8 {
		k.recent = k.recent[1:]
	}
	k.events = append(k.events, Event{ID: ev.ID, Topic: ev.Topic, Value: ev.Value, At: time.Now()})
	reply(w, 202, map[string]bool{"accepted": true})
}
