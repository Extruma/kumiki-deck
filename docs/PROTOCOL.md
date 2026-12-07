# Protokoll Kumiki ⇄ PC – Version 2 (03.12.2026, auf Basis des offiziellen Widget-SDK)

Ersetzt Version 1. Grundlage: Kumiki-Widget-SDK (README.md, LOKALE-DIENSTE.md, SENDER.md,
send_event.py). „Belegt“ = steht im SDK. ANNAHME = am Gerät zu prüfen.

## 0. Grenzen der Firmware (belegt)

- Höchstens **3 lokale Ressourcen** pro Widget, Intervall 5–86 400 s, nur feste GET-Pfade;
  `local_action` sendet nur einen POST mit fester Entität, nur aus `on_tap`/`on_button` →
  **für Tastendrücke unbrauchbar** (PC erfährt nicht, welche Taste).
- `kumiki.request`: nur freigegebene **DNS-Hosts über HTTPS Port 443** mit gültigem
  Zertifikat (max. 6 Hosts), Body bis 32 KiB. Geheimnisse nur als Marker `{{secret.<key>}}`
  im **Header**.
- Canvas: **höchstens 32 Einträge** je Szene; Sprites bis 32×32, Palette ≤ 15 Farben,
  **alle Sprite-Pixel einer Szene zusammen ≤ 4096**; Farben `#RRGGBB` oder Rollen
  `accent|background|text|muted`; `rotation=90` → Fläche 480×320; `on_tap(x,y,id)` liefert
  Koordinaten auch ohne `hit`; `on_swipe("left"|"right")`; `kumiki.tone(hz,ms)` mit 60–4000 Hz,
  20–1000 ms.
- Lokale Sender (PC → Widget): HMAC-signierte Ereignisse, `value` ≤ 384 UTF-8-Bytes,
  höchstens 1 Ereignis/s je Sender, Ereignis-ID ≤ 48 Zeichen `[A-Za-z0-9._-]`.

## 1. Kanäle

| Richtung | Weg | Zweck |
| --- | --- | --- |
| Kumiki → PC | `kumiki.request("POST", "https://ntfy.sh/<topic>", body, headers)` (Relais) | Tastendrücke |
| PC → Kumiki | lokale Ressource `model` (`local_get`, HTTPS 8765, Fingerabdruck + Bearer) | alle Seiten, Symbole, Farben |
| PC → Kumiki | Lokaler Sender (HTTP an den Kumiki, HMAC) | Zustände, Rückmeldung, „neu laden“ |

## 2. Relais (Kumiki → PC)

- Widget-Einstellungen (Manifest `settings`): `relay` (Text, Topic aus der PC-App),
  `token` (secret, optional: Zugangstoken für geschützte Topics/eigenen Server), `sound` (bool).
- Host fest im Manifest: `permissions.hosts = ["ntfy.sh"]`. Eigener ntfy-Server = Host im
  Manifest ändern und neu packen (README).
- Anfrage: `POST https://ntfy.sh/<relay>` mit Headern `Cache: no`, `Content-Type: text/plain`
  und – nur wenn `kumiki.get("token")` nicht nil ist – `Authorization: Bearer {{secret.token}}`.
- Body (Text, eine Zeile): `kd2|<seq>|<page>|<cell>|<id>`
  - `seq` = `seq` des Modells, auf dem das Widget gerade zeichnet
  - `page` 0-basiert, `cell` = Zellnummer (zeilenweise ab 1, Ankerzelle bei Spannweite)
  - `id` = fortlaufende Zahl des Widgets seit Start (Duplikate erkennen)
- Das Widget hat **höchstens eine Anfrage gleichzeitig** offen (ANNAHME, wie bei lokalen
  Abrufen belegt): weitere Tipps werden gepuffert (max. 4), danach verworfen.
- PC: abonniert `GET https://ntfy.sh/<topic>/json` (Stream, Zeilen-JSON, `event=="message"`),
  Reconnect mit Backoff und `since=<letzte id>`; ignoriert Nachrichten, die älter als 20 s
  sind (`time`), Duplikate (gleiche `id` innerhalb 60 s) und falsches Format. Passt `seq` nicht
  zum aktuellen Modell → Taste NICHT ausführen, Ereignis „neu laden“ senden.
