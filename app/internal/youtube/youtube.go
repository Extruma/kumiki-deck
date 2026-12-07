// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

// Package youtube fragt ab, ob ein YouTube-Kanal gerade live ist und wie viele Zuschauer
// zusehen (Polling 60 s, nur für Kanäle, die in der Konfig als Statusquelle stehen).
//
// Ohne Zugangsdaten liest die App die öffentliche Seite youtube.com/<kanal>/live: ist der
// Kanal live, zeigt sie auf den laufenden Stream (isLiveNow, Zuschauerzahl). Mit einem
// eigenen API-Schlüssel (YouTube Data API v3) kommt die Zuschauerzahl aus
// videos.list(liveStreamingDetails) – 1 Quota-Einheit je Abfrage, ohne die teure Suche.
package youtube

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
	SiteURL   = "https://www.youtube.com/"
	VideosURL = "https://www.googleapis.com/youtube/v3/videos"
)

// MaxChannels begrenzt die Zahl der Kanäle (eine Seitenabfrage je Kanal).
const MaxChannels = 20

var (
	handleRe = regexp.MustCompile(`^@[A-Za-z0-9._-]{3,30}$`)
	idRe     = regexp.MustCompile(`^UC[A-Za-z0-9_-]{22}$`)
	videoRe  = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)
)

// Valid meldet, ob s ein gespeicherter Kanal ist (@handle oder Kanal-ID UC…).
func Valid(s string) bool { return handleRe.MatchString(s) || idRe.MatchString(s) }

// ParseChannel macht aus einem Link („https://www.youtube.com/@Name“, „…/channel/UC…“) oder
// einem Handle („@Name“, „Name“) den gespeicherten Kanal; "" wenn ungültig.
func ParseChannel(s string) string {
	s = strings.TrimSpace(s)
	low := strings.ToLower(s)
	if i := strings.Index(low, "youtube.com/"); i >= 0 {
		s = s[i+len("youtube.com/"):]
		if j := strings.IndexAny(s, "?#"); j >= 0 {
			s = s[:j]
		}
		parts := strings.Split(strings.Trim(s, "/"), "/")
		switch {
		case len(parts) >= 1 && strings.HasPrefix(parts[0], "@"):
			s = parts[0]
		case len(parts) >= 2 && parts[0] == "channel":
			s = parts[1]
		default:
			return ""
		}
	}
	if decoded, err := url.PathUnescape(s); err == nil {
		s = decoded
	}
	if idRe.MatchString(s) {
		return s
	}
	if !strings.HasPrefix(s, "@") {
		s = "@" + s
	}
	if handleRe.MatchString(s) {
		return s
	}
	return ""
}

// pagePath liefert den Pfad der Live-Seite eines Kanals.
func pagePath(ch string) string {
	if strings.HasPrefix(ch, "UC") {
		return "channel/" + ch + "/live"
	}
	return url.PathEscape(ch) + "/live"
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
	key      string
	channels []string
	streams  map[string]Stream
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
	return &Client{log: log, http: &http.Client{Timeout: 10 * time.Second},
		streams: map[string]Stream{}, wake: make(chan struct{}, 1)}
}

