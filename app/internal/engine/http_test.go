// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package engine

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/extruma/kumiki-deck/internal/config"
)

func TestHTTPAction(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = r.Method + " " + r.Header.Get("X-Test") + " " + string(b)
		if r.URL.Path == "/fail" {
			w.WriteHeader(500)
		}
	}))
	defer srv.Close()
	e, _, _, _ := setup(t, nil)
	err := e.runAction(context.Background(), "standard", config.Action{Type: "http", URL: srv.URL, Body: "x=1", Headers: map[string]string{"X-Test": "ja"}})
	if err != nil || got != "POST ja x=1" {
		t.Fatalf("%v %q", err, got)
	}
	if err := e.runAction(context.Background(), "standard", config.Action{Type: "http", URL: srv.URL + "/fail"}); err == nil {
		t.Fatal("HTTP 500 muss Fehler sein")
	}
}
