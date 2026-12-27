# Änderungen

Alle Versionen mit fertiger EXE stehen unter [Releases](../../releases).
Kontakt für Wünsche und Vorschläge: [kumiki-deck@extruma.de](mailto:kumiki-deck@extruma.de)

## 0.8.1 – 2026-12-27

- **Gekoppelter PC hängt nicht mehr:** Ist der Haupt-PC (oder eine seiner Adressen) nicht erreichbar,
  antwortet die Oberfläche sofort mit dem Hinweis, statt sich festzufahren („Die App ist nicht
  erreichbar“, „Version ?“).
- **Weniger Netzwerkverkehr:** Verbindungen zwischen den PCs bleiben offen, statt für jede Anfrage
  (Erreichbarkeits-Prüfung alle 10 s, Oberfläche alle 2 s) neu verschlüsselt aufgebaut zu werden.
  Die Vorschau überträgt das Modell nur noch, wenn es sich geändert hat, und die Oberfläche fragt im
  Hintergrund-Tab nur noch alle 30 s.
- **Live-Abgleich:** Speichert ein PC, übernehmen die anderen geöffneten Oberflächen die Decks innerhalb
  von etwa zwei Sekunden – ohne Neuladen. Hast du dort gerade ungespeicherte Änderungen, kommt
  stattdessen ein Hinweis.
- **Schutz vor Überschreiben:** Speichert ein PC eine veraltete Ansicht der Decks (z. B. weil ein
  anderer PC inzwischen gespeichert hat oder die Seite noch von vor der Kopplung stammt), lehnt der
  Haupt-PC das ab, statt die Tasten zu überschreiben. Die Oberfläche bittet dann um Neuladen.
- Nach dem Koppeln (oder Lösen) lädt die geöffnete Oberfläche sofort die Decks des Haupt-PCs – vorher
  zeigte sie bis zum Neuladen noch die eigenen.
- Automatische Kopplung bereits gekoppelter PCs vergibt den Zugang nicht mehr doppelt.
- Dialoge mit drei Schaltflächen (z. B. „Kumiki hängt schon an einem anderen PC“) ragen nicht mehr
  über den Rand.

## 0.8.0 – 2026-12-27

- **Dieselben Decks auf allen PCs:** Alle Kumikis hängen an einem Haupt-PC. Gekoppelte PCs zeigen und
  bearbeiten dieselben Kumikis, Profile und Tasten – gespeichert wird beim Haupt-PC. Oben wählst du
  per Dropdown den Kumiki, dessen Deck du bearbeitest.
- **Koppeln per PIN:** Der andere PC zeigt einen 6-stelligen PIN, der alle 45 Sekunden wechselt. Am
  Haupt-PC eingeben – der Haupt-PC findet den PC im Heimnetz selbst. Nach drei falschen PINs gibt es
  sofort einen neuen; nach zehn ruht die Kopplung fünf Minuten. Der lange Code bleibt als Notlösung.
- **Rote Tasten:** Zeigt eine Taste auf einen PC, der gerade nicht erreichbar ist, wird sie am Kumiki
  und in der Vorschau rot.
- **Kein Überschreiben mehr:** Hängt ein Kumiki schon an einem anderen PC, bricht die Einrichtung ab und
  schlägt vor, die PCs zu koppeln (auf Wunsch trotzdem hier einrichten).
- „PC“ ist aus der Kopfzeile verschwunden: Den Standard-PC stellst du in den Profil-Einstellungen
  (Stift neben dem Profil) ein, an jeder Taste unter „Ausführen auf“.
- Bereits gekoppelte PCs (0.7.x) bekommen den Zugang zu den Decks automatisch, sobald sie 0.8.0 haben.

## 0.7.3 – 2026-12-27

- **Standard-PC je Profil:** Oben neben dem Profil lässt sich wählen, auf welchem PC die Tasten dieses
  Profils laufen (z. B. ein Profil „Laptop“ und eines „PC“, umschaltbar per Taste „Profil wechseln“).
  Tasten mit „Ausführen auf: Standard des Profils“ folgen dieser Wahl; Seiten- und Profilwechsel,
  Pausen, Timer und Home Assistant laufen immer hier.
