// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package obs

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/extruma/kumiki-deck/internal/logx"
)

// ErrNotConnected: OBS ist aus, nicht aktiviert oder nicht erreichbar.
var ErrNotConnected = errors.New("OBS nicht erreichbar")

// Event-Abo-Maske (obs-websocket v5): General | Scenes | Outputs.
const eventSubs = 1<<0 | 1<<2 | 1<<6

// State ist der zwischengespeicherte OBS-Zustand.
type State struct {
	Enabled   bool   `json:"enabled"`
	Connected bool   `json:"connected"`
	Streaming bool   `json:"streaming"`
	Recording bool   `json:"recording"`
	Scene     string `json:"scene"`
	// StreamSince: Startzeit des laufenden Streams (Unix-ms, 0 = kein Stream) für {uptime}.
	StreamSince int64 `json:"streamSince,omitempty"`
}

type response struct {
	data json.RawMessage
	err  error
}

// Client ist ein obs-websocket-v5-Client mit automatischem Reconnect.
type Client struct {
	log *logx.Logger

	mu       sync.Mutex
	enabled  bool
	url, pw  string
	conn     *WSConn
	pending  map[string]chan response
	nextID   uint64
	state    State
	onChange func()
	lastErr  string

	wake chan struct{}
}

// New erzeugt einen Client (inaktiv bis Configure).
func New(log *logx.Logger) *Client {
	if log == nil {
		log = logx.Discard()
	}
	return &Client{log: log, pending: map[string]chan response{}, wake: make(chan struct{}, 1)}
}

// OnChange registriert einen Callback bei Zustandsänderungen (aus fremder Goroutine).
func (c *Client) OnChange(f func()) {
	c.mu.Lock()
	c.onChange = f
	c.mu.Unlock()
}

// Configure setzt die Verbindungsdaten; bei Änderung wird neu verbunden.
func (c *Client) Configure(enabled bool, url, password string) {
	c.mu.Lock()
	changed := c.enabled != enabled || c.url != url || c.pw != password
	c.enabled, c.url, c.pw = enabled, url, password
	c.state.Enabled = enabled
	conn := c.conn
	c.mu.Unlock()
	if !changed {
		return
	}
	if conn != nil {
		conn.Close()
	}
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

// State liefert den aktuellen Zustand.
func (c *Client) State() State {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.state
}

func (c *Client) notify() {
	c.mu.Lock()
	f := c.onChange
	c.mu.Unlock()
	if f != nil {
		f()
	}
}

// Run hält die Verbindung, bis ctx endet.
func (c *Client) Run(ctx context.Context) {
	backoff := time.Second
	for ctx.Err() == nil {
		c.mu.Lock()
		en, u, pw := c.enabled, c.url, c.pw
		c.mu.Unlock()
		if !en {
			select {
			case <-ctx.Done():
				return
			case <-c.wake:
			}
			continue
		}
		identified, err := c.session(ctx, u, pw)
		if ctx.Err() != nil {
			return
		}
		if identified {
			backoff = time.Second
		}
		if err != nil {
			msg := err.Error()
			c.mu.Lock()
			repeat := msg == c.lastErr
			c.lastErr = msg
			c.mu.Unlock()
			if !repeat {
				c.log.Errorf("OBS: %s", msg)
			}
		}
		t := time.NewTimer(backoff)
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-c.wake:
			t.Stop()
			backoff = time.Second
		case <-t.C:
			backoff *= 2
			if backoff > 30*time.Second {
				backoff = 30 * time.Second
			}
		}
	}
}

// Auth berechnet den Authentifizierungs-String (obs-websocket v5).
func Auth(password, salt, challenge string) string {
	s := sha256.Sum256([]byte(password + salt))
	secret := base64.StdEncoding.EncodeToString(s[:])
	a := sha256.Sum256([]byte(secret + challenge))
	return base64.StdEncoding.EncodeToString(a[:])
}

type envelope struct {
	Op int             `json:"op"`
	D  json.RawMessage `json:"d"`
}

