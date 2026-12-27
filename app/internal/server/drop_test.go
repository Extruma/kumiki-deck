// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package server

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
)

func TestUIDrop(t *testing.T) {
	e := newEnv(t)
	h := e.ui.Handler()
	post := func(name, data string) (int, DropResult, string) {
		body, _ := json.Marshal(map[string]string{"name": name, "data": base64.StdEncoding.EncodeToString([]byte(data))})
		w := uiReq(t, h, "POST", "/api/drop", strings.NewReader(string(body)), nil)
		var r DropResult
		json.Unmarshal(w.Body.Bytes(), &r)
		return w.Code, r, w.Body.String()
	}
	if c, r, b := post("obs64.exe", ""); c != 200 || r.Kind != "launch" || !strings.HasSuffix(r.Path, `\obs64.exe`) || r.Name != "OBS Studio" {
		t.Fatalf("exe: %d %s", c, b)
	}
	if c, r, b := post(`C:\fake\path\Spotify.lnk`, "kaputt"); c != 400 {
		t.Fatalf("kaputte lnk: %d %s %+v", c, b, r)
	}
	if c, r, b := post("CS2.url", "[InternetShortcut]\nURL=steam://rungameid/730\n"); c != 200 || r.Kind != "url" || r.URL != "steam://rungameid/730" || r.Name != "CS2" {
		t.Fatalf("url: %d %s", c, b)
	}
	if c, _, _ := post("x.url", "[InternetShortcut]\nURL=file:///C:/Windows/system32/calc.exe\n"); c != 400 {
		t.Fatalf("file-URL: %d", c)
	}
	if c, _, b := post("unbekannt.exe", ""); c != 422 || !strings.Contains(b, "Verknüpfung") {
		t.Fatalf("unbekannt: %d %s", c, b)
	}
}

func TestUIAppIcon(t *testing.T) {
	e := newEnv(t)
	w := uiReq(t, e.ui.Handler(), "POST", "/api/appicon", strings.NewReader(`{"path":"\\\\server\\share\\x.exe"}`), nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"image":""`) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}
