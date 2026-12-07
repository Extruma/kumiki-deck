// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package server

import (
	"net/http"
	"sync"
	"time"

	"github.com/extruma/kumiki-deck/internal/platform"
)

var appsCache struct {
	sync.Mutex
	at   time.Time
	list []platform.App
}

// apps: GET /api/apps → installierte Apps aus dem Startmenü (inkl. Microsoft Store).
func (u *UI) apps(w http.ResponseWriter, r *http.Request) {
	l, ok := u.Platform.(platform.AppLister)
	if !ok {
		writeJSON(w, 200, map[string]any{"apps": []platform.App{}, "msg": "Auf diesem System nicht verfügbar – Pfad von Hand eintragen."})
		return
	}
	appsCache.Lock()
	defer appsCache.Unlock()
	if appsCache.list == nil || time.Since(appsCache.at) > time.Minute || r.URL.Query().Get("fresh") == "1" {
		list, err := l.Apps()
		if err != nil {
			writeJSON(w, 200, map[string]any{"apps": []platform.App{}, "msg": err.Error()})
			return
		}
		appsCache.list, appsCache.at = list, time.Now()
	}
	writeJSON(w, 200, map[string]any{"apps": appsCache.list})
}
