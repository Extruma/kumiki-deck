#!/usr/bin/env python3
"""Mock der Kumiki-Deck-UI-API (docs/API.md, inkl. „Änderungen Version 0.2“) zum Testen der Oberfläche.
Nur Standardbibliothek. Aufruf: python3 mock_server.py [port]  (Standard 8766). Beendet sich nicht von selbst.
Sitzung: Umgebungsvariable KD_SESSION (Standard "mock-session-123"; leer = keine Prüfung). Öffnen mit /?s=<Sitzung>.
Testhilfen (ohne Sitzung): GET /__calls, POST /__state (Zustände setzen), POST /__session?v=<neu> (Sitzung wechseln)."""
import json, os, sys, time, uuid, copy, re, mimetypes, hashlib, secrets
from http.server import ThreadingHTTPServer, BaseHTTPRequestHandler

ROOT = os.path.join(os.path.dirname(os.path.abspath(__file__)), "web")
MASK = "••••"
PORT = int(sys.argv[1]) if len(sys.argv) > 1 else 8766
ASSETS = {}
LOG = ["2026-12-03 10:00:01 App gestartet", "2026-12-03 10:00:02 UI auf 127.0.0.1:8766"]
CALLS = []  # aufgezeichnete schreibende Anfragen (für Tests): GET /__calls
SETUP = {"t": 0}
SESSION = [os.environ.get("KD_SESSION", "mock-session-123")]
MOCK = {"device_connected": True, "relay_connected": True, "relay_ago": 37, "sender_ok_ago": None, "sender_err": ""}
CSP = ("default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; object-src 'none'; "
       "base-uri 'none'; form-action 'self'; frame-ancestors 'none'")
def iso(ago):
    return "" if ago is None else time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(time.time() - ago))

def btn(i, r, c, label, icon, bg, tap, **kw):
    b = {"id": i, "row": r, "col": c, "rowSpan": kw.pop("rs", 1), "colSpan": kw.pop("cs", 1),
         "style": {"label": label, "icon": icon, "bg": bg, "fg": "FFFFFF", "image": "", "shape": "rounded",
                   "radius": 12, "font": "", "fontSize": 14, "bold": False, "border": "", "showLabel": True},
         "on": {"label": "", "icon": "", "bg": "", "fg": "", "image": ""}, "status": "", "mode": "normal",
         "tap": tap, "tapAlt": []}
    b.update(kw)
    return b

mic = btn("b1", 0, 0, "Mikro", "mic", "30A46C", [{"type": "mic.toggle"}], status="mic.muted")
mic["on"] = {"label": "Stumm", "icon": "mic-off", "bg": "E5484D", "fg": "FFFFFF", "image": ""}
live = btn("b2", 0, 1, "Live", "live", "5B5BD6", [{"type": "obs.stream", "do": "toggle"}], status="obs.streaming")
live["on"] = {"label": "On Air", "icon": "live", "bg": "E5484D", "fg": "FFFFFF", "image": ""}
CONFIG = {
    "version": 1,
    "device": {"port": 8765, "token": MASK},
    "ui": {"port": PORT, "openOnStart": True},
    "general": {"autostart": False, "clickSound": True},
    "theme": {"bg": "1E1E24", "fg": "FFFFFF", "radius": 12, "font": "Segoe UI", "accent": "F57A1F"},
    "integrations": {
        "obs": {"enabled": True, "url": "ws://127.0.0.1:4455", "password": MASK},
        "homeassistant": {"enabled": True, "url": "http://homeassistant.local:8123", "token": MASK}},
    "relay": {"enabled": True, "server": "https://ntfy.sh", "topic": "kd-" + "".join(secrets.choice("abcdefghijklmnopqrstuvwxyz234567") for _ in range(26)), "token": ""},
    "sender": {"sender": "", "topic": "", "secret": "", "device": ""},
    "activeProfile": "standard",
    "profiles": [
        {"id": "standard", "name": "Standard", "match": [], "pages": [
            {"id": "p1", "name": "Streaming", "rows": 2, "cols": 4, "buttons": [
                mic, live,
                btn("b3", 0, 2, "Aufnahme", "rec", "E5484D", [{"type": "obs.record", "do": "toggle"}], status="obs.recording"),
                btn("b4", 0, 3, "Szene", "scene", "0090FF", [{"type": "obs.scene", "scene": "Spielen"}], status="obs.scene:Spielen"),
                btn("b5", 1, 0, "Licht", "light", "F5A524", [{"type": "ha.service", "domain": "light", "service": "toggle", "entity": "light.schreibtisch"}], status="ha.on:light.schreibtisch"),
                btn("b6", 1, 1, "Musik", "play", "8E4EC6", [{"type": "media", "key": "playpause"}], cs=2),
                btn("b7", 1, 3, "Weiter", "next", "3E63DD", [{"type": "page", "to": "next"}]),
            ]},
            {"id": "p2", "name": "Büro", "rows": 1, "cols": 3, "buttons": [
                btn("b1", 0, 0, "Chat", "chat", "12A594", [{"type": "hotkey", "keys": "ctrl+shift+m"}]),
                btn("b2", 0, 1, "Start", "home", "3E63DD", [{"type": "page", "to": "home"}]),
            ]}]},
        {"id": "obs", "name": "OBS Studio", "match": ["obs64.exe"], "pages": [
            {"id": "p1", "name": "Hauptseite", "rows": 2, "cols": 3, "buttons": []}]}]}