- **Mehrere PCs gleichzeitig:** An jeder Aktion „Ausführen auf → Mehreren PCs gleichzeitig …“ – z. B.
  dasselbe Programm auf Laptop und PC starten. Die Aktion läuft auf allen gewählten PCs parallel.
- **Jede Taste einzeln:** Weiterhin lässt sich pro Aktion ein fester PC wählen, z. B. linke Taste
  Laptop, rechte Taste PC – unabhängig vom Standard des Profils. Neu ist die Auswahl „Diesem PC“,
  die auch dann hier ausführt, wenn das Profil einen anderen Standard-PC hat.
- Ein PC lässt sich erst entfernen, wenn ihn kein Profil mehr als Standard nutzt.

## 0.7.2 – 2026-12-27

- **Fehlerbericht noch strenger:** Neben Passwörtern, Tokens und Schlüsseln fehlen jetzt auch Inhalte,
  in denen Zugangsdaten stecken können – Kopfzeilen und Inhalt von HTTP-Aktionen, Daten von
  HA-Diensten, getippter Text („Text eingeben“), Befehle, Zugangsdaten und Parameter in Adressen sowie
  die Tokens der gekoppelten PCs. Zum Schluss wird der ganze Bericht noch einmal nach allen bekannten
  Geheimnissen und typischen Mustern (z. B. `Bearer …`, `token=…`, `password=…`) durchsucht und maskiert.

## 0.7.1 – 2026-12-27

- **Hilfe-Center** (Fragezeichen oben neben den Einstellungen): Fragen & Antworten mit Suche und ein
  Formular für Wünsche, Fehler und Fragen, das eine fertige E-Mail an kumiki-deck@extruma.de vorbereitet
  (mit Version und Status, auf Wunsch mit Fehlerbericht zum Anhängen).
- **Willkommen beim ersten Start:** Beispiel-Tasten laden oder mit leerer Seite starten, Tour ja/nein.
- **Tour:** zeigt Schritt für Schritt das Koppeln und legt eine Spotify-Taste (Titel beim Abspielen,
  sonst Symbol; Tippen öffnet Spotify oder schaltet Play/Pause) und eine Play/Pause-Taste an. Jederzeit
  über das Hilfe-Center startbar.
- **Alles zurücksetzen** (*Export, Import & Sicherung*): setzt die App auf den ersten Start zurück und
  entfernt Kumiki Deck auf Wunsch auch vom Kumiki (Widget, Freigaben, Sender). Vorher wird gesichert.

## 0.7.0 – 2026-12-27

- **Mehrere PCs mit einem Kumiki:** Tasten können Aktionen auf einem zweiten PC ausführen (z. B. Laptop
  neben dem Rechner). Auf dem zweiten PC *Einstellungen → Mehrere PCs → „Dieser PC darf gesteuert
  werden“* einschalten, den Code auf dem Haupt-PC einfügen, an der Taste „Ausführen auf“ wählen.
  Verbindung verschlüsselt mit festgenageltem Zertifikat und eigenem Token.
- **Firewall-Freigabe nachträglich:** Hat man beim ersten Start die Windows-Abfrage abgelehnt, zeigt die
  App einen Hinweis mit „Jetzt zulassen“; außerdem unter *Kumiki koppeln → Windows-Firewall*.
- **Updates ersetzen die alte Datei:** Die neue Fassung liegt danach als `kumikideck.exe` im selben Ordner;
  ältere `kumikideck-<Version>.exe` dort werden beim Start gelöscht, der Autostart zeigt auf die neue Datei.

## 0.6.12 – 2026-12-27

