// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// FileName ist der Name der Konfigurationsdatei.
const FileName = "config.json"

// DefaultDir liefert %APPDATA%\KumikiDeck bzw. os.UserConfigDir()/KumikiDeck.
func DefaultDir() (string, error) {
	d, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "KumikiDeck"), nil
}

// Store hält die aktuelle Konfiguration und speichert sie atomar.
// Die von Current gelieferte Konfig darf NICHT verändert werden (geteilt, nur lesen).
type Store struct {
	dir  string
	mu   sync.Mutex // serialisiert Schreiben
	cur  *Config
	cmu  sync.RWMutex
	subs []func(*Config)
}

// LoadResult beschreibt, wie die Konfig geladen wurde.
type LoadResult struct {
	Created   bool   // neu angelegt (erster Start)
	Recovered string // nicht leer: Datei war defekt; Text beschreibt, was passiert ist
	Migrated  bool   // Konfig aus Version 0.1 ergänzt (Relais-Topic erzeugt)
}

// Load lädt dir/config.json. Fehlt sie, wird die Beispielkonfig mit neuem Token
// angelegt. Ist sie defekt, wird config.json.bak versucht, sonst die Beispielkonfig;
// die defekte Datei bleibt als config.json.defekt erhalten.
func Load(dir string) (*Store, LoadResult, error) {
	var res LoadResult
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, res, err
	}
	s := &Store{dir: dir}
	p := filepath.Join(dir, FileName)
	cfg, err := readFile(p)
	switch {
	case err == nil:
		s.cur = cfg
		if changed, merr := cfg.Migrate(); merr != nil {
			return nil, res, merr
		} else if changed {
			res.Migrated = true
			return s, res, s.Save(cfg)
		}
		return s, res, nil
	case errors.Is(err, os.ErrNotExist):
		res.Created = true
	default:
		_ = copyFile(p, p+".defekt")
		if bak, berr := readFile(p + ".bak"); berr == nil {
			if _, merr := bak.Migrate(); merr != nil {
				return nil, res, merr
			}
			s.cur = bak
			res.Recovered = fmt.Sprintf("Konfiguration defekt (%v) – Sicherung config.json.bak geladen", err)
			return s, res, s.Save(bak)
		}
		res.Recovered = fmt.Sprintf("Konfiguration defekt (%v) – Beispielkonfiguration geladen", err)
	}
	def := Default()
	tok, err := NewToken()
	if err != nil {
		return nil, res, err
	}
	def.Device.Token = tok
	if _, err := def.Migrate(); err != nil {
		return nil, res, err
	}
	def.General.Welcome = res.Created // erster Start: Willkommen (Beispiele? Tour?)
	s.cur = def
	return s, res, s.Save(def)
}

// Fresh liefert eine neue Konfiguration wie beim ersten Start (neues Token, Willkommen),
// behält aber die Ports von keep.
func Fresh(keep *Config) (*Config, error) {
	def := Default()
	tok, err := NewToken()
	if err != nil {
		return nil, err
	}
	def.Device.Token = tok
	if _, err := def.Migrate(); err != nil {
		return nil, err
	}
	if keep != nil {
		def.Device.Port, def.UI.Port = keep.Device.Port, keep.UI.Port
	}
	def.General.Welcome = true
	return def, nil
}

// NewMemStore erzeugt einen Store ohne Datei-Laden (Tests). dir darf leer sein → kein Schreiben.
func NewMemStore(dir string, c *Config) *Store { return &Store{dir: dir, cur: c} }

func readFile(p string) (*Config, error) {
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	var c Config
	dec := json.NewDecoder(bytes.NewReader(b))
	if err := dec.Decode(&c); err != nil {
		return nil, fmt.Errorf("JSON-Fehler: %w", err)
	}
	if err := c.Validate(); err != nil {
		return nil, err
	}
	return &c, nil
}

// Dir liefert das Konfigurationsverzeichnis.
func (s *Store) Dir() string { return s.dir }

// Current liefert die aktuelle Konfiguration (nur lesen!).
func (s *Store) Current() *Config {
	s.cmu.RLock()
	defer s.cmu.RUnlock()
	return s.cur
}

// Subscribe registriert einen Callback, der nach jedem erfolgreichen Save läuft.
func (s *Store) Subscribe(f func(*Config)) {
	s.cmu.Lock()
	s.subs = append(s.subs, f)
	s.cmu.Unlock()
}

// Save validiert c, schreibt es atomar (temp + rename, vorher .bak) und macht es aktuell.
// c gehört danach dem Store und darf nicht mehr verändert werden.
func (s *Store) Save(c *Config) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveLocked(c)
}

// saveLocked ist Save ohne Sperre (Aufrufer hält s.mu).
func (s *Store) saveLocked(c *Config) error {
	if err := c.Validate(); err != nil {
		return err
	}
	if s.dir != "" {
		if err := writeAtomic(filepath.Join(s.dir, FileName), c); err != nil {
			return err
		}
	}
	s.cmu.Lock()
	s.cur = c
	subs := append([]func(*Config){}, s.subs...)
	s.cmu.Unlock()
	for _, f := range subs {
		f(c)
	}
	return nil
}

// Update klont die aktuelle Konfig, wendet f an und speichert.
// Klonen, Ändern und Speichern laufen unter s.mu, damit gleichzeitige Updates
// (z. B. Token neu + Autostart) sich nicht gegenseitig überschreiben.
func (s *Store) Update(f func(*Config) error) (*Config, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.Current().Clone()
	if c == nil {
		return nil, errors.New("Konfiguration konnte nicht kopiert werden")
	}
	if err := f(c); err != nil {
		return nil, err
	}
	if err := s.saveLocked(c); err != nil {
		return nil, err
	}
	return c, nil
}

func writeAtomic(p string, c *Config) error {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(p)
	tmp, err := os.CreateTemp(dir, ".config-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			tmp.Close()
			os.Remove(tmpName)
		}
	}()
	if err := tmp.Chmod(0o600); err != nil && !isWindows() {
		return err
	}
	if _, err := tmp.Write(append(b, '\n')); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if _, err := os.Stat(p); err == nil {
		if err := copyFile(p, p+".bak"); err != nil {
			return fmt.Errorf("Backup fehlgeschlagen: %w", err)
		}
	}
	var rerr error
	for i := 0; i < 5; i++ { // Windows: Virenscanner können die Datei kurz sperren
		if rerr = os.Rename(tmpName, p); rerr == nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if rerr != nil {
		return rerr
	}
	ok = true
	return nil
}

func copyFile(src, dst string) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, b, 0o600)
}
