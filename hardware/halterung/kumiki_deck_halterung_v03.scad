// Kumiki Deck – Tischhalterung "Bügel" v0.3
// Copyright 2026 Yannik Blees / Extruma – MIT License mit Commons Clause (kein Verkauf), siehe LICENSE
// Druckteile: Basis, 2 Bügelwangen, Wiege (Fußwange+Leiste), Kopfwange, 2 Drehknöpfe. Material: PETG / PETG matt.
// Schnittstellen gemessen an Kumiki Frontrahmen.stl (Normal und Slim identisch ab Displayfront).
// Alle Maße in mm. OpenSCAD 2021.01 kompatibel.

/* [Ausgabe] */
part    = "assembly";   // [assembly, base, upright_left, upright_right, cradle, head_cheek, knob, layout]
variant = "normal";     // [normal, slim]
angle   = 60;           // nur Vorschau: 30..90
$fn     = 64;

/* [Kumiki-Gehäuse] */
KL = 112;  KW = 66;
KD = variant == "slim" ? 15.9 : 27.9;
HEAD_Z = [14, 53];  HEAD_Y = [4.5, 8.5];     // Kopf-Rasttaschen 6x6x3
FOOT_Z = [16, 50];  FOOT_Y = [6.5, 8.5];     // Fuß-Rastlaschen 6x2, 4 lang
CABLE_Z = [22, 44];                          // Kabelschlitz Fußende (25..41) + Luft

/* [Halterung] */
tol    = 0.25;        // Spiel für Passungen
CHEEK  = 7.5;         // Wangenstärke Wiege
GAP    = 1.2;         // Luft Wiege <-> Bügel
UPR    = 9.0;         // Stärke Bügelwange
BASE_H = 9.0;
PY = 14;  PZ = 55;    // Drehachse (Welt), liegt im Schwerpunkt des Kumiki
PIV = [KD/2, KW/2];   // Drehachse im Kumiki (y, z)
AXLE_D = 8.0;         // Achszapfen
ANGLES = [30, 40, 50, 60, 70, 80, 90];
XL0 = -CHEEK - GAP - UPR;
XR1 = KL + CHEEK + GAP + UPR;
BX = [XL0 - 4, XR1 + 4];
BY = [PY - 40, PY + 40];
TENON = 5;            // Zapfen der Bügelwange in der Basis

// ---------------- Hilfen ----------------
module rr2(x0, x1, y0, y1, r) { translate([x0 + r, y0 + r]) offset(r = r) square([x1 - x0 - 2*r, y1 - y0 - 2*r]); }
// Extrusion mit Fase oben/unten (für konvexe 2D-Formen)
module cext(h, bt = 1.2, bb = 0.6) {
  hull() {
    linear_extrude(0.01) offset(r = -bb) children();
    translate([0, 0, bb]) linear_extrude(h - bb - bt) children();
    translate([0, 0, h - 0.01]) linear_extrude(0.01) offset(r = -bt) children();
  }
}
module fin2d() {   // Profil der Bügelwange in (y, z)
  hull() {
    translate([PY, PZ]) circle(r = 15.5);
    translate([PY - 28, BASE_H - TENON]) square([56, 6]);
    translate([PY - 24, BASE_H + 6]) square([48, 1]);
  }
}

