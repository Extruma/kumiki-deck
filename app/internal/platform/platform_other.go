// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

//go:build !windows

package platform

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"sort"
	"strings"
	"sync"
)

type otherPlatform struct {
	quit     chan struct{}
	quitOnce sync.Once
}

func newOtherPlatform() *otherPlatform { return &otherPlatform{quit: make(chan struct{})} }

func (p *otherPlatform) Name() string { return runtime.GOOS }

func (p *otherPlatform) SendHotkey(string) error { return ErrUnsupported }
func (p *otherPlatform) TypeText(string) error   { return ErrUnsupported }
func (p *otherPlatform) MediaKey(string) error   { return ErrUnsupported }

// start runs a command in the background and reaps it.
func start(c *exec.Cmd) error {
	if err := c.Start(); err != nil {
		return fmt.Errorf("Start fehlgeschlagen: %w", err)
	}
	go func() { _ = c.Wait() }()
	return nil
}

// splitArgs splits an argument string on whitespace, honouring "double" and 'single' quotes.
func splitArgs(s string) []string {
	var out []string
	var cur strings.Builder
	var quote rune
	has := false
	for _, r := range s {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '"' || r == '\'':
			quote, has = r, true
		case r == ' ' || r == '\t':
			if has || cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
				has = false
			}
		default:
			cur.WriteRune(r)
		}
	}
	if has || cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

func (p *otherPlatform) Launch(path, args string) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("kein Programm angegeben")
	}
	switch runtime.GOOS {
	case "linux":
		return start(exec.Command(path, splitArgs(args)...))
	case "darwin":
		if strings.HasSuffix(path, ".app") {
			a := []string{"-a", path}
			if as := splitArgs(args); len(as) > 0 {
				a = append(a, "--args")
				a = append(a, as...)
			}
			return start(exec.Command("open", a...))
		}
		return start(exec.Command(path, splitArgs(args)...))
	}
	return ErrUnsupported
}

func (p *otherPlatform) OpenURL(url string) error {
	if strings.TrimSpace(url) == "" {
		return errors.New("keine URL angegeben")
	}
	switch runtime.GOOS {
	case "linux":
		return start(exec.Command("xdg-open", url))
	case "darwin":
		return start(exec.Command("open", url))
	}
	return ErrUnsupported
}

func (p *otherPlatform) RunCommand(cmd string, o RunOpts) error {
	if strings.TrimSpace(cmd) == "" {
		return errors.New("kein Befehl angegeben")
	}
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		return ErrUnsupported
	}
	if o.Hidden {
		return startBackground(cmd, exec.Command("sh", "-c", cmd), o.Limit, func(c *exec.Cmd) { _ = c.Process.Kill() })
	}
	return start(exec.Command("sh", "-c", cmd))
}

func (p *otherPlatform) MicMuted() (bool, error)            { return false, ErrUnsupported }
func (p *otherPlatform) SetMicMuted(bool) error             { return ErrUnsupported }
func (p *otherPlatform) ForegroundProcess() (string, error) { return "", ErrUnsupported }
func (p *otherPlatform) NowPlaying() (string, bool, error)  { return "", false, ErrUnsupported }
func (p *otherPlatform) Autostart() (bool, error)           { return false, ErrUnsupported }
func (p *otherPlatform) SetAutostart(bool, string) error    { return ErrUnsupported }

func (p *otherPlatform) Fonts() ([]string, error) {
	if runtime.GOOS != "linux" {
		return nil, ErrUnsupported
	}
	bin, err := exec.LookPath("fc-list")
	if err != nil {
		return nil, ErrUnsupported
	}
	var out bytes.Buffer
	c := exec.Command(bin, ":", "family")
	c.Stdout = &out
	if err := c.Run(); err != nil {
		return nil, fmt.Errorf("fc-list fehlgeschlagen: %w", err)
	}
	seen := map[string]bool{}
	var fonts []string
	for _, line := range strings.Split(out.String(), "\n") {
		for _, name := range strings.Split(line, ",") { // "Family,Localised Family"
			name = strings.TrimSpace(strings.ReplaceAll(name, `\-`, "-"))
			if name != "" && !seen[name] {
				seen[name] = true
				fonts = append(fonts, name)
			}
		}
	}
	sort.Slice(fonts, func(i, j int) bool {
		a, b := strings.ToLower(fonts[i]), strings.ToLower(fonts[j])
		if a != b {
			return a < b
		}
		return fonts[i] < fonts[j]
	})
	return fonts, nil
}

func (p *otherPlatform) Notify(string, string) {}

func (p *otherPlatform) SingleInstance(string) (bool, error) { return true, nil }

func (p *otherPlatform) RunTray(TrayCallbacks) error {
	<-p.quit
	return nil
}

func (p *otherPlatform) Quit() { p.quitOnce.Do(func() { close(p.quit) }) }

func (p *otherPlatform) SystemStats() (int, int, int, error)      { return 0, 0, -1, ErrUnsupported }
func (p *otherPlatform) Volume(string) (int, error)               { return 0, ErrUnsupported }
func (p *otherPlatform) SetVolume(string, string, int) error      { return ErrUnsupported }
func (p *otherPlatform) FocusWindow(string) (bool, error)         { return false, ErrUnsupported }
func (p *otherPlatform) RunningApps() ([]string, []string, error) { return nil, nil, ErrUnsupported }
