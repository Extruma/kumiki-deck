# Minifiziert main.lua fuer das Geraet (Groessenlimit 12 KiB):
# Einrueckung, Kommentarzeilen und Leerzeichen neben Satzzeichen ausserhalb von Strings entfernen.
import sys
P = set("=,(){}[]+*/<>~;")
def squeeze(line):
    out, i, q = [], 0, None
    while i < len(line):
        c = line[i]
        if q:
            out.append(c)
            if c == "\\": out.append(line[i + 1]); i += 2; continue
            if c == q: q = None
            i += 1; continue
        if c in "\"'":
            q = c; out.append(c); i += 1; continue
        if c == "-" and line[i:i + 2] == "--":
            break  # Kommentar am Zeilenende
        if c == " ":
            prev = out[-1] if out else ""
            j = i
            while j < len(line) and line[j] == " ": j += 1
            nxt = line[j] if j < len(line) else ""
            if (prev in P or nxt in P) and not (prev == "-" and nxt == "-") and nxt != "":
                i = j; continue
            if nxt == "": i = j; continue
            out.append(" "); i = j; continue
        out.append(c); i += 1
    return "".join(out).rstrip()
src = open(sys.argv[1], encoding="utf-8").read().split("\n")
out = [src[0]]
for l in src[1:]:
    t = l.strip()
    if not t or t.startswith("--"): continue
    t = squeeze(t)
    if t: out.append(t)
open(sys.argv[2], "w", encoding="utf-8").write("\n".join(out) + "\n")