// ---------------- Basis ----------------
module base() {
  difference() {
    cext(BASE_H, 2.8, 0.8) rr2(BX[0], BX[1], BY[0], BY[1], 14);
    // Zapfentaschen für die Bügel
    for (x = [XL0, XR1 - UPR]) translate([x - tol, PY - 28 - tol, BASE_H - TENON]) cube([UPR + 2*tol, 56 + 2*tol, TENON + 1]);
    // Schraublöcher M3 von unten (Senkkopf), 2 je Bügel
    for (x = [XL0 + UPR/2, XR1 - UPR/2], y = [PY - 18, PY + 18]) translate([x, y, -1]) {
      cylinder(d = 3.4, h = BASE_H + 2);
      cylinder(d1 = 6.6, d2 = 3.4, h = 2.6);
    }
    // Kabeleinlass hinter dem rechten Bügel + Kanal an der Unterseite nach hinten mittig
    translate([KL + 4, PY + 31, -1]) cylinder(d = 7, h = BASE_H + 2);
    hull() { translate([KL + 4, PY + 31, -1]) cylinder(d = 5, h = 4.5); translate([KL/2, PY + 31, -1]) cylinder(d = 5, h = 4.5); }
    translate([KL/2 - 2.5, PY + 31, -1]) cube([5, 20, 4.5]);
    // Taschen für Gummifüße Ø10 x 1
    for (x = [BX[0] + 12, BX[1] - 12], y = [BY[0] + 12, BY[1] - 12]) translate([x, y, -0.01]) cylinder(d = 10.4, h = 1);
    // Akzentfuge vorn (wird mit Farbwechsel oder als Einlage gedruckt)
    translate([BX[0] + 30, BY[0] - 0.01, 3.2]) cube([BX[1] - BX[0] - 60, 0.8, 1.2]);
  }
}

// ---------------- Bügelwangen ----------------
module upright(right = false) {
  x0 = right ? XR1 - UPR : XL0;
  difference() {
    translate([x0, 0, 0]) rotate([90, 0, 90]) cext(UPR, 1.6, right ? 0.4 : 1.6) fin2d();
    // Achslager als oben offenes U mit Schnapp-Engstelle (7,6 mm < Achse 8 mm):
    // die Wiege samt Kumiki lässt sich nach oben herausziehen
    translate([x0 - 1, PY, PZ]) rotate([0, 90, 0]) cylinder(d = AXLE_D + 2*tol, h = UPR + 2);
    translate([x0 - 1, PY - 3.8, PZ]) cube([UPR + 2, 7.6, 20]);
    // Rastmulden auf der Innenseite (zur Wiege hin)
    inner = right ? x0 : x0 + UPR;
    if (!right) for (a = ANGLES) {
      r = -(90 - a);
      translate([inner, PY + NUB[0]*cos(r) - NUB[1]*sin(r), PZ + NUB[0]*sin(r) + NUB[1]*cos(r)]) sphere(d = 3.2, $fn = 24);
    }
    // Winkelskala außen (graviert 0.4 mm), unterhalb der Achse – oben liegt das U-Lager
    outer = right ? x0 + UPR : x0;
    for (a = ANGLES) {
      r = -(90 - a);
      translate([outer, PY, PZ]) rotate([r, 0, 0]) translate([right ? -0.4 : -0.01, -0.45, -14.4]) cube([0.41, 0.9, 1.6]);
    }
    // Schraublöcher M3 (Kernloch 2.6) im Zapfen
    for (y = [PY - 18, PY + 18]) translate([x0 + UPR/2, y, BASE_H - TENON - 1]) cylinder(d = 2.6, h = 12);
  }
}

