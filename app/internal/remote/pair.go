// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package remote

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/extruma/kumiki-deck/internal/config"
)

// Weitere Pfade auf dem Geräte-Server (Kopplung per PIN und geteilte Decks).
const (
	PathHello  = "/api/remote/hello"  // ohne Token: „bin Kumiki Deck, Kopplung offen?“
	PathPair   = "/api/remote/pair"   // PIN prüfen, Zugänge austauschen
	PathLink   = "/api/remote/link"   // Haupt-PC teilt dem Zweitrechner seinen Link mit (Token des Zweitrechners)
	PathUnlink = "/api/remote/unlink" // Haupt-PC hat den Zweitrechner entfernt
	PathUI     = "/api/remote/ui"     // Oberflächen-API des Haupt-PCs für gekoppelte PCs (Link-Token)
)

// PinLifetime: so lange gilt ein Kopplungs-PIN.
const PinLifetime = 45 * time.Second

// Pin verwaltet den wechselnden 6-stelligen Kopplungs-PIN des Zweitrechners.
// Nach drei Fehlversuchen gibt es sofort einen neuen PIN; nach zehn Fehlversuchen
// ruht die Kopplung fünf Minuten (Raten ist damit aussichtslos).
type Pin struct {
	mu        sync.Mutex
	pin       string
	until     time.Time
	wrong     int
	fails     []time.Time
	lockUntil time.Time
	now       func() time.Time
}

func (p *Pin) clock() time.Time {
	if p.now != nil {
		return p.now()
	}
	return time.Now()
}

// SetPinClock setzt die Uhr eines Pin (für Tests).
func SetPinClock(p *Pin, now func() time.Time) { p.now = now }

func newPin() string {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%06d", n.Int64())
}

// Current liefert den gültigen PIN und wann er abläuft ("" = Kopplung gerade gesperrt).
func (p *Pin) Current() (string, time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	t := p.clock()
	if t.Before(p.lockUntil) {
		return "", p.lockUntil
	}
	if p.pin == "" || !t.Before(p.until) {
		p.pin, p.until, p.wrong = newPin(), t.Add(PinLifetime), 0
	}
	return p.pin, p.until
}

// Check prüft einen eingegebenen PIN. Ein richtiger PIN ist danach verbraucht.
func (p *Pin) Check(pin string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	t := p.clock()
	if t.Before(p.lockUntil) || p.pin == "" || !t.Before(p.until) {
		return false
	}
	pin = strings.TrimSpace(pin)
	if len(pin) == len(p.pin) && subtle.ConstantTimeCompare([]byte(pin), []byte(p.pin)) == 1 {
		p.pin = "" // nur einmal nutzbar
		return true
	}
	p.wrong++
	keep := p.fails[:0]
	for _, f := range p.fails {
		if t.Sub(f) < 5*time.Minute {
			keep = append(keep, f)
		}
	}
	p.fails = append(keep, t)
	if len(p.fails) >= 10 {
		p.lockUntil, p.fails, p.pin = t.Add(5*time.Minute), nil, ""
	} else if p.wrong >= 3 {
		p.pin = "" // neuer PIN beim nächsten Anzeigen
	}
	return false
}

// Hello ist die Antwort von PathHello.
type Hello struct {
	App     string `json:"app"` // "kumiki-deck"
	Name    string `json:"name"`
	Pairing bool   `json:"pairing"` // „Von anderem PC steuern lassen“ ist an
}

// PairRequest schickt der Haupt-PC mit dem PIN an den Zweitrechner.
type PairRequest struct {
	Pin  string          `json:"pin"`
	Main config.MainLink `json:"main"` // Zugang zum Haupt-PC (Token = Link-Token für den Zweitrechner)
}

// PairReply: Zugang zum Zweitrechner (Token = dessen Remote-Token).
type PairReply struct {
	Name  string   `json:"name"`
	Hosts []string `json:"hosts"`
	Port  int      `json:"port"`
	Token string   `json:"token"`
}

