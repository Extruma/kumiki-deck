// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

// Package sender sendet signierte Ereignisse an den lokalen Sender-Eingang des Kumiki
// (PROTOCOL.md §4), exakt nach SENDER.md / send_event.py des Kumiki-Widget-SDK:
// Challenge holen, HMAC-SHA256 über sechs Felder, POST mit X-Buddy-Action: 1.
package sender

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// Grenzen laut SENDER.md.
const (
	MaxValueBytes = 384
	MaxIDLen      = 48
	MaxTopicLen   = 40
)

// Regexe wie in send_event.py.
var (
	reSender    = regexp.MustCompile(`^[a-f0-9]{24}$`)
	reSecret    = regexp.MustCompile(`^[a-f0-9]{64}$`)
	reTopic     = regexp.MustCompile(`^[A-Za-z0-9._-]{1,40}$`)
	reEventID   = regexp.MustCompile(`^[A-Za-z0-9._-]{1,48}$`)
	reChallenge = regexp.MustCompile(`^[a-f0-9]{32}$`)
	reCtrl      = regexp.MustCompile(`[\x00-\x09\x0b-\x1f\x7f-\x{9f}]`)
)

var lan = []*net.IPNet{mustCIDR("10.0.0.0/8"), mustCIDR("172.16.0.0/12"), mustCIDR("192.168.0.0/16")}

func mustCIDR(s string) *net.IPNet {
	_, n, err := net.ParseCIDR(s)
	if err != nil {
		panic(err)
	}
	return n
}

// IsPrivateIPv4 meldet, ob s eine private IPv4-Adresse (10/8, 172.16/12, 192.168/16) ist.
func IsPrivateIPv4(s string) bool {
	ip := net.ParseIP(strings.TrimSpace(s))
	if ip == nil || ip.To4() == nil || strings.Contains(s, ":") {
		return false
	}
	for _, n := range lan {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

// Credential ist der Inhalt der Senderdatei vom Kumiki.
type Credential struct {
	Sender string `json:"sender"`
	Topic  string `json:"topic"`
	Secret string `json:"secret"`
	Device string `json:"device"`
}

// Empty meldet, ob kein Sender eingerichtet ist.
func (c Credential) Empty() bool {
	return c.Sender == "" && c.Secret == "" && c.Topic == "" && c.Device == ""
}

// Validate prüft die Senderdatei (Regexe aus send_event.py, nur private IPv4).
func (c Credential) Validate() error {
	if !reSender.MatchString(c.Sender) || !reSecret.MatchString(c.Secret) {
		return errors.New("Ungültige Senderdatei (sender/secret)")
	}
	if !reTopic.MatchString(c.Topic) {
		return errors.New("Ungültiges Topic in der Senderdatei (1–40 Zeichen: Buchstaben, Ziffern, . _ -)")
	}
	if !IsPrivateIPv4(c.Device) {
		return errors.New("Eine private IPv4-Adresse des Kumiki im eigenen WLAN angeben (10.x, 172.16–31.x, 192.168.x)")
	}
	return nil
}

// ParseCredential liest und prüft eine Senderdatei (JSON).
func ParseCredential(b []byte) (Credential, error) {
	var c Credential
	if err := json.Unmarshal(b, &c); err != nil {
		return c, errors.New("Senderdatei ist kein gültiges JSON")
	}
	c.Device = strings.TrimSpace(c.Device)
	return c, c.Validate()
}

// ValidEventID prüft eine Ereignis-ID.
func ValidEventID(id string) bool { return reEventID.MatchString(id) }

// ValidValue prüft einen Wert (≤ 384 UTF-8-Bytes, druckbar oder Zeilenumbruch).
func ValidValue(v string) error {
	if len(v) > MaxValueBytes || !utf8.ValidString(v) || reCtrl.MatchString(v) {
		return errors.New("Maximal 384 UTF-8-Bytes und druckbare Zeichen oder Zeilenumbrüche senden")
	}
	return nil
}

// Signature bildet den HMAC-SHA256 (Schlüssel = hex-dekodiertes secret) über
// "KUMIKI1\nsender\nchallenge\nid\ntopic\nvalue" (kein LF am Ende), kleine Hexziffern.
func Signature(secret, sender, challenge, id, topic, value string) (string, error) {
	key, err := hex.DecodeString(secret)
	if err != nil {
		return "", errors.New("Schlüssel der Senderdatei ist kein Hex")
	}
	m := hmac.New(sha256.New, key)
	m.Write([]byte(strings.Join([]string{"KUMIKI1", sender, challenge, id, topic, value}, "\n")))
	return hex.EncodeToString(m.Sum(nil)), nil
}

// Fehlerarten für die Aufrufer.
var (
	ErrForbidden = errors.New("Kumiki lehnt ab (HTTP 403) – Kopplung prüfen: Sender neu koppeln und Senderdatei neu laden")
	ErrBusy      = errors.New("Kumiki ist gerade beschäftigt (HTTP 429/503)")
)

// StatusError ist eine unerwartete HTTP-Antwort.
type StatusError struct {
	Code int
	Body string
}

func (e *StatusError) Error() string { return fmt.Sprintf("Kumiki antwortet mit HTTP %d", e.Code) }

// Result einer Zustellung.
type Result struct {
	Status    int  // letzter HTTP-Status (202, 200, …)
	Duplicate bool // 200 mit duplicate:true
}

// Client sendet Ereignisse. Retries: 429/503 → nach Pause mit gleicher ID; unklare
// Antwort (Netzfehler, kaputtes JSON) → neue Challenge, gleiche ID; 403 → sofort Fehler.
type Client struct {
	HTTP       *http.Client // Standard: Timeout 5 s
	Attempts   int          // Versuche je Ereignis (Standard 3)
	RetryDelay time.Duration
	Port       string // nur für Tests: anderer Port als 80
}

func (c *Client) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse // keine Weiterleitungen
	}}
}