// Configure setzt den optionalen API-Schlüssel und die Kanäle.
func (c *Client) Configure(apiKey string, channels []string) {
	c.mu.Lock()
	c.key = strings.TrimSpace(apiKey)
	c.channels = append([]string(nil), channels...)
	keep := map[string]Stream{}
	for _, ch := range channels {
		if s, ok := c.streams[ch]; ok {
			keep[ch] = s
		}
	}
	c.streams = keep
	c.mu.Unlock()
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

// OnChange registriert einen Callback für Änderungen von Live-Status oder Zuschauerzahl.
func (c *Client) OnChange(f func()) {
	c.mu.Lock()
	c.onChange = f
	c.mu.Unlock()
}

// Stream liefert den Zustand eines Kanals und ob er bekannt ist.
func (c *Client) Stream(ch string) (Stream, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	s, ok := c.streams[ch]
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
	source = "youtube.com"
	if c.key != "" {
		source = "youtube.com + YouTube Data API"
	}
	return len(c.channels) > 0, c.ok, source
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
	chans, key := append([]string(nil), c.channels...), c.key
	c.mu.Unlock()
	if len(chans) == 0 {
		return
	}
	if len(chans) > MaxChannels {
		chans = chans[:MaxChannels]
	}
	got := map[string]Stream{}
	var firstErr error
	for i, ch := range chans {
		if i > 0 {
			select {
			case <-ctx.Done():
				return
			case <-time.After(500 * time.Millisecond):
			}
		}
		s, err := c.one(ctx, ch, key)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		got[ch] = s
	}
	if ctx.Err() != nil {
		return
	}
	c.mu.Lock()
	msg := ""
	if firstErr != nil {
		msg = "YouTube: " + firstErr.Error()
	}
	logIt := msg != "" && msg != c.lastErr
	c.lastErr, c.ok = msg, firstErr == nil
	changed := false
	for ch, s := range got {
		if old, ok := c.streams[ch]; !ok || old != s {
			changed = true
		}
		c.streams[ch] = s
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

var (
	liveNowRe = regexp.MustCompile(`"isLiveNow"\s*:\s*true`)
	viewRe    = regexp.MustCompile(`"originalViewCount"\s*:\s*"(\d+)"`)
	watchRe   = regexp.MustCompile(`"viewCount"\s*:\s*\{\s*"runs"\s*:\s*\[\s*\{\s*"text"\s*:\s*"([\d.,\s\x{202f}\x{a0}]+)"`)
	canonRe   = regexp.MustCompile(`<link rel="canonical" href="https://www\.youtube\.com/watch\?v=([A-Za-z0-9_-]{11})"`)
)

// one prüft einen Kanal über seine Live-Seite (und optional die API für die Zuschauer).
func (c *Client) one(ctx context.Context, ch, key string) (Stream, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, SiteURL+pagePath(ch), nil)
	if err != nil {
		return Stream{}, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) KumikiDeck")
	req.Header.Set("Accept-Language", "de-DE,de;q=0.9,en;q=0.8")
	// Ohne diese Cookies leitet YouTube in der EU auf die Einwilligungsseite um.
	req.Header.Set("Cookie", "CONSENT=YES+cb; SOCS=CAI")
	resp, err := c.http.Do(req)
	if err != nil {
		return Stream{}, errors.New("youtube.com nicht erreichbar")
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return Stream{}, fmt.Errorf("Kanal %s nicht gefunden", ch)
	}
	if resp.StatusCode >= 400 {
		return Stream{}, fmt.Errorf("youtube.com antwortet mit HTTP %d", resp.StatusCode)
	}
	if strings.Contains(resp.Request.URL.Host, "consent.") {
		return Stream{}, errors.New("YouTube verlangt eine Cookie-Einwilligung – Abfrage nicht möglich")
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	page := string(b)
	if !liveNowRe.MatchString(page) {
		return Stream{}, nil
	}
	s := Stream{Live: true, Viewers: pageViewers(page)}
	if key != "" {
		if m := canonRe.FindStringSubmatch(page); m != nil {
			if n, err := c.apiViewers(ctx, key, m[1]); err == nil {
				s.Viewers = n
			} else {
				c.log.Infof("YouTube-API: %v", err)
			}
		}
	}
	return s, nil
}

// pageViewers liest die Zuschauerzahl aus der Seite (0, wenn nicht gefunden).
func pageViewers(page string) int {
	if m := viewRe.FindStringSubmatch(page); m != nil {
		n, _ := strconv.Atoi(m[1])
		return n
	}
	if m := watchRe.FindStringSubmatch(page); m != nil {
		digits := strings.Map(func(r rune) rune {
			if r >= '0' && r <= '9' {
				return r
			}
			return -1
		}, m[1])
		n, _ := strconv.Atoi(digits)
		return n
	}
	return 0
}

func (c *Client) apiViewers(ctx context.Context, key, video string) (int, error) {
	if !videoRe.MatchString(video) {
		return 0, errors.New("ungültige Video-ID")
	}
	q := url.Values{"part": {"liveStreamingDetails"}, "id": {video}, "key": {key}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, VideosURL+"?"+q.Encode(), nil)
	if err != nil {
		return 0, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, errors.New("nicht erreichbar")
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
	if resp.StatusCode >= 400 {
		return 0, fmt.Errorf("HTTP %d (API-Schlüssel prüfen)", resp.StatusCode)
	}
	var r struct {
		Items []struct {
			Live struct {
				Viewers string `json:"concurrentViewers"`
			} `json:"liveStreamingDetails"`
		} `json:"items"`
	}
	if json.Unmarshal(b, &r) != nil || len(r.Items) == 0 {
		return 0, errors.New("keine Live-Daten")
	}
	return strconv.Atoi(r.Items[0].Live.Viewers)
}
