// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

// Package obs enthält einen minimalen WebSocket-Client (RFC 6455) und einen
// obs-websocket-v5-Client ohne Fremdbibliotheken.
package obs

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const wsGUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"

// maxMessage begrenzt eingehende Nachrichten (GetSceneList kann groß sein).
const maxMessage = 16 << 20

// WebSocket opcodes.
const (
	opCont   = 0x0
	opText   = 0x1
	opBinary = 0x2
	opClose  = 0x8
	opPing   = 0x9
	opPong   = 0xA
)

// ErrClosed wird geliefert, wenn die Gegenseite die Verbindung schließt.
var ErrClosed = errors.New("websocket geschlossen")

// WSConn ist eine Client-WebSocket-Verbindung. ReadMessage darf nur aus einer
// Goroutine aufgerufen werden; WriteText ist nebenläufig sicher.
type WSConn struct {
	c   net.Conn
	br  *bufio.Reader
	wmu sync.Mutex
	// Idle > 0: Lese-Timeout pro Frame (Verbindungsabbruch erkennen; mit Ping kombinieren).
	Idle time.Duration
}

// AcceptKey berechnet Sec-WebSocket-Accept zu einem Schlüssel.
func AcceptKey(key string) string {
	h := sha1.Sum([]byte(key + wsGUID))
	return base64.StdEncoding.EncodeToString(h[:])
}

// DialWS baut eine WebSocket-Verbindung auf (ws:// oder wss://).
func DialWS(ctx context.Context, rawURL, subprotocol string) (*WSConn, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	host := u.Host
	if u.Port() == "" {
		if u.Scheme == "wss" {
			host = net.JoinHostPort(u.Hostname(), "443")
		} else {
			host = net.JoinHostPort(u.Hostname(), "80")
		}
	}
	var d net.Dialer
	var c net.Conn
	switch u.Scheme {
	case "ws":
		c, err = d.DialContext(ctx, "tcp", host)
	case "wss":
		td := tls.Dialer{NetDialer: &d, Config: &tls.Config{ServerName: u.Hostname(), MinVersion: tls.VersionTLS12}}
		c, err = td.DialContext(ctx, "tcp", host)
	default:
		return nil, fmt.Errorf("unbekanntes Schema %q", u.Scheme)
	}
	if err != nil {
		return nil, err
	}
	if dl, ok := ctx.Deadline(); ok {
		_ = c.SetDeadline(dl)
	}
	kb := make([]byte, 16)
	if _, err := rand.Read(kb); err != nil {
		c.Close()
		return nil, err
	}
	key := base64.StdEncoding.EncodeToString(kb)
	path := u.RequestURI()
	req := "GET " + path + " HTTP/1.1\r\nHost: " + u.Host +
		"\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: " + key +
		"\r\nSec-WebSocket-Version: 13\r\n"
	if subprotocol != "" {
		req += "Sec-WebSocket-Protocol: " + subprotocol + "\r\n"
	}
	req += "\r\n"
	if _, err := io.WriteString(c, req); err != nil {
		c.Close()
		return nil, err
	}
	br := bufio.NewReader(c)
	resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodGet})
	if err != nil {
		c.Close()
		return nil, err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSwitchingProtocols ||
		!strings.EqualFold(resp.Header.Get("Upgrade"), "websocket") ||
		resp.Header.Get("Sec-WebSocket-Accept") != AcceptKey(key) {
		c.Close()
		return nil, fmt.Errorf("WebSocket-Handshake fehlgeschlagen (HTTP %d)", resp.StatusCode)
	}
	_ = c.SetDeadline(time.Time{})
	return &WSConn{c: c, br: br}, nil
}

