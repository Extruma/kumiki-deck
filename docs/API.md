# UI-API (Browser ⇄ App), nur 127.0.0.1:8766

Die App liefert unter `/` die Oberfläche aus (`app/internal/ui/web`, per `embed`), unter
`/api/…` JSON. Schreibende Anfragen müssen den Header `X-Kumiki-UI: 1` tragen und von
`http://127.0.0.1:8766` bzw. `http://localhost:8766` kommen (Origin/Host-Prüfung).
Fehler: HTTP 4xx/5xx mit `{"error":"<deutscher Text>"}`.

| Methode | Pfad | Body / Antwort |
| --- | --- | --- |
| GET | `/api/config` | ganze Konfiguration (CONFIG.md), Geheimnisse (`token`, `password`) als `"••••"` maskiert |
| PUT | `/api/config` | ganze Konfiguration; maskierte Werte `"••••"` = unverändert lassen. Antwort: gespeicherte Konfig (maskiert) oder `400` mit Validierungsfehler `{"error":"…","path":"profiles[0].pages[1].buttons[2]"}` |
| GET | `/api/status` | `{"device":{"connected":bool,"lastSeen":"RFC3339","ip":"…"},"obs":{"enabled":bool,"connected":bool,"streaming":bool,"recording":bool,"scene":"…"},"ha":{"enabled":bool,"ok":bool},"mic":{"muted":bool,"supported":bool},"activeProfile":"…","page":{"profile":"…","index":0},"version":"0.1.0","os":"windows"}` |
| GET | `/api/device` | Kopplungsdaten: `{"addresses":["192.168.1.20"],"port":8765,"fingerprint":"AB:CD:…","token":"klartext","resources":[{"key":"t1","kind":"action","path":"/api/deck/press/1"},…]}` (Token hier im Klartext, nur lokal) |
| POST | `/api/device/token` | neues Token erzeugen → wie `/api/device` |
| POST | `/api/press` | `{"profile":"…","page":"p1","button":"b1"}` → führt Taste aus (Test aus der UI) → `{"ok":true,"msg":""}` |
| POST | `/api/page` | `{"profile":"…","page":"p1"}` → setzt aktuelle Geräteseite |
| GET | `/api/model` | aktuelles Seitenmodell wie an das Gerät (PROTOCOL.md §3) – für die Live-Vorschau |
| GET | `/api/fonts` | `{"fonts":["Arial","Segoe UI",…]}` installierte Schriften (Familiennamen) |
| GET | `/api/icons` | `{"icons":["mic","mic-off",…]}` Glyphen-IDs (PROTOCOL.md §4) |
| POST | `/api/assets` | `multipart/form-data` Feld `file` (PNG/JPG/SVG/GIF, ≤ 2 MB) → `{"id":"a1b2c3.png"}` |
| GET | `/assets/<id>` | Bilddatei |
| GET | `/api/obs/scenes` | `{"scenes":["Szene 1",…]}` (leer, wenn OBS aus) |
| GET | `/api/ha/entities` | `{"entities":[{"id":"light.x","name":"…","state":"on"}]}` (leer, wenn HA aus) |
| POST | `/api/autostart` | `{"enabled":bool}` → `{"enabled":bool}` (schreibt auch `general.autostart`) |
| GET | `/api/log` | `{"lines":["…"]}` letzte 200 Zeilen |
| GET | `/api/export` | Konfig als Download (ohne Geheimnisse) |
| POST | `/api/import` | Konfig-JSON (Geheimnisse bleiben erhalten) |

Live-Aktualisierung: Die UI fragt `/api/status` und `/api/model` alle 2 s ab (kein WebSocket).

## Änderungen Version 0.2 (Protokoll v2)

- **Sitzungstoken:** Beim Start erzeugt die App ein zufälliges Sitzungstoken und öffnet
  `http://127.0.0.1:8766/?s=<token>`. Die UI speichert es in `sessionStorage` und sendet es bei
  **allen** `/api/`-Anfragen als Header `X-Kumiki-Session`. Fehlt/falsch → `401`
  `{"error":"Sitzung abgelaufen – bitte über das Tray-Symbol öffnen"}`. (Schutz vor anderen
  lokalen Nutzern.) `/assets/<id>` bleibt ohne Token (nur Bilder).
- `GET /api/device` liefert jetzt `{"addresses":[…],"port":8765,"fingerprint":"…","token":"…",
  "resources":[{"key":"model","path":"/api/deck/model","interval":5}],
  "relay":{"server":"https://ntfy.sh","topic":"kd-…","tokenSet":bool},
  "sender":{"configured":bool,"device":"192.168.x.y","topic":"deck"}}`.
- `POST /api/relay/topic` → neues Relais-Topic; `PUT /api/relay` `{"enabled","server","topic","token"}`
  (Token `"••••"` = unverändert).
- `POST /api/sender` Body = Inhalt der Senderdatei (JSON) → `{"configured":true,…}`;
  `DELETE /api/sender`; `POST /api/sender/test` → sendet ein Zustandsereignis, Antwort
  `{"ok":bool,"status":202,"msg":"…"}`.
- `/api/status` ergänzt `"relay":{"enabled":bool,"connected":bool,"lastMessage":"RFC3339"}`
  und `"sender":{"configured":bool,"lastOk":"RFC3339","lastError":"…"}`.
- `GET /api/sprite?icon=<id>` bzw. `?asset=<id>` → `{"p":["FFFFFF",…],"d":[16 Zeilen]}`:
  genau das 16×16-Symbol, das der Kumiki zeigt (für die Gerätevorschau in der UI).
- `GET /api/model` liefert das Modell v2 (PROTOCOL.md §3) plus je Seite
  `"budget":{"entries":n,"pixels":m,"mode":"voll|symbol|label"}`.
- Entfallen: Ressourcen `t1…t15`, `next`, `prev`, `home` und die Pfade `/api/deck/press/*`,
  `/api/deck/page/*` (Gerät-Server bietet nur noch `/api/deck/model`).
