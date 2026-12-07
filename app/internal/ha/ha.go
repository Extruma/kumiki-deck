// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

// Package ha spricht die Home-Assistant-REST-API (Bearer-Token, Timeout 5 s) und
// hält einen Zustands-Cache für die in der Konfig referenzierten Entitäten (Polling 5 s).
package ha

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/extruma/kumiki-deck/internal/logx"
)

// ErrDisabled: Home Assistant ist nicht aktiviert.
var ErrDisabled = errors.New("Home Assistant ist nicht aktiviert")

// ErrUnreachable: Home Assistant antwortet nicht.
var ErrUnreachable = errors.New("Home Assistant nicht erreichbar")

// PollInterval ist das Abfrageintervall des Zustands-Caches.
var PollInterval = 5 * time.Second

// Entity ist eine Entität für die UI.
type Entity struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	State string `json:"state"`
}

// Client ist der Home-Assistant-Client.
type Client struct {
	log  *logx.Logger
	http *http.Client

	mu       sync.Mutex
	enabled  bool
	base     string
	token    string
	entities []string
	states   map[string]string
	units    map[string]string
	ok       bool
	lastErr  string
	onChange func()
	wake     chan struct{}
}

// New erzeugt einen inaktiven Client.
func New(log *logx.Logger) *Client {
	if log == nil {
		log = logx.Discard()
	}
	return &Client{log: log, http: &http.Client{Timeout: 5 * time.Second},
		states: map[string]string{}, units: map[string]string{}, wake: make(chan struct{}, 1)}
}

// Configure setzt Adresse, Token und die zu beobachtenden Entitäten.
func (c *Client) Configure(enabled bool, baseURL, token string, entities []string) {
	c.mu.Lock()
	c.enabled = enabled
	c.base = strings.TrimRight(baseURL, "/")
	c.token = token
	c.entities = append([]string(nil), entities...)
	if !enabled {
		c.states = map[string]string{}
		c.ok = false
	}
	c.mu.Unlock()
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

// OnChange registriert einen Callback bei Zustandsänderungen.
func (c *Client) OnChange(f func()) {
	c.mu.Lock()
	c.onChange = f
	c.mu.Unlock()
}

// Status liefert (aktiviert, letzte Anfrage erfolgreich).
func (c *Client) Status() (enabled, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.enabled, c.ok
}

// Value liefert den Zustand einer Entität als Text, mit Einheit (z. B. "21.5 °C"), und ob
// er bekannt ist.
func (c *Client) Value(entity string) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	s, ok := c.states[entity]
	if !ok {
		return "", false
	}
	if u := c.units[entity]; u != "" {
		s += " " + u
	}
	return s, true
}

// OnState liefert, ob die Entität „an“ ist (on/open/playing/home) und ob der Zustand bekannt ist.
func (c *Client) OnState(entity string) (on, known bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	s, ok := c.states[entity]
	if !ok {
		return false, false
	}
	switch s {
	case "on", "open", "playing", "home":
		return true, true
	}
	return false, true
}

func (c *Client) do(ctx context.Context, method, path string, body any) ([]byte, error) {
	c.mu.Lock()
	en, base, tok := c.enabled, c.base, c.token
	c.mu.Unlock()
	if !en {
		return nil, ErrDisabled
	}
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, base+path, rd)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		c.setOK(false, ErrUnreachable.Error())
		return nil, fmt.Errorf("%w: %v", ErrUnreachable, redact(err))
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		c.setOK(false, "Home Assistant: Token ungültig")
		return nil, errors.New("Home Assistant: Token ungültig")
	case resp.StatusCode >= 300:
		return nil, fmt.Errorf("Home Assistant: HTTP %d", resp.StatusCode)
	}
	c.setOK(true, "")
	return b, nil
}

// redact entfernt die URL aus Fehlermeldungen nicht – sie enthält kein Geheimnis –,
// kürzt aber auf die Ursache.
func redact(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}

func (c *Client) setOK(ok bool, errMsg string) {
	c.mu.Lock()
	changed := c.ok != ok
	c.ok = ok
	logIt := errMsg != "" && errMsg != c.lastErr
	c.lastErr = errMsg
	c.mu.Unlock()
	if logIt {
		c.log.Errorf("%s", errMsg)
	}
	if changed {
		c.notify()
	}
}

func (c *Client) notify() {
	c.mu.Lock()
	f := c.onChange
	c.mu.Unlock()
	if f != nil {
		f()
	}
}

// CallService ruft POST /api/services/<domain>/<service> auf.
func (c *Client) CallService(ctx context.Context, domain, service, entity string, data map[string]any) error {
	if strings.ContainsAny(domain+service, "/?#") {
		return errors.New("ungültige Domain oder ungültiger Dienst")
	}
	body := map[string]any{}
	for k, v := range data {
		body[k] = v
	}
	if entity != "" {
		body["entity_id"] = entity
	}
	_, err := c.do(ctx, http.MethodPost, "/api/services/"+url.PathEscape(domain)+"/"+url.PathEscape(service), body)
	if err == nil && entity != "" {
		go func() { // Zustand kurz danach auffrischen
			time.Sleep(300 * time.Millisecond)
			cctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			c.refreshEntity(cctx, entity)
		}()
	}
	return err
}

type stateJSON struct {
	EntityID   string `json:"entity_id"`
	State      string `json:"state"`
	Attributes struct {
		FriendlyName string `json:"friendly_name"`
		Unit         string `json:"unit_of_measurement"`
	} `json:"attributes"`
}

func (c *Client) refreshEntity(ctx context.Context, id string) {
	b, err := c.do(ctx, http.MethodGet, "/api/states/"+url.PathEscape(id), nil)
	if err != nil {
		return
	}
	var s stateJSON
	if json.Unmarshal(b, &s) != nil {
		return
	}
	c.mu.Lock()
	changed := c.states[id] != s.State || c.units[id] != s.Attributes.Unit
	c.states[id] = s.State
	c.units[id] = s.Attributes.Unit
	c.mu.Unlock()
	if changed {
		c.notify()
	}
}

// Entities liefert alle Entitäten (GET /api/states), sortiert nach ID.
func (c *Client) Entities(ctx context.Context) ([]Entity, error) {
	b, err := c.do(ctx, http.MethodGet, "/api/states", nil)
	if err != nil {
		return nil, err
	}
	var list []stateJSON
	if err := json.Unmarshal(b, &list); err != nil {
		return nil, err
	}
	out := make([]Entity, 0, len(list))
	for _, s := range list {
		out = append(out, Entity{ID: s.EntityID, Name: s.Attributes.FriendlyName, State: s.State})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// Run pollt die referenzierten Entitäten alle 5 s, bis ctx endet.
func (c *Client) Run(ctx context.Context) {
	for {
		c.mu.Lock()
		en, ents := c.enabled, append([]string(nil), c.entities...)
		c.mu.Unlock()
		if en {
			for _, e := range ents {
				if ctx.Err() != nil {
					return
				}
				rctx, cancel := context.WithTimeout(ctx, 5*time.Second)
				c.refreshEntity(rctx, e)
				cancel()
			}
		}
		t := time.NewTimer(PollInterval)
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-c.wake:
			t.Stop()
		case <-t.C:
		}
	}
}
