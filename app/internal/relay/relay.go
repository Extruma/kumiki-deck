// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

// Package relay abonniert das ntfy-Topic, über das der Kumiki Tastendrücke meldet
// (PROTOCOL.md §2), ohne Fremdbibliothek: GET <server>/<topic>/json als Zeilen-JSON-Stream.
package relay

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/base32"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/extruma/kumiki-deck/internal/logx"
)

// Zeitkonstanten (in Tests überschreibbar über die Felder von Subscriber).
const (
	DefaultKeepalive  = 90 * time.Second // ohne Daten → neu verbinden (ntfy sendet alle 45 s keepalive)
	DefaultMaxAge     = 20 * time.Second // ältere Nachrichten ignorieren
	DefaultDupWindow  = 60 * time.Second
	DefaultMinBackoff = time.Second
	DefaultMaxBackoff = 60 * time.Second
)

// DefaultServer ist der öffentliche ntfy-Server.
const DefaultServer = "https://ntfy.sh"

// TopicPattern beschreibt gültige ntfy-Topics.
var TopicPattern = regexp.MustCompile(`^[-_A-Za-z0-9]{1,64}$`)

var topicEnc = base32.StdEncoding.WithPadding(base32.NoPadding)

// NewTopic erzeugt ein zufälliges Topic: "kd-" + 26 Zeichen base32 (130 Bit, crypto/rand).
func NewTopic() (string, error) {
	b := make([]byte, 17) // 136 Bit → 28 Zeichen, davon 26 genutzt
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "kd-" + strings.ToLower(topicEnc.EncodeToString(b)[:26]), nil
}

// Press ist ein Tastendruck vom Kumiki: Body "kd2|<seq>|<page>|<cell>|<id>".
type Press struct {
	Seq  int64
	Page int
	Cell int
	ID   int64 // fortlaufende Zahl des Widgets
}

// ErrFormat: Nachricht hat nicht das Format kd2|seq|page|cell|id.
var ErrFormat = errors.New("falsches Nachrichtenformat")

// Parse liest einen Relais-Body.
func Parse(body string) (Press, error) {
	parts := strings.Split(strings.TrimSpace(body), "|")
	if len(parts) != 5 || parts[0] != "kd2" {
		return Press{}, ErrFormat
	}
	var n [4]int64
	for i, s := range parts[1:] {
		if s == "" || len(s) > 19 {
			return Press{}, ErrFormat
		}
		v, err := strconv.ParseInt(s, 10, 64)
		if err != nil || v < 0 {
			return Press{}, ErrFormat
		}
		n[i] = v
	}
	if n[1] > 99 || n[2] < 1 || n[2] > 15 {
		return Press{}, ErrFormat
	}
	return Press{Seq: n[0], Page: int(n[1]), Cell: int(n[2]), ID: n[3]}, nil
}

// Settings sind die Verbindungsdaten.
type Settings struct {
	Enabled bool
	Server  string // z. B. https://ntfy.sh
	Topic   string
	Token   string // optional: Bearer-Token
}

// URL liefert die Abo-Adresse <server>/<topic>/json.
func (s Settings) URL() (string, error) {
	u, err := url.Parse(strings.TrimRight(s.Server, "/"))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return "", fmt.Errorf("Relais-Server %q ist ungültig", s.Server)
	}
	if !TopicPattern.MatchString(s.Topic) {
		return "", errors.New("Relais-Topic ist ungültig")
	}
	return u.String() + "/" + s.Topic + "/json", nil
}

// Status für /api/status.
type Status struct {
	Enabled     bool   `json:"enabled"`
	Connected   bool   `json:"connected"`
	LastMessage string `json:"lastMessage"` // RFC3339 oder ""
}

// Subscriber hält das Abo aufrecht. Felder vor Run setzen.
type Subscriber struct {
	OnPress    func(Press) // wird im Lese-Goroutine aufgerufen, darf nicht blockieren
	Log        *logx.Logger
	Client     *http.Client // ohne Gesamt-Timeout (Stream)
	Now        func() time.Time
	Keepalive  time.Duration
	MaxAge     time.Duration
	DupWindow  time.Duration
	MinBackoff time.Duration
	MaxBackoff time.Duration

	mu        sync.Mutex
	set       Settings
	gen       int // erhöht sich bei jeder Änderung der Einstellungen
	changed   chan struct{}
	connected bool
	lastMsg   time.Time
	lastID    string
	seen      map[string]time.Time
	cancelCur context.CancelFunc // bricht die laufende Verbindung ab
}

