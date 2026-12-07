# Kumiki Deck – Umsetzungsplan (v2, 03.12.2026)

> v2: Nach dem offiziellen Widget-SDK umgestellt (max. 3 lokale Ressourcen, 32 Szenen-Einträge,
> lokale Sender). Tastendrücke laufen über ein HTTPS-Relais, siehe docs/PROTOCOL.md v2.

Ziel: Der Kumiki wird quer in einer Extruma-Halterung zum Touch-Stream-Deck.
Phase 1 (dieses Repo): **Lua-Widget + Companion-App** auf der unveränderten Kumiki-Firmware
(≥ 0.23.1), so wie Kevin es empfohlen hat. Phase 2 (USB-Kanal etc.) ist ein Wunsch an Kevin
und NICHT Teil dieses Repos.

## Bausteine und Zuständigkeit

| Ordner | Inhalt | Verantwortlich |
| --- | --- | --- |
| `docs/` | PROTOCOL.md, CONFIG.md, API.md – verbindliche Schnittstellen | Hauptagent |
| `app/` | Companion-App „Kumiki Deck“ in Go (nur Standardbibliothek) | Kern-Agent |
| `app/internal/platform/` | Betriebssystem-Schicht (Windows zuerst, Stubs für andere) | Plattform-Agent |
| `app/internal/ui/web/` | Einstellungs-Oberfläche (HTML/CSS/JS, ohne Build-Schritt) | UI-Agent |
| `widget/` | Kumiki-Widget `kumiki-deck` (widget.json + main.lua + Packskript) | Widget-Agent |
| `hardware/halterung/` | Halterung v0.3 als parametrisches OpenSCAD + STL | Hauptagent |

Jeder Agent schreibt **nur in seinen Ordner**. Änderungen an `docs/` oder an
`app/internal/platform/platform.go` (Interface) nur durch den Hauptagenten; Wünsche dazu
werden im Abschlussbericht genannt.

## Regeln (gelten für alle)

1. **Lizenz & Kevin:** Kein Kumiki-Firmwarecode, keine Kumiki-Modelle/Grafiken im Repo.
   Das Widget nutzt nur die öffentliche Lua-API. Eigener Code steht unter MIT mit Commons Clause
   (Copyright 2026 Yannik Blees / Extruma). Veröffentlichung später über Kevin.
2. **Keine Fremdabhängigkeiten:** Go nur Standardbibliothek (kein `go get`), Web-UI ohne
   npm/CDN (alles lokal eingebettet), keine Netzwerkzugriffe beim Build.
3. **Muss bauen:** `cd app && go vet ./... && go test ./... && GOOS=windows GOARCH=amd64 go build ./cmd/kumikideck`
   sowie `GOOS=linux` und `GOOS=darwin` (Stubs) müssen fehlerfrei durchlaufen.
4. **Annahmen markieren:** Alles, was nicht durch die Kumiki-Doku belegt ist, bekommt
   `ANNAHME:` im Kommentar und einen Eintrag in `docs/PROTOCOL.md` → „Offene Punkte“.
   Belegt ist nur, was unter https://kumiki.xyz/entwickler/lua/ steht.
5. **Sprache:** Oberfläche, Fehlermeldungen und Doku auf Deutsch, Nutzer wird geduzt.
   Code-Bezeichner und Kommentare englisch oder deutsch, aber einheitlich je Datei.
6. **Sicherheit:** UI-Server nur an `127.0.0.1`, Origin-Prüfung; Geräte-Server nur mit
   Bearer-Token; Tokens/Passwörter nie loggen; Konfig-Datei nur für den Nutzer lesbar.
7. **Robustheit:** Kein Panic im Normalbetrieb, jede Aktion mit Timeout, Fehler landen im
   Log (`%APPDATA%\KumikiDeck\kumikideck.log`, rotiert bei 1 MB) und in der UI.
8. **Grenzen des Widgets:** ZIP ≤ 32 KiB, `widget.json` ≤ 4 KiB, `main.lua` ≤ 12 KiB,
   ZIP ohne Data-Descriptors, ID `extruma.deck`, Szene ≤ 32 Einträge, ≤ 4096 Sprite-Pixel.
9. **Ehrlich testen:** Was hier nicht ausgeführt werden kann (Windows-APIs, Lua auf dem
   Gerät), wird als „nicht getestet“ gekennzeichnet – nie als getestet ausgegeben.

## Architektur Phase 1

```
Kumiki (Widget extruma.deck)                        PC (kumikideck.exe, Tray)
 Tipp ── kumiki.request POST ──▶ ntfy.sh/<topic> ──▶ Relais-Abo ─▶ Aktions-Engine
 local_get("model") ──────────── HTTPS :8765 ──────▶ alle Seiten + 16×16-Symbole
 on_event(external.message) ◀── Lokaler Sender (HMAC, ≤1/s) ── Zustände, „neu laden“
                                                     UI http://127.0.0.1:8766 (Browser, Sitzungstoken)
```

Der PC ist die einzige Quelle der Wahrheit (Seiten, Raster, Zustände). Das Widget ist ein
dünner Client: zeichnet das Modell, meldet Tipp/Wischen, zeigt Antwort sofort an.

## Meilensteine

1. Schnittstellen (docs/) – **fertig vor Start der Agenten**
2. Parallel: Kern, Plattform, UI, Widget, Halterung
3. Integration: Windows-Build, Ende-zu-Ende-Test mit simuliertem Kumiki (curl gegen :8765)
4. Unabhängiges Review (eigener Agent), Fixes, Auslieferung als ZIP + Konzept-Update

## Bekannte Grenzen Phase 1

- Kein Long-Press (die API meldet nur `on_tap`). Am Gerät: Farbe, Label und 16×16-Symbole
  (eingebaute Glyphen oder eigene Bilder, ≤ 15 Farben). Eigene Schriften, Formen, große Bilder: Phase 2.
- Tastendrücke über das Relais (Internet nötig, ntfy.sh ca. 250 Nachrichten/Tag kostenlos).
  Seitenwechsel lokal ohne Verzögerung.
