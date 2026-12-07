// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package twitch

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestParseLogin(t *testing.T) {
	for in, want := range map[string]string{
		"https://www.twitch.tv/Shroud":           "shroud",
		"twitch.tv/papaplatte/videos?filter=all": "papaplatte",
		"@MontanaBlack88":                        "montanablack88",
		" gronkh ":                               "gronkh",
		"https://www.twitch.tv/":                 "",
		"x":                                      "",
		"evil/../name":                           "",
		"https://youtube.com/@foo":               "",
	} {
		if got := ParseLogin(in); got != want {
			t.Errorf("ParseLogin(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFormatViewers(t *testing.T) {
	for n, want := range map[int]string{0: "0", 987: "987", 1000: "1k", 1234: "1,2k", 9999: "10k", 12345: "12k", 999999: "999k", 1300000: "1,3M"} {
		if got := FormatViewers(n); got != want {
			t.Errorf("FormatViewers(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestDecAPI(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch strings.TrimPrefix(r.URL.Path, "/") {
		case "live":
			fmt.Fprint(w, "1234")
		case "off":
			fmt.Fprint(w, "off is offline")
		default:
			fmt.Fprint(w, "User not found: x")
		}
	}))
	defer srv.Close()
	old := DecAPIURL
	DecAPIURL = srv.URL + "/"
	defer func() { DecAPIURL = old }()

	c := New(nil)
	var n atomic.Int32
	c.OnChange(func() { n.Add(1) })
	c.Configure("", "", []string{"live", "off", "bad"})
	c.refresh(context.Background())
	if s, ok := c.Stream("live"); !ok || !s.Live || s.Viewers != 1234 {
		t.Fatalf("live = %+v %v", s, ok)
	}
	if s, ok := c.Stream("off"); !ok || s.Live {
		t.Fatalf("off = %+v %v", s, ok)
	}
	if _, ok := c.Stream("bad"); ok {
		t.Fatal("unbekannter Kanal darf keinen Zustand haben")
	}
	if n.Load() != 1 {
		t.Fatalf("OnChange %d×", n.Load())
	}
	c.refresh(context.Background()) // unverändert → kein Callback
	if n.Load() != 1 {
		t.Fatalf("OnChange ohne Änderung")
	}
	if _, _, src := c.Status(); src != "decapi.me" {
		t.Fatal(src)
	}
}

func TestHelix(t *testing.T) {
	var tokens atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		if r.Form.Get("client_secret") != "sec" {
			w.WriteHeader(400)
			return
		}
		n := tokens.Add(1)
		fmt.Fprintf(w, `{"access_token":"tok%d","expires_in":3600}`, n)
	})
	mux.HandleFunc("/streams", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Client-Id") != "id" {
			w.WriteHeader(400)
			return
		}
		if r.Header.Get("Authorization") == "Bearer tok1" { // erstes Token „abgelaufen“
			w.WriteHeader(401)
			return
		}
		if got := r.URL.Query()["user_login"]; len(got) != 2 {
			t.Errorf("user_login = %v", got)
		}
		fmt.Fprint(w, `{"data":[{"user_login":"Shroud","type":"live","viewer_count":25000}]}`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	oldT, oldS := TokenURL, StreamsURL
	TokenURL, StreamsURL = srv.URL+"/token", srv.URL+"/streams"
	defer func() { TokenURL, StreamsURL = oldT, oldS }()

	c := New(nil)
	c.Configure("id", "sec", []string{"shroud", "gronkh"})
	c.refresh(context.Background())
	if s, _ := c.Stream("shroud"); !s.Live || s.Viewers != 25000 {
		t.Fatalf("shroud = %+v", s)
	}
	if s, ok := c.Stream("gronkh"); !ok || s.Live {
		t.Fatalf("gronkh = %+v %v", s, ok)
	}
	if tokens.Load() != 2 {
		t.Fatalf("Token %d× geholt, erwartet 2 (Erneuerung nach 401)", tokens.Load())
	}
	if _, ok, src := c.Status(); !ok || src != "Twitch-API" {
		t.Fatal(ok, src)
	}

	c.Configure("id", "falsch", []string{"shroud"})
	c.refresh(context.Background())
	if _, ok, _ := c.Status(); ok {
		t.Fatal("falsches Secret muss als Fehler gelten")
	}
}
