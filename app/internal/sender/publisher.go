// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package sender

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/extruma/kumiki-deck/internal/logx"
)

// Ereignisarten (PROTOCOL.md §4).
const (
	KindState  = "st"
	KindReload = "rl"
)

// Source liefert den aktuellen Wert eines Ereignisses beim Senden (neuester Stand gewinnt).
type Source interface {
	SenderValue(kind string) string
}

// Status für /api/status.
type Status struct {
	Configured bool   `json:"configured"`
	LastOK     string `json:"lastOk"`    // RFC3339 oder ""
	LastError  string `json:"lastError"` // "" = kein Fehler seit dem letzten Erfolg
}

// Publisher fasst Ereignisse zusammen und sendet höchstens eines je MinInterval.
type Publisher struct {
	Client      *Client
	Log         *logx.Logger
	MinInterval time.Duration // Standard 1 s
	Now         func() time.Time

	once     sync.Once
	mu       sync.Mutex
	cred     Credential
	src      Source
	pending  map[string]bool
	wake     chan struct{}
	idPrefix string
	counter  uint64
	lastOK   time.Time
	lastErr  string

	sendMu   sync.Mutex // serialisiert Zustellungen (Run und Test)
	lastSend time.Time
}

func (p *Publisher) init() {
	p.once.Do(func() {
		if p.Client == nil {
			p.Client = &Client{}
		}
		if p.Log == nil {
			p.Log = logx.Discard()
		}
		if p.MinInterval <= 0 {
			p.MinInterval = time.Second
		}
		if p.Now == nil {
			p.Now = time.Now
		}
		p.pending = map[string]bool{}
		p.wake = make(chan struct{}, 1)
		// Eindeutig auch über Neustarts: Startzeit (Basis 36) + Zähler.
		p.idPrefix = "kd-" + strconv.FormatInt(p.Now().UnixMilli(), 36) + "-"
	})
}

// SetCredential setzt die Senderdatei (leer = kein Sender).
func (p *Publisher) SetCredential(c Credential) {
	p.init()
	p.mu.Lock()
	if p.cred != c {
		p.lastErr = ""
	}
	p.cred = c
	p.mu.Unlock()
}

// SetSource setzt die Quelle der Ereigniswerte (Engine).
func (p *Publisher) SetSource(s Source) {
	p.init()
	p.mu.Lock()
	p.src = s
	p.mu.Unlock()
}

// Configured meldet, ob ein gültiger Sender eingerichtet ist.
func (p *Publisher) Configured() bool {
	p.init()
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.cred.Validate() == nil
}

// Notify merkt ein Ereignis vor (st oder rl). Mehrfache Meldungen werden zusammengefasst.
func (p *Publisher) Notify(kind string) {
	p.init()
	p.mu.Lock()
	if p.cred.Validate() != nil {
		p.mu.Unlock()
		return
	}
	p.pending[kind] = true
	p.mu.Unlock()
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

// Status liefert den Zustand für die UI.
func (p *Publisher) Status() Status {
	p.init()
	p.mu.Lock()
	defer p.mu.Unlock()
	s := Status{Configured: p.cred.Validate() == nil, LastError: p.lastErr}
	if !p.lastOK.IsZero() {
		s.LastOK = p.lastOK.Format(time.RFC3339)
	}
	return s
}

// NewID liefert eine neue, eindeutige Ereignis-ID (≤ 48 Zeichen, [A-Za-z0-9._-]).
func (p *Publisher) NewID() string {
	p.init()
	p.mu.Lock()
	p.counter++
	id := p.idPrefix + strconv.FormatUint(p.counter, 36)
	p.mu.Unlock()
	return id
}

// Run sendet vorgemerkte Ereignisse, bis ctx endet.
func (p *Publisher) Run(ctx context.Context) {
	p.init()
	for {
		select {
		case <-ctx.Done():
			return
		case <-p.wake:
		}
		for {
			kind := p.next()
			if kind == "" {
				break
			}
			if _, err := p.send(ctx, kind); err != nil && ctx.Err() != nil {
				return
			}
		}
	}
}

// next liefert das nächste vorgemerkte Ereignis (rl vor st) und löscht die Vormerkung.
func (p *Publisher) next() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, k := range []string{KindReload, KindState} {
		if p.pending[k] {
			delete(p.pending, k)
			return k
		}
	}
	for k := range p.pending {
		delete(p.pending, k)
		return k
	}
	return ""
}

