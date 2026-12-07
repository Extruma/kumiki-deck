# Rendert preview/scenes.json (vom Harness protokollierte Canvas-Szenen) nach preview/*.png.
# Aufruf: python3 -I test/preview.py   (Schrift: DejaVu Sans Mono; echte Schrift des Kumiki ist unbekannt)
import json, os
from PIL import Image, ImageDraw, ImageFont
here = os.path.dirname(os.path.abspath(__file__))
prev = os.path.join(here, "..", "preview")
def h565(c): return "#%02x%02x%02x" % (round((c >> 11) * 255 / 31), round(((c >> 5) & 63) * 255 / 63), round((c & 31) * 255 / 31))
ROLE = {"background": h565(0x0861), "text": h565(0xf7de), "muted": h565(0xbdf5), "accent": "#78edbf"}
FONT = "/usr/share/fonts/truetype/dejavu/DejaVuSansMono.ttf"
SC = 2
def col(c): return ROLE.get(c, c)
def render(items, rot=90):
    w, h = (480, 320) if rot else (320, 480)
    im = Image.new("RGB", (w * SC, h * SC), ROLE["background"])
    d = ImageDraw.Draw(im)
    for it in items:
        t = it["type"]
        if t == "rect":
            d.rectangle([it["x"] * SC, it["y"] * SC, (it["x"] + it["w"]) * SC - 1, (it["y"] + it["h"]) * SC - 1], fill=col(it["color"]))
        elif t == "text":
            s = it["size"]
            f = ImageFont.truetype(FONT, round(10 * s * SC))
            d.text((it["x"] * SC, it["y"] * SC), it["text"], font=f, fill=col(it.get("color", "text")))
        elif t == "sprite":
            pal = [col(c) for c in it["palette"]]
            sc = it["scale"]
            for y, row in enumerate(it["frames"][0]):
                for x, ch in enumerate(row):
                    v = int(ch, 16)
                    if v:
                        X, Y = (it["x"] + x * sc) * SC, (it["y"] + y * sc) * SC
                        d.rectangle([X, Y, X + sc * SC - 1, Y + sc * SC - 1], fill=pal[v - 1])
    return im
scenes = json.load(open(os.path.join(prev, "scenes.json")))
for s in scenes:
    render(s["items"], s.get("rot", 90)).save(os.path.join(prev, s["name"] + ".png"))
print(len(scenes), "Bilder")
