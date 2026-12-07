// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

// Package ui bettet die Einstellungs-Oberfläche (Ordner web/) ein.
package ui

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed web
var files embed.FS

// FS liefert das Dateisystem mit dem Inhalt von web/.
func FS() fs.FS {
	sub, err := fs.Sub(files, "web")
	if err != nil { // kann bei korrektem embed nicht passieren
		return files
	}
	return sub
}

// Handler liefert die statischen Dateien der Oberfläche.
func Handler() http.Handler {
	fsrv := http.FileServer(http.FS(FS()))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		// Alles kommt von hier selbst; Inline-Skripte gibt es nicht.
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; "+
			"style-src 'self' 'unsafe-inline'; img-src 'self' data:; object-src 'none'; "+
			"base-uri 'none'; form-action 'self'; frame-ancestors 'none'")
		w.Header().Set("Cache-Control", "no-cache")
		fsrv.ServeHTTP(w, r)
	})
}
