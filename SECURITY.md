# Sicherheit

Kumiki Deck führt auf dem PC Aktionen aus (Tastenkombinationen, Programme, Befehle). Deshalb ist
jede Verbindung abgesichert, über die eine Aktion ausgelöst oder die Konfiguration geändert werden
kann. Dieses Dokument beschreibt, was geschützt ist, wie, und wo die Grenzen liegen.

## Übersicht der Verbindungen

| Verbindung | Weg | Schutz |
| --- | --- | --- |
| Kumiki → PC: Tastenseiten (`GET /api/deck/model`) | HTTPS, Port 8765 | TLS ≥ 1.2, Zertifikats-Pinning (SHA-256-Fingerabdruck) durch den Kumiki, Bearer-Token |
| Kumiki → PC: Tastendrücke (`POST /api/deck/press`) | HTTPS, Port 8765 | wie oben; höchstens 256 Byte, 5 pro Sekunde (Firmware) |
| PC → anderer PC: Aktionen (`POST /api/remote/run`, nur wenn dort „Dieser PC darf gesteuert werden“ an ist) | HTTPS, Port 8765 | TLS ≥ 1.2, Zertifikats-Pinning per Fingerabdruck aus dem Kopplungscode, eigenes Token (48 Zeichen, erneuerbar); keine Seiten-/Profilwechsel, höchstens 16 KiB |
| PC → Kumiki: Live-Zustände (lokaler Sender) | HTTP, Heimnetz | HMAC-SHA256 mit Einmal-Challenge: fälschungssicher, aber **nicht verschlüsselt** |
| App → Geräteseite des Kumiki (Einrichtung) | HTTP, Heimnetz | Passwort/Sitzung der Kumiki-Seite; **nicht verschlüsselt** (Firmware) |
| Browser → Einstellungsseite der App | HTTP, nur `127.0.0.1:8766` | Sitzungsschlüssel, Host-/Origin-Prüfung, optional Passwort |
| App → OBS | WebSocket, meist `127.0.0.1` | Passwort-Challenge von obs-websocket 5 |
| App → Home Assistant | HTTP(S) | Bearer-Token; die App warnt bei `http://` zu einem anderen Rechner |
| App → Twitch (Live-Status) | HTTPS | ohne Zugangsdaten über decapi.me (nur Kanalname wird übertragen), sonst offizielle Twitch-API mit eigener Client-ID/Secret (Secret wird wie alle Geheimnisse maskiert) |
| App → YouTube (Live-Status) | HTTPS | liest die öffentliche Seite youtube.com/<kanal>/live (nur Kanalname wird übertragen); optional eigener API-Schlüssel (maskiert) |
| App → Update-Prüfung | HTTPS | liest die Versionsangabe des neuesten GitHub-Releases |
| App → Update-Installation (nur auf Klick) | HTTPS | EXE nur von github.com/*.githubusercontent.com (bzw. dem Server der eigenen Update-Quelle), Pflicht-Prüfung der SHA-256-Summe aus dem Release, Größenlimit; danach als `kumikideck.exe` im selben Ordner speichern, Neustart, ältere `kumikideck-<Version>.exe` dort löschen |
| App → Windows-Firewall (nur auf Klick, mit Administrator-Abfrage) | lokal | entfernt nur Sperrregeln für `kumikideck*.exe` und legt die Regel „Kumiki Deck“ an: eingehend TCP auf dem Geräte-Port, nur aus dem lokalen Subnetz |

## PC-App

**Geräte-Server (Port 8765)**
- Eigenes ECDSA-Zertifikat, beim ersten Start erzeugt. Der Kumiki prüft den Fingerabdruck.
- Bearer-Token mit 32 zufälligen Zeichen, zeitkonstanter Vergleich, nur im Header
  (nicht in der URL). Neu erzeugbar in den Einstellungen.
- Nur zwei Pfade, feste Methoden, begrenzte Größen und Zeitlimits gegen langsame Verbindungen.
- Ein Tastendruck führt nur Tasten aus, die in der Konfiguration existieren; veraltete Modelle
  werden auf die Taste von damals abgebildet und sonst abgelehnt.

**Einstellungsseite (Port 8766)**
- Lauscht nur auf `127.0.0.1`, prüft den `Host`-Header (gegen DNS-Rebinding) und bei Änderungen
  `Origin`/`Sec-Fetch-Site` sowie einen eigenen Header (gegen fremde Webseiten / CSRF).
- Jede API-Anfrage braucht den Sitzungsschlüssel, den nur das Tray-Symbol beim Öffnen mitgibt.
- Optional: Passwort (Einstellungen → Allgemein). Gespeichert als PBKDF2-SHA256 mit Salz und
  310.000 Durchläufen; nach 5 Fehlversuchen 30 Sekunden Sperre; Anmeldungen gelten 12 Stunden.
- Hochgeladene Bilder werden mit strenger Content-Security-Policy ausgeliefert (SVG ohne Skripte).

**Gespeicherte Daten**
- Konfiguration unter `%APPDATA%\KumikiDeck`, Dateien nur für den eigenen Benutzer lesbar
  (auf Windows über die Benutzerprofil-Rechte).
- Geheimnisse (Token, Kumiki-Passwort, OBS-Passwort, HA-Token, Senderschlüssel) werden im
  Protokoll maskiert, beim Export entfernt und an die Oberfläche nur als „gespeichert“ gemeldet.
  Das Passwort der Einstellungsseite wird nie gespeichert, nur sein Hash.

**Kumiki-Geräteseite**
- Die App folgt keinen Weiterleitungen und spricht nur private IPv4-Adressen an.
- Das Kumiki-Passwort wird nur gesendet, wenn die Seite gesperrt ist.

## Grenzen

- **Die Geräteseite des Kumiki nutzt HTTP.** Beim Einrichten gehen Kumiki-Passwort, das Token für die
  Freigaben und der Senderschlüssel einmal unverschlüsselt durchs WLAN. Wer im selben WLAN mitliest,
  könnte sie sehen. Deshalb nur im eigenen, vertrauenswürdigen WLAN einrichten. Das liegt an der
  Kumiki-Firmware; bietet sie später HTTPS an, pinnt die App das Zertifikat.
- **Live-Zustände vom PC zum Kumiki** sind signiert, aber lesbar (z. B. „Mikro stumm“, Szenennamen).
- **Wer die Konfiguration ändern kann, kann Befehle ausführen.** Aktionen wie „Befehl ausführen“
  laufen mit den Rechten des angemeldeten Benutzers. Die Einstellungsseite deshalb bei geteilten
  PCs mit Passwort schützen.
- **Andere Programme desselben Benutzers** gelten als vertrauenswürdig (sie könnten ohnehin auf
  dessen Dateien zugreifen).
- Die EXE ist nicht signiert.

## Prüfungen

- Unit-, Ende-zu-Ende- und Race-Detector-Tests (`go test -race ./...`).
- Review mit dem Prüfkatalog „finecomb“ (Schwerpunkt Einstellungsseite, Geräte-Server,
  Kommunikation, Geheimnisse); daraus behoben: Token nicht mehr per URL, keine Weiterleitungen
  zur Geräteseite, Warnung bei Home Assistant über `http://`.
- Keine Fremdabhängigkeiten: nur die Go-Standardbibliothek.

## Sicherheitslücke melden

Bitte nicht öffentlich als Issue, sondern per E-Mail an
[kumiki-deck@extruma.de](mailto:kumiki-deck@extruma.de).
