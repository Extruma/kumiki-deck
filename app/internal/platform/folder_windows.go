// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

//go:build windows

package platform

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

// PickFolder zeigt den Windows-Dialog „Ordner auswählen“ (immer im Vordergrund).
func (w *winPlatform) PickFolder(start string) (string, error) {
	script := `[Console]::OutputEncoding=[Text.Encoding]::UTF8
Add-Type -AssemblyName System.Windows.Forms
$o = New-Object System.Windows.Forms.Form -Property @{TopMost=$true; ShowInTaskbar=$false; WindowState='Minimized'}
$d = New-Object System.Windows.Forms.FolderBrowserDialog
$d.Description = 'Ordner für die Kumiki-Taste wählen'
$d.UseDescriptionForTitle = $true
$d.SelectedPath = $env:KD_START
if ($d.ShowDialog($o) -eq 'OK') { [Console]::Out.Write($d.SelectedPath) }`
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	c := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-STA", "-ExecutionPolicy", "Bypass", "-Command", script)
	c.Env = append(c.Environ(), "KD_START="+start) // Pfad nicht ins Skript einsetzen
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	out, err := c.Output()
	if err != nil {
		return "", errors.New("Ordnerauswahl konnte nicht geöffnet werden")
	}
	return strings.TrimSpace(strings.TrimPrefix(string(out), "\ufeff")), nil
}
