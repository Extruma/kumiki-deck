// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package logx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRotateAndSecrets(t *testing.T) {
	p := filepath.Join(t.TempDir(), "k.log")
	l, err := New(p)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	l.SetSecrets("geheimtoken123")
	l.Infof("token=%s", "geheimtoken123")
	if s := strings.Join(l.Lines(), ""); strings.Contains(s, "geheimtoken123") {
		t.Fatal("Geheimnis im Log")
	}
	big := strings.Repeat("x", 1000)
	for i := 0; i < 1200; i++ {
		l.Infof("%s", big)
	}
	st, err := os.Stat(p)
	if err != nil || st.Size() > MaxSize {
		t.Fatalf("keine Rotation: %v %v", err, st)
	}
	if _, err := os.Stat(p + ".1"); err != nil {
		t.Fatal("Rotationsdatei fehlt")
	}
	if n := len(l.Lines()); n != 200 {
		t.Fatalf("Ring %d", n)
	}
	b, _ := os.ReadFile(p + ".1")
	if strings.Contains(string(b), "geheimtoken123") {
		t.Fatal("Geheimnis in Datei")
	}
}
