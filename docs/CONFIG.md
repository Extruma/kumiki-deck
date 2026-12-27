# Konfiguration (config.json)

Speicherort: Windows `%APPDATA%\KumikiDeck\config.json`, sonst `os.UserConfigDir()/KumikiDeck/`.
Daneben: `assets/` (hochgeladene Bilder), `cert.pem`/`key.pem`, `kumikideck.log`.
Schreiben atomar (temp + rename), vorher Backup `config.json.bak`.

```json
{
  "version": 1,
  "device":  { "port": 8765, "token": "…32 Zeichen…" },
  "ui":      { "port": 8766, "openOnStart": true },
  "general": { "autostart": false, "clickSound": true },
  "theme":   { "bg": "1E1E24", "fg": "FFFFFF", "radius": 12, "font": "Segoe UI", "accent": "F57A1F" },
  "integrations": {
    "obs": { "enabled": false, "url": "ws://127.0.0.1:4455", "password": "" },
    "homeassistant": { "enabled": false, "url": "http://homeassistant.local:8123", "token": "" }
  },
  "relay":  { "enabled": true, "server": "https://ntfy.sh", "topic": "kd-…26 Zeichen…", "token": "" },
  "sender": { "sender": "", "topic": "", "secret": "", "device": "" },
  "activeProfile": "standard",
  "profiles": [
    { "id": "standard", "name": "Standard", "match": [],
      "pages": [
        { "id": "p1", "name": "Streaming", "rows": 2, "cols": 4,
          "buttons": [
            { "id": "b1", "row": 0, "col": 0, "rowSpan": 1, "colSpan": 1,
              "style": { "label": "Mikro", "icon": "mic", "bg": "30A46C", "fg": "FFFFFF",
                         "image": "", "shape": "rounded", "radius": 12, "font": "", "fontSize": 14,
                         "bold": false, "border": "", "showLabel": true },
              "on":    { "label": "Stumm", "icon": "mic-off", "bg": "E5484D", "fg": "FFFFFF", "image": "" },
              "status": "mic.muted",
              "mode": "normal",
              "tap":    [ { "type": "mic.toggle" } ],
              "tapAlt": [] }
          ] }
      ] }
  ]
}
```

## Felder

- `pcs`: weitere PCs (höchstens 8), je `{id, name, hosts, port, token, fingerprint, link}` – angelegt
  per 6-stelligem PIN (oder Kopplungscode). `link` (geheim) erlaubt dem PC, die Decks dieses PCs zu
  bearbeiten. In Aktionen wählt `pc` das Ziel: leer = Standard-PC des Profils
  (`profiles[].pc`), `"local"` = dieser PC, sonst die ID eines gekoppelten PCs. `pcs` (Liste, z. B.
  `["local","pc1"]`) führt die Aktion auf mehreren PCs gleichzeitig aus und hat Vorrang vor `pc`.
  Nicht möglich bei `page`, `profile`, `delay`, `timer`, `ha.service` – diese laufen immer hier.
- `profiles[].pc`: Standard-PC des Profils (leer = dieser PC). Gilt für alle Aktionen ohne eigene
  Auswahl. So lässt sich z. B. je PC ein Profil anlegen und per Taste (`profile`) umschalten.
- `remote`: `{enabled, token, main}` – dieser PC nimmt Aktionen eines anderen PCs an. `main`
  (`{name, hosts, port, token, fingerprint, self}`) ist gesetzt, wenn dieser PC mit einem Haupt-PC
  gekoppelt ist: Die Oberfläche zeigt und bearbeitet dann dessen Decks und Kumikis.
- `kumikis`: weitere Kumikis an diesem PC (höchstens 8), je `{id, name, ip, profile, pass, sender}`.
  `profile` leer = gleiches Profil wie der Haupt-Kumiki. Die Geräte werden an der IP-Adresse erkannt.
  Wird nur über die Einstellungen (`/api/kumikis`) geändert, nicht über „Speichern“ der Tasten.
- `profiles[].match`: Liste von Prozessnamen (z. B. `["obs64.exe"]`); ist eines im
  Vordergrund, wird das Profil automatisch aktiv (Windows). Leer = nur manuell.
- `pages[].rows` 1–3, `cols` 1–5. Tasten dürfen sich nicht überlappen und nicht über das
  Raster hinausragen (Validierung im Kern, Fehlermeldung auf Deutsch).
- `style.shape`: `rounded` | `square` | `circle` | `pill`. `image`: Asset-ID (nur Vorschau in
  Phase 1). `font`: Schriftname (installierte PC-Schrift, nur Vorschau in Phase 1).
