// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package server

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/extruma/kumiki-deck/internal/platform"
)

// DropResult ist eine aufs Gerät gezogene Anwendung, Verknüpfung oder Internetadresse.
type DropResult struct {
	Kind  string `json:"kind"` // "launch" oder "url"
	Name  string `json:"name"`
	Path  string `json:"path,omitempty"`
	Args  string `json:"args,omitempty"`
	URL   string `json:"url,omitempty"`
	Image string `json:"image,omitempty"` // Asset-ID des Programmsymbols
}

// drop: POST /api/drop {name, data?} → Aktion für eine hineingezogene Datei.
// Browser geben den Pfad einer gezogenen Datei nicht preis: .lnk und .url werden deshalb
// mitgeschickt und gelesen, eine .exe wird über die installierten Apps gesucht.
func (u *UI) drop(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
		Data string `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 512<<10)).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "Ungültige Anfrage")
		return
	}
	name := path.Base(strings.ReplaceAll(strings.TrimSpace(in.Name), `\`, "/"))
	ext := strings.ToLower(path.Ext(name))
	base := strings.TrimSuffix(name, path.Ext(name))
	data, _ := base64.StdEncoding.DecodeString(in.Data)
	res := DropResult{Kind: "launch", Name: base}
	icon, iconIdx := "", 0
	switch ext {
	case ".url":
		res.Kind, res.URL = "url", platform.ParseURLFile(data)
		if res.URL == "" {
			writeErr(w, http.StatusBadRequest, "In der Internetverknüpfung steht keine Adresse.")
			return
		}
		if l := strings.ToLower(res.URL); strings.HasPrefix(l, "file:") || strings.HasPrefix(l, "javascript:") {
			writeErr(w, http.StatusBadRequest, "Diese Adresse kann nicht übernommen werden.")
			return
		}
	case ".lnk":
		s, err := platform.ParseLnk(data)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "Die Verknüpfung konnte nicht gelesen werden.")
			return
		}
		res.Path, res.Args, icon = s.Target, s.Args, s.Target
		if s.Icon != "" {
			icon, iconIdx = splitIcon(s.Icon)
		}
		if res.Path == "" { // z. B. Store-App: über die Startmenü-Einträge suchen
			if a, ok := u.findApp(base, ""); ok {
				res.Path, icon, iconIdx = a.Path, a.Path, 0
			}
		}
	default:
		if a, ok := u.findApp(base, name); ok {
			res.Path, res.Name = a.Path, a.Name
			icon = a.Path
		}
	}
	if res.Kind == "launch" && res.Path == "" {
		writeErr(w, http.StatusUnprocessableEntity, "„"+name+"“ wurde nicht gefunden. Der Browser verrät den Speicherort gezogener Programme nicht – bitte die Verknüpfung (z. B. vom Desktop) ziehen oder „App auswählen …“ nutzen.")
		return
	}
	res.Image = u.iconAsset(icon, iconIdx)
	writeJSON(w, 200, res)
}

// splitIcon trennt „datei.dll,3“ in Pfad und Index.
func splitIcon(s string) (string, int) {
	if i := strings.LastIndexByte(s, ','); i > 0 {
		if n, err := strconv.Atoi(strings.TrimSpace(s[i+1:])); err == nil {
			return s[:i], n
		}
	}
	return s, 0
}

// findApp sucht eine installierte App nach Anzeigename oder EXE-Dateiname.
func (u *UI) findApp(name, exe string) (platform.App, bool) {
	l, ok := u.Platform.(platform.AppLister)
	if !ok {
		return platform.App{}, false
	}
	list, err := cachedApps(l, false)
	if err != nil {
		return platform.App{}, false
	}
	exe, name = strings.ToLower(exe), strings.ToLower(name)
	for _, a := range list { // exakter EXE-Name hat Vorrang
		if exe != "" && strings.HasSuffix(strings.ToLower(a.ID), `\`+exe) {
			return a, true
		}
	}
	for _, a := range list {
		if strings.ToLower(a.Name) == name {
			return a, true
		}
	}
	return platform.App{}, false
}

// iconAsset speichert das Programmsymbol als Bild und liefert die Asset-ID ("" = keins).
func (u *UI) iconAsset(src string, idx int) string {
	ie, ok := u.Platform.(platform.IconExtractor)
	src = strings.TrimSpace(src)
	if !ok || src == "" || strings.HasPrefix(src, `\\`) || strings.HasPrefix(src, "//") { // keine Netzwerkpfade
		return ""
	}
	png, err := ie.IconPNG(src, idx)
	if err != nil {
		return ""
	}
	id, err := u.saveAsset(png, "png")
	if err != nil {
		return ""
	}
	return id
}

// appIcon: POST /api/appicon {path} → {image} (Symbol einer gewählten App, "" = keins).
func (u *UI) appIcon(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "Ungültige Anfrage")
		return
	}
	writeJSON(w, 200, map[string]string{"image": u.iconAsset(in.Path, 0)})
}

// backgroundStop: POST /api/background/stop {cmd} → Befehl ohne Fenster beenden ("" = alle).
func (u *UI) backgroundStop(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Cmd string `json:"cmd"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 16<<10)).Decode(&in)
	if !platform.StopBackground(in.Cmd) {
		writeErr(w, http.StatusNotFound, "Dieser Befehl läuft nicht mehr.")
		return
	}
	if u.Log != nil {
		u.Log.Infof("Befehl ohne Fenster beendet: %s", in.Cmd)
	}
	writeJSON(w, 200, map[string]any{"background": platform.Background()})
}

var pickMu sync.Mutex

// pickFolder: POST /api/pickfolder {start} → {path} über den Windows-Dialog ("" = abgebrochen).
func (u *UI) pickFolder(w http.ResponseWriter, r *http.Request) {
	fp, ok := u.Platform.(platform.FolderPicker)
	if !ok {
		writeErr(w, http.StatusNotImplemented, "Auf diesem System nicht verfügbar – Pfad von Hand eintragen.")
		return
	}
	var in struct {
		Start string `json:"start"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&in)
	if !pickMu.TryLock() {
		writeErr(w, http.StatusConflict, "Der Auswahldialog ist schon offen.")
		return
	}
	defer pickMu.Unlock()
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(11 * time.Minute)) // Dialog darf dauern
	p, err := fp.PickFolder(in.Start)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, 200, map[string]string{"path": p})
}