// New erzeugt einen Subscriber mit Standardwerten.
func New(log *logx.Logger, onPress func(Press)) *Subscriber {
	return &Subscriber{OnPress: onPress, Log: log}
}

func (s *Subscriber) init() {
	if s.Log == nil {
		s.Log = logx.Discard()
	}
	if s.Client == nil {
		s.Client = &http.Client{Transport: &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			ResponseHeaderTimeout: 20 * time.Second,
			TLSHandshakeTimeout:   10 * time.Second,
			IdleConnTimeout:       90 * time.Second,
		}}
	}
	if s.Now == nil {
		s.Now = time.Now
	}
	def := func(d *time.Duration, v time.Duration) {
		if *d <= 0 {
			*d = v
		}
	}
	def(&s.Keepalive, DefaultKeepalive)
	def(&s.MaxAge, DefaultMaxAge)
	def(&s.DupWindow, DefaultDupWindow)
	def(&s.MinBackoff, DefaultMinBackoff)
	def(&s.MaxBackoff, DefaultMaxBackoff)
	if s.changed == nil {
		s.changed = make(chan struct{}, 1)
	}
	if s.seen == nil {
		s.seen = map[string]time.Time{}
	}
}

// Configure setzt die Verbindungsdaten; bei Änderung wird neu verbunden.
func (s *Subscriber) Configure(set Settings) {
	set.Server = strings.TrimRight(strings.TrimSpace(set.Server), "/")
	s.mu.Lock()
	s.init()
	if set == s.set {
		s.mu.Unlock()
		return
	}
	if set.Server != s.set.Server || set.Topic != s.set.Topic {
		s.lastID = "" // anderes Topic: alte Nachrichten-ID gilt nicht
	}
	s.set = set
	s.gen++
	if s.cancelCur != nil {
		s.cancelCur()
	}
	s.mu.Unlock()
	select {
	case s.changed <- struct{}{}:
	default:
	}
}

// Status liefert den Verbindungszustand.
func (s *Subscriber) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := Status{Enabled: s.set.Enabled, Connected: s.connected && s.set.Enabled}
	if !s.lastMsg.IsZero() {
		st.LastMessage = s.lastMsg.Format(time.RFC3339)
	}
	return st
}

func (s *Subscriber) setConnected(c bool) {
	s.mu.Lock()
	s.connected = c
	s.mu.Unlock()
}

// Run hält das Abo bis ctx endet (Reconnect mit exponentiellem Backoff).
func (s *Subscriber) Run(ctx context.Context) {
	s.mu.Lock()
	s.init()
	s.mu.Unlock()
	backoff := s.MinBackoff
	for {
		s.mu.Lock()
		set, gen := s.set, s.gen
		s.mu.Unlock()
		if !set.Enabled || set.Topic == "" {
			s.setConnected(false)
			select {
			case <-ctx.Done():
				return
			case <-s.changed:
				continue
			}
		}
		gotData, err := s.connect(ctx, set, gen)
		s.setConnected(false)
		if ctx.Err() != nil {
			return
		}
		s.mu.Lock()
		reconf := gen != s.gen
		s.mu.Unlock()
		if reconf {
			backoff = s.MinBackoff
			continue
		}
		if gotData {
			backoff = s.MinBackoff
		}
		if err != nil {
			s.Log.Errorf("Relais: %v – neuer Versuch in %s", err, backoff.Round(time.Millisecond))
		}
		t := time.NewTimer(backoff)
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-s.changed:
			t.Stop()
			backoff = s.MinBackoff
			continue
		case <-t.C:
		}
		backoff *= 2
		if backoff > s.MaxBackoff {
			backoff = s.MaxBackoff
		}
	}
}

// message ist eine Zeile des ntfy-JSON-Streams.
type message struct {
	ID      string `json:"id"`
	Time    int64  `json:"time"`
	Event   string `json:"event"`
	Topic   string `json:"topic"`
	Message string `json:"message"`
}

