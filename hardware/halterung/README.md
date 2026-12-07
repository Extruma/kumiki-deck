# Kumiki Deck – Tischhalterung „Bügel“ v0.3 (Konzept)

> **Hinweis:** Das ist ein **Konzept**. Die Halterung wurde konstruiert, aber noch **nicht gedruckt und
> nicht am echten Kumiki ausprobiert**. Maße, Toleranzen, Rastung und Kabelführung können sich nach dem
> ersten Testdruck noch ändern. Wer sie trotzdem druckt: Rückmeldungen, Fotos und Änderungsvorschläge
> gerne an [kumiki-deck@extruma.de](mailto:kumiki-deck@extruma.de).

Parametrisches OpenSCAD-Modell: `kumiki_deck_halterung_v03.scad` (OpenSCAD 2021.01).
Parameter `part` wählt das Teil, `variant` = `normal` | `slim`, `angle` nur für die Vorschau.

## Teile (PETG oder PETG matt)

| Teil (`part`) | Anzahl | Druckausrichtung | Hinweis |
| --- | --- | --- | --- |
| `base` | 1 | Unterseite auf dem Bett | Akzentfuge vorn per Farbwechsel bei Z 3,2–4,4 mm |
| `upright_left` | 1 | Außenseite auf dem Bett | enthält die 7 Rastmulden innen |
| `upright_right` | 1 | Außenseite auf dem Bett | |
| `cradle` | 1 | Rückseite auf dem Bett | Fußwange + Bodenleiste, Steckertasche |
| `head_cheek` | 1 | Rückseite auf dem Bett | Kopfwange mit Zapfen und Federzunge |
| `knob` | 2 | Deckfläche nach oben | Akzentfarbe |

Empfehlung: 0,2 mm Schicht, 4 Wände, 25 % Gyroid, keine Stützen nötig (Achszapfen liegen waagerecht,
Ø 8 mm – ggf. „Stützen nur auf Druckbett“ für die Zapfenunterseite).

## Zukaufteile

- 4× M3×12 Senkkopf (Bügel an Basis), 2× M3×10 Senkkopf (Kopfwange an Leiste),
  2× M3×10 Senkkopf (Knöpfe auf die Achsen) – Schrauben schneiden ihr Gewinde selbst (Kernloch 2,6 mm)
- 4× Gummifuß Ø 10 × 1 mm
- USB-C-Kabel mit 90°-Winkelstecker (Stecker ≤ 12 × 7 mm, Länge ab Knick ≤ 10 mm)

## Montage

1. Bügel in die Taschen der Basis stecken, von unten mit 4× M3×12 verschrauben.
2. Kumiki von vorn mit den Fußlaschen in die Nuten der Wiege schieben, Winkelstecker einstecken,
   Kabel durch den Kanal nach unten führen.
3. Kopfwange ansetzen (Zapfen greifen in die Kopftaschen), von unten mit 2× M3×10 verschrauben.
4. Wiege von oben in die U-Lager der Bügel drücken, bis die Achsen einschnappen.
5. Knöpfe auf die abgeflachten Achsen stecken (Zeiger nach unten bei 90°), mit M3×10 sichern.
6. Kabel durch den Einlass hinter dem rechten Bügel und den Kanal unter der Basis nach hinten führen.

Winkel: Wiege drehen, sie rastet bei 30°, 40° … 90° ein. Wechseln: Wiege nach oben herausziehen.

## Status

Nicht gedruckt, nicht getestet. Vor allem prüfen: Federzunge (Kraft/Bruch), Schnapp-Engstelle der
U-Lager (7,6 mm), Passung der Kopfzapfen und Fußnuten (Spiel 0,25 mm), Platz für den Winkelstecker.