- **Schutz für Befehle ohne Fenster** („Befehl ausführen“ mit „Fenster verbergen“):
  - derselbe Befehl startet nicht doppelt, solange er noch läuft,
  - er wird nach einer Höchstlaufzeit samt Unterprozessen beendet (Standard 5 Minuten, an der Taste
    einstellbar bis 24 Stunden) – mit Eintrag im Protokoll,
  - beim Beenden der App werden laufende Befehle mit beendet,
  - oben erscheint „Hintergrund: 1 Befehl läuft“; unter *Protokoll & Fehlerbericht* lässt er sich
    mit einem Klick beenden.

## 0.6.11 – 2026-12-27

- **„Befehl ausführen“: neuer Schalter „Fenster offen lassen“** – startet den Befehl mit `cmd /K`, das
  Fenster bleibt danach offen (z. B. für einen lokalen Server oder um Ausgaben und Fehler zu lesen).

## 0.6.10 – 2026-12-27

- **Symbol je Zustand:** Unter *Zustand „an“* lässt sich das Symbol eigens anzeigen oder ausblenden
  („Wie normal“, „Anzeigen“, „Ausblenden“). Beispiel Spotify: normal Symbol + „Spotify“, beim
  Abspielen nur der laufende Titel.
- Spotify-Taste: getrennte Schalter „Symbol anzeigen, wenn nichts läuft“ und „… während ein Lied läuft“.
- **Neue Aktion „Spotify öffnen oder Play/Pause“:** startet Spotify, wenn es nicht offen ist, sonst
  Play/Pause.

## 0.6.9 – 2026-12-27

- **Neue Aktion „Ordner öffnen“:** Pfad eintragen oder mit „Ordner wählen …“ den Windows-Dialog
  nutzen. Die Taste bekommt automatisch das Ordner-Symbol und den Ordnernamen als Label.

## 0.6.8 – 2026-12-27

- **„App auswählen …“ übernimmt Name und Symbol** der gewählten App – auch bei Microsoft-Store-Apps
  wie Spotify. Ein eigenes Bild oder ein selbst geändertes Label bleibt erhalten.
- Programmsymbole werden jetzt über die Windows-Shell gelesen; dadurch bekommen auch Store-Apps beim
  Drag & Drop ihr Symbol.

## 0.6.7 – 2026-12-27

- **Fehler „Zeitlimit erreicht in on_http“ behoben** (Widget 0.3.9): Seit Firmware 0.25 bricht der Kumiki
  Callbacks nach 50 ms ab. Das Widget las das Modell bisher zweimal im selben Callback; jetzt wird es
  einmal und erst im nächsten Takt gelesen. Nach dem Update *Einstellungen → Updates → Widget aktualisieren*.
- **Programme per Drag & Drop:** Eine Verknüpfung (z. B. vom Desktop), eine Internetverknüpfung (.url,
  z. B. Steam-Spiele) oder eine installierte .exe auf ein leeres Feld oder eine Taste ziehen – die Taste
  startet dann das Programm, bekommt den Namen und das Programmsymbol.

## 0.6.6 – 2026-12-07

- **Mehrere Kumikis an einem PC:** unter *Kumiki koppeln* weitere Kumikis hinzufügen (z. B. Streaming
  und Büro), je mit eigenem Profil, eigenem Sender und eigenem Status; Einrichtung per Klick.
- **Automatische Sicherung** der Konfiguration vor jedem Update, Import, jeder Einrichtung und
  Wiederherstellung (die letzten 10); Liste mit „Zurückholen“ und „Jetzt sichern“.
- **Fehlerbericht per Klick:** Textdatei mit Version, Status, Protokoll und Konfiguration ohne
  Geheimnisse, zum Mailen an kumiki-deck@extruma.de.
- **winget:** jedes Release enthält die Manifeste; neue Versionen können automatisch bei winget
  eingereicht werden (siehe docs/WINGET.md). Bei winget-Installationen zeigt die App einen Hinweis.
- Das Logo oben in den Einstellungen ist jetzt das App-Symbol.

## 0.6.5 – 2026-12-07

- Das Eingabefeld „2. Zeile“ entfällt – Zeilen schreibt man direkt ins Label mit `{br}`. Bestehende
  Einträge werden beim Start automatisch ins Label übernommen (`Label{br}2. Zeile`).