// connect hält eine Verbindung, bis sie abbricht, sich die Einstellungen ändern oder
// Keepalive ohne Daten verstreicht. gotData = es kam mindestens eine Zeile.
func (s *Subscriber) connect(ctx context.Context, set Settings, gen int) (gotData bool, err error) {
	base, err := set.URL()
	if err != nil {
		return false, err
	}
	s.mu.Lock()
	since := s.lastID
	s.mu.Unlock()
	q := url.Values{}
	if since != "" {
		q.Set("since", since)
	}
	full := base
	if len(q) > 0 {
		full += "?" + q.Encode()
	}
	cctx, cancel := context.WithCancel(ctx)
	defer cancel()
	s.mu.Lock()
	if gen != s.gen {
		s.mu.Unlock()
		return false, nil
	}
	s.cancelCur = cancel
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.cancelCur = nil
		s.mu.Unlock()
	}()
	req, err := http.NewRequestWithContext(cctx, http.MethodGet, full, nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("Accept", "application/x-ndjson, application/json")
	req.Header.Set("Cache-Control", "no-cache")
	if set.Token != "" {
		req.Header.Set("Authorization", "Bearer "+set.Token)
	}
	resp, err := s.Client.Do(req)
	if err != nil {
		if ue := (*url.Error)(nil); errors.As(err, &ue) {
			err = ue.Err // URL (mit Topic) nicht loggen
		}
		return false, fmt.Errorf("Verbindung fehlgeschlagen: %w", err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return false, fmt.Errorf("Zugriff verweigert (HTTP %d) – Zugangstoken prüfen", resp.StatusCode)
	case resp.StatusCode == http.StatusTooManyRequests:
		return false, errors.New("ntfy-Limit erreicht (HTTP 429)")
	case resp.StatusCode != http.StatusOK:
		return false, fmt.Errorf("Server antwortet mit HTTP %d", resp.StatusCode)
	}
	s.setConnected(true)
	s.Log.Infof("Relais verbunden")

	// Keepalive-Wächter: ohne Daten innerhalb s.Keepalive → Verbindung abbrechen.
	alive := make(chan struct{}, 1)
	timedOut := make(chan struct{})
	go func() {
		t := time.NewTimer(s.Keepalive)
		defer t.Stop()
		for {
			select {
			case <-cctx.Done():
				return
			case <-alive:
				if !t.Stop() {
					select {
					case <-t.C:
					default:
					}
				}
				t.Reset(s.Keepalive)
			case <-t.C:
				close(timedOut)
				cancel()
				return
			}
		}
	}()

	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 0, 4096), 64<<10)
	for sc.Scan() {
		gotData = true
		select {
		case alive <- struct{}{}:
		default:
		}
		s.mu.Lock()
		stale := gen != s.gen
		s.mu.Unlock()
		if stale {
			return gotData, nil
		}
		s.handleLine(sc.Bytes())
	}
	select {
	case <-timedOut:
		return gotData, fmt.Errorf("keine Daten seit %s", s.Keepalive)
	default:
	}
	if ctx.Err() != nil {
		return gotData, nil
	}
	s.mu.Lock()
	stale := gen != s.gen
	s.mu.Unlock()
	if stale {
		return gotData, nil
	}
	if err := sc.Err(); err != nil {
		return gotData, fmt.Errorf("Verbindung unterbrochen: %w", err)
	}
	return gotData, errors.New("Verbindung vom Server beendet")
}

func (s *Subscriber) handleLine(line []byte) {
	var m message
	if err := json.Unmarshal(line, &m); err != nil {
		return
	}
	if m.Event != "message" {
		return // open, keepalive, poll_request
	}
	now := s.Now()
	s.mu.Lock()
	if m.ID != "" {
		s.lastID = m.ID
	}
	s.lastMsg = now
	// Duplikate (gleiche ID binnen DupWindow)
	for id, t := range s.seen {
		if now.Sub(t) > s.DupWindow {
			delete(s.seen, id)
		}
	}
	if m.ID != "" {
		if _, dup := s.seen[m.ID]; dup {
			s.mu.Unlock()
			return
		}
		s.seen[m.ID] = now
	}
	maxAge := s.MaxAge
	s.mu.Unlock()
	if m.Time > 0 && now.Sub(time.Unix(m.Time, 0)) > maxAge {
		return // zu alt (z. B. nach Reconnect mit since)
	}
	p, err := Parse(m.Message)
	if err != nil {
		return
	}
	// Dieselbe Widget-Anfrage zweimal gesendet (neue ntfy-ID) → ebenfalls Duplikat.
	key := fmt.Sprintf("b:%d|%d|%d|%d", p.Seq, p.Page, p.Cell, p.ID)
	s.mu.Lock()
	_, dup := s.seen[key]
	s.seen[key] = now
	s.mu.Unlock()
	if dup {
		return
	}
	if s.OnPress != nil {
		s.OnPress(p)
	}
}
