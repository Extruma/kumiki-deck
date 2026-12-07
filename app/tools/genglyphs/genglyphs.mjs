// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.
//
// Erzeugt internal/sprite/glyphs_gen.go aus den SVG-Glyphen der UI (internal/ui/web/icons.js):
// jede Glyphe wird in Chromium (Playwright, offline) 8-fach überabgetastet gerendert, je
// Zielpixel die Deckung gemittelt und mit einem Schwellwert zu einem 16×16-Bitmap gemacht.
//
// Aufruf (aus app/):
//   NODE_PATH=/home/claude/.npm-global/lib/node_modules:/opt/npm-tools/node_modules \
//     node tools/genglyphs/genglyphs.mjs [--stroke 1.5] [--threshold 0.5] [--preview /tmp/glyphs.png]
//
// Nur bei Änderungen an icons.js nötig; das Ergebnis wird eingecheckt (go build braucht kein Node).
import { readFileSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const require = createRequire(import.meta.url);
const { chromium } = require('playwright');

const here = dirname(fileURLToPath(import.meta.url));
const app = join(here, '..', '..');
const args = process.argv.slice(2);
const opt = (name, def) => { const i = args.indexOf(name); return i >= 0 ? args[i + 1] : def; };
const threshold = parseFloat(opt('--threshold', '0.5'));
const stroke = parseFloat(opt('--stroke', '1.5'));
const preview = opt('--preview', '');
const out = opt('--out', join(app, 'internal', 'sprite', 'glyphs_gen.go'));
// Einzelne Korrekturen je Glyphe (Schwellwert/Strich), falls eine Glyphe sonst unklar wird.
const tweaks = JSON.parse(opt('--tweaks', '{}'));


// Handkorrekturen: Diese Glyphen sind bei 16×16 automatisch gerastert nicht klar erkennbar
// (zu viele feine Linien). Sie werden durch vereinfachte Pixelbilder ersetzt; „mic-off“
// entsteht aus „mic“ mit diagonalem Strich und 1-px-Lücke daneben.
const HAND = {
  app: [
    '................', '.######..######.', '.#....#..#....#.', '.#....#..#....#.',
    '.#....#..#....#.', '.#....#..#....#.', '.######..######.', '................',
    '................', '.######..######.', '.#....#..#....#.', '.#....#..#....#.',
    '.#....#..#....#.', '.#....#..#....#.', '.######..######.', '................'],
  scene: [
    '................', '................', '.##############.', '.##..##..##..##.',
    '.##############.', '................', '.##############.', '.#............#.',
    '.#............#.', '.#............#.', '.#............#.', '.#............#.',
    '.#............#.', '.#............#.', '..############..', '................'],
  link: [
    '................', '................', '................', '................',
    '..#####..#####..', '.#............#.', '#..............#', '#...########...#',
    '#...########...#', '#..............#', '.#............#.', '..#####..#####..',
    '................', '................', '................', '................'],
};
function applyHand(result) {
  for (const [n, rows] of Object.entries(HAND)) result[n] = rows.map(r => r.replace(/#/g, '1').replace(/\./g, '0'));
  if (result.mic) {
    result['mic-off'] = result.mic.map((r, y) => [...r].map((v, x) => x === y ? '1' : Math.abs(x - y) === 1 ? '0' : v).join(''));
  }
}

const iconsJS = readFileSync(join(app, 'internal', 'ui', 'web', 'icons.js'), 'utf8');

const browser = await chromium.launch();
const page = await browser.newPage();
await page.setContent('<!doctype html><html><body></body></html>');
await page.addScriptTag({ content: iconsJS });

const result = await page.evaluate(async ({ threshold, stroke, tweaks }) => {
  const SS = 8, N = 16, R = N * SS;
  const names = Object.keys(window.KD.GLYPHS);
  const out = {};
  for (const name of names) {
    const t = tweaks[name] || {};
    const sw = t.stroke ?? stroke, th = t.threshold ?? threshold;
    // Begrenzungsrahmen bestimmen (inkl. halber Strichbreite), dann quadratisch einpassen.
    const ns = 'http://www.w3.org/2000/svg';
    const probe = document.createElementNS(ns, 'svg');
    probe.setAttribute('viewBox', '0 0 24 24');
    probe.setAttribute('width', '240'); probe.setAttribute('height', '240');
    probe.innerHTML = '<g>' + window.KD.GLYPHS[name] + '</g>';
    document.body.appendChild(probe);
    const bb = probe.querySelector('g').getBBox();
    probe.remove();
    const pad = sw / 2;
    let x0 = bb.x - pad, y0 = bb.y - pad, w = bb.width + 2 * pad, h = bb.height + 2 * pad;
    const size = Math.max(w, h, t.minSize ?? 17);
    x0 -= (size - w) / 2; y0 -= (size - h) / 2;
    const svg = `<svg xmlns="${ns}" width="${R}" height="${R}" viewBox="${x0} ${y0} ${size} ${size}" fill="none" stroke="#000" stroke-width="${sw}" stroke-linecap="round" stroke-linejoin="round" color="#000">${window.KD.GLYPHS[name]}</svg>`;
    const img = new Image();
    img.src = 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(svg);
    await img.decode();
    const c = document.createElement('canvas');
    c.width = R; c.height = R;
    const g = c.getContext('2d');
    g.drawImage(img, 0, 0, R, R);
    const a = g.getImageData(0, 0, R, R).data;
    const rows = [];
    for (let y = 0; y < N; y++) {
      let row = '';
      for (let x = 0; x < N; x++) {
        let sum = 0;
        for (let yy = 0; yy < SS; yy++) for (let xx = 0; xx < SS; xx++) sum += a[((y * SS + yy) * R + x * SS + xx) * 4 + 3];
        row += sum / (SS * SS * 255) >= th ? '1' : '0';
      }
      rows.push(row);
    }
    out[name] = rows;
  }
  return out;
}, { threshold, stroke, tweaks });

if (!args.includes('--no-hand')) applyHand(result);
const names = Object.keys(result);
let go = `// Code generated by tools/genglyphs/genglyphs.mjs; DO NOT EDIT.
// Quelle: internal/ui/web/icons.js (Strich ${stroke}, Schwellwert ${threshold}, Korrekturen ${JSON.stringify(tweaks)}, Handkorrektur: ${Object.keys(HAND).join(', ')}, mic-off).

package sprite

// glyphs enthält die eingebauten Glyphen als 16×16-Bitmaps ('1' = Vordergrund).
var glyphs = map[string][16]string{
`;
for (const n of names) {
  go += `\t${JSON.stringify(n)}: {\n`;
  for (const r of result[n]) go += `\t\t"${r}",\n`;
  go += '\t},\n';
}
go += '}\n';
writeFileSync(out, go);
console.log(`${names.length} Glyphen → ${out}`);

if (preview) {
  // Vorschau: alle Glyphen 8-fach vergrößert mit Raster und Namen.
  const html = `<!doctype html><body style="margin:0;background:#1e1e24;font:12px sans-serif;color:#ccc">
  <div id="g" style="display:grid;grid-template-columns:repeat(5,150px);gap:10px;padding:10px"></div>
  <script>
  const data = ${JSON.stringify(result)};
  for (const [n, rows] of Object.entries(data)) {
    const d = document.createElement('div');
    const c = document.createElement('canvas'); c.width = 128; c.height = 128;
    const g = c.getContext('2d'); g.fillStyle = '#3a3a44'; g.fillRect(0, 0, 128, 128);
    rows.forEach((r, y) => [...r].forEach((v, x) => { if (v === '1') { g.fillStyle = '#fff'; g.fillRect(x * 8, y * 8, 8, 8); } }));
    g.strokeStyle = 'rgba(255,255,255,.08)';
    for (let i = 0; i <= 16; i++) { g.beginPath(); g.moveTo(i * 8, 0); g.lineTo(i * 8, 128); g.moveTo(0, i * 8); g.lineTo(128, i * 8); g.stroke(); }
    d.appendChild(c); d.appendChild(document.createElement('br')); d.append(n);
    document.getElementById('g').appendChild(d);
  }
  </script></body>`;
  await page.setViewportSize({ width: 820, height: 900 });
  await page.setContent(html);
  await page.screenshot({ path: preview, fullPage: true });
  console.log('Vorschau → ' + preview);
}
await browser.close();
