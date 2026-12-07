# Kumiki Deck

Macht den [Kumiki](https://kumiki.xyz) zum Touch-Stream-Deck. Der Kumiki zeigt ein frei gestaltbares
Tastenraster, eine kleine Windows-App führt die Aktionen aus: Hotkeys, Programme und Store-Apps,
Medientasten, Mikro stumm, OBS (Szenen, Quellen, Stream, Aufnahme), Home Assistant, Webhooks,
Textbausteine, Seitenwechsel und Mehrfach-Aktionen.

Alles läuft **lokal im Heimnetz** – ohne Cloud und ohne Konto. Tastendrücke gehen per
`kumiki.local_post` (Kumiki-Firmware ab 0.24) verschlüsselt direkt an den PC.

<p align="center">
  <img src="docs/bilder/geraet-hochkant.png" alt="Kumiki Deck hochkant: Mikro, Kamera, Live, Pause, Aufnahme, Musik, Chat und eine Twitch-Taste mit Zuschauerzahl" height="380">
  &nbsp;&nbsp;
  <img src="docs/bilder/geraet-quer.png" alt="Dieselbe Seite quer für die Halterung" height="380">
</p>
<p align="center"><sub>Vorschau aus der App: dieselbe Seite hochkant (Standard) und quer (mit Halterung), Tasten im Zustand „an“.</sub></p>

Kumiki ist ein Projekt von Kevin Chromik. Dieses Repository enthält keinen Kumiki-Code und keine
Kumiki-Modelle, sondern nur ein Widget für die offizielle Widget-Schnittstelle, die PC-App und ein
Konzept für eine Halterung von Extruma.

**Kontakt:** Änderungsvorschläge, Wünsche oder Fehler gerne an
[kumiki-deck@extruma.de](mailto:kumiki-deck@extruma.de).

| Ordner | Inhalt |
| --- | --- |
| `app/` | PC-App `kumikideck` (Go, nur Standardbibliothek, eine EXE ohne Installation) |
| `widget/` | Kumiki-Widget `extruma.deck` (Lua), Packer und Test-Harness |
| `hardware/halterung/` | Konzept einer Tischhalterung „Bügel“ (OpenSCAD, parametrisch, **noch nicht gedruckt und getestet**) |
| `docs/` | Installation, Sicherheit, Protokoll, Konfiguration, UI-API |

## Funktionen

- Bis zu 5 × 3 Tasten pro Seite, beliebig viele Seiten und Profile, Wischen zum Blättern
- Hochkant (Standard) oder quer (z. B. für eine Halterung) – Umschalten tauscht Zeilen und Spalten
- Tasten mit Farbe, 16 × 16-Symbol, Label, eigenem „An“-Zustand (z. B. Mikro stumm = rot)
- Profile wechseln automatisch je nach aktivem Programm
- OBS-Szenen und -Quellen per Dropdown, Home-Assistant-Entitäten per Auswahl
- Store-Apps (z. B. Spotify) über „App auswählen …“
- Twitch und YouTube: Taste zeigt, ob ein Kanal live ist, und die Zuschauerzahl (Link einfügen, fertig)
- Einrichtungsassistent: IP eingeben, fertig (Widget, Sender, Freigaben, Test)
- Optionaler Passwortschutz der Einstellungsseite, Update-Prüfung, Tray-Symbol, Autostart

## So sieht es aus

**Tasten gestalten** – Seiten links, Live-Vorschau in der Mitte (genau so, wie der Kumiki sie zeichnet),
Einstellungen der gewählten Taste rechts. „Zustand: An“ zeigt, wie die Tasten aussehen, wenn z. B. das
Mikro stumm ist oder OBS streamt.

![Hauptansicht der App mit Gerätevorschau](docs/bilder/ui-uebersicht.png)

**Twitch-Taste** – Link einfügen, fertig: Die Taste wird lila, sobald der Kanal live ist, und zeigt die
Zuschauerzahl (`{viewers}` im Label).

![Twitch-Statusquelle im Tasten-Editor](docs/bilder/ui-twitch.png)

**Einrichtung** – IP-Adresse des Kumiki eintragen, auf „Einrichten“ klicken. Die App installiert das
Widget, koppelt sich, trägt die Freigaben ein und testet die Verbindung.

![Einrichtungsassistent](docs/bilder/ui-einrichtung.png)

## Installation

Kurzfassung (ausführlich: [docs/INSTALLATION.md](docs/INSTALLATION.md)):

1. Kumiki auf Firmware **0.24.1 oder neuer** bringen.
2. Die neueste `kumikideck-<version>.exe` unter [Releases](../../releases) herunterladen (Windows 10/11, 64 Bit) und starten. Das Tray-Symbol erscheint, die Einstellungen öffnen sich im Browser.
3. **Einstellungen → Kumiki koppeln → Automatisch**: IP-Adresse des Kumiki eintragen (und das
   Passwort der Geräteseite, falls gesetzt) → **Einrichten**.
4. Tasten gestalten, **Speichern** – der Kumiki zeigt die neuen Seiten nach wenigen Sekunden.

## Sicherheit

Was geschützt ist und was nicht, steht in [SECURITY.md](SECURITY.md). Kurz:

- Tastendrücke und Tastenseiten: HTTPS mit Zertifikats-Pinning (Fingerabdruck) und Bearer-Token.
- Einstellungsseite: nur `127.0.0.1`, Sitzungsschlüssel aus dem Tray, Schutz gegen fremde Webseiten,
  optional Passwort.
- Die Geräteseite des Kumiki selbst nutzt HTTP – die Einrichtung deshalb nur im eigenen WLAN.

## Download und Versionen

Jede Version steht unter [**Releases**](../../releases) – mit fertiger `kumikideck-<version>.exe`,
dem Widget `extruma-deck-widget-<version>.zip`, Prüfsummen und der Liste der Änderungen. Die Releases baut GitHub Actions
automatisch aus dem Quellcode (`.github/workflows/release.yml`), sobald auf `main` eine neue
Versionsnummer (`app/cmd/kumikideck/main.go`) ankommt. Alle Änderungen im Überblick: [CHANGELOG.md](CHANGELOG.md).

Das Widget steckt auch in der EXE und wird vom Einrichtungsassistenten installiert.

## Selbst bauen

**Unter Windows** (PowerShell, [Go 1.24+](https://go.dev/dl/) installiert):

```powershell
cd app
go test ./...
go build -trimpath -ldflags "-H windowsgui -s -w" -o kumikideck.exe ./cmd/kumikideck
```

**Von Linux/macOS für Windows** (Cross-Compile):

```sh
cd app
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-H windowsgui -s -w" -o kumikideck.exe ./cmd/kumikideck
```

Das Widget neu packen (nur nach Änderungen an `widget/`): `cd widget && sh pack.sh` – testet
`main.lua` mit `texlua`, verkleinert es mit Python 3 und erzeugt `dist/extruma-deck.zip`; danach nach
`app/internal/widgetup/` kopieren, damit die App es mitbringt. Das App-Symbol und die
Versionsinfo stecken in `app/cmd/kumikideck/rsrc_windows_amd64.syso` (Quelle: `app/assets/icon/`).

## Stand

- Getestet: Go-Kern (Unit-, Ende-zu-Ende- und Race-Tests), Widget im Lua-Testaufbau mit
  nachgebildeter Kumiki-API, Oberfläche im Browser, Einrichtung am echten Kumiki (Firmware 0.24.1).
- Noch offen: macOS/Linux-Version der App, signierte EXE (ohne Signatur warnt SmartScreen).
- Die Tischhalterung ist ein **Konzept**: Sie wurde konstruiert, aber noch nicht gedruckt und am Kumiki
  ausprobiert. Maße und Passungen können noch abweichen.
- Twitch- und YouTube-Abfrage sind mit nachgebildeten Antworten getestet, noch nicht mit echten Kanälen.
  Die YouTube-Erkennung liest die öffentliche Kanalseite und kann brechen, wenn YouTube sie umbaut.

## Kontakt

Fragen, Änderungsvorschläge und Wünsche: [kumiki-deck@extruma.de](mailto:kumiki-deck@extruma.de)

Lizenz: MIT (siehe `LICENSE`). © 2026 Yannik Blees / Extruma.