FONTS = ["Arial", "Segoe UI", "Inter", "Open Sans", "Gelasio", "Consolas", "Courier New", "Georgia", "Verdana", "Trebuchet MS"]
ICONS = ["mic","mic-off","rec","live","play","pause","next","prev","vol-up","vol-down","mute","scene","cam","light","home","chat","text","app","link","folder","back","lock","power","timer","star"]
TOKEN = ["klartext-token-0123456789abcdef", ]
def device():
    r, sd = CONFIG["relay"], CONFIG["sender"]
    return {"addresses": ["192.168.1.20", "10.0.0.5"], "port": 8765,
            "fingerprint": "AB:CD:EF:01:23:45:67:89:AB:CD:EF:01:23:45:67:89:AB:CD:EF:01:23:45:67:89:AB:CD:EF:01:23:45:67:89",
            "token": TOKEN[0], "resources": [{"key": "model", "path": "/api/deck/model", "interval": 5}],
            "relay": {"enabled": r["enabled"], "server": r["server"], "topic": r["topic"], "tokenSet": bool(r.get("token"))},
            "sender": {"configured": bool(sd.get("secret")), "device": sd.get("device", ""), "topic": sd.get("topic", "")}}

# ---- Sprites (Beispiele) ----
ART = {
 "mic":  ["................","......####......",".....######.....",".....######.....",".....######.....",".....######.....","..#..######..#..","..#..######..#..","..#...####...#..","...#........#...","....########....",".......##.......",".......##.......",".....######.....","................","................"],
 "live": ["................",".....######.....","...##......##...","..#..######..#..",".#..########..#.",".#.##########.#.",".#.##########.#.",".#.##########.#.",".#..########..#.","..#..######..#..","...##......##...",".....######.....","................","................","................","................"],
 "play": ["................","....##..........","....####........","....######......","....########....","....##########..","....############","....##########..","....########....","....######......","....####........","....##..........","................","................","................","................"],
 "light":["................",".....######.....","....########....","...##########...","...##########...","...##########...","...##########...","....########....",".....######.....",".....######.....","......####......",".....######.....","......####......","................","................","................"],
 "home": ["................",".......##.......","......####......",".....######.....","....########....","...##########...","..############..",".....######.....",".....##..##.....",".....##..##.....",".....##..##.....","................","................","................","................","................"],
}
def sprite_icon(i):
    if i in ART:
        return {"p": ["FFFFFF"], "d": [r.replace(".", "0").replace("#", "1") for r in ART[i]]}
    h = hashlib.sha256(i.encode()).digest(); rows = []
    for y in range(7):
        half = [(h[(y * 4 + x) % 32] >> (x % 8)) & 1 for x in range(4)]
        rows.append(half + half[:3][::-1])
    d = [["0"] * 16 for _ in range(16)]
    for y in range(7):
        for x in range(7):
            if rows[y][x]:
                for dy in (0, 1):
                    for dx in (0, 1): d[1 + y * 2 + dy][1 + x * 2 + dx] = "1"
    return {"p": ["FFFFFF"], "d": ["".join(r) for r in d]}
