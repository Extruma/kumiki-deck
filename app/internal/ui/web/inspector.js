/* Kumiki Deck – Tasten-Inspektor (Aussehen, Zustand „an“, Aktionen).
   Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE. */
(function () {
  'use strict';
  const KD = window.KD, h = KD.h, S = KD.S;
  const $ = (s, r) => (r || document).querySelector(s);

  /* ---------- Aktionstypen (CONFIG.md) ---------- */
  const MEDIA = [['playpause', 'Wiedergabe / Pause'], ['next', 'Nächster Titel'], ['prev', 'Vorheriger Titel'], ['stop', 'Stopp'], ['volup', 'Lauter'], ['voldown', 'Leiser'], ['mute', 'Stumm']];
  const DO3 = [['toggle', 'Umschalten'], ['start', 'Starten'], ['stop', 'Stoppen']];
  const ACT = {
    hotkey: { cat: 'System', name: 'Tastenkombination', icon: 'key', def: { keys: '' }, f: [{ k: 'keys', t: 'hotkey' }] },
    text: { cat: 'System', name: 'Text eintippen', icon: 'text', def: { text: '' }, f: [{ k: 'text', t: 'area', l: 'Text', ph: 'Wird Zeichen für Zeichen getippt' }] },
    launch: { cat: 'System', name: 'Programm starten', icon: 'app', def: { path: '', args: '' }, f: [{ k: 'path', t: 'app', l: 'Programm, App oder Datei', ph: 'C:\\Programme\\App\\app.exe' }, { k: 'args', t: 'text', l: 'Argumente (optional)' }] },
    run: { cat: 'System', name: 'Befehl ausführen', icon: 'app', def: { cmd: '', hidden: true }, f: [{ k: 'cmd', t: 'text', l: 'Befehl', ph: 'z. B. shutdown /s /t 60' }, { k: 'hidden', t: 'bool', l: 'Fenster verbergen' }, { k: 'keep', t: 'bool', l: 'Fenster offen lassen (z. B. für Server oder Ausgaben)' }, { k: 'value', t: 'num', l: 'Ohne Fenster höchstens laufen lassen (0 = 5 Minuten)', min: 0, max: 1440, step: 1, u: 'Minuten', when: (a) => a.hidden && !a.keep }] },
    media: { cat: 'Medien', name: 'Medientaste', icon: 'play', def: { key: 'playpause' }, f: [{ k: 'key', t: 'select', l: 'Taste', o: MEDIA }] },
    'mic.toggle': { cat: 'Mikrofon', name: 'Mikrofon umschalten', icon: 'mic', def: {}, f: [] },
    'mic.mute': { cat: 'Mikrofon', name: 'Mikrofon stummschalten', icon: 'mic-off', def: {}, f: [] },
    'mic.unmute': { cat: 'Mikrofon', name: 'Mikrofon einschalten', icon: 'mic', def: {}, f: [] },
    'obs.scene': { cat: 'OBS', name: 'Szene wechseln', icon: 'scene', def: { scene: '' }, f: [{ k: 'scene', t: 'scene', l: 'Szene' }] },
    'obs.stream': { cat: 'OBS', name: 'Stream', icon: 'live', def: { do: 'toggle' }, f: [{ k: 'do', t: 'select', l: 'Aktion', o: DO3 }] },
    'obs.record': { cat: 'OBS', name: 'Aufnahme', icon: 'rec', def: { do: 'toggle' }, f: [{ k: 'do', t: 'select', l: 'Aktion', o: DO3 }] },
    'obs.source': { cat: 'OBS', name: 'Quelle ein/aus', icon: 'cam', def: { scene: '', source: '', do: 'toggle' }, f: [{ k: 'scene', t: 'scene', l: 'Szene' }, { k: 'source', t: 'source', l: 'Quelle', ph: 'Name der Quelle' }, { k: 'do', t: 'select', l: 'Aktion', o: [['toggle', 'Umschalten'], ['show', 'Einblenden'], ['hide', 'Ausblenden']] }] },
    'ha.service': { cat: 'Home Assistant', name: 'Dienst aufrufen', icon: 'light', def: { domain: 'light', service: 'toggle', entity: '', data: {} }, f: [{ k: 'domain', t: 'text', l: 'Domäne', ph: 'light' }, { k: 'service', t: 'text', l: 'Dienst', ph: 'toggle' }, { k: 'entity', t: 'entity', l: 'Entität' }, { k: 'data', t: 'json', l: 'Zusatzdaten (JSON, optional)' }] },
    url: { cat: 'Web/HTTP', name: 'Webseite öffnen', icon: 'link', def: { url: 'https://' }, f: [{ k: 'url', t: 'text', l: 'Adresse', ph: 'https://…' }] },
    http: { cat: 'Web/HTTP', name: 'HTTP-Anfrage', icon: 'link', def: { method: 'POST', url: '', body: '', headers: {} }, f: [{ k: 'method', t: 'select', l: 'Methode', o: ['GET', 'POST', 'PUT', 'PATCH', 'DELETE'].map((m) => [m, m]) }, { k: 'url', t: 'text', l: 'Adresse', ph: 'https://…' }, { k: 'body', t: 'area', l: 'Inhalt (optional)' }, { k: 'headers', t: 'headers', l: 'Kopfzeilen' }] },
    page: { cat: 'Navigation', name: 'Seite wechseln', icon: 'next', def: { to: 'next' }, f: [{ k: 'to', t: 'page', l: 'Ziel' }] },
    profile: { cat: 'Navigation', name: 'Profil wechseln', icon: 'folder', def: { to: '' }, f: [{ k: 'to', t: 'profile', l: 'Profil' }] },
    delay: { cat: 'Pause', name: 'Pause', icon: 'timer', def: { ms: 500 }, f: [{ k: 'ms', t: 'num', l: 'Dauer in Millisekunden', min: 0, max: 10000, step: 50 }] },
    spotify: { cat: 'Medien', name: 'Spotify öffnen oder Play/Pause', icon: 'music', def: {}, f: [] },
    folder: { cat: 'System', name: 'Ordner öffnen', icon: 'folder', def: { path: '' }, f: [{ k: 'path', t: 'folder', l: 'Ordner', ph: 'C:\\Users\\Name\\Documents' }] },
    focus: { cat: 'System', name: 'Fenster nach vorne holen', icon: 'monitor', def: { path: '' }, f: [{ k: 'path', t: 'proc', l: 'Programm', ph: 'z. B. Spotify.exe', src: 'windows' }] },
    volume: { cat: 'Medien', name: 'Lautstärke', icon: 'vol-up', def: { path: '', do: 'up', value: 10 }, f: [{ k: 'path', t: 'proc', l: 'Programm (leer = Gesamtlautstärke)', ph: 'leer = Gesamtlautstärke', src: 'audio' }, { k: 'do', t: 'select', l: 'Aktion', o: [['up', 'Lauter um …'], ['down', 'Leiser um …'], ['set', 'Setzen auf …'], ['mute', 'Stumm umschalten']] }, { k: 'value', t: 'num', l: 'Prozent', min: 0, max: 100, step: 5, u: '%' }] },
    'obs.replay': { cat: 'OBS', name: 'Replay-Buffer', icon: 'rec', def: { do: 'save' }, f: [{ k: 'do', t: 'select', l: 'Aktion', o: [['save', 'Replay speichern'], ['toggle', 'Umschalten'], ['start', 'Starten'], ['stop', 'Stoppen']] }] },
    'obs.vcam': { cat: 'OBS', name: 'Virtuelle Kamera', icon: 'cam', def: { do: 'toggle' }, f: [{ k: 'do', t: 'select', l: 'Aktion', o: DO3 }] },
    'obs.studio': { cat: 'OBS', name: 'Studio-Modus', icon: 'scene', def: { do: 'toggle' }, f: [{ k: 'do', t: 'select', l: 'Aktion', o: [['toggle', 'Umschalten'], ['on', 'Einschalten'], ['off', 'Ausschalten']] }] },
    'obs.mute': { cat: 'OBS', name: 'Eingang stumm (Mixer)', icon: 'mic-off', def: { source: '', do: 'toggle' }, f: [{ k: 'source', t: 'input', l: 'Eingang' }, { k: 'do', t: 'select', l: 'Aktion', o: [['toggle', 'Umschalten'], ['mute', 'Stumm'], ['unmute', 'Ton an']] }] },
    timer: { cat: 'Timer', name: 'Timer / Stoppuhr', icon: 'timer', def: { do: 'toggle', value: 300, name: '' }, f: [{ k: 'value', t: 'num', l: 'Dauer in Sekunden (0 = Stoppuhr)', min: 0, max: 86400, step: 30, u: 's (24 h)' }, { k: 'do', t: 'select', l: 'Aktion', o: DO3 }, { k: 'name', t: 'text', l: 'Name (optional, für mehrere Timer)', ph: 'z. B. pause' }] }
  };
  const CATS = ['System', 'Medien', 'Mikrofon', 'OBS', 'Home Assistant', 'Web/HTTP', 'Navigation', 'Timer', 'Pause'];
  KD.ACT = ACT;

  function summary(a) {
    const d = ACT[a.type]; if (!d) return a.type;
    switch (a.type) {
      case 'hotkey': return a.keys || 'noch leer';
      case 'text': return (a.text || '').slice(0, 40) || 'noch leer';
      case 'launch': return a.name || a.path || 'noch leer';
      case 'run': return a.cmd || 'noch leer';
      case 'media': return (MEDIA.find((m) => m[0] === a.key) || [0, a.key])[1];
      case 'obs.scene': return a.scene || 'noch leer';
      case 'url': return a.url; case 'http': return (a.method || '') + ' ' + (a.url || '');
      case 'delay': return (a.ms || 0) + ' ms';
      case 'volume': return (a.path || 'Gesamt') + ' · ' + (a.do === 'mute' ? 'stumm' : (a.do === 'up' ? '+' : a.do === 'down' ? '−' : '') + (a.value || 0) + ' %');
      case 'focus': return a.name || a.path || 'noch leer';
      case 'folder': return a.path || 'noch leer';
      case 'spotify': return 'öffnen, wenn zu – sonst Play/Pause';
      case 'timer': return a.value ? Math.round(a.value / 60 * 10) / 10 + ' min' : 'Stoppuhr';
      case 'obs.mute': return a.source || 'noch leer';
      case 'page': return a.to; case 'ha.service': return (a.domain || '') + '.' + (a.service || '') + ' ' + (a.entity || '');
      default: return '';
    }
  }

  const set = (fn, key, soft) => KD.mutate(fn, { key, soft: soft !== false });

  /* ---------- Fokus nach Neuaufbau erhalten ---------- */
  function pathOf(el, root) { const p = []; while (el && el !== root) { const par = el.parentNode; p.unshift(Array.prototype.indexOf.call(par.children, el)); el = par; } return p; }
  function byPath(root, p) { let el = root; for (const i of p) { el = el && el.children[i]; } return el; }

  /* ---------- Hauptfunktion ---------- */
  KD.renderInspector = function () {
    const root = $('#insp'); if (!root) return;
    const oldPanel = root.querySelector('.panel'); const scroll = oldPanel ? oldPanel.scrollTop : 0; const act = document.activeElement;
    const keep = act && root.contains(act) && !act.closest('.tabs') ? { p: pathOf(act, root), tag: act.tagName, s: act.selectionStart, e: act.selectionEnd } : null;
    KD.clear(root);
    const b = KD.selBtn();
    if (!b) { root.appendChild(emptyState()); root.scrollTop = 0; return; }
    root.appendChild(header(b));
    const err = S.err && S.err.bid === b.id ? S.err : null;
    if (err) root.appendChild(h('div', { class: 'note bad', role: 'alert' }, KD.ico('warn', 16), h('span', null, h('strong', null, 'Fehler: '), err.msg)));
    root.appendChild(tabs(b));
    const panel = h('div', { class: 'panel', role: 'tabpanel', id: 'panel-' + S.tab, 'aria-labelledby': 'tab-' + S.tab });
    if (S.tab === 'look') panel.appendChild(lookPanel(b, b.style, false));
    else if (S.tab === 'on') panel.appendChild(onPanel(b));
    else panel.appendChild(actPanel(b));
    root.appendChild(panel);
    root.appendChild(footer(b));
    panel.scrollTop = scroll;
    if (keep) { const el = byPath(root, keep.p); if (el && el.tagName === keep.tag) { el.focus({ preventScroll: true }); try { if (keep.s != null) el.setSelectionRange(keep.s, keep.e); } catch (e) { /* kein Textfeld */ } } }
  };

  function emptyState() {
    return h('div', { class: 'empty' }, KD.ico('app', 34),
      h('h2', null, 'Keine Taste ausgewählt'),
      h('p', null, 'Klicke in der Vorschau auf eine Taste, um sie zu bearbeiten, oder auf ein leeres Feld mit „+“, um eine neue Taste anzulegen.'),
      h('ul', { class: 'tips' },
        h('li', null, 'Ziehen verschiebt eine Taste; der Griff unten rechts ändert die Spannweite.'),
        h('li', null, 'Bild auf eine Taste ziehen setzt es als Bild – am Gerät als 16×16-Symbol.'),
        h('li', null, h('kbd', null, 'Alt'), ' + Pfeile verschiebt, ', h('kbd', null, 'Umschalt'), ' + Pfeile ändert die Größe.'),
        h('li', null, h('kbd', null, 'Strg'), '+', h('kbd', null, 'C'), ' / ', h('kbd', null, 'V'), ' kopiert und fügt Tasten ein.')),
      S.clip ? h('button', { class: 'btn', type: 'button', onclick: KD.pasteBtn }, KD.ico('paste', 15), 'Kopierte Taste einfügen') : null);
  }

  function header(b) {
    const pg = KD.page();
    const on = false; const s = b.style;
    const chip = h('div', { class: 'kchip', style: { background: '#' + (s.bg || '1E1E24'), color: '#' + (s.fg || 'FFFFFF') } }, s.icon && KD.GLYPHS[s.icon] ? KD.glyph(s.icon, 22) : h('span', null, (s.label || '?').slice(0, 2)));
    const num = (val, min, max, fn, label) => h('input', { type: 'number', min, max, value: val, 'aria-label': label, class: 'num', onchange: (e) => fn(+e.target.value) });
    const doSpan = (rs, cs) => {
      if (!(rs >= 1 && cs >= 1) || !KD.placeable(pg, [b.id], b.row, b.col, rs, cs)) { KD.toast('Die Spannweite passt dort nicht (Raster-Rand oder andere Taste).', 'err'); KD.refresh(); return; }
      KD.mutate(() => { b.rowSpan = rs; b.colSpan = cs; });
    };
    const preset = (cs, rs) => h('button', { type: 'button', class: 'btn tiny' + (b.colSpan === cs && b.rowSpan === rs ? ' is-on' : ''), disabled: !KD.placeable(pg, [b.id], b.row, b.col, rs, cs), 'aria-pressed': String(b.colSpan === cs && b.rowSpan === rs), title: cs + ' Spalte(n) breit, ' + rs + ' Zeile(n) hoch', onclick: () => doSpan(rs, cs) }, cs + '×' + rs);
    return h('div', { class: 'ins-head' },
      h('div', { class: 'ins-title' }, chip, h('div', { style: 'flex:1;min-width:0' }, h('h2', null, b.style.label || 'Taste'), h('div', { class: 'muted' }, 'Zeile ' + (b.row + 1) + ', Spalte ' + (b.col + 1))),
        h('button', { class: 'icon-btn', type: 'button', title: 'Schließen (Esc)', 'aria-label': 'Tastenbearbeitung schließen', onclick: KD.deselect }, KD.ico('x', 18))),
      h('div', { class: 'span-row' },
        h('span', { class: 'lbl' }, 'Spannweite'),
        h('div', { class: 'spanf' }, num(b.colSpan, 1, pg.cols, (v) => doSpan(b.rowSpan, v), 'Breite in Feldern'), h('span', null, '×'), num(b.rowSpan, 1, pg.rows, (v) => doSpan(v, b.colSpan), 'Höhe in Feldern')),
        h('div', { class: 'presets', role: 'group', 'aria-label': 'Spannweite wählen' }, preset(1, 1), preset(2, 1), preset(1, 2), preset(2, 2))));
  }

  function tabs(b) {
    const defs = [['look', 'Aussehen'], ['on', 'Zustand „an“'], ['act', 'Aktionen' + ((b.tap || []).length + (b.tapAlt || []).length ? ' (' + ((b.tap || []).length + (b.tapAlt || []).length) + ')' : '')]];
    const bar = h('div', { class: 'tabs', role: 'tablist', 'aria-label': 'Bereiche der Taste' });
    defs.forEach(([id, t]) => bar.appendChild(h('button', { type: 'button', role: 'tab', id: 'tab-' + id, 'aria-selected': String(S.tab === id), 'aria-controls': 'panel-' + id, tabindex: S.tab === id ? 0 : -1, class: S.tab === id ? 'on' : '',
      onclick: () => { S.tab = id; KD.renderInspector(); const pn = $('#insp .panel'); if (pn) pn.scrollTop = 0; const t2 = $('#tab-' + id); if (t2) t2.focus(); } }, t)));
    bar.addEventListener('keydown', (e) => {
      if (!['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(e.key)) return;
      e.preventDefault(); const i = defs.findIndex((d) => d[0] === S.tab);
      const n = e.key === 'Home' ? 0 : e.key === 'End' ? defs.length - 1 : (i + (e.key === 'ArrowRight' ? 1 : defs.length - 1)) % defs.length;
      S.tab = defs[n][0]; KD.renderInspector(); { const pn = $('#insp .panel'); if (pn) pn.scrollTop = 0; } $('#tab-' + S.tab).focus();
    });
    return bar;
  }

  function footer(b) {
    return h('div', { class: 'ins-foot' },
      h('button', { class: 'btn small', type: 'button', onclick: KD.copySel }, KD.ico('copy', 15), 'Kopieren'),
      h('button', { class: 'btn small', type: 'button', disabled: !S.clip, onclick: KD.pasteBtn }, KD.ico('paste', 15), 'Einfügen'),
      h('span', { class: 'sp' }),
      h('button', { class: 'btn small danger', type: 'button', onclick: KD.deleteSel }, KD.ico('trash', 15), 'Taste löschen'));
  }

  /* ---------- Aussehen ---------- */
  function p2hint(text) { return h('span', { class: 'p2h' }, h('i', null), text || 'Nur in der Vollansicht – am Gerät nicht möglich'); }

  function iconGrid(target, isOn) {
    const ids = (S.icons && S.icons.length ? S.icons : Object.keys(KD.GLYPHS));
    const grid = h('div', { class: 'iconsgrid', role: 'radiogroup', 'aria-label': 'Glyphe' });
    const cur = target.icon || '';
    const mk = (id, title, content) => h('button', { type: 'button', role: 'radio', 'aria-checked': String(cur === id), 'aria-label': title, title, class: 'ico-opt' + (cur === id ? ' sel' : ''),
      onclick: () => set(() => { target.icon = id; }, null, false) }, content);
    grid.appendChild(mk('', isOn ? 'Vom normalen Zustand erben' : 'Keine Glyphe', h('span', { class: 'none' }, isOn ? 'erben' : 'keine')));
    ids.forEach((id) => grid.appendChild(mk(id, KD.GLYPH_NAMES[id] || id, KD.GLYPHS[id] ? KD.glyph(id, 24) : h('span', { class: 'none' }, id))));
    grid.addEventListener('keydown', (e) => {
      if (!['ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown'].includes(e.key)) return;
      const items = [...grid.children]; const i = items.indexOf(document.activeElement); if (i < 0) return; e.preventDefault();
      const step = e.key === 'ArrowLeft' ? -1 : e.key === 'ArrowRight' ? 1 : e.key === 'ArrowUp' ? -6 : 6;
      const n = items[Math.max(0, Math.min(items.length - 1, i + step))]; n.focus();
    });
    return grid;
  }

  function imageField(target, isOn) {
    const file = h('input', { type: 'file', accept: 'image/png,image/jpeg,image/gif,image/svg+xml,.png,.jpg,.jpeg,.gif,.svg', class: 'vh', 'aria-label': 'Bilddatei wählen', tabindex: -1,
      onchange: async () => { const f = file.files[0]; if (!f) return; const id = await KD.uploadImage(f); if (id) KD.mutate(() => { target.image = id; }); } });
    const has = !!target.image, svg = has && KD.isSvg(target.image);
    /* Vorschau am Gerät: das echte 16×16-Sprite (GET /api/sprite), dreifach pixelgenau vergrößert. */
    const bgc = '#' + (KD.normHex(target.bg) || KD.normHex(KD.selBtn().style.bg) || '1E1E24');
    const dev = has ? h('div', { class: 'devprev', style: { background: bgc } },
      svg ? h('span', { class: 'dp-none', title: 'SVG am Gerät nicht möglich' }, KD.ico('warn', 18))
        : KD.spriteCanvas('asset', target.image, 48, 'dp-spr', (cv) => cv.replaceWith(h('span', { class: 'dp-none', title: 'Sprite nicht verfügbar' }, KD.ico('warn', 18))))) : null;
    return h('div', { class: 'field' }, h('span', { class: 'lbl' }, 'Bild'),
      h('div', { class: 'imgrow' },
        has ? h('div', { class: 'imgcol' }, h('img', { class: 'thumb', src: '/assets/' + encodeURIComponent(target.image), alt: 'Vorschau des Bildes (Vollansicht)' }), h('span', { class: 'cap' }, 'Vollansicht')) : h('div', { class: 'thumb empty' }, KD.ico('image', 20)),
        has ? h('div', { class: 'imgcol' }, dev, h('span', { class: 'cap' }, 'Am Gerät (16×16)')) : null,
        h('div', { class: 'imgbtns' },
          h('button', { type: 'button', class: 'btn small', onclick: () => file.click() }, KD.ico('upload', 15), has ? 'Ersetzen' : 'Hochladen'),
          has ? h('button', { type: 'button', class: 'btn small ghost', onclick: () => set(() => { target.image = ''; }, null, false) }, 'Entfernen') : null), file),
      svg ? h('div', { class: 'note warn', role: 'note' }, KD.ico('warn', 16), h('span', null, 'SVG-Bilder sind am Gerät nicht möglich, nur in der Vollansicht. Nimm für das Gerät ein PNG, JPG oder GIF.')) : null,
      h('span', { class: 'hint' }, 'PNG, JPG, SVG oder GIF bis 2 MB – oder Datei direkt auf die Taste ziehen. Am Gerät wird das Bild auf 16×16 Pixel und höchstens 15 Farben verkleinert (am besten ein einfaches, kontrastreiches Motiv); die Vollansicht zeigt es in voller Größe.'));
  }

  function fontPicker(s) {
    let q = '';
    const wrap = h('div', { class: 'fontpick' });
    const search = h('input', { type: 'search', placeholder: 'Schrift suchen …', 'aria-label': 'Schrift suchen', 'aria-controls': 'fontlist', autocomplete: 'off' });
    const list = h('div', { class: 'fontlist', id: 'fontlist', role: 'listbox', 'aria-label': 'Installierte Schriften' });
    const draw = () => {
      KD.clear(list);
      const items = [['', 'Systemschrift (Standard)']].concat(S.fonts.filter((f) => f.toLowerCase().includes(q.toLowerCase())).slice(0, 250).map((f) => [f, f]));
      if (items.length === 1 && q) list.appendChild(h('div', { class: 'muted pad' }, 'Keine passende Schrift gefunden.'));
      items.forEach(([val, name]) => list.appendChild(h('button', { type: 'button', role: 'option', 'aria-selected': String((s.font || '') === val), class: 'fopt' + ((s.font || '') === val ? ' sel' : ''), tabindex: (s.font || '') === val ? 0 : -1,
        style: { fontFamily: val ? KD.cssFont(val) : 'system-ui' }, onclick: () => KD.mutate(() => { s.font = val; }) }, name)));
    };
    search.addEventListener('input', () => { q = search.value; draw(); });
    search.addEventListener('keydown', (e) => { if (e.key === 'ArrowDown') { e.preventDefault(); const f = list.querySelector('.fopt'); if (f) f.focus(); } });
    list.addEventListener('keydown', (e) => {
      if (!['ArrowUp', 'ArrowDown'].includes(e.key)) return; e.preventDefault();
      const it = [...list.querySelectorAll('.fopt')]; const i = it.indexOf(document.activeElement);
      const n = it[Math.max(0, Math.min(it.length - 1, i + (e.key === 'ArrowDown' ? 1 : -1)))]; if (n) { n.focus(); n.scrollIntoView({ block: 'nearest' }); }
    });
    draw();
    wrap.appendChild(search); wrap.appendChild(list);
    wrap.appendChild(h('div', { class: 'fontprev', style: { fontFamily: s.font ? KD.cssFont(s.font) : 'system-ui', fontSize: Math.min(26, s.fontSize || 14) + 'px', fontWeight: s.bold ? '700' : '400' } }, (s.label || 'Beispiel') + ' · Aa Bb 0123 äöü'));
    setTimeout(() => { const sel = list.querySelector('.sel'); if (sel) list.scrollTop = Math.max(0, sel.offsetTop - 60); }, 0);
    return wrap;
  }

  function lookPanel(b, t, isOn) {
    const box = h('div', { class: 'form' });
    const base = b.style;
    box.appendChild(h('label', { class: 'field' }, h('span', { class: 'lbl' }, 'Label'),
      h('input', { type: 'text', value: t.label || '', 'data-focus': isOn ? 'labelon' : 'label', placeholder: isOn ? 'wie normal: ' + (base.label || '–') : 'Beschriftung', maxlength: '40',
        oninput: (e) => set(() => { t.label = e.target.value; }, 'label' + isOn + b.id) }),
      h('span', { class: 'hint' }, new RegExp(KD.TAGRE.source).test(t.label || '') ? 'Platzhalter werden live ersetzt (Systemwerte etwa alle 10 s). Am Gerät bis 40 Zeichen – passt es nicht, läuft es als Laufschrift (Aussehen → Laufschrift) oder wird gekürzt.' : 'Am Gerät werden die ersten 12 Zeichen gezeigt.' + (t.label && t.label.length > 12 ? ' Dieses Label wird gekürzt.' : ''))));
    box.appendChild(h('details', { class: 'tags' }, h('summary', null, 'Platzhalter (Zeilenumbruch, Live-Werte)'),
      h('ul', { class: 'small muted' }, ...[['{br}', 'Neue Zeile – bis zu 4 Zeilen, z. B. CPU {cpu}{br}RAM {ram}'], ['{cpu} {ram} {gpu}', 'Auslastung in %'], ['{volume}', 'Gesamtlautstärke'], ['{volume:Spotify.exe}', 'Lautstärke eines Programms'], ['{ha:sensor.temperatur}', 'Wert aus Home Assistant'], ['{uptime}', 'Laufzeit des OBS-Streams'], ['{timer} {timer:name}', 'Restzeit / Stoppuhr (Aktion „Timer“)'], ['{artist} {title} {song}', 'Spotify (Statusquelle „Spotify spielt“)'], ['{viewers}', 'Zuschauer (Twitch/YouTube)']].map(([c, d]) => h('li', null, h('code', null, c), ' – ', d)))));
    if (!isOn) {
      box.appendChild(KD.switchEl(base.showLabel !== false, (v) => set(() => { base.showLabel = v; }, null, false), 'Label anzeigen'));
      box.appendChild(KD.switchEl(!base.hideIcon, (v) => set(() => { if (v) delete base.hideIcon; else base.hideIcon = true; }, null, false), 'Symbol anzeigen'));
      const sp = base.scroll | 0;
      const rng = h('input', { type: 'range', min: 0, max: 120, step: 5, value: sp, 'aria-label': 'Laufschrift-Tempo' });
      const out = h('span', { class: 'unit' }, sp ? sp + ' px/s' : 'aus');
      rng.addEventListener('input', () => { const v = +rng.value; out.textContent = v ? v + ' px/s' : 'aus'; set(() => { if (v) base.scroll = v; else delete base.scroll; }, 'scroll' + b.id); });
      box.appendChild(KD.fieldDiv('Laufschrift', h('div', { class: 'slrow' }, rng, out), 'Passt der Text nicht in die Taste, läuft er mit diesem Tempo durch (in großer Schrift). „aus“ = Text wird verkleinert oder gekürzt.'));
    }
    if (isOn) {
      const im = t.iconMode || '';
      box.appendChild(KD.fieldDiv('Symbol im Zustand „an“', KD.segmented([['', 'Wie normal'], ['show', 'Anzeigen'], ['hide', 'Ausblenden']], im, (v) => set(() => { if (v) t.iconMode = v; else delete t.iconMode; }, null, false), 'Symbol im Zustand an'),
        'Z. B. bei Spotify: normal mit Symbol, beim Abspielen nur der Titel.'));
    }
    if (isOn ? KD.iconShown(b, true) : !base.hideIcon) {
      box.appendChild(KD.fieldDiv('Glyphe', iconGrid(t, isOn), 'Am Gerät: eingebautes 16×16-Symbol. Ein eigenes Bild ersetzt es.'));
      box.appendChild(imageField(t, isOn));
    }
    box.appendChild(KD.colorField({ label: 'Hintergrund', value: t.bg || '', allowEmpty: isOn, inherit: base.bg, onChange: (v) => set(() => { t.bg = v; }, 'bg' + isOn + b.id) }));
    box.appendChild(KD.colorField({ label: 'Textfarbe', value: t.fg || '', allowEmpty: isOn, inherit: base.fg, onChange: (v) => set(() => { t.fg = v; }, 'fg' + isOn + b.id) }));
    const bg = KD.normHex(t.bg || base.bg), fg = KD.normHex(t.fg || base.fg);
    if (bg && fg) { const c = KD.contrast(bg, fg); if (c < 3) box.appendChild(h('div', { class: 'note warn', role: 'note' }, KD.ico('warn', 16), h('span', null, 'Geringer Kontrast (' + c.toFixed(1).replace('.', ',') + ' : 1) – Text könnte schwer lesbar sein.'))); }
    if (isOn) return box;

    box.appendChild(h('div', { class: 'sep' }, h('span', null, 'Form & Schrift'), p2hint('Nur in der Vollansicht – am Gerät nicht möglich (eigene Schriften, Formen, Rahmen)')));
    box.appendChild(KD.fieldDiv('Form', KD.segmented([['rounded', 'Abgerundet'], ['square', 'Eckig'], ['circle', 'Kreis'], ['pill', 'Pille']], base.shape || 'rounded', (v) => set(() => { base.shape = v; }, null, false), 'Form')));
    const rad = h('input', { type: 'range', min: 0, max: 40, value: base.radius != null ? base.radius : 12, 'aria-label': 'Radius', disabled: (base.shape || 'rounded') !== 'rounded' });
    const radn = h('input', { type: 'number', class: 'num', min: 0, max: 40, value: base.radius != null ? base.radius : 12, 'aria-label': 'Radius in Pixeln', disabled: (base.shape || 'rounded') !== 'rounded' });
    const upd = (v, src) => { v = Math.max(0, Math.min(40, +v || 0)); if (src !== rad) rad.value = v; if (src !== radn) radn.value = v; set(() => { base.radius = v; }, 'radius' + b.id); };
    rad.addEventListener('input', () => upd(rad.value, rad)); radn.addEventListener('input', () => upd(radn.value, radn));
    box.appendChild(KD.fieldDiv('Eckenradius', h('div', { class: 'slrow' }, rad, radn, h('span', { class: 'unit' }, 'px')), (base.shape || 'rounded') !== 'rounded' ? 'Der Radius gilt nur für „Abgerundet“.' : null));
    box.appendChild(KD.fieldDiv('Schrift', fontPicker(base)));
    const fs = h('input', { type: 'range', min: 8, max: 40, value: base.fontSize || 14, 'aria-label': 'Schriftgröße' });
    const fsn = h('input', { type: 'number', class: 'num', min: 8, max: 40, value: base.fontSize || 14, 'aria-label': 'Schriftgröße in Pixeln' });
    const updf = (v, src) => { v = Math.max(8, Math.min(40, +v || 14)); if (src !== fs) fs.value = v; if (src !== fsn) fsn.value = v; set(() => { base.fontSize = v; }, 'fs' + b.id); };
    fs.addEventListener('input', () => updf(fs.value, fs)); fsn.addEventListener('input', () => updf(fsn.value, fsn));
    box.appendChild(KD.fieldDiv('Schriftgröße', h('div', { class: 'slrow' }, fs, fsn, h('span', { class: 'unit' }, 'px'))));
    box.appendChild(KD.switchEl(!!base.bold, (v) => set(() => { base.bold = v; }, null, false), 'Fett'));
    box.appendChild(KD.colorField({ label: 'Rahmen', value: base.border || '', allowEmpty: true, emptyLabel: 'kein Rahmen', inherit: 'FFFFFF', onChange: (v) => set(() => { base.border = v; }, 'border' + b.id) }));
    return box;
  }

  /* ---------- Zustand „an“ ---------- */
  function onPanel(b) {
    const box = h('div', { class: 'form' });
    const src = b.status || ''; const kind = src.includes(':') ? src.slice(0, src.indexOf(':')) : src; const arg = src.includes(':') ? src.slice(src.indexOf(':') + 1) : '';
    const kinds = [['', 'Keine (nur Aussehen)'], ['mic.muted', 'Mikrofon stumm'], ['obs.streaming', 'OBS streamt'], ['obs.recording', 'OBS nimmt auf'], ['obs.scene', 'OBS-Szene aktiv'], ['ha.on', 'Home-Assistant-Entität an'], ['twitch.live', 'Twitch-Kanal ist live'], ['youtube.live', 'YouTube-Kanal ist live'], ['spotify.playing', 'Spotify spielt'], ['timer.running', 'Timer läuft'], ['toggle', 'Interner Umschalter']];
    const sel = h('select', { 'aria-label': 'Statusquelle', onchange: (e) => { const v = e.target.value; set(() => { b.status = v === 'obs.scene' ? 'obs.scene:' + (S.scenes[0] || '') : v === 'ha.on' ? 'ha.on:' + ((S.entities[0] || {}).id || '') : v === 'twitch.live' ? 'twitch.live:' : v === 'youtube.live' ? 'youtube.live:' : v; if (v === 'spotify.playing') { b.on = b.on || {}; if (!b.on.label) b.on.label = '{artist} | {title}'; if (!b.on.bg) b.on.bg = '1DB954'; if (!b.style.icon && !b.style.image) b.style.icon = 'music'; if (!b.style.label) b.style.label = 'Spotify'; if (!b.style.scroll) b.style.scroll = 40; } if (v === 'twitch.live') liveDefaults(b, 'Twitch', '9146FF'); if (v === 'youtube.live') liveDefaults(b, 'YouTube', 'FF0033'); }, null, false); } },
      kinds.map(([v, t]) => h('option', { value: v, selected: v === kind }, t)));
    box.appendChild(KD.field('Statusquelle', sel, 'Woran erkennt die App, dass die Taste „an“ ist?'));
    if (kind === 'obs.scene') box.appendChild(pickOrText('Szene', arg, S.scenes.map((s) => [s, s]), (v) => set(() => { b.status = 'obs.scene:' + v; }, 'st' + b.id), 'OBS ist aus oder nicht verbunden – Name von Hand eintragen.'));
    if (kind === 'ha.on') box.appendChild(pickOrText('Entität', arg, S.entities.map((e) => [e.id, (e.name || e.id) + ' (' + e.id + ')']), (v) => set(() => { b.status = 'ha.on:' + v; }, 'st' + b.id), 'Home Assistant ist aus oder nicht verbunden – Entitäts-ID von Hand eintragen.'));
    if (kind === 'spotify.playing') {
      const sp = S.status && S.status.spotify;
      const o = b.on || (b.on = {});
      const two = (o.label || '').includes('{br}');
      const artist = /\{artist\}/.test(o.label || '');
      const apply = (tw, ar) => set(() => {
        b.on = b.on || {};
        delete b.on.label2;
        b.on.label = tw && ar ? '{artist}{br}{title}' : ar ? '{artist} | {title}' : '{title}';
        if (!b.style.scroll) b.style.scroll = 40;
      }, null, false);
      box.appendChild(KD.fieldDiv('Anzeige', KD.segmented([['one', 'Eine Zeile'], ['two', 'Zwei Zeilen']], two ? 'two' : 'one', (v) => apply(v === 'two', artist), 'Anzeige des Titels'), two ? 'Oben Künstler, unten Titel.' : 'Künstler | Titel in einer Zeile. Zu lang? Dann läuft der Text durch (Tempo unter „Aussehen“ → Laufschrift).'));
      box.appendChild(KD.switchEl(artist, (v) => apply(two, v), 'Künstler anzeigen'));
      box.appendChild(KD.switchEl(!b.style.hideIcon, (v) => set(() => { if (v) delete b.style.hideIcon; else b.style.hideIcon = true; }, null, false), 'Symbol anzeigen, wenn nichts läuft'));
      box.appendChild(KD.switchEl(KD.iconShown(b, true), (v) => set(() => { b.on = b.on || {}; b.on.iconMode = v ? 'show' : 'hide'; }, null, false), 'Symbol anzeigen, während ein Lied läuft'));
      const smart = (b.tap || []).length === 1 && b.tap[0].type === 'spotify';
      if (!smart) box.appendChild(h('button', { type: 'button', class: 'btn ghost', onclick: () => set(() => { b.tap = [{ type: 'spotify' }]; if (!b.style.label || b.style.label === 'Neu') b.style.label = 'Spotify'; if (!b.style.icon && !b.style.image) b.style.icon = 'music'; }, null, false) }, KD.ico('plus', 14), 'Beim Tippen: Spotify öffnen, wenn zu – sonst Play/Pause'));
      box.appendChild(h('div', { class: 'note', role: 'note' }, KD.ico('info', 16), h('span', null, 'Die App liest den laufenden Titel aus der Spotify-App für Windows (alle 2 s). Platzhalter im Label: {artist}, {title}, {song}. ' + (sp && sp.song ? 'Gerade: ' + sp.song : 'Gerade läuft nichts.'))));

    }
    if (kind === 'youtube.live') {
      const st = ((S.status && S.status.youtube && S.status.youtube.streams) || {})[arg];
      const inp = h('input', { type: 'text', value: arg, placeholder: 'https://www.youtube.com/@kanalname', spellcheck: 'false', 'aria-label': 'YouTube-Kanal oder Link',
        onchange: (e) => { const c = ytChannel(e.target.value); if (!c && e.target.value.trim()) { KD.toast('Das ist kein gültiger YouTube-Kanal (Link mit @Name oder /channel/UC…).', 'err'); return; } e.target.value = c; set(() => { b.status = 'youtube.live:' + c; if (c && (!b.style.label || b.style.label === 'YouTube')) b.style.label = c.startsWith('@') ? c.slice(1) : 'YouTube'; }, null, false); } });
      box.appendChild(KD.field('YouTube-Kanal', inp, 'Kanal-Link einfügen (youtube.com/@Name). ' + (!arg ? '' : !st ? 'Status wird nach dem Speichern abgefragt (alle 60 s).' : st.live ? 'Gerade live: ' + st.viewers + ' Zuschauer.' : 'Gerade offline.') + ' Im Label wird {viewers} durch die Zuschauerzahl ersetzt.'));
      if (arg && !(b.tap || []).length) box.appendChild(h('button', { type: 'button', class: 'btn ghost', onclick: () => set(() => { b.tap = [{ type: 'url', url: 'https://www.youtube.com/' + (arg.startsWith('@') ? arg : 'channel/' + arg) + '/live' }]; }, null, false) }, KD.ico('plus', 14), 'Beim Tippen den Stream im Browser öffnen'));
    }
    if (kind === 'twitch.live') {
      const st = ((S.status && S.status.twitch && S.status.twitch.streams) || {})[arg];
      const inp = h('input', { type: 'text', value: arg, placeholder: 'https://www.twitch.tv/kanalname', spellcheck: 'false', 'aria-label': 'Twitch-Kanal oder Link',
        onchange: (e) => { const l = twitchLogin(e.target.value); if (!l && e.target.value.trim()) { KD.toast('Das ist kein gültiger Twitch-Kanal oder Link.', 'err'); return; } e.target.value = l; set(() => { b.status = 'twitch.live:' + l; if (l && (!b.style.label || b.style.label === 'Twitch')) b.style.label = l; }, null, false); } });
      box.appendChild(KD.field('Twitch-Kanal', inp, 'Link oder Kanalname einfügen. ' + (!arg ? '' : !st ? 'Status wird nach dem Speichern abgefragt (alle 60 s).' : st.live ? 'Gerade live: ' + st.viewers + ' Zuschauer.' : 'Gerade offline.') + ' Im Label wird {viewers} durch die Zuschauerzahl ersetzt.'));
      if (arg && !(b.tap || []).length) box.appendChild(h('button', { type: 'button', class: 'btn ghost', onclick: () => set(() => { b.tap = [{ type: 'url', url: 'https://www.twitch.tv/' + arg }]; }, null, false) }, KD.ico('plus', 14), 'Beim Tippen den Kanal im Browser öffnen'));
    }
    box.appendChild(KD.field('Modus', h('select', { onchange: (e) => set(() => { b.mode = e.target.value; if (b.mode === 'toggle' && !b.status) b.status = 'toggle'; }, null, false) },
      [['normal', 'Normal – immer dieselbe Aktion'], ['toggle', 'Umschalten – abwechselnd „Aktion“ und „Gegenaktion“']].map(([v, t]) => h('option', { value: v, selected: (b.mode || 'normal') === v }, t))),
      b.mode === 'toggle' ? 'Zustand „an“ = zuletzt wurde die erste Aktionsliste ausgeführt. Die zweite Liste findest du unter „Aktionen“.' : null));
    box.appendChild(KD.switchEl(!!b.confirm, (v) => set(() => { if (v) b.confirm = true; else delete b.confirm; }, null, false), 'Bestätigung nötig (zweiter Tipp binnen 2 s)'));
    box.appendChild(h('div', { class: 'sep' }, h('span', null, 'Aussehen im Zustand „an“'), h('span', { class: 'muted small' }, 'Leere Felder erben vom normalen Zustand')));
    box.appendChild(lookPanel(b, b.on, true));
    return box;
  }
  const REMOTE_OK = new Set(['hotkey', 'text', 'launch', 'url', 'media', 'mic.toggle', 'mic.mute', 'mic.unmute', 'volume', 'focus', 'folder', 'spotify', 'run', 'obs.scene', 'obs.stream', 'obs.record', 'obs.source', 'obs.replay', 'obs.vcam', 'obs.studio', 'obs.mute', 'http']);
  /* Startmenü-Apps (auch Microsoft Store) auswählen */
  async function pickApp(onPick) {
    let list = [], msg = '';
    try { const r = await KD.api('GET', '/api/apps'); list = r.apps || []; msg = r.msg || ''; } catch (e) { msg = e.message; }
    const q = h('input', { type: 'search', placeholder: 'Suchen, z. B. Spotify', 'aria-label': 'App suchen' });
    const ul = h('div', { class: 'applist', role: 'listbox', style: 'max-height:50vh;overflow:auto' });
    let close = null;
    const paint = () => {
      KD.clear(ul); const t = q.value.trim().toLowerCase();
      const hits = list.filter((x) => !t || x.name.toLowerCase().includes(t)).slice(0, 200);
      if (!hits.length) ul.appendChild(h('p', { class: 'muted small' }, msg || 'Nichts gefunden.'));
      hits.forEach((x) => ul.appendChild(h('button', { type: 'button', class: 'btn ghost', style: 'display:block;width:100%;text-align:left', role: 'option', onclick: () => { onPick(x); if (close) close(); } }, x.name)));
    };
    q.addEventListener('input', paint); paint();
    const p = KD.modal({ title: 'App auswählen', body: h('div', { class: 'form' }, q, ul), actions: [{ label: 'Abbrechen', value: 'close' }] });
    close = () => { const d = ul.closest('.dialog'); const x = d && d.querySelector('.dialog-head .icon-btn'); if (x) x.click(); };
    setTimeout(() => q.focus(), 50);
    return p;
  }

  function withReload(field, onReload, title) {
    const t = title || 'Aus OBS neu laden';
    const btn = h('button', { class: 'btn tiny', type: 'button', title: t, 'aria-label': t, onclick: onReload }, KD.ico('refresh', 13), 'Neu laden');
    return h('div', { class: 'row', style: 'align-items:flex-start;gap:6px' }, h('div', { style: 'flex:1;min-width:0' }, field), h('div', { style: 'padding-top:24px' }, btn));
  }
  async function loadRunning(force) {
    if (S.runningBusy || (!force && S.running && Date.now() - S.running.t < 15000)) return;
    S.runningBusy = true;
    try { const r = await KD.api('GET', '/api/running'); S.running = { audio: r.audio || [], windows: r.windows || [], t: Date.now() }; } catch (e) { S.running = { audio: [], windows: [], t: Date.now() }; }
    S.runningBusy = false;
    if (S.cfg) KD.renderInspector();
  }
  async function loadInputs(force) {
    if (!force && S.inputs !== undefined) return;
    S.inputs = [];
    try { const r = await KD.api('GET', '/api/obs/inputs'); S.inputs = r.inputs || []; } catch (e) { /* bleibt leer */ }
    if (S.cfg) KD.renderInspector();
  }
  async function loadSources(scene, force) {
    S.sources = S.sources || {};
    if (!force && S.sources[scene] !== undefined) return;
    S.sources[scene] = [];
    try { const r = await KD.api('GET', '/api/obs/sources?scene=' + encodeURIComponent(scene)); S.sources[scene] = r.sources || []; } catch (e) { /* bleibt leer */ }
    if (S.cfg) KD.renderInspector();
  }

  /* Twitch: Link oder Name → Kanalname (wie twitch.ParseLogin) */
  function twitchLogin(v) {
    v = String(v || '').trim().replace(/^@/, ''); const i = v.toLowerCase().indexOf('twitch.tv/');
    if (i >= 0) v = v.slice(i + 10).split(/[/?#]/)[0];
    v = v.toLowerCase(); return /^[a-z0-9_]{3,25}$/.test(v) ? v : '';
  }
  /* YouTube: Link oder Handle → @handle bzw. Kanal-ID (wie youtube.ParseChannel) */
  function ytChannel(v) {
    v = String(v || '').trim(); const i = v.toLowerCase().indexOf('youtube.com/');
    if (i >= 0) { const parts = v.slice(i + 12).split(/[?#]/)[0].replace(/^\/+|\/+$/g, '').split('/'); v = parts[0].startsWith('@') ? parts[0] : parts[0] === 'channel' ? (parts[1] || '') : ''; }
    try { v = decodeURIComponent(v); } catch (e) { return ''; }
    if (/^UC[A-Za-z0-9_-]{22}$/.test(v)) return v;
    if (v && !v.startsWith('@')) v = '@' + v;
    return /^@[A-Za-z0-9._-]{3,30}$/.test(v) ? v : '';
  }
  function liveDefaults(b, name, color) {
    b.on = b.on || {};
    if (!b.on.label) b.on.label = '{viewers}';
    if (!b.on.bg) b.on.bg = color;
    if (!b.style.icon && !b.style.image) b.style.icon = 'live';
    if (!b.style.label) b.style.label = name;
  }
  function pickOrText(label, value, opts, onChange, emptyHint) {
    if (opts.length) {
      const has = opts.some((o) => o[0] === value);
      return KD.field(label, h('select', { onchange: (e) => onChange(e.target.value) }, [!has ? h('option', { value, selected: true }, (value || '– wählen –') + (value ? ' (nicht gefunden)' : '')) : null].concat(opts.map(([v, t]) => h('option', { value: v, selected: v === value }, t)))));
    }
    return KD.field(label, h('input', { type: 'text', value: value || '', oninput: (e) => onChange(e.target.value) }), emptyHint);
  }

  /* ---------- Aktionen ---------- */
  let addMenuFor = null;
  function actPanel(b) {
    const box = h('div', { class: 'form' });
    box.appendChild(h('div', { class: 'testrow' },
      h('button', { class: 'btn primary', type: 'button', disabled: !(b.tap || []).length && !(b.tapAlt || []).length, onclick: () => KD.testPress(b) }, KD.ico('play', 15), 'Jetzt testen'),
      h('span', { class: 'muted small' }, KD.isDirty() ? 'Speichert vorher automatisch.' : 'Führt die Taste am PC aus.')));
    box.appendChild(actList(b, 'tap', b.mode === 'toggle' ? 'Beim Tippen (Zustand wird „an“)' : 'Beim Tippen'));
    if (b.mode === 'toggle') box.appendChild(actList(b, 'tapAlt', 'Beim nächsten Tippen (Zustand wird „aus“)'));
    else box.appendChild(h('div', { class: 'note', role: 'note' }, KD.ico('info', 16), h('span', null, 'Für zwei abwechselnde Aktionen stelle den Modus unter „Zustand ‚an‘“ auf „Umschalten“.')));
    return box;
  }

  function actList(b, key, title) {
    if (!b[key]) b[key] = [];
    const list = b[key];
    const wrap = h('section', { class: 'actlist', 'aria-label': title });
    wrap.appendChild(h('div', { class: 'al-head' }, h('h3', null, title), h('span', { class: 'muted small' }, list.length + (list.length === 1 ? ' Aktion' : ' Aktionen') + (list.length > 1 ? ' – nacheinander' : ''))));
    if (!list.length) wrap.appendChild(h('div', { class: 'al-empty' }, 'Noch keine Aktion. Füge unten eine hinzu.'));
    list.forEach((a, i) => wrap.appendChild(actCard(b, key, list, a, i)));
    // Hinzufügen
    const menuId = b.id + key; const open = addMenuFor === menuId;
    const btn = h('button', { class: 'btn', type: 'button', 'aria-haspopup': 'menu', 'aria-expanded': String(open), onclick: (e) => { e.stopPropagation(); addMenuFor = open ? null : menuId; KD.renderInspector(); if (!open) setTimeout(() => { const f = $('.addmenu button'); if (f) f.focus(); }, 0); } }, KD.ico('plus', 15), 'Aktion hinzufügen');
    const addWrap = h('div', { class: 'addwrap' }, btn);
    if (open) {
      const menu = h('div', { class: 'addmenu', role: 'menu', 'aria-label': 'Aktionskategorien' });
      CATS.forEach((c) => {
        menu.appendChild(h('div', { class: 'cat', role: 'presentation' }, c));
        Object.keys(ACT).filter((t) => ACT[t].cat === c).forEach((t) => menu.appendChild(h('button', { type: 'button', role: 'menuitem', onclick: () => {
          addMenuFor = null; let idx;
          KD.mutate(() => { b[key].push(Object.assign({ type: t }, KD.clone(ACT[t].def), t === 'profile' ? { to: (S.cfg.profiles.find((p) => p.id !== KD.prof().id) || S.cfg.profiles[0]).id } : {})); idx = b[key].length - 1; });
          setTimeout(() => { const cards = document.querySelectorAll('#insp [data-list="' + key + '"] .acard'); const c2 = cards[idx]; if (c2) { c2.scrollIntoView({ block: 'nearest' }); const f = c2.querySelector('input,select,textarea,button.rec'); if (f) f.focus(); } }, 20);
        } }, KD.ico(ACT[t].icon, 16), ACT[t].name)));
      });
      menu.addEventListener('keydown', (e) => {
        const items = [...menu.querySelectorAll('button')]; const i = items.indexOf(document.activeElement);
        if (e.key === 'ArrowDown') { e.preventDefault(); items[(i + 1) % items.length].focus(); }
        else if (e.key === 'ArrowUp') { e.preventDefault(); items[(i + items.length - 1) % items.length].focus(); }
        else if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); addMenuFor = null; KD.renderInspector(); setTimeout(() => { const bb = $('#insp [aria-haspopup="menu"]'); if (bb) bb.focus(); }, 0); }
      });
      addWrap.appendChild(menu);
    }
    wrap.appendChild(addWrap);
    wrap.setAttribute('data-list', key);
    return wrap;
  }
  document.addEventListener('click', (e) => { if (addMenuFor && !e.target.closest('.addwrap')) { addMenuFor = null; KD.renderInspector(); } });

  let dragFrom = null;
  function actCard(b, key, list, a, i) {
    const d = ACT[a.type];
    const card = h('div', { class: 'acard' + (!d ? ' unknown' : ''), 'data-i': i });
    const err = S.err && S.err.bid === b.id && new RegExp('\\.' + key + '\\[' + i + '\\]').test(S.err.rest);
    if (err) card.classList.add('has-err');
    const move = (to) => { if (to < 0 || to >= list.length) return; KD.mutate(() => { const [m] = list.splice(i, 1); list.splice(to, 0, m); }); };
    const grip = h('span', { class: 'grip', title: 'Zum Sortieren ziehen' }, KD.ico('grip', 16));
    grip.addEventListener('pointerdown', () => { card.draggable = true; });
    card.addEventListener('dragstart', (e) => { dragFrom = { key, i }; e.dataTransfer.setData('text/x-kd-act', key + ':' + i); e.dataTransfer.effectAllowed = 'move'; card.classList.add('dragging'); });
    card.addEventListener('dragend', () => { card.draggable = false; card.classList.remove('dragging'); document.querySelectorAll('.acard.drop-before,.acard.drop-after').forEach((x) => x.classList.remove('drop-before', 'drop-after')); });
    card.addEventListener('dragover', (e) => { if (!dragFrom || dragFrom.key !== key) return; e.preventDefault(); const r = card.getBoundingClientRect(); const bef = e.clientY < r.top + r.height / 2;
      document.querySelectorAll('.acard.drop-before,.acard.drop-after').forEach((x) => x.classList.remove('drop-before', 'drop-after')); card.classList.add(bef ? 'drop-before' : 'drop-after'); });
    card.addEventListener('drop', (e) => { if (!dragFrom || dragFrom.key !== key) return; e.preventDefault(); const r = card.getBoundingClientRect(); let to = i + (e.clientY < r.top + r.height / 2 ? 0 : 1); const from = dragFrom.i; dragFrom = null;
      if (to === from || to === from + 1) return; KD.mutate(() => { const [m] = list.splice(from, 1); list.splice(to > from ? to - 1 : to, 0, m); }); });
    const typeSel = h('select', { class: 'atype', 'aria-label': 'Aktionstyp ' + (i + 1), onchange: (e) => { const t = e.target.value; KD.mutate(() => { list[i] = Object.assign({ type: t }, KD.clone(ACT[t].def)); }); } },
      CATS.map((c) => h('optgroup', { label: c }, Object.keys(ACT).filter((t) => ACT[t].cat === c).map((t) => h('option', { value: t, selected: t === a.type }, ACT[t].name))))
        .concat(!d ? [h('option', { value: a.type, selected: true }, 'Unbekannt: ' + a.type)] : []));
    card.appendChild(h('div', { class: 'ac-head' }, grip, h('span', { class: 'anum' }, String(i + 1)), typeSel,
      h('span', { class: 'ac-tools' },
        h('button', { class: 'icon-btn sm', type: 'button', title: 'Nach oben', 'aria-label': 'Aktion ' + (i + 1) + ' nach oben', disabled: i === 0, onclick: () => move(i - 1) }, KD.ico('up', 15)),
        h('button', { class: 'icon-btn sm', type: 'button', title: 'Nach unten', 'aria-label': 'Aktion ' + (i + 1) + ' nach unten', disabled: i === list.length - 1, onclick: () => move(i + 1) }, KD.ico('down', 15)),
        h('button', { class: 'icon-btn sm', type: 'button', title: 'Duplizieren', 'aria-label': 'Aktion ' + (i + 1) + ' duplizieren', onclick: () => KD.mutate(() => { list.splice(i + 1, 0, KD.clone(a)); }) }, KD.ico('dup', 15)),
        h('button', { class: 'icon-btn sm danger-t', type: 'button', title: 'Entfernen', 'aria-label': 'Aktion ' + (i + 1) + ' entfernen', onclick: () => KD.mutate(() => { list.splice(i, 1); }) }, KD.ico('trash', 15)))));
    const body = h('div', { class: 'ac-body' });
    if (!d) body.appendChild(h('pre', { class: 'raw' }, JSON.stringify(a, null, 2)));
    else d.f.forEach((f) => { if (!f.when || f.when(a)) body.appendChild(actField(a, f, b, key, i)); });
    // Ausführen auf: Standard des Profils, dieser PC, ein gekoppelter PC oder mehrere gleichzeitig
    if ((S.cfg.pcs || []).length && REMOTE_OK.has(a.type)) body.appendChild(pcPicker(a));
    if (d && !d.f.length) body.appendChild(h('div', { class: 'muted small' }, 'Keine weiteren Angaben nötig.'));
    card.appendChild(body);
    return card;
  }

  // Name eines Ziels ("local"/"" = dieser PC)
  function pcName(id) { if (!id || id === 'local') return 'Dieser PC'; const p = (S.cfg.pcs || []).find((x) => x.id === id); return p ? p.name : id; }
  function pcPicker(a) {
    const pr = S.cfg.profiles[S.pi] || {};
    const multi = Array.isArray(a.pcs) && a.pcs.length > 0;
    const cur = multi ? '__multi' : (a.pc || '');
    const sel = h('select', { 'aria-label': 'Ausführen auf', onchange: (e) => {
      const v = e.target.value;
      KD.mutate(() => {
        delete a.pc; delete a.pcs;
        if (v === '__multi') a.pcs = ['local', ...(S.cfg.pcs || []).map((p) => p.id)];
        else if (v) a.pc = v;
      });
    } },
      h('option', { value: '', selected: cur === '' }, 'Standard des Profils (' + pcName(pr.pc) + ')'),
      h('option', { value: 'local', selected: cur === 'local' }, 'Diesem PC'),
      ...(S.cfg.pcs || []).map((p) => h('option', { value: p.id, selected: cur === p.id }, p.name)),
      h('option', { value: '__multi', selected: cur === '__multi' }, 'Mehreren PCs gleichzeitig …'));
    if (!multi) return KD.field('Ausführen auf', sel, cur === '' ? 'Folgt dem Standard-PC des Profils (oben neben dem Profil einstellbar).' : null);
    const all = ['local', ...(S.cfg.pcs || []).map((p) => p.id)];
    const boxes = h('div', { class: 'pc-multi' }, all.map((id) => KD.switchEl(a.pcs.includes(id), (on) => KD.mutate(() => {
      const next = all.filter((x) => (x === id ? on : a.pcs.includes(x)));
      if (!next.length) { KD.toast('Mindestens einen PC auswählen', 'warn'); return; }
      a.pcs = next;
    }), pcName(id))));
    return KD.fieldDiv('Ausführen auf', h('div', null, sel, boxes), 'Läuft auf allen gewählten PCs gleichzeitig – z. B. dasselbe Programm überall starten. Bei „Programm starten“ muss der Pfad auf jedem PC gleich sein.');
  }

  function actField(a, f, b, key, i) {
    const k = f.k; const sk = 'a' + b.id + key + i + k; const lbl = f.l || 'Tastenkombination';
    const upd = (v) => set(() => { a[k] = v; }, sk);
    switch (f.t) {
      case 'text': return KD.field(lbl, h('input', { type: 'text', value: a[k] || '', placeholder: f.ph || '', oninput: (e) => upd(e.target.value) }));
      case 'app': {
        const inp = h('input', { type: 'text', value: a[k] || '', placeholder: f.ph || '', oninput: (e) => set(() => { a[k] = e.target.value; delete a.name; }, sk) });
        const pick = h('button', { class: 'btn small', type: 'button', onclick: () => pickApp(async (app) => {
          inp.value = app.path;
          const prev = a.name; const lab = b.style.label || '';
          // Name übernehmen, solange das Label leer, „Neu“ oder der Name der vorher gewählten App ist
          const takeLabel = !lab || lab === 'Neu' || (prev && lab === prev.slice(0, 12));
          KD.mutate(() => { a[k] = app.path; a.name = app.name; if (takeLabel) b.style.label = app.name.slice(0, 12); });
          if (b.style.image && !prev) return; // eigenes Bild behalten
          try { const r = await KD.api('POST', '/api/appicon', { path: app.path }); if (r.image) { KD.mutate(() => { b.style.image = r.image; }); KD.toast('Name und Symbol von „' + app.name + '“ übernommen', 'ok'); } }
          catch (e) { /* ohne Symbol weiter */ }
        }) }, KD.ico('search', 14), 'App auswählen …');
        return KD.field(lbl, h('div', { class: 'row' }, inp, pick), a.name ? 'App: ' + a.name : 'Auch Microsoft-Store-Apps wie Spotify: „App auswählen …“');
      }
      case 'folder': {
        // Ordnername als Label und das Ordner-Symbol übernehmen (wenn nicht selbst geändert)
        const fname = (p) => (String(p || '').replace(/[\\/]+$/, '').split(/[\\/]/).pop() || String(p || '')).slice(0, 12);
        const take = (p) => {
          const prev = fname(a[k]); const lab = b.style.label || '';
          set(() => {
            a[k] = p;
            if (!lab || lab === 'Neu' || lab === prev) b.style.label = fname(p);
            if (!b.style.icon && !b.style.image) b.style.icon = 'folder';
          }, sk);
        };
        const inp = h('input', { type: 'text', value: a[k] || '', placeholder: f.ph || '', spellcheck: 'false', oninput: (e) => take(e.target.value.trim()) });
        const pick = h('button', { class: 'btn small', type: 'button', onclick: async (e) => {
          const bt = e.currentTarget; bt.disabled = true;
          KD.toast('Das Auswahlfenster öffnet sich auf dem PC …');
          try { const r = await KD.api('POST', '/api/pickfolder', { start: a[k] || '' }); if (r.path) { inp.value = r.path; take(r.path); KD.renderInspector(); } }
          catch (err) { KD.toast(err.message, 'err'); }
          bt.disabled = false;
        } }, KD.ico('folder', 14), 'Ordner wählen …');
        return KD.field(lbl, h('div', { class: 'row' }, inp, pick), 'Pfad eintragen oder „Ordner wählen …“. Die Taste bekommt das Ordner-Symbol und den Ordnernamen.');
      }
      case 'area': return KD.field(lbl, h('textarea', { rows: 3, placeholder: f.ph || '', oninput: (e) => upd(e.target.value) }, a[k] || ''));
      case 'num': return KD.field(lbl, h('input', { type: 'number', min: f.min, max: f.max, step: f.step || 1, value: a[k] != null ? a[k] : '', oninput: (e) => upd(Math.max(f.min, Math.min(f.max, parseInt(e.target.value || '0', 10) || 0))) }), f.max ? 'Höchstens ' + f.max + ' ' + (f.u || 'ms') : null);
      case 'bool': return KD.switchEl(!!a[k], (v) => set(() => { a[k] = v; }, null, false), lbl);
      case 'select': return KD.field(lbl, h('select', { onchange: (e) => upd(e.target.value) }, f.o.map(([v, t]) => h('option', { value: v, selected: a[k] === v }, t))));
      case 'scene': return withReload(pickOrText(lbl, a[k] || '', S.scenes.map((s) => [s, s]), (v) => { upd(v); if (a.type === 'obs.source') KD.renderInspector(); }, 'OBS nicht verbunden – Name von Hand eintragen oder OBS starten und neu laden.'), () => KD.reloadLists());
      case 'source': {
        const sc = a.scene || ''; const list = (S.sources || {})[sc];
        if (sc && list === undefined && S.scenes.length) loadSources(sc);
        return withReload(pickOrText(lbl, a[k] || '', (list || []).map((x) => [x, x]), upd, sc ? 'Quellen werden geladen oder OBS ist nicht verbunden – Name von Hand eintragen.' : 'Erst eine Szene wählen.'), () => { if (sc) loadSources(sc, true); });
      }
      case 'proc': {
        if (!S.running || Date.now() - S.running.t > 15000) loadRunning();
        const r = S.running || {}; const first = (f.src === 'audio' ? r.audio : r.windows) || [], other = (f.src === 'audio' ? r.windows : []) || [];
        const id = 'dl-' + sk.replace(/[^a-z0-9]/gi, '');
        const dl = h('datalist', { id }, ...first.map((n) => h('option', { value: n }, f.src === 'audio' ? 'spielt gerade Ton' : 'geöffnet')), ...other.filter((n) => !first.includes(n)).map((n) => h('option', { value: n }, 'geöffnet')));
        const inp = h('input', { type: 'text', list: id, value: a[k] || '', placeholder: f.ph || '', spellcheck: 'false', autocomplete: 'off', oninput: (e) => upd(e.target.value.trim()) });
        const chips = h('div', { class: 'chips' }, ...first.slice(0, 8).map((n) => h('button', { type: 'button', class: 'chip pick' + (a[k] === n ? ' sel' : ''), onclick: () => { inp.value = n; upd(n); KD.renderInspector(); } }, n)));
        const hint = !S.running ? 'Lade laufende Programme …' : first.length ? (f.src === 'audio' ? 'Vorschläge: Programme, die gerade Ton abspielen (wie im Windows-Lautstärkemixer). Auch Programme, die gerade still sind, kannst du eintippen.' : 'Vorschläge: geöffnete Programme.') : (f.src === 'audio' ? 'Gerade spielt kein Programm Ton ab – Namen eintippen (z. B. Spotify.exe) oder „Neu laden“, wenn es läuft.' : 'Keine Programme gefunden – Namen eintippen.');
        return withReload(h('div', { class: 'field' }, h('span', { class: 'lbl' }, lbl), inp, dl, first.length ? chips : null, h('span', { class: 'hint' }, hint)), () => loadRunning(true), 'Laufende Programme neu laden');
      }
      case 'input': {
        if (S.inputs === undefined && S.scenes.length) loadInputs();
        return withReload(pickOrText(lbl, a[k] || '', (S.inputs || []).map((x) => [x, x]), upd, 'OBS nicht verbunden – Namen des Eingangs aus dem OBS-Mixer eintragen (z. B. Mic/Aux).'), () => loadInputs(true));
      }
      case 'entity': return pickOrText(lbl, a[k] || '', S.entities.map((e) => [e.id, (e.name || e.id) + ' (' + e.id + ')']), upd, 'Home Assistant ist aus oder nicht verbunden – Entitäts-ID von Hand eintragen.');
      case 'page': {
        const pgs = KD.prof().pages; const fixed = [['next', 'Nächste Seite'], ['prev', 'Vorherige Seite'], ['home', 'Erste Seite']];
        const has = fixed.some((x) => x[0] === a[k]) || pgs.some((p) => p.id === a[k]);
        return KD.field(lbl, h('select', { onchange: (e) => upd(e.target.value) }, fixed.map(([v, t]) => h('option', { value: v, selected: a[k] === v }, t))
          .concat(pgs.map((p, n) => h('option', { value: p.id, selected: a[k] === p.id }, 'Seite ' + (n + 1) + ': ' + p.name))).concat(!has ? [h('option', { value: a[k], selected: true }, a[k] + ' (unbekannt)')] : [])));
      }
      case 'profile': return KD.field(lbl, h('select', { onchange: (e) => upd(e.target.value) }, S.cfg.profiles.map((p) => h('option', { value: p.id, selected: a[k] === p.id }, p.name)).concat(S.cfg.profiles.some((p) => p.id === a[k]) ? [] : [h('option', { value: a[k] || '', selected: true }, a[k] ? a[k] + ' (unbekannt)' : '– wählen –')])));
      case 'json': {
        const ta = h('textarea', { rows: 3, spellcheck: 'false', class: 'mono', placeholder: '{"brightness": 200}' }, a[k] && Object.keys(a[k]).length ? JSON.stringify(a[k], null, 2) : '');
        const bad = h('span', { class: 'hint bad-t', role: 'alert' });
        ta.addEventListener('input', () => { const t = ta.value.trim(); if (!t) { bad.textContent = ''; return upd({}); } try { const o = JSON.parse(t); if (typeof o !== 'object' || Array.isArray(o) || !o) throw 0; bad.textContent = ''; upd(o); } catch (e) { bad.textContent = 'Kein gültiges JSON-Objekt – noch nicht übernommen.'; } });
        return h('label', { class: 'field' }, h('span', { class: 'lbl' }, lbl), ta, bad);
      }
      case 'headers': return headersField(a, k, lbl, sk);
      case 'hotkey': return hotkeyField(a, k, upd);
    }
    return null;
  }

  function headersField(a, k, lbl, sk) {
    if (!a[k] || typeof a[k] !== 'object') a[k] = {};
    const rows = Object.entries(a[k]); const box = h('div', { class: 'field' }, h('span', { class: 'lbl' }, lbl));
    const commit = () => { const o = {}; box.querySelectorAll('.hrow').forEach((r) => { const kk = r.children[0].value.trim(); if (kk) o[kk] = r.children[1].value; }); set(() => { a[k] = o; }, sk); };
    rows.forEach(([hk, hv]) => box.appendChild(h('div', { class: 'hrow' }, h('input', { type: 'text', value: hk, placeholder: 'Name', 'aria-label': 'Kopfzeile Name', oninput: commit }), h('input', { type: 'text', value: hv, placeholder: 'Wert', 'aria-label': 'Kopfzeile Wert', oninput: commit }),
      h('button', { class: 'icon-btn sm', type: 'button', 'aria-label': 'Kopfzeile entfernen', onclick: () => set(() => { delete a[k][hk]; }, null, false) }, KD.ico('x', 14)))));
    box.appendChild(h('button', { class: 'btn small ghost', type: 'button', onclick: () => set(() => { let n = 'X-Header', c = 1; while (a[k][n] !== undefined) n = 'X-Header-' + c++; a[k][n] = ''; }, null, false) }, KD.ico('plus', 14), 'Kopfzeile hinzufügen'));
    return box;
  }

  function hotkeyField(a, k, upd) {
    const inp = h('input', { type: 'text', value: a[k] || '', placeholder: 'z. B. ctrl+shift+m', spellcheck: 'false', 'aria-label': 'Tastenkombination', oninput: (e) => { upd(e.target.value.trim().toLowerCase()); caps.replaceWith((caps = KD.keycaps(inp.value))); } });
    let caps = KD.keycaps(a[k]);
    let rec = false;
    const btn = h('button', { class: 'btn small rec', type: 'button', 'aria-pressed': 'false' }, KD.ico('key', 15), 'Kombination aufnehmen');
    const stop = () => { rec = false; btn.classList.remove('recording'); btn.setAttribute('aria-pressed', 'false'); btn.replaceChildren(KD.ico('key', 15), document.createTextNode('Kombination aufnehmen')); window.removeEventListener('keydown', onKey, true); };
    const onKey = (e) => {
      e.preventDefault(); e.stopImmediatePropagation();
      if (e.key === 'Escape' && !e.ctrlKey && !e.altKey && !e.shiftKey && !e.metaKey) { stop(); return; }
      const c = KD.comboFromEvent(e); if (!c) return;
      inp.value = c; upd(c); caps.replaceWith((caps = KD.keycaps(c))); stop(); KD.toast('Aufgenommen: ' + c);
    };
    btn.addEventListener('click', () => {
      if (rec) { stop(); return; }
      rec = true; btn.classList.add('recording'); btn.setAttribute('aria-pressed', 'true'); btn.replaceChildren(KD.ico('key', 15), document.createTextNode('Drücke jetzt die Tasten … (Esc bricht ab)'));
      window.addEventListener('keydown', onKey, true);
    });
    btn.addEventListener('blur', () => { if (rec) stop(); });
    return h('div', { class: 'field' }, h('span', { class: 'lbl' }, 'Tastenkombination'), h('div', { class: 'hkrow' }, inp, btn), caps,
      h('span', { class: 'hint' }, 'Schreibweise: ctrl, alt, shift, win plus Taste, z. B. ctrl+shift+m, f13, win+d.'));
  }
})();