// ---------------- Wiege (lokale Koordinaten: Kumiki x 0..KL, y 0..KD, z 0..KW) ----------------
// Zwei Teile: "cradle" (Fußwange + Bodenleiste) und "head_cheek" (Kopfwange, mit 2x M3 angeschraubt).
// Montage: Kumiki von vorn mit den Fußlaschen in die Nuten schieben, dann die Kopfwange ansetzen
// (Zapfen greifen in die Kopftaschen) und von unten verschrauben. Danach die Wiege von oben in die
// U-Lager der Bügel drücken (schnappt ein). Zum Wechseln: Wiege nach oben herausziehen.
BAR_Z = 5;                                   // Stärke Bodenleiste
NUB   = [0, -11];                            // Rastnase relativ zur Achse (dy, dz), unterhalb der Achse
module cheek2d() { rr2(-2, KD + 2, -BAR_Z, KW + 3, 7); }
module axle(x0, x1) {
  translate([x0, PIV[0], PIV[1]]) rotate([0, 90, 0]) difference() {
    cylinder(d = AXLE_D, h = x1 - x0);
    // D-Abflachung für den Knopf (nur am äußeren Ende)
    translate([-AXLE_D/2 - 1, -AXLE_D, x0 < 0 ? -0.01 : x1 - x0 - 4.6]) cube([2, 2*AXLE_D, 4.61]);   // Abflachung zeigt lokal nach oben (+z)
  }
}
module cradle_local() {     // Fußwange + Bodenleiste
  difference() {
    union() {
      translate([KL + 0.3, 0, 0]) rotate([90, 0, 90]) cext(CHEEK - 0.3, 0.2, 1.2) cheek2d();
      translate([-0.3, 8, -BAR_Z]) cube([KL + 1, KD + 2 - 8, BAR_Z]);
      axle(KL + CHEEK - 0.01, XR1 + 4.6);
    }
    for (z = FOOT_Z) translate([KL, -3, z - 3.4]) cube([4.6 + tol, FOOT_Y[1] + 3 + tol, 6.8]);   // Fuß-Nuten
    translate([KL - 1, 1.5, CABLE_Z[0]]) cube([6.6, KD + 1, CABLE_Z[1] - CABLE_Z[0]]);          // Steckertasche
    translate([KL + 0.3, KD - 6, -BAR_Z - 1]) cube([5.2, 5.4, CABLE_Z[0] + BAR_Z + 2]);         // Kabelkanal nach unten
    translate([XR1 - 8, PIV[0], PIV[1]]) rotate([0, 90, 0]) cylinder(d = 2.6, h = 12.7);        // M3 Knopfschraube
    for (x = [4, 10]) translate([x, (8 + KD + 2)/2, -BAR_Z - 1]) cylinder(d = 2.6, h = BAR_Z);   // M3 Kopfwange
  }
}
module head_cheek_local() { // Kopfwange mit Zapfen, Achse und federnder Rastnase
  ny = PIV[0] + NUB[0]; nz = PIV[1] + NUB[1];
  TL = KD > 20 ? 12 : 8;                      // Zungenlänge hinter der Nase
  difference() {
    union() {
      translate([-CHEEK, 0, 0]) rotate([90, 0, 90]) cext(CHEEK - 0.3, 1.2, 0.2) cheek2d();
      translate([-CHEEK + 1, 8, -BAR_Z - 4]) cube([CHEEK - 1.3 + 14, KD + 2 - 8, 4]);           // Lasche unter der Leiste
      axle(XL0 - 4.6, -CHEEK + 0.01);
      for (z = HEAD_Z) translate([-0.3, HEAD_Y[0], z - 2.7]) hull() {                         // Zapfen 2,5 mm
        cube([0.01, 4, 5.4]);
        translate([2.5, 0.4, 0.4]) cube([0.01, 3.2, 4.6]);
      }
    }
    // Federzunge: Wurzel hinten, freies Ende vorn; U-Schlitz durch die Wange, Tasche von innen
    // -> Zunge 2 mm stark. Länge 12 mm (Normal) bzw. 8 mm (Slim, Wange nur 20 mm tief).
    translate([-CHEEK - 1, ny - 3.8, nz + 3]) cube([CHEEK + 1, TL + 3.8, 0.8]);
    translate([-CHEEK - 1, ny - 3.8, nz - 3.8]) cube([CHEEK + 1, TL + 3.8, 0.8]);
    translate([-CHEEK - 1, ny - 3.8, nz - 3.8]) cube([CHEEK + 1, 0.8, 7.6]);
    translate([-CHEEK + 2.0, ny - 3.8, nz - 3.8]) cube([CHEEK, TL + 3.8, 7.6]);
    for (x = [4, 10]) translate([x, (8 + KD + 2)/2, -BAR_Z - 5]) {                            // M3 + Senkung
      cylinder(d = 3.4, h = 10);
      cylinder(d1 = 6.6, d2 = 3.4, h = 1.6);
    }
    translate([XL0 - 4.7, PIV[0], PIV[1]]) rotate([0, 90, 0]) cylinder(d = 2.6, h = 12.7);      // M3 Knopfschraube
  }
  translate([-CHEEK, ny, nz]) sphere(d = KD > 20 ? 4 : 3.4, $fn = 32);                      // Rastnase (2 bzw. 1,7 mm hoch)
}