- Grenzen von ntfy.sh (kostenlos): etwa 250 Nachrichten/Tag und Burst-Limit; Abhilfe:
  ntfy-Abo oder eigener ntfy-Server mit öffentlichem DNS-Namen + gültigem Zertifikat.
  Sicherheit: Das Topic ist das Passwort (≥ 128 Bit zufällig, `kd-` + 26 Zeichen base32).

## 3. Modell (PC → Kumiki, `GET /api/deck/model`)

Ressource im Manifest: `{"key":"model","label":"Tastenseiten vom PC","path":"/api/deck/model","interval":5}`.
Server: HTTPS 8765, selbstsigniert, Bearer-Token (wie bisher). Antwort ≤ 30 KiB, enthält
**alle Seiten des aktiven Profils**, damit Seitenwechsel ohne Netz sofort gehen.

```json
{"v":2,"seq":1796293222583,"ac":"F57A1F","snd":1,"pg":0,
 "st":{"m":0,"l":0,"r":0},
 "pages":[{"n":"Streaming","r":2,"c":4,
   "b":[{"n":1,"x":0,"y":0,"w":1,"h":1,"l":"Mikro","i":"mic","bg":"30A46C","fg":"FFFFFF",
         "on":0,"ol":"Stumm","oi":"mic-off","obg":"E5484D","ofg":"FFFFFF"}]}],
 "icons":{"mic":{"p":["FFFFFF"],"d":["0000000110000000", "… 16 Zeilen à 16 Zeichen"]}}}
```

- `pages[].b[]`: `l` Label ≤ 12 Zeichen, `i` Icon-Schlüssel in `icons` oder leer, `bg`/`fg`
  Hex ohne `#`, `on` Anfangszustand; `ol/oi/obg/ofg` = Darstellung im Zustand „an“ (leer = erbt).
- `icons`: 16×16-Sprites (Zeilen-Strings, `0` transparent, `1`–`F` Palette), Palette ≤ 15
  Hex-Farben ohne `#`. Schlüssel: eingebaute Glyphen (`mic`, …) oder `a:<asset-id>` für eigene
  Bilder des Nutzers (vom PC auf 16×16 skaliert und auf ≤ 15 Farben reduziert).
- `ac` Akzentfarbe (Seitenpunkte), `snd` Klickton an/aus, `pg` Startseite.
- **Budget je Seite** (der PC prüft beim Speichern, das Widget hält es zusätzlich ein):
  1 Eintrag Statuszeile + je Taste Rechteck + Symbol + Label ≤ 32 Einträge und ≤ 4096
  Sprite-Pixel. Reicht es nicht, entfällt zuerst das Label bei Tasten mit Symbol, dann das
  Symbol. Praktisch: bis 10 Tasten vollständig, 11–15 Tasten Symbol **oder** Label.

## 4. Lokaler Sender (PC → Kumiki)

- Der Nutzer legt am Kumiki in den Widget-Einstellungen unter „Lokale Sender“ einen Sender
  (Topic z. B. `deck`) an und lädt die Senderdatei; die PC-App importiert sie
  (`{"sender":24 hex,"topic":…,"secret":64 hex,"device":"<IPv4>"}`).
- Senden laut SENDER.md: `GET http://<device>/api/senders/challenge?sender=…` →
  HMAC-SHA256 (Schlüssel = hex-dekodiertes `secret`) über
  `KUMIKI1\nsender\nchallenge\nid\ntopic\nvalue` → `POST /api/senders/event` mit JSON
  `sender,challenge,id,topic,value,mac` und Header `X-Buddy-Action: 1`. 202 = ok,
  200+duplicate = ok, 429/503 = später mit gleicher ID erneut, 403 = Kopplung prüfen.
- Höchstens 1 Ereignis/s: die App fasst Änderungen zusammen (neuester Stand gewinnt).
- `value` (≤ 384 Bytes, JSON):
  - Zustand: `{"k":"st","q":<seq>,"m":0,"l":0,"r":1,"o":{"0":"01000000","1":"000000"},"f":[0,3,1],"x":"OBS: Szene gewechselt"}`
    – `o`: je Seite ein Bit-String „an“ pro Zelle (Index = Zellnummer − 1); `f`: Rückmeldung
    zur letzten Taste `[seite, zelle, 1=ok|0=fehler]`; `x`: Meldung ≤ 40 Zeichen.
  - Neu laden: `{"k":"rl","q":<neue seq>}` → Widget ruft `local_get("model")` (Firmware
    erzwingt ≥ 5 s Abstand; das Widget plant den Abruf dann nach).
