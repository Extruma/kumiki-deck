// Copyright 2026 Yannik Blees / Extruma. MIT License.

package update

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"0.4.5", "0.4.4", true}, {"v0.5.0", "0.4.9", true}, {"0.4.4", "0.4.4", false}, {"0.4.10", "0.4.9", true}, {"0.4", "0.4.1", false}, {"1.0.0-beta", "0.9.9", true}} {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("%s > %s: %v", c.a, c.b, got)
		}
	}
}

func TestCheckFormats(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/gh" {
			w.Write([]byte(`{"tag_name":"v0.5.0","html_url":"https://github.com/x/y/releases/tag/v0.5.0","body":"Neu"}`))
			return
		}
		if r.URL.Path == "/own" {
			w.Write([]byte(`{"version":"0.4.4","url":"https://extruma.de/kumiki-deck"}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	n := 0
	c := &Checker{Current: "0.4.4", URL: srv.URL + "/gh", OnNew: func(Info) { n++ }}
	in := c.Check(context.Background())
	if !in.Available || in.Latest != "0.5.0" || in.URL == "" || n != 1 {
		t.Fatalf("%+v n=%d", in, n)
	}
	c.Check(context.Background())
	if n != 1 {
		t.Fatal("doppelt benachrichtigt")
	}
	c.URL = srv.URL + "/own"
	if in := c.Check(context.Background()); in.Available || in.Latest != "0.4.4" {
		t.Fatalf("%+v", in)
	}
	c.URL = srv.URL + "/nix"
	if in := c.Check(context.Background()); in.Error == "" {
		t.Fatal("404 ohne Fehler")
	}
}