// writeFrame schreibt einen maskierten Frame (Client → Server muss maskieren).
func (w *WSConn) writeFrame(op byte, payload []byte) error {
	w.wmu.Lock()
	defer w.wmu.Unlock()
	hdr := make([]byte, 0, 14)
	hdr = append(hdr, 0x80|op)
	n := len(payload)
	switch {
	case n < 126:
		hdr = append(hdr, 0x80|byte(n))
	case n <= 0xFFFF:
		hdr = append(hdr, 0x80|126, byte(n>>8), byte(n))
	default:
		hdr = append(hdr, 0x80|127)
		hdr = binary.BigEndian.AppendUint64(hdr, uint64(n))
	}
	var mask [4]byte
	if _, err := rand.Read(mask[:]); err != nil {
		return err
	}
	hdr = append(hdr, mask[:]...)
	buf := make([]byte, len(hdr)+n)
	copy(buf, hdr)
	for i, b := range payload {
		buf[len(hdr)+i] = b ^ mask[i%4]
	}
	_ = w.c.SetWriteDeadline(time.Now().Add(10 * time.Second))
	_, err := w.c.Write(buf)
	return err
}

// WriteText sendet eine Text-Nachricht.
func (w *WSConn) WriteText(b []byte) error { return w.writeFrame(opText, b) }

// ReadMessage liest die nächste Daten-Nachricht (fügt Fragmente zusammen,
// beantwortet Ping mit Pong, liefert ErrClosed bei Close).
func (w *WSConn) ReadMessage() ([]byte, error) {
	var msg []byte
	started := false
	for {
		fin, op, payload, err := w.readFrame()
		if err != nil {
			return nil, err
		}
		switch op {
		case opPing:
			if err := w.writeFrame(opPong, payload); err != nil {
				return nil, err
			}
			continue
		case opPong:
			continue
		case opClose:
			code := []byte{}
			if len(payload) >= 2 {
				code = payload[:2]
			}
			_ = w.writeFrame(opClose, code)
			return nil, ErrClosed
		case opText, opBinary:
			if started {
				return nil, errors.New("websocket: neuer Frame mitten in fragmentierter Nachricht")
			}
			started = true
			msg = append(msg[:0], payload...)
		case opCont:
			if !started {
				return nil, errors.New("websocket: Fortsetzung ohne Anfang")
			}
			msg = append(msg, payload...)
		default:
			return nil, fmt.Errorf("websocket: unbekannter Opcode %d", op)
		}
		if len(msg) > maxMessage {
			return nil, errors.New("websocket: Nachricht zu groß")
		}
		if fin {
			return msg, nil
		}
	}
}

func (w *WSConn) readFrame() (fin bool, op byte, payload []byte, err error) {
	if w.Idle > 0 {
		_ = w.c.SetReadDeadline(time.Now().Add(w.Idle))
	}
	var h [2]byte
	if _, err = io.ReadFull(w.br, h[:]); err != nil {
		return
	}
	fin = h[0]&0x80 != 0
	op = h[0] & 0x0F
	masked := h[1]&0x80 != 0
	n := uint64(h[1] & 0x7F)
	switch n {
	case 126:
		var b [2]byte
		if _, err = io.ReadFull(w.br, b[:]); err != nil {
			return
		}
		n = uint64(binary.BigEndian.Uint16(b[:]))
	case 127:
		var b [8]byte
		if _, err = io.ReadFull(w.br, b[:]); err != nil {
			return
		}
		n = binary.BigEndian.Uint64(b[:])
	}
	if n > maxMessage {
		err = errors.New("websocket: Frame zu groß")
		return
	}
	if op >= 0x8 && (n > 125 || !fin) {
		err = errors.New("websocket: ungültiger Steuer-Frame")
		return
	}
	var mask [4]byte
	if masked {
		if _, err = io.ReadFull(w.br, mask[:]); err != nil {
			return
		}
	}
	payload = make([]byte, n)
	if _, err = io.ReadFull(w.br, payload); err != nil {
		return
	}
	if masked {
		for i := range payload {
			payload[i] ^= mask[i%4]
		}
	}
	return
}

// Ping sendet einen Ping-Frame.
func (w *WSConn) Ping() error { return w.writeFrame(opPing, nil) }

// Close schließt die Verbindung (Close-Frame wird versucht).
func (w *WSConn) Close() error {
	_ = w.writeFrame(opClose, []byte{0x03, 0xE8})
	return w.c.Close()
}
