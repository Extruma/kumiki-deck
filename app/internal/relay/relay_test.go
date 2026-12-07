// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package relay

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sync"
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	p, err := Parse("kd2|1796293222583|1|7|42\n")
	if err != nil || p != (Press{Seq: 1796293222583, Page: 1, Cell: 7, ID: 42}) {
		t.Fatalf("%+v %v", p, err)
	}
	for _, bad := range []string{"", "kd1|1|0|1|1", "kd2|1|0|1", "kd2|1|0|0|1", "kd2|1|0|16|1",
		"kd2|x|0|1|1", "kd2|-1|0|1|1", "kd2|1|0|1|1|9", "kd2|1|100|1|1", "kd2||0|1|1"} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("%q müsste abgelehnt werden", bad)
		}
	}
}

func TestNewTopic(t *testing.T) {
	re := regexp.MustCompile(`^kd-[a-z2-7]{26}$`)
	a, _ := NewTopic()
	b, _ := NewTopic()
	if !re.MatchString(a) || a == b || !TopicPattern.MatchString(a) {
		t.Fatalf("%q %q", a, b)
	}
}

// fakeNtfy liefert je Verbindung die nächste Zeilenliste und hält danach offen
// (hold) oder schließt.
type fakeNtfy struct {
	mu    sync.Mutex
	conns []*http.Request
	plans [][]string
	hold  bool
}

func (f *fakeNtfy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	n := len(f.conns)
	f.conns = append(f.conns, r)
	var lines []string
	if n < len(f.plans) {
		lines = f.plans[n]
	}
	hold := f.hold || n >= len(f.plans)
	f.mu.Unlock()
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.WriteHeader(200)
	fl := w.(http.Flusher)
	fl.Flush()
	for _, l := range lines {
		fmt.Fprintln(w, l)
		fl.Flush()
	}
	if hold {
		<-r.Context().Done()
	}
}

func (f *fakeNtfy) requests() []*http.Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]*http.Request(nil), f.conns...)
}

func msg(id string, ts time.Time, body string) string {
	return fmt.Sprintf(`{"id":%q,"time":%d,"event":"message","topic":"kd-x","message":%q}`, id, ts.Unix(), body)
}

type collector struct {
	mu sync.Mutex
	p  []Press
}

func (c *collector) add(p Press) { c.mu.Lock(); c.p = append(c.p, p); c.mu.Unlock() }
func (c *collector) get() []Press {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]Press(nil), c.p...)
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("Zeitüberschreitung: " + what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestSubscribeFilterReconnect(t *testing.T) {
	now := time.Now()
	f := &fakeNtfy{plans: [][]string{
		{
			`{"id":"o1","time":1,"event":"open","topic":"kd-x"}`,
			msg("m1", now, "kd2|5|0|1|1"),
			msg("m1", now, "kd2|5|0|1|1"),                      // gleiche ntfy-ID
			msg("m2", now.Add(-30*time.Second), "kd2|5|0|2|2"), // zu alt
			msg("m3", now, "hallo"),                            // falsches Format
			`{"id":"k1","time":1,"event":"keepalive","topic":"kd-x"}`,
			msg("m4", now, "kd2|5|1|3|3"),
			msg("m5", now, "kd2|5|1|3|3"), // gleiche Widget-Anfrage erneut gesendet
			`kein json`,
		},
		{msg("m6", now, "kd2|5|0|4|4")},
	}}
	srv := httptest.NewServer(f)
	defer srv.Close()
	c := &collector{}
	s := &Subscriber{OnPress: c.add, MinBackoff: 10 * time.Millisecond, MaxBackoff: 20 * time.Millisecond}
	s.Configure(Settings{Enabled: true, Server: srv.URL + "/", Topic: "kd-x", Token: "geheim"})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()

	waitFor(t, "drei Tastendrücke", func() bool { return len(c.get()) == 3 })
	got := c.get()
	want := []Press{{5, 0, 1, 1}, {5, 1, 3, 3}, {5, 0, 4, 4}}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("Druck %d: %+v, erwartet %+v", i, got[i], want[i])
		}
	}
	reqs := f.requests()
	if len(reqs) < 2 {
		t.Fatal("kein Reconnect")
	}
	if reqs[0].URL.Path != "/kd-x/json" || reqs[0].URL.Query().Get("since") != "" {
		t.Fatalf("erste Anfrage %s", reqs[0].URL)
	}
	if reqs[0].Header.Get("Authorization") != "Bearer geheim" {
		t.Fatal("Bearer-Token fehlt")
	}
	if reqs[1].URL.Query().Get("since") != "m5" {
		t.Fatalf("Reconnect ohne since=<letzte id>: %s", reqs[1].URL)
	}
	waitFor(t, "verbunden", func() bool { return s.Status().Connected })
	if st := s.Status(); !st.Enabled || st.LastMessage == "" {
		t.Fatalf("Status %+v", st)
	}
	cancel()
	<-done
	if s.Status().Connected {
		t.Fatal("nach Ende noch verbunden")
	}
}

func TestKeepaliveTimeoutAndReconfigure(t *testing.T) {
	f := &fakeNtfy{hold: true}
	srv := httptest.NewServer(f)
	defer srv.Close()
	s := &Subscriber{Keepalive: 80 * time.Millisecond, MinBackoff: 5 * time.Millisecond, MaxBackoff: 10 * time.Millisecond}
	s.Configure(Settings{Enabled: true, Server: srv.URL, Topic: "kd-a"})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go s.Run(ctx)
	waitFor(t, "Reconnect nach Keepalive-Timeout", func() bool { return len(f.requests()) >= 2 })

	// Topic ändern → sofort neue Verbindung zum neuen Topic
	s.Configure(Settings{Enabled: true, Server: srv.URL, Topic: "kd-b"})
	waitFor(t, "Verbindung mit neuem Topic", func() bool {
		r := f.requests()
		return r[len(r)-1].URL.Path == "/kd-b/json"
	})
	// Abschalten → getrennt
	s.Configure(Settings{Enabled: false, Server: srv.URL, Topic: "kd-b"})
	waitFor(t, "getrennt", func() bool { return !s.Status().Connected })
}

func TestServerErrors(t *testing.T) {
	var mu sync.Mutex
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		n++
		mu.Unlock()
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()
	s := &Subscriber{MinBackoff: 5 * time.Millisecond, MaxBackoff: 10 * time.Millisecond}
	s.Configure(Settings{Enabled: true, Server: srv.URL, Topic: "kd-a"})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go s.Run(ctx)
	waitFor(t, "Wiederholung mit Backoff", func() bool { mu.Lock(); defer mu.Unlock(); return n >= 3 })
	if s.Status().Connected {
		t.Fatal("403 darf nicht als verbunden gelten")
	}
	if _, err := (Settings{Server: "ftp://x", Topic: "a"}).URL(); err == nil {
		t.Fatal("Server-Prüfung")
	}
	if _, err := (Settings{Server: "https://ntfy.sh", Topic: "a/b"}).URL(); err == nil {
		t.Fatal("Topic-Prüfung")
	}
}
