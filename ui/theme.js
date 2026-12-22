/* Themes shared by Legend Optimizer and Legend Presence.
   A theme is a mode (the greys) plus an accent colour. The choice is kept by
   the app itself (/api/prefs), because the page's address changes every launch. */
(function () {
  'use strict';
  const MODES = [
    ['dark', 'Dark', '#202020', '#2b2b2b'],
    ['light', 'Light', '#f3f3f3', '#ffffff'],
    ['black', 'Black', '#000000', '#141414'],
    ['slate', 'Slate', '#1b2029', '#252c38'],
    ['mocha', 'Mocha', '#221e1b', '#2e2925'],
    ['forest', 'Forest', '#1a201c', '#242c27'],
  ];
  // id, name, colour, button colour, text on the button. The button colour and
  // its text are picked so button labels keep at least 4.5:1 contrast.
  const ACCENTS = [
    ['red', 'Red', '#d84a3a', '#c74435', '#ffffff'], ['orange', 'Orange', '#d9782b', '#d9782b', '#111111'],
    ['gold', 'Gold', '#c2952a', '#c2952a', '#111111'], ['green', 'Green', '#2f9e57', '#2f9e57', '#111111'],
    ['teal', 'Teal', '#1f9c92', '#1f9c92', '#111111'], ['blue', 'Blue', '#2f7fd8', '#2b75c7', '#ffffff'],
    ['purple', 'Purple', '#8a5cd0', '#8a5cd0', '#ffffff'], ['pink', 'Pink', '#d1467e', '#c04074', '#ffffff'],
  ];
  const KEY = 'legend.theme';
  let current = { mode: 'dark', accent: 'red' };
  let saver = null;

  function apply(t) {
    t = Object.assign({}, current, t || {});
    const m = MODES.find(x => x[0] === t.mode) || MODES[0];
    const a = ACCENTS.find(x => x[0] === t.accent) || ACCENTS[0];
    const r = document.documentElement;
    r.dataset.mode = m[0];
    r.style.setProperty('--accent', a[2]);
    r.style.setProperty('--accent-btn', a[3]);
    r.style.setProperty('--on-accent', a[4]);
    r.style.colorScheme = m[0] === 'light' ? 'light' : 'dark';
    current = { mode: m[0], accent: a[0] };
    try { localStorage.setItem(KEY, JSON.stringify(current)); } catch (e) { /* storage can be off */ }
    return current;
  }
  function set(t) {
    apply(t);
    if (saver) saver(current);
    document.querySelectorAll('.th-pick').forEach(mark);
    return current;
  }
  function mark(box) {
    box.querySelectorAll('[data-mode]').forEach(b => b.setAttribute('aria-pressed', String(b.dataset.mode === current.mode)));
    box.querySelectorAll('[data-accent]').forEach(b => b.setAttribute('aria-pressed', String(b.dataset.accent === current.accent)));
  }
  function el(tag, cls, attrs) {
    const e = document.createElement(tag);
    if (cls) e.className = cls;
    for (const k in attrs || {}) e.setAttribute(k, attrs[k]);
    return e;
  }
  // picker() builds the theme chooser: one row of modes, one row of accent colours.
  function picker() {
    const box = el('div', 'th-pick');
    const ml = el('div', 'th-label'); ml.textContent = 'Theme';
    const modes = el('div', 'th-modes');
    for (const [id, name, bg, panel] of MODES) {
      const b = el('button', 'th-mode', { type: 'button', 'data-mode': id, title: name });
      const sw = el('span', 'th-swatch');
      sw.style.background = bg;
      const card = el('i'); card.style.background = panel; sw.append(card);
      const bar = el('b'); sw.append(bar);
      const t = el('span', 'th-name'); t.textContent = name;
      b.append(sw, t);
      b.onclick = () => set({ mode: id });
      modes.append(b);
    }
    const al = el('div', 'th-label'); al.textContent = 'Accent colour';
    const accents = el('div', 'th-accents');
    for (const [id, name, color] of ACCENTS) {
      const b = el('button', 'th-acc', { type: 'button', 'data-accent': id, title: name, 'aria-label': name });
      b.style.background = color;
      b.onclick = () => set({ accent: id });
      accents.append(b);
    }
    box.append(ml, modes, al, accents);
    mark(box);
    return box;
  }
  // init() loads the saved choice from the app and tells it how to save changes.
  function init(load, save) {
    saver = save;
    return Promise.resolve().then(load).then(t => { if (t && t.mode) apply(t); }).catch(() => {});
  }

  try { apply(JSON.parse(localStorage.getItem(KEY)) || {}); } catch (e) { apply({}); }
  window.Themes = { MODES, ACCENTS, apply, set, picker, init, get: () => current };
})();
