// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package server

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"net"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/extruma/kumiki-deck/internal/config"
	"github.com/extruma/kumiki-deck/internal/remote"
)

// Zwei PCs: „laptop“ nimmt Aktionen an, „main“ koppelt per Code und führt eine Aktion dort aus.
func TestTwoPCs(t *testing.T) {
	laptop, main := newEnv(t), newEnv(t)
	cert, err := LoadOrCreateCert(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	fp, _ := Fingerprint(cert)
	laptop.ui.Fingerprint = fp
	srv := httptest.NewUnstartedServer(laptop.dev)
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{cert}}
	srv.StartTLS()
	defer srv.Close()
	_, port, _ := net.SplitHostPort(srv.Listener.Addr().String())
	p, _ := strconv.Atoi(port)
	laptop.store.Update(func(c *config.Config) error { c.Device.Port = p; return nil })

	// ohne Freigabe: abgelehnt
	cl := &remote.Client{Store: main.store}
	pc := config.PC{ID: "pc1", Name: "Laptop", Hosts: []string{"10.255.255.1", "127.0.0.1"}, Port: p, Token: strings.Repeat("x", 48), Fingerprint: fp}
	if _, err := cl.Ping(context.Background(), pc); err == nil {
		t.Fatal("ohne Freigabe erreichbar")
	}
	// Freigabe einschalten, Code holen
	h := laptop.ui.Handler()
	w := uiReq(t, h, "POST", "/api/remote", strings.NewReader(`{"enabled":true}`), nil)
	var info struct{ Code string }
	json.Unmarshal(w.Body.Bytes(), &info)
	code, err := remote.Decode(info.Code)
	if err != nil {
		t.Fatalf("Code: %v %s", err, w.Body)
	}
	code.Hosts = []string{"127.0.0.1"} // im Test nur lokal
	main.ui.PCClient = cl
	w = uiReq(t, main.ui.Handler(), "POST", "/api/pcs", strings.NewReader(`{"code":"`+code.Encode()+`"}`), nil)
	if w.Code != 200 || len(main.store.Current().PCs) != 1 || strings.Contains(w.Body.String(), code.Token) {
		t.Fatalf("koppeln: %d %s", w.Code, w.Body)
	}
	// Aktion auf dem Laptop ausführen
	if err := cl.Run(context.Background(), "pc1", config.Action{Type: "media", Key: "next"}); err != nil {
		t.Fatal(err)
	}
	if c := laptop.plat.Calls(); len(c) == 0 || !strings.Contains(c[len(c)-1], "next") {
		t.Fatalf("Laptop: %v", c)
	}
	// Navigation darf nicht ferngesteuert werden
	if err := cl.Run(context.Background(), "pc1", config.Action{Type: "page", To: "next"}); err == nil {
		t.Fatal("Seitenwechsel ferngesteuert")
	}
	// falscher Fingerabdruck
	bad := main.store.Current().PCs[0]
	bad.Fingerprint = strings.Repeat("AA:", 31) + "AA"
	if _, err := cl.Ping(context.Background(), bad); err == nil {
		t.Fatal("falsches Zertifikat akzeptiert")
	}
	// neues Token → alter Zugang gesperrt
	uiReq(t, h, "POST", "/api/remote", strings.NewReader(`{"enabled":true,"renew":true}`), nil)
	if err := cl.Run(context.Background(), "pc1", config.Action{Type: "media", Key: "next"}); err == nil || !strings.Contains(err.Error(), "freigegeben") {
		t.Fatalf("altes Token: %v", err)
	}
}
