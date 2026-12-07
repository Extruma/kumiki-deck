// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package obs

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// --- minimaler Test-WebSocket-Server (Server-Seite, unmaskierte Frames) ---

type srvConn struct {
	c   net.Conn
	br  *bufio.Reader
	wmu sync.Mutex
}

func (s *srvConn) write(op byte, fin bool, p []byte) {
	s.wmu.Lock()
	defer s.wmu.Unlock()
	b0 := op
	if fin {
		b0 |= 0x80
	}
	h := []byte{b0}
	switch {
	case len(p) < 126:
		h = append(h, byte(len(p)))
	case len(p) <= 0xFFFF:
		h = append(h, 126, byte(len(p)>>8), byte(len(p)))
	default:
		h = append(h, 127)
		h = binary.BigEndian.AppendUint64(h, uint64(len(p)))
	}
	s.c.Write(append(h, p...))
}

func (s *srvConn) writeJSON(v any) { b, _ := json.Marshal(v); s.write(opText, true, b) }

func (s *srvConn) read() (byte, []byte, error) {
	var h [2]byte
	if _, err := io.ReadFull(s.br, h[:]); err != nil {
		return 0, nil, err
	}
	if h[1]&0x80 == 0 {
		return 0, nil, io.ErrUnexpectedEOF // Client muss maskieren
	}
	n := uint64(h[1] & 0x7F)
	if n == 126 {
		var b [2]byte
		io.ReadFull(s.br, b[:])
		n = uint64(binary.BigEndian.Uint16(b[:]))
	} else if n == 127 {
		var b [8]byte
		io.ReadFull(s.br, b[:])
		n = binary.BigEndian.Uint64(b[:])
	}
	var m [4]byte
	io.ReadFull(s.br, m[:])
	p := make([]byte, n)
	if _, err := io.ReadFull(s.br, p); err != nil {
		return 0, nil, err
	}
	for i := range p {
		p[i] ^= m[i%4]
	}
	return h[0] & 0x0F, p, nil
}

type fakeOBS struct {
	mu       sync.Mutex
	password string
	calls    []string
	gotPong  bool
	enabled  bool
	conns    []net.Conn
}

func (f *fakeOBS) kill() {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.conns {
		c.Close()
	}
	f.conns = nil
}

func (f *fakeOBS) handler(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Sec-WebSocket-Protocol") != "obswebsocket.json" {
			http.Error(w, "proto", 400)
			return
		}
		hj := w.(http.Hijacker)
		c, brw, err := hj.Hijack()
		if err != nil {
			return
		}
		defer c.Close()
		f.mu.Lock()
		f.conns = append(f.conns, c)
		f.mu.Unlock()
		key := r.Header.Get("Sec-WebSocket-Key")
		io.WriteString(c, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: "+
			AcceptKey(key)+"\r\nSec-WebSocket-Protocol: obswebsocket.json\r\n\r\n")
		s := &srvConn{c: c, br: brw.Reader}
		s.writeJSON(map[string]any{"op": 0, "d": map[string]any{"obsWebSocketVersion": "5.5.0", "rpcVersion": 1,
			"authentication": map[string]any{"challenge": "chal", "salt": "salz"}}})
		_, p, err := s.read()
		if err != nil {
			return
		}
		var id struct {
			D struct {
				Auth string `json:"authentication"`
				Subs int    `json:"eventSubscriptions"`
			} `json:"d"`
		}
		json.Unmarshal(p, &id)
		if id.D.Auth != Auth(f.password, "salz", "chal") {
			s.write(opClose, true, []byte{0x0F, 0xA9}) // 4009
			return
		}
		s.writeJSON(map[string]any{"op": 2, "d": map[string]any{"negotiatedRpcVersion": 1}})
		s.write(opPing, true, []byte("hi"))
		for {
			op, p, err := s.read()
			if err != nil {
				return
			}
			if op == opPong {
				f.mu.Lock()
				f.gotPong = true
				f.mu.Unlock()
				continue
			}
			if op == opClose {
				return
			}
			var req struct {
				D struct {
					Type string         `json:"requestType"`
					ID   string         `json:"requestId"`
					Data map[string]any `json:"requestData"`
				} `json:"d"`
			}
			json.Unmarshal(p, &req)
			f.mu.Lock()
			f.calls = append(f.calls, req.D.Type)
			f.mu.Unlock()
			resp := map[string]any{}
			ok := true
			var event map[string]any
			switch req.D.Type {
			case "GetStreamStatus", "GetRecordStatus":
				resp["outputActive"] = false
			case "GetCurrentProgramScene":
				resp["currentProgramSceneName"] = "Kamera"
			case "SetCurrentProgramScene":
				event = map[string]any{"eventType": "CurrentProgramSceneChanged", "eventData": map[string]any{"sceneName": req.D.Data["sceneName"]}}
			case "ToggleStream":
				event = map[string]any{"eventType": "StreamStateChanged", "eventData": map[string]any{"outputActive": true}}
			case "GetSceneList":
				resp["scenes"] = []map[string]any{{"sceneName": "Pause", "sceneIndex": 0}, {"sceneName": "Kamera", "sceneIndex": 1}}
			case "GetSceneItemList":
				resp["sceneItems"] = []map[string]any{{"sourceName": "Mikro", "sceneItemIndex": 0}, {"sourceName": "Webcam", "sceneItemIndex": 1}}
			case "GetSceneItemId":
				resp["sceneItemId"] = 7
			case "GetSceneItemEnabled":
				resp["sceneItemEnabled"] = true
			case "SetSceneItemEnabled":
				f.mu.Lock()
				f.enabled = req.D.Data["sceneItemEnabled"].(bool)
				f.mu.Unlock()
			default:
				ok = false
			}
			msg, _ := json.Marshal(map[string]any{"op": 7, "d": map[string]any{"requestType": req.D.Type, "requestId": req.D.ID,
				"requestStatus": map[string]any{"result": ok, "code": 100}, "responseData": resp}})
			// Antwort fragmentiert senden, um das Zusammensetzen zu testen.
			half := len(msg) / 2
			s.write(opText, false, msg[:half])
			s.write(opPing, true, nil) // Steuer-Frame mitten in fragmentierter Nachricht
			s.write(opCont, true, msg[half:])
			if event != nil {
				s.writeJSON(map[string]any{"op": 5, "d": event})
			}
		}
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("Zeitüberschreitung")
}