// Candidate ist ein im Heimnetz gefundener PC mit offener Kopplung.
type Candidate struct {
	Host        string
	Port        int
	Name        string
	Fingerprint string
}

// fpOf formatiert den SHA-256 eines Zertifikats wie in der Konfig (AB:CD:…).
func fpOf(raw []byte) string {
	sum := sha256.Sum256(raw)
	parts := make([]string, len(sum))
	for i, b := range sum {
		parts[i] = fmt.Sprintf("%02X", b)
	}
	return strings.Join(parts, ":")
}

// scanClient merkt sich den Fingerabdruck des Gegenübers (noch unbekannt → erst
// danach festgenagelt; der PIN bestätigt, dass es der richtige PC ist).
func scanClient(seen *string, mu *sync.Mutex) *http.Client {
	return &http.Client{Transport: &http.Transport{
		Proxy: nil,
		TLSClientConfig: &tls.Config{
			MinVersion:         tls.VersionTLS12,
			InsecureSkipVerify: true, // Fingerabdruck wird unten gemerkt und danach festgenagelt
			VerifyPeerCertificate: func(raw [][]byte, _ [][]*x509.Certificate) error {
				if len(raw) == 0 {
					return errors.New("kein Zertifikat")
				}
				mu.Lock()
				*seen = fpOf(raw[0])
				mu.Unlock()
				return nil
			},
		},
		DisableKeepAlives:   true,
		TLSHandshakeTimeout: 2 * time.Second,
	}}
}

// Scan sucht in den angegebenen /24-Netzen nach PCs mit Kumiki Deck und offener
// Kopplung (Port port). self sind eigene Adressen (werden übersprungen).
func Scan(ctx context.Context, nets []string, port int, self []string) []Candidate {
	skip := map[string]bool{}
	for _, s := range self {
		skip[s] = true
	}
	var hosts []string
	for _, n := range nets {
		ip := net.ParseIP(n).To4()
		if ip == nil {
			continue
		}
		for i := 1; i < 255; i++ {
			h := net.IPv4(ip[0], ip[1], ip[2], byte(i)).String()
			if !skip[h] {
				hosts = append(hosts, h)
			}
		}
	}
	var (
		mu  sync.Mutex
		out []Candidate
		wg  sync.WaitGroup
	)
	sem := make(chan struct{}, 64)
	for _, h := range hosts {
		wg.Add(1)
		go func(h string) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				return
			}
			defer func() { <-sem }()
			d := net.Dialer{Timeout: 700 * time.Millisecond}
			conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(h, strconv.Itoa(port)))
			if err != nil {
				return
			}
			conn.Close()
			var fp string
			var fmu sync.Mutex
			cl := scanClient(&fp, &fmu)
			cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
			defer cancel()
			req, _ := http.NewRequestWithContext(cctx, http.MethodPost, "https://"+net.JoinHostPort(h, strconv.Itoa(port))+PathHello, bytes.NewReader([]byte("{}")))
			req.Header.Set("Content-Type", "application/json")
			resp, err := cl.Do(req)
			if err != nil {
				return
			}
			defer resp.Body.Close()
			var hi Hello
			if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&hi) != nil || hi.App != "kumiki-deck" || !hi.Pairing {
				return
			}
			fmu.Lock()
			c := Candidate{Host: h, Port: port, Name: hi.Name, Fingerprint: fp}
			fmu.Unlock()
			mu.Lock()
			out = append(out, c)
			mu.Unlock()
		}(h)
	}
	wg.Wait()
	return out
}

// ErrWrongPin: der PIN passte nicht (oder ist abgelaufen).
var ErrWrongPin = errors.New("PIN falsch oder abgelaufen")

