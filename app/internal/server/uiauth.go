// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package server

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/extruma/kumiki-deck/internal/config"
)

// Optionaler Passwortschutz der Einstellungsseite (zusätzlich zum Sitzungsschlüssel
// aus dem Tray). Gespeichert wird nur ein PBKDF2-SHA256-Hash mit Salz.

const (
	AuthHeader   = "X-Kumiki-Auth"
	pbkdf2Iter   = 310000
	authLifetime = 12 * time.Hour
)

type uiAuth struct {
	mu       sync.Mutex
	tokens   map[string]time.Time // Token → Ablauf
	fails    int
	lockedTo time.Time
}

// HashPassword erzeugt "pbkdf2-sha256$iter$salz$hash" (Base64).
func HashPassword(pw string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	k, err := pbkdf2.Key(sha256.New, pw, salt, pbkdf2Iter, 32)
	if err != nil {
		return "", err
	}
	e := base64.RawStdEncoding
	return "pbkdf2-sha256$" + strconv.Itoa(pbkdf2Iter) + "$" + e.EncodeToString(salt) + "$" + e.EncodeToString(k), nil
}

// CheckPassword prüft pw gegen den gespeicherten Hash (zeitkonstant).
func CheckPassword(stored, pw string) bool {
	p := strings.Split(stored, "$")
	if len(p) != 4 || p[0] != "pbkdf2-sha256" {
		return false
	}
	it, err := strconv.Atoi(p[1])
	if err != nil || it < 10000 || it > 10000000 {
		return false
	}
	e := base64.RawStdEncoding
	salt, err1 := e.DecodeString(p[2])
	want, err2 := e.DecodeString(p[3])
	if err1 != nil || err2 != nil || len(want) == 0 {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, pw, salt, it, len(want))
	return err == nil && subtle.ConstantTimeCompare(got, want) == 1
}

func (a *uiAuth) issue() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	t := hex.EncodeToString(b)
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.tokens == nil {
		a.tokens = map[string]time.Time{}
	}
	now := time.Now()
	for k, exp := range a.tokens {
		if now.After(exp) {
			delete(a.tokens, k)
		}
	}
	a.tokens[t] = now.Add(authLifetime)
	return t
}

func (a *uiAuth) valid(t string) bool {
	if t == "" {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	for k, exp := range a.tokens {
		if subtle.ConstantTimeCompare([]byte(k), []byte(t)) == 1 {
			if now.After(exp) {
				delete(a.tokens, k)
				return false
			}
			a.tokens[k] = now.Add(authLifetime) // gleitend verlängern
			return true
		}
	}
	return false
}

func (a *uiAuth) reset() {
	a.mu.Lock()
	a.tokens = map[string]time.Time{}
	a.mu.Unlock()
}

// authOK: Ist für diese Anfrage eine Anmeldung nötig und vorhanden?
func (u *UI) authOK(r *http.Request) bool {
	if u.Store.Current().UI.PassHash == "" {
		return true
	}
	switch r.URL.Path {
	case "/api/auth", "/api/login":
		return true
	}
	return u.auth.valid(r.Header.Get(AuthHeader))
}

// authState: GET /api/auth → {"required":bool,"ok":bool}
func (u *UI) authState(w http.ResponseWriter, r *http.Request) {
	req := u.Store.Current().UI.PassHash != ""
	writeJSON(w, 200, map[string]any{"required": req, "ok": !req || u.auth.valid(r.Header.Get(AuthHeader))})
}

// login: POST /api/login {"password"} → {"token"}; nach 5 Fehlversuchen 30 s Sperre.
func (u *UI) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Password string `json:"password"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&in)
	hash := u.Store.Current().UI.PassHash
	if hash == "" {
		writeJSON(w, 200, map[string]any{"token": ""})
		return
	}
	u.auth.mu.Lock()
	if time.Now().Before(u.auth.lockedTo) {
		wait := int(time.Until(u.auth.lockedTo).Seconds()) + 1
		u.auth.mu.Unlock()
		writeErr(w, http.StatusTooManyRequests, "Zu viele Fehlversuche – bitte "+strconv.Itoa(wait)+" s warten")
		return
	}
	u.auth.mu.Unlock()
	if !CheckPassword(hash, in.Password) {
		u.auth.mu.Lock()
		u.auth.fails++
		if u.auth.fails >= 5 {
			u.auth.fails, u.auth.lockedTo = 0, time.Now().Add(30*time.Second)
		}
		u.auth.mu.Unlock()
		u.Log.Infof("Einstellungen: falsches Passwort")
		writeErr(w, http.StatusUnauthorized, "Passwort falsch")
		return
	}
	u.auth.mu.Lock()
	u.auth.fails = 0
	u.auth.mu.Unlock()
	writeJSON(w, 200, map[string]any{"token": u.auth.issue()})
}

// setUIPass: POST /api/uipass {"current","new"} → Passwort setzen, ändern ("new" ≥ 8 Zeichen)
// oder entfernen ("new" leer). Alle anderen Anmeldungen werden ungültig.
func (u *UI) setUIPass(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&in)
	cur := u.Store.Current().UI.PassHash
	if cur != "" && !CheckPassword(cur, in.Current) {
		writeErr(w, http.StatusForbidden, "Aktuelles Passwort falsch")
		return
	}
	hash := ""
	if in.New != "" {
		if len([]rune(in.New)) < 8 || len(in.New) > 256 {
			writeErr(w, http.StatusBadRequest, "Das Passwort braucht 8 bis 256 Zeichen")
			return
		}
		var err error
		if hash, err = HashPassword(in.New); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	if _, err := u.Store.Update(func(c *config.Config) error { c.UI.PassHash = hash; return nil }); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	u.auth.reset()
	tok := ""
	if hash != "" {
		tok = u.auth.issue()
		u.Log.Infof("Passwortschutz der Einstellungen eingeschaltet/geändert")
	} else {
		u.Log.Infof("Passwortschutz der Einstellungen ausgeschaltet")
	}
	writeJSON(w, 200, map[string]any{"required": hash != "", "token": tok})
}

var errNoAuth = errors.New("Anmeldung erforderlich")