- `on`: überschreibt Felder von `style`, wenn der Zustand aktiv ist (leere Felder = erben).
  `on.iconMode`: `show` | `hide` | leer (Symbol im Zustand „an“ wie normal).
- `status`: Statusquelle, leer = keine. Werte:
  `mic.muted`, `obs.streaming`, `obs.recording`, `obs.scene:<Szenenname>`,
  `ha.on:<entity_id>` (an, wenn Zustand `on`/`open`/`playing`/`home`), `twitch.live:<kanal>` (an, wenn der Kanal live ist; in `style.label`/`on.label` wird `{viewers}` durch die Zuschauerzahl ersetzt, Abfrage alle 60 s, Zugangsdaten optional unter `integrations.twitch.clientId`/`secret`), `youtube.live:<@handle|UC…>` (an, wenn der YouTube-Kanal live ist; `{viewers}` wie bei Twitch; optional `integrations.youtube.apiKey`), `spotify.playing`, `timer.running[:name]`, `toggle` (interner Umschalter). Platzhalter in Labels: `{viewers}`, `{song}`, `{title}`, `{artist}`, `{cpu}`, `{ram}`, `{gpu}`, `{volume}`, `{volume:<prog.exe>}`, `{ha:<entity_id>}`, `{uptime}`, `{timer[:name]}`. Neue Aktionen: `spotify` (öffnet Spotify, wenn es nicht läuft, sonst Play/Pause), `folder` (`path`, öffnet den Ordner im Explorer), `volume` (`path`, `do` set/up/down/mute, `value` %), `focus` (`path`), `timer` (`value` Sekunden, `do`, `name`), `obs.replay` (`do` toggle/start/stop/save), `obs.vcam`, `obs.studio` (`do` toggle/on/off), `obs.mute` (`source`, `do` toggle/mute/unmute).
- `mode`: `normal` | `toggle` (abwechselnd `tap` und `tapAlt`; Zustand `on` = zuletzt `tap` ausgeführt).
  `confirm` (bool, optional): kritische Aktion, zweiter Tipp binnen 2 s nötig.

## Aktionen (`tap` / `tapAlt` sind Listen = Multi-Aktion, nacheinander)

| `type` | Felder | Wirkung |
| --- | --- | --- |
| `hotkey` | `keys` z. B. `"ctrl+shift+m"`, `"f13"`, `"win+d"` | Tastenkombination |
| `text` | `text` | Text eintippen (Unicode) |
| `launch` | `path`, `args` | Programm/Datei starten |
| `url` | `url` | im Standardbrowser öffnen |
| `media` | `key`: `playpause` `next` `prev` `stop` `volup` `voldown` `mute` | Medientaste |
| `mic.toggle` / `mic.mute` / `mic.unmute` | – | Standard-Mikrofon (Windows) |
| `obs.scene` | `scene` | Szene wechseln |
| `obs.stream` / `obs.record` | `do`: `toggle` `start` `stop` | Stream/Aufnahme |
| `obs.source` | `scene`, `source`, `do`: `toggle` `show` `hide` | Quelle ein/aus |
| `ha.service` | `domain`, `service`, `entity`, `data` (Objekt, optional) | Home-Assistant-Dienst |
| `http` | `method`, `url`, `body`, `headers` (Objekt) | Webhook/HTTP-Anfrage (Timeout 5 s) |
| `run` | `cmd`, `hidden` (bool) | Befehl über die Shell (`cmd /C` bzw. `sh -c`) |
| `page` | `to`: `next` `prev` `home` oder Seiten-ID | Seite wechseln |
| `profile` | `to`: Profil-ID | Profil wechseln |
| `delay` | `ms` (≤ 10000) | Pause in einer Multi-Aktion |

Unbekannte `type` → Fehler in Log/UI, Rest der Liste läuft weiter.

## Version 0.2

- `relay`: Relais für Tastendrücke (PROTOCOL.md §2). `topic` wird beim ersten Start zufällig erzeugt.
  `token` ist geheim (maskiert).
- `sender`: importierte Senderdatei des Kumiki (PROTOCOL.md §4); `secret` ist geheim (maskiert).
- `general.clickSound` und `theme.accent` landen im Modell (`snd`, `ac`).
- Validierung prüft das Seitenbudget (PROTOCOL.md §3) und meldet bei Überschreitung eine Warnung
  (kein Fehler) mit Pfad der Seite.
