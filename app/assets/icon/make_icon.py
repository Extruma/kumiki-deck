# Erzeugt das App-Symbol (kumikideck.ico + Vorschau) – Kumiki Deck / Extruma.
# Motiv: dunkle, abgerundete Kachel mit Tastenraster; eine Taste leuchtet in Extruma-Orange.
from PIL import Image, ImageDraw, ImageFilter

BG_TOP, BG_BOT = (44, 46, 60), (22, 23, 31)
KEY = (70, 74, 92)
KEY_HI = (98, 104, 126)
ORANGE = (242, 140, 40)
TEAL = (48, 196, 170)

def tile(n):
    S = 8  # Supersampling
    N = n * S
    img = Image.new("RGBA", (N, N), (0, 0, 0, 0))
    # Kachel mit Verlauf
    grad = Image.new("RGBA", (N, N))
    gd = ImageDraw.Draw(grad)
    for y in range(N):
        t = y / (N - 1)
        c = tuple(round(BG_TOP[i] + (BG_BOT[i] - BG_TOP[i]) * t) for i in range(3)) + (255,)
        gd.line([(0, y), (N, y)], fill=c)
    m = Image.new("L", (N, N), 0)
    pad = round(N * 0.04)
    ImageDraw.Draw(m).rounded_rectangle([pad, pad, N - pad - 1, N - pad - 1], radius=round(N * 0.22), fill=255)
    img.paste(grad, (0, 0), m)
    d = ImageDraw.Draw(img)
    # feiner heller Rand oben
    d.rounded_rectangle([pad, pad, N - pad - 1, N - pad - 1], radius=round(N * 0.22), outline=(255, 255, 255, 40), width=max(S, round(N * 0.012)))
    # Tastenraster: ab 32 px 3x2, darunter 2x2
    cols, rows = (3, 2) if n >= 32 else (2, 2)
    inner = N - 2 * pad
    margin = inner * (0.17 if n >= 32 else 0.16)
    gap = inner * (0.075 if n >= 32 else 0.11)
    x0, y0 = pad + margin, pad + margin + (inner * 0.06 if n >= 32 else 0)
    w = (inner - 2 * margin - (cols - 1) * gap) / cols
    h = (inner - 2 * margin - (rows - 1) * gap - (inner * 0.12 if n >= 32 else 0)) / rows
    h = min(h, w * 1.05)
    glow = Image.new("RGBA", (N, N), (0, 0, 0, 0))
    gdraw = ImageDraw.Draw(glow)
    for r in range(rows):
        for c in range(cols):
            x = x0 + c * (w + gap)
            y = y0 + r * (h + gap)
            box = [x, y, x + w, y + h]
            rad = w * 0.22
            if (r, c) == (0, 0):
                gdraw.rounded_rectangle([x - w * .18, y - h * .18, x + w * 1.18, y + h * 1.18], radius=rad * 1.6, fill=ORANGE + (150,))
                col = ORANGE
            elif (r, c) == (rows - 1, cols - 1):
                col = TEAL
            else:
                col = KEY
            d.rounded_rectangle(box, radius=rad, fill=col + (255,))
            # Glanzkante oben
            if col == KEY and n >= 32:
                d.rounded_rectangle([x + w * .12, y + h * .1, x + w * .88, y + h * .3], radius=w * .1, fill=KEY_HI + (255,))
    if n >= 24:
        glow = glow.filter(ImageFilter.GaussianBlur(N * 0.035))
        base = Image.new("RGBA", (N, N), (0, 0, 0, 0))
        base.paste(img, (0, 0), m)
        glow_m = Image.composite(glow, Image.new("RGBA", (N, N), (0, 0, 0, 0)), m)
        img = Image.alpha_composite(img, glow_m)
        d = ImageDraw.Draw(img)
        # orange Taste erneut scharf obenauf
        x, y = x0, y0
        d.rounded_rectangle([x, y, x + w, y + h], radius=w * 0.22, fill=ORANGE + (255,))
        d.rounded_rectangle([x + w * .12, y + h * .1, x + w * .88, y + h * .38], radius=w * .12, fill=(255, 196, 120, 140))
    # Kumiki-"Gesicht" unten: zwei Augen als Statuszeile (ab 32 px)
    if n >= 32:
        ey = pad + inner * 0.86
        for ex in (0.42, 0.58):
            cx = pad + inner * ex
            rr = inner * 0.035
            d.ellipse([cx - rr, ey - rr, cx + rr, ey + rr], fill=(235, 238, 245, 255))
    return img.resize((n, n), Image.LANCZOS)

sizes = [16, 20, 24, 32, 40, 48, 64, 128, 256]
imgs = [tile(s) for s in sizes]
imgs[-1].save("kumikideck.ico", sizes=[(s, s) for s in sizes], append_images=imgs[:-1])
imgs[-1].save("kumikideck-256.png")
# Vorschau: groß, mittel und Taskleisten-Größen auf hell/dunkel
pv = Image.new("RGBA", (760, 330), (240, 241, 245, 255))
pv.paste(imgs[-1], (24, 37), imgs[-1])
x = 310
for bg, yy in (((32, 32, 38, 255), 40), ((235, 236, 240, 255), 190)):
    ImageDraw.Draw(pv).rounded_rectangle([300, yy - 10, 740, yy + 110], radius=12, fill=bg)
    xx = 320
    for s in (16, 24, 32, 48, 64):
        i = imgs[sizes.index(s)]
        pv.paste(i, (xx, yy + 50 - s // 2), i)
        xx += s + 28
pv.save("vorschau.png")
print("ok")

# ICO selbst schreiben: kleine Größen als 32-bit-DIB (BMP), 256 px als PNG –
# so liest jede Windows-Version (Explorer, Taskleiste, LoadImage) alle Größen.
import io, struct
def dib(im):
    w, h = im.size
    px = im.convert("RGBA").tobytes()
    rows = []
    for y in range(h - 1, -1, -1):  # bottom-up, BGRA
        r = px[y * w * 4:(y + 1) * w * 4]
        rows.append(bytes(b for i in range(0, len(r), 4) for b in (r[i + 2], r[i + 1], r[i], r[i + 3])))
    xor = b"".join(rows)
    mask_row = ((w + 31) // 32) * 4
    andm = bytes(mask_row * h)  # Alpha regelt die Transparenz
    hdr = struct.pack("<IiiHHIIiiII", 40, w, h * 2, 1, 32, 0, len(xor) + len(andm), 0, 0, 0, 0)
    return hdr + xor + andm
blobs = []
for s, im in zip(sizes, imgs):
    if s >= 256:
        b = io.BytesIO(); im.save(b, "PNG"); blobs.append(b.getvalue())
    else:
        blobs.append(dib(im))
out = struct.pack("<HHH", 0, 1, len(sizes))
off = 6 + 16 * len(sizes)
for s, b in zip(sizes, blobs):
    out += struct.pack("<BBBBHHII", s % 256, s % 256, 0, 0, 1, 32, len(b), off)
    off += len(b)
open("kumikideck.ico", "wb").write(out + b"".join(blobs))
print("ico", len(out) + sum(map(len, blobs)))
