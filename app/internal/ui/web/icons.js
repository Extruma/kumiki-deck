/* Kumiki Deck – Glyphen (PROTOCOL.md §4) und Oberflächen-Symbole als Inline-SVG. 24x24, Strich 2.
   Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE. */
(function () {
  'use strict';
  const KD = (window.KD = window.KD || {});
  const spk = '<path d="M4 9v6h4l5 4V5L8 9z"/>';
  KD.GLYPHS = {
    'mic': '<rect x="9" y="3" width="6" height="11" rx="3"/><path d="M5 11a7 7 0 0 0 14 0M12 18v3M9 21h6"/>',
    'mic-off': '<path d="M9 9V6a3 3 0 0 1 5.6-1.5M15 10v1a3 3 0 0 1-4.5 2.6M5 11a7 7 0 0 0 11 5.7M19 11a7 7 0 0 1-.6 2.8M12 18v3M9 21h6M3 3l18 18"/>',
    'rec': '<circle cx="12" cy="12" r="8.5"/><circle cx="12" cy="12" r="4" fill="currentColor"/>',
    'live': '<circle cx="12" cy="12" r="2" fill="currentColor"/><path d="M7.8 7.8a6 6 0 0 0 0 8.4M16.2 7.8a6 6 0 0 1 0 8.4M4.9 4.9a10 10 0 0 0 0 14.2M19.1 4.9a10 10 0 0 1 0 14.2"/>',
    'play': '<path d="M8 5v14l11-7z" fill="currentColor"/>',
    'pause': '<rect x="6" y="5" width="4" height="14" rx="1" fill="currentColor"/><rect x="14" y="5" width="4" height="14" rx="1" fill="currentColor"/>',
    'next': '<path d="M6 5l9 7-9 7z" fill="currentColor"/><path d="M19 5v14"/>',
    'prev': '<path d="M18 5l-9 7 9 7z" fill="currentColor"/><path d="M5 5v14"/>',
    'vol-up': spk + '<path d="M16 9a4 4 0 0 1 0 6M18.8 6.2a8 8 0 0 1 0 11.6"/>',
    'vol-down': spk + '<path d="M16 9a4 4 0 0 1 0 6"/>',
    'mute': spk + '<path d="M17 9.5l5 5M22 9.5l-5 5"/>',
    'scene': '<rect x="3" y="7" width="18" height="13" rx="2"/><path d="M3 12h18M6.5 7l2.5 5M12 7l2.5 5M17 3.5l1 3.5"/>',
    'cam': '<rect x="3" y="7" width="13" height="10" rx="2"/><path d="M16 11l5-3v8l-5-3z"/>',
    'light': '<path d="M9 18h6M10 21h4M12 3a6 6 0 0 0-3.5 10.9c.6.5 1 1.2 1 2.1h5c0-.9.4-1.6 1-2.1A6 6 0 0 0 12 3z"/>',
    'home': '<path d="M4 11l8-7 8 7M6 10v10h12V10M10 20v-6h4v6"/>',
    'chat': '<path d="M4 5h16v11H9l-5 4z"/>',
    'text': '<path d="M5 7V4h14v3M12 4v16M9 20h6"/>',
    'app': '<rect x="4" y="4" width="7" height="7" rx="1.5"/><rect x="13" y="4" width="7" height="7" rx="1.5"/><rect x="4" y="13" width="7" height="7" rx="1.5"/><rect x="13" y="13" width="7" height="7" rx="1.5"/>',
    'link': '<path d="M10 14a4 4 0 0 0 5.7 0l3-3a4 4 0 0 0-5.7-5.7l-1 1M14 10a4 4 0 0 0-5.7 0l-3 3a4 4 0 0 0 5.7 5.7l1-1"/>',
    'folder': '<path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/>',
    'back': '<path d="M10 6l-6 6 6 6M4 12h16"/>',
    'lock': '<rect x="5" y="11" width="14" height="9" rx="2"/><path d="M8 11V8a4 4 0 0 1 8 0v3"/>',
    'power': '<path d="M12 3v9M6.3 6.8a8 8 0 1 0 11.4 0"/>',
    'timer': '<circle cx="12" cy="13" r="7.5"/><path d="M12 13V9M9 3h6"/>',
    'star': '<path d="M12 3l2.7 5.6 6.1.9-4.4 4.3 1 6.1L12 17l-5.4 2.9 1-6.1L3.2 9.5l6.1-.9z"/>',
    'globe': '<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c3 3 3 15 0 18M12 3c-3 3-3 15 0 18"/>',
    'mail': '<rect x="3" y="5" width="18" height="14" rx="2"/><path d="M3 7l9 6 9-6"/>',
    'game': '<path d="M7 7h10a5 5 0 0 1 0 10l-2-2H9l-2 2A5 5 0 0 1 7 7z"/><path d="M8 10v4M6 12h4M16 11h.01M17 13h.01"/>',
    'music': '<path d="M9 18V5l11-2v13"/><circle cx="6" cy="18" r="3"/><circle cx="17" cy="16" r="3"/>',
    'headset': '<path d="M4 17v-5a8 8 0 0 1 16 0v5"/><rect x="3" y="14" width="4" height="7" rx="1"/><rect x="17" y="14" width="4" height="7" rx="1"/>',
    'phone': '<rect x="7" y="2" width="10" height="20" rx="2"/><path d="M11 18h2"/>',
    'monitor': '<rect x="3" y="4" width="18" height="12" rx="2"/><path d="M8 20h8M12 16v4"/>',
    'tv': '<rect x="3" y="7" width="18" height="13" rx="2"/><path d="M8 3l4 4 4-4"/>',
    'photo': '<rect x="3" y="5" width="18" height="14" rx="2"/><circle cx="9" cy="10" r="2"/><path d="M21 16l-5-5-9 8"/>',
    'calendar': '<rect x="3" y="5" width="18" height="16" rx="2"/><path d="M3 10h18M8 3v4M16 3v4"/>',
    'gear': '<circle cx="12" cy="12" r="3"/><circle cx="12" cy="12" r="7"/><path d="M12 2v3M12 19v3M2 12h3M19 12h3M5 5l2 2M17 17l2 2M5 19l2-2M17 7l2-2"/>',
    'user': '<circle cx="12" cy="8" r="4"/><path d="M4 21a8 8 0 0 1 16 0"/>',
    'heart': '<path d="M12 20s-8-5-8-11a4.5 4.5 0 0 1 8-2.8A4.5 4.5 0 0 1 20 9c0 6-8 11-8 11z"/>',
    'search': '<circle cx="10.5" cy="10.5" r="6.5"/><path d="M20 20l-5-5"/>',
    'download': '<path d="M12 3v12M7 10l5 5 5-5M4 20h16"/>',
    'terminal': '<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M7 9l3 3-3 3M12 15h5"/>',
    'code': '<path d="M8 6l-6 6 6 6M16 6l6 6-6 6"/>',
    'bell': '<path d="M6 17v-6a6 6 0 0 1 12 0v6l2 2H4z"/><path d="M10 22h4"/>',
    'cart': '<path d="M2 4h3l3 11h11l2-8H6.5"/><circle cx="9" cy="20" r="1.5"/><circle cx="18" cy="20" r="1.5"/>',
    'cloud': '<path d="M7 19h10a4 4 0 0 0 .5-8A6 6 0 0 0 6 10a4.5 4.5 0 0 0 1 9z"/>'
  };
  KD.GLYPH_NAMES = {
    'mic': 'Mikrofon', 'mic-off': 'Mikrofon aus', 'rec': 'Aufnahme', 'live': 'Live', 'play': 'Wiedergabe', 'pause': 'Pause',
    'next': 'Weiter', 'prev': 'Zurück', 'vol-up': 'Lauter', 'vol-down': 'Leiser', 'mute': 'Stumm', 'scene': 'Szene',
    'cam': 'Kamera', 'light': 'Licht', 'home': 'Start', 'chat': 'Chat', 'text': 'Text', 'app': 'Programm', 'link': 'Link',
    'folder': 'Ordner', 'back': 'Zurück-Pfeil', 'lock': 'Sperren', 'power': 'Ein/Aus', 'timer': 'Timer', 'star': 'Stern',
    'globe': 'Browser', 'mail': 'E-Mail', 'game': 'Spiel', 'music': 'Musik', 'headset': 'Kopfhörer', 'phone': 'Handy', 'monitor': 'Bildschirm', 'tv': 'Video', 'photo': 'Foto', 'calendar': 'Kalender', 'gear': 'Einstellungen', 'user': 'Person', 'heart': 'Herz', 'search': 'Suche', 'download': 'Download', 'terminal': 'Konsole', 'code': 'Code', 'bell': 'Glocke', 'cart': 'Einkauf', 'cloud': 'Cloud'
  };
  KD.UI = {
    help: '<circle cx="12" cy="12" r="9"/><path d="M9.5 9.5a2.5 2.5 0 1 1 3.5 2.3c-.6.3-1 .9-1 1.6V14"/><path d="M12 17.5v.01"/>',
    undo: '<path d="M9 14L4 9l5-5"/><path d="M4 9h10a6 6 0 0 1 0 12h-3"/>',
    redo: '<path d="M15 14l5-5-5-5"/><path d="M20 9H10a6 6 0 0 0 0 12h3"/>',
    save: '<path d="M5 4h11l4 4v12H5z"/><path d="M8 4v5h7V4M8 20v-6h8v6"/>',
    gear: '<path d="M10.3 3h3.4l.5 2.6a7 7 0 0 1 1.7 1l2.5-.9 1.7 2.9-2 1.7a7 7 0 0 1 0 2l2 1.7-1.7 2.9-2.5-.9a7 7 0 0 1-1.7 1l-.5 2.6h-3.4l-.5-2.6a7 7 0 0 1-1.7-1l-2.5.9-1.7-2.9 2-1.7a7 7 0 0 1 0-2l-2-1.7 1.7-2.9 2.5.9a7 7 0 0 1 1.7-1z"/><circle cx="12" cy="12" r="2.8"/>',
    plus: '<path d="M12 5v14M5 12h14"/>',
    trash: '<path d="M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13M10 11v6M14 11v6"/>',
    copy: '<rect x="8" y="8" width="12" height="12" rx="2"/><path d="M16 8V6a2 2 0 0 0-2-2H6a2 2 0 0 0-2 2v8a2 2 0 0 0 2 2h2"/>',
    paste: '<rect x="5" y="5" width="14" height="16" rx="2"/><path d="M9 5V3h6v2M9 12h6M9 16h4"/>',
    dup: '<rect x="8" y="8" width="12" height="12" rx="2"/><path d="M4 16V6a2 2 0 0 1 2-2h10"/>',
    up: '<path d="M6 14l6-6 6 6"/>',
    down: '<path d="M6 10l6 6 6-6"/>',
    grip: '<circle cx="9" cy="6" r="1.4" fill="currentColor"/><circle cx="15" cy="6" r="1.4" fill="currentColor"/><circle cx="9" cy="12" r="1.4" fill="currentColor"/><circle cx="15" cy="12" r="1.4" fill="currentColor"/><circle cx="9" cy="18" r="1.4" fill="currentColor"/><circle cx="15" cy="18" r="1.4" fill="currentColor"/>',
    edit: '<path d="M4 20h4L19 9l-4-4L4 16z"/><path d="M13.5 6.5l4 4"/>',
    x: '<path d="M6 6l12 12M18 6L6 18"/>',
    check: '<path d="M5 12.5l4.5 4.5L19 7.5"/>',
    search: '<circle cx="11" cy="11" r="6"/><path d="M20 20l-4.5-4.5"/>',
    upload: '<path d="M12 16V4M7 9l5-5 5 5M5 20h14"/>',
    download: '<path d="M12 4v12M7 11l5 5 5-5M5 20h14"/>',
    eye: '<path d="M2.5 12S6 5.5 12 5.5 21.5 12 21.5 12 18 18.5 12 18.5 2.5 12 2.5 12z"/><circle cx="12" cy="12" r="2.8"/>',
    eyeoff: '<path d="M4 4l16 16M9.9 5.8A9.5 9.5 0 0 1 12 5.5c6 0 9.5 6.5 9.5 6.5a16 16 0 0 1-3 3.8M6.2 7.6A16 16 0 0 0 2.5 12S6 18.5 12 18.5a9 9 0 0 0 3.2-.6"/>',
    info: '<circle cx="12" cy="12" r="9"/><path d="M12 11v6M12 7.5v.5"/>',
    warn: '<path d="M12 3.5L2.5 20h19z"/><path d="M12 10v5M12 17.5v.5"/>',
    chev: '<path d="M9 6l6 6-6 6"/>',
    key: '<rect x="3" y="6" width="18" height="12" rx="2.5"/><path d="M7 10h.01M11 10h.01M15 10h.01M8 14h8"/>',
    devplay: '<rect x="6" y="2.5" width="12" height="19" rx="2.5"/><path d="M10.5 9v6l4.5-3z"/>',
    play: '<path d="M8 5v14l11-7z"/>',
    refresh: '<path d="M20 5v5h-5M4 19v-5h5"/><path d="M5.6 9A7.5 7.5 0 0 1 19.5 10M18.4 15A7.5 7.5 0 0 1 4.5 14"/>',
    home: '<path d="M4 11l8-7 8 7M6 10v10h12V10"/>',
    image: '<rect x="3" y="4" width="18" height="16" rx="2"/><circle cx="9" cy="10" r="1.8"/><path d="M4 18l5-5 4 4 3-3 4 4"/>',
    star: '<path d="M12 3l2.7 5.6 6.1.9-4.4 4.3 1 6.1L12 17l-5.4 2.9 1-6.1L3.2 9.5l6.1-.9z"/>',
    proc: '<rect x="3" y="5" width="18" height="14" rx="2"/><path d="M3 9.5h18M6.5 7.2h.01M9.5 7.2h.01"/>'
  };
  const NS = 'http://www.w3.org/2000/svg';
  /** Erzeugt ein SVG-Element aus Innenmarkup. */
  KD.svg = function (inner, size, cls) {
    const s = document.createElementNS(NS, 'svg');
    s.setAttribute('viewBox', '0 0 24 24');
    s.setAttribute('width', size || 18);
    s.setAttribute('height', size || 18);
    s.setAttribute('fill', 'none');
    s.setAttribute('stroke', 'currentColor');
    s.setAttribute('stroke-width', '2');
    s.setAttribute('stroke-linecap', 'round');
    s.setAttribute('stroke-linejoin', 'round');
    s.setAttribute('aria-hidden', 'true');
    s.setAttribute('focusable', 'false');
    if (cls) s.setAttribute('class', cls);
    s.innerHTML = inner;
    return s;
  };
  KD.ico = (name, size, cls) => KD.svg(KD.UI[name] || KD.GLYPHS[name] || '', size || 18, cls);
  KD.glyph = (id, size, cls) => KD.svg(KD.GLYPHS[id] || '', size || 24, cls);
})();
