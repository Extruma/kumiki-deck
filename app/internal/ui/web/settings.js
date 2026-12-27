/* Kumiki Deck – Einstellungen (Dialog): Koppeln, Allgemein, Theme, OBS, Home Assistant, Daten, Log.
   Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE. */
(function () {
  'use strict';
  const KD = window.KD, h = KD.h, S = KD.S;

  const SECTIONS = [['pair', 'Kumiki koppeln', 'link'], ['widget', 'Updates', 'refresh'], ['general', 'Allgemein & Theme', 'gear'], ['obs', 'OBS Studio', 'live'], ['ha', 'Home Assistant', 'home'], ['twitch', 'Twitch', 'live'], ['youtube', 'YouTube', 'play'], ['pcs', 'Mehrere PCs', 'monitor'], ['data', 'Export, Import & Sicherung', 'download'], ['log', 'Protokoll & Fehlerbericht', 'text']];

  let GEN = 0;
  KD.openSettings = function (start) {
    let cur = start || 'pair'; let timer = null;
    const nav = h('nav', { class: 'snav', 'aria-label': 'Einstellungen' });
    const content = h('div', { class: 'scontent', tabindex: -1 });
    const body = h('div', { class: 'settings' }, nav, content);
    const show = (id) => {
      cur = id; clearInterval(timer); timer = null; content.dataset.gen = String(++GEN);
      KD.clear(nav);
      SECTIONS.forEach(([sid, name, ic]) => nav.appendChild(h('button', { type: 'button', class: sid === cur ? 'on' : '', 'aria-current': sid === cur ? 'page' : null, onclick: () => show(sid) }, KD.ico(ic, 16), name)));
      KD.clear(content);
      ({ pair: pairView, widget: widgetView, general: generalView, obs: obsView, ha: haView, twitch: twitchView, youtube: youtubeView, pcs: pcsView, data: (b, g, t) => { dataView(b, g, t); resetView(b); }, log: logView })[cur](content, () => timer, (t) => { timer = t; });
    };
    show(cur);
    KD.modal({ title: 'Einstellungen', body, wide: true, onClose: () => clearInterval(timer),
      actions: [{ label: 'Jetzt speichern', kind: 'primary', onClick: () => { KD.save(); return false; } }, { label: 'Schließen', value: 'close' }] });
  };

  const sect = (title, text) => [h('h3', { class: 'stitle' }, title), text ? h('p', { class: 'dlg-text' }, text) : null];
  const copyBtn = (text, label) => h('button', { class: 'btn tiny', type: 'button', 'aria-label': label || 'Kopieren', onclick: async (e) => { const ok = await KD.copyText(text); KD.toast(ok ? 'Kopiert' : 'Kopieren nicht möglich', ok ? 'ok' : 'err'); } }, KD.ico('copy', 13), 'Kopieren');
  const kv = (k, v, extra) => h('div', { class: 'kv' }, h('span', { class: 'k' }, k), h('code', { class: 'v' }, v), extra || null);

  /* ----- Koppeln: Assistent in 4 Schritten ----- */
  const STEPS = [['Widget', 'Widget am Kumiki'], ['Sender', 'Lokaler Sender'], ['Freigabe', 'Freigaben für den PC'], ['Tasten', 'Tastendrücke zum PC']];
  let pairStep = null;
  let pairMode = (() => { try { return localStorage.getItem('kd.pairMode') || 'auto'; } catch (e) { return 'auto'; } })();
  const lsGet = (k) => { try { return localStorage.getItem(k) === '1'; } catch (e) { return false; } };
  const lsSet = (k, v) => { try { localStorage.setItem(k, v ? '1' : '0'); } catch (e) { /* egal */ } };

  async function pairView(box, getT, setT) {
    box.appendChild(h('div', { class: 'muted' }, 'Lade Verbindungsdaten …'));
    const gen = box.dataset.gen; const alive = () => box.dataset.gen === gen && document.body.contains(box);
    const P = { dev: null, status: S.status, test: null, shown: false, live: [], busy: false };
    try { P.dev = await KD.api('GET', '/api/device'); } catch (e) { if (KD.dead || !alive()) return; KD.clear(box); box.appendChild(h('div', { class: 'note bad', role: 'alert' }, KD.ico('warn', 16), h('span', null, 'Verbindungsdaten konnten nicht geladen werden: ' + e.message))); return; }
    try { P.status = await KD.api('GET', '/api/status'); } catch (e) { /* Status optional */ }
    if (!alive()) return;
    const done = () => {
      const s = P.status || {}, d = P.dev, conn = !!(s.device && s.device.connected);
      return [conn || lsGet('kd.pair1'), conn, !!(s.relay && s.relay.enabled && s.relay.connected), !!(d.sender && d.sender.configured && s.sender && s.sender.lastOk && !s.sender.lastError)];
    };
    if (pairStep == null) { const dn = done(); const i = dn.indexOf(false); pairStep = i < 0 ? 3 : i; }
    const live = (fn) => { const el = h('div', { class: 'live' }); const u = () => { KD.clear(el); const r = fn(); if (r) el.appendChild(r); }; u(); P.live.push(u); return el; };
    const badge = (kind, text) => h('span', { class: 'lv ' + kind }, h('i', { class: 'dot', 'aria-hidden': 'true' }), text);
    /* Relais/Sender ändern sich über eigene Endpunkte: die lokale Konfig-Kopie nachziehen, damit „Speichern“ sie nicht zurücksetzt. */
    const syncCfg = async () => { try { const c = await KD.api('GET', '/api/config'); ['relay', 'sender', 'kumikis'].forEach((k) => { if (c[k] === undefined) return; S.cfg[k] = KD.clone(c[k]); if (S.saved) S.saved[k] = KD.clone(c[k]); }); if (S.saved) S.savedJson = JSON.stringify(S.saved); KD.refresh(); } catch (e) { /* egal */ } };
    const refreshDev = async () => { try { P.dev = await KD.api('GET', '/api/device'); await syncCfg(); } catch (e) { KD.toast(e.message, 'err'); } };
    const redraw = () => draw();

    /* Kopf: Schrittleiste */
    function stepper() {
      const dn = done();
      return h('ol', { class: 'stepper', 'aria-label': 'Schritte der Kopplung' }, STEPS.map(([short, long], i) => h('li', null,
        h('button', { type: 'button', class: 'stp' + (i === pairStep ? ' cur' : '') + (dn[i] ? ' done' : ''), 'aria-current': i === pairStep ? 'step' : null, onclick: () => { pairStep = i; redraw(); } },
          h('span', { class: 'sn' }, dn[i] ? KD.ico('check', 14) : String(i + 1)), h('span', { class: 'st' }, h('b', null, short), h('small', null, dn[i] ? 'erledigt' : i === 3 ? 'optional' : 'offen'))))));
    }

    /* Schritt 1 */
    function step1() {
      const ipIn = h('input', { type: 'text', value: P.dev.kumiki || '', placeholder: 'z. B. 172.16.1.158', spellcheck: 'false', 'aria-label': 'IP-Adresse des Kumiki' });
      const out = h('div', { class: 'testout', role: 'status' });
      const btn = h('button', { class: 'btn primary', type: 'button', onclick: async () => {
        btn.disabled = true; KD.clear(out); out.appendChild(h('span', { class: 'muted small' }, 'Installiere … (bis zu 1 Minute)'));
        let R; try { R = await KD.api('POST', '/api/widget/update', { ip: ipIn.value.trim() }); } catch (e) { R = { ok: false, steps: [{ name: 'Installieren', ok: false, msg: e.message }] }; }
        btn.disabled = false; KD.clear(out);
        const inst = (R.steps || []).some((x) => x.name === 'Widget installieren' && x.ok);
        out.appendChild(h('div', { class: 'note ' + (inst ? 'ok' : 'bad') }, KD.ico(inst ? 'check' : 'warn', 16), h('span', null, inst ? 'Widget ' + (R.to || '') + ' ist installiert. Weiter mit dem Sender.' : 'Installation fehlgeschlagen.')));
        if (!inst) out.appendChild(h('ul', { class: 'steps' }, ...(R.steps || []).filter((x) => !x.ok).map((x) => h('li', null, x.name + (x.msg ? ': ' + x.msg : '')))));
        await refreshDev(); } }, KD.ico('upload', 15), 'Widget installieren');
      return [
        h('p', { class: 'dlg-text' }, 'Das Widget „Kumiki Deck“ zeichnet die Tasten am Kumiki (Firmware ab 0.24). Die App bringt es mit und installiert es direkt – trag dazu die IP-Adresse des Kumiki ein (steht in den Geräteeinstellungen am Kumiki).'),
        h('div', { class: 'row' }, ipIn, btn), out,
        h('p', { class: 'muted small' }, 'Alternativ: extruma-deck.zip in der Weboberfläche des Kumiki unter „Widgets“ hochladen und einschalten.')];
    }

    /* Schritt 2 */
    function step2() {
      const dev = P.dev; const urls = (dev.addresses.length ? dev.addresses : ['<IP-Adresse>']).map((a) => 'https://' + a + ':' + dev.port);
      const tokenV = h('code', { class: 'v' }, P.shown ? dev.token : '•'.repeat(12));
      const eye = h('button', { class: 'btn tiny', type: 'button', 'aria-pressed': String(P.shown), onclick: () => { P.shown = !P.shown; tokenV.textContent = P.shown ? dev.token : '•'.repeat(12); eye.replaceChildren(KD.ico(P.shown ? 'eyeoff' : 'eye', 13), document.createTextNode(P.shown ? ' Verbergen' : ' Anzeigen')); eye.setAttribute('aria-pressed', String(P.shown)); } }, KD.ico(P.shown ? 'eyeoff' : 'eye', 13), P.shown ? ' Verbergen' : ' Anzeigen');
      const ipIn = h('input', { type: 'text', value: dev.kumiki || '', placeholder: 'z. B. 172.16.1.158', spellcheck: 'false', 'aria-label': 'IP-Adresse des Kumiki' });
      const autoOut = h('div', { class: 'testout', role: 'status' });
      const autoBtn = h('button', { class: 'btn primary', type: 'button', onclick: async () => {
        autoBtn.disabled = true; KD.clear(autoOut); autoOut.appendChild(h('span', { class: 'muted small' }, 'Trage ein …'));
        let R; try { R = await KD.api('POST', '/api/widget/grant', { ip: ipIn.value.trim() }); } catch (e) { R = { ok: false, steps: [{ name: 'Eintragen', ok: false, msg: e.message }] }; }
        autoBtn.disabled = false; KD.clear(autoOut);
        autoOut.appendChild(h('div', { class: 'note ' + (R.ok ? 'ok' : 'bad') }, KD.ico(R.ok ? 'check' : 'warn', 16), h('span', null, R.ok ? 'Beide Freigaben sind am Kumiki eingetragen.' : 'Nicht alles hat geklappt – bitte unten von Hand eintragen.')));
        if (!R.ok) autoOut.appendChild(h('ul', { class: 'steps' }, ...(R.steps || []).filter((x) => !x.ok).map((x) => h('li', null, x.name + (x.msg ? ': ' + x.msg : ''))), ...(R.manual || []).map((m) => h('li', null, m))));
        await refreshDev(); } }, KD.ico('check', 15), 'Automatisch eintragen');
      return [
        h('div', { class: 'note', role: 'note' }, KD.ico('info', 16), h('span', null, h('strong', null, 'Am einfachsten: '), 'IP-Adresse des Kumiki eintragen (steht in den Geräteeinstellungen am Kumiki) und auf „Automatisch eintragen“ klicken. Die App trägt Adresse, Fingerabdruck und Token bei beiden Freigaben selbst ein.')),
        h('div', { class: 'row' }, ipIn, autoBtn), autoOut,
        h('h4', { class: 'stitle' }, 'Oder von Hand'),
        h('p', { class: 'dlg-text' }, 'Das Widget hat zwei Freigaben zum PC: „Tastenseiten vom PC“ (', h('code', null, '/api/deck/model'), ') und „Tastendrücke an den PC“ (', h('code', null, '/api/deck/press'), '). Gib am Kumiki beide frei und trage bei beiden dieselben drei Angaben ein. Alles bleibt im Heimnetz.'),
        h('div', { class: 'kvs' },
          h('div', { class: 'kv' }, h('span', { class: 'k' }, 'Adresse'), h('div', { class: 'addrs' }, urls.map((u) => h('div', { class: 'addr' }, h('code', { class: 'v' }, u), copyBtn(u, 'Adresse ' + u + ' kopieren'))))),
          kv('Fingerabdruck (SHA-256)', dev.fingerprint, copyBtn(dev.fingerprint, 'Fingerabdruck kopieren')),
          h('div', { class: 'kv' }, h('span', { class: 'k' }, 'Bearer-Token'), tokenV, eye, copyBtn(dev.token, 'Token kopieren'),
            h('button', { class: 'btn tiny danger', type: 'button', onclick: async () => {
              if (!(await KD.confirm('Token neu erzeugen?', 'Das alte Token wird sofort ungültig. Trag das neue Token danach am Kumiki bei beiden Freigaben ein („Tastenseiten vom PC“ und „Tastendrücke an den PC“), sonst zeigt das Widget „PC offline“.', 'Neu erzeugen', true))) return;
              try { P.dev = await KD.api('POST', '/api/device/token', {}); KD.toast('Neues Token erzeugt', 'ok'); P.shown = false; redraw(); } catch (e) { KD.toast(e.message, 'err'); } } }, KD.ico('refresh', 13), 'Token neu erzeugen'))),
        h('div', { class: 'note', role: 'note' }, KD.ico('info', 16), h('span', null, 'Der Kumiki prüft den Fingerabdruck, der auch nach einem IP-Wechsel gleich bleibt. Bei einem Widget-Update trägt „Widget-Update“ in den Einstellungen die Freigaben wieder ein.')),
        live(() => { const d = P.status && P.status.device; if (!d) return badge('off', 'Status unbekannt'); const ago = KD.ago(d.lastSeen); return d.connected ? badge('ok', 'Der Kumiki ruft die Seiten ab' + (ago ? ' – zuletzt ' + ago : '') + (d.ip ? ' (' + d.ip + ')' : '')) : badge('bad', 'Noch kein Abruf vom Kumiki' + (ago ? ' – zuletzt ' + ago : '')); })];
    }

    /* Schritt 3 */
    function step3() {
      const r = P.dev.relay || {};
      return [
        h('p', { class: 'dlg-text' }, 'Ab Firmware 0.24 schickt der Kumiki jeden Tipp direkt an den PC (kumiki.local_post) und bekommt den neuen Tastenzustand gleich zurück. Dafür reicht die Freigabe „Tastendrücke an den PC“ aus Schritt 3 – kein Internet, kein Tageslimit.'),
        live(() => { const d = P.status && P.status.device; if (!d) return badge('off', 'Status unbekannt'); const ago = KD.ago(d.lastSeen);
          return d.connected ? badge('ok', 'Kumiki verbunden' + (ago ? ' – zuletzt ' + ago : '')) : badge('bad', 'Noch nichts vom Kumiki empfangen – tippe am Gerät auf eine Taste.'); }),
        h('h4', { class: 'stitle' }, 'Altes Relais (ntfy.sh)'),
        h('p', { class: 'dlg-text' }, 'Nur für Widget-Versionen vor 0.3.0 nötig. Ausgeschaltet verbindet sich die App nicht mehr mit dem Internet.'),
        KD.switchEl(!!r.enabled, async (v) => {
          try { await KD.api('PUT', '/api/relay', { enabled: v, server: r.server || 'https://ntfy.sh', topic: r.topic || '', token: r.tokenSet ? KD.MASK : '' }); await refreshDev(); KD.toast(v ? 'Relais eingeschaltet' : 'Relais ausgeschaltet', 'ok'); redraw(); } catch (e) { KD.toast(e.message, 'err'); } }, 'Altes Relais aktiv')];
    }

    /* Schritt 4 */
    function step4() {
      const sd = P.dev.sender || {}; const file = h('input', { type: 'file', accept: 'application/json,.json,.txt', class: 'vh', tabindex: -1, 'aria-label': 'Senderdatei wählen', onchange: async () => {
        const f = file.files[0]; if (!f) return; file.value = '';
        let data; try { if (f.size > 8192) throw 0; data = JSON.parse(await f.text()); if (!data || typeof data !== 'object' || Array.isArray(data) || !data.secret || !data.device || !data.sender) throw 0; } catch (e) { KD.toast('Das ist keine Senderdatei des Kumiki (JSON mit sender, topic, secret, device).', 'err'); return; }
        try { await KD.api('POST', '/api/sender', data); await refreshDev(); P.test = null; KD.toast('Senderdatei importiert', 'ok'); redraw(); } catch (e) { KD.toast('Import fehlgeschlagen: ' + e.message, 'err'); } } });
      const testOut = h('div', { class: 'testout', role: 'status' });
      const paint = () => { KD.clear(testOut); if (P.test) testOut.appendChild(h('div', { class: 'note ' + (P.test.ok ? 'ok' : 'bad') }, KD.ico(P.test.ok ? 'check' : 'warn', 16), h('span', null, (P.test.ok ? 'Test gesendet' : 'Test fehlgeschlagen') + (P.test.status ? ' (HTTP ' + P.test.status + ')' : '') + (P.test.msg ? ': ' + P.test.msg : '') + '.'))); };
      paint();
      const test = h('button', { class: 'btn small', type: 'button', disabled: !sd.configured, onclick: async () => { test.disabled = true; try { P.test = await KD.api('POST', '/api/sender/test', {}); } catch (e) { P.test = { ok: false, msg: e.message }; } test.disabled = false; paint(); } }, KD.ico('play', 14), 'Testen');
      return [
        h('p', { class: 'dlg-text' }, 'Über den lokalen Sender schickt der PC Änderungen sofort an den Kumiki – z. B. wenn du das Mikro am PC stummschaltest oder Tasten änderst. Die Senderdatei enthält auch die Adresse des Kumiki, die die App für die nächsten Schritte braucht. Hinweis: Bei jedem Widget-Update löscht der Kumiki den Sender – dann hier neu koppeln.'),
        h('ol', { class: 'steps' },
          h('li', null, 'Öffne am Kumiki die Widget-Einstellungen von „Kumiki Deck“ und gehe zu ', h('strong', null, '„Lokale Sender“'), '.'),
          h('li', null, 'Lege einen Sender an: Name ', h('code', null, 'PC'), ', Topic ', h('code', null, 'deck'), '.'),
          h('li', null, 'Lade die Senderdatei und importiere sie hier:')),
        h('div', { class: 'row' }, h('button', { class: 'btn', type: 'button', onclick: () => file.click() }, KD.ico('upload', 15), sd.configured ? 'Andere Senderdatei importieren …' : 'Senderdatei importieren …'), file),
        live(() => { const s = P.status && P.status.sender; const c = P.dev.sender && P.dev.sender.configured;
          if (!c) return badge('off', 'Kein Sender eingerichtet');
          const ago = KD.ago(s && s.lastOk);
          return h('div', { class: 'livecol' }, s && s.lastError ? badge('bad', 'Fehler beim Senden: ' + s.lastError) : ago ? badge('ok', 'Sender arbeitet – letzte Meldung ' + ago) : badge('off', 'Sender eingerichtet – noch nichts gesendet'),
            h('span', { class: 'lm' }, 'Kumiki: ' + (P.dev.sender.device || '?') + ' · Topic „' + (P.dev.sender.topic || '') + '“')); }),
        h('div', { class: 'row' }, test, h('button', { class: 'btn small danger', type: 'button', disabled: !sd.configured, onclick: async () => {
          if (!(await KD.confirm('Sender entfernen?', 'Die App sendet dann keine Live-Zustände mehr an den Kumiki. Die Senderdatei am Gerät bleibt bestehen und kann später erneut importiert werden.', 'Entfernen', true))) return;
          try { await KD.api('DELETE', '/api/sender'); await refreshDev(); P.test = null; KD.toast('Sender entfernt', 'ok'); redraw(); } catch (e) { KD.toast(e.message, 'err'); } } }, KD.ico('trash', 14), 'Entfernen')),
        testOut,
        h('div', { class: 'note', role: 'note' }, KD.ico('info', 16), h('span', null, 'Höchstens ein Ereignis pro Sekunde; die App fasst schnelle Änderungen zusammen. Fehler 403 beim Test heißt meistens: Die Senderdatei gehört nicht zu diesem Kumiki oder wurde dort gelöscht.'))];
    }

    const STEP_FN = [step1, step4, step2, step3];
    function updateAll() { P.live.forEach((u) => u()); const old = box.querySelector('.stepper'); if (old) old.replaceWith(stepper()); }
    /* Automatische Einrichtung: IP (+ Passwort) eingeben, App erledigt alles sichtbar Schritt für Schritt */
    let setupTimer = null;
    function autoView() {
      const d = P.dev;
      const ip = h('input', { type: 'text', value: d.kumiki || '', placeholder: 'z. B. 172.16.1.158', spellcheck: 'false', 'aria-label': 'IP-Adresse des Kumiki' });
      const pw = h('input', { type: 'password', value: '', autocomplete: 'off', placeholder: d.kumikiPass ? 'gespeichert – leer lassen zum Behalten' : 'nur falls die Geräteseite gesperrt ist', 'aria-label': 'Passwort der Kumiki-Geräteseite' });
      const nm = h('input', { type: 'text', value: localStorage.getItem('kd.senderName') || d.hostname || 'PC', maxlength: 40, spellcheck: 'false', 'aria-label': 'Name dieses Geräts am Kumiki' });
      const list = h('ol', { class: 'steps setup' });
      const head = h('div', { role: 'status' });
      const ICON = { wait: '○', run: '…', ok: '✓', skip: '–', fail: '✗' };
      const paint = (j) => {
        KD.clear(list); KD.clear(head);
        (j.steps || []).forEach((s) => list.appendChild(h('li', { class: 'st-' + s.state }, h('strong', null, ICON[s.state] + ' ' + s.name), s.msg ? h('span', { class: 'muted small' }, ' – ' + s.msg) : null)));
        if (j.done) head.appendChild(h('div', { class: 'note ' + (j.ok ? 'ok' : 'bad') }, KD.ico(j.ok ? 'check' : 'warn', 16), h('span', null, j.ok ? 'Fertig! Der Kumiki ist eingerichtet – tippe am Gerät auf eine Taste.' : 'Nicht alles hat geklappt. Siehe den markierten Schritt, korrigiere die Angabe und starte erneut – oder richte es unter „Manuell“ ein.')));
        go.disabled = !!j.running;
      };
      let lastBody = null;
      const start = async (force) => {
        try { try { localStorage.setItem('kd.senderName', nm.value.trim()); } catch (e) { /* egal */ } const body = force && lastBody ? Object.assign({}, lastBody, { force: true }) : { ip: ip.value.trim(), password: pw.value, name: nm.value.trim() }; lastBody = body; const j = await KD.api('POST', '/api/setup', body); pw.value = ''; paint(j); clearInterval(setupTimer); setupTimer = setInterval(poll, 700); }
        catch (e) { KD.toast(e.message, 'err'); } };
      const poll = async () => { if (!alive()) { clearInterval(setupTimer); return; } try { const j = await KD.api('GET', '/api/setup'); paint(j); if (!j.running) { clearInterval(setupTimer); setupTimer = null; refreshDev(); KD.setupConflict(j, () => start(true)); } } catch (e) { /* weiter */ } };
      const go = h('button', { class: 'btn primary', type: 'button', onclick: () => start(false) }, KD.ico('check', 15), 'Einrichten');
      KD.api('GET', '/api/setup').then((j) => { if (j && j.steps && j.steps.length) paint(j); if (j && j.running) setupTimer = setInterval(poll, 700); }).catch(() => {});
      return h('section', { class: 'wstep' },
        h('p', { class: 'dlg-text' }, 'Gib die IP-Adresse des Kumiki ein (steht in den Geräteeinstellungen am Kumiki). Ist die Geräteseite mit einem Passwort gesperrt, trag es dazu ein. Die App installiert dann das Widget, koppelt den Sender, trägt die Freigaben ein und testet die Verbindung.'),
        h('div', { class: 'kvs' },
          h('div', { class: 'kv' }, h('span', { class: 'k' }, 'IP-Adresse'), h('div', { class: 'grow' }, ip)),
          h('div', { class: 'kv' }, h('span', { class: 'k' }, 'Passwort (optional)'), h('div', { class: 'grow' }, pw)),
          h('div', { class: 'kv' }, h('span', { class: 'k' }, 'Name dieses Geräts'), h('div', { class: 'grow' }, nm))),
        h('p', { class: 'muted small' }, 'Unter diesem Namen erscheint der PC am Kumiki bei „Lokale Sender“ – z. B. „Büro-PC“ oder „Laptop“. Gibt es den Namen dort schon, wird er ersetzt.'),
        h('div', { class: 'row' }, go), head, list,
        h('p', { class: 'muted small' }, 'Das Passwort bleibt nur in deiner lokalen Konfiguration und erscheint nie im Protokoll. Hinweis: Die Geräteseite des Kumiki arbeitet mit HTTP – Passwort, Token und Senderschlüssel gehen beim Einrichten unverschlüsselt durchs WLAN. Richte den Kumiki deshalb nur im eigenen, vertrauenswürdigen WLAN ein. Die Tastendrücke und Tastenseiten selbst laufen verschlüsselt (HTTPS).'));
    }
    /* Weitere Kumikis an diesem PC (z. B. Streaming + Büro), je mit eigenem Profil */
    function fwView() {
      const st = h('span', { class: 'muted small' });
      const paint = (v) => { st.textContent = v === 'ok' ? ' ✓ Freigabe vorhanden' : v === 'blocked' ? ' ✗ Kumiki Deck wird blockiert' : v === 'unknown' ? ' Keine eigene Freigabe gefunden (Windows fragt beim Start ggf. nach)' : ''; };
      paint(S.status && S.status.firewall);
      return h('section', { class: 'wstep', 'aria-label': 'Windows-Firewall' },
        h('h4', { class: 'stitle' }, 'Windows-Firewall'),
        h('p', { class: 'dlg-text' }, 'Der Kumiki verbindet sich über das Heimnetz mit diesem PC. Hast du beim ersten Start die Windows-Abfrage abgelehnt, ist der Zugriff gesperrt. „Freigabe einrichten“ hebt die Sperre auf und erlaubt den Zugriff nur aus dem eigenen Netz (Windows fragt nach Administratorrechten).'),
        h('div', { class: 'row' },
          h('button', { class: 'btn small primary', type: 'button', onclick: async (e) => { await KD.fixFirewall(e.currentTarget); paint(S.status && S.status.firewall); } }, KD.ico('check', 14), 'Freigabe einrichten'),
          h('button', { class: 'btn small', type: 'button', onclick: async (e) => { const b = e.currentTarget; b.disabled = true; st.textContent = ' prüfe …'; try { const r = await KD.api('POST', '/api/firewall/check', {}); if (S.status) S.status.firewall = r.firewall; paint(r.firewall); } catch (err) { st.textContent = ' ' + err.message; } b.disabled = false; } }, KD.ico('refresh', 14), 'Prüfen'), st));
    }
    function moreView() {
      const list = (S.cfg.kumikis || []);
      const profOpts = (sel) => [h('option', { value: '' }, 'wie Haupt-Kumiki'), ...(S.cfg.profiles || []).map((p) => h('option', { value: p.id, selected: p.id === sel ? '' : null }, p.name))];
      const out = h('div', { role: 'status' });
      const save = async (k, btn) => {
        btn.disabled = true;
        try { const c = await KD.api('POST', '/api/kumikis', k); S.cfg.kumikis = KD.clone(c.kumikis || []); if (S.saved) { S.saved.kumikis = KD.clone(S.cfg.kumikis); S.savedJson = JSON.stringify(S.saved); } KD.toast('Gespeichert', 'ok'); redraw(); }
        catch (e) { KD.toast(e.message, 'err'); btn.disabled = false; }
      };
      const runSetup = async (k, force) => {
        KD.clear(out); const steps = h('ol', { class: 'steps setup' }); out.appendChild(h('p', { class: 'muted small' }, 'Richte „' + k.name + '“ ein …')); out.appendChild(steps);
        const ICON = { wait: '○', run: '…', ok: '✓', skip: '–', fail: '✗' };
        const paint = (j) => { KD.clear(steps); (j.steps || []).forEach((s) => steps.appendChild(h('li', { class: 'st-' + s.state }, h('strong', null, ICON[s.state] + ' ' + s.name), s.msg ? h('span', { class: 'muted small' }, ' – ' + s.msg) : null))); if (j.done) steps.appendChild(h('li', null, h('div', { class: 'note ' + (j.ok ? 'ok' : 'bad') }, KD.ico(j.ok ? 'check' : 'warn', 16), h('span', null, j.ok ? '„' + k.name + '“ ist eingerichtet.' : 'Nicht alles hat geklappt – siehe den markierten Schritt.')))); };
        try { paint(await KD.api('POST', '/api/setup', { kumiki: k.id, force: !!force, name: localStorage.getItem('kd.senderName') || P.dev.hostname || 'PC' })); } catch (e) { KD.toast(e.message, 'err'); return; }
        clearInterval(setupTimer);
        setupTimer = setInterval(async () => { if (!alive()) { clearInterval(setupTimer); return; } try { const j = await KD.api('GET', '/api/setup'); paint(j); if (!j.running) { clearInterval(setupTimer); setupTimer = null; syncCfg(); KD.setupConflict(j, () => runSetup(k, true)); } } catch (e) { /* weiter */ } }, 700);
      };
      const row = (k) => {
        const nm = h('input', { type: 'text', value: k.name || '', maxlength: 30, 'aria-label': 'Name' });
        const ip = h('input', { type: 'text', value: k.ip || '', placeholder: 'z. B. 192.168.178.43', spellcheck: 'false', 'aria-label': 'IP-Adresse' });
        const pr = h('select', { 'aria-label': 'Profil' }, ...profOpts(k.profile || ''));
        const pw = h('input', { type: 'password', value: '', autocomplete: 'off', placeholder: k.pass ? 'gespeichert' : 'Passwort (optional)', 'aria-label': 'Passwort der Geräteseite' });
        const data = () => ({ id: k.id, name: nm.value.trim(), ip: ip.value.trim(), profile: pr.value, pass: pw.value || (k.pass ? KD.MASK : '') });
        const sv = h('button', { class: 'btn small primary', type: 'button', onclick: () => save(data(), sv) }, KD.ico('check', 14), k.id ? 'Speichern' : 'Hinzufügen');
        const st = (P.status && P.status.kumikis || []).find((x) => x.id === k.id);
        return h('div', { class: 'kcard' },
          h('div', { class: 'row' }, nm, ip, pr, pw),
          h('div', { class: 'row' }, sv,
            k.id ? h('button', { class: 'btn small', type: 'button', onclick: () => runSetup(k) }, KD.ico('refresh', 14), 'Einrichten') : null,
            k.id ? h('button', { class: 'btn small danger', type: 'button', onclick: async () => {
              if (!(await KD.confirm('„' + k.name + '“ entfernen?', 'Die App bedient diesen Kumiki dann nicht mehr. Das Widget am Gerät bleibt installiert.', 'Entfernen', true))) return;
              try { const c = await KD.api('POST', '/api/kumikis/remove', { id: k.id }); S.cfg.kumikis = KD.clone(c.kumikis || []); if (S.saved) { S.saved.kumikis = KD.clone(S.cfg.kumikis); S.savedJson = JSON.stringify(S.saved); } redraw(); } catch (e) { KD.toast(e.message, 'err'); } } }, KD.ico('trash', 14), 'Entfernen') : null,
            k.id ? live(() => { const s2 = (P.status && P.status.kumikis || []).find((x) => x.id === k.id) || st; const ago = s2 && KD.ago(s2.lastSeen);
              return s2 && s2.connected ? badge('ok', 'verbunden' + (ago ? ' – zuletzt ' + ago : '')) : badge(s2 && s2.sender ? 'off' : 'bad', s2 && s2.sender ? 'noch kein Abruf' + (ago ? ' – zuletzt ' + ago : '') : 'noch nicht eingerichtet'); }) : null));
      };
      return h('section', { class: 'wstep', 'aria-label': 'Weitere Kumikis' },
        h('h4', { class: 'stitle' }, 'Weitere Kumikis an diesem PC'),
        h('p', { class: 'dlg-text' }, 'Du kannst bis zu 8 weitere Kumikis mit diesem PC verbinden – z. B. einen fürs Streaming und einen fürs Büro. Jeder zeigt ein eigenes Profil (oder dasselbe wie der Haupt-Kumiki) und blättert unabhängig. Nach dem Hinzufügen auf „Einrichten“ klicken: Die App installiert das Widget, koppelt den Sender und trägt die Freigaben ein.'),
        ...list.map(row), list.length < 8 ? row({ id: '', name: '', ip: '', profile: '' }) : null, out);
    }
    function modeSwitch() {
      return h('div', { class: 'row', style: 'justify-content:space-between;align-items:center' },
        h('strong', null, 'Einrichtung'),
        KD.segmented([['auto', 'Automatisch'], ['manual', 'Manuell']], pairMode, (v) => { pairMode = v; try { localStorage.setItem('kd.pairMode', v); } catch (e) { /* egal */ } redraw(); }, 'Art der Einrichtung'));
    }

    function draw() {
      const keepScroll = box.scrollTop; P.live = []; KD.clear(box);
      box.appendChild(modeSwitch());
      if (pairMode === 'auto') { box.appendChild(autoView()); box.appendChild(fwView()); box.appendChild(moreView()); box.scrollTop = keepScroll; return; }
      box.appendChild(stepper());
      box.appendChild(h('section', { class: 'wstep', 'aria-label': 'Schritt ' + (pairStep + 1) + ': ' + STEPS[pairStep][1] },
        h('h4', { class: 'wtitle' }, h('span', { class: 'wn' }, String(pairStep + 1)), STEPS[pairStep][1]), STEP_FN[pairStep]()));
      box.appendChild(h('div', { class: 'wnav' },
        h('button', { class: 'btn', type: 'button', disabled: pairStep === 0, onclick: () => { pairStep--; redraw(); } }, 'Zurück'),
        h('span', { class: 'muted small' }, 'Schritt ' + (pairStep + 1) + ' von 4'),
        pairStep < 3 ? h('button', { class: 'btn primary', type: 'button', onclick: () => { pairStep++; redraw(); } }, 'Weiter') : h('span', { class: 'wspacer' })));
      box.scrollTop = keepScroll;
    }
    KD.clear(box); draw();
    setT(setInterval(async () => {
      if (!alive() || KD.dead) return;
      try { P.status = await KD.api('GET', '/api/status'); if (alive()) updateAll(); } catch (e) { /* nächster Versuch */ }
    }, 2500));
  }

  /* ----- Widget-Update ----- */
  async function widgetView(box) {
    const gen = box.dataset.gen; const alive = () => box.dataset.gen === gen;
    const badge = (kind, text) => h('span', { class: 'lv ' + kind }, h('i', { class: 'dot', 'aria-hidden': 'true' }), text);
    const g = S.cfg.general || (S.cfg.general = {});
    sect('App (Kumiki Deck)', 'Installiert: Version ' + ((S.status && S.status.version) || '?') + '. Die App fragt einmal täglich bei GitHub (Extruma/kumiki-deck → Releases) nach einer neuen Version.').forEach((n) => n && box.appendChild(n));
    const upOut = h('div', { class: 'testout', role: 'status' });
    const instB = h('button', { class: 'btn primary', type: 'button', style: 'display:none' }, KD.ico('download', 15), 'Jetzt installieren');
    const paintUp = (u) => {
      KD.clear(upOut); instB.style.display = 'none'; if (!u || !u.checked) return;
      upOut.appendChild(h('div', { class: 'note ' + (u.available ? 'ok' : u.error ? 'bad' : '') }, KD.ico(u.available ? 'download' : u.error ? 'warn' : 'check', 16),
        h('span', null, u.available ? ['Version ' + u.latest + ' ist verfügbar. ', u.url ? h('a', { href: u.url, target: '_blank', rel: 'noopener' }, 'Änderungen ansehen') : null] : u.error ? 'Prüfung fehlgeschlagen: ' + u.error : 'Die App ist aktuell.')));
      if (u.available && u.download && S.status && S.status.os === 'windows') instB.style.display = '';
    };
    instB.onclick = async () => {
      const ok = await KD.confirm('Update installieren?', 'Die App lädt die neue Version von GitHub, prüft die Prüfsumme, ersetzt die EXE und startet neu. Danach kurz „Widget aktualisieren“ ausführen, falls die neue Version ein neues Widget mitbringt.', 'Installieren', false);
      if (!ok) return;
      instB.disabled = true; KD.clear(instB); instB.appendChild(KD.ico('refresh', 15)); instB.appendChild(document.createTextNode(' Lädt …'));
      try { const r = await KD.api('POST', '/api/update/install', {}); KD.toast('Version ' + r.version + ' installiert – die App startet neu. Seite in ein paar Sekunden neu laden.', 'ok'); setTimeout(() => location.reload(), 8000); }
      catch (e) { KD.toast('Update fehlgeschlagen: ' + e.message, 'err'); instB.disabled = false; KD.clear(instB); instB.appendChild(KD.ico('download', 15)); instB.appendChild(document.createTextNode('Jetzt installieren')); }
    };
    paintUp(S.status && S.status.update);
    box.appendChild(h('div', { class: 'row' }, instB, h('button', { class: 'btn', type: 'button', onclick: async (e) => { const b = e.currentTarget; b.disabled = true; try { const u = await KD.api('POST', '/api/update/check', {}); if (S.status) S.status.update = u; paintUp(u); KD.renderStatus && KD.renderStatus(); } catch (err) { paintUp({ checked: 1, error: err.message }); } b.disabled = false; } }, KD.ico('refresh', 14), 'Jetzt prüfen')));
    box.appendChild(upOut);
    if (S.status && S.status.winget) box.appendChild(h('div', { class: 'note', role: 'note' }, KD.ico('info', 16), h('span', null, 'Über winget installiert. Du kannst hier oder mit ', h('code', null, 'winget upgrade Extruma.KumikiDeck'), ' aktualisieren – beides funktioniert, deine Einstellungen bleiben erhalten.')));
    box.appendChild(KD.switchEl(!g.noUpdates, (v) => KD.mutate(() => { g.noUpdates = !v; }, { soft: true }), 'Täglich nach neuen Versionen suchen'));
    sect('Widget auf dem Kumiki', 'Die App bringt das passende Widget mit. „Aktualisieren“ installiert es auf dem Kumiki und trägt danach Relais, Ton und die Freigabe für den PC automatisch wieder ein. Deine Tasten liegen ohnehin in der App und bleiben erhalten.').forEach((n) => n && box.appendChild(n));
    const info = h('div', { class: 'livecol', role: 'status' }, badge('off', 'Prüfe Kumiki …'));
    const out = h('div', { class: 'testout', role: 'status' });
    const btn = h('button', { class: 'btn primary', type: 'button', disabled: true }, KD.ico('refresh', 15), 'Widget aktualisieren');
    box.appendChild(info); box.appendChild(h('div', { class: 'row' }, btn)); box.appendChild(out);
    let W = null;
    async function load() {
      try { W = await KD.api('GET', '/api/widget'); } catch (e) { W = { msg: e.message }; }
      if (!alive()) return;
      KD.clear(info);
      const newer = W.installed && W.bundled && W.installed !== W.bundled;
      if (!W.reachable) info.appendChild(badge('bad', W.msg || 'Kumiki nicht erreichbar'));
      else if (!W.installed) info.appendChild(badge('off', 'Widget noch nicht auf dem Kumiki installiert'));
      else info.appendChild(badge(newer ? 'bad' : 'ok', newer ? 'Update verfügbar' : 'Widget ist aktuell'));
      info.appendChild(h('span', { class: 'lm' }, 'Auf dem Kumiki: ' + (W.installed || '–') + ' · in der App: ' + (W.bundled || '?')));
      btn.disabled = !W.reachable;
      KD.clear(btn); btn.appendChild(KD.ico('refresh', 15)); btn.appendChild(document.createTextNode(W.installed ? 'Widget aktualisieren' : 'Widget installieren'));
    }
    // Update = derselbe Ablauf wie die automatische Einrichtung (entsperren, installieren, Sender, Freigaben, Test)
    const ICON = { wait: '○', run: '…', ok: '✓', skip: '–', fail: '✗' };
    let tm = null;
    const paint = (j) => {
      KD.clear(out);
      if (j.done) out.appendChild(h('div', { class: 'note ' + (j.ok ? 'ok' : 'bad') }, KD.ico(j.ok ? 'check' : 'warn', 16), h('span', null, j.ok ? 'Fertig: Widget ' + (W && W.bundled || '') + ' ist installiert und eingerichtet.' : 'Nicht alles hat geklappt – siehe markierten Schritt.')));
      out.appendChild(h('ol', { class: 'steps setup' }, ...(j.steps || []).map((s) => h('li', null, h('strong', null, ICON[s.state] + ' ' + s.name), s.msg ? h('span', { class: 'muted small' }, ' – ' + s.msg) : null))));
    };
    btn.onclick = async (ev, force) => {
      btn.disabled = true;
      try { paint(await KD.api('POST', '/api/setup', force === true ? { force: true } : {})); } catch (e) { KD.clear(out); out.appendChild(h('div', { class: 'note bad' }, KD.ico('warn', 16), h('span', null, e.message))); btn.disabled = false; return; }
      clearInterval(tm);
      tm = setInterval(async () => {
        if (!alive()) { clearInterval(tm); return; }
        try { const j = await KD.api('GET', '/api/setup'); paint(j); if (!j.running) { clearInterval(tm); btn.disabled = false; load(); KD.setupConflict(j, () => btn.onclick(null, true)); } } catch (e) { /* weiter */ }
      }, 700);
    };
    load();
  }

  /* ----- Allgemein & Theme ----- */
  function generalView(box) {
    const g = S.cfg.general || (S.cfg.general = {}); const t = S.cfg.theme || (S.cfg.theme = {});
    sect('Allgemein').forEach((n) => n && box.appendChild(n));
    if (S.status && S.status.os === 'windows') box.appendChild(KD.switchEl(!!g.autostart, async (v) => {
      try { const r = await KD.api('POST', '/api/autostart', { enabled: v }); g.autostart = r.enabled; if (S.saved) { S.saved.general.autostart = r.enabled; S.savedJson = JSON.stringify(S.saved); } KD.toast(r.enabled ? 'Autostart aktiviert' : 'Autostart ausgeschaltet', 'ok'); KD.refresh(); }
      catch (e) { KD.toast('Autostart nicht änderbar: ' + e.message, 'err'); KD.clear(box); generalView(box); }
    }, 'Kumiki Deck mit Windows starten'));
    box.appendChild(KD.switchEl(!!g.portrait, (v) => KD.setOrientation(v), 'Kumiki hochkant (Standard) – aus = quer für die Halterung. Beim Umschalten tauschen alle Seiten Zeilen und Spalten. Auch oben in der Vorschau umschaltbar.'));
    box.appendChild(KD.switchEl(g.clickSound !== false, (v) => KD.mutate(() => { g.clickSound = v; }, { soft: true }), 'Klickton am Gerät: kurzer Ton bei jedem Tipp (wirkt, sobald das Widget das Modell geladen hat)'));
    sect('Passwort für diese Oberfläche', 'Optional: Wer die Einstellungen öffnet, muss dann dieses Passwort eingeben – auch über das Tray-Symbol. Gespeichert wird nur ein sicherer Hash.').forEach((n) => n && box.appendChild(n));
    {
      const st = h('p', { class: 'muted small', role: 'status' }, 'Prüfe …');
      const cur = h('input', { type: 'password', autocomplete: 'current-password', placeholder: 'Aktuelles Passwort', 'aria-label': 'Aktuelles Passwort' });
      const nw = h('input', { type: 'password', autocomplete: 'new-password', placeholder: 'Neues Passwort (mind. 8 Zeichen)', 'aria-label': 'Neues Passwort' });
      const rp = h('input', { type: 'password', autocomplete: 'new-password', placeholder: 'Neues Passwort wiederholen', 'aria-label': 'Neues Passwort wiederholen' });
      const send = async (n) => {
        if (n && n !== rp.value) { KD.toast('Die Passwörter stimmen nicht überein.', 'err'); return; }
        try { const r = await KD.api('POST', '/api/uipass', { current: cur.value, new: n }); KD.setAuth(r.token || ''); cur.value = nw.value = rp.value = ''; KD.toast(r.required ? 'Passwortschutz ist aktiv' : 'Passwortschutz ausgeschaltet', 'ok'); paint(r.required); }
        catch (e) { KD.toast(e.message, 'err'); }
      };
      const setB = h('button', { class: 'btn small primary', type: 'button', onclick: () => send(nw.value) }, KD.ico('key', 14), 'Passwort setzen');
      const offB = h('button', { class: 'btn small danger', type: 'button', onclick: () => send('') }, 'Schutz ausschalten');
      const paint = (req) => { st.textContent = req ? 'Passwortschutz ist aktiv.' : 'Kein Passwort gesetzt.'; cur.hidden = !req; offB.hidden = !req; setB.lastChild.textContent = req ? 'Passwort ändern' : 'Passwort setzen'; };
      KD.api('GET', '/api/auth').then((a) => paint(a.required)).catch(() => paint(false));
      box.appendChild(st); box.appendChild(h('div', { class: 'form' }, cur, nw, rp)); box.appendChild(h('div', { class: 'row' }, setB, offB));
    }
    const ui = S.cfg.ui || (S.cfg.ui = {});
    box.appendChild(KD.switchEl(!!ui.openOnStart, (v) => KD.mutate(() => { ui.openOnStart = v; }, { soft: true }), 'Diese Oberfläche beim Start im Browser öffnen'));
    sect('Theme für neue Tasten', 'Diese Werte bekommt jede neu angelegte Taste. Bestehende Tasten ändern sich nicht.').forEach((n) => n && box.appendChild(n));
    box.appendChild(h('div', { class: 'two' },
      KD.colorField({ label: 'Tastenfarbe', value: t.bg || '', onChange: (v) => KD.mutate(() => { t.bg = v; }, { soft: true, key: 'th-bg' }) }),
      KD.colorField({ label: 'Schriftfarbe', value: t.fg || '', onChange: (v) => KD.mutate(() => { t.fg = v; }, { soft: true, key: 'th-fg' }) })));
    box.appendChild(KD.colorField({ label: 'Akzentfarbe: Seitenpunkte am Gerät (wirkt nach dem Speichern)', value: t.accent || '', onChange: (v) => KD.mutate(() => { t.accent = v; }, { soft: true, key: 'th-ac' }) }));
    const rad = h('input', { type: 'number', min: 0, max: 40, value: t.radius != null ? t.radius : 12, class: 'num', 'aria-label': 'Standard-Radius', oninput: (e) => KD.mutate(() => { t.radius = Math.max(0, Math.min(40, +e.target.value || 0)); }, { soft: true, key: 'th-r' }) });
    const font = h('select', { 'aria-label': 'Standardschrift', onchange: (e) => KD.mutate(() => { t.font = e.target.value; }, { soft: true }) },
      [h('option', { value: '' }, 'Systemschrift')].concat(S.fonts.map((f) => h('option', { value: f, selected: f === t.font }, f))));
    box.appendChild(h('div', { class: 'two' }, KD.field('Eckenradius', h('div', { class: 'slrow' }, rad, h('span', { class: 'unit' }, 'px'))), KD.field('Schrift', font)));
  }

  /* ----- Integrationen ----- */
  function secretField(label, value, onChange, hint) {
    const i = h('input', { type: 'password', value: value || '', autocomplete: 'new-password', spellcheck: 'false', oninput: (e) => { onChange(e.target.value); h2.textContent = e.target.value === KD.MASK ? 'Gespeichert – bleibt unverändert, solange du nichts änderst.' : ''; } });
    i.addEventListener('focus', () => { if (i.value === KD.MASK) i.select(); });
    const h2 = h('span', { class: 'hint' }, value === KD.MASK ? 'Gespeichert – bleibt unverändert, solange du nichts änderst.' : (hint || ''));
    return h('label', { class: 'field' }, h('span', { class: 'lbl' }, label), i, h2);
  }
  function obsView(box) {
    const o = S.cfg.integrations.obs; sect('OBS Studio', 'Die App steuert OBS über dessen WebSocket (in OBS unter Werkzeuge > WebSocket-Servereinstellungen).').forEach((n) => n && box.appendChild(n));
    box.appendChild(KD.switchEl(!!o.enabled, (v) => KD.mutate(() => { o.enabled = v; }, { soft: true }), 'OBS-Anbindung aktiv'));
    box.appendChild(KD.field('WebSocket-Adresse', h('input', { type: 'text', value: o.url || '', placeholder: 'ws://127.0.0.1:4455', oninput: (e) => KD.mutate(() => { o.url = e.target.value; }, { soft: true, key: 'obs-url' }) })));
    box.appendChild(secretField('Passwort', o.password, (v) => KD.mutate(() => { o.password = v; }, { soft: true, key: 'obs-pw' }), 'Leer lassen, wenn in OBS kein Passwort gesetzt ist.'));
    const st = S.status && S.status.obs;
    box.appendChild(h('div', { class: 'note', role: 'note' }, KD.ico('info', 16), h('span', null, 'Status: ' + (!st ? 'unbekannt' : !st.enabled ? 'aus' : st.connected ? 'verbunden' + (st.scene ? ' (Szene: ' + st.scene + ')' : '') : 'nicht verbunden') + '. Änderungen greifen nach dem Speichern.')));
  }
  function haView(box) {
    const o = S.cfg.integrations.homeassistant; sect('Home Assistant', 'Erzeuge in Home Assistant unter deinem Profil ein „Langlebiges Zugriffstoken“ und trage es hier ein.').forEach((n) => n && box.appendChild(n));
    box.appendChild(KD.switchEl(!!o.enabled, (v) => KD.mutate(() => { o.enabled = v; }, { soft: true }), 'Home-Assistant-Anbindung aktiv'));
    box.appendChild(KD.field('Adresse', h('input', { type: 'text', value: o.url || '', placeholder: 'http://homeassistant.local:8123', oninput: (e) => KD.mutate(() => { o.url = e.target.value; }, { soft: true, key: 'ha-url' }) })));
    box.appendChild(secretField('Zugriffstoken', o.token, (v) => KD.mutate(() => { o.token = v; }, { soft: true, key: 'ha-tk' })));
    const st = S.status && S.status.ha;
    box.appendChild(h('div', { class: 'note', role: 'note' }, KD.ico('info', 16), h('span', null, 'Status: ' + (!st ? 'unbekannt' : !st.enabled ? 'aus' : st.ok ? 'verbunden' : 'nicht erreichbar') + '. Änderungen greifen nach dem Speichern.')));
  }

  function twitchView(box) {
    const ig = S.cfg.integrations; if (!ig.twitch) ig.twitch = {}; const o = ig.twitch;
    sect('Twitch', 'Tasten können anzeigen, ob ein Kanal live ist und wie viele Zuschauer er hat: bei einer Taste unter „Zustand“ die Statusquelle „Twitch-Kanal ist live“ wählen und den Link einfügen.').forEach((n) => n && box.appendChild(n));
    box.appendChild(h('div', { class: 'note', role: 'note' }, KD.ico('info', 16), h('span', null, 'Ohne eigene Zugangsdaten fragt die App den kostenlosen Dienst decapi.me ab (bis 20 Kanäle; übertragen wird nur der Kanalname). Mit einer eigenen Twitch-App (dev.twitch.tv → Your Console → Applications → Register, Kategorie „Application Integration“, OAuth-Redirect http://localhost) fragt sie direkt die offizielle Twitch-API ab.')));
    box.appendChild(KD.field('Client-ID (optional)', h('input', { type: 'text', value: o.clientId || '', spellcheck: 'false', autocomplete: 'off', oninput: (e) => KD.mutate(() => { o.clientId = e.target.value.trim(); }, { soft: true, key: 'tw-id' }) })));
    box.appendChild(secretField('Client-Secret (optional)', o.secret, (v) => KD.mutate(() => { o.secret = v.trim(); }, { soft: true, key: 'tw-sec' })));
    const st = S.status && S.status.twitch;
    box.appendChild(h('div', { class: 'note', role: 'note' }, KD.ico('info', 16), h('span', null, 'Status: ' + (!st || !st.active ? 'keine Taste nutzt Twitch' : (st.ok ? 'abgefragt über ' : 'Fehler bei ') + st.source + ' (' + Object.keys(st.streams || {}).length + ' Kanäle, alle 60 s)') + '. Änderungen greifen nach dem Speichern.')));
  }

  function youtubeView(box) {
    const ig = S.cfg.integrations; if (!ig.youtube) ig.youtube = {}; const o = ig.youtube;
    sect('YouTube', 'Tasten können anzeigen, ob ein YouTube-Kanal live ist und wie viele Zuschauer zusehen: bei einer Taste unter „Zustand“ die Statusquelle „YouTube-Kanal ist live“ wählen und den Kanal-Link (youtube.com/@Name) einfügen.').forEach((n) => n && box.appendChild(n));
    box.appendChild(h('div', { class: 'note', role: 'note' }, KD.ico('info', 16), h('span', null, 'Die App liest dafür alle 60 s die öffentliche Live-Seite des Kanals (bis 20 Kanäle). Optional: Mit einem eigenen API-Schlüssel (Google Cloud Console → „YouTube Data API v3“ aktivieren → Anmeldedaten → API-Schlüssel) kommt die Zuschauerzahl direkt aus der offiziellen API (1 Quota-Einheit je Abfrage).')));
    box.appendChild(secretField('API-Schlüssel (optional)', o.apiKey, (v) => KD.mutate(() => { o.apiKey = v.trim(); }, { soft: true, key: 'yt-key' })));
    const st = S.status && S.status.youtube;
    box.appendChild(h('div', { class: 'note', role: 'note' }, KD.ico('info', 16), h('span', null, 'Status: ' + (!st || !st.active ? 'keine Taste nutzt YouTube' : (st.ok ? 'abgefragt über ' : 'Fehler bei ') + st.source + ' (' + Object.keys(st.streams || {}).length + ' Kanäle, alle 60 s)') + '. Änderungen greifen nach dem Speichern.')));
  }

  /* ----- Export / Import ----- */
  function dataView(box) {
    sect('Export', 'Speichert deine Konfiguration als Datei – ohne Passwörter und Tokens.').forEach((n) => n && box.appendChild(n));
    box.appendChild(h('button', { class: 'btn', type: 'button', onclick: async () => { try { await KD.download('/api/export', 'kumikideck-config.json'); KD.toast('Konfiguration exportiert', 'ok'); } catch (e) { if (!KD.dead) KD.toast('Export fehlgeschlagen: ' + e.message, 'err'); } } }, KD.ico('download', 15), 'Konfiguration exportieren'));
    sect('Import', 'Ersetzt deine Profile und Einstellungen durch den Inhalt einer Exportdatei. Passwörter und Tokens bleiben erhalten.').forEach((n) => n && box.appendChild(n));
    const f = h('input', { type: 'file', accept: 'application/json,.json', class: 'vh', tabindex: -1, 'aria-label': 'Exportdatei wählen', onchange: async () => {
      const file = f.files[0]; if (!file) return; f.value = '';
      let data; try { data = JSON.parse(await file.text()); if (!data || !Array.isArray(data.profiles)) throw 0; } catch (e) { KD.toast('Das ist keine gültige Exportdatei.', 'err'); return; }
      const ok = await KD.confirm('Konfiguration importieren?', 'Deine aktuelle Konfiguration wird ersetzt' + (KD.isDirty() ? ' – ungespeicherte Änderungen gehen verloren' : '') + '. Gespeicherte Zugangsdaten bleiben erhalten.', 'Importieren', true);
      if (!ok) return;
      try { const res = await KD.api('POST', '/api/import', data); KD.reload(res); KD.toast('Konfiguration importiert', 'ok'); } catch (e) { KD.toast('Import fehlgeschlagen: ' + e.message, 'err'); }
    } });
    box.appendChild(h('button', { class: 'btn', type: 'button', onclick: () => f.click() }, KD.ico('upload', 15), 'Datei importieren …')); box.appendChild(f);
    sect('Sicherungen', 'Die App sichert die Konfiguration automatisch vor jedem App-Update, vor jedem Import, vor der Einrichtung und vor einer Wiederherstellung (die letzten 10 bleiben erhalten). Zugangsdaten bleiben beim Wiederherstellen die aktuellen.').forEach((n) => n && box.appendChild(n));
    const bl = h('div', { class: 'backups' }, h('p', { class: 'muted small' }, 'Lade …'));
    const reason = (n) => { const m = n.match(/^config-(\d{8})-(\d{6})-(.+)\.json$/); if (!m) return [n, '']; const d = m[1], t = m[2]; return [d.slice(6, 8) + '.' + d.slice(4, 6) + '.' + d.slice(0, 4) + ' ' + t.slice(0, 2) + ':' + t.slice(2, 4), m[3].replace(/^vor-update-/, 'vor Update von ').replace(/^vor-/, 'vor ').replace(/-/g, ' ')]; };
    const paintB = (list) => {
      KD.clear(bl);
      if (!list.length) { bl.appendChild(h('p', { class: 'muted small' }, 'Noch keine Sicherung vorhanden.')); return; }
      list.forEach((x) => { const [when, why] = reason(x.name);
        bl.appendChild(h('div', { class: 'row', style: 'justify-content:space-between;align-items:center;padding:6px 0;border-bottom:1px solid var(--line)' },
          h('span', null, h('strong', null, when), h('span', { class: 'muted small' }, '  ' + why)),
          h('button', { class: 'btn small', type: 'button', onclick: async () => {
            const ok = await KD.confirm('Sicherung wiederherstellen?', 'Die aktuelle Konfiguration wird durch die Sicherung vom ' + when + ' ersetzt (sie wird vorher selbst gesichert).' + (KD.isDirty() ? ' Ungespeicherte Änderungen gehen verloren.' : ''), 'Wiederherstellen', true);
            if (!ok) return;
            try { const res = await KD.api('POST', '/api/backups/restore', { name: x.name }); KD.reload(res); KD.toast('Sicherung wiederhergestellt', 'ok'); } catch (e) { KD.toast('Wiederherstellen fehlgeschlagen: ' + e.message, 'err'); }
          } }, KD.ico('refresh', 14), 'Wiederherstellen'))); });
    };
    box.appendChild(bl);
    box.appendChild(h('button', { class: 'btn', type: 'button', onclick: async () => { try { const r = await KD.api('POST', '/api/backups', {}); paintB(r.backups || []); KD.toast('Konfiguration gesichert', 'ok'); } catch (e) { KD.toast('Sicherung fehlgeschlagen: ' + e.message, 'err'); } } }, KD.ico('download', 15), 'Jetzt sichern'));
    KD.api('GET', '/api/backups').then((r) => paintB(r.backups || [])).catch(() => paintB([]));
  }
  KD.reload = function (cfg) {
    S.cfg = cfg; S.saved = KD.clone(cfg); S.savedJson = JSON.stringify(cfg); S.undo = []; S.redo = []; S.err = null; S.sel = null; S.pi = Math.max(0, cfg.profiles.findIndex((p) => p.id === cfg.activeProfile)); S.gi = 0; KD.renderAll();
  };

  /* ----- Log ----- */
  /* ----- Zurücksetzen: wie beim ersten Start ----- */
  function resetView(box) {
    sect('Alles zurücksetzen', 'Setzt Kumiki Deck auf den ersten Start zurück: Tasten, Profile, Verbindungen (OBS, Home Assistant …), gekoppelte Kumikis und PCs werden gelöscht. Vorher wird automatisch eine Sicherung angelegt, die du hier oben wieder zurückholen kannst.').forEach((n) => n && box.appendChild(n));
    box.appendChild(h('button', { class: 'btn danger', type: 'button', onclick: async () => {
      const dev = KD.switchEl(true, () => {}, 'Kumiki Deck auch vom Kumiki entfernen (Widget, Freigaben und Sender)');
      const r = await KD.modal({ title: 'Wirklich alles zurücksetzen?', body: h('div', { class: 'form' },
        h('p', { class: 'dlg-text' }, 'Danach startet die App wie beim ersten Mal (mit Willkommen und Tour). Der Kumiki muss neu eingerichtet werden.'), dev),
        actions: [{ label: 'Abbrechen', value: null }, { label: 'Zurücksetzen', kind: 'danger', value: 'go' }] });
      if (r !== 'go') return;
      KD.toast('Setze zurück …');
      try {
        const res = await KD.api('POST', '/api/reset', { device: dev.querySelector('input').checked });
        const bad = (res.steps || []).filter((x) => !x.ok);
        await KD.modal({ title: 'Zurückgesetzt', body: h('ul', { class: 'small' }, ...(res.steps || []).map((x) => h('li', null, (x.ok ? '✓ ' : '✗ ') + x.name + (x.msg ? ' – ' + x.msg : '')))),
          actions: [{ label: bad.length ? 'Verstanden, neu laden' : 'Neu starten', kind: 'primary', primary: true, value: 'ok' }] });
        location.reload();
      } catch (e) { KD.toast('Zurücksetzen fehlgeschlagen: ' + e.message, 'err'); }
    } }, KD.ico('trash', 15), 'Alles zurücksetzen …'));
  }

  /* ----- Mehrere PCs: alle Kumikis hängen am Haupt-PC, gekoppelte PCs bearbeiten dieselben Decks ----- */
  async function pcsView(box) {
    const gen = box.dataset.gen; const alive = () => box.dataset.gen === gen && document.body.contains(box);
    const setPCs = (c) => { S.cfg.pcs = KD.clone(c.pcs || []); if (S.saved) { S.saved.pcs = KD.clone(S.cfg.pcs); S.savedJson = JSON.stringify(S.saved); } };
    const link = S.status && S.status.link;
    sect('Mehrere PCs', 'Alle Kumikis hängen an einem Haupt-PC. Gekoppelte PCs zeigen und bearbeiten dieselben Decks, und jede Taste kann auf jedem gekoppelten PC etwas ausführen. Der Haupt-PC muss dafür an sein.').forEach((n) => n && box.appendChild(n));
    box.appendChild(h('ol', { class: 'small', style: 'margin:0 0 12px 18px' },
      h('li', null, 'Am anderen PC Kumiki Deck starten und unten „Von anderem PC steuern lassen“ einschalten – er zeigt einen 6-stelligen PIN.'),
      h('li', null, 'Am Haupt-PC (dort sind die Kumikis eingerichtet) den PIN bei „PC hinzufügen“ eingeben.'),
      h('li', null, 'Fertig: Beide PCs zeigen dieselben Decks. An einer Taste unter „Ausführen auf“ wählst du, auf welchem PC sie läuft.')));
    // Liste der gekoppelten PCs (beim gekoppelten PC: die des Haupt-PCs)
    box.appendChild(h('h3', { class: 'stitle' }, link ? 'PCs am Haupt-PC „' + link.name + '“' : 'Gekoppelte PCs'));
    const list = h('div');
    const paintList = () => {
      KD.clear(list);
      const pcs = S.cfg.pcs || []; const down = (S.status && S.status.pcsDown) || [];
      if (!pcs.length) list.appendChild(h('p', { class: 'muted small' }, 'Noch kein weiterer PC gekoppelt.'));
      pcs.forEach((p) => {
        const st = h('span', { class: 'muted small' }, down.includes(p.id) ? ' ✗ nicht erreichbar' : '');
        const me = link && link.self === p.id;
        list.appendChild(h('div', { class: 'kcard' }, h('div', { class: 'row' }, KD.ico('monitor', 16), h('strong', null, p.name + (me ? ' (dieser PC)' : '')), h('span', { class: 'muted small' }, (p.hosts || []).slice(0, 2).join(', ')), st),
          h('div', { class: 'row' },
            h('button', { class: 'btn small', type: 'button', onclick: async (e) => { const b = e.currentTarget; b.disabled = true; st.textContent = ' prüfe …'; try { await KD.api('POST', '/api/pcs/test', { id: p.id }); st.textContent = ' ✓ erreichbar'; } catch (err) { st.textContent = ' ✗ ' + err.message; } b.disabled = false; } }, KD.ico('refresh', 14), 'Verbindung testen'),
            h('button', { class: 'btn small danger', type: 'button', onclick: async () => { if (!(await KD.confirm('„' + p.name + '“ entfernen?', 'Tasten können danach nichts mehr auf diesem PC ausführen; er zeigt wieder seine eigenen Decks.', 'Entfernen', true))) return; try { setPCs(await KD.api('POST', '/api/pcs/remove', { id: p.id })); paintList(); } catch (err) { KD.toast(err.message, 'err'); } } }, KD.ico('trash', 14), 'Entfernen'))));
      });
    };
    paintList(); box.appendChild(list);
    // PC hinzufügen per PIN
    const pin = h('input', { type: 'text', inputmode: 'numeric', maxlength: 7, placeholder: '123456', autocomplete: 'off', 'aria-label': 'PIN vom anderen PC', style: 'max-width:140px;font-size:20px;letter-spacing:4px;text-align:center' });
    const msg = h('span', { class: 'muted small', role: 'status' });
    const add = h('button', { class: 'btn primary', type: 'button', onclick: async () => {
      add.disabled = true; msg.textContent = ' suche den PC im Heimnetz …';
      try { const r = await KD.api('POST', '/api/pcs/pin', { pin: pin.value }); setPCs(r.config || {}); pin.value = ''; msg.textContent = ''; paintList(); KD.toast('„' + r.name + '“ gekoppelt – dort siehst du jetzt dieselben Decks', 'ok'); }
      catch (err) { msg.textContent = ''; KD.toast(err.message, 'err'); }
      add.disabled = false;
    } }, KD.ico('plus', 15), 'PC hinzufügen');
    pin.addEventListener('keydown', (e) => { if (e.key === 'Enter') { e.preventDefault(); add.click(); } });
    if (!link) box.appendChild(KD.field('PIN vom anderen PC', h('div', { class: 'row' }, pin, add, msg), 'Der PIN wechselt alle 45 Sekunden. Beide PCs müssen im selben Heimnetz sein.'));
    const code = h('input', { type: 'text', placeholder: 'KDPC1.…', spellcheck: 'false', 'aria-label': 'Kopplungscode des anderen PCs' });
    const addC = h('button', { class: 'btn small', type: 'button', onclick: async () => {
      addC.disabled = true;
      try { setPCs(await KD.api('POST', '/api/pcs', { code: code.value })); code.value = ''; paintList(); KD.toast('PC gekoppelt', 'ok'); }
      catch (err) { KD.toast(err.message, 'err'); }
      addC.disabled = false;
    } }, 'Mit Code koppeln');
    if (!link) box.appendChild(h('details', { class: 'small' }, h('summary', null, 'Findet der PIN den PC nicht? Mit Kopplungscode koppeln'),
      KD.field('Kopplungscode vom anderen PC', h('div', { class: 'row' }, code, addC), 'Den Code zeigt der andere PC unten unter „Kopplungscode anzeigen“.')));

    // Dieser PC als gekoppelter PC
    box.appendChild(h('h3', { class: 'stitle' }, 'Dieser PC'));
    const out = h('div');
    let timer = null;
    const paint = (r) => {
      KD.clear(out); clearInterval(timer);
      if (r.link) {
        out.appendChild(h('div', { class: 'note ' + (r.link.online ? 'ok' : 'bad'), role: 'note' }, KD.ico(r.link.online ? 'check' : 'warn', 16),
          h('span', null, 'Gekoppelt mit dem Haupt-PC „' + r.link.name + '“ – du bearbeitest hier dessen Decks.' + (r.link.online ? '' : ' Er ist gerade nicht erreichbar.'))));
        out.appendChild(h('div', { class: 'row', style: 'margin:8px 0 12px' }, h('button', { class: 'btn small danger', type: 'button', onclick: async () => {
          if (!(await KD.confirm('Verbindung lösen?', 'Dieser PC zeigt danach wieder seine eigenen Decks. Am Haupt-PC solltest du ihn zusätzlich entfernen.', 'Lösen', true))) return;
          try { await KD.api('POST', '/api/link/remove', {}); location.reload(); } catch (e) { KD.toast(e.message, 'err'); } } }, KD.ico('x', 14), 'Verbindung lösen')));
      }
      out.appendChild(KD.switchEl(!!r.enabled, async (v) => { try { paint(await KD.api('POST', '/api/remote', { enabled: v })); } catch (e) { KD.toast(e.message, 'err'); } }, r.link ? 'Tasten dürfen auf diesem PC etwas ausführen' : 'Von anderem PC steuern lassen (Kopplung per PIN)'));
      if (!r.enabled) { if (r.link) out.appendChild(h('p', { class: 'muted small' }, 'Aus: Tasten, die auf diesem PC laufen sollen, funktionieren nicht.')); return; }
      if (r.link) return;
      const pr = r.pairing || {};
      if ((S.cfg.pcs || []).length && !r.link) out.appendChild(h('p', { class: 'muted small' }, 'Hinweis: Dieser PC ist Haupt-PC (hat gekoppelte PCs) – er kann nicht zusätzlich an einen anderen PC gekoppelt werden.'));
      const big = h('div', { class: 'pinbox', 'aria-live': 'polite' });
      const bar = h('i'); const barBox = h('div', { class: 'pinbar' }, bar);
      let left = pr.left || 0;
      const draw = () => {
        KD.clear(big);
        if (!pr.pin) { big.appendChild(h('span', { class: 'muted' }, 'Zu viele falsche PINs – Kopplung ruht noch ' + Math.max(0, left) + ' s.')); return; }
        big.appendChild(h('span', { class: 'pin' }, pr.pin.slice(0, 3) + ' ' + pr.pin.slice(3)));
        big.appendChild(h('span', { class: 'muted small' }, ' noch ' + Math.max(0, left) + ' s'));
        bar.style.width = Math.max(0, Math.min(100, 100 * left / (pr.life || 45))) + '%';
      };
      draw();
      out.appendChild(KD.field('PIN für den Haupt-PC', h('div', null, big, barBox), 'Am Haupt-PC unter Einstellungen → Mehrere PCs eingeben. Nach drei falschen Eingaben gibt es sofort einen neuen PIN.'));
      timer = setInterval(async () => {
        if (!alive()) { clearInterval(timer); return; }
        left--; draw();
        if (left <= 0) { try { const r2 = await KD.api('GET', '/api/remote'); if (alive()) paint(r2); } catch (e) { /* weiter */ } }
      }, 1000);
      // Notlösung: langer Code
      if (r.code) {
        const ta = h('textarea', { rows: 3, readonly: '', spellcheck: 'false', style: 'font-family:monospace;font-size:12px' }, r.code);
        out.appendChild(h('details', { class: 'small' }, h('summary', null, 'Kopplungscode anzeigen (falls der PIN nicht klappt)'),
          KD.field('Kopplungscode', ta, 'Wie ein Passwort behandeln: Wer den Code hat, kann im Heimnetz Aktionen auf diesem PC auslösen.'),
          h('div', { class: 'row' },
            h('button', { class: 'btn small', type: 'button', onclick: async () => { const ok = await KD.copyText(r.code); KD.toast(ok ? 'Code kopiert' : 'Kopieren nicht möglich', ok ? 'ok' : 'err'); } }, KD.ico('copy', 14), 'Code kopieren'),
            h('button', { class: 'btn small', type: 'button', onclick: async () => { if (!(await KD.confirm('Neuen Code erzeugen?', 'Gekoppelte PCs können danach nichts mehr auf diesem PC ausführen und müssen neu koppeln.', 'Neu erzeugen', true))) return; try { paint(await KD.api('POST', '/api/remote', { enabled: true, renew: true })); } catch (e) { KD.toast(e.message, 'err'); } } }, KD.ico('refresh', 14), 'Neuen Code erzeugen'))));
      }
      out.appendChild(h('div', { class: 'note', role: 'note' }, KD.ico('info', 16), h('span', null, 'Windows fragt eventuell nach der Firewall-Freigabe für Kumiki Deck – bitte für private Netzwerke zulassen.')));
    };
    box.appendChild(out);
    try { paint(await KD.api('GET', '/api/remote')); } catch (e) { out.textContent = e.message; }
  }

  async function logView(box, getT, setT) {
    // Befehle ohne Fenster (Aktion „Befehl ausführen“ mit „Fenster verbergen“)
    const bgBox = h('div', { role: 'status' });
    const paintBg = (list) => {
      KD.clear(bgBox); if (!list.length) return;
      bgBox.appendChild(h('h3', { class: 'stitle' }, 'Befehle im Hintergrund'));
      list.forEach((x) => bgBox.appendChild(h('div', { class: 'note warn' }, KD.ico('warn', 16),
        h('span', { style: 'flex:1;min-width:0;word-break:break-all' }, h('code', null, x.cmd), h('br'), h('span', { class: 'muted small' }, 'läuft seit ' + new Date(x.since).toLocaleTimeString('de-DE') + ', wird spätestens um ' + new Date(x.until).toLocaleTimeString('de-DE') + ' beendet')),
        h('button', { class: 'btn small danger', type: 'button', onclick: async (e) => { e.currentTarget.disabled = true; try { const r = await KD.api('POST', '/api/background/stop', { cmd: x.cmd }); paintBg(r.background || []); KD.toast('Befehl beendet', 'ok'); } catch (err) { KD.toast(err.message, 'err'); } } }, 'Beenden'))));
    };
    paintBg((S.status && S.status.background) || []);
    box.appendChild(bgBox);
    box.appendChild(h('div', { class: 'tab-head' }, h('h3', { class: 'stitle' }, 'Protokoll (letzte 200 Zeilen)')));
    const pre = h('pre', { class: 'log', tabindex: 0, 'aria-label': 'Protokoll' }, 'Lade …');
    let lines = [];
    const load = async () => { try { const r = await KD.api('GET', '/api/log'); lines = r.lines || []; const atEnd = pre.scrollTop + pre.clientHeight >= pre.scrollHeight - 20; pre.textContent = lines.join('\n') || 'Noch keine Einträge.'; if (atEnd) pre.scrollTop = pre.scrollHeight; } catch (e) { pre.textContent = 'Fehler: ' + e.message; } };
    box.appendChild(h('div', { class: 'row' }, h('button', { class: 'btn small', type: 'button', onclick: async () => { await load(); pre.scrollTop = pre.scrollHeight; } }, KD.ico('refresh', 14), 'Aktualisieren'),
      h('button', { class: 'btn small', type: 'button', onclick: async () => { const ok = await KD.copyText(lines.join('\n')); KD.toast(ok ? 'Protokoll kopiert' : 'Kopieren nicht möglich', ok ? 'ok' : 'err'); } }, KD.ico('copy', 14), 'Kopieren'),
      h('span', { class: 'muted small' }, 'Aktualisiert sich alle 3 Sekunden. Tokens und Passwörter werden nie protokolliert.')));
    box.appendChild(pre);
    sect('Fehlerbericht', 'Etwas funktioniert nicht? Lade den Fehlerbericht herunter – er enthält Version, Status, Protokoll und die Konfiguration ohne Passwörter, Tokens und Schlüssel – und schick ihn als Anhang an kumiki-deck@extruma.de.').forEach((n) => n && box.appendChild(n));
    const mail = 'mailto:kumiki-deck@extruma.de?subject=' + encodeURIComponent('Kumiki Deck ' + ((S.status && S.status.version) || '') + ' – Fehlerbericht') + '&body=' + encodeURIComponent('Hallo,\n\nwas ist passiert und was hast du davor gemacht?\n\n\n(Bitte die heruntergeladene Datei „kumikideck-fehlerbericht-….txt“ anhängen.)\n');
    box.appendChild(h('div', { class: 'row' },
      h('button', { class: 'btn primary', type: 'button', onclick: async () => { try { await KD.download('/api/report', 'kumikideck-fehlerbericht.txt'); KD.toast('Fehlerbericht gespeichert – jetzt an die E-Mail anhängen', 'ok'); } catch (e) { KD.toast('Fehlerbericht fehlgeschlagen: ' + e.message, 'err'); } } }, KD.ico('download', 15), 'Fehlerbericht herunterladen'),
      h('a', { class: 'btn', href: mail }, KD.ico('link', 15), 'E-Mail an kumiki-deck@extruma.de')));
    await load(); pre.scrollTop = pre.scrollHeight;
    setT(setInterval(() => { if (!document.body.contains(pre)) return; load(); paintBg((S.status && S.status.background) || []); }, 3000));
  }
})();