func (c *Client) session(ctx context.Context, u, pw string) (identified bool, err error) {
	dctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	conn, err := DialWS(dctx, u, "obswebsocket.json")
	if err != nil {
		return false, fmt.Errorf("Verbindung zu %s fehlgeschlagen: %w", u, err)
	}
	defer conn.Close()
	conn.Idle = 10 * time.Second

	// Hello
	raw, err := conn.ReadMessage()
	if err != nil {
		return false, err
	}
	var env envelope
	if err := json.Unmarshal(raw, &env); err != nil || env.Op != 0 {
		return false, errors.New("unerwartete Begrüßung von OBS")
	}
	var hello struct {
		RPCVersion     int `json:"rpcVersion"`
		Authentication *struct {
			Challenge string `json:"challenge"`
			Salt      string `json:"salt"`
		} `json:"authentication"`
	}
	if err := json.Unmarshal(env.D, &hello); err != nil {
		return false, err
	}
	ident := map[string]any{"rpcVersion": 1, "eventSubscriptions": eventSubs}
	if hello.Authentication != nil {
		ident["authentication"] = Auth(pw, hello.Authentication.Salt, hello.Authentication.Challenge)
	}
	b, _ := json.Marshal(map[string]any{"op": 1, "d": ident})
	if err := conn.WriteText(b); err != nil {
		return false, err
	}
	raw, err = conn.ReadMessage()
	if err != nil {
		if errors.Is(err, ErrClosed) {
			return false, errors.New("OBS hat die Anmeldung abgelehnt (Passwort prüfen)")
		}
		return false, err
	}
	if err := json.Unmarshal(raw, &env); err != nil || env.Op != 2 {
		return false, errors.New("OBS-Anmeldung fehlgeschlagen")
	}
	conn.Idle = 60 * time.Second

	c.mu.Lock()
	if !c.enabled || c.url != u || c.pw != pw {
		// Configure lief während des Handshakes (c.conn war noch nil und wurde nicht
		// geschlossen) → mit den neuen Daten neu verbinden statt alt weiterzulaufen.
		c.mu.Unlock()
		return true, nil
	}
	c.conn = conn
	c.state.Connected = true
	c.lastErr = ""
	c.mu.Unlock()
	c.log.Infof("OBS verbunden (%s)", u)

	sctx, scancel := context.WithCancel(ctx)
	defer scancel()
	go func() { // bei Programmende Verbindung schließen; Keepalive
		t := time.NewTicker(20 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-sctx.Done():
				conn.Close()
				return
			case <-t.C:
				_ = conn.Ping()
			}
		}
	}()
	go c.refresh(sctx)

	for {
		raw, err := conn.ReadMessage()
		if err != nil {
			c.disconnect(conn)
			if errors.Is(err, ErrClosed) {
				return true, errors.New("OBS hat die Verbindung beendet")
			}
			return true, fmt.Errorf("Verbindung zu OBS verloren: %w", err)
		}
		c.dispatch(raw)
	}
}

func (c *Client) disconnect(conn *WSConn) {
	c.mu.Lock()
	if c.conn == conn {
		c.conn = nil
	}
	c.state.Connected, c.state.Streaming, c.state.Recording, c.state.Scene = false, false, false, ""
	for id, ch := range c.pending {
		ch <- response{err: ErrNotConnected}
		delete(c.pending, id)
	}
	c.mu.Unlock()
	c.notify()
}