- Spotify „Zwei Zeilen“ nutzt jetzt `{artist}{br}{title}`.

## 0.6.4 – 2026-12-07

- **Mehrere Zeilen mit `{br}`:** bis zu 4 Zeilen pro Taste, z. B. `CPU {cpu}{br}RAM {ram}{br}GPU {gpu}` –
  jetzt auch **mit Symbol** (Symbol oben, Zeilen darunter). Das Feld „2. Zeile“ hängt eine weitere Zeile an.
- Jede Zeile wird einzeln eingepasst; zu lange Zeilen laufen als Laufschrift (wenn eingestellt).
- Widget 0.3.8 (schlanker umgebaut) – nach dem Update *Einstellungen → Updates → Widget aktualisieren*.

## 0.6.3 – 2026-12-07

- **Zeilenumbruch `{br}`** in jedem Label: `Szene{br}Gaming` zeigt „Szene“ oben und „Gaming“ darunter.
  Zwei Zeilen gibt es auf dem Kumiki nur ohne Symbol; mit Symbol werden beide Teile als „Szene | Gaming“
  in einer Zeile gezeigt (Hinweis im Editor).

## 0.6.2 – 2026-12-07

- **Einfügen verbessert:** Ist eine Taste ausgewählt – z. B. eine gerade per Klick auf ein leeres Feld
  angelegte –, landet der kopierte Inhalt in dieser Taste (Position bleibt, Größe wird übernommen, wenn
  Platz ist). Ohne Auswahl kommt die Taste ins erste freie Feld; passt sie nicht in voller Größe, als 1×1.
  Ersetzen einer belegten Taste lässt sich mit Strg+Z rückgängig machen.

## 0.6.1 – 2026-12-07

- Aktion „Lautstärke“: Das Feld „Programm“ schlägt laufende Programme vor – zuerst die, die gerade Ton
  abspielen (wie im Windows-Lautstärkemixer), als Auswahl-Chips und in der Eingabeliste. „Neu laden“
  aktualisiert die Liste.
- Aktion „Fenster nach vorne holen“: Vorschläge aus den geöffneten Programmen.

## 0.6.0 – 2026-12-07

- **Systemwerte auf Tasten:** `{cpu}`, `{ram}`, `{gpu}` (Auslastung in %).
- **Home-Assistant-Werte:** `{ha:<entity_id>}` zeigt den Zustand mit Einheit, z. B. „21.5 °C“.
- **OBS:** neue Aktionen Replay speichern/umschalten, virtuelle Kamera, Studio-Modus, Eingang im Mixer
  stumm (mit Auswahlliste); Platzhalter `{uptime}` für die Stream-Laufzeit.
- **Lautstärke:** Aktion „Lautstärke“ für die Gesamtlautstärke oder ein einzelnes Programm (lauter, leiser,
  setzen, stumm); Platzhalter `{volume}` und `{volume:Programm.exe}`.
- **Timer und Stoppuhr:** Aktion „Timer“ (Dauer in Sekunden, 0 = Stoppuhr, optional mit Namen),
  Platzhalter `{timer}`, Statusquelle „Timer läuft“, Meldung am Kumiki bei Ablauf.
- **Fenster nach vorne holen:** Aktion bringt ein laufendes Programm in den Vordergrund (startet es, wenn ein
  Pfad angegeben ist und es nicht läuft).
- Liste aller Platzhalter direkt unter dem Label-Feld; Vorschau zeigt die echten Werte.
- Werte, die sich ständig ändern, laden die Tasten am Kumiki höchstens alle 10 s neu.

## 0.5.9 – 2026-12-07

- README: Abschnitt „Kumiki und Lizenz“ (Kumiki Deck als Erweiterung für Kevin Chromiks Projekt Kumiki auf Grundlage der Kumiki-Projektlizenz).
- Das Konzept der Tischhalterung liegt nicht mehr im öffentlichen Repository.

