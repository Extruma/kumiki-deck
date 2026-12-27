// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package platform

import (
	"os/exec"
	"testing"
	"time"
)

func TestBackgroundGuard(t *testing.T) {
	kill := func(c *exec.Cmd) { _ = c.Process.Kill() }
	killed := make(chan string, 2)
	OnBackgroundKill = func(cmd string, _ time.Duration) { killed <- cmd }
	defer func() { OnBackgroundKill = nil }()

	// Höchstlaufzeit
	if err := startBackground("a", exec.Command("sleep", "30"), 200*time.Millisecond, kill); err != nil {
		t.Fatal(err)
	}
	if err := startBackground("a", exec.Command("sleep", "30"), time.Second, kill); err != errRunning {
		t.Fatalf("doppelt gestartet: %v", err)
	}
	if len(Background()) != 1 {
		t.Fatal("nicht in der Liste")
	}
	select {
	case c := <-killed:
		if c != "a" {
			t.Fatal(c)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("nicht nach der Höchstlaufzeit beendet")
	}
	time.Sleep(50 * time.Millisecond)
	if len(Background()) != 0 {
		t.Fatal("noch in der Liste")
	}
	// Beenden von Hand
	if err := startBackground("b", exec.Command("sleep", "30"), time.Minute, kill); err != nil {
		t.Fatal(err)
	}
	if !StopBackground("b") || len(Background()) != 0 {
		t.Fatal("StopBackground")
	}
	if StopBackground("b") {
		t.Fatal("zweimal beendet")
	}
	// Befehl, der von selbst endet
	if err := startBackground("c", exec.Command("true"), time.Minute, kill); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	if len(Background()) != 0 {
		t.Fatal("beendeter Befehl noch in der Liste")
	}
}
