// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package server

import (
	"context"
	"net/http"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/extruma/kumiki-deck/internal/update"
	"github.com/extruma/kumiki-deck/internal/widgetup"
)

// WidgetState ist der zuletzt geprüfte Stand des Widgets auf dem Kumiki (für die Übersicht).
type WidgetState struct {
	Bundled   string `json:"bundled"`   // in der App enthaltene Version
	Installed string `json:"installed"` // auf dem Kumiki installiert ("" = keins/unbekannt)
	Reachable bool   `json:"reachable"`
	Outdated  bool   `json:"outdated"` // Kumiki hat eine ältere Version als die App mitbringt
	Checked   string `json:"checked,omitempty"`
}

var widgetCache struct {
	mu sync.Mutex
	st WidgetState
}

func (u *UI) widgetState() WidgetState {
	widgetCache.mu.Lock()
	defer widgetCache.mu.Unlock()
	st := widgetCache.st
	st.Bundled = widgetup.BundledVersion()
	st.Outdated = st.Installed != "" && update.Newer(st.Bundled, st.Installed)
	return st
}

// CheckWidget fragt die installierte Widget-Version am Kumiki ab.
func (u *UI) CheckWidget(ctx context.Context) {
	st := WidgetState{Checked: time.Now().Format(time.RFC3339)}
	if ip := kumikiIP(u.Store.Current()); ip != "" {
		if c, err := u.kumiki(ip); err == nil {
			cctx, cancel := context.WithTimeout(ctx, 8*time.Second)
			v, _, err := c.Installed(cctx)
			cancel()
			st.Reachable, st.Installed = err == nil, v
		}
	}
	widgetCache.mu.Lock()
	widgetCache.st = st
	widgetCache.mu.Unlock()
}

// RunWidgetCheck prüft beim Start und dann alle 30 Minuten, bis ctx endet.
func (u *UI) RunWidgetCheck(ctx context.Context) {
	t := time.NewTimer(10 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		u.CheckWidget(ctx)
		t.Reset(30 * time.Minute)
	}
}

var installMu sync.Mutex

// updateInstall: POST /api/update/install → neue EXE laden, Prüfsumme prüfen, austauschen
// und die App neu starten.
func (u *UI) updateInstall(w http.ResponseWriter, r *http.Request) {
	if u.Update == nil || u.Restart == nil || u.ExePath == "" || runtime.GOOS != "windows" {
		writeErr(w, http.StatusNotImplemented, "Automatische Installation ist hier nicht möglich – bitte die neue Version von der Release-Seite laden.")
		return
	}
	if !installMu.TryLock() {
		writeErr(w, http.StatusConflict, "Installation läuft bereits")
		return
	}
	defer installMu.Unlock()
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	if name, err := u.Store.Backup("vor-update-" + u.Version); err != nil {
		u.Log.Errorf("Sicherung vor Update: %v", err)
		writeErr(w, http.StatusInternalServerError, "Sicherung der Konfiguration fehlgeschlagen – Update abgebrochen: "+err.Error())
		return
	} else {
		u.Log.Infof("Konfiguration vor dem Update gesichert: %s", name)
	}
	// Neue Fassung immer als kumikideck.exe in den Ordner der laufenden EXE; eine heruntergeladene
	// kumikideck-<Version>.exe wird nach dem Neustart gelöscht.
	target := update.StableName(u.ExePath)
	tmp := target + ".new"
	v, err := u.Update.Download(ctx, tmp)
	if err != nil {
		u.Log.Errorf("Update: %v", err)
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	if _, err := os.Stat(target); err == nil || strings.EqualFold(target, u.ExePath) {
		err = update.Replace(target, tmp)
		if err != nil {
			u.Log.Errorf("Update: %v", err)
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
	} else if err := os.Rename(tmp, target); err != nil {
		_ = os.Remove(tmp)
		u.Log.Errorf("Update: %v", err)
		writeErr(w, http.StatusInternalServerError, "Neue Fassung konnte nicht gespeichert werden: "+err.Error())
		return
	}
	u.Log.Infof("Update auf Version %s installiert (%s) – App startet neu", v, target)
	writeJSON(w, 200, map[string]any{"ok": true, "version": v, "file": target})
	go func() { time.Sleep(700 * time.Millisecond); u.Restart(target) }()
}