// Pair schickt den PIN an einen Kandidaten. Das Zertifikat muss dasselbe sein wie beim Suchen.
func Pair(ctx context.Context, c Candidate, req PairRequest) (PairReply, error) {
	var out PairReply
	body, _ := json.Marshal(req)
	cl := pinnedClient(c.Fingerprint)
	cctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	r, _ := http.NewRequestWithContext(cctx, http.MethodPost, "https://"+net.JoinHostPort(c.Host, strconv.Itoa(c.Port))+PathPair, bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	resp, err := cl.Do(r)
	if err != nil {
		return out, err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
	if resp.StatusCode == http.StatusForbidden {
		return out, ErrWrongPin
	}
	if resp.StatusCode != http.StatusOK {
		var e struct{ Err string }
		if json.Unmarshal(b, &e) == nil && e.Err != "" {
			return out, errors.New(e.Err)
		}
		return out, fmt.Errorf("Fehler %d", resp.StatusCode)
	}
	if err := json.Unmarshal(b, &out); err != nil || len(out.Token) < 16 {
		return out, errors.New("ungültige Antwort")
	}
	return out, nil
}

// Link teilt einem gekoppelten PC den Zugang zum Haupt-PC mit (Token des Zweitrechners).
func (c *Client) Link(ctx context.Context, pc config.PC, main config.MainLink) error {
	b, _ := json.Marshal(main)
	_, err := c.do(ctx, pc, PathLink, b)
	return err
}

// Unlink meldet einem PC, dass er entfernt wurde (Fehler egal).
func (c *Client) Unlink(ctx context.Context, pc config.PC) error {
	_, err := c.do(ctx, pc, PathUnlink, []byte("{}"))
	return err
}

// MaxProxyBody begrenzt weitergeleitete Anfragen und Antworten (Bilder, Konfig).
const MaxProxyBody = 8 << 20

// ProxyResponse ist die Antwort des Haupt-PCs auf eine weitergeleitete Anfrage.
type ProxyResponse struct {
	Status      int
	ContentType string
	ETag        string
	Body        []byte
}

// Proxy leitet eine Oberflächen-Anfrage an den Haupt-PC weiter (gekoppelter PC).
func (c *Client) Proxy(ctx context.Context, m config.MainLink, method, pathQuery, ctype, etag string, body []byte) (ProxyResponse, error) {
	var out ProxyResponse
	cl := c.client(m.Fingerprint)
	hosts := m.Hosts
	key := "main:" + m.Fingerprint
	c.mu.Lock()
	if g := c.good[key]; g != "" {
		hosts = append([]string{g}, hosts...)
	}
	c.mu.Unlock()
	var last error
	seen := map[string]bool{}
	for _, h := range hosts {
		if seen[h] {
			continue
		}
		seen[h] = true
		cctx, cancel := context.WithCancel(ctx)
		req, _ := http.NewRequestWithContext(cctx, method, "https://"+net.JoinHostPort(h, strconv.Itoa(m.Port))+PathUI+pathQuery, bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+m.Token)
		if ctype != "" {
			req.Header.Set("Content-Type", ctype)
		}
		if etag != "" {
			req.Header.Set("If-None-Match", etag)
		}
		resp, err := cl.Do(req)
		if err != nil {
			cancel()
			last = err
			continue
		}
		b, err := io.ReadAll(io.LimitReader(resp.Body, MaxProxyBody))
		resp.Body.Close()
		cancel()
		if err != nil {
			last = err
			continue
		}
		c.mu.Lock()
		if c.good == nil {
			c.good = map[string]string{}
		}
		c.good[key] = h
		c.mu.Unlock()
		return ProxyResponse{Status: resp.StatusCode, ContentType: resp.Header.Get("Content-Type"), ETag: resp.Header.Get("ETag"), Body: b}, nil
	}
	if last != nil && strings.Contains(last.Error(), "Fingerabdruck") {
		return out, last
	}
	return out, errors.New("nicht erreichbar")
}