def sprite_asset(aid):
    h = hashlib.sha256(aid.encode()).digest()
    pal = ["%02X%02X%02X" % (60 + h[i] % 180, 60 + h[i + 1] % 180, 60 + h[i + 2] % 180) for i in (0, 3, 6)]
    d = [["0"] * 16 for _ in range(16)]
    for y in range(8):
        for x in range(8):
            xm = min(x, 7 - x)
            on = ((h[10 + y] >> xm) & 1) or (y in (3, 4) and xm >= 1)
            # Körper 2 Farben, Rand/Auge 3
            if on or (y > 0 and (h[9 + y] >> xm) & 1 and xm < 2):
                c = "1" if (x + y) % 3 else "2"
                if y == 3 and xm in (1, 2): c = "3"
                for dy in (0, 1):
                    for dx in (0, 1): d[y * 2 + dy][x * 2 + dx] = c
    return {"p": pal, "d": ["".join(r) for r in d]}
def sprite_for(q):
    if "icon" in q:
        return (200, sprite_icon(q["icon"][0])) if q["icon"][0] in ICONS else (404, {"error": "Unbekanntes Symbol."})
    if "asset" in q:
        aid = q["asset"][0]
        if aid not in ASSETS: return 404, {"error": "Bild nicht gefunden."}
        if aid.lower().endswith(".svg"): return 415, {"error": "SVG-Bilder sind am Gerät nicht möglich – nur in der Vollansicht."}
        return 200, sprite_asset(aid)
    return 400, {"error": "Parameter icon oder asset fehlt."}

# ---- Modell v2 mit Budget ----
def budget_of(buttons):
    def calc(drop_lab, drop_sym):
        e, px = 1, 0
        for t in buttons:
            sym = t["sym"] and not drop_sym; lab = t["lab"] and not (drop_lab and t["sym"])
            e += 1 + (1 if sym else 0) + (1 if lab else 0); px += 256 if sym else 0
        return e, px
    full = calc(False, False)  # entries/pixels beziehen sich auf die volle Darstellung
    for mode, (dl, ds) in (("voll", (False, False)), ("symbol", (True, False)), ("label", (False, True))):
        e, px = calc(dl, ds)
        if e <= 32 and px <= 4096 or mode == "label": return {"entries": full[0], "pixels": full[1], "mode": mode}
def build_model():
    prof = next(p for p in CONFIG["profiles"] if p["id"] == CONFIG["activeProfile"])
    pages, icons = [], {}
    for pg in prof["pages"]:
        bs, tt = [], []
        for b in sorted(pg["buttons"], key=lambda b: (b["row"], b["col"])):
            st = b["style"]; img = st.get("image", "")
            key = "a:" + img if img and not img.lower().endswith(".svg") else st.get("icon", "")
            if key and key not in icons:
                icons[key] = sprite_asset(img) if key.startswith("a:") else sprite_icon(key)
            lab = (st.get("label") or "")[:12] if st.get("showLabel", True) else ""
            on = 1 if b.get("status") == "ha.on:light.schreibtisch" else 0
            bs.append({"n": b["row"] * pg["cols"] + b["col"] + 1, "x": b["col"], "y": b["row"], "w": b["colSpan"], "h": b["rowSpan"], "l": lab, "i": key,
                       "bg": st["bg"], "fg": st["fg"], "on": on, "ol": b["on"].get("label", ""), "oi": b["on"].get("icon", ""), "obg": b["on"].get("bg", ""), "ofg": b["on"].get("fg", "")})
            tt.append({"sym": bool(key), "lab": bool(lab)})
        pages.append({"n": pg["name"][:16], "r": pg["rows"], "c": pg["cols"], "b": bs, "budget": budget_of(tt)})
    return {"v": 2, "seq": int(time.time() * 1000), "ac": CONFIG["theme"]["accent"], "snd": 1 if CONFIG["general"]["clickSound"] else 0, "pg": 0,
            "st": {"m": 0, "l": 0, "r": 0}, "pages": pages, "icons": icons}