- **Neue Lizenz: MIT mit „Commons Clause“.** Kostenlos nutzbar – auch in Unternehmen –, anpassbar und
  kostenlos weitergebbar, aber **nicht verkaufbar** (auch nicht leicht verändert oder als bezahlter Dienst).
  Erklärung in der README unter „Lizenz“. Die Releases 0.5.2 bis 0.5.8 (noch reine MIT-Lizenz) wurden
  zurückgezogen.
- Versionsangabe in den Dateieigenschaften der EXE korrigiert.

## 0.5.8 – 2026-12-07

- **Laufschrift:** Passt ein Text nicht in die Taste, läuft er in großer Schrift durch – Tempo pro
  Taste einstellbar (*Aussehen → Laufschrift*, 0 = aus). Labels dürfen dafür bis 40 Zeichen lang sein.
- **Symbol ausblenden:** *Aussehen → Symbol anzeigen*. Ohne Symbol gibt es eine **2. Zeile**
  (z. B. oben Künstler, unten Titel).
- **Spotify-Taste:** Anzeige „Eine Zeile“ oder „Zwei Zeilen“, Schalter „Künstler anzeigen“ und
  „Musiksymbol anzeigen“. Standard ist jetzt `{artist} | {title}` mit Laufschrift (40 px/s).
- **Vorschau „Gerät“ zeichnet wie der Kumiki:** gleiche Schriftgrößen (Pixelschrift-Raster),
  Symbol neben dem Label bei breiten Tasten, zwei Zeilen, Laufschrift.
- Widget 0.3.7 – nach dem Update *Einstellungen → Updates → Widget aktualisieren*.

## 0.5.7 – 2026-12-07

- **Spotify:** Neue Statusquelle „Spotify spielt“. Im Label zeigen `{song}` („Künstler - Titel“),
  `{title}` und `{artist}` den laufenden Titel (aus der Spotify-App für Windows, alle 2 s). Am besten auf
  einer breiten Taste (2×1); Tippen kann Play/Pause sein. Labels mit Platzhaltern dürfen bis 32 Zeichen lang sein.
- Statuszeile am Kumiki und in der Vorschau ohne grünen Punkt und „PC“: Mitte „Profil | Seite“,
  rechts die Uhrzeit, links nur bei Bedarf LIVE/REC (Widget 0.3.6).
- README mit vollständiger Funktionsliste und neuen Bildern.
- Nach der Aktualisierung einmal *Einstellungen → Updates → Widget aktualisieren* ausführen.

## 0.5.6 – 2026-12-07

- **Updates in der Übersicht:** Neben Kumiki/OBS/Home Assistant zeigt „Updates“ grün, wenn alles aktuell
  ist, und rot „Update verfügbar“ bzw. „2 Updates“, wenn es eine neue App-Version auf GitHub gibt oder
  das Widget auf dem Kumiki älter ist als das in der App. Klick öffnet *Einstellungen → Updates*.
- **App-Update mit einem Klick:** „Jetzt installieren“ lädt die neue EXE aus dem GitHub-Release, prüft
  die SHA-256-Prüfsumme, tauscht die EXE aus und startet die App neu.
- Die App fragt die Widget-Version am Kumiki beim Start, alle 30 Minuten und nach jeder Einrichtung ab.
- Die bisherigen Update-Einstellungen aus „Allgemein“ und „Widget-Update“ sind in *Updates* zusammengefasst.

## 0.5.5 – 2026-12-07

- **Statuszeile am Kumiki wie in der Vorschau** (Widget 0.3.5): links grüner/roter Punkt mit „PC“
  (Verbindung zum PC), in der Mitte „Profil | Seite“ bzw. Meldungen, rechts die Uhrzeit. Bisher stand
  alles linksbündig hintereinander. LIVE/REC erscheinen rot neben „PC“.
- Mikrofon-Anzeige aus der Statuszeile entfernt (App-Vorschau und Gerät).
- Die Schaltflächen „Kopieren / Einfügen / Löschen“ über der Vorschau sind entfernt – dieselben
  Funktionen gibt es unten im Tasten-Editor und per Strg+C / Strg+V / Entf.
