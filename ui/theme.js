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
    ['red', 'Red', '#d84a3a', '#c74435', '#ffffff'],
    ['orange', 'Orange', '#d9782b', '#d9782b', '#111111'],
    ['gold', 'Gold', '#c2952a', '#c2952a', '#111111'],
    ['green', 'Green', '#2f9e57', '#2f9e57', '#111111'],
    ['teal', 'Teal', '#1f9c92', '#1f9c92', '#111111'],
    ['blue', 'Blue', '#2f7fd8', '#2b75c7', '#ffffff'],
    ['purple', 'Purple', '#8a5cd0', '#8a5cd0', '#ffffff'],
    ['pink', 'Pink', '#d1467e', '#c04074', '#ffffff'],
  ];
  // Fonts that come with Windows, so nothing has to be downloaded.
  const FONTS = [
    [
      'default',
      'Segoe UI',
      '"Segoe UI Variable Text", "Segoe UI", system-ui, sans-serif',
      '"Segoe UI Variable Display", "Segoe UI", system-ui, sans-serif',
    ],
    ['bahnschrift', 'Bahnschrift', 'Bahnschrift, "Segoe UI", sans-serif'],
    ['cascadia', 'Cascadia', '"Cascadia Code", "Cascadia Mono", Consolas, "Segoe UI", monospace'],
    ['verdana', 'Verdana', 'Verdana, "Segoe UI", sans-serif'],
    ['trebuchet', 'Trebuchet', '"Trebuchet MS", "Segoe UI", sans-serif'],
    ['candara', 'Candara', 'Candara, "Segoe UI", sans-serif'],
    ['georgia', 'Georgia', 'Georgia, "Segoe UI", serif'],
    ['comic', 'Comic Sans', '"Comic Sans MS", "Segoe UI", sans-serif'],
    ['ink', 'Ink Free', '"Ink Free", "Segoe Print", "Segoe UI", sans-serif'],
  ];
  const SIZES = [
    [90, 'Small'],
    [100, 'Normal'],
    [110, 'Large'],
    [125, 'Larger'],
  ];
  const KEY = 'legend.theme';
  let current = { mode: 'dark', accent: 'red', font: 'default', size: 100 };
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
    const f = FONTS.find(x => x[0] === t.font) || FONTS[0];
    if (f[0] === 'default') {
      r.style.removeProperty('--ui');
      r.style.removeProperty('--display');
    } else {
      r.style.setProperty('--ui', f[2]);
      r.style.setProperty('--display', f[3] || f[2]);
    }
    const size = SIZES.some(x => x[0] === t.size) ? t.size : 100;
    r.style.zoom = size === 100 ? '' : String(size / 100);
    current = { mode: m[0], accent: a[0], font: f[0], size };
    try {
      localStorage.setItem(KEY, JSON.stringify(current));
    } catch (e) {
      /* storage can be off */
    }
    return current;
  }
  function set(t) {
    apply(t);
    if (saver) saver(current);
    document.querySelectorAll('.th-font').forEach(f => mark(f.closest('.th-pick')));
    return current;
  }
  function mark(box) {
    box.querySelector('.th-mode').value = current.mode;
    box
      .querySelectorAll('[data-accent]')
      .forEach(b => b.setAttribute('aria-pressed', String(b.dataset.accent === current.accent)));
    box.querySelector('.th-font').value = current.font;
    box.querySelector('.th-size').value = current.size;
  }
  function el(tag, cls, attrs) {
    const e = document.createElement(tag);
    if (cls) e.className = cls;
    for (const k in attrs || {}) e.setAttribute(k, attrs[k]);
    return e;
  }
  // One row each for the greys, the accent colour, the font and the text size.
  function picker() {
    const box = el('div', 'th-pick');
    const label = text => {
      const e = el('div', 'th-label');
      e.textContent = text;
      return e;
    };
    const modes = el('select', 'th-mode', { 'aria-label': 'Theme' });
    for (const [id, name] of MODES) {
      const o = el('option', '', { value: id });
      o.textContent = name;
      modes.append(o);
    }
    modes.onchange = () => set({ mode: modes.value });
    const accents = el('div', 'th-accents');
    for (const [id, name, color] of ACCENTS) {
      const b = el('button', 'th-acc', { type: 'button', 'data-accent': id, title: name, 'aria-label': name });
      b.style.background = color;
      b.onclick = () => set({ accent: id });
      accents.append(b);
    }
    const fonts = el('select', 'th-font', { 'aria-label': 'Text font' });
    for (const [id, name, stack] of FONTS) {
      const o = el('option', 'notr', { value: id });
      o.textContent = name;
      o.style.fontFamily = stack;
      fonts.append(o);
    }
    fonts.onchange = () => set({ font: fonts.value });
    const sizes = el('select', 'th-size', { 'aria-label': 'Text size' });
    for (const [v, name] of SIZES) {
      const o = el('option', '', { value: v });
      o.textContent = name;
      sizes.append(o);
    }
    sizes.onchange = () => set({ size: Number(sizes.value) });
    box.append(label('Theme'), modes, label('Accent colour'), accents, label('Text font'), fonts, label('Text size'), sizes);
    mark(box);
    return box;
  }
  // init() loads the saved choice from the app and tells it how to save changes.
  function init(load, save) {
    saver = save;
    return Promise.resolve()
      .then(load)
      .then(t => {
        if (t && t.mode) apply(t);
      })
      .catch(() => {});
  }

  try {
    apply(JSON.parse(localStorage.getItem(KEY)) || {});
  } catch (e) {
    apply({});
  }
  window.Themes = { MODES, ACCENTS, FONTS, SIZES, apply, set, picker, init, get: () => current };
})();
