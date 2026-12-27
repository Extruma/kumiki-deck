/* Kumiki Deck – Kern der Oberfläche: Zustand, Kopfzeile, Seitenleiste, Geräte-Vorschau.
   Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE. */
(function () {
  'use strict';
  const KD = window.KD;
  const h = KD.h;
  const $ = (s, r) => (r || document).querySelector(s);

  /* Geräte-Geometrie (PROTOCOL.md §6): 480x320, Statusleiste 28, Rand 8, Abstand 8. */
  const G = { W: 480, H: 320, BAR: 28, GX: 8, GY: 32, GW: 464, GH: 268, GAP: 8, BEZEL: 26 };
  // Ausrichtung: quer (Halterung) 480×320 oder hochkant 320×480
  KD.geom = function () {
    const p = !!(S.cfg && S.cfg.general && S.cfg.general.portrait);
    G.W = p ? 320 : 480; G.H = p ? 480 : 320; G.GW = G.W - 16; G.GH = G.H - G.GY - 20;
  };
  KD.G = G;
  const cellW = (cols) => { KD.geom(); return (G.GW - (cols - 1) * G.GAP) / cols; };
  const cellH = (rows) => { KD.geom(); return (G.GH - (rows - 1) * G.GAP) / rows; };
  KD.cellW = cellW; KD.cellH = cellH;

  const S = (KD.S = {
    cfg: null, saved: null, savedJson: '', pi: 0, gi: 0, sel: null, tab: 'look',
    mode: localStorage.getItem('kd.mode') === 'full' ? 'full' : 'device',
    stateView: 'off', status: null, model: null, fonts: [], icons: [], scenes: [], entities: [],
    err: null, saving: false, undo: [], redo: [], clip: null, lastKey: '', lastKeyT: 0, offline: false, scale: 1
  });

  /* ---------- Zugriff ---------- */
  const prof = () => S.cfg.profiles[S.pi];
  const page = () => prof().pages[S.gi];
  const btnById = (id) => (page().buttons || []).find((b) => b.id === id);
  const selBtn = () => (S.sel ? btnById(S.sel) : null);
  KD.prof = prof; KD.page = page; KD.selBtn = selBtn; KD.btnById = btnById;
  const isDirty = () => !!S.cfg && JSON.stringify(S.cfg) !== S.savedJson;
  KD.isDirty = isDirty;

  /* ---------- Undo / Redo ---------- */
  const snapshot = () => ({ json: JSON.stringify(S.cfg), pi: S.pi, gi: S.gi, sel: S.sel });
  function pushUndo(key) {
    const now = Date.now();
    if (key && key === S.lastKey && now - S.lastKeyT < 1200) { S.lastKeyT = now; return; }
    S.lastKey = key || ''; S.lastKeyT = now;
    S.undo.push(snapshot()); if (S.undo.length > 100) S.undo.shift();
    S.redo = [];
  }
  function restore(s) {
    S.cfg = JSON.parse(s.json); S.pi = Math.min(s.pi, S.cfg.profiles.length - 1); S.gi = Math.min(s.gi, prof().pages.length - 1);
    S.sel = s.sel && btnById(s.sel) ? s.sel : null; S.err = null; S.lastKey = ''; renderAll();
  }
  KD.undo = () => { if (!S.undo.length) return; S.redo.push(snapshot()); restore(S.undo.pop()); };
  KD.redo = () => { if (!S.redo.length) return; S.undo.push(snapshot()); restore(S.redo.pop()); };

  /** Änderung am Editor-Zustand. o.soft: Inspektor nicht neu aufbauen (Tippen in Feldern). o.key: Zusammenfassen. */
  KD.mutate = function (fn, o) {
    o = o || {};
    pushUndo(o.key);
    fn();
    if (S.err) { S.err = null; renderBanner(); }
    if (o.soft) { renderSide(); renderStage(); updateHeaderState(); } else renderAll();
  };
  KD.refresh = () => renderAll();
  // Fokus vorher lösen: sonst stellt renderStage den Fokus auf der Taste wieder her und wählt sie erneut aus
  KD.deselect = () => { if (!S.sel) return; S.sel = null; if (document.activeElement && document.activeElement.blur) document.activeElement.blur(); renderAll(); };

  /* ---------- Auswahl ---------- */
  KD.select = function (id, tab) {
    S.sel = id; if (tab) S.tab = tab;
    markSelection(); KD.renderInspector(); updateHeaderState();
  };

  /* ---------- Geometrie / Platzierung ---------- */
  function placeable(pg, ignore, r, c, rs, cs) {
    if (r < 0 || c < 0 || rs < 1 || cs < 1 || r + rs > pg.rows || c + cs > pg.cols) return false;
    return !(pg.buttons || []).some((b) => !ignore.includes(b.id) && r < b.row + b.rowSpan && r + rs > b.row && c < b.col + b.colSpan && c + cs > b.col);
  }
  function freeSpot(pg, rs, cs) {
    for (let r = 0; r < pg.rows; r++) for (let c = 0; c < pg.cols; c++) if (placeable(pg, [], r, c, rs, cs)) return [r, c];
    return null;
  }
  const covered = (pg) => { const m = {}; (pg.buttons || []).forEach((b) => { for (let r = b.row; r < b.row + b.rowSpan; r++) for (let c = b.col; c < b.col + b.colSpan; c++) m[r + ',' + c] = b; }); return m; };
  KD.placeable = placeable;

  function newButton(pg, r, c) {
    const t = S.cfg.theme || {};
    return { id: KD.uid('b', pg.buttons.map((b) => b.id)), row: r, col: c, rowSpan: 1, colSpan: 1,
      style: { label: 'Neu', icon: '', bg: t.bg || '1E1E24', fg: t.fg || 'FFFFFF', image: '', shape: 'rounded', radius: t.radius != null ? t.radius : 12,
        font: t.font && t.font !== 'Segoe UI' && S.fonts.includes(t.font) ? t.font : '' /* Segoe UI = Systemschrift unter Windows */, fontSize: 14, bold: false, border: '', showLabel: true },
      on: { label: '', icon: '', bg: '', fg: '', image: '' }, status: '', mode: 'normal', tap: [], tapAlt: [] };
  }
  /* Vorlagen (Tour, Hilfe): fertige Tasten auf der aktuellen Seite anlegen */
  const PRESETS = {
    spotify: (b) => { b.style.label = 'Spotify'; b.style.icon = 'music'; b.style.bg = '1DB954'; b.style.fg = 'FFFFFF'; b.style.scroll = 40; b.status = 'spotify.playing';
      b.on = { label: '{artist}{br}{title}', icon: '', bg: '191414', fg: 'FFFFFF', image: '', iconMode: 'hide' }; b.tap = [{ type: 'spotify' }]; },
    playpause: (b) => { b.style.label = 'Play/Pause'; b.style.icon = 'play'; b.tap = [{ type: 'media', key: 'playpause' }]; },
  };
  KD.addPreset = function (kind) {
    const pg = page(); const spot = freeSpot(pg, 1, 1);
    if (!spot) { KD.toast('Auf dieser Seite ist kein Feld mehr frei – lege eine neue Seite an oder lösche eine Taste.', 'err'); return null; }
    let id;
    KD.mutate(() => { const b = newButton(pg, spot[0], spot[1]); PRESETS[kind](b); pg.buttons.push(b); id = b.id; S.sel = id; S.tab = 'act'; });
    return id;
  };
  function addButtonAt(r, c, imageId) {
    let id;
    KD.mutate(() => { const b = newButton(page(), r, c); if (imageId) b.style.image = imageId; page().buttons.push(b); id = b.id; S.sel = id; S.tab = 'look'; });
    setTimeout(() => { const i = $('#insp [data-focus="label"]'); if (i) { i.focus(); i.select(); } }, 30);
    return id;
  }
  function deleteSel() {
    const b = selBtn(); if (!b) return;
    KD.mutate(() => { page().buttons = page().buttons.filter((x) => x.id !== b.id); S.sel = null; });
    KD.toast('Taste gelöscht – Strg+Z macht es rückgängig');
  }
  function copySel() { const b = selBtn(); if (!b) return; S.clip = KD.clone(b); KD.toast('Taste kopiert'); updateHeaderState(); KD.renderInspector(); }
  function pasteBtn() {
    if (!S.clip) return;
    const pg = page(), tgt = selBtn();
    if (tgt) {
      /* In die gewählte Taste einfügen (z. B. eine gerade per Klick angelegte leere Taste):
         Position bleibt, Inhalt und – wenn Platz ist – Größe kommen aus der Zwischenablage. */
      const fits = (rs, cs) => tgt.row + rs <= pg.rows && tgt.col + cs <= pg.cols && !pg.buttons.some((o) => o !== tgt &&
        o.row < tgt.row + rs && tgt.row < o.row + o.rowSpan && o.col < tgt.col + cs && tgt.col < o.col + o.colSpan);
      const blank = (!tgt.style.label || tgt.style.label === 'Neu') && !tgt.style.icon && !tgt.style.image && !(tgt.tap || []).length;
      KD.mutate(() => {
        const keep = { id: tgt.id, row: tgt.row, col: tgt.col, rowSpan: tgt.rowSpan, colSpan: tgt.colSpan };
        const c = KD.clone(S.clip);
        Object.keys(tgt).forEach((k) => delete tgt[k]);
        Object.assign(tgt, c, keep);
        if (fits(c.rowSpan, c.colSpan)) { tgt.rowSpan = c.rowSpan; tgt.colSpan = c.colSpan; }
        S.sel = tgt.id;
      });
      KD.toast(blank ? 'Taste eingefügt' : 'In die gewählte Taste eingefügt – Rückgängig mit Strg+Z', 'ok');
      return;
    }
    let spot = freeSpot(pg, S.clip.rowSpan, S.clip.colSpan), one = false;
    if (!spot) { spot = freeSpot(pg, 1, 1); one = true; }
    if (!spot) { KD.toast('Kein freier Platz auf der Seite – wähle eine Taste aus, um sie zu ersetzen.', 'err'); return; }
    KD.mutate(() => { const b = KD.clone(S.clip); b.id = KD.uid('b', pg.buttons.map((x) => x.id)); b.row = spot[0]; b.col = spot[1]; if (one) { b.rowSpan = 1; b.colSpan = 1; } pg.buttons.push(b); S.sel = b.id; });
    KD.toast('Taste eingefügt', 'ok');
  }
  KD.copySel = copySel; KD.pasteBtn = pasteBtn; KD.deleteSel = deleteSel;

  /* ---------- Bild-Upload ---------- */
  KD.uploadImage = async function (file) {
    if (!file) return null;
    if (!/^image\/(png|jpeg|gif|svg\+xml)$/.test(file.type) && !/\.(png|jpe?g|gif|svg)$/i.test(file.name)) { KD.toast('Nur PNG, JPG, SVG oder GIF.', 'err'); return null; }
    if (file.size > 2 * 1024 * 1024) { KD.toast('Das Bild ist größer als 2 MB.', 'err'); return null; }
    const fd = new FormData(); fd.append('file', file, file.name);
    try { const r = await KD.api('POST', '/api/assets', fd); return r.id; }
    catch (e) { KD.toast('Upload fehlgeschlagen: ' + e.message, 'err'); return null; }
  };

  /* ---------- Taste testen ---------- */
  KD.testPress = async function (b) {
    if (isDirty()) { const ok = await save(); if (!ok) return; }
    try {
      const r = await KD.api('POST', '/api/press', { profile: prof().id, page: page().id, button: b.id });
      KD.toast(r.ok ? 'Taste ausgeführt' + (r.msg ? ': ' + r.msg : '') : (r.msg || 'Aktion meldet einen Fehler'), r.ok ? 'ok' : 'err');
    } catch (e) { KD.toast('Test fehlgeschlagen: ' + e.message, 'err'); }
  };

  /* ---------- Speichern ---------- */
  function parseErrPath(path) {
    const m = /^profiles\[(\d+)\](?:\.pages\[(\d+)\])?(?:\.buttons\[(\d+)\])?(.*)$/.exec(path || '');
    if (!m) return { pi: null, gi: null, bi: null, rest: path || '' };
    return { pi: +m[1], gi: m[2] != null ? +m[2] : null, bi: m[3] != null ? +m[3] : null, rest: m[4] || '' };
  }
  function locateError(e) {
    const p = parseErrPath(e.path);
    const err = { msg: e.message, path: e.path || '', pi: p.pi, gi: p.gi, bid: null, rest: p.rest };
    if (p.pi != null && S.cfg.profiles[p.pi]) {
      const pr = S.cfg.profiles[p.pi];
      if (p.gi != null && pr.pages[p.gi] && p.bi != null && pr.pages[p.gi].buttons[p.bi]) err.bid = pr.pages[p.gi].buttons[p.bi].id;
    }
    return err;
  }
  function gotoError() {
    const e = S.err; if (!e) return;
    if (e.pi == null) { KD.openSettings(/integrations|theme|device|ui|general/.test(e.path) ? 'general' : 'general'); return; }
    S.pi = e.pi; S.gi = e.gi != null ? e.gi : 0; S.sel = e.bid;
    if (e.bid && /tap/.test(e.rest)) S.tab = e.rest.includes('tapAlt') ? 'act' : 'act';
    else if (e.bid && /\.on\b/.test(e.rest)) S.tab = 'on';
    else if (e.bid && /style/.test(e.rest)) S.tab = 'look';
    renderAll();
  }
  async function save() {
    if (S.saving) return false;
    S.saving = true; updateHeaderState();
    const sent = JSON.stringify(S.cfg);
    try {
      const res = await KD.api('PUT', '/api/config', S.cfg);
      S.saved = res; S.savedJson = JSON.stringify(res);
      if (JSON.stringify(S.cfg) === sent) { S.cfg = KD.clone(res); S.savedJson = JSON.stringify(S.cfg); }
      S.err = null; KD.toast('Gespeichert', 'ok');
      S.saving = false; renderAll(); return true;
    } catch (e) {
      S.saving = false;
      if (e.path) { S.err = locateError(e); gotoError(); }
      else { S.err = { msg: e.message, path: '', pi: null, gi: null, bid: null, rest: '' }; }
      renderBanner(); updateHeaderState();
      KD.toast('Nicht gespeichert: ' + e.message, 'err');
      return false;
    }
  }
  KD.save = save;
  KD.fixFirewall = async function (btn) {
    if (btn) btn.disabled = true;
    KD.toast('Windows fragt gleich nach Administratorrechten – bitte mit „Ja“ bestätigen.');
    try { const r = await KD.api('POST', '/api/firewall/fix', {}); if (S.status) S.status.firewall = r.firewall; KD.toast(r.firewall === 'ok' ? 'Firewall-Freigabe eingerichtet – der Kumiki kann den PC jetzt erreichen.' : 'Freigabe eingerichtet.', 'ok'); renderBanner(); }
    catch (e) { KD.toast(e.message, 'err'); }
    if (btn) btn.disabled = false;
  };
  function renderBanner() {
    const b = $('#banner'); KD.clear(b);
    const link = S.status && S.status.link;
    if (link) {
      b.appendChild(h('div', { class: 'banner ' + (link.online ? 'info' : 'err'), role: link.online ? 'note' : 'alert' }, KD.ico(link.online ? 'monitor' : 'warn', 18),
        h('span', { class: 'bmsg' }, link.online ? h('span', null, 'Du bearbeitest die Decks vom Haupt-PC ', h('strong', null, link.name), ' – Änderungen gelten für alle gekoppelten PCs.')
          : h('span', null, h('strong', null, 'Haupt-PC „' + link.name + '“ nicht erreichbar. '), 'Die Decks liegen dort – ist er an und läuft Kumiki Deck?'))));
    }
    if (S.status && S.status.firewall === 'blocked' && !S.fwHidden) {
      b.appendChild(h('div', { class: 'banner err fw', role: 'alert' }, KD.ico('warn', 18),
        h('span', { class: 'bmsg' }, h('strong', null, 'Die Windows-Firewall blockiert Kumiki Deck. '), 'Der Kumiki kann diesen PC deshalb nicht erreichen (z. B. weil beim ersten Start „Abbrechen“ gewählt wurde). Mit einem Klick wird die Sperre aufgehoben und der Zugriff aus dem Heimnetz erlaubt.'),
        h('button', { class: 'btn small primary', type: 'button', onclick: (e) => KD.fixFirewall(e.currentTarget) }, 'Jetzt zulassen'),
        h('button', { class: 'icon-btn', type: 'button', 'aria-label': 'Hinweis schließen', onclick: () => { S.fwHidden = true; renderBanner(); } }, KD.ico('x', 16))));
    }
    if (S.offline) {
      b.appendChild(h('div', { class: 'banner err', role: 'alert' }, KD.ico('warn', 18), h('span', null, 'Keine Verbindung zur App. Deine Änderungen bleiben hier erhalten, gespeichert wird erst, wenn die App wieder läuft.')));
    }
    if (S.err) {
      const e = S.err; let where = '';
      if (e.pi != null) { const pr = S.cfg.profiles[e.pi]; const pg = pr && e.gi != null ? pr.pages[e.gi] : null; where = [pr && pr.name, pg && pg.name].filter(Boolean).join(' › '); }
      b.appendChild(h('div', { class: 'banner err', role: 'alert' }, KD.ico('warn', 18),
        h('span', { class: 'bmsg' }, h('strong', null, 'Speichern nicht möglich: '), e.msg, where ? h('span', { class: 'muted' }, '  (' + where + ')') : null),
        h('button', { class: 'btn small', type: 'button', onclick: () => (e.pi != null ? gotoError() : KD.openSettings('general')) }, e.pi != null ? 'Zur Stelle springen' : 'Einstellungen öffnen'),
        h('button', { class: 'icon-btn', type: 'button', 'aria-label': 'Hinweis schließen', onclick: () => { S.err = null; renderBanner(); renderAll(); } }, KD.ico('x', 16))));
    }
  }

  /* PC-Namen: 'local' = Haupt-PC (an dem die Kumikis hängen) */
  KD.pcName = function (id) {
    const link = S.status && S.status.link;
    if (!id || id === 'local') return link ? link.name + ' (Haupt-PC)' : 'Dieser PC';
    const p = (S.cfg.pcs || []).find((x) => x.id === id); const n = p ? p.name : id;
    return link && link.self === id ? n + ' (dieser PC)' : n;
  };

  /* ---------- Kopfzeile ---------- */
  /* Kumikis: Haupt-Kumiki (activeProfile) und weitere (je eigenes Profil) */
  function kumikiList() {
    const ks = S.cfg.kumikis || [];
    return [{ id: '', name: ks.length ? 'Haupt-Kumiki' : 'Kumiki', profile: S.cfg.activeProfile }, ...ks.map((k) => ({ id: k.id, name: k.name, profile: k.profile || S.cfg.activeProfile, k }))];
  }
  function curKumiki() { const l = kumikiList(); return l.find((k) => k.id === (S.ki || '')) || l[0]; }
  async function showOnKumiki() {
    const k = curKumiki(); const id = prof().id;
    if (!k.id) { KD.mutate(() => { S.cfg.activeProfile = id; }); return; }
    try {
      const d = Object.assign({}, k.k, { profile: id, pass: k.k.pass ? KD.MASK : '' });
      const c = await KD.api('POST', '/api/kumikis', d);
      S.cfg.kumikis = KD.clone(c.kumikis || []); if (S.saved) { S.saved.kumikis = KD.clone(S.cfg.kumikis); S.savedJson = JSON.stringify(S.saved); }
      KD.toast('„' + k.name + '“ zeigt jetzt „' + prof().name + '“', 'ok'); renderAll();
    } catch (e) { KD.toast(e.message, 'err'); }
  }
  async function editProfile() {
    const pr = prof(); const pcs = S.cfg.pcs || [];
    const nm = h('input', { type: 'text', value: pr.name, maxlength: 40, 'aria-label': 'Name des Profils', 'data-autofocus': '1' });
    const pc = h('select', { 'aria-label': 'Standard-PC' },
      h('option', { value: '', selected: !pr.pc }, KD.pcName('local')),
      ...pcs.map((p) => h('option', { value: p.id, selected: pr.pc === p.id }, KD.pcName(p.id))));
    const body = h('div', { style: 'display:grid;gap:14px' }, KD.field('Name', nm),
      pcs.length ? KD.field('Standard-PC', pc, 'Hier laufen die Tasten dieses Profils, bei denen unter „Ausführen auf“ „Standard des Profils“ steht. Jede Taste kann davon abweichen.') : null);
    const r = await KD.modal({ title: 'Profil „' + pr.name + '“', body, actions: [{ label: 'Abbrechen', value: null }, { label: 'Übernehmen', kind: 'primary', value: 'ok' }] });
    if (r !== 'ok') return;
    KD.mutate(() => { const n = nm.value.trim(); if (n) pr.name = n; if (pc.value) pr.pc = pc.value; else delete pr.pc; });
  }
  function renderProfileBox() {
    const box = $('#profileBox'); KD.clear(box);
    const kl = kumikiList();
    if (kl.length > 1) {
      const ksel = h('select', { id: 'kumSel', 'aria-label': 'Kumiki', title: 'Welcher Kumiki? Zeigt das Deck, das dieser Kumiki gerade anzeigt.', onchange: () => {
        S.ki = ksel.value; const k = curKumiki(); const i = S.cfg.profiles.findIndex((p) => p.id === k.profile);
        if (i >= 0) { S.pi = i; S.gi = 0; S.sel = null; } renderAll();
      } }, kl.map((k) => h('option', { value: k.id, selected: k.id === (S.ki || '') }, k.name)));
      box.appendChild(h('label', { class: 'plabel vis', for: 'kumSel' }, 'Kumiki'));
      box.appendChild(ksel);
    }
    const shownOn = (id) => kl.filter((k) => k.profile === id).map((k) => k.name);
    const sel = h('select', { id: 'profSel', 'aria-label': 'Profil', onchange: () => { S.pi = +sel.value; S.gi = 0; S.sel = null; renderAll(); } },
      S.cfg.profiles.map((p, i) => { const on = shownOn(p.id); return h('option', { value: i, selected: i === S.pi }, p.name + (on.length ? '  ·  ' + (kl.length > 1 ? 'auf ' + on.join(', ') : 'aktiv') : '')); }));
    const kc = curKumiki(); const isActive = prof().id === kc.profile;
    box.appendChild(h('label', { class: 'plabel vis', for: 'profSel' }, 'Profil'));
    box.appendChild(sel);
    const btn = (icon, label, fn, dis) => h('button', { class: 'icon-btn', type: 'button', title: label, 'aria-label': label, onclick: fn, disabled: dis }, KD.ico(icon, 17));
    box.appendChild(btn('plus', 'Neues Profil', async () => {
      const n = await KD.askText('Neues Profil', 'Name des Profils', '', 'z. B. OBS Studio'); if (!n) return;
      KD.mutate(() => { const id = slugId(n); S.cfg.profiles.push({ id, name: n, match: [], pages: [{ id: 'p1', name: 'Seite 1', rows: S.cfg.general && S.cfg.general.portrait ? 4 : 2, cols: S.cfg.general && S.cfg.general.portrait ? 2 : 4, buttons: [] }] }); S.pi = S.cfg.profiles.length - 1; S.gi = 0; S.sel = null; });
    }));
    box.appendChild(btn('edit', 'Profil-Einstellungen (Name, Standard-PC)', editProfile));
    box.appendChild(btn('trash', 'Profil löschen', async () => {
      if (S.cfg.profiles.length < 2) return;
      if (!(await KD.confirm('Profil löschen?', 'Das Profil „' + prof().name + '“ mit allen Seiten und Tasten wird entfernt.', 'Löschen', true))) return;
      KD.mutate(() => { const gone = prof().id; S.cfg.profiles.splice(S.pi, 1); S.pi = Math.max(0, S.pi - 1); S.gi = 0; S.sel = null; if (S.cfg.activeProfile === gone) S.cfg.activeProfile = S.cfg.profiles[0].id; });
    }, S.cfg.profiles.length < 2));
    box.appendChild(h('button', { class: 'btn small ghost' + (prof().match && prof().match.length ? ' is-on' : ''), type: 'button', title: 'Prozess-Zuordnung: Programme, bei denen dieses Profil automatisch aktiv wird' + (prof().match && prof().match.length ? ' (' + prof().match.length + ')' : ''), 'aria-label': 'Prozess-Zuordnung bearbeiten', onclick: editMatch },
      KD.ico('proc', 16), prof().match && prof().match.length ? String(prof().match.length) : null));
    box.appendChild(h('button', { class: 'btn small ghost' + (isActive ? ' is-on' : ''), type: 'button', 'aria-pressed': String(isActive), disabled: isActive,
      title: isActive ? 'Dieses Profil zeigt „' + kc.name + '“ gerade' : 'Dieses Profil auf „' + kc.name + '“ anzeigen', onclick: showOnKumiki },
      KD.ico('devplay', 16), h('span', { class: 'vis' }, isActive ? 'Aktiv' : 'Aktivieren')));
  }
  function slugId(name) {
    let base = name.toLowerCase().replace(/ä/g, 'ae').replace(/ö/g, 'oe').replace(/ü/g, 'ue').replace(/ß/g, 'ss').replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '') || 'profil';
    let id = base, n = 2; const used = S.cfg.profiles.map((p) => p.id);
    while (used.includes(id)) id = base + '-' + n++;
    return id;
  }
  async function editMatch() {
    let list = (prof().match || []).slice();
    const chips = h('div', { class: 'chips', 'aria-live': 'polite' });
    const inp = h('input', { type: 'text', placeholder: 'obs64.exe', 'aria-label': 'Prozessname', 'data-autofocus': '1' });
    const draw = () => { KD.clear(chips); if (!list.length) chips.appendChild(h('span', { class: 'muted' }, 'Keine Zuordnung – das Profil wird nur manuell gewählt.'));
      list.forEach((p, i) => chips.appendChild(h('span', { class: 'chip' }, p, h('button', { type: 'button', 'aria-label': p + ' entfernen', onclick: () => { list.splice(i, 1); draw(); } }, KD.ico('x', 12))))); };
    const add = () => { inp.value.split(',').map((s) => s.trim()).filter(Boolean).forEach((s) => { if (!list.includes(s)) list.push(s); }); inp.value = ''; draw(); };
    inp.addEventListener('keydown', (e) => { if (e.key === 'Enter' || e.key === ',') { e.preventDefault(); e.stopPropagation(); add(); } });
    draw();
    const body = h('div', null, h('p', { class: 'dlg-text' }, 'Ist eines dieser Programme im Vordergrund, wird dieses Profil automatisch aktiv (nur Windows).'),
      h('div', { class: 'row' }, inp, h('button', { class: 'btn', type: 'button', onclick: add }, 'Hinzufügen')), chips);
    const r = await KD.modal({ title: 'Prozess-Zuordnung für „' + prof().name + '“', body, actions: [{ label: 'Abbrechen', value: null }, { label: 'Übernehmen', kind: 'primary', value: 'ok', onClick: () => { add(); } }] });
    if (r === 'ok') KD.mutate(() => { prof().match = list; });
  }

  const SRC = { kumiki: 'Kumiki', obs: 'OBS', ha: 'Home Assistant' };
  function pill(name, state, text, title) {
    return h('span', { class: 'pill ' + state, title: title || null }, h('i', { class: 'dot', 'aria-hidden': 'true' }), h('span', { class: 'pn' }, name), h('span', { class: 'pt' }, text));
  }
  function renderStatus() {
    const box = $('#statuses'); KD.clear(box);
    const st = S.status;
    if (!st) { box.appendChild(pill('Kumiki', 'off', S.offline ? 'App offline' : '…')); return; }
    const d = st.device || {};
    box.appendChild(pill('Kumiki', d.connected ? 'ok' : 'bad', d.connected ? 'verbunden' : 'getrennt', d.connected ? 'Gerät ' + (d.ip || '') : 'Das Gerät hat sich länger nicht gemeldet'));
    const o = st.obs || {};
    box.appendChild(pill('OBS', !o.enabled ? 'off' : o.connected ? 'ok' : 'bad', !o.enabled ? 'aus' : o.connected ? 'verbunden' : 'getrennt', o.scene ? 'Szene: ' + o.scene : null));
    const ha = st.ha || {};
    box.appendChild(pill('Home Assistant', !ha.enabled ? 'off' : ha.ok ? 'ok' : 'bad', !ha.enabled ? 'aus' : ha.ok ? 'verbunden' : 'getrennt'));
    const up = st.update || {}, wd = st.widget || {};
    const n = (up.available ? 1 : 0) + (wd.outdated ? 1 : 0);
    const tip = 'App: ' + st.version + (up.available ? ' → ' + up.latest + ' verfügbar' : up.error ? ' (Prüfung: ' + up.error + ')' : ' (aktuell)') +
      ' · Widget: ' + (wd.installed || '–') + (wd.outdated ? ' → ' + wd.bundled + ' verfügbar' : wd.installed ? ' (aktuell)' : '');
    const pu = pill(n ? (n === 2 ? '2 Updates' : 'Update verfügbar') : 'Updates', n ? 'bad' : up.error ? 'off' : 'ok', n ? (n === 2 ? 'App + Widget' : up.available ? 'App ' + up.latest : 'Widget ' + wd.bundled) : 'aktuell', tip + ' – klicken für Details');
    pu.setAttribute('role', 'button'); pu.tabIndex = 0; pu.style.cursor = 'pointer';
    pu.onclick = () => KD.openSettings('widget'); pu.onkeydown = (e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); KD.openSettings('widget'); } };
    box.appendChild(pu);
    const bgr = st.background || [];
    if (bgr.length) {
      const pb = pill('Hintergrund', 'bad', bgr.length === 1 ? '1 Befehl läuft' : bgr.length + ' Befehle laufen', bgr.map((x) => x.cmd).join('\n') + ' – klicken zum Beenden');
      pb.setAttribute('role', 'button'); pb.tabIndex = 0; pb.style.cursor = 'pointer';
      pb.onclick = () => KD.openSettings('log'); pb.onkeydown = (e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); KD.openSettings('log'); } };
      box.appendChild(pb);
    }
  }
  KD.renderStatus = renderStatus;
  function updateHeaderState() {
    const d = isDirty();
    const sv = $('#saveBtn'); if (!sv) return;
    sv.classList.toggle('primary', d); sv.disabled = S.saving;
    sv.replaceChildren(KD.ico(S.saving ? 'refresh' : d ? 'save' : 'check', 16), document.createTextNode(S.saving ? ' Speichert…' : d ? ' Speichern' : ' Gespeichert'));
    $('#dirtyHint').textContent = d ? 'Ungespeichert' : '';
    $('#dirtyHint').classList.toggle('on', d);
    $('#undoBtn').disabled = !S.undo.length; $('#redoBtn').disabled = !S.redo.length;
    document.title = (d ? '● ' : '') + 'Kumiki Deck';
    const ver = $('#ver'); if (ver && S.status) ver.textContent = 'v' + S.status.version;
  }

  /* ---------- Seitenleiste ---------- */
  function renderSide() {
    const side = $('#side'); const st = side.scrollTop; KD.clear(side);
    const pr = prof(), pg = page();
    const list = h('ul', { class: 'pages', 'aria-label': 'Seiten' });
    pr.pages.forEach((p, i) => {
      const hasErr = S.err && S.err.pi === S.pi && S.err.gi === i;
      const onDevice = S.status && S.status.page && S.status.page.profile === pr.id && S.status.page.index === i;
      const li = h('li', { class: 'page-item' + (i === S.gi ? ' cur' : '') + (hasErr ? ' has-err' : ''), draggable: 'true', 'data-i': i },
        h('span', { class: 'grip', 'aria-hidden': 'true' }, KD.ico('grip', 14)),
        h('button', { class: 'page-btn', type: 'button', 'aria-current': i === S.gi ? 'page' : null, onclick: () => { S.gi = i; S.sel = null; renderAll(); } },
          h('span', { class: 'pnum' }, String(i + 1)), h('span', { class: 'pname' }, p.name),
          h('span', { class: 'pmeta' }, p.cols + '×' + p.rows + ' · ' + p.buttons.length + ' Tasten', onDevice ? h('span', { class: 'ondev', title: 'Diese Seite zeigt das Gerät gerade' }, 'Gerät') : null),
          hasErr ? h('span', { class: 'perr', title: 'Fehler auf dieser Seite' }, KD.ico('warn', 14)) : null));
      li.addEventListener('dragstart', (e) => { e.dataTransfer.setData('text/x-kd-page', String(i)); e.dataTransfer.effectAllowed = 'move'; li.classList.add('dragging'); });
      li.addEventListener('dragend', () => { li.classList.remove('dragging'); list.querySelectorAll('.drop-before,.drop-after').forEach((x) => x.classList.remove('drop-before', 'drop-after')); });
      li.addEventListener('dragover', (e) => {
        if (![...e.dataTransfer.types].includes('text/x-kd-page')) return;
        e.preventDefault(); const r = li.getBoundingClientRect(); const before = e.clientY < r.top + r.height / 2;
        list.querySelectorAll('.drop-before,.drop-after').forEach((x) => x.classList.remove('drop-before', 'drop-after'));
        li.classList.add(before ? 'drop-before' : 'drop-after');
      });
      li.addEventListener('drop', (e) => {
        e.preventDefault(); const from = +e.dataTransfer.getData('text/x-kd-page'); if (isNaN(from)) return;
        const r = li.getBoundingClientRect(); let to = i + (e.clientY < r.top + r.height / 2 ? 0 : 1);
        movePage(from, to);
      });
      list.appendChild(li);
    });
    const pbtn = (icon, label, fn, dis) => h('button', { class: 'icon-btn', type: 'button', title: label, 'aria-label': label, onclick: fn, disabled: dis }, KD.ico(icon, 17));
    side.appendChild(h('section', { class: 'card' },
      h('div', { class: 'card-head' }, h('h2', null, 'Seiten'), h('button', { class: 'btn small', type: 'button', onclick: addPage }, KD.ico('plus', 15), 'Neu')),
      list,
      h('div', { class: 'page-tools', role: 'toolbar', 'aria-label': 'Aktuelle Seite bearbeiten' },
        pbtn('edit', 'Seite umbenennen', renamePage), pbtn('dup', 'Seite duplizieren', dupPage),
        pbtn('up', 'Seite nach oben', () => movePage(S.gi, S.gi - 1), S.gi === 0), pbtn('down', 'Seite nach unten', () => movePage(S.gi, S.gi + 2), S.gi === pr.pages.length - 1),
        pbtn('play', 'Diese Seite am Gerät anzeigen', showOnDevice), pbtn('trash', 'Seite löschen', delPage, pr.pages.length < 2))));

    /* Raster */
    const cw = cellW(pg.cols), ch = cellH(pg.rows), small = cw / 6.5 < 10 || ch / 6.5 < 10;
    const mini = h('div', { class: 'minigrid', style: { gridTemplateColumns: 'repeat(' + pg.cols + ',1fr)', gridTemplateRows: 'repeat(' + pg.rows + ',1fr)' }, 'aria-hidden': 'true' });
    for (let i = 0; i < pg.cols * pg.rows; i++) mini.appendChild(h('i'));
    side.appendChild(h('section', { class: 'card' },
      h('div', { class: 'card-head' }, h('h2', null, 'Raster')),
      h('div', { class: 'field' }, h('span', { class: 'lbl' }, 'Spalten'), KD.segmented((S.cfg.general && S.cfg.general.portrait ? [1, 2, 3] : [1, 2, 3, 4, 5]).map((n) => [n, String(n)]), pg.cols, (v) => setGrid(pg.rows, v), 'Spalten')),
      h('div', { class: 'field' }, h('span', { class: 'lbl' }, 'Zeilen'), KD.segmented((S.cfg.general && S.cfg.general.portrait ? [1, 2, 3, 4, 5] : [1, 2, 3]).map((n) => [n, String(n)]), pg.rows, (v) => setGrid(v, pg.cols), 'Zeilen')),
      h('div', { class: 'gridinfo' }, mini, h('div', null,
        h('div', null, 'Taste ca. ', h('strong', null, KD.mm(cw) + ' × ' + KD.mm(ch) + ' mm')),
        h('div', { class: 'muted' }, Math.round(cw) + ' × ' + Math.round(ch) + ' px · ' + pg.cols * pg.rows + ' Felder'))),
      small ? h('div', { class: 'note warn', role: 'note' }, KD.ico('warn', 16), h('span', null, 'Tasten unter 10 mm sind schwer zu treffen. Wähle weniger Spalten oder Zeilen.')) : null));
    side.appendChild(h('div', { class: 'side-foot muted' }, h('span', { id: 'ver' }, S.status ? 'v' + S.status.version : ''), ' · Strg+S speichern · Strg+Z / Strg+Y'));
    side.scrollTop = st;
  }
  function movePage(from, to) {
    const pgs = prof().pages; if (from < 0 || from >= pgs.length) return;
    to = Math.max(0, Math.min(pgs.length, to)); if (to === from || to === from + 1) return;
    KD.mutate(() => { const cur = page(); const [m] = pgs.splice(from, 1); pgs.splice(to > from ? to - 1 : to, 0, m); S.gi = pgs.indexOf(cur); });
  }
  function addPage() {
    KD.mutate(() => { const pr = prof(); const id = KD.uid('p', pr.pages.map((p) => p.id)); const cur = page();
      pr.pages.push({ id, name: 'Seite ' + (pr.pages.length + 1), rows: cur.rows, cols: cur.cols, buttons: [] }); S.gi = pr.pages.length - 1; S.sel = null; });
  }
  async function renamePage() { const n = await KD.askText('Seite umbenennen', 'Name der Seite (am Gerät max. 16 Zeichen)', page().name); if (n) KD.mutate(() => { page().name = n; }); }
  function dupPage() {
    KD.mutate(() => { const pr = prof(); const c = KD.clone(page()); c.id = KD.uid('p', pr.pages.map((p) => p.id)); c.name = c.name + ' (Kopie)'; pr.pages.splice(S.gi + 1, 0, c); S.gi++; S.sel = null; });
  }
  async function delPage() {
    if (prof().pages.length < 2) return;
    if (!(await KD.confirm('Seite löschen?', 'Die Seite „' + page().name + '“ mit ' + page().buttons.length + ' Tasten wird entfernt.', 'Löschen', true))) return;
    KD.mutate(() => { prof().pages.splice(S.gi, 1); S.gi = Math.max(0, S.gi - 1); S.sel = null; });
  }
  async function showOnDevice() {
    if (isDirty() && !(await save())) return;
    try { await KD.api('POST', '/api/page', { profile: prof().id, page: page().id }); const snd = S.status && S.status.sender && S.status.sender.configured && !S.status.sender.lastError; KD.toast(snd ? 'Seite wird am Gerät angezeigt' : 'Der Kumiki springt beim nächsten Abruf auf die Seite (bis 60 s). Mit eingerichtetem Sender geht es sofort.'); pollStatus(); }
    catch (e) { KD.toast(e.message, 'err'); }
  }
  async function setGrid(rows, cols) {
    const pg = page(); if (rows === pg.rows && cols === pg.cols) return;
    const out = pg.buttons.filter((b) => b.row >= rows || b.col >= cols);
    if (out.length && !(await KD.confirm('Raster verkleinern?', out.length + (out.length === 1 ? ' Taste liegt' : ' Tasten liegen') + ' außerhalb des neuen Rasters (' + out.map((b) => b.style.label || b.id).join(', ') + ') und werden entfernt.', 'Verkleinern', true))) { renderSide(); return; }
    KD.mutate(() => {
      pg.rows = rows; pg.cols = cols;
      pg.buttons = pg.buttons.filter((b) => b.row < rows && b.col < cols);
      pg.buttons.forEach((b) => { b.rowSpan = Math.min(b.rowSpan, rows - b.row); b.colSpan = Math.min(b.colSpan, cols - b.col); });
      // nach dem Kürzen können sich Tasten nicht neu überlappen; Auswahl prüfen
      if (S.sel && !btnById(S.sel)) S.sel = null;
    });
  }

  /* ---------- Vorschau ---------- */
  const SHAPE_R = (st, w, hgt) => (st.shape === 'square' ? '0px' : st.shape === 'circle' ? '50%' : st.shape === 'pill' ? Math.min(w, hgt) / 2 + 'px' : (st.radius != null ? st.radius : 12) + 'px');
  function liveOn(b, idx) {
    const mp = S.model && S.model.pages && S.model.pages[S.gi];
    if (mp && prof().id === S.cfg.activeProfile && !isDirty()) {
      const hit = (mp.b || []).find((x) => x.x === b.col && x.y === b.row); if (hit) return !!hit.on;
    }
    const st = S.status, src = b.status || '';
    if (!st || !src) return false;
    if (src === 'mic.muted') return !!(st.mic && st.mic.muted);
    if (src === 'obs.streaming') return !!(st.obs && st.obs.streaming);
    if (src === 'obs.recording') return !!(st.obs && st.obs.recording);
    if (src.startsWith('obs.scene:')) return !!(st.obs && st.obs.scene === src.slice(10));
    if (src.startsWith('twitch.live:') || src.startsWith('youtube.live:')) { const t = liveStream(src); return !!(t && t.live); }
    if (src === 'spotify.playing') return !!(st.spotify && st.spotify.song);
    if (src.startsWith('ha.on:')) { const e = S.entities.find((x) => x.id === src.slice(6)); return !!(e && ['on', 'open', 'playing', 'home'].includes(e.state)); }
    return false;
  }
  function isOn(b) { return S.stateView === 'on' ? true : S.stateView === 'live' ? liveOn(b) : false; }
  /* Was am Gerät NICHT möglich ist: eigene Schriften, Formen, Rahmen, Schriftgrößen, Fett (Bilder nur als 16×16-Symbol). */
  const phase2 = (b) => { const s = b.style; return !!(s.font || (s.shape && s.shape !== 'rounded') || s.border || (s.fontSize && s.fontSize !== 14) || s.bold); };
  KD.phase2 = phase2;

  /* Welches 16×16-Symbol zeigt der Kumiki? Eigenes Bild (PNG/JPG/GIF) vor eingebauter Glyphe; SVG geht am Gerät nicht. */
  /* Zeigt die Taste im Zustand on ein Symbol? (on.iconMode: "" = wie normal, "show", "hide") */
  KD.iconShown = function (b, on) { const m = (b.on || {}).iconMode; if (on && m) return m === 'show'; return !b.style.hideIcon; };
  function deviceSymbol(b, on) {
    const s = b.style, o = b.on || {};
    const img = (on && o.image) || (on && o.icon ? '' : s.image) || '';
    const icon = (on && o.icon) || s.icon || '';
    if (img && !KD.isSvg(img)) return { kind: 'asset', id: img };
    if (icon) return { kind: 'icon', id: icon };
    return null;
  }
  const svgOnly = (b, on) => { const o = b.on || {}; const img = (on && o.image) || (on && o.icon ? '' : b.style.image) || ''; return !!img && KD.isSvg(img); };
  /* Seitenbudget (PROTOCOL.md §3): Statuszeile 1 + je Taste Rechteck + Symbol + Label <= 32 Einträge, <= 4096 Sprite-Pixel. */
  function localBudget(pg) {
    const t = (pg.buttons || []).map((b) => ({ sym: (KD.iconShown(b, false) && !!deviceSymbol(b, false)) || (KD.iconShown(b, true) && !!deviceSymbol(b, true)), lab: b.style.showLabel !== false && !!(b.style.label || '').trim(), l2: Math.max(0, Math.min(4, (b.style.label || '').split('{br}').concat([b.style.label2 || '']).filter((x) => x.trim()).length) - 1) }));
    const calc = (dropLab, dropSym) => { let e = 1, px = 0; t.forEach((x) => { const sym = x.sym && !dropSym, lab = x.lab && !(dropLab && x.sym); e += 1 + (sym ? 1 : 0) + (lab ? 1 + x.l2 : 0); if (sym) px += 256; }); return { entries: e, pixels: px }; };
    const ok = (b) => b.entries <= 32 && b.pixels <= 4096;
    const full = calc(false, false); /* wie die App: Zahlen der vollen Darstellung */
    const mode = ok(full) ? 'voll' : ok(calc(true, false)) ? 'symbol' : 'label';
    return { entries: full.entries, pixels: full.pixels, mode, est: true };
  }
  /* Server-Budget nur, wenn die Seite so gespeichert ist und das Profil am Gerät aktiv ist; sonst Schätzung. */
  function pageBudget(pg) {
    const mp = S.model && S.model.pages && S.model.pages[S.gi];
    if (mp && mp.budget && prof().id === S.cfg.activeProfile && !isDirty()) return Object.assign({ est: false }, mp.budget);
    return localBudget(pg);
  }
  KD.pageBudget = pageBudget;

  function liveStream(src) {
    const k = src.startsWith('twitch.live:') ? 'twitch' : src.startsWith('youtube.live:') ? 'youtube' : '';
    const m = k && S.status && S.status[k] && S.status[k].streams;
    return m ? m[src.slice(src.indexOf(':') + 1)] : null;
  }
  function viewersText(src) {
    if (!src.startsWith('twitch.live:') && !src.startsWith('youtube.live:')) return '';
    const t = liveStream(src);
    if (!t) return S.stateView === 'on' ? '1,2k' : '…';
    if (!t.live) return 'offline';
    const n = t.viewers, f = (x) => String(Math.round(x * 10) / 10).replace('.', ',').replace(/,0$/, '');
    return n < 1000 ? String(n) : n < 10000 ? f(n / 1000) + 'k' : n < 1e6 ? Math.floor(n / 1000) + 'k' : f(n / 1e6) + 'M';
  }
  /* Platzhalter wie in der App (engine.dynLabel): {viewers}, {song}, {title}, {artist}; Längen wie am Gerät */
  KD.TAGRE = /\{(viewers|song|title|artist|cpu|ram|gpu|uptime|volume(?::[^{}]+)?|ha:[^{}]+|timer(?::[^{}]+)?)\}/g;
  const SAMPLE = { cpu: '23 %', ram: '61 %', gpu: '40 %', uptime: '1:05 h', volume: '35 %', ha: '21.5 °C', timer: '4 min' };
  function dynText(l, status) {
    if (!l) return '';
    if (!/\{/.test(l)) return l;
    let dyn = false;
    const song = (S.status && S.status.spotify && S.status.spotify.song) || (S.stateView === 'on' ? 'Künstler - Songtitel' : ''); const i = song.indexOf(' - ');
    const tags = (S.status && S.status.tags) || {};
    l = l.replace(KD.TAGRE, (t, name) => {
      dyn = true; const base = name.split(':')[0];
      if (base === 'viewers') return viewersText(status);
      if (base === 'song') return song || '–';
      if (base === 'title') return i >= 0 ? song.slice(i + 3) : (song || '–');
      if (base === 'artist') return i >= 0 ? song.slice(0, i) : '';
      if (tags[t] !== undefined && !(S.stateView === 'on' && /^[–…]$/.test(tags[t]))) return tags[t];
      return S.stateView === 'on' ? SAMPLE[base] : '…';
    });
    return dyn ? [...l].slice(0, 40).join('') : l;
  }
  /* Nachbau von cell() im Widget: gleiche Größen (Schrift 6,5×8 px je Stufe), Symbol-Skalierung,
     Symbol neben Label bei breiten Tasten, zwei Zeilen ohne Symbol, Laufschrift (ticker). */
  const blen = (t) => new TextEncoder().encode(t).length; /* das Widget misst in Bytes */
  function lfitJS(t, aw, big) {
    const n = blen(t);
    if (big && n * 39 <= aw * 2) return [3, t];
    if (n * 13 <= aw) return [2, t];
    if (n * 13 <= aw * 2) return [1, t];
    const k = Math.floor(aw * 2 / 13); if (k < 1) return [0, ''];
    return [1, [...t].slice(0, k).join('')];
  }
  function deviceInner(w, hh, sym, ls, sp, fg) {
    const box = h('div', { class: 'dev-in' });
    const txt = (t, sz, tk, x, y) => {
      if (tk) {
        const tw = Math.round(blen(t) * 6.5 * 2), vis = w - 4, dur = (tw + vis) / sp;
        const sp1 = h('span', { class: 'dev-t', style: { fontSize: '19.2px', lineHeight: '16px', animationDuration: dur.toFixed(1) + 's' } }, t);
        sp1.style.setProperty('--from', vis + 'px'); sp1.style.setProperty('--to', -tw + 'px');
        box.appendChild(h('div', { class: 'dev-tk', style: { left: '2px', top: y + 'px', width: vis + 'px', height: '18px' } }, sp1));
      } else box.appendChild(h('span', { class: 'dev-t', style: { left: (x == null ? Math.floor((w - blen(t) * 13 * sz / 2) / 2) : x) + 'px', top: y + 'px', fontSize: 9.6 * sz + 'px', lineHeight: 8 * sz + 'px' } }, t));
    };
    const spr = (px, x, y) => { const c = KD.spriteCanvas(sym.kind, sym.id, px, 'kspr', (cv) => { if (sym.kind === 'icon' && KD.GLYPHS[sym.id]) cv.replaceWith(KD.glyph(sym.id, px, 'kg')); }, fg); box.appendChild(h('div', { class: 'dev-s', style: { left: x + 'px', top: y + 'px', width: px + 'px', height: px + 'px' } }, c)); };
    /* wie cell() im Widget: Zeilen messen, Laufschrift für zu lange Zeilen */
    const T = []; let L = 0;
    ls.forEach((t) => {
      let q;
      if (sp > 0 && blen(t) * 13 > w - 4) q = [t, 2, true]; else { const f = lfitJS(t, w - 4, !sym && ls.length === 1 && hh >= 80); q = [f[1], f[0], false]; }
      if (q[1]) { T.push(q); L += q[1] * 8 + 2; }
    });
    const put = (top) => T.forEach((q) => { txt(q[0], q[1], q[2], null, top); top += q[1] * 8 + 2; });
    if (!sym) { put(Math.floor((hh - L + 2) / 2)); return box; }
    const cap = Math.floor(Math.min(w, hh) * 17 / 20 / 16);
    const sv = Math.min(Math.floor((w - 4) / 16), Math.floor((hh - 6 - L) / 16), cap);
    const sh = Math.min(Math.floor((hh - 6) / 16), 5);
    if (T.length === 1 && !T[0][2] && w >= 2 * hh && sh >= 1) {
      const [ls2, lt2] = lfitJS(ls[0], w - 8 - 16 * sh - 8);
      if (ls2) {
        const gx = Math.floor((w - 16 * sh - 8 - Math.floor(blen(lt2) * 13 * ls2 / 2)) / 2);
        spr(16 * sh, gx, Math.floor((hh - 16 * sh) / 2));
        txt(lt2, ls2, false, gx + 16 * sh + 8, Math.floor((hh - ls2 * 8) / 2));
        return box;
      }
    }
    if (sv < 1) { put(Math.floor((hh - L + 2) / 2)); return box; }
    const top = Math.floor((hh - 16 * sv - L) / 2);
    spr(16 * sv, Math.floor((w - 16 * sv) / 2), top);
    put(top + 16 * sv + 2);
    return box;
  }
  /* Zeigt eine Aktion der Taste auf einen PC, der gerade nicht erreichbar ist? (ID oder '') */
  function keyDown(b) {
    const down = (S.status && S.status.pcsDown) || []; if (!down.length) return '';
    const pr = prof() || {}; const ok = KD.REMOTE_OK || new Set();
    for (const a of [...(b.tap || []), ...(b.tapAlt || [])]) {
      if (!ok.has(a.type)) continue;
      const ids = Array.isArray(a.pcs) && a.pcs.length ? a.pcs : [a.pc || pr.pc || 'local'];
      const hit = ids.find((id) => id && id !== 'local' && down.includes(id));
      if (hit) return hit;
    }
    return '';
  }
  function keyEl(b, pg, cw, ch, bud) {
    const full = S.mode === 'full', on = isOn(b), s = b.style, o = b.on || {}, t = S.cfg.theme || {};
    const w = b.colSpan * cw + (b.colSpan - 1) * G.GAP, hh = b.rowSpan * ch + (b.rowSpan - 1) * G.GAP;
    /* {br} = neue Zeile, „2. Zeile“ hängt eine an; höchstens 4 (wie engine.splitLines) */
    const lines = ((on && o.label) || s.label || '').split('{br}').concat([(on && o.label2) || s.label2 || '']).map((x) => dynText(x.trim(), b.status || '')).filter((x) => x).slice(0, 4);
    const label = lines.join(' · ');
    const icon = (on && o.icon) || s.icon || '';
    const pcDown = keyDown(b);
    const bg = pcDown ? 'B3261E' : (on && o.bg) || s.bg || t.bg || '1E1E24', fg = (on && o.fg) || s.fg || t.fg || 'FFFFFF';
    const img = full ? (on && o.image) || s.image || '' : '';
    const sym = full || !KD.iconShown(b, on) ? null : deviceSymbol(b, on);
    const dropLab = !full && bud && bud.mode === 'symbol' && !!sym, dropSym = !full && bud && bud.mode === 'label';
    const showLabel = s.showLabel !== false && !!label && !dropLab;
    const shown = label;
    const radius = full ? SHAPE_R(s, w, hh) : '10px';
    const border = full && KD.normHex(s.border) ? '2px solid #' + KD.normHex(s.border) : '1px solid rgba(255,255,255,.07)';
    const fs = full ? s.fontSize || 14 : 14;
    const hasErr = S.err && S.err.bid === b.id && S.err.pi === S.pi && S.err.gi === S.gi;
    const gsz = Math.round(Math.max(14, Math.min(w, hh) * (showLabel && shown ? 0.56 : 0.75)));
    /* wie das Widget: ganzzahlige Vergrößerung des 16×16-Symbols, höchstens 85 % der Tastenkante */
    const lab = showLabel && !!shown;
    let sv = Math.min(Math.floor((w - 4) / 16), Math.floor((hh - 6 - (lab ? 18 : 0)) / 16), Math.floor(Math.min(w, hh) * 0.85 / 16));
    if (lab && w >= 2 * hh) sv = Math.min(Math.floor((hh - 6) / 16), 5);
    const sprPx = 16 * Math.max(1, sv);
    const el = h('div', {
      class: 'key' + (b.id === S.sel ? ' selected' : '') + (hasErr ? ' has-err' : ''), role: 'button', tabindex: -1, 'data-id': b.id, 'data-r': b.row, 'data-c': b.col,
      title: pcDown ? 'Ziel-PC „' + KD.pcName(pcDown) + '“ ist nicht erreichbar' : null,
      'aria-label': 'Taste ' + (label || b.id) + ', Zeile ' + (b.row + 1) + ', Spalte ' + (b.col + 1) + (b.rowSpan * b.colSpan > 1 ? ', ' + b.colSpan + ' mal ' + b.rowSpan + ' Felder' : '') + (b.id === S.sel ? ', ausgewählt' : ''),
      'aria-pressed': String(b.id === S.sel),
      style: { left: G.GX + b.col * (cw + G.GAP) + 'px', top: G.GY + b.row * (ch + G.GAP) + 'px', width: w + 'px', height: hh + 'px', background: '#' + bg, color: '#' + fg, borderRadius: radius, border }
    });
    if (img) el.appendChild(h('div', { class: 'key-img', style: { backgroundImage: 'url("/assets/' + encodeURIComponent(img) + '")', borderRadius: 'inherit' } }));
    if (!full) {
      el.appendChild(deviceInner(w, hh, dropSym ? null : sym, showLabel ? lines : [], (s.scroll | 0), fg));
    } else {
      const inner = h('div', { class: 'key-in' });
      if (icon && KD.GLYPHS[icon] && KD.iconShown(b, on)) inner.appendChild(KD.glyph(icon, gsz, 'kg'));
      if (showLabel) inner.appendChild(h('span', { class: 'kl', style: { fontSize: fs + 'px', fontWeight: s.bold ? '700' : '600', fontFamily: s.font ? KD.cssFont(s.font) : 'system-ui, sans-serif', textShadow: img ? '0 1px 3px rgba(0,0,0,.7)' : 'none' } }, shown));
      el.appendChild(inner);
    }
    if (full && phase2(b)) el.appendChild(h('span', { class: 'p2', title: 'Nur in der Vollansicht – am Gerät nicht möglich' }));
    if (!full && svgOnly(b, on)) el.appendChild(h('span', { class: 'p2', title: 'SVG-Bilder sind am Gerät nicht möglich – nur in der Vollansicht' }));
    el.appendChild(h('span', { class: 'handle', title: 'Ziehen, um die Taste zu vergrößern', 'aria-hidden': 'true' }));
    return el;
  }

  const BUD = [['voll', 'voll'], ['symbol', 'nur Symbol'], ['label', 'nur Label']];
  function budgetBox(pg, bud) {
    const mode = BUD.some((x) => x[0] === bud.mode) ? bud.mode : 'voll';
    const bar = (label, v, max) => h('div', { class: 'bud-m' + (v > max ? ' over' : v > max * 0.85 ? ' near' : '') },
      h('span', { class: 'bl' }, label), h('span', { class: 'bt', role: 'img', 'aria-label': v + ' von ' + max }, h('i', { style: { width: Math.min(100, v / max * 100) + '%' } })), h('span', { class: 'bv' }, v + ' / ' + max));
    const warn = mode !== 'voll';
    const nSym = (pg.buttons || []).filter((b) => deviceSymbol(b, false)).length;
    return h('div', { class: 'budget' + (warn ? ' warn' : ''), role: 'group', 'aria-label': 'Seitenbudget am Gerät' },
      h('div', { class: 'bud-top' },
        h('span', { class: 'bud-h' }, 'Gerät:'),
        h('div', { class: 'bud-modes', role: 'img', 'aria-label': 'Darstellung am Gerät: ' + BUD.find((x) => x[0] === mode)[1] }, BUD.map(([id, t]) => h('span', { class: 'bm' + (id === mode ? ' on' : ''), 'aria-hidden': 'true' }, t))),
        h('span', { class: 'bud-est', title: bud.est ? 'Die App berechnet das Budget beim Speichern; bis dahin ist es eine Schätzung.' : 'Von der App berechnet (Modell am Gerät)' }, bud.est ? 'geschätzt' : 'von der App')),
      h('div', { class: 'bud-ms' }, bar('Einträge', bud.entries, 32), bar('Sprite-Pixel', bud.pixels, 4096)),
      h('p', { class: 'bud-t' }, warn ? KD.ico('warn', 15) : null, h('span', null,
        'Der Kumiki zeichnet je Seite höchstens 32 Einträge und 4096 Sprite-Pixel (Statuszeile 1, je Taste Rechteck, Symbol und Label). ',
        warn ? (mode === 'symbol'
          ? h('strong', null, 'Diese Seite ist zu voll: Bei Tasten mit Symbol entfällt am Gerät das Label. Für beides zugleich: höchstens 10 Tasten, oder Symbole weglassen. ')
          : h('strong', null, 'Diese Seite ist viel zu voll: Am Gerät entfallen die Symbole, nur Labels bleiben. Weniger Tasten oder Symbole nutzen. '))
          : 'Bis etwa 10 Tasten passt alles; 11 bis 15 Tasten zeigen Symbol oder Label.')));
  }

  const stageState = { drag: null, focusId: null };
  function renderStage() {
    const host = $('#stageDev'); if (!host) return;
    KD.geom();
    host.onclick = (e) => { if (!e.target.closest('.key, .cell-empty, button, input, select')) KD.deselect(); }; // Klick neben eine Taste schließt die Tastenbearbeitung
    const pg = page();
    const active = document.activeElement; const focusKey = active && active.closest && host.contains(active) ? (active.dataset.id || ('e' + active.dataset.r + ',' + active.dataset.c)) : null;
    KD.clear(host);
    const stageW = host.clientWidth - 8, stageH = host.clientHeight - 8;
    const full = { w: G.W + G.BEZEL * 2, h: G.H + G.BEZEL * 2 };
    const sc = Math.max(0.6, Math.min(2, stageW / full.w, stageH / full.h)); S.scale = sc;
    const cw = cellW(pg.cols), ch = cellH(pg.rows);
    const bud = pageBudget(pg);
    const screen = h('div', { class: 'screen', style: { width: G.W + 'px', height: G.H + 'px' } });
    // Statusleiste
    const st = S.status || {}, d = new Date();
    const clock = String(d.getHours()).padStart(2, '0') + ':' + String(d.getMinutes()).padStart(2, '0');
    screen.appendChild(h('div', { class: 'sbar', style: { height: G.BAR + 'px' } },
      h('span', { class: 'sb-pc' }, st.obs && st.obs.streaming ? h('span', { class: 'sb-red' }, 'LIVE ') : null, st.obs && st.obs.recording ? h('span', { class: 'sb-red' }, 'REC') : null),
      h('span', { class: 'sb-name' }, prof().name.slice(0, 16) + ' | ' + prof().pages[S.gi].name.slice(0, 16)),
      h('span', { class: 'sb-r' }, h('span', { class: 'sb-t' }, clock))));
    // Zellen
    const cov = covered(pg); const cover = {};
    for (let r = 0; r < pg.rows; r++) for (let c = 0; c < pg.cols; c++) {
      if (cov[r + ',' + c]) continue;
      const e = h('button', { type: 'button', class: 'cell-empty', 'data-r': r, 'data-c': c, tabindex: -1, 'aria-label': 'Leeres Feld, Zeile ' + (r + 1) + ', Spalte ' + (c + 1) + ': neue Taste anlegen',
        style: { left: G.GX + c * (cw + G.GAP) + 'px', top: G.GY + r * (ch + G.GAP) + 'px', width: cw + 'px', height: ch + 'px' } }, KD.ico('plus', 22));
      e.addEventListener('click', () => addButtonAt(r, c));
      wireDrop(e, (imgId) => addButtonAt(r, c, imgId), (a) => {
        KD.mutate(() => { const b = newButton(page(), r, c); b.style.label = a.name.slice(0, 12); if (a.image) b.style.image = a.image; b.tap = [appAction(a)]; page().buttons.push(b); S.sel = b.id; S.tab = 'act'; });
        KD.toast('Taste für „' + a.name + '“ angelegt', 'ok');
      });
      screen.appendChild(e); cover[r + ',' + c] = e;
    }
    pg.buttons.forEach((b) => {
      const e = keyEl(b, pg, cw, ch, bud); screen.appendChild(e);
      for (let r = b.row; r < b.row + b.rowSpan; r++) for (let c = b.col; c < b.col + b.colSpan; c++) cover[r + ',' + c] = e;
      wireKey(e, b, screen, cw, ch);
      wireDrop(e, async (imgId) => { KD.mutate(() => { b.style.image = imgId; S.sel = b.id; }); KD.toast(KD.isSvg(imgId) ? 'Bild gesetzt – SVG geht am Gerät nicht, nur in der Vollansicht.' : 'Bild gesetzt – am Gerät erscheint es als 16×16-Symbol.'); },
        (a) => { KD.mutate(() => { b.tap = [appAction(a)]; if (!b.style.label || b.style.label === 'Neu') b.style.label = a.name.slice(0, 12); if (a.image && !b.style.image) b.style.image = a.image; S.sel = b.id; S.tab = 'act'; });
          KD.toast('Taste startet jetzt „' + a.name + '“ (Strg+Z macht es rückgängig)', 'ok'); });
    });
    // Punkte
    const accent = '#' + (KD.normHex((S.cfg.theme || {}).accent) || 'F57A1F');
    const dots = h('div', { class: 'dots', 'aria-hidden': 'true' }, prof().pages.map((_, i) => h('i', { class: i === S.gi ? 'cur' : '', style: i === S.gi ? { background: accent } : null })));
    screen.appendChild(dots);
    const scaleBox = h('div', { class: 'dev-scale', style: { width: full.w * sc + 'px', height: full.h * sc + 'px' } },
      h('div', { class: 'device', style: { width: full.w + 'px', height: full.h + 'px', transform: 'scale(' + sc + ')', padding: G.BEZEL + 'px' } },
        h('div', { class: 'cam', 'aria-hidden': 'true' }), screen));
    host.appendChild(scaleBox);
    stageState.cover = cover; stageState.screen = screen; stageState.cw = cw; stageState.ch = ch;
    // Roving tabindex
    const selEl = screen.querySelector('.key.selected'); const first = screen.querySelector('.key, .cell-empty');
    (selEl || first || { setAttribute() {} }).setAttribute('tabindex', '0');
    screen.addEventListener('focusin', (e) => { const t = e.target.closest('.key,.cell-empty'); if (!t) return; screen.querySelectorAll('[tabindex="0"]').forEach((x) => x.setAttribute('tabindex', '-1')); t.setAttribute('tabindex', '0'); });
    if (focusKey) { const f = screen.querySelector(focusKey[0] === 'e' ? '.cell-empty[data-r="' + focusKey.slice(1).split(',')[0] + '"][data-c="' + focusKey.slice(1).split(',')[1] + '"]' : '.key[data-id="' + focusKey + '"]'); if (f) f.focus({ preventScroll: true }); }
    // Info unter dem Gerät
    const info = $('#stageInfo'); KD.clear(info);
    const full2 = S.mode === 'full';
    info.appendChild(budgetBox(pg, bud));
    ((S.status && S.status.warnings) || []).slice(0, 3).forEach((w) => info.appendChild(h('div', { class: 'note warn', role: 'note' }, KD.ico('warn', 16), h('span', null, w.error || String(w)))));
    info.appendChild(h('div', { class: 'note' + (full2 ? ' p2note' : ''), role: 'note' }, KD.ico('info', 16), h('span', null, full2
      ? 'Vollansicht: So sieht die Taste mit allen Einstellungen aus. Eigene Schriften, Formen, Rahmen, Schriftgrößen und große Bilder gibt es am Gerät nicht; Tasten mit solchen Einstellungen tragen einen orangen Punkt.'
      : 'So erscheint es am Gerät: Farbe, ein eigenes 16×16-Symbol (Pixelgrafik, höchstens 15 Farben) und ein Label von höchstens 12 Zeichen in Gerätschrift. Eigene Schriften, Formen und große Bilder zeigt nur die „Vollansicht“.')));
    // Legende der Tasten und Fehlermarkierung der Zellen
    $('#stageMeta').textContent = 'Seite ' + (S.gi + 1) + ' von ' + prof().pages.length + ' · ' + pg.cols + ' × ' + pg.rows + ' Felder · ' + pg.buttons.length + ' Tasten · Maßstab ' + Math.round(sc * 100) + ' %';
  }
  function markSelection() {
    const scr = stageState.screen; if (!scr) return;
    scr.querySelectorAll('.key').forEach((k) => { const on = k.dataset.id === S.sel; k.classList.toggle('selected', on); k.setAttribute('aria-pressed', String(on)); });
  }

  /* Bilder setzen das Bild; Programme, Verknüpfungen (.lnk) und Internetverknüpfungen (.url)
     werden zur Aktion „Programm starten“ bzw. „Webseite öffnen“ (mit Programmsymbol). */
  const IMG_RE = /\.(png|jpe?g|gif|svg)$/i;
  KD.dropApp = async function (file) {
    const small = /\.(lnk|url)$/i.test(file.name) && file.size <= 256 * 1024;
    let data = '';
    if (small) {
      const buf = new Uint8Array(await file.arrayBuffer()); let bin = '';
      for (let i = 0; i < buf.length; i += 0x8000) bin += String.fromCharCode.apply(null, buf.subarray(i, i + 0x8000));
      data = btoa(bin);
    }
    try { return await KD.api('POST', '/api/drop', { name: file.name, data }); }
    catch (e) { KD.toast(e.message, 'err'); return null; }
  };
  function appAction(r) { return r.kind === 'url' ? { type: 'url', url: r.url } : { type: 'launch', path: r.path, args: r.args || '', name: r.name }; }
  function wireDrop(el, onImage, onApp) {
    el.addEventListener('dragover', (e) => { if ([...e.dataTransfer.types].includes('Files')) { e.preventDefault(); e.dataTransfer.dropEffect = 'copy'; el.classList.add('drop-file'); } });
    el.addEventListener('dragleave', () => el.classList.remove('drop-file'));
    el.addEventListener('drop', async (e) => {
      el.classList.remove('drop-file'); const f = e.dataTransfer.files && e.dataTransfer.files[0]; if (!f) return;
      e.preventDefault();
      if (IMG_RE.test(f.name) || /^image\//.test(f.type)) { const id = await KD.uploadImage(f); if (id) onImage(id); return; }
      const r = await KD.dropApp(f); if (r) onApp(r);
    });
  }
  function wireKey(el, b, screen, cw, ch) {
    const pg = page();
    el.addEventListener('keydown', (e) => {
      if (e.target !== el) return;
      const dir = { ArrowUp: [-1, 0], ArrowDown: [1, 0], ArrowLeft: [0, -1], ArrowRight: [0, 1] }[e.key];
      if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); KD.select(b.id); }
      else if (e.key === 'Delete' || e.key === 'Backspace') { e.preventDefault(); KD.select(b.id); deleteSel(); }
      else if (dir && e.altKey) { e.preventDefault(); moveBtn(b, b.row + dir[0], b.col + dir[1]); }
      else if (dir && e.shiftKey) { e.preventDefault(); resizeBtn(b, b.rowSpan + dir[0], b.colSpan + dir[1]); }
      else if (dir) { e.preventDefault(); focusNeighbor(el, dir); }
    });
    el.addEventListener('focus', () => { if (S.sel !== b.id) KD.select(b.id); });
    el.addEventListener('pointerdown', (e) => {
      if (e.button !== 0) return;
      const handle = e.target.closest('.handle');
      if (S.sel !== b.id) { S.sel = b.id; markSelection(); KD.renderInspector(); updateHeaderState(); }
      const rect = stageState.screen.getBoundingClientRect(); const sc = S.scale;
      const start = { x: e.clientX, y: e.clientY, kr: el.getBoundingClientRect(), mode: handle ? 'resize' : 'move', moved: false, ok: false, target: null };
      el.setPointerCapture(e.pointerId); e.preventDefault(); el.focus({ preventScroll: true });
      const ghost = h('div', { class: 'dropghost' }); stageState.screen.appendChild(ghost);
      const logical = (ev) => ({ x: (ev.clientX - rect.left) / sc, y: (ev.clientY - rect.top) / sc });
      const onMove = (ev) => {
        const dx = ev.clientX - start.x, dy = ev.clientY - start.y;
        if (!start.moved && Math.hypot(dx, dy) < 5) return;
        start.moved = true; el.classList.add('dragging');
        if (start.mode === 'move') {
          el.style.transform = 'translate(' + dx / sc + 'px,' + dy / sc + 'px)';
          const tlx = (start.kr.left - rect.left) / sc + dx / sc, tly = (start.kr.top - rect.top) / sc + dy / sc;
          const c = Math.max(0, Math.min(pg.cols - b.colSpan, Math.round((tlx - G.GX) / (cw + G.GAP)))), r = Math.max(0, Math.min(pg.rows - b.rowSpan, Math.round((tly - G.GY) / (ch + G.GAP))));
          const res = evalMove(pg, b, r, c); start.target = res; start.ok = res.ok;
          setGhost(ghost, r, c, b.rowSpan, b.colSpan, res.ok ? (res.swap ? 'swap' : 'ok') : 'bad', cw, ch);
        } else {
          const p = logical(ev); const left = G.GX + b.col * (cw + G.GAP), top = G.GY + b.row * (ch + G.GAP);
          let cs = Math.max(1, Math.round((p.x - left + G.GAP) / (cw + G.GAP))), rs = Math.max(1, Math.round((p.y - top + G.GAP) / (ch + G.GAP)));
          cs = Math.min(cs, pg.cols - b.col); rs = Math.min(rs, pg.rows - b.row);
          while (cs > 1 && !placeable(pg, [b.id], b.row, b.col, rs, cs)) cs--;
          while (rs > 1 && !placeable(pg, [b.id], b.row, b.col, rs, cs)) rs--;
          start.target = { rs, cs }; start.ok = true;
          setGhost(ghost, b.row, b.col, rs, cs, 'ok', cw, ch);
        }
      };
      const finish = (ev, cancel) => {
        el.removeEventListener('pointermove', onMove); el.removeEventListener('pointerup', onUp); el.removeEventListener('pointercancel', onCancel);
        ghost.remove(); el.classList.remove('dragging'); el.style.transform = '';
        if (!start.moved || cancel) return;
        if (start.mode === 'move' && start.ok) applyMove(b, start.target);
        else if (start.mode === 'resize' && start.ok) { const t = start.target; if (t.rs !== b.rowSpan || t.cs !== b.colSpan) KD.mutate(() => { b.rowSpan = t.rs; b.colSpan = t.cs; }); }
        else if (!start.ok) KD.toast('Dort ist kein Platz für die Taste.', 'err');
      };
      const onUp = (ev) => finish(ev, false), onCancel = (ev) => finish(ev, true);
      el.addEventListener('pointermove', onMove); el.addEventListener('pointerup', onUp); el.addEventListener('pointercancel', onCancel);
    });
  }
  function setGhost(g, r, c, rs, cs, kind, cw, ch) {
    g.className = 'dropghost ' + kind;
    g.style.left = G.GX + c * (cw + G.GAP) + 'px'; g.style.top = G.GY + r * (ch + G.GAP) + 'px';
    g.style.width = cs * cw + (cs - 1) * G.GAP + 'px'; g.style.height = rs * ch + (rs - 1) * G.GAP + 'px';
  }
  function evalMove(pg, b, r, c) {
    if (placeable(pg, [b.id], r, c, b.rowSpan, b.colSpan)) return { ok: true, r, c };
    const hits = pg.buttons.filter((o) => o.id !== b.id && r < o.row + o.rowSpan && r + b.rowSpan > o.row && c < o.col + o.colSpan && c + b.colSpan > o.col);
    if (hits.length === 1) {
      const o = hits[0];
      if (placeable(pg, [b.id, o.id], r, c, b.rowSpan, b.colSpan) && placeable(pg, [b.id, o.id], b.row, b.col, o.rowSpan, o.colSpan) &&
        !(r < b.row + o.rowSpan && r + b.rowSpan > b.row && c < b.col + o.colSpan && c + b.colSpan > b.col)) return { ok: true, swap: o, r, c };
    }
    return { ok: false, r, c };
  }
  function applyMove(b, t) {
    if (t.r === b.row && t.c === b.col) return;
    KD.mutate(() => { if (t.swap) { t.swap.row = b.row; t.swap.col = b.col; } b.row = t.r; b.col = t.c; });
  }
  function moveBtn(b, r, c) {
    const res = evalMove(page(), b, r, c);
    if (r < 0 || c < 0 || !res.ok) { KD.toast('Dort ist kein Platz.', 'err'); return; }
    applyMove(b, res);
    setTimeout(() => { const e = stageState.screen.querySelector('.key[data-id="' + b.id + '"]'); if (e) e.focus(); }, 0);
  }
  function resizeBtn(b, rs, cs) {
    if (!placeable(page(), [b.id], b.row, b.col, rs, cs)) return;
    KD.mutate(() => { b.rowSpan = rs; b.colSpan = cs; });
    setTimeout(() => { const e = stageState.screen.querySelector('.key[data-id="' + b.id + '"]'); if (e) e.focus(); }, 0);
  }
  function focusNeighbor(el, dir) {
    let r = +el.dataset.r, c = +el.dataset.c; const pg = page(); const start = stageState.cover[r + ',' + c];
    for (;;) {
      r += dir[0]; c += dir[1];
      if (r < 0 || c < 0 || r >= pg.rows || c >= pg.cols) return;
      const t = stageState.cover[r + ',' + c]; if (t && t !== start) { t.focus(); return; }
    }
  }
  KD.stageKeyNav = focusNeighbor;

  /* Tastenkürzel am Gerät: Enter auf leerem Feld */
  document.addEventListener('keydown', (e) => {
    const t = e.target;
    if (t && t.classList && t.classList.contains('cell-empty')) {
      const dir = { ArrowUp: [-1, 0], ArrowDown: [1, 0], ArrowLeft: [0, -1], ArrowRight: [0, 1] }[e.key];
      if (dir) { e.preventDefault(); focusNeighbor(t, dir); }
    }
  });

  /* Ausrichtung umschalten: alle Seiten tauschen Zeilen und Spalten (5×3 quer → 3×5 hochkant). */
  KD.setOrientation = function (portrait) {
    const g = S.cfg.general || (S.cfg.general = {});
    if (!!g.portrait === portrait) return;
    KD.mutate(() => {
      g.portrait = portrait;
      S.cfg.profiles.forEach((p) => p.pages.forEach((pg) => {
        [pg.rows, pg.cols] = [pg.cols, pg.rows];
        pg.buttons.forEach((b) => { [b.row, b.col] = [b.col, b.row]; [b.rowSpan, b.colSpan] = [b.colSpan, b.rowSpan]; });
      }));
    });
    renderToolbar();
  };

  /* ---------- Render ---------- */
  function renderToolbar() {
    const tb = $('#stageTools'); KD.clear(tb);
    tb.appendChild(h('div', { class: 'tgroup' }, h('span', { class: 'tl' }, 'Vorschau'),
      KD.segmented([['device', 'Gerät', 'Farbe, 16×16-Symbol und Label – genau wie am Kumiki'], ['full', 'Vollansicht', 'Bilder, Formen, Schriften wie konfiguriert (am Gerät nicht möglich)']], S.mode, (v) => { S.mode = v; localStorage.setItem('kd.mode', v); renderToolbar(); renderStage(); }, 'Vorschau-Modus')));
    tb.appendChild(h('div', { class: 'tgroup' }, h('span', { class: 'tl' }, 'Ausrichtung'),
      KD.segmented([['hoch', 'Hochkant', 'Kumiki steht aufrecht (ohne Halterung)'], ['quer', 'Quer', 'Kumiki liegt quer in der Halterung']], S.cfg && S.cfg.general && S.cfg.general.portrait ? 'hoch' : 'quer', (v) => KD.setOrientation(v === 'hoch'), 'Ausrichtung des Kumiki')));
    tb.appendChild(h('div', { class: 'tgroup' }, h('span', { class: 'tl' }, 'Zustand'),
      KD.segmented([['off', 'Aus'], ['on', 'An'], ['live', 'Live', 'Zeigt den echten Zustand von Mikro, OBS und Home Assistant']], S.stateView, (v) => { S.stateView = v; pollModel(); renderToolbar(); renderStage(); }, 'Zustand der Tasten')));
  }
  function renderAll() {
    renderProfileBox(); renderStatus(); renderBanner(); renderSide(); renderToolbar(); renderStage(); KD.renderInspector(); updateHeaderState();
  }
  KD.renderAll = renderAll;

  /* ---------- Polling ---------- */
  async function pollStatus() {
    try { S.status = await KD.api('GET', '/api/status'); S.offline = false; const oc = !!(S.status.obs && S.status.obs.connected); if (oc && !S.obsWas) { S.sources = {}; KD.reloadLists(); } S.obsWas = oc; }
    catch (e) { S.status = null; if (!S.offline) { S.offline = true; renderBanner(); } renderStatus(); return; }
    const fwNow = S.status.firewall === 'blocked' && !S.fwHidden;
    if ((S.offline === false && $('#banner .banner.err') && !S.err) || fwNow !== !!$('#banner .banner.fw')) renderBanner();
    if (S.status.deckRev && S.cfg && S.cfg._rev && S.status.deckRev !== S.cfg._rev && !S.saving) syncDecks();
    const ls = JSON.stringify([S.status.link || null, S.status.pcsDown || []]);
    const lk = S.status.link ? S.status.link.name + '|' + S.status.link.self : '';
    if (S.linkKey !== undefined && S.linkKey !== lk) { KD.dead = true; location.reload(); return; } // gekoppelt/gelöst → Decks des richtigen PCs laden
    S.linkKey = lk;
    if (ls !== S.linkSig) { const first = S.linkSig === undefined; S.linkSig = ls; renderBanner(); if (!first) { renderStage(); KD.renderInspector(); } }
    renderStatus(); updateStatusbar();
    const tEl = $('.sb-t'); if (tEl) { const d = new Date(); tEl.textContent = String(d.getHours()).padStart(2, '0') + ':' + String(d.getMinutes()).padStart(2, '0'); }
    updateHeaderState();
  }
  /* Decks wurden woanders gespeichert (anderer PC oder anderes Fenster) → ohne eigene Änderungen
     sofort übernehmen, sonst Hinweis mit „Neu laden“. */
  async function syncDecks() {
    if (S.syncing) return;
    if (isDirty()) {
      if (S.staleRev === S.status.deckRev) return; S.staleRev = S.status.deckRev;
      KD.toast('Die Decks wurden an einem anderen PC geändert. Speichern geht erst nach dem Neuladen (F5) – deine ungespeicherten Änderungen hier gehen dabei verloren.', 'warn');
      return;
    }
    S.syncing = true;
    try {
      const c = await KD.api('GET', '/api/config');
      if (isDirty() || S.saving) return; // inzwischen selbst etwas geändert
      const pid = prof() && prof().id, gid = prof() && prof().pages[S.gi] && prof().pages[S.gi].id, sel = S.sel;
      S.cfg = c; S.saved = KD.clone(c); S.savedJson = JSON.stringify(c); S.undo = []; S.redo = []; S.staleRev = null;
      const pi = S.cfg.profiles.findIndex((p) => p.id === pid); S.pi = pi >= 0 ? pi : 0;
      const gi = prof().pages.findIndex((g) => g.id === gid); S.gi = gi >= 0 ? gi : 0;
      S.sel = prof().pages[S.gi] && prof().pages[S.gi].buttons.some((b) => b.id === sel) ? sel : null;
      renderAll(); KD.toast('Vom anderen PC aktualisiert', 'ok');
    } catch (e) { /* nächster Versuch beim nächsten Status */ } finally { S.syncing = false; }
  }
  let lastSig = '';
  function updateStatusbar() {
    const sig = JSON.stringify([S.status && S.status.warnings, S.status && S.status.mic, S.status && S.status.obs, S.status && S.status.device && S.status.device.connected, S.stateView, S.status && S.status.page]);
    if (sig === lastSig) return; lastSig = sig;
    if (!stageState.drag && !document.querySelector('.key.dragging')) { renderStage(); renderSide(); }
  }
  let lastBud = '';
  async function pollModel() {
    try { S.model = await KD.api('GET', '/api/model'); } catch (e) { return; }
    const mp = S.model && S.model.pages && S.model.pages[S.gi];
    const sig = JSON.stringify([mp && mp.budget, S.gi, prof().id, isDirty()]);
    if (sig !== lastBud) { lastBud = sig; if (S.cfg && !document.querySelector('.key.dragging')) renderStage(); }
  }
  async function loadLists() {
    const get = async (p, k, d) => { try { const r = await KD.api('GET', p); return r[k] || d; } catch (e) { return d; } };
    S.fonts = await get('/api/fonts', 'fonts', []); S.icons = await get('/api/icons', 'icons', Object.keys(KD.GLYPHS));
    KD.reloadLists();
  }
  KD.reloadLists = async function () {
    const get = async (p, k) => { try { const r = await KD.api('GET', p); return r[k] || []; } catch (e) { return []; } };
    S.scenes = await get('/api/obs/scenes', 'scenes'); S.entities = await get('/api/ha/entities', 'entities');
    if (S.cfg) KD.renderInspector();
  };

  /* ---------- Start ---------- */
  document.addEventListener('keydown', (e) => {
    const mod = e.ctrlKey || e.metaKey; const t = e.target; const inField = t && (['INPUT', 'TEXTAREA', 'SELECT'].includes(t.tagName) || t.isContentEditable);
    if (document.querySelector('.backdrop')) return;
    if (e.key === 'Escape' && !inField && S.sel) { e.preventDefault(); KD.deselect(); return; }
    if (mod && e.key.toLowerCase() === 's') { e.preventDefault(); save(); }
    else if (mod && e.key.toLowerCase() === 'z' && !e.shiftKey) { e.preventDefault(); KD.undo(); }
    else if (mod && (e.key.toLowerCase() === 'y' || (e.key.toLowerCase() === 'z' && e.shiftKey))) { e.preventDefault(); KD.redo(); }
    else if (mod && e.key.toLowerCase() === 'c' && !inField && selBtn() && !String(window.getSelection())) { e.preventDefault(); copySel(); }
    else if (mod && e.key.toLowerCase() === 'v' && !inField) { e.preventDefault(); pasteBtn(); }
    else if (e.key === 'Delete' && !inField && selBtn() && !(t.classList && t.classList.contains('key'))) { e.preventDefault(); deleteSel(); }
  });
  window.addEventListener('beforeunload', (e) => { if (isDirty() && !KD.dead) { e.preventDefault(); e.returnValue = ''; } });
  let rt; window.addEventListener('resize', () => { clearTimeout(rt); rt = setTimeout(() => S.cfg && renderStage(), 80); });

  async function init() {
    $('#undoBtn').appendChild(KD.ico('undo', 18)); $('#redoBtn').appendChild(KD.ico('redo', 18)); $('#settingsBtn').appendChild(KD.ico('gear', 18)); $('#helpBtn').appendChild(KD.ico('help', 18)); $('#helpBtn').addEventListener('click', () => KD.openHelp());
    $('#undoBtn').addEventListener('click', KD.undo); $('#redoBtn').addEventListener('click', KD.redo);
    $('#saveBtn').addEventListener('click', save); $('#settingsBtn').addEventListener('click', () => KD.openSettings());
    try { S.cfg = await KD.api('GET', '/api/config'); }
    catch (e) { if (KD.dead) return; $('#app').replaceChildren(h('div', { class: 'fatal', role: 'alert' }, h('h2', null, 'Konfiguration konnte nicht geladen werden'), h('p', null, e.message), h('button', { class: 'btn primary', onclick: () => location.reload() }, 'Neu laden'))); return; }
    S.saved = KD.clone(S.cfg); S.savedJson = JSON.stringify(S.cfg);
    const ai = S.cfg.profiles.findIndex((p) => p.id === S.cfg.activeProfile); S.pi = ai >= 0 ? ai : 0;
    await loadLists();
    renderAll();
    // Alle 2 s; ist das Fenster im Hintergrund, nur alle 30 s (spart Netz und CPU, v. a. bei gekoppelten PCs)
    let tick = 0;
    pollStatus(); pollModel(); setInterval(() => { if (KD.dead) return; tick++; if (document.hidden && tick % 15) return; pollStatus(); pollModel(); }, 2000);
    document.addEventListener('visibilitychange', () => { if (!document.hidden && !KD.dead) { pollStatus(); pollModel(); } });
    if (KD.maybeWelcome) KD.maybeWelcome();
    if ('ResizeObserver' in window) new ResizeObserver(KD.debounce(() => renderStage(), 60)).observe($('#stage'));
  }
  KD.stageState = stageState;
  document.addEventListener('DOMContentLoaded', init);
})();
