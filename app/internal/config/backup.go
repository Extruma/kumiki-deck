// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// MaxBackups ist die Zahl der Sicherungen, die behalten werden (älteste werden gelöscht).
const MaxBackups = 10

// BackupDir ist der Unterordner für Sicherungen der Konfiguration.
const BackupDir = "backups"

var backupName = regexp.MustCompile(`^config-[0-9A-Za-z._-]+\.json$`)

// Backup ist eine Sicherung der Konfiguration.
type Backup struct {
	Name string `json:"name"`
	Time string `json:"time"` // RFC3339
	Size int64  `json:"size"`
}

// Backup speichert die aktuelle Konfigurationsdatei (mit Geheimnissen, nur für den Nutzer
// lesbar) unter backups/config-<zeit>-<anlass>.json und räumt alte Sicherungen auf.
func (s *Store) Backup(reason string) (string, error) {
	if s.dir == "" {
		return "", errors.New("kein Konfigurationsordner")
	}
	dir := filepath.Join(s.dir, BackupDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	reason = strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '-' {
			return r
		}
		return '_'
	}, reason)
	name := fmt.Sprintf("config-%s-%s.json", time.Now().Format("20060102-150405"), reason)
	if err := copyFile(filepath.Join(s.dir, FileName), filepath.Join(dir, name)); err != nil {
		return "", err
	}
	list, _ := s.Backups()
	for i := MaxBackups; i < len(list); i++ {
		_ = os.Remove(filepath.Join(dir, list[i].Name))
	}
	return name, nil
}

// Backups listet die Sicherungen, neueste zuerst.
func (s *Store) Backups() ([]Backup, error) {
	ents, err := os.ReadDir(filepath.Join(s.dir, BackupDir))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []Backup{}, nil
		}
		return nil, err
	}
	out := []Backup{}
	for _, e := range ents {
		if !backupName.MatchString(e.Name()) {
			continue
		}
		if fi, err := e.Info(); err == nil {
			out = append(out, Backup{Name: e.Name(), Time: fi.ModTime().Format(time.RFC3339), Size: fi.Size()})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name > out[j].Name })
	return out, nil
}

// ReadBackup lädt eine Sicherung (nur Namen aus Backups sind erlaubt).
func (s *Store) ReadBackup(name string) (*Config, error) {
	if !backupName.MatchString(name) {
		return nil, errors.New("ungültiger Name der Sicherung")
	}
	return readFile(filepath.Join(s.dir, BackupDir, name))
}