def validate(cfg):
    for pi, p in enumerate(cfg.get("profiles", [])):
        for gi, pg in enumerate(p.get("pages", [])):
            seen = {}
            for bi, b in enumerate(pg.get("buttons", [])):
                path = f"profiles[{pi}].pages[{gi}].buttons[{bi}]"
                if b["row"] + b["rowSpan"] > pg["rows"] or b["col"] + b["colSpan"] > pg["cols"]:
                    return "Die Taste ragt über das Raster hinaus.", path
                for r in range(b["row"], b["row"] + b["rowSpan"]):
                    for c in range(b["col"], b["col"] + b["colSpan"]):
                        if (r, c) in seen:
                            return "Tasten dürfen sich nicht überlappen.", path
                        seen[(r, c)] = 1
                for ai, a in enumerate(b.get("tap", [])):
                    if a.get("type") == "http" and not a.get("url"):
                        return "Die HTTP-Aktion braucht eine Adresse.", f"{path}.tap[{ai}]"
    return None

def merge_secrets(new, old):
    for k in ("obs", "homeassistant"):
        for f in ("password", "token"):
            if new["integrations"].get(k, {}).get(f) == MASK:
                new["integrations"][k][f] = old["integrations"].get(k, {}).get(f, "")
    for sec, f in (("relay", "token"), ("sender", "secret")):
        if new.get(sec, {}).get(f) == MASK: new[sec][f] = old.get(sec, {}).get(f, "")
    return new

def masked():
    c = copy.deepcopy(CONFIG)
    if c["relay"].get("token"): c["relay"]["token"] = MASK
    if c["sender"].get("secret"): c["sender"]["secret"] = MASK
    return c