func (c *Client) refresh(ctx context.Context) {
	var st struct {
		OutputActive   bool  `json:"outputActive"`
		OutputDuration int64 `json:"outputDuration"`
	}
	changed := false
	if d, err := c.Request(ctx, "GetStreamStatus", nil); err == nil && json.Unmarshal(d, &st) == nil {
		c.mu.Lock()
		c.state.Streaming = st.OutputActive
		if st.OutputActive {
			c.state.StreamSince = time.Now().UnixMilli() - st.OutputDuration
		} else {
			c.state.StreamSince = 0
		}
		c.mu.Unlock()
		changed = true
	}
	if d, err := c.Request(ctx, "GetRecordStatus", nil); err == nil && json.Unmarshal(d, &st) == nil {
		c.mu.Lock()
		c.state.Recording = st.OutputActive
		c.mu.Unlock()
		changed = true
	}
	var sc struct {
		Name    string `json:"currentProgramSceneName"`
		NameNew string `json:"sceneName"`
	}
	if d, err := c.Request(ctx, "GetCurrentProgramScene", nil); err == nil && json.Unmarshal(d, &sc) == nil {
		name := sc.Name
		if name == "" {
			name = sc.NameNew
		}
		c.mu.Lock()
		c.state.Scene = name
		c.mu.Unlock()
		changed = true
	}
	if changed {
		c.notify()
	}
}

func (c *Client) dispatch(raw []byte) {
	var env envelope
	if json.Unmarshal(raw, &env) != nil {
		return
	}
	switch env.Op {
	case 7: // RequestResponse
		var r struct {
			RequestID     string `json:"requestId"`
			RequestStatus struct {
				Result  bool   `json:"result"`
				Code    int    `json:"code"`
				Comment string `json:"comment"`
			} `json:"requestStatus"`
			ResponseData json.RawMessage `json:"responseData"`
		}
		if json.Unmarshal(env.D, &r) != nil {
			return
		}
		c.mu.Lock()
		ch := c.pending[r.RequestID]
		delete(c.pending, r.RequestID)
		c.mu.Unlock()
		if ch == nil {
			return
		}
		if !r.RequestStatus.Result {
			msg := r.RequestStatus.Comment
			if msg == "" {
				msg = "Anfrage abgelehnt"
			}
			ch <- response{err: fmt.Errorf("OBS: %s (Code %d)", msg, r.RequestStatus.Code)}
			return
		}
		ch <- response{data: r.ResponseData}
	case 5: // Event
		var e struct {
			Type string `json:"eventType"`
			Data struct {
				OutputActive bool   `json:"outputActive"`
				SceneName    string `json:"sceneName"`
			} `json:"eventData"`
		}
		if json.Unmarshal(env.D, &e) != nil {
			return
		}
		c.mu.Lock()
		switch e.Type {
		case "StreamStateChanged":
			if e.Data.OutputActive && !c.state.Streaming {
				c.state.StreamSince = time.Now().UnixMilli()
			} else if !e.Data.OutputActive {
				c.state.StreamSince = 0
			}
			c.state.Streaming = e.Data.OutputActive
		case "RecordStateChanged":
			c.state.Recording = e.Data.OutputActive
		case "CurrentProgramSceneChanged":
			c.state.Scene = e.Data.SceneName
		default:
			c.mu.Unlock()
			return
		}
		c.mu.Unlock()
		c.notify()
	}
}

// Request sendet eine obs-websocket-Anfrage und wartet auf die Antwort
// (Standard-Timeout 5 s, wenn ctx keinen hat).
func (c *Client) Request(ctx context.Context, typ string, data any) (json.RawMessage, error) {
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
	}
	c.mu.Lock()
	conn := c.conn
	if conn == nil {
		c.mu.Unlock()
		return nil, ErrNotConnected
	}
	c.nextID++
	id := strconv.FormatUint(c.nextID, 10)
	ch := make(chan response, 1)
	c.pending[id] = ch
	c.mu.Unlock()

	d := map[string]any{"requestType": typ, "requestId": id}
	if data != nil {
		d["requestData"] = data
	}
	b, _ := json.Marshal(map[string]any{"op": 6, "d": d})
	if err := conn.WriteText(b); err != nil {
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return nil, ErrNotConnected
	}
	select {
	case r := <-ch:
		return r.data, r.err
	case <-ctx.Done():
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return nil, fmt.Errorf("OBS antwortet nicht: %w", ctx.Err())
	}
}

// SetScene wechselt die Programmszene.
func (c *Client) SetScene(ctx context.Context, scene string) error {
	_, err := c.Request(ctx, "SetCurrentProgramScene", map[string]any{"sceneName": scene})
	return err
}

