# Kumiki Deck

Macht den [Kumiki](https://kumiki.xyz) zum Touch-Stream-Deck. Der Kumiki zeigt ein frei gestaltbares
Tastenraster, eine kleine App für Windows und macOS führt die Aktionen aus: Hotkeys, Programme und Store-Apps,
Medientasten, Mikro stumm, OBS (Szenen, Quellen, Stream, Aufnahme), Home Assistant, Webhooks,
Textbausteine, Seitenwechsel und Mehrfach-Aktionen.

Alles läuft **lokal im Heimnetz** – ohne Cloud und ohne Konto. Tastendrücke gehen per
`kumiki.local_post` (Kumiki-Firmware ab 0.24) verschlüsselt direkt an den PC.

<p align="center">
  <img src="docs/bilder/geraet-hochkant.png" alt="Kumiki Deck hochkant: Mikro, Kamera, Live, Aufnahme, Spotify mit laufendem Titel, Browser, Chat und eine Twitch-Taste mit Zuschauerzahl" height="380">
  &nbsp;&nbsp;
  <img src="docs/bilder/geraet-quer.png" alt="Dieselbe Seite quer" height="380">
</p>
<p align="center"><sub>Vorschau aus der App: dieselbe Seite hochkant (Standard) und quer (mit Halterung), Tasten im Zustand „an“.</sub></p>

Kumiki Deck ist eine Erweiterung für [**Kumiki**](https://kumiki.xyz), das Projekt von Kevin Chromik –
umgesetzt über die offizielle Widget-Schnittstelle, wie es die Kumiki-Projektlizenz für eigene Widgets
vorsieht (siehe [Kumiki und Lizenz](#kumiki-und-lizenz)).

**Kontakt:** Änderungsvorschläge, Wünsche oder Fehler gerne an
[kumiki-deck@extruma.de](mailto:kumiki-deck@extruma.de).

| Ordner | Inhalt |
| --- | --- |
| `app/` | PC-App `kumikideck` (Go, nur Standardbibliothek, eine EXE ohne Installation) |
| `widget/` | Kumiki-Widget `extruma.deck` (Lua), Packer und Test-Harness |
| `docs/` | Installation, Sicherheit, Protokoll, Konfiguration, UI-API |

## Funktionen

### Tasten und Seiten
- Bis zu **5 × 3 Tasten** pro Seite (hochkant) bzw. 3 × 5 (quer), Tasten über mehrere Felder (z. B. 2 × 1)
- Beliebig viele **Seiten** und **Profile**; am Kumiki zum Blättern wischen
- **Hochkant** (Standard) oder **quer** (z. B. mit Halterung) – Umschalten tauscht Zeilen und Spalten
- Jede Taste mit Farbe, Symbol (45 eingebaute oder eigenes Bild, automatisch 16 × 16), Label und
  eigenem Aussehen im Zustand **„an“** (z. B. Mikro stumm = rot)
- **Profile wechseln automatisch** je nach Programm im Vordergrund (z. B. OBS, Spiel, Teams)
- Statuszeile am Kumiki: Profil | Seite, Uhrzeit, LIVE/REC und Meldungen
- **Laufschrift** für lange Texte (Tempo pro Taste einstellbar), Symbol ausblendbar, bis zu 4 Zeilen per `{br}` im Label
- Bestätigung per zweitem Tipp für wichtige Tasten (z. B. Stream starten)
- Umschalt-Tasten: abwechselnd Aktion und Gegenaktion

### Aktionen
| Bereich | Aktionen |
| --- | --- |
| System | Tastenkombination, Text eintippen, Programm oder **Microsoft-Store-App** starten („App auswählen …“), **Fenster nach vorne holen**, Befehl ausführen |
| Medien | Play/Pause, Weiter, Zurück, Stopp, Lauter, Leiser, Stumm; **Lautstärke gesamt oder pro Programm** (z. B. nur Spotify); Mikrofon stumm/an/umschalten |
| OBS Studio | Szene wechseln, Quelle ein/aus, Stream und Aufnahme, **Replay speichern**, **virtuelle Kamera**, **Studio-Modus**, **Eingang im Mixer stumm** – Szenen, Quellen und Eingänge per Dropdown |
| Home Assistant | beliebigen Dienst aufrufen (z. B. Licht schalten), Entitäten per Auswahl |
| Web | Webseite öffnen, HTTP-Anfrage (Webhooks) |
| Navigation | Seite oder Profil wechseln, Pause zwischen Aktionen |
| Timer | Countdown oder Stoppuhr starten/stoppen – Restzeit auf der Taste, Meldung am Kumiki bei Ablauf |

Mehrere Aktionen pro Taste laufen nacheinander (Makros). Platzhalter wie `{cpu}` schreibt man einfach ins
Label; Systemwerte aktualisieren sich am Kumiki etwa alle 10 Sekunden.

### Live-Anzeigen auf den Tasten
| Quelle | Zeigt |
| --- | --- |
| Mikrofon | stumm / an |
| OBS | streamt, nimmt auf, Szene aktiv |
| Home Assistant | Entität an/aus (Licht, Schalter, Tür …) |
| **Spotify** | läuft gerade etwas – Standard `{artist} | {title}` als Laufschrift; wahlweise zwei Zeilen, ohne Künstler oder ohne Symbol |
| **Twitch** | Kanal live – mit `{viewers}` die Zuschauerzahl (Link einfügen genügt) |
| **YouTube** | Kanal live – mit `{viewers}` die Zuschauerzahl |
| **PC-Auslastung** | `{cpu}`, `{ram}`, `{gpu}` in Prozent |
| **Lautstärke** | `{volume}` gesamt, `{volume:Spotify.exe}` pro Programm |
| **Home-Assistant-Werte** | `{ha:sensor.temperatur}` → z. B. „21.5 °C“ |
| **OBS** | `{uptime}` – Laufzeit des Streams |
| **Timer** | `{timer}` – Restzeit oder Stoppuhr; Statusquelle „Timer läuft“ |

### App und Einrichtung
- **Einrichtungsassistent:** IP-Adresse des Kumiki eintragen – Widget, Sender, Freigaben und Test laufen
  automatisch (auch bei passwortgeschützter Geräteseite)
- **Updates in der Übersicht:** zeigt neue App-Versionen (GitHub-Releases) und ein veraltetes Widget;
  App-Update mit einem Klick inklusive Prüfsummen-Kontrolle, Widget-Update mit einem Klick
- **Hilfe-Center** mit Fragen & Antworten und fertiger E-Mail für Wünsche und Fehler; **Tour** beim ersten Start
- **Alles zurücksetzen** – auf Wunsch auch auf dem Kumiki, wie beim ersten Start
- **Mehrere PCs, dieselben Decks:** Kopplung per 6-stelligem PIN. Alle Kumikis hängen am Haupt-PC,
  jeder gekoppelte PC zeigt und bearbeitet dieselben Decks, jede Taste kann auf jedem PC etwas
  ausführen. Ist ein Ziel-PC nicht erreichbar, wird die Taste rot.
- **Mehrere Kumikis an einem PC** (bis zu 9), z. B. einer fürs Streaming und einer fürs Büro – jeder
  mit eigenem Profil oder demselben wie der Haupt-Kumiki, unabhängig blätternd
- **Automatische Sicherung** der Konfiguration vor jedem Update, Import und jeder Einrichtung;
  Sicherungen mit einem Klick zurückholen
- **Fehlerbericht per Klick:** Version, Status und Protokoll als Datei (ohne Passwörter und Tokens)
  zum Mailen an kumiki-deck@extruma.de
- **Ordner öffnen:** Pfad angeben oder per Dialog wählen – mit Ordner-Symbol und Ordnername
- **Programme per Drag & Drop:** Verknüpfung oder Programm auf ein Feld ziehen – fertig ist die
  Start-Taste mit Name und Programmsymbol
- Live-Vorschau des Kumiki in der App (Gerät, Vollansicht, Zustand aus/an/live)
- Rückgängig/Wiederholen, Kopieren/Einfügen von Tasten, Export/Import der Konfiguration
- Optionaler **Passwortschutz** der Einstellungsseite, Tray-Symbol, Autostart, Protokoll
- Alles **lokal im Heimnetz**, verschlüsselt (siehe [SECURITY.md](SECURITY.md)), keine Cloud, kein Konto

## So sieht es aus

**Tasten gestalten** – Seiten links, Live-Vorschau in der Mitte (so, wie der Kumiki sie zeichnet),
Einstellungen der gewählten Taste rechts. „Zustand: An“ zeigt, wie die Tasten aussehen, wenn z. B. das
Mikro stumm ist oder OBS streamt. Oben rechts: Verbindungen und **Updates**.

![Hauptansicht der App mit Gerätevorschau](docs/bilder/ui-uebersicht.png)

**Spotify-Taste** – zeigt den laufenden Titel; Tippen = Play/Pause.

![Spotify-Statusquelle im Tasten-Editor](docs/bilder/ui-spotify.png)

**Twitch-Taste** – Link einfügen, fertig: Die Taste wird lila, sobald der Kanal live ist, und zeigt die
Zuschauerzahl.

![Twitch-Statusquelle im Tasten-Editor](docs/bilder/ui-twitch.png)

**Einrichtung** – IP-Adresse des Kumiki eintragen, auf „Einrichten“ klicken.

![Einrichtungsassistent](docs/bilder/ui-einrichtung.png)

**Updates** – App und Widget auf einen Blick, Aktualisieren mit einem Klick.

![Updates](docs/bilder/ui-updates.png)

## Installation

Kurzfassung (ausführlich: [docs/INSTALLATION.md](docs/INSTALLATION.md)):

1. Kumiki auf Firmware **0.24.1 oder neuer** bringen.
2. Die neueste `kumikideck-<version>.exe` unter [Releases](../../releases) herunterladen (Windows 10/11, 64 Bit) und starten. Das Tray-Symbol erscheint, die Einstellungen öffnen sich im Browser.
   Sobald das Paket bei winget aufgenommen ist, geht es auch mit `winget install Extruma.KumikiDeck`
   (Updates: `winget upgrade Extruma.KumikiDeck`, siehe [docs/WINGET.md](docs/WINGET.md)).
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

Das Widget steckt auch in der Companion-App und wird vom Einrichtungsassistenten installiert.

## Selbst bauen

**Unter Windows** (PowerShell, [Go 1.24+](https://go.dev/dl/) installiert):

```powershell
cd app
go test ./...
go build -trimpath -ldflags "-H windowsgui -s -w" -o kumikideck.exe ./cmd/kumikideck
```

**Unter macOS** (macOS 13 oder neuer, Go 1.24+ und Xcode Command Line Tools):

```sh
./app/scripts/build-macos.sh
open "app/dist/Kumiki Deck.app"
```

Der lokale Build erstellt eine ad-hoc-signierte App für die Architektur des Macs. Das
Kumiki-Deck-Symbol in der Menüleiste öffnet die Einstellungen oder beendet die App.
Die Konfiguration liegt unter `~/Library/Application Support/KumikiDeck`. Für Hotkeys,
Texteingabe und Medientasten muss Kumiki Deck unter **Systemeinstellungen → Datenschutz
& Sicherheit → Bedienungshilfen** freigegeben werden. `cmd` bzw. `win` entspricht der
Befehlstaste. Buchstaben und Satzzeichen in Hotkeys beziehen sich auf die physischen
US-Tastenpositionen.

Unter macOS stehen Geräteanbindung, Weboberfläche, Netzwerk-Integrationen, Programmstart,
App-Wechsel, URLs, Shell-Befehle, Hotkeys, Texteingabe und die üblichen Medientasten
zur Verfügung. Mikrofonsteuerung, Lautstärkeaktionen mit Prozentwerten, Systemstatistiken,
Spotify-Titelanzeige, Autostart und automatische App-Installation per Update bleiben Windows vorbehalten.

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
- Noch offen: Linux-Version der App, signierte EXE (ohne Signatur warnt SmartScreen).
- Twitch- und YouTube-Abfrage sind mit nachgebildeten Antworten getestet, noch nicht mit echten Kanälen.
  Die YouTube-Erkennung liest die öffentliche Kanalseite und kann brechen, wenn YouTube sie umbaut.
- Spotify: liest den Fenstertitel der Spotify-App für Windows (Desktop- oder Store-Version); der
  Spotify-Webplayer im Browser wird nicht erkannt.

## Kontakt

Fragen, Änderungsvorschläge und Wünsche: [kumiki-deck@extruma.de](mailto:kumiki-deck@extruma.de)

## Kumiki und Lizenz

- **Kumiki** ist ein Projekt von **Kevin Chromik**: [kumiki.xyz](https://kumiki.xyz) ·
  [Entwickler & Widget-SDK](https://kumiki.xyz/entwickler/) · [Kumiki-Projektlizenz](https://kumiki.xyz/lizenz/).
- **Kumiki Deck ist eine Erweiterung** dafür. Die Kumiki-Projektlizenz erlaubt ausdrücklich, über die
  veröffentlichten Schnittstellen eigene, separat installierbare Widgets zu entwickeln und unter eigener
  Lizenz zu veröffentlichen – auf dieser Grundlage ist Kumiki Deck entstanden.
- Dieses Repository enthält deshalb nur eigene Inhalte: das Widget, die PC-App und die Dokumentation –
  keinen Kumiki-Code, keine Firmware, keine Druckmodelle und keine Grafiken von Kumiki.
- Für Kumiki selbst (Firmware, Software, Druckmodelle, Anleitungen, Design) gilt die Kumiki-Projektlizenz.
  Die folgende Lizenz gilt nur für die Inhalte dieses Repositorys.

## Lizenz

**MIT-Lizenz mit „Commons Clause“** – siehe [LICENSE](LICENSE). © 2026 Yannik Blees / Extruma.

In einfachen Worten (verbindlich ist nur der Text in `LICENSE`):

| | |
| --- | --- |
| ✅ Kostenlos nutzen – privat **und in Unternehmen** | ja |
| ✅ Quellcode ansehen, anpassen, Fehler beheben, Verbesserungen einreichen | ja |
| ✅ Weitergeben (kostenlos), mit diesem Lizenzhinweis | ja |
| ❌ **Verkaufen** – die Software selbst oder eine leicht veränderte Fassung | nein |
| ❌ Ein Produkt oder einen Dienst gegen Geld anbieten, dessen Wert ganz oder im Wesentlichen aus Kumiki Deck kommt (auch als bezahlte Einrichtung, Hosting oder Support) | nein |

Kumiki Deck ist damit „Source available“, aber nicht Open Source im Sinne der OSI.
Für eine kommerzielle Nutzung, die über das Erlaubte hinausgeht, gerne melden:
[kumiki-deck@extruma.de](mailto:kumiki-deck@extruma.de).

Hinweis: Die Versionen 0.5.2 bis 0.5.8 standen kurzzeitig unter der reinen MIT-Lizenz und wurden
zurückgezogen. Ab Version 0.5.9 gilt MIT mit Commons Clause.
