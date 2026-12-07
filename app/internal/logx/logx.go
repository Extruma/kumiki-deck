// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

// Package logx schreibt eine Log-Datei mit Rotation bei 1 MB und hält die letzten
// Zeilen im Speicher für die UI. Geheimnisse dürfen nie übergeben werden; als zweite
// Absicherung werden registrierte Geheimnisse vor dem Schreiben ersetzt.
package logx

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"
)

// MaxSize ist die Dateigröße, ab der rotiert wird (Datei → Datei.1).
const MaxSize = 1 << 20

const ringSize = 200

// Logger ist ein einfacher, nebenläufig sicherer Logger.
type Logger struct {
	mu      sync.Mutex
	path    string
	f       *os.File
	size    int64
	ring    []string
	secrets []string
	echo    io.Writer
	now     func() time.Time
}

// New öffnet (oder erzeugt) die Log-Datei. path == "" → nur Speicher.
func New(path string) (*Logger, error) {
	l := &Logger{path: path, now: time.Now}
	if path == "" {
		return l, nil
	}
	if err := l.open(); err != nil {
		return l, err
	}
	return l, nil
}

// Discard liefert einen Logger ohne Datei (Tests).
func Discard() *Logger { l, _ := New(""); return l }

// SetEcho schreibt zusätzlich auf w (z. B. os.Stderr bei -no-tray).
func (l *Logger) SetEcho(w io.Writer) {
	l.mu.Lock()
	l.echo = w
	l.mu.Unlock()
}

// SetSecrets registriert Zeichenketten, die nie im Log erscheinen dürfen.
func (l *Logger) SetSecrets(s ...string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.secrets = l.secrets[:0]
	for _, x := range s {
		if len(x) >= 4 {
			l.secrets = append(l.secrets, x)
		}
	}
}

func (l *Logger) open() error {
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return err
	}
	l.f, l.size = f, st.Size()
	return nil
}

func (l *Logger) rotate() {
	if l.f != nil {
		l.f.Close()
		l.f = nil
	}
	_ = os.Remove(l.path + ".1")
	_ = os.Rename(l.path, l.path+".1")
	_ = l.open()
}

func (l *Logger) write(level, msg string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, s := range l.secrets {
		msg = strings.ReplaceAll(msg, s, "••••")
	}
	msg = strings.ReplaceAll(msg, "\n", " ")
	line := fmt.Sprintf("%s %s %s", l.now().Format("2006-01-02 15:04:05"), level, msg)
	l.ring = append(l.ring, line)
	if len(l.ring) > ringSize {
		l.ring = append(l.ring[:0:0], l.ring[len(l.ring)-ringSize:]...)
	}
	if l.echo != nil {
		fmt.Fprintln(l.echo, line)
	}
	if l.path == "" {
		return
	}
	if l.f == nil {
		if l.open() != nil {
			return
		}
	}
	if l.size+int64(len(line)+1) > MaxSize {
		l.rotate()
		if l.f == nil {
			return
		}
	}
	n, _ := l.f.WriteString(line + "\n")
	l.size += int64(n)
}

// Infof schreibt eine Info-Zeile.
func (l *Logger) Infof(format string, a ...any) { l.write("INFO ", fmt.Sprintf(format, a...)) }

// Errorf schreibt eine Fehler-Zeile.
func (l *Logger) Errorf(format string, a ...any) { l.write("FEHLER", fmt.Sprintf(format, a...)) }

// Lines liefert die letzten (max. 200) Zeilen.
func (l *Logger) Lines() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]string, len(l.ring))
	copy(out, l.ring)
	return out
}

// Close schließt die Datei.
func (l *Logger) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f != nil {
		err := l.f.Close()
		l.f = nil
		return err
	}
	return nil
}
