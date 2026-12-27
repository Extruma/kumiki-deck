/* Kumiki Deck – Hilfe-Center (Fragen & Antworten, Wunsch/Fehler melden), Willkommen und Tour.
   Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE. */
(function () {
  'use strict';
  const { h, S } = KD;
  const MAIL = 'kumiki-deck@extruma.de';

  const FAQ = [
    ['Der Kumiki zeigt „PC antwortet nicht“ oder bleibt bei „Lade …“',
      'Prüfe: Läuft Kumiki Deck auf dem PC (Symbol unten rechts in der Taskleiste)? Sind PC und Kumiki im selben WLAN/Heimnetz? Steht oben eine Firewall-Warnung, auf „Jetzt zulassen“ klicken (oder Einstellungen → Kumiki koppeln → Windows-Firewall). Hat der PC eine neue IP-Adresse bekommen, unter „Kumiki koppeln“ einmal „Einrichten“ ausführen. Tipp: Im Router eine feste IP für PC und Kumiki vergeben.'],
    ['Windows sagt „Der Computer wurde durch Windows geschützt“',
      'Die EXE ist noch nicht signiert, deshalb kennt Windows den Herausgeber nicht. Auf „Weitere Informationen“ und dann „Trotzdem ausführen“ klicken. Updates über die App lösen die Meldung meist nicht mehr aus.'],
    ['Wie füge ich eine App wie Spotify hinzu?',
      'Taste anlegen → Aktionen → „Programm starten“ → „App auswählen …“ und die App suchen (auch Microsoft-Store-Apps). Name und Symbol werden übernommen. Alternativ eine Verknüpfung (z. B. vom Desktop) direkt auf ein Feld der Vorschau ziehen.'],
    ['Wie zeige ich das laufende Spotify-Lied an?',
      'Taste wählen → Zustand → Statusquelle „Spotify spielt“. Läuft ein Lied, zeigt die Taste Künstler und Titel (Schalter „Symbol anzeigen, während ein Lied läuft“ aus = nur Text). Funktioniert mit der Spotify-App für Windows, nicht mit Spotify im Browser. Die Tour (unten) richtet so eine Taste automatisch ein.'],
    ['Nach einem App-Update sieht der Kumiki noch alt aus',
      'Neue App-Versionen bringen oft ein neues Widget mit. Einstellungen → Updates → „Widget aktualisieren“ ausführen. Die Tasten bleiben erhalten.'],
    ['Was bedeuten „Einträge 11 / 32“ und „Sprite-Pixel 0 / 4096“?',
      'Das sind Grenzen der Kumiki-Firmware pro Seite: höchstens 32 Zeichenelemente (Hintergrund, Symbol, Textzeilen je Taste) und 4096 Bildpunkte für Symbole (ein 16×16-Symbol = 256). 0 Sprite-Pixel heißt: auf der Seite ist gerade kein Symbol sichtbar.'],
    ['Der Text passt nicht auf die Taste',
      'Mit {br} im Label in eine neue Zeile wechseln (bis zu 4 Zeilen). Unter Aussehen → Laufschrift lässt sich langer Text durchlaufen lassen.'],
    ['Kann ein Kumiki mehrere PCs steuern – oder ein PC mehrere Kumikis?',
      'Beides: Einstellungen → „Mehrere PCs“ (Aktionen auf einem zweiten PC, z. B. Laptop) und Kumiki koppeln → „Weitere Kumikis an diesem PC“.'],
    ['Wo liegen meine Einstellungen? Kann ich etwas zurückholen?',
      'Im Ordner %APPDATA%\\KumikiDeck. Vor jedem Update, Import und jeder Einrichtung legt die App eine Sicherung an: Einstellungen → Export, Import & Sicherung → „Zurückholen“.'],
    ['Ein Befehl läuft unsichtbar im Hintergrund',
      'Oben erscheint dann „Hintergrund: 1 Befehl läuft“. Ein Klick darauf führt zu Protokoll & Fehlerbericht, dort „Beenden“. Unsichtbare Befehle enden spätestens nach der eingestellten Zeit (Standard 5 Minuten) und beim Beenden der App.'],
    ['Darf ich Kumiki Deck in meiner Firma nutzen?',
      'Ja, kostenlos – auch für Unternehmen. Nicht erlaubt ist, Kumiki Deck oder Teile davon zu verkaufen oder als bezahlten Dienst anzubieten (MIT-Lizenz mit Commons Clause).'],
  ];

  function sysInfo() {
    const st = S.status || {}; const d = st.device || {}; const wd = st.widget || {};
    return ['Version: ' + (st.version || '?'), 'Widget: ' + (wd.installed || '–'), 'System: ' + (st.os || navigator.platform || '?'),
      'Kumiki: ' + (d.connected ? 'verbunden' : 'getrennt'), 'OBS: ' + ((st.obs || {}).connected ? 'verbunden' : 'aus/getrennt')].join('\n');
  }

  function faqView() {
    const q = h('input', { type: 'search', placeholder: 'Frage suchen …', 'aria-label': 'Fragen durchsuchen' });
    const list = h('div', { class: 'faq' });
    const paint = () => {
      KD.clear(list); const t = q.value.trim().toLowerCase();
      const hits = FAQ.filter(([a, b]) => !t || (a + ' ' + b).toLowerCase().includes(t));
      if (!hits.length) list.appendChild(h('p', { class: 'muted small' }, 'Nichts gefunden – schreib uns unter „Wunsch oder Fehler melden“.'));
      hits.forEach(([a, b]) => list.appendChild(h('details', null, h('summary', null, a), h('p', { class: 'dlg-text' }, b))));
    };
    q.addEventListener('input', paint); paint();
    return h('div', { class: 'form' }, q, list);
  }

  function reportView() {
    const kind = h('select', { 'aria-label': 'Art' }, ...[['Fehler', 'Fehler melden'], ['Wunsch', 'Wunsch / Idee'], ['Frage', 'Frage']].map(([v, t]) => h('option', { value: v }, t)));
    const subj = h('input', { type: 'text', maxlength: 80, placeholder: 'Kurz, worum es geht', 'aria-label': 'Betreff' });
    const text = h('textarea', { rows: 6, placeholder: 'Was ist passiert, was hast du davor gemacht – oder was wünschst du dir?', 'aria-label': 'Beschreibung' });
    const att = KD.switchEl(true, () => {}, 'Fehlerbericht herunterladen, um ihn an die E-Mail anzuhängen');
    const attIn = att.querySelector('input');
    const go = h('button', { class: 'btn primary', type: 'button', onclick: async () => {
      if (!text.value.trim()) { KD.toast('Bitte kurz beschreiben, worum es geht.', 'err'); text.focus(); return; }
      const withReport = kind.value === 'Fehler' && attIn && attIn.checked;
      if (withReport) { try { await KD.download('/api/report', 'kumikideck-fehlerbericht.txt'); } catch (e) { KD.toast('Fehlerbericht: ' + e.message, 'err'); } }
      const subject = '[' + kind.value + '] ' + (subj.value.trim() || 'Kumiki Deck') + ' (' + ((S.status && S.status.version) || '') + ')';
      const body = text.value.trim() + '\n\n' + (withReport ? '(Bitte die eben heruntergeladene Datei „kumikideck-fehlerbericht-….txt“ anhängen.)\n\n' : '') + '---\n' + sysInfo() + '\n';
      location.href = 'mailto:' + MAIL + '?subject=' + encodeURIComponent(subject) + '&body=' + encodeURIComponent(body.slice(0, 1800));
      KD.toast('Dein E-Mail-Programm öffnet sich mit der fertigen Nachricht – nur noch senden.', 'ok');
    } }, KD.ico('mail', 15), 'E-Mail vorbereiten');
    const upd = () => { att.style.display = kind.value === 'Fehler' ? '' : 'none'; };
    kind.addEventListener('change', upd); upd();
    return h('div', { class: 'form' },
      h('p', { class: 'dlg-text' }, 'Wünsche, Fehler oder Fragen gehen an ' + MAIL + '. Die App bereitet die E-Mail vor (mit Version und Status, ohne Passwörter); dein E-Mail-Programm öffnet sich zum Senden.'),
      KD.field('Art', kind), KD.field('Betreff', subj), KD.field('Beschreibung', text), att,
      h('div', { class: 'row' }, go, h('button', { class: 'btn', type: 'button', onclick: async () => { const ok = await KD.copyText(MAIL); KD.toast(ok ? 'Adresse kopiert' : MAIL, ok ? 'ok' : ''); } }, KD.ico('copy', 15), 'Adresse kopieren')),
      h('p', { class: 'muted small' }, 'Kein E-Mail-Programm eingerichtet? Adresse kopieren und im Browser-Postfach schreiben.'));
  }

  KD.openHelp = function (tab) {
    let cur = tab || 'faq';
    const body = h('div', { class: 'helpc', style: 'display:flex;flex-direction:column;gap:12px' });
    const head = h('div', { class: 'row', style: 'flex-wrap:wrap;gap:8px' });
    const content = h('div', { style: 'max-height:58vh;overflow:auto' });
    const paint = () => {
      KD.clear(head); KD.clear(content);
      head.appendChild(KD.segmented([['faq', 'Fragen & Antworten'], ['report', 'Wunsch oder Fehler melden']], cur, (v) => { cur = v; paint(); }, 'Bereich'));
      head.appendChild(h('button', { class: 'btn small', type: 'button', onclick: () => { if (KD._closeModal) KD._closeModal(null); setTimeout(KD.startTour, 50); } }, KD.ico('play', 14), 'Tour starten'));
      content.appendChild(cur === 'faq' ? faqView() : reportView());
    };
    body.appendChild(head); body.appendChild(content); paint();
    return KD.modal({ title: 'Hilfe-Center', body, actions: [{ label: 'Schließen', value: null }] });
  };

  /* ---------- Tour ---------- */
  let tourEl = null;
  let place = () => {};
  const onResize = () => place();
  function endTour() { if (tourEl) { tourEl.remove(); tourEl = null; } window.removeEventListener('resize', onResize); }
  const STEPS = [
    { t: 'Willkommen bei Kumiki Deck', x: 'In zwei Minuten zeige ich dir, wie du den Kumiki einrichtest und eine Spotify-Taste baust, die das laufende Lied anzeigt, plus eine Play/Pause-Taste.' },
    { sel: '#settingsBtn', t: '1. Kumiki koppeln', x: 'Unter Einstellungen → „Kumiki koppeln“ trägst du die IP-Adresse des Kumiki ein (steht auf dem Kumiki unter Einstellungen → WLAN) und klickst „Einrichten“. Die App installiert das Widget und verbindet alles automatisch.', btn: ['Einstellungen öffnen', () => KD.openSettings('pair')] },
    { sel: '#stageDev', t: '2. Die Vorschau', x: 'So sieht der Kumiki aus. Klick auf ein leeres Feld legt eine Taste an. Programme und Verknüpfungen kannst du auch direkt hierher ziehen.' },
    { sel: '#stageDev', t: '3. Spotify-Taste', x: 'Ich lege eine Taste an: Ist Spotify zu, zeigt sie „Spotify“ mit Symbol und öffnet Spotify beim Tippen. Läuft ein Lied, zeigt sie Künstler und Titel und schaltet beim Tippen Play/Pause.', btn: ['Spotify-Taste anlegen', () => KD.addPreset('spotify')] },
    { sel: '#insp', t: '4. So ist sie eingestellt', x: 'Rechts siehst du die Einstellungen: unter „Zustand“ die Statusquelle „Spotify spielt“ (mit den Schaltern für das Symbol), unter „Aktionen“ „Spotify öffnen oder Play/Pause“. Alles lässt sich anpassen, z. B. Farbe oder ob der Künstler angezeigt wird.' },
    { sel: '#stageDev', t: '5. Play/Pause-Taste', x: 'Dazu eine einfache Medientaste für Play/Pause – funktioniert mit Spotify, YouTube im Browser und den meisten Playern.', btn: ['Play/Pause-Taste anlegen', () => KD.addPreset('playpause')] },
    { sel: '#saveBtn', t: '6. Speichern', x: 'Erst mit „Speichern“ (oder Strg+S) kommen die Änderungen auf den Kumiki – nach wenigen Sekunden sind die Tasten da.' },
    { sel: '#helpBtn', t: 'Fertig!', x: 'Hier findest du jederzeit die Hilfe mit Fragen & Antworten und kannst Wünsche oder Fehler melden. Viel Spaß!' },
  ];
  KD.startTour = function () {
    if (tourEl) tourEl.remove();
    let i = 0;
    const hole = h('div', { class: 'tour-hole' });
    const card = h('div', { class: 'tour-card', role: 'dialog', 'aria-live': 'polite' });
    tourEl = h('div', { class: 'tour' }, hole, card);
    document.body.appendChild(tourEl);
    place = () => {
      const s = STEPS[i]; const el = s.sel && document.querySelector(s.sel);
      if (el) {
        const r = el.getBoundingClientRect(); const pad = 6;
        Object.assign(hole.style, { display: 'block', left: r.left - pad + 'px', top: r.top - pad + 'px', width: r.width + 2 * pad + 'px', height: r.height + 2 * pad + 'px' });
        const cw = Math.min(360, window.innerWidth - 24);
        let left = Math.min(Math.max(12, r.left), window.innerWidth - cw - 12);
        let top = r.bottom + 14;
        if (top + 220 > window.innerHeight) top = Math.max(12, r.top - 234);
        if (r.height > window.innerHeight * 0.6) { top = Math.max(12, r.top + 12); left = r.right + 14 + cw < window.innerWidth ? r.right + 14 : Math.max(12, r.left - cw - 14); }
        Object.assign(card.style, { left: left + 'px', top: top + 'px', width: cw + 'px', transform: 'none' });
      } else {
        hole.style.display = 'none';
        Object.assign(card.style, { left: '50%', top: '30%', width: Math.min(420, window.innerWidth - 24) + 'px', transform: 'translateX(-50%)' });
      }
    };
    const paint = () => {
      const s = STEPS[i]; KD.clear(card);
      card.appendChild(h('div', { class: 'muted small' }, 'Schritt ' + (i + 1) + ' von ' + STEPS.length));
      card.appendChild(h('h3', null, s.t));
      card.appendChild(h('p', null, s.x));
      if (s.btn) card.appendChild(h('button', { class: 'btn small primary', type: 'button', onclick: () => { s.btn[1](); setTimeout(place, 80); } }, s.btn[0]));
      card.appendChild(h('div', { class: 'row', style: 'justify-content:space-between;margin-top:12px' },
        h('button', { class: 'btn small ghost', type: 'button', onclick: endTour }, 'Tour beenden'),
        h('span', null,
          i > 0 ? h('button', { class: 'btn small', type: 'button', onclick: () => { i--; paint(); } }, 'Zurück') : null, ' ',
          h('button', { class: 'btn small primary', type: 'button', 'data-autofocus': '1', onclick: () => { if (i < STEPS.length - 1) { i++; paint(); } else endTour(); } }, i < STEPS.length - 1 ? 'Weiter' : 'Fertig'))));
      place();
      const f = card.querySelector('[data-autofocus]'); if (f) f.focus();
    };
    window.addEventListener('resize', onResize);
    tourEl.addEventListener('keydown', (e) => { if (e.key === 'Escape') endTour(); });
    paint();
  };

  /* ---------- Willkommen (erster Start): Beispiele? Tour? ---------- */
  KD.maybeWelcome = async function () {
    if (!S.cfg || !S.cfg.general || !S.cfg.general.welcome) return;
    const samples = KD.switchEl(true, () => {}, 'Beispiel-Tasten laden (Mikrofon, OBS, Medien …) – sonst startest du mit einer leeren Seite');
    const tour = KD.switchEl(true, () => {}, 'Kurze Tour: einrichten und eine Spotify-Taste bauen');
    const r = await KD.modal({ title: 'Willkommen bei Kumiki Deck', sticky: true,
      body: h('div', { class: 'form' }, h('p', { class: 'dlg-text' }, 'Schön, dass du da bist! Zwei kurze Fragen zum Start:'), samples, tour),
      actions: [{ label: 'Los geht’s', kind: 'primary', primary: true, value: 'ok' }] });
    const withSamples = r !== 'ok' || samples.querySelector('input').checked;
    const withTour = r === 'ok' && tour.querySelector('input').checked;
    try { const c = await KD.api('POST', '/api/welcome', { samples: withSamples }); KD.reload(c); } catch (e) { KD.toast(e.message, 'err'); }
    if (withTour) setTimeout(KD.startTour, 400);
  };
})();