- Ohne Sender funktioniert alles außer Live-Zuständen; das Widget lädt das Modell dann
  zusätzlich alle 60 s.

## 5. Widget-Verhalten

- ID `extruma.deck`, Version 0.2.0, `minFirmware` `0.23.1`, `events: ["external.message"]`,
  `permissions`: `hosts:["ntfy.sh"]`, `speaker:true`, `local:[model]`.
- Zeichnen: `kumiki.canvas({rotation=90, items=…})`, Raster wie bisher (Statuszeile 28 px,
  Seitenpunkte 16 px als Teil der Statuszeile oder unten, Rand 8, Abstand 8). Keine `hit`-Einträge:
  Zelle aus `on_tap(x,y)` berechnen.
- Tipp: Zelle kurz aufhellen (eine Szene neu zeichnen), `kumiki.tone(1800,20)` wenn `snd`,
  Relais-Anfrage stellen. Wischen: Seite lokal wechseln.
- Fehler sichtbar in der Statuszeile: „Relais fehlt“, „PC offline“, „Modell fehlt“.

## Offene Punkte (am Gerät/mit Kevin klären)

1. Darf ein DNS-Host von `kumiki.request` auf eine private IP auflösen (eigener ntfy im LAN)?
2. Eine oder mehrere gleichzeitige `kumiki.request`-Anfragen?
3. Wunsch an Kevin: `local_action` mit Inhalt (z. B. `kumiki.local_post(key, body)`) ohne
   5-s-Grenze – dann entfällt das Relais.
4. `seq` liegt bei ~1,8·10¹² (Unix-ms) – laut SDK Lua 5.4, also unkritisch.
5. Zertifikat bleibt bei IP-Wechsel gleich (Kumiki prüft nur den Fingerabdruck).
6. Schriftmaß am Gerät (Widget rechnet mit ca. 6,5 × 8 px je Größenstufe) und ob „·“ in der
   Gerätefont existiert (Widget nutzt „|“).
7. `st.m=1` wird als „STUMM“ angezeigt; das Gerät gilt 3 min nach dem letzten Abruf/Tastendruck
   als verbunden; eine Seitenwechsel-Aktion vom PC erzeugt neue `seq` + `rl`.
8. Farbige Glyphen haben den Icon-Schlüssel `<name>.<RRGGBB>`; der Export lässt das Relais-Topic weg.

## 2a. Tastendruck per `kumiki.local_post` (ab Firmware 0.24, Widget 0.3.0)

Ersetzt das Relais. Manifest-Ressource `press`: `{"method":"POST","path":"/api/deck/press","max_body":256,"rate":5}`.
Freigabe am Kumiki wie bei `model` (HTTPS-Adresse des PCs, Fingerabdruck, Bearer-Token).

- Widget → PC: `POST /api/deck/press`, Body `kd2|<seq>|<seite>|<zelle>|<id>` (text/plain, ≤ 256 Bytes),
  nur aus `on_tap`. Firmware: höchstens 5/s, keine Wiederholung bei Fehlern.
- PC → Widget (Antwort, ≤ 512 Bytes): derselbe Wert wie beim Sender-Ereignis, also `{"k":"st",…}` mit dem
  Zustand nach der Aktion (die App wartet bis 1,5 s auf das Ergebnis) oder `{"k":"rl","q":seq}` bei veraltetem Modell.
- Das Widget erkennt die Antwort am Feld `k` (Modell: `pages`), Fehler ohne Inhalt ordnet es der Reihenfolge nach zu.
- Geänderte an/aus-Bits bauen nur die betroffenen Tasten neu (sofortige Rückmeldung).
- Ausführungslimit: Seiten werden stückweise gebaut (Plan in Teilen, dann 2 Tasten je Ereignis) und für alle Seiten zwischengespeichert.
