/* Kumiki Deck – Hilfsfunktionen: DOM, API, Dialoge, Farbfelder, Tastenkombinationen.
   Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE. */
(function () {
  'use strict';
  const KD = (window.KD = window.KD || {});
  const MASK = '••••';
  KD.MASK = MASK;

  /** Kleiner DOM-Builder. props: class, text, style, on*, data-*, aria-*, sonst Property/Attribut. */
  KD.h = function h(tag, props, ...kids) {
    const el = document.createElement(tag);
    if (props) {
      for (const k of Object.keys(props)) {
        const v = props[k];
        if (v == null || v === false) continue;
        if (k === 'class') el.className = v;
        else if (k === 'text') el.textContent = v;
        else if (k === 'style' && typeof v === 'object') Object.assign(el.style, v);
        else if (k.startsWith('on') && typeof v === 'function') el.addEventListener(k.slice(2), v);
        else if (k === 'value' || k === 'checked' || k === 'disabled' || k === 'selected' || k === 'indeterminate') el[k] = v;
        else el.setAttribute(k, v === true ? '' : String(v));
      }
    }
    const add = (c) => {
      if (c == null || c === false) return;
      if (Array.isArray(c)) c.forEach(add);
      else el.appendChild(c instanceof Node ? c : document.createTextNode(String(c)));
    };
    kids.forEach(add);
    return el;
  };
  const h = KD.h;
  KD.clear = (el) => { while (el.firstChild) el.removeChild(el.firstChild); return el; };
  KD.clone = (o) => JSON.parse(JSON.stringify(o));
  KD.uid = (prefix, used) => { let n = 1; while (used.includes(prefix + n)) n++; return prefix + n; };

  /* ---------- Sitzung (API.md „Änderungen Version 0.2“) ---------- */
  const SKEY = 'kd.session';
  (function takeSession() {
    try {
      const q = new URLSearchParams(location.search); const s = q.get('s');
      if (s) {
        sessionStorage.setItem(SKEY, s); q.delete('s');
        const rest = q.toString();
        history.replaceState(null, '', location.pathname + (rest ? '?' + rest : '') + location.hash);
      }
    } catch (e) { /* sessionStorage gesperrt: API-Aufrufe scheitern dann mit 401 und zeigen die Hinweisseite */ }
  })();
  KD.session = () => { try { return sessionStorage.getItem(SKEY) || ''; } catch (e) { return ''; } };
  KD.dead = false;

  /** Hinweisseite bei 401: Die Sitzung stammt nicht (mehr) von der App. */
  KD.sessionLost = function (msg) {
    if (KD.dead) return; KD.dead = true;
    const had = !!KD.session();
    [...document.body.children].forEach((c) => { if (c.tagName !== 'SCRIPT') { c.setAttribute('inert', ''); c.setAttribute('aria-hidden', 'true'); } });
    const page = h('div', { class: 'sessionlost', role: 'alertdialog', 'aria-labelledby': 'slTitle', 'aria-describedby': 'slText' },
      h('div', { class: 'sl-card' },
        h('div', { class: 'sl-logo', 'aria-hidden': 'true' }),
        h('h1', { id: 'slTitle' }, 'Bitte über das Tray-Symbol öffnen'),
        h('p', { id: 'slText' }, had ? 'Diese Sitzung ist abgelaufen oder gehört zu einem früheren Start der App.' : 'Diese Seite wurde ohne Sitzungsschlüssel geöffnet.',
          ' Klicke im Infobereich der Taskleiste mit der rechten Maustaste auf das Kumiki-Deck-Symbol und wähle „Einstellungen öffnen“. Dann öffnet sich diese Oberfläche mit einer frischen Sitzung.'),
        h('p', { class: 'sl-small' }, 'Das ist ein Schutz davor, dass andere Programme oder Benutzer auf diesem PC deine Tasten ändern. Ungespeicherte Änderungen in diesem Fenster gehen dabei verloren.')));
    document.body.appendChild(page);
  };

  /* Anmeldung, wenn die Oberfläche mit einem Passwort geschützt ist */
  KD.showLogin = function () {
    if (KD.dead || document.querySelector('.loginpage')) return; KD.dead = true;
    [...document.body.children].forEach((c) => { if (c.tagName !== 'SCRIPT') { c.setAttribute('inert', ''); c.setAttribute('aria-hidden', 'true'); } });
    const pw = h('input', { type: 'password', autocomplete: 'current-password', 'aria-label': 'Passwort', placeholder: 'Passwort' });
    const msg = h('p', { class: 'sl-small', role: 'status' });
    const go = h('button', { class: 'btn primary', type: 'submit' }, 'Anmelden');
    const form = h('form', { onsubmit: async (e) => {
      e.preventDefault(); go.disabled = true; msg.textContent = '';
      try {
        const res = await fetch('/api/login', { method: 'POST', cache: 'no-store', headers: { 'X-Kumiki-Session': KD.session(), 'X-Kumiki-UI': '1', 'Content-Type': 'application/json' }, body: JSON.stringify({ password: pw.value }) });
        const d = await res.json().catch(() => ({}));
        if (!res.ok) throw new Error(d.error || 'Anmeldung fehlgeschlagen');
        KD.setAuth(d.token); location.reload();
      } catch (er) { msg.textContent = er.message; pw.value = ''; pw.focus(); go.disabled = false; }
    } }, pw, go, msg);
    document.body.appendChild(h('div', { class: 'sessionlost loginpage', role: 'dialog', 'aria-labelledby': 'lgTitle' },
      h('div', { class: 'sl-card' }, h('div', { class: 'sl-logo', 'aria-hidden': 'true' }), h('h1', { id: 'lgTitle' }, 'Kumiki Deck entsperren'),
        h('p', null, 'Die Einstellungen sind mit einem Passwort geschützt.'), form)));
    setTimeout(() => pw.focus(), 30);
  };

  /* ---------- API ---------- */
  KD.authToken = () => { try { return sessionStorage.getItem('kd.auth') || ''; } catch (e) { return ''; } };
  KD.setAuth = (t) => { try { if (t) sessionStorage.setItem('kd.auth', t); else sessionStorage.removeItem('kd.auth'); } catch (e) { /* egal */ } };
  const authHeaders = (method) => {
    const hd = { 'X-Kumiki-Session': KD.session() };
    const at = KD.authToken(); if (at) hd['X-Kumiki-Auth'] = at;
    if (method !== 'GET') hd['X-Kumiki-UI'] = '1';
    return hd;
  };
  KD.api = async function (method, path, body, opts) {
    if (KD.dead) { const er = new Error('Sitzung abgelaufen – bitte über das Tray-Symbol öffnen'); er.status = 401; throw er; }
    const init = { method, headers: authHeaders(method), cache: 'no-store' };
    if (body instanceof FormData) init.body = body;
    else if (body !== undefined) { init.headers['Content-Type'] = 'application/json'; init.body = JSON.stringify(body); }
    let res;
    try { res = await fetch(path, init); }
    catch (e) { const er = new Error('Die App ist nicht erreichbar. Läuft Kumiki Deck noch?'); er.network = true; throw er; }
    let data = null;
    const txt = await res.text();
    try { data = txt ? JSON.parse(txt) : null; } catch (e) { data = null; }
    if (!res.ok) {
      const er = new Error((data && data.error) || 'Fehler ' + res.status);
      er.status = res.status; er.path = data && data.path;
      if (res.status === 401 && data && data.login) KD.showLogin();
      else if (res.status === 401) KD.sessionLost(er.message);
      throw er;
    }
    return data;
  };

  /** Datei laden und speichern (der Download-Link kann den Sitzungs-Header nicht senden). */
  KD.download = async function (path, filename) {
    if (KD.dead) return false;
    let res;
    try { res = await fetch(path, { headers: authHeaders('GET'), cache: 'no-store' }); } catch (e) { throw new Error('Die App ist nicht erreichbar. Läuft Kumiki Deck noch?'); }
    if (res.status === 401) { KD.sessionLost(); throw new Error('Sitzung abgelaufen'); }
    if (!res.ok) throw new Error('Fehler ' + res.status);
    const url = URL.createObjectURL(await res.blob());
    const a = h('a', { href: url, download: filename }); document.body.appendChild(a); a.click(); a.remove();
    setTimeout(() => URL.revokeObjectURL(url), 4000);
    return true;
  };

  /* ---------- 16×16-Sprites vom Gerät (GET /api/sprite) ---------- */
  const SPR = new Map(); // key -> {st:'ok'|'err'|'wait', data, p, t}
  KD.isSvg = (id) => /\.svg$/i.test(String(id || ''));
  KD.loadSprite = function (kind, id, fg) {
    fg = kind === 'icon' ? KD.normHex(fg) : null;
    const key = kind + ':' + id + (fg ? ':' + fg : ''); const c = SPR.get(key);
    if (c && (c.st !== 'err' || Date.now() - c.t < 30000)) return c.st === 'ok' ? Promise.resolve(c.data) : c.st === 'wait' ? c.p : Promise.reject(c.err);
    const p = KD.api('GET', '/api/sprite?' + (kind === 'asset' ? 'asset' : 'icon') + '=' + encodeURIComponent(id) + (fg ? '&fg=' + fg : '')).then((d) => {
      if (!d || !Array.isArray(d.p) || !Array.isArray(d.d) || d.d.length !== 16) throw new Error('Ungültiges Sprite');
      SPR.set(key, { st: 'ok', data: d }); return d;
    }, (er) => { SPR.set(key, { st: 'err', err: er, t: Date.now() }); throw er; });
    SPR.set(key, { st: 'wait', p }); return p;
  };
  KD.drawSprite = function (cv, d) {
    const ctx = cv.getContext('2d'); const im = ctx.createImageData(16, 16);
    for (let y = 0; y < 16; y++) for (let x = 0; x < 16; x++) {
      const k = parseInt((d.d[y] || '')[x] || '0', 16); if (!k || !d.p[k - 1]) continue;
      const hx = KD.normHex(d.p[k - 1]); if (!hx) continue; const o = (y * 16 + x) * 4;
      im.data[o] = parseInt(hx.slice(0, 2), 16); im.data[o + 1] = parseInt(hx.slice(2, 4), 16); im.data[o + 2] = parseInt(hx.slice(4, 6), 16); im.data[o + 3] = 255;
    }
    ctx.putImageData(im, 0, 0);
  };
  /** Canvas 16×16, per CSS auf px Pixel (ganzzahliges Vielfaches) skaliert; onFail(canvas) bei Fehler. */
  KD.spriteCanvas = function (kind, id, px, cls, onFail, fg) {
    const cv = h('canvas', { class: 'spr ' + (cls || ''), width: 16, height: 16, 'aria-hidden': 'true', style: { width: px + 'px', height: px + 'px' } });
    KD.loadSprite(kind, id, fg).then((d) => KD.drawSprite(cv, d), () => { cv.classList.add('failed'); if (onFail) onFail(cv); });
    return cv;
  };

  /** „vor 5 s“ aus einem RFC3339-Zeitstempel. */
  KD.ago = function (iso) {
    const t = Date.parse(iso); if (!iso || isNaN(t) || t < 86400000) return null;
    const s = Math.max(0, Math.round((Date.now() - t) / 1000));
    if (s < 5) return 'gerade eben'; if (s < 90) return 'vor ' + s + ' s'; if (s < 5400) return 'vor ' + Math.round(s / 60) + ' min';
    if (s < 172800) return 'vor ' + Math.round(s / 3600) + ' h'; return 'am ' + new Date(t).toLocaleDateString('de-DE');
  };

  /* ---------- Toast / Ansagen ---------- */
  KD.toast = function (msg, kind) {
    const box = document.getElementById('toasts');
    if (!box) return;
    const t = h('div', { class: 'toast ' + (kind || ''), role: kind === 'err' ? 'alert' : 'status' }, msg);
    box.appendChild(t);
    setTimeout(() => { t.classList.add('out'); setTimeout(() => t.remove(), 300); }, kind === 'err' ? 6000 : 2600);
  };

  KD.copyText = async function (text) {
    try { await navigator.clipboard.writeText(text); return true; } catch (e) { /* Fallback */ }
    const ta = h('textarea', { style: { position: 'fixed', opacity: '0' } });
    ta.value = text; document.body.appendChild(ta); ta.select();
    let ok = false; try { ok = document.execCommand('copy'); } catch (e) { ok = false; }
    ta.remove(); return ok;
  };

  /* ---------- Dialoge mit Fokusfalle ---------- */
  const FOCUSABLE = 'a[href],button:not([disabled]),input:not([disabled]),select:not([disabled]),textarea:not([disabled]),[tabindex]:not([tabindex="-1"])';
  /** opts: {title, body (Node), actions:[{label, kind, value, keepOpen}], wide, onClose}. Liefert Promise<value|null>. */
  KD.modal = function (opts) {
    return new Promise((resolve) => {
      const prev = document.activeElement;
      const titleId = 'dlg-' + Math.random().toString(36).slice(2, 8);
      let done = false;
      const close = (v) => {
        if (done) return; done = true;
        document.removeEventListener('keydown', onKey, true);
        back.remove();
        if (prev && prev.focus && document.contains(prev)) prev.focus();
        if (opts.onClose) opts.onClose(v);
        resolve(v);
      };
      const card = h('div', { class: 'dialog' + (opts.wide ? ' wide' : ''), role: 'dialog', 'aria-modal': 'true', 'aria-labelledby': titleId },
        h('div', { class: 'dialog-head' },
          h('h2', { id: titleId }, opts.title),
          h('button', { class: 'icon-btn', type: 'button', 'aria-label': 'Schließen', onclick: () => close(null) }, KD.ico('x'))),
        h('div', { class: 'dialog-body' }, opts.body),
        opts.actions && opts.actions.length ? h('div', { class: 'dialog-foot' }, opts.actions.map((a) =>
          h('button', { class: 'btn ' + (a.kind || ''), type: 'button', 'data-default': a.primary ? '1' : null,
            onclick: () => { if (a.onClick) { const r = a.onClick(); if (r === false) return; } close(a.value === undefined ? true : a.value); } }, a.label))) : null);
      const back = h('div', { class: 'backdrop', onmousedown: (e) => { if (e.target === back && !opts.sticky) close(null); } }, card);
      function onKey(e) {
        if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); close(null); return; }
        if (e.key === 'Enter' && e.target.tagName === 'INPUT' && opts.actions) {
          const p = card.querySelector('[data-default="1"]'); if (p) { e.preventDefault(); p.click(); }
        }
        if (e.key !== 'Tab') return;
        const f = [...card.querySelectorAll(FOCUSABLE)].filter((x) => x.offsetParent !== null);
        if (!f.length) return;
        const first = f[0], last = f[f.length - 1];
        if (!card.contains(document.activeElement)) { e.preventDefault(); first.focus(); }
        else if (e.shiftKey && document.activeElement === first) { e.preventDefault(); last.focus(); }
        else if (!e.shiftKey && document.activeElement === last) { e.preventDefault(); first.focus(); }
      }
      document.addEventListener('keydown', onKey, true);
      document.body.appendChild(back);
      const ac = card.querySelector('[data-autofocus]') || card.querySelector('.dialog-body ' + FOCUSABLE.split(',').join(', .dialog-body ')) || card.querySelector(FOCUSABLE);
      if (ac) ac.focus();
      KD._closeModal = close;
    });
  };
  /* Einrichtung abgebrochen, weil der Kumiki schon an einem anderen PC hängt */
  KD.setupConflict = async function (j, again) {
    if (!j || !j.done || !j.other) return;
    const body = h('div', null,
      h('p', { class: 'dlg-text' }, 'Dieser Kumiki ist schon mit dem PC ' + j.other + ' verbunden. Richtest du ihn hier ein, verliert der andere PC die Verbindung.'),
      h('p', { class: 'dlg-text' }, 'Besser: Diesen PC mit dem anderen koppeln. Dann siehst du hier dieselben Decks, und jede Taste kann auf beiden PCs etwas ausführen.'));
    const r = await KD.modal({ title: 'Kumiki hängt schon an einem anderen PC', body, actions: [{ label: 'Abbrechen', value: null }, { label: 'Trotzdem hier einrichten', value: 'force' }, { label: 'Mit dem anderen PC koppeln', kind: 'primary', value: 'pair' }] });
    if (r === 'force') again();
    else if (r === 'pair' && KD.openSettings) KD.openSettings('pcs');
  };
  KD.askText = function (title, label, value, placeholder) {
    const inp = h('input', { type: 'text', value: value || '', placeholder: placeholder || '', 'data-autofocus': '1', 'aria-label': label });
    return KD.modal({ title, body: h('label', { class: 'field' }, h('span', { class: 'lbl' }, label), inp),
      actions: [{ label: 'Abbrechen', value: null }, { label: 'OK', kind: 'primary', primary: true, value: 'ok' }] })
      .then((r) => (r === 'ok' ? inp.value.trim() : null));
  };
  KD.confirm = function (title, text, okLabel, danger) {
    return KD.modal({ title, body: h('p', { class: 'dlg-text' }, text),
      actions: [{ label: 'Abbrechen', value: false }, { label: okLabel || 'OK', kind: danger ? 'danger' : 'primary', primary: true, value: true }] })
      .then((r) => r === true);
  };

  /* ---------- Formularhelfer ---------- */
  KD.field = (label, control, hint, cls) => h('label', { class: 'field ' + (cls || '') }, h('span', { class: 'lbl' }, label), control, hint ? h('span', { class: 'hint' }, hint) : null);
  KD.fieldDiv = (label, control, hint, cls) => h('div', { class: 'field ' + (cls || ''), role: 'group', 'aria-label': label }, h('span', { class: 'lbl' }, label), control, hint ? h('span', { class: 'hint' }, hint) : null);
  KD.switchEl = function (checked, onChange, label) {
    const i = h('input', { type: 'checkbox', checked: !!checked, role: 'switch', onchange: () => onChange(i.checked) });
    return h('label', { class: 'switch' }, i, h('span', { class: 'track' }), h('span', { class: 'sw-text' }, label));
  };
  KD.segmented = function (options, value, onChange, label) {
    const box = h('div', { class: 'seg', role: 'radiogroup', 'aria-label': label });
    options.forEach(([v, t, title]) => {
      const b = h('button', { type: 'button', role: 'radio', 'aria-checked': String(v === value), class: v === value ? 'on' : '', title: title || null,
        onclick: () => onChange(v) }, t);
      box.appendChild(b);
    });
    box.addEventListener('keydown', (e) => {
      if (!['ArrowLeft', 'ArrowRight'].includes(e.key)) return;
      const bs = [...box.querySelectorAll('button')];
      const i = bs.indexOf(document.activeElement); if (i < 0) return;
      e.preventDefault(); const n = bs[(i + (e.key === 'ArrowRight' ? 1 : bs.length - 1)) % bs.length]; n.focus(); n.click();
    });
    return box;
  };

  /* ---------- Farben ---------- */
  KD.PALETTE = ['1E1E24', '2E2E38', '8B8D98', 'FFFFFF', '30A46C', '12A594', '0090FF', '3E63DD', '5B5BD6', '8E4EC6', 'D6409F', 'E5484D', 'F57A1F', 'F5A524', 'FFC53D', '000000'];
  KD.normHex = (s) => {
    s = String(s || '').trim().replace(/^#/, '').toUpperCase();
    if (/^[0-9A-F]{3}$/.test(s)) s = s.split('').map((c) => c + c).join('');
    return /^[0-9A-F]{6}$/.test(s) ? s : null;
  };
  KD.lum = (hex) => {
    const n = KD.normHex(hex); if (!n) return 0;
    const c = [0, 2, 4].map((i) => { const v = parseInt(n.substr(i, 2), 16) / 255; return v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4); });
    return 0.2126 * c[0] + 0.7152 * c[1] + 0.0722 * c[2];
  };
  KD.contrast = (a, b) => { const x = KD.lum(a), y = KD.lum(b); return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05); };

  /** Farbfeld: Wähler + Hex + Palette. opts: {value, onChange(hex|''), allowEmpty, label, inherit} */
  KD.colorField = function (opts) {
    let val = opts.value || '';
    const eff = () => KD.normHex(val) || KD.normHex(opts.inherit) || '000000';
    const picker = h('input', { type: 'color', class: 'cpick', value: '#' + eff().toLowerCase(), 'aria-label': opts.label + ' wählen' });
    const hex = h('input', { type: 'text', class: 'chex', value: val, maxlength: '7', placeholder: opts.allowEmpty ? (opts.emptyLabel || 'erben') : 'RRGGBB', spellcheck: 'false', 'aria-label': opts.label + ' als Hex-Wert' });
    const apply = (v, fromHex) => {
      val = v; picker.value = '#' + eff().toLowerCase();
      if (!fromHex) hex.value = val;
      hex.classList.remove('bad');
      opts.onChange(val);
    };
    picker.addEventListener('input', () => apply(picker.value.slice(1).toUpperCase()));
    hex.addEventListener('input', () => {
      const t = hex.value.trim();
      if (t === '' && opts.allowEmpty) return apply('', true);
      const n = KD.normHex(t);
      if (n) apply(n, true); else hex.classList.add('bad');
    });
    hex.addEventListener('blur', () => { hex.value = val; hex.classList.remove('bad'); });
    const pal = h('div', { class: 'palette', role: 'group', 'aria-label': 'Palette ' + opts.label }, KD.PALETTE.map((c) =>
      h('button', { type: 'button', class: 'sw', style: { background: '#' + c }, title: '#' + c, 'aria-label': '#' + c, onclick: () => apply(c) })));
    const row = h('div', { class: 'colorrow' }, picker, hex,
      opts.allowEmpty ? h('button', { type: 'button', class: 'btn tiny ghost', title: opts.emptyLabel ? 'Rahmen entfernen' : 'Wert vom normalen Zustand erben', onclick: () => apply('') }, opts.emptyLabel ? 'entfernen' : 'erben') : null);
    return h('div', { class: 'field' }, h('span', { class: 'lbl' }, opts.label), row, pal);
  };

  /* ---------- Tastenkombination aufnehmen ---------- */
  const CODE_MAP = { Space: 'space', Enter: 'enter', NumpadEnter: 'enter', Escape: 'esc', Tab: 'tab', Backspace: 'backspace', Delete: 'delete', Insert: 'insert',
    Home: 'home', End: 'end', PageUp: 'pageup', PageDown: 'pagedown', ArrowUp: 'up', ArrowDown: 'down', ArrowLeft: 'left', ArrowRight: 'right',
    Minus: '-', Equal: '=', Comma: ',', Period: '.', Slash: '/', Backslash: '\\', Semicolon: ';', Quote: "'", BracketLeft: '[', BracketRight: ']', Backquote: '`',
    PrintScreen: 'printscreen', Pause: 'pause', ContextMenu: 'menu', NumpadAdd: 'numadd', NumpadSubtract: 'num-', NumpadMultiply: 'num*', NumpadDivide: 'num/', NumpadDecimal: 'num.' };
  KD.keyFromEvent = function (e) {
    if (['Control', 'Shift', 'Alt', 'Meta', 'AltGraph'].includes(e.key)) return null;
    let k = null; const c = e.code || '';
    if (/^Key[A-Z]$/.test(c)) k = c.slice(3).toLowerCase();
    else if (/^Digit[0-9]$/.test(c)) k = c.slice(5);
    else if (/^Numpad[0-9]$/.test(c)) k = 'num' + c.slice(6);
    else if (/^F([1-9]|1[0-9]|2[0-4])$/.test(c)) k = c.toLowerCase();
    else if (CODE_MAP[c]) k = CODE_MAP[c];
    else if (e.key && e.key.length === 1) k = e.key.toLowerCase();
    return k;
  };
  KD.comboFromEvent = function (e) {
    const k = KD.keyFromEvent(e); if (!k) return null;
    const m = [];
    if (e.ctrlKey) m.push('ctrl'); if (e.altKey) m.push('alt'); if (e.shiftKey) m.push('shift'); if (e.metaKey) m.push('win');
    return m.concat(k).join('+');
  };

  /** Hübsche Darstellung "ctrl+shift+m" als Tastenkappen. */
  KD.keycaps = (combo) => h('span', { class: 'caps' }, String(combo || '').split('+').filter(Boolean).map((p) => h('kbd', null, p.length === 1 ? p.toUpperCase() : p)));

  KD.debounce = (fn, ms) => { let t; return (...a) => { clearTimeout(t); t = setTimeout(() => fn(...a), ms); }; };
  KD.cssFont = (name) => '"' + String(name).replace(/["\\]/g, '') + '", system-ui, sans-serif';
  KD.mm = (px) => (px / 6.5).toLocaleString('de-DE', { minimumFractionDigits: 1, maximumFractionDigits: 1 });
})();