class H(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"
    def log_message(self, *a): pass
    def send(self, code, obj=None, raw=None, ctype="application/json; charset=utf-8", extra=None):
        body = raw if raw is not None else json.dumps(obj, ensure_ascii=False).encode()
        self.send_response(code)
        self.send_header("Content-Type", ctype); self.send_header("Content-Length", str(len(body)))
        self.send_header("Cache-Control", "no-store"); self.send_header("Content-Security-Policy", CSP)
        for k, v in (extra or {}).items(): self.send_header(k, v)
        self.end_headers(); self.wfile.write(body)
    def body(self):
        n = int(self.headers.get("Content-Length") or 0)
        return self.rfile.read(n) if n else b""
    def session_ok(self):
        p = self.path.split("?")[0]
        if not p.startswith("/api/") or not SESSION[0]: return True
        if self.headers.get("X-Kumiki-Session") == SESSION[0]: return True
        self.send(401, {"error": "Sitzung abgelaufen – bitte über das Tray-Symbol öffnen"}); return False
    def need_hdr(self):
        if self.headers.get("X-Kumiki-UI") != "1":
            self.send(403, {"error": "Header X-Kumiki-UI fehlt."}); return False
        return True
    def do_GET(self):
        p = self.path.split("?")[0]
        if not self.session_ok(): return
        if p == "/api/config": return self.send(200, masked())
        if p == "/api/status":
            sd = CONFIG["sender"]
            return self.send(200, {"device": {"connected": MOCK["device_connected"], "lastSeen": iso(3 if MOCK["device_connected"] else 900), "ip": "192.168.1.77"},
                "warnings": [{"error": "Seite „%s“: Seitenbudget überschritten (Symbol und Label passen nicht zugleich)." % pg["n"], "path": "profiles[0].pages[%d]" % i} for i, pg in enumerate(build_model()["pages"]) if pg["budget"]["mode"] != "voll"],
                "relay": {"enabled": CONFIG["relay"]["enabled"], "connected": MOCK["relay_connected"], "lastMessage": iso(MOCK["relay_ago"])},
                "sender": {"configured": bool(sd["secret"]), "lastOk": iso(MOCK["sender_ok_ago"]) if sd["secret"] else "", "lastError": MOCK["sender_err"] if sd["secret"] else ""},
                "obs": {"enabled": True, "connected": True, "streaming": False, "recording": False, "scene": "Spielen"},
                "ha": {"enabled": True, "ok": False}, "mic": {"muted": False, "supported": True},
                "activeProfile": CONFIG["activeProfile"], "page": {"profile": CONFIG["activeProfile"], "index": 0}, "version": "0.2.0", "os": "windows"})
        if p == "/api/device": return self.send(200, device())
        if p == "/api/setup":
            n = int((time.time() - SETUP["t"]) / 0.8) if SETUP["t"] else -1
            names = ["Kumiki erreichen", "Geräteseite entsperren", "Widget installieren", "Sender koppeln und importieren", "Freigaben und Ton eintragen", "Verbindung testen"]
            steps = [{"name": x, "state": ("ok" if i < n else "run" if i == n else "wait"), "msg": ("mit Passwort entsperrt" if i == 1 and i < n else "")} for i, x in enumerate(names)] if SETUP["t"] else []
            return self.send(200, {"running": 0 <= n < 6, "done": n >= 6, "ok": n >= 6, "steps": steps})
        if p == "/api/model": return self.send(200, build_model())
        if p == "/api/sprite":
            from urllib.parse import parse_qs
            code, obj = sprite_for(parse_qs(self.path.split("?", 1)[1] if "?" in self.path else ""))
            return self.send(code, obj)
        if p == "/api/fonts": return self.send(200, {"fonts": FONTS})
        if p == "/api/icons": return self.send(200, {"icons": ICONS})
        if p == "/api/obs/scenes": return self.send(200, {"scenes": ["Spielen", "Reden", "Pause", "Kamera groß"]})
        if p == "/api/ha/entities": return self.send(200, {"entities": [{"id": "light.schreibtisch", "name": "Schreibtischlampe", "state": "on"}, {"id": "switch.kaffee", "name": "Kaffeemaschine", "state": "off"}]})
        if p == "/api/log": return self.send(200, {"lines": LOG})
        if p == "/api/export":
            return self.send(200, masked(), extra={"Content-Disposition": 'attachment; filename="kumikideck-config.json"'})
        if p == "/__calls": return self.send(200, CALLS)
        if p.startswith("/assets/"):
            a = ASSETS.get(p[8:])
            if a: return self.send(200, raw=a[1], ctype=a[0])
            return self.send(404, {"error": "Bild nicht gefunden."})
        if p == "/": p = "/index.html"
        fp = os.path.normpath(os.path.join(ROOT, p.lstrip("/")))
        if not fp.startswith(ROOT) or not os.path.isfile(fp): return self.send(404, {"error": "nicht gefunden"})
        ct = mimetypes.guess_type(fp)[0] or "application/octet-stream"
        if ct.startswith("text/") or ct.endswith("javascript"): ct += "; charset=utf-8"
        return self.send(200, raw=open(fp, "rb").read(), ctype=ct)
    def do_PUT(self):
        if not self.session_ok() or not self.need_hdr(): return
        global CONFIG
        if self.path == "/api/relay":
            try: d = json.loads(self.body())
            except Exception: return self.send(400, {"error": "Ungültiges JSON."})
            CALLS.append({"m": "PUT", "p": self.path, "body": d})
            if not re.match(r"^https?://[^/\s]+", str(d.get("server", ""))): return self.send(400, {"error": "Der Server muss mit https:// oder http:// beginnen."})
            r = CONFIG["relay"]; r["enabled"] = bool(d.get("enabled")); r["server"] = d["server"].rstrip("/")
            if d.get("token") != MASK: r["token"] = d.get("token", "")
            return self.send(200, device())
        if self.path != "/api/config": return self.send(404, {"error": "nicht gefunden"})
        try: new = json.loads(self.body())
        except Exception: return self.send(400, {"error": "Ungültiges JSON."})
        CALLS.append({"m": "PUT", "p": self.path, "body": new})
        err = validate(new)
        if err: return self.send(400, {"error": err[0], "path": err[1]})
        new["relay"] = dict(new.get("relay") or {}, topic=CONFIG["relay"]["topic"], server=CONFIG["relay"]["server"], enabled=CONFIG["relay"]["enabled"], token=CONFIG["relay"]["token"])  # Relais/Sender ändern nur die eigenen Endpunkte
        new["sender"] = dict(CONFIG["sender"])
        CONFIG = merge_secrets(new, CONFIG)
        for k in ("obs", "homeassistant"):
            for f in ("password", "token"):
                if CONFIG["integrations"][k].get(f): CONFIG["integrations"][k][f] = MASK
        CONFIG["device"]["token"] = MASK
        LOG.append(time.strftime("%Y-%m-%d %H:%M:%S") + " Konfiguration gespeichert")
        return self.send(200, masked())
    def do_DELETE(self):
        if not self.session_ok() or not self.need_hdr(): return
        CALLS.append({"m": "DELETE", "p": self.path})
        if self.path == "/api/sender":
            CONFIG["sender"] = {"sender": "", "topic": "", "secret": "", "device": ""}; MOCK["sender_ok_ago"] = None
            return self.send(200, device()["sender"])
        return self.send(404, {"error": "nicht gefunden"})
    def do_POST(self):
        global CONFIG
        p = self.path.split("?")[0]
        if p == "/api/setup":
            self.body(); SETUP["t"] = time.time()
            return self.send(202, {"running": True, "done": False, "ok": False, "steps": []})
        if p == "/__state":  # Testhilfe
            MOCK.update(json.loads(self.body() or b"{}")); return self.send(200, MOCK)
        if p == "/__session":
            self.body()
            from urllib.parse import parse_qs
            SESSION[0] = parse_qs(self.path.split("?", 1)[1])["v"][0]; return self.send(200, {"ok": True})
        if not self.session_ok() or not self.need_hdr(): return
        p = self.path; raw = self.body()
        if p == "/api/assets":
            m = re.search(rb'filename="([^"]*)"\r\n.*?\r\n\r\n(.*)\r\n--', raw, re.S)
            ext = os.path.splitext(m.group(1).decode())[1] if m else ".png"
            aid = uuid.uuid4().hex[:6] + ext
            ASSETS[aid] = (mimetypes.guess_type("x" + ext)[0] or "image/png", m.group(2) if m else b"")
            CALLS.append({"m": "POST", "p": p, "id": aid})
            return self.send(200, {"id": aid})
        try: data = json.loads(raw or b"{}")
        except Exception: return self.send(400, {"error": "Ungültiges JSON."})
        CALLS.append({"m": "POST", "p": p, "body": data})
        if p == "/api/press": return self.send(200, {"ok": True, "msg": ""})
        if p == "/api/page": return self.send(200, {"ok": True})
        if p == "/api/autostart":
            CONFIG["general"]["autostart"] = bool(data.get("enabled")); return self.send(200, {"enabled": bool(data.get("enabled"))})
        if p == "/api/device/token":
            TOKEN[0] = uuid.uuid4().hex; return self.send(200, device())
        if p == "/api/relay/topic":
            CONFIG["relay"]["topic"] = "kd-" + "".join(secrets.choice("abcdefghijklmnopqrstuvwxyz234567") for _ in range(26)); return self.send(200, device())
        if p == "/api/sender":
            ok = isinstance(data, dict) and re.fullmatch(r"[0-9a-f]{64}", str(data.get("secret", ""))) and re.fullmatch(r"\d{1,3}(\.\d{1,3}){3}", str(data.get("device", ""))) and data.get("sender") and data.get("topic")
            if not ok: return self.send(400, {"error": "Das ist keine gültige Senderdatei (sender, topic, secret mit 64 Hex-Zeichen, device als IPv4)."})
            CONFIG["sender"] = {k: str(data[k]) for k in ("sender", "topic", "secret", "device")}; MOCK["sender_ok_ago"] = None
            return self.send(200, device()["sender"])
        if p == "/api/sender/test":
            if not CONFIG["sender"]["secret"]: return self.send(400, {"error": "Es ist kein Sender eingerichtet."})
            if CONFIG["sender"]["topic"] == "fail": return self.send(200, {"ok": False, "status": 403, "msg": "Der Kumiki lehnt das Ereignis ab – Senderdatei prüfen"})
            MOCK["sender_ok_ago"] = 0; return self.send(200, {"ok": True, "status": 202, "msg": "Zustandsereignis angenommen"})
        if p == "/api/import":
            data.setdefault("relay", CONFIG["relay"]); data.setdefault("sender", CONFIG["sender"])
            CONFIG = merge_secrets(data, CONFIG); return self.send(200, masked())
        return self.send(404, {"error": "nicht gefunden"})

if __name__ == "__main__":
    ThreadingHTTPServer(("127.0.0.1", PORT), H).serve_forever()