func TestOBSClient(t *testing.T) {
	f := &fakeOBS{password: "geheim"}
	srv := httptest.NewServer(f.handler(t))
	defer srv.Close()
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")

	c := New(nil)
	changes := make(chan struct{}, 100)
	c.OnChange(func() { changes <- struct{}{} })
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go c.Run(ctx)

	// falsches Passwort → keine Verbindung
	c.Configure(true, wsURL, "falsch")
	time.Sleep(300 * time.Millisecond)
	if c.State().Connected {
		t.Fatal("trotz falschem Passwort verbunden")
	}
	if err := c.SetScene(ctx, "x"); err != ErrNotConnected {
		t.Fatalf("erwartet ErrNotConnected, bekam %v", err)
	}

	c.Configure(true, wsURL, "geheim")
	waitFor(t, func() bool { s := c.State(); return s.Connected && s.Scene == "Kamera" })

	if err := c.SetScene(ctx, "Pause"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return c.State().Scene == "Pause" })
	if err := c.Stream(ctx, "toggle"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return c.State().Streaming })
	sc, err := c.Scenes(ctx)
	if err != nil || len(sc) != 2 || sc[0] != "Kamera" {
		t.Fatalf("Szenen %v %v", sc, err)
	}
	if src, err := c.Sources(ctx, "Kamera"); err != nil || len(src) != 2 || src[0] != "Webcam" {
		t.Fatalf("Quellen %v %v", src, err)
	}
	if err := c.Source(ctx, "Kamera", "Webcam", "toggle"); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	if f.enabled { // war true → toggle → false
		t.Error("Quelle nicht umgeschaltet")
	}
	pong := f.gotPong
	f.mu.Unlock()
	if !pong {
		t.Error("kein Pong")
	}
	if _, err := c.Request(ctx, "Unbekannt", nil); err == nil || !strings.Contains(err.Error(), "Code 100") {
		t.Errorf("Fehler erwartet: %v", err)
	}
	if err := c.Record(ctx, "kaputt"); err == nil {
		t.Error("ungültiges do akzeptiert")
	}

	// Server weg → getrennt; Reconnect nach Neustart
	f.kill()
	waitFor(t, func() bool { return !c.State().Connected })
	waitFor(t, func() bool { return c.State().Connected })

	c.Configure(false, wsURL, "geheim")
	waitFor(t, func() bool { return !c.State().Connected })
}

func TestAuthVector(t *testing.T) {
	// unabhängig per Python (hashlib/base64) nachgerechnet
	if got := Auth("supersecretpassword", "salt123", "challenge456"); got != "6twMlPBVj3ybvQB4m04DkbGv/NVjl7ed9emm/qfGi0g=" {
		t.Fatalf("Auth = %s", got)
	}
}