- Bei sehr vollen Seiten (über 28 Einträge) fällt die Statuszeile auf eine kompakte, zentrierte
  Zeile zurück, damit alle Tasten Symbol und Label behalten.
- **Größere Symbole:** Das Widget vergrößert Symbole bis 85 % der Tastenkante (vorher 70 %), breite
  Tasten zeigen Symbol und Label nebeneinander. Die Vorschau in der App rechnet jetzt genauso.
- **20 neue Symbole:** Browser, E-Mail, Spiel, Musik, Kopfhörer, Handy, Bildschirm, Video, Foto,
  Kalender, Einstellungen, Person, Herz, Suche, Download, Konsole, Code, Glocke, Einkauf, Cloud.
- Nach der Aktualisierung einmal *Einstellungen → Widget-Update* ausführen.

## 0.5.4 – 2026-12-07

- **YouTube:** Neue Statusquelle „YouTube-Kanal ist live“. Kanal-Link einfügen (youtube.com/@Name),
  die Taste wird rot, sobald der Kanal live ist, und zeigt mit `{viewers}` im Label die Zuschauerzahl.
  Ohne Anmeldung über die öffentliche Kanalseite, optional mit eigenem API-Schlüssel (YouTube Data API v3).
- Tischhalterung als **Konzept** gekennzeichnet (noch nicht gedruckt und getestet).
- Kontaktadresse kumiki-deck@extruma.de in README, SECURITY.md und bei der Halterung.
- Releases werden jetzt automatisch von GitHub Actions gebaut (EXE, Widget, Prüfsummen).

## 0.5.3 – 2026-12-07

- **Twitch:** Neue Statusquelle „Twitch-Kanal ist live“ mit Zuschauerzahl (`{viewers}` im Label).
  Link einfügen genügt; ohne Anmeldung über decapi.me, optional mit eigener Twitch-App (offizielle API).
  Abfrage alle 60 s, die Tasten am Kumiki aktualisieren sich höchstens einmal pro Minute.
- Update-Prüfung schaut jetzt in dieses Repository (Extruma/kumiki-deck).
- README mit Vorschaubildern und Bauanleitung für Windows (PowerShell).

## 0.5.2 – 2026-12-07

Erste Version auf GitHub.

- **Einrichtungsassistent:** IP-Adresse (und ggf. Passwort der Geräteseite) eintragen → die App
  entsperrt den Kumiki, installiert das Widget, koppelt den Sender, trägt Freigaben und Ton ein,
  schaltet das Widget ein und testet die Verbindung. Umschaltbar auf manuelle Einrichtung.
- Name des PCs unter „Lokale Sender“ frei wählbar (Standard: Rechnername).
- Optionaler Passwortschutz der Einstellungsseite (PBKDF2-SHA256, Sperre nach Fehlversuchen).
- Sicherheitsprüfung: Geräte-Token nur noch im Header, keine Weiterleitungen zur Geräteseite,
  Warnung bei Home Assistant über `http://`.
- Tastendrücke direkt per `kumiki.local_post` (Firmware 0.24.1) – das Internet-Relais (ntfy.sh)
  ist standardmäßig aus.
- Hochkant als Standard, Umschalten tauscht Zeilen und Spalten; Statuszeile „Profil | Seite | Uhrzeit“.
- Microsoft-Store-Apps über „App auswählen …“, OBS-Szenen und -Quellen per Dropdown.
- Update-Prüfung, App-Symbol für EXE und Tray, Seitenwechsel und Tipps auf ältere Modelle repariert.
- Widget 0.3.4: Aufbau in kleinen Schritten (kein „Ausführungslimit erreicht“ mehr).

## Vor GitHub (0.1 – 0.4)

Entwicklung ohne öffentliches Repository: erste Tastenseiten (0.1), Relais über ntfy.sh und lokaler
Sender für Live-Zustände (0.2), Widget mit `local_post` für Firmware 0.24 (0.3), Hochkant-Modus und
Seitensprünge (0.4).
