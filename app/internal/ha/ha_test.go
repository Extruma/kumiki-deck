// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package ha

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func TestHA(t *testing.T) {
	var mu sync.Mutex
	state := "off"
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(401)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.Method == "POST" && r.URL.Path == "/api/services/light/toggle":
			json.NewDecoder(r.Body).Decode(&gotBody)
			state = "on"
			w.Write([]byte("[]"))
		case r.URL.Path == "/api/states/light.buero":
			json.NewEncoder(w).Encode(map[string]any{"entity_id": "light.buero", "state": state})
		case r.URL.Path == "/api/states":
			w.Write([]byte(`[{"entity_id":"light.b","state":"off","attributes":{"friendly_name":"B"}},{"entity_id":"light.a","state":"on","attributes":{}}]`))
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	PollInterval = 50 * time.Millisecond

	c := New(nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := c.CallService(ctx, "light", "toggle", "light.buero", nil); err != ErrDisabled {
		t.Fatal(err)
	}
	go c.Run(ctx)
	c.Configure(true, srv.URL+"/", "tok", []string{"light.buero"})
	deadline := time.Now().Add(2 * time.Second)
	for {
		if _, known := c.OnState("light.buero"); known {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("kein Zustand")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if on, _ := c.OnState("light.buero"); on {
		t.Fatal("sollte aus sein")
	}
	if err := c.CallService(ctx, "light", "toggle", "light.buero", map[string]any{"brightness": 100}); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	if gotBody["entity_id"] != "light.buero" || gotBody["brightness"] != float64(100) {
		t.Errorf("Body %v", gotBody)
	}
	mu.Unlock()
	for {
		if on, _ := c.OnState("light.buero"); on {
			break
		}
		if time.Now().After(deadline.Add(time.Second)) {
			t.Fatal("Zustand nicht aktualisiert")
		}
		time.Sleep(10 * time.Millisecond)
	}
	ents, err := c.Entities(ctx)
	if err != nil || len(ents) != 2 || ents[0].ID != "light.a" || ents[1].Name != "B" {
		t.Fatalf("%v %v", ents, err)
	}
	if _, ok := c.Status(); !ok {
		t.Error("ok erwartet")
	}
	c.Configure(true, srv.URL, "falsch", nil)
	if err := c.CallService(ctx, "light", "toggle", "", nil); err == nil {
		t.Error("401 erwartet")
	}
}
