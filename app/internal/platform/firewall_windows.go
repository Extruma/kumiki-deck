// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

//go:build windows

package platform

import (
	"context"
	"encoding/base64"
	"errors"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
)

const fwRule = "Kumiki Deck"

func psRun(ctx context.Context, script string, env ...string) (string, error) {
	c := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", script)
	c.Env = append(c.Environ(), env...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	out, err := c.Output()
	return strings.TrimSpace(strings.TrimPrefix(string(out), "\ufeff")), err
}

// FirewallState prüft eingehende Regeln: Sperrregeln für eine kumikideck*.exe (entstehen, wenn
// man beim ersten Start „Abbrechen“ wählt) → "blocked"; eigene Regel oder Erlaubnis → "ok".
func (w *winPlatform) FirewallState(exe string, port int) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	script := `$ErrorActionPreference='SilentlyContinue'
$block = $false; $allow = $false
foreach ($f in (Get-NetFirewallApplicationFilter | Where-Object { $_.Program -like '*\kumikideck*.exe' })) {
  foreach ($r in ($f | Get-NetFirewallRule)) {
    if ($r.Direction -ne 'Inbound' -or $r.Enabled -ne 'True') { continue }
    if ($r.Action -eq 'Block') { $block = $true } elseif ($f.Program -eq $env:KD_EXE) { $allow = $true }
  }
}
if (Get-NetFirewallRule -DisplayName '` + fwRule + `' | Where-Object { $_.Enabled -eq 'True' -and $_.Action -eq 'Allow' }) { $allow = $true }
if ($block) { 'blocked' } elseif ($allow) { 'ok' } else { 'unknown' }`
	out, err := psRun(ctx, script, "KD_EXE="+exe, "KD_PORT="+strconv.Itoa(port))
	if err != nil {
		return "unknown", errors.New("Firewall konnte nicht geprüft werden")
	}
	switch out {
	case "blocked", "ok":
		return out, nil
	}
	return "unknown", nil
}

// FixFirewall startet ein PowerShell mit Administratorrechten (Windows fragt nach), das
// Sperrregeln für Kumiki Deck entfernt und den Port im lokalen Netz freigibt.
func (w *winPlatform) FixFirewall(port int) error {
	if port < 1 || port > 65535 {
		return errors.New("ungültiger Port")
	}
	admin := `Get-NetFirewallApplicationFilter | Where-Object { $_.Program -like '*\kumikideck*.exe' } | Get-NetFirewallRule | Where-Object { $_.Direction -eq 'Inbound' -and $_.Action -eq 'Block' } | Remove-NetFirewallRule
Remove-NetFirewallRule -DisplayName '` + fwRule + `' -ErrorAction SilentlyContinue
New-NetFirewallRule -DisplayName '` + fwRule + `' -Description 'Kumiki Deck: Verbindung vom Kumiki im Heimnetz' -Direction Inbound -Action Allow -Protocol TCP -LocalPort ` + strconv.Itoa(port) + ` -RemoteAddress LocalSubnet -Profile Any | Out-Null`
	u := utf16.Encode([]rune(admin))
	b := make([]byte, len(u)*2)
	for i, c := range u {
		b[2*i], b[2*i+1] = byte(c), byte(c>>8)
	}
	enc := base64.StdEncoding.EncodeToString(b)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	out, err := psRun(ctx, `try { $p = Start-Process powershell.exe -Verb RunAs -WindowStyle Hidden -Wait -PassThru -ArgumentList '-NoProfile','-ExecutionPolicy','Bypass','-EncodedCommand','`+enc+`'; [Console]::Out.Write($p.ExitCode) } catch { [Console]::Out.Write('denied') }`)
	if err != nil {
		return errors.New("Freigabe konnte nicht eingerichtet werden")
	}
	if out == "denied" {
		return errors.New("Die Administrator-Abfrage wurde abgelehnt – ohne sie kann die Freigabe nicht eingerichtet werden")
	}
	if out != "0" {
		return errors.New("Freigabe fehlgeschlagen (Code " + out + ")")
	}
	return nil
}
