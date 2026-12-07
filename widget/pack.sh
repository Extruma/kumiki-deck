#!/bin/sh
# Erzeugt dist/extruma-deck.zip (widget.json, main.lua, README.md; Store, ohne Data-Descriptors).
# Prueft vorher Groessen und Manifestfelder nach den Regeln des SDK (pack.mjs/kumiki.mjs, nur gelesen)
# und fuehrt den Test-Harness aus, wenn texlua vorhanden ist.
# Offizielles Gegenstueck: node pack.mjs kumiki-deck dist/extruma-deck.zip (Dev-Kit)
set -eu
here=$(cd "$(dirname "$0")" && pwd)
cd "$here/kumiki-deck"
# main.lua fuer das Geraet: Einrueckung und reine Kommentarzeilen entfernen (Zeile 1 bleibt)
mkdir -p "$here/build"
python3 -I "$here/tools_minify.py" main.lua "$here/build/main.lua"
chk() { s=$(wc -c < "$1"); [ "$s" -le "$2" ] || { echo "FEHLER: $1 hat $s Bytes (max $2)" >&2; exit 1; }; echo "$1: $s Bytes (max $2)"; }
chk widget.json 4096; chk "$here/build/main.lua" 12288; chk README.md 4096
if command -v texlua >/dev/null 2>&1; then
  KD_MAIN="$here/build/main.lua" texlua "$here/test/harness.lua" | tail -2
  KD_MAIN="$here/build/main.lua" texlua "$here/test/harness.lua" >/dev/null || { echo "FEHLER: Harness fehlgeschlagen" >&2; exit 1; }
else
  echo "Hinweis: texlua fehlt, Harness uebersprungen" >&2
fi
python3 -I - <<'PY'
import json, re, sys
m = json.load(open("widget.json", encoding="utf-8"))
allowed = {"schema","id","name","version","theme","accent","lightAccent","subtitle","display","buttons","entry","permissions","settings","minFirmware","events"}
bad = set(m) - allowed
assert not bad, "unbekannte Felder: %s" % bad
assert m["schema"] == 2 and m["entry"] == "main.lua" and m["display"] == {"source": "script"}
assert re.fullmatch(r"[a-z][a-z0-9.-]{0,39}", m["id"]) and re.fullmatch(r"(0|[1-9]\d{0,2})(\.(0|[1-9]\d{0,2})){2}", m["version"])
assert m.get("theme") in (None, "dark", "system") and ("lightAccent" not in m or m["theme"] == "system")
assert set(m["events"]) <= {"pomodoro.started","pomodoro.finished","pomodoro.changed","timer.finished","device.woke","device.slept","external.message","face.touched","mood.changed"}
p = m["permissions"]
assert set(p) <= {"hosts","microphone","speaker","overlay","notifications","local"} and len(p.get("hosts", [])) <= 6
loc = p.get("local", [])
assert len(loc) <= 3
for r in loc:
    assert set(r) <= {"key","label","path","interval","format","action","method","max_body","rate"}
    assert re.fullmatch(r"[A-Za-z][A-Za-z0-9_]{0,23}", r["key"]) and len(r["label"].encode()) <= 48
    assert re.fullmatch(r"/(?!/)[a-zA-Z0-9/_.~?=&,:+-]*", r["path"]) and len(r["path"]) <= 256
    if r.get("method") == "POST":
        assert "interval" not in r and "format" not in r and "action" not in r
        assert all(isinstance(r.get(k, 1), int) and 1 <= r.get(k, 1) <= mx for k, mx in (("rate", 5), ("max_body", 256)))
    else:
        assert isinstance(r["interval"], int) and 5 <= r["interval"] <= 86400
assert len(m["settings"]) <= 8
for s in m["settings"]:
    assert set(s) <= {"key","label","type","default","min","max","options"}
    assert re.fullmatch(r"[A-Za-z][A-Za-z0-9_]{0,23}", s["key"]) and s["type"] in ("text","secret","boolean","number","select")
    assert not (s["type"] == "secret" and "default" in s)
n = len(json.dumps(m, separators=(",", ":"), ensure_ascii=False).encode())
assert n <= 4096, "Manifest %d Bytes" % n
lua = open("../build/main.lua", "rb").read()
assert not re.search(rb"[\x00-\x08\x0b\x0c\x0e-\x1f\x7f]", lua), "Steuerzeichen in main.lua"
lua.decode("utf-8")
print("Manifest ok (%d Bytes minifiziert)" % n)
PY
mkdir -p ../dist
rm -f ../dist/kumiki-deck.zip ../dist/extruma-deck.zip
cp widget.json README.md ../build/
(cd ../build && zip -0 -X -D -q ../dist/extruma-deck.zip widget.json main.lua README.md)
python3 -I - ../dist/extruma-deck.zip <<'PY'
import struct, sys, zipfile, zlib
path = sys.argv[1]
data = open(path, "rb").read()
assert len(data) <= 32768, "ZIP %d Bytes (max 32768)" % len(data)
z = zipfile.ZipFile(path)
names = [i.filename for i in z.infolist()]
assert names == ["widget.json", "main.lua", "README.md"], names
pos = 0
for i in z.infolist():
    sig, ver, flag, comp, t, d, crc, csz, usz, nl, el = struct.unpack("<IHHHHHIIIHH", data[i.header_offset:i.header_offset + 30])
    assert sig == 0x04034B50 and flag == 0, "Data-Descriptor/Flags bei %s: %d" % (i.filename, flag)
    assert comp == 0 and csz == usz == i.file_size and crc == i.CRC and nl == len(i.filename) and el == 0, i.filename
    assert zlib.crc32(z.read(i)) & 0xFFFFFFFF == crc
print("ZIP ok: %d Bytes (max 32768), Store, ohne Data-Descriptors" % len(data))
PY
unzip -l ../dist/extruma-deck.zip | tail -n +4