// Send stellt ein Ereignis zu (blockiert inkl. Wiederholungen).
func (c *Client) Send(ctx context.Context, cred Credential, id, value string) (Result, error) {
	if err := cred.Validate(); err != nil {
		return Result{}, err
	}
	if !ValidEventID(id) {
		return Result{}, errors.New("Ungültiges Topic oder Ereignis-ID")
	}
	if err := ValidValue(value); err != nil {
		return Result{}, err
	}
	attempts := c.Attempts
	if attempts <= 0 {
		attempts = 3
	}
	delay := c.RetryDelay
	if delay <= 0 {
		delay = 1100 * time.Millisecond
	}
	var last error
	var res Result
	for i := 0; i < attempts; i++ {
		if i > 0 {
			t := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				t.Stop()
				return res, ctx.Err()
			case <-t.C:
			}
			delay *= 2
		}
		res, last = c.once(ctx, cred, id, value)
		if last == nil || errors.Is(last, ErrForbidden) || ctx.Err() != nil {
			return res, last
		}
		var se *StatusError
		if errors.As(last, &se) && se.Code >= 400 && se.Code < 500 {
			return res, last // andere Client-Fehler: Wiederholen hilft nicht
		}
	}
	return res, last
}

func (c *Client) base(cred Credential) string {
	host := cred.Device
	if c.Port != "" {
		host = net.JoinHostPort(host, c.Port)
	}
	return "http://" + host
}

func (c *Client) once(ctx context.Context, cred Credential, id, value string) (Result, error) {
	hc := c.httpClient()
	// 1. Challenge
	var ch struct {
		Challenge string `json:"challenge"`
	}
	code, body, err := c.do(ctx, hc, http.MethodGet, c.base(cred)+"/api/senders/challenge?"+url.Values{"sender": {cred.Sender}}.Encode(), nil)
	if err != nil {
		return Result{Status: code}, err
	}
	if err := json.Unmarshal(body, &ch); err != nil || !reChallenge.MatchString(ch.Challenge) {
		return Result{Status: code}, errors.New("Ungültige Geräte-Challenge")
	}
	// 2. Ereignis
	mac, err := Signature(cred.Secret, cred.Sender, ch.Challenge, id, cred.Topic, value)
	if err != nil {
		return Result{}, err
	}
	ev := map[string]string{"sender": cred.Sender, "challenge": ch.Challenge, "id": id,
		"topic": cred.Topic, "value": value, "mac": mac}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false) // wie json.dumps(ensure_ascii=False)
	if err := enc.Encode(ev); err != nil {
		return Result{}, err
	}
	code, body, err = c.do(ctx, hc, http.MethodPost, c.base(cred)+"/api/senders/event", bytes.TrimRight(buf.Bytes(), "\n"))
	res := Result{Status: code}
	if err != nil {
		return res, err
	}
	var r struct {
		Duplicate bool `json:"duplicate"`
	}
	_ = json.Unmarshal(body, &r)
	res.Duplicate = code == http.StatusOK && r.Duplicate
	return res, nil
}

// do führt eine Anfrage aus; 200/202 = ok, sonst typisierter Fehler.
func (c *Client) do(ctx context.Context, hc *http.Client, method, u string, body []byte) (int, []byte, error) {
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body) // feste Content-Length
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rd)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.ContentLength = int64(len(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Buddy-Action", "1")
	}
	resp, err := hc.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return 0, nil, fmt.Errorf("Kumiki nicht erreichbar: %w", err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1500))
	switch resp.StatusCode {
	case http.StatusOK, http.StatusAccepted:
		return resp.StatusCode, b, nil
	case http.StatusForbidden:
		return resp.StatusCode, b, ErrForbidden
	case http.StatusTooManyRequests, http.StatusServiceUnavailable:
		return resp.StatusCode, b, fmt.Errorf("%w", ErrBusy)
	}
	return resp.StatusCode, b, &StatusError{Code: resp.StatusCode, Body: string(b)}
}
