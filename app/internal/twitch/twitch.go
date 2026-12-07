// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

// Package twitch fragt den Live-Status und die Zuschauerzahl von Twitch-Kanälen ab
// (Polling 60 s, nur für Kanäle, die in der Konfig als Statusquelle stehen).
//
// Zwei Quellen:
//   - Helix (offizielle Twitch-API) mit eigener Client-ID und Client-Secret (App-Token,
//     client_credentials). Ein Aufruf für bis zu 100 Kanäle.
//   - decapi.me ohne Anmeldung (Standard). Es wird nur der Kanalname übertragen.
package twitch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/extruma/kumiki-deck/internal/logx"
)

// PollInterval ist das Abfrageintervall.
var PollInterval = 60 * time.Second

// Endpunkte (in Tests überschreibbar).
var (
	TokenURL   = "https://id.twitch.tv/oauth2/token"
	StreamsURL = "https://api.twitch.tv/helix/streams"
	DecAPIURL  = "https://decapi.me/twitch/viewercount/"
)

// MaxDecAPI begrenzt die Kanäle ohne eigene API-Zugangsdaten (eine Anfrage je Kanal).
const MaxDecAPI = 20

var loginRe = regexp.MustCompile(`^[a-z0-9_]{3,25}$`)

// ParseLogin macht aus einem Link („https://www.twitch.tv/Name“, „twitch.tv/name/videos“)
// oder einem Namen („@Name“) den Kanalnamen in Kleinbuchstaben; "" wenn ungültig.
func ParseLogin(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "@")
	if i := strings.Index(strings.ToLower(s), "twitch.tv/"); i >= 0 {
		s = s[i+len("twitch.tv/"):]
		if j := strings.IndexAny(s, "/?#"); j >= 0 {
			s = s[:j]
		}
	}
	s = strings.ToLower(s)
	if !loginRe.MatchString(s) {
		return ""
	}
	return s
}

// Stream ist der Zustand eines Kanals.
type Stream struct {
	Live    bool `json:"live"`
	Viewers int  `json:"viewers"`
}

// Client hält den Zustand aller beobachteten Kanäle.
type Client struct {
	log  *logx.Logger
	http *http.Client

	mu       sync.Mutex
	id, sec  string
	logins   []string
	streams  map[string]Stream
	token    string
	tokenExp time.Time
	ok       bool
	lastErr  string
	onChange func()
	wake     chan struct{}
}