func output(ctx context.Context, c *Client, kind, do string) error {
	var typ string
	switch do {
	case "toggle", "":
		typ = "Toggle" + kind
	case "start":
		typ = "Start" + kind
	case "stop":
		typ = "Stop" + kind
	default:
		return fmt.Errorf("unbekannte Aktion %q", do)
	}
	_, err := c.Request(ctx, typ, nil)
	return err
}

// Stream: toggle/start/stop.
func (c *Client) Stream(ctx context.Context, do string) error { return output(ctx, c, "Stream", do) }

// Record: toggle/start/stop.
func (c *Client) Record(ctx context.Context, do string) error { return output(ctx, c, "Record", do) }

// Source blendet eine Quelle in einer Szene ein/aus (do: toggle/show/hide).
func (c *Client) Source(ctx context.Context, scene, source, do string) error {
	d, err := c.Request(ctx, "GetSceneItemId", map[string]any{"sceneName": scene, "sourceName": source})
	if err != nil {
		return err
	}
	var id struct {
		ID int `json:"sceneItemId"`
	}
	if err := json.Unmarshal(d, &id); err != nil {
		return err
	}
	var enable bool
	switch do {
	case "show":
		enable = true
	case "hide":
		enable = false
	default:
		d, err := c.Request(ctx, "GetSceneItemEnabled", map[string]any{"sceneName": scene, "sceneItemId": id.ID})
		if err != nil {
			return err
		}
		var en struct {
			Enabled bool `json:"sceneItemEnabled"`
		}
		if err := json.Unmarshal(d, &en); err != nil {
			return err
		}
		enable = !en.Enabled
	}
	_, err = c.Request(ctx, "SetSceneItemEnabled", map[string]any{
		"sceneName": scene, "sceneItemId": id.ID, "sceneItemEnabled": enable})
	return err
}

// Scenes liefert die Szenennamen in der Reihenfolge der OBS-Oberfläche.
func (c *Client) Scenes(ctx context.Context) ([]string, error) {
	d, err := c.Request(ctx, "GetSceneList", nil)
	if err != nil {
		return nil, err
	}
	var r struct {
		Scenes []struct {
			Name  string `json:"sceneName"`
			Index int    `json:"sceneIndex"`
		} `json:"scenes"`
	}
	if err := json.Unmarshal(d, &r); err != nil {
		return nil, err
	}
	sort.SliceStable(r.Scenes, func(i, j int) bool { return r.Scenes[i].Index > r.Scenes[j].Index })
	out := make([]string, 0, len(r.Scenes))
	for _, s := range r.Scenes {
		out = append(out, s.Name)
	}
	return out, nil
}

// Sources liefert die Quellen einer Szene (GetSceneItemList, Reihenfolge wie in OBS).
func (c *Client) Sources(ctx context.Context, scene string) ([]string, error) {
	d, err := c.Request(ctx, "GetSceneItemList", map[string]any{"sceneName": scene})
	if err != nil {
		return nil, err
	}
	var r struct {
		Items []struct {
			Name  string `json:"sourceName"`
			Index int    `json:"sceneItemIndex"`
		} `json:"sceneItems"`
	}
	if err := json.Unmarshal(d, &r); err != nil {
		return nil, err
	}
	sort.SliceStable(r.Items, func(i, j int) bool { return r.Items[i].Index > r.Items[j].Index })
	out := make([]string, 0, len(r.Items))
	for _, it := range r.Items {
		out = append(out, it.Name)
	}
	return out, nil
}

// Inputs liefert die Namen aller Audio-/Videoeingänge (für die Auswahl „Eingang stumm“).
func (c *Client) Inputs(ctx context.Context) ([]string, error) {
	d, err := c.Request(ctx, "GetInputList", nil)
	if err != nil {
		return nil, err
	}
	var r struct {
		Inputs []struct {
			Name string `json:"inputName"`
		} `json:"inputs"`
	}
	if err := json.Unmarshal(d, &r); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(r.Inputs))
	for _, i := range r.Inputs {
		out = append(out, i.Name)
	}
	return out, nil
}
