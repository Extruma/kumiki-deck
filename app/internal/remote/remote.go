// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

// Package remote lässt einen Kumiki-Deck-PC Aktionen auf einem anderen PC ausführen
// (z. B. Rechner + Laptop an einem Kumiki). Verbindung über HTTPS zum Geräte-Server des
// anderen PCs, Zertifikat per Fingerabdruck festgenagelt, eigenes Token.
package remote

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/extruma/kumiki-deck/internal/config"
)

// Pfade auf dem Geräte-Server des Zweitrechners.
const (
	PathRun  = "/api/remote/run"
	PathPing = "/api/remote/ping"
	codePre  = "KDPC1."
)

// Code ist der Kopplungscode, den der Zweitrechner anzeigt.
type Code struct {
	Name        string   `json:"n"`
	Hosts       []string `json:"h"`
	Port        int      `json:"p"`
	Token       string   `json:"t"`
	Fingerprint string   `json:"f"`
}

// Encode erzeugt den Kopplungscode (eine Zeile zum Kopieren).
func (c Code) Encode() string {
	b, _ := json.Marshal(c)
	return codePre + base64.RawURLEncoding.EncodeToString(b)
}

// Decode liest einen Kopplungscode.
func Decode(s string) (Code, error) {
	var c Code
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, codePre) {
		return c, errors.New("Das ist kein Kopplungscode von Kumiki Deck (beginnt mit KDPC1.).")
	}
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(s, codePre))
	if err != nil || json.Unmarshal(b, &c) != nil {
		return c, errors.New("Der Kopplungscode ist unvollständig – bitte komplett kopieren.")
	}
	if len(c.Hosts) == 0 || c.Port < 1 || c.Port > 65535 || len(c.Token) < 16 || len(c.Fingerprint) != 95 {
		return c, errors.New("Der Kopplungscode ist unvollständig – bitte komplett kopieren.")
	}
	if len(c.Hosts) > 8 {
		c.Hosts = c.Hosts[:8]
	}
	return c, nil
}

// Authorized prüft das Token einer Anfrage (zeitkonstant).
func Authorized(r *http.Request, token string) bool {
	got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	return token != "" && len(got) == len(token) && subtle.ConstantTimeCompare([]byte(got), []byte(token)) == 1
}

// Client führt Aktionen auf anderen PCs aus.
type Client struct {
	Store interface{ Current() *config.Config }

	mu      sync.Mutex
	good    map[string]string       // PC-ID → zuletzt funktionierende Adresse
	clients map[string]*http.Client // Fingerabdruck → Client mit offenen Verbindungen (keine neue TLS-Aushandlung je Anfrage)
}

// client liefert den (wiederverwendeten) Client für ein Zertifikat.
func (c *Client) client(fp string) *http.Client {
	c.mu.Lock()
	defer c.mu.Unlock()
	if cl := c.clients[fp]; cl != nil {
		return cl
	}
	if c.clients == nil {
		c.clients = map[string]*http.Client{}
	}
	cl := pinnedClient(fp)
	cl.Transport.(*http.Transport).DisableKeepAlives = false
	c.clients[fp] = cl
	return cl
}

// Run führt a auf dem PC id aus.
func (c *Client) Run(ctx context.Context, id string, a config.Action) error {
	pc := c.Store.Current().PC(id)
	if pc == nil {
		return fmt.Errorf("PC %q ist nicht mehr gekoppelt", id)
	}
	a.PC, a.PCs = "", nil
	body, _ := json.Marshal(a)
	_, err := c.do(ctx, *pc, PathRun, body)
	if err != nil {
		return fmt.Errorf("auf %s: %w", pc.Name, err)
	}
	return nil
}

// Ping prüft die Verbindung und liefert den Namen des anderen PCs.
func (c *Client) Ping(ctx context.Context, pc config.PC) (string, error) {
	b, err := c.do(ctx, pc, PathPing, []byte("{}"))
	if err != nil {
		return "", err
	}
	var r struct{ Name string }
	_ = json.Unmarshal(b, &r)
	return r.Name, nil
}

func (c *Client) do(ctx context.Context, pc config.PC, path string, body []byte) ([]byte, error) {
	hosts := pc.Hosts
	c.mu.Lock()
	if g := c.good[pc.ID]; g != "" {
		hosts = append([]string{g}, hosts...)
	}
	c.mu.Unlock()
	cl := c.client(pc.Fingerprint)
	var last error
	seen := map[string]bool{}
	for _, h := range hosts {
		if seen[h] {
			continue
		}
		seen[h] = true
		cctx, cancel := context.WithTimeout(ctx, 4*time.Second)
		req, _ := http.NewRequestWithContext(cctx, http.MethodPost, "https://"+net.JoinHostPort(h, strconv.Itoa(pc.Port))+path, bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+pc.Token)
		req.Header.Set("Content-Type", "application/json")
		resp, err := cl.Do(req)
		if err != nil {
			cancel()
			last = err
			continue
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
		resp.Body.Close()
		cancel()
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return nil, errors.New("nicht freigegeben – auf dem anderen PC „Von anderem PC steuern lassen“ einschalten und neu koppeln")
		}
		c.mu.Lock()
		if c.good == nil {
			c.good = map[string]string{}
		}
		c.good[pc.ID] = h
		c.mu.Unlock()
		if resp.StatusCode != http.StatusOK {
			var e struct{ Err string }
			if json.Unmarshal(b, &e) == nil && e.Err != "" {
				return nil, errors.New(e.Err)
			}
			return nil, fmt.Errorf("Fehler %d", resp.StatusCode)
		}
		return b, nil
	}
	if last != nil && strings.Contains(last.Error(), "Fingerabdruck") {
		return nil, last
	}
	return nil, errors.New("nicht erreichbar (ist der PC an und Kumiki Deck gestartet?)")
}

// pinnedClient vertraut genau dem Zertifikat mit diesem SHA-256-Fingerabdruck.
func pinnedClient(fp string) *http.Client {
	want := strings.ToUpper(strings.ReplaceAll(fp, ":", ""))
	return &http.Client{Transport: &http.Transport{
		Proxy:       nil,
		DialContext: (&net.Dialer{Timeout: 3 * time.Second, KeepAlive: 30 * time.Second}).DialContext, // tote Adressen schnell überspringen
		TLSClientConfig: &tls.Config{
			MinVersion:         tls.VersionTLS12,
			InsecureSkipVerify: true, // ersetzt durch den Fingerabdruck-Vergleich
			VerifyPeerCertificate: func(raw [][]byte, _ [][]*x509.Certificate) error {
				if len(raw) == 0 {
					return errors.New("kein Zertifikat")
				}
				sum := sha256.Sum256(raw[0])
				if fmt.Sprintf("%X", sum[:]) != want {
					return errors.New("Fingerabdruck passt nicht – bitte neu koppeln")
				}
				return nil
			},
		},
		DisableKeepAlives:   true,
		TLSHandshakeTimeout: 4 * time.Second,
		IdleConnTimeout:     50 * time.Second, // Geräte-Server schließt nach 60 s
		MaxIdleConnsPerHost: 2,
	}}
}