// Test sendet sofort (unter Beachtung der Rate) ein Zustandsereignis.
func (p *Publisher) Test(ctx context.Context) (Result, error) {
	p.init()
	if !p.Configured() {
		return Result{}, errors.New("Kein Sender eingerichtet – Senderdatei vom Kumiki laden")
	}
	return p.send(ctx, KindState)
}

func (p *Publisher) send(ctx context.Context, kind string) (Result, error) {
	p.sendMu.Lock()
	defer p.sendMu.Unlock()
	// Rate: höchstens ein Ereignis je MinInterval
	if wait := p.lastSend.Add(p.MinInterval).Sub(p.Now()); wait > 0 {
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			t.Stop()
			return Result{}, ctx.Err()
		case <-t.C:
		}
	}
	p.mu.Lock()
	cred, src := p.cred, p.src
	p.mu.Unlock()
	if cred.Validate() != nil || src == nil {
		return Result{}, errors.New("Kein Sender eingerichtet")
	}
	value := src.SenderValue(kind) // erst jetzt bauen: neuester Stand
	if value == "" {
		return Result{}, nil
	}
	id := p.NewID()
	res, err := p.Client.Send(ctx, cred, id, value)
	p.lastSend = p.Now()
	p.mu.Lock()
	if err == nil {
		p.lastOK, p.lastErr = p.Now(), ""
		p.mu.Unlock()
		return res, nil
	}
	repeat := p.lastErr == err.Error()
	p.lastErr = err.Error()
	p.mu.Unlock()
	if !repeat && ctx.Err() == nil {
		p.Log.Errorf("Sender: Ereignis %s nicht zugestellt: %v", kind, err)
	}
	return res, err
}

// State ist ein Zustandsereignis (PROTOCOL.md §4).
type State struct {
	Seq      int64
	Mic      bool
	Live     bool
	Rec      bool
	On       map[int]string // Seite → Bit-String „an“ je Zelle
	CurPage  int            // bei Platzmangel nur diese Seite
	Feedback []int          // [seite, zelle, 1|0] oder nil
	Msg      string         // ≤ 40 Zeichen
	Jump     *int           // Zielseite nach Aktion „page“ (nur kurz nach dem Sprung)
	JumpN    int            // Zähler der Seitensprünge
}

type stateJSON struct {
	K string            `json:"k"`
	Q int64             `json:"q"`
	M int               `json:"m"`
	L int               `json:"l"`
	R int               `json:"r"`
	O map[string]string `json:"o"`
	F []int             `json:"f,omitempty"`
	X string            `json:"x,omitempty"`
	J *int              `json:"j,omitempty"`
	N int               `json:"jn,omitempty"`
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// EncodeState erzeugt den Wert (≤ 384 Bytes): passt er nicht, enthält o nur die
// aktuelle Seite, danach wird die Meldung gekürzt bzw. weggelassen.
func EncodeState(s State) string {
	j := stateJSON{K: KindState, Q: s.Seq, M: b2i(s.Mic), L: b2i(s.Live), R: b2i(s.Rec),
		O: map[string]string{}, F: s.Feedback, X: truncRunes(s.Msg, 40), J: s.Jump, N: s.JumpN}
	for pg, bits := range s.On {
		j.O[strconv.Itoa(pg)] = bits
	}
	enc := func() string {
		b, _ := json.Marshal(j)
		return string(b)
	}
	out := enc()
	if len(out) <= MaxValueBytes {
		return out
	}
	j.O = map[string]string{}
	if bits, ok := s.On[s.CurPage]; ok {
		j.O[strconv.Itoa(s.CurPage)] = bits
	}
	for out = enc(); len(out) > MaxValueBytes && j.X != ""; out = enc() {
		r := []rune(j.X)
		j.X = string(r[:len(r)-1])
	}
	if len(out) > MaxValueBytes {
		j.F = nil
		j.O = map[string]string{}
		out = enc()
	}
	return out
}

// EncodeReload erzeugt {"k":"rl","q":seq}.
func EncodeReload(seq int64) string {
	return `{"k":"rl","q":` + strconv.FormatInt(seq, 10) + `}`
}

func truncRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}