// ---------------- Drehknopf ----------------
module knob() {
  difference() {
    union() {
      cext(4.6, 1.0, 0.3) circle(d = 18);
    }
    // D-Bohrung für Achszapfen
    translate([0, 0, -1]) intersection() { cylinder(d = AXLE_D + 2*tol, h = 4.4); translate([-10, -10, 0]) cube([20, 10 + AXLE_D/2 - 1 + tol, 10]); }
    // Senkung M3
    translate([0, 0, -1]) cylinder(d = 3.4, h = 10);
    translate([0, 0, 3.0]) cylinder(d1 = 3.4, d2 = 6.4, h = 1.7);
    // Zeigerkerbe (gegenüber der Abflachung -> zeigt bei 90° senkrecht nach unten auf die Skala)
    translate([-0.6, -8.0, 4.0]) cube([1.2, 4.5, 1]);
    // Griffmulden
    for (a = [0:30:330]) rotate([0, 0, a]) translate([9.6, 0, 1.6]) cylinder(d = 2.4, h = 5);
  }
}

// ---------------- Zusammenbau / Druckplatten ----------------
module cradle_world(a) {
  rot = -(90 - a);
  translate([0, PY, PZ]) rotate([rot, 0, 0]) translate([0, -PIV[0], -PIV[1]]) children();
}
module kumiki_dummy() {
  color([0.92, 0.92, 0.9]) translate([0, 0, 0]) cube([KL, KD, KW]);
  color([0.05, 0.05, 0.06]) translate([5, -0.4, 5]) cube([KL - 10, 0.5, KW - 10]);
}

if (part == "assembly") {
  color([0.16, 0.17, 0.19]) base();
  color([0.16, 0.17, 0.19]) { upright(false); upright(true); }
  cradle_world(angle) { color([0.2, 0.21, 0.23]) { cradle_local(); head_cheek_local(); } kumiki_dummy(); }
  color([0.96, 0.47, 0.12]) for (x = [XL0 - 4.6 - 0.2, XR1 + 0.2]) translate([x, PY, PZ]) rotate([0, x < 0 ? -90 : 90, 0]) translate([0, 0, 0]) knob();
}
else if (part == "base") base();
else if (part == "upright_left")  translate([0, 0, -XL0]) rotate([0, -90, 0]) upright(false);    // liegt auf der Außenseite
else if (part == "upright_right") translate([0, 0, XR1]) rotate([0, 90, 0]) upright(true);
else if (part == "cradle") rotate([-90, 0, 0]) translate([0, -(KD + 2), 0]) cradle_local();     // liegt auf der Rückseite
else if (part == "head_cheek") rotate([-90, 0, 0]) translate([0, -(KD + 2), 0]) head_cheek_local();
else if (part == "knob") knob();
else if (part == "layout") {   // alle Druckteile in Druckausrichtung (Bambu Studio: "In Objekte aufteilen")
  base();
  translate([0, 110, 0]) translate([0, 0, -XL0]) rotate([0, -90, 0]) upright(false);
  translate([120, 110, 0]) translate([0, 0, XR1]) rotate([0, 90, 0]) upright(true);
  translate([0, 250, 0]) rotate([-90, 0, 0]) translate([0, -(KD + 2), 0]) cradle_local();
  translate([40, 360, 0]) rotate([-90, 0, 0]) translate([0, -(KD + 2), 0]) head_cheek_local();
  translate([150, 360, 0]) knob();
  translate([180, 360, 0]) knob();
}