// New erzeugt einen Client ohne Kanäle.
func New(log *logx.Logger) *Client {
	if log == nil {
		log = logx.Discard()
	}
	return &Client{log: log, http: &http.Client{Timeout: 8 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		streams: map[string]Stream{}, wake: make(chan struct{}, 1)}
}

// Configure setzt Zugangsdaten (leer = decapi.me) und die Kanäle.
func (c *Client) Configure(clientID, secret string, logins []string) {
	c.mu.Lock()
	if c.id != clientID || c.sec != secret {
		c.token = ""
	}
	c.id, c.sec = strings.TrimSpace(clientID), strings.TrimSpace(secret)
	c.logins = append([]string(nil), logins...)
	keep := map[string]Stream{}
	for _, l := range logins {
		if s, ok := c.streams[l]; ok {
			keep[l] = s
		}
	}
	c.streams = keep
	c.mu.Unlock()
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

// OnChange registriert einen Callback, der nach jeder Änderung von Live-Status oder
// Zuschauerzahl aufgerufen wird.
func (c *Client) OnChange(f func()) {
	c.mu.Lock()
	c.onChange = f
	c.mu.Unlock()
}

// Stream liefert den Zustand eines Kanals und ob er bekannt ist.
func (c *Client) Stream(login string) (Stream, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	s, ok := c.streams[login]
	return s, ok
}

// Streams liefert eine Kopie aller bekannten Zustände (für die UI).
func (c *Client) Streams() map[string]Stream {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make(map[string]Stream, len(c.streams))
	for k, v := range c.streams {
		out[k] = v
	}
	return out
}

// Status liefert (Kanäle vorhanden, letzte Abfrage erfolgreich, Quelle).
func (c *Client) Status() (active, ok bool, source string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	source = "decapi.me"
	if c.id != "" && c.sec != "" {
		source = "Twitch-API"
	}
	return len(c.logins) > 0, c.ok, source
}

// Run fragt alle 60 s ab (sofort nach Configure), bis ctx endet.
func (c *Client) Run(ctx context.Context) {
	for {
		c.refresh(ctx)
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

func (c *Client) refresh(ctx context.Context) {
	c.mu.Lock()
	logins, id, sec := append([]string(nil), c.logins...), c.id, c.sec
	c.mu.Unlock()
	if len(logins) == 0 {
		return
	}
	var got map[string]Stream
	var err error
	if id != "" && sec != "" {
		got, err = c.helix(ctx, id, sec, logins)
	} else {
		got, err = c.decapi(ctx, logins)
	}
	if ctx.Err() != nil {
		return
	}
	c.mu.Lock()
	msg := ""
	if err != nil {
		msg = "Twitch: " + err.Error()
	}
	logIt := msg != "" && msg != c.lastErr
	c.lastErr, c.ok = msg, err == nil
	changed := false
	for l, s := range got {
		if !contains(c.logins, l) {
			continue
		}
		if old, ok := c.streams[l]; !ok || old != s {
			changed = true
		}
		c.streams[l] = s
	}
	f := c.onChange
	c.mu.Unlock()
	if logIt {
		c.log.Errorf("%s", msg)
	}
	if changed && f != nil {
		f()
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// ---- Helix ----

func (c *Client) appToken(ctx context.Context, id, sec string, renew bool) (string, error) {
	c.mu.Lock()
	tok, exp := c.token, c.tokenExp
	c.mu.Unlock()
	if !renew && tok != "" && time.Until(exp) > time.Minute {
		return tok, nil
	}
	form := url.Values{"client_id": {id}, "client_secret": {sec}, "grant_type": {"client_credentials"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.http.Do(req)
	if err != nil {
		return "", errors.New("Twitch nicht erreichbar")
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("Client-ID oder Client-Secret falsch (HTTP %d)", resp.StatusCode)
	}
	var r struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if json.Unmarshal(b, &r) != nil || r.AccessToken == "" {
		return "", errors.New("ungültige Antwort beim Anmelden")
	}
	c.mu.Lock()
	c.token, c.tokenExp = r.AccessToken, time.Now().Add(time.Duration(r.ExpiresIn)*time.Second)
	c.mu.Unlock()
	return r.AccessToken, nil
}

func (c *Client) helix(ctx context.Context, id, sec string, logins []string) (map[string]Stream, error) {
	out := map[string]Stream{}
	for _, l := range logins {
		out[l] = Stream{}
	}
	for start := 0; start < len(logins); start += 100 {
		end := min(start+100, len(logins))
		q := url.Values{"first": {"100"}}
		for _, l := range logins[start:end] {
			q.Add("user_login", l)
		}
		var body []byte
		for try := 0; try < 2; try++ {
			tok, err := c.appToken(ctx, id, sec, try > 0)
			if err != nil {
				return nil, err
			}
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, StreamsURL+"?"+q.Encode(), nil)
			if err != nil {
				return nil, err
			}
			req.Header.Set("Client-Id", id)
			req.Header.Set("Authorization", "Bearer "+tok)
			resp, err := c.http.Do(req)
			if err != nil {
				return nil, errors.New("Twitch nicht erreichbar")
			}
			b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
			resp.Body.Close()
			if resp.StatusCode == http.StatusUnauthorized && try == 0 {
				continue // Token abgelaufen → neu anmelden
			}
			if resp.StatusCode >= 400 {
				return nil, fmt.Errorf("Twitch-API antwortet mit HTTP %d", resp.StatusCode)
			}
			body = b
			break
		}
		var r struct {
			Data []struct {
				Login   string `json:"user_login"`
				Type    string `json:"type"`
				Viewers int    `json:"viewer_count"`
			} `json:"data"`
		}
		if err := json.Unmarshal(body, &r); err != nil {
			return nil, errors.New("ungültige Antwort der Twitch-API")
		}
		for _, d := range r.Data {
			if l := strings.ToLower(d.Login); d.Type == "live" {
				out[l] = Stream{Live: true, Viewers: d.Viewers}
			}
		}
	}
	return out, nil
}

// ---- decapi.me ----

func (c *Client) decapi(ctx context.Context, logins []string) (map[string]Stream, error) {
	if len(logins) > MaxDecAPI {
		logins = logins[:MaxDecAPI]
		c.log.Infof("Twitch: ohne eigene Client-ID werden nur %d Kanäle abgefragt", MaxDecAPI)
	}
	out := map[string]Stream{}
	var firstErr error
	for i, l := range logins {
		if i > 0 {
			select { // freundlich zum kostenlosen Dienst
			case <-ctx.Done():
				return out, ctx.Err()
			case <-time.After(300 * time.Millisecond):
			}
		}
		s, err := c.decapiOne(ctx, l)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		out[l] = s
	}
	if len(out) == 0 && firstErr != nil {
		return nil, firstErr
	}
	return out, nil
}

func (c *Client) decapiOne(ctx context.Context, login string) (Stream, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, DecAPIURL+url.PathEscape(login), nil)
	if err != nil {
		return Stream{}, err
	}
	req.Header.Set("User-Agent", "KumikiDeck (+https://github.com/Extruma/kumiki-deck)")
	resp, err := c.http.Do(req)
	if err != nil {
		return Stream{}, errors.New("decapi.me nicht erreichbar")
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
	if resp.StatusCode >= 400 {
		return Stream{}, fmt.Errorf("decapi.me antwortet mit HTTP %d", resp.StatusCode)
	}
	txt := strings.TrimSpace(string(b))
	if n, err := strconv.Atoi(txt); err == nil && n >= 0 {
		return Stream{Live: true, Viewers: n}, nil
	}
	if strings.Contains(strings.ToLower(txt), "offline") {
		return Stream{}, nil
	}
	return Stream{}, fmt.Errorf("Kanal %s: %s", login, firstLine(txt, 80))
}

func firstLine(s string, max int) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if r := []rune(s); len(r) > max {
		s = string(r[:max])
	}
	return s
}

// FormatViewers kürzt Zuschauerzahlen für das Tastenlabel: 987, 1,2k, 12k, 1,3M.
func FormatViewers(n int) string {
	switch {
	case n < 1000:
		return strconv.Itoa(n)
	case n < 10000:
		return trimZero(fmt.Sprintf("%.1f", float64(n)/1000)) + "k"
	case n < 1000000:
		return strconv.Itoa(n/1000) + "k"
	default:
		return trimZero(fmt.Sprintf("%.1f", float64(n)/1e6)) + "M"
	}
}

func trimZero(s string) string {
	s = strings.TrimSuffix(s, ".0")
	return strings.Replace(s, ".", ",", 1)
}
