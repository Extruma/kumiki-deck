// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package youtube

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseChannel(t *testing.T) {
	for in, want := range map[string]string{
		"https://www.youtube.com/@MrBeast":    "@MrBeast",
		"https://youtube.com/@gronkh/streams": "@gronkh",
		"youtube.com/@rewinside?si=abc":       "@rewinside",
		"@Papaplatte":                         "@Papaplatte",
		"Papaplatte":                          "@Papaplatte",
		"https://www.youtube.com/channel/UCX6OQ3DkcsbYNE6H8uQQuVA": "UCX6OQ3DkcsbYNE6H8uQQuVA",
		"UCX6OQ3DkcsbYNE6H8uQQuVA":                                 "UCX6OQ3DkcsbYNE6H8uQQuVA",
		"https://www.youtube.com/watch?v=dQw4w9WgXcQ":              "",
		"https://www.twitch.tv/gronkh":                             "",
		"@a/../b":                                                  "",
		"":                                                         "",
	} {
		if got := ParseChannel(in); got != want {
			t.Errorf("ParseChannel(%q) = %q, want %q", in, got, want)
		}
	}
}

const livePage = `<html><link rel="canonical" href="https://www.youtube.com/watch?v=abcdefghijk">
<script>var ytInitialPlayerResponse = {"microformat":{"liveBroadcastDetails":{"isLiveNow":true}}};
var ytInitialData = {"viewCount":{"videoViewCountRenderer":{"viewCount":{"runs":[{"text":"1.234"},{"text":" Zuschauer"}]},"isLive":true,"originalViewCount":"1234"}}};</script></html>`

const livePageNoOriginal = `<script>{"isLiveNow": true, "viewCount":{"runs":[{"text":"12.345"},{"text":" watching"}]}}</script>`

const offPage = `<html><link rel="canonical" href="https://www.youtube.com/@off"><script>{"isLiveNow":false}</script></html>`

func TestClient(t *testing.T) {
	var apiCalls int
	mux := http.NewServeMux()
	mux.HandleFunc("/@live/live", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, livePage) })
	mux.HandleFunc("/@live2/live", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, livePageNoOriginal) })
	mux.HandleFunc("/@off/live", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, offPage) })
	mux.HandleFunc("/channel/UCX6OQ3DkcsbYNE6H8uQQuVA/live", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, offPage) })
	mux.HandleFunc("/videos", func(w http.ResponseWriter, r *http.Request) {
		apiCalls++
		if r.URL.Query().Get("key") != "k" || r.URL.Query().Get("id") != "abcdefghijk" {
			w.WriteHeader(403)
			return
		}
		fmt.Fprint(w, `{"items":[{"liveStreamingDetails":{"concurrentViewers":"5000"}}]}`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	oldS, oldV := SiteURL, VideosURL
	SiteURL, VideosURL = srv.URL+"/", srv.URL+"/videos"
	defer func() { SiteURL, VideosURL = oldS, oldV }()

	c := New(nil)
	changes := 0
	c.OnChange(func() { changes++ })
	c.Configure("", []string{"@live", "@live2", "@off", "UCX6OQ3DkcsbYNE6H8uQQuVA"})
	c.refresh(context.Background())
	if s, _ := c.Stream("@live"); !s.Live || s.Viewers != 1234 {
		t.Fatalf("@live = %+v", s)
	}
	if s, _ := c.Stream("@live2"); !s.Live || s.Viewers != 12345 {
		t.Fatalf("@live2 = %+v", s)
	}
	if s, ok := c.Stream("@off"); !ok || s.Live {
		t.Fatalf("@off = %+v %v", s, ok)
	}
	if s, ok := c.Stream("UCX6OQ3DkcsbYNE6H8uQQuVA"); !ok || s.Live {
		t.Fatalf("UC… = %+v %v", s, ok)
	}
	if changes != 1 || apiCalls != 0 {
		t.Fatalf("changes=%d api=%d", changes, apiCalls)
	}

	c.Configure("k", []string{"@live"})
	c.refresh(context.Background())
	if s, _ := c.Stream("@live"); s.Viewers != 5000 || apiCalls != 1 {
		t.Fatalf("mit API-Schlüssel: %+v api=%d", s, apiCalls)
	}

	c.Configure("", []string{"@fehlt"})
	c.refresh(context.Background())
	if _, ok, _ := c.Status(); ok {
		t.Fatal("unbekannter Kanal muss als Fehler gelten")
	}
}
