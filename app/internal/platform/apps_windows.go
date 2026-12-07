// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

//go:build windows

package platform

import (
	"encoding/json"
	"errors"
	"os/exec"
	"sort"
	"strings"
	"syscall"
)

// Apps listet die Startmenü-Einträge über PowerShell Get-StartApps (enthält Store-Apps).
func (w *winPlatform) Apps() ([]App, error) {
	script := `[Console]::OutputEncoding=[Text.Encoding]::UTF8; Get-StartApps | Select-Object Name,AppID | ConvertTo-Json -Compress`
	c := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", script)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	out, err := c.Output()
	if err != nil {
		return nil, errors.New("Apps konnten nicht gelesen werden (PowerShell)")
	}
	out = []byte(strings.TrimSpace(strings.TrimPrefix(string(out), "\ufeff")))
	var raw []struct{ Name, AppID string }
	if len(out) > 0 && out[0] == '{' { // genau ein Eintrag: kein Array
		var one struct{ Name, AppID string }
		if json.Unmarshal(out, &one) == nil {
			raw = append(raw, one)
		}
	} else if err := json.Unmarshal(out, &raw); err != nil {
		return nil, errors.New("Antwort von Get-StartApps nicht lesbar")
	}
	seen := map[string]bool{}
	var apps []App
	for _, r := range raw {
		if r.Name == "" || r.AppID == "" || seen[r.AppID] {
			continue
		}
		seen[r.AppID] = true
		apps = append(apps, App{Name: r.Name, ID: r.AppID, Path: AppPath(r.AppID)})
	}
	sort.Slice(apps, func(i, j int) bool { return strings.ToLower(apps[i].Name) < strings.ToLower(apps[j].Name) })
	return apps, nil
}
