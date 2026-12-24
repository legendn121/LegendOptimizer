/* Languages, shared by Legend Optimizer and Legend Presence.
   The app is written in English. locales/en.js lists every English sentence
   under a short id, and locales/<code>.js has the same ids in that language.
   This file swaps the words on screen as the page draws them, so anything
   without a translation simply stays in English. Text the user typed is never
   touched: inputs, and anything inside an element with class "notr". */
(function () {
  'use strict';
  const LANGS = [
    ['en', 'English'],
    ['ar', 'العربية'],
    ['es', 'Español'],
    ['fr', 'Français'],
    ['pt', 'Português'],
    ['de', 'Deutsch'],
    ['tr', 'Türkçe'],
  ];
  const RTL = { ar: true };
  const ATTRS = ['placeholder', 'title', 'aria-label', 'alt'];
  const SKIP = '.notr, input, textarea, script, style, code, [contenteditable]';
  let lang = 'en',
    map = null,
    pats = [],
    tpl = null,
    busy = false;
  const textEn = new WeakMap(),
    textOut = new WeakMap(),
    attrState = new WeakMap();

  const esc = s => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  // Dates that come from Windows in English, like "December 8, 2026".
  const DATE_RE = /\b((?:Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec)[a-z]*)\.? (\d{1,2}), (\d{4})\b/g;
  const MON = ['jan', 'feb', 'mar', 'apr', 'may', 'jun', 'jul', 'aug', 'sep', 'oct', 'nov', 'dec'];
  const localDates = s =>
    s.replace(DATE_RE, (m, mo, d, y) =>
      date(new Date(+y, MON.indexOf(mo.slice(0, 3).toLowerCase()), +d), {
        year: 'numeric',
        month: mo.length > 4 ? 'long' : 'short',
        day: 'numeric',
      }),
    );
  function compile(en, out) {
    const parts = en.split(/(\{\d\})/);
    const order = [];
    const re = parts
      .map(p => {
        const m = /^\{(\d)\}$/.exec(p);
        if (m) {
          order.push(+m[1]);
          return '([\\s\\S]*?)';
        }
        return esc(p);
      })
      .join('');
    return { re: new RegExp('^' + re + '$'), out, order };
  }
  function build(code) {
    map = null;
    pats = [];
    tpl = null;
    if (code === 'en') return;
    const en = window.LOC_EN || {},
      tr = (window.LOC || {})[code] || {};
    map = new Map();
    tpl = new Map();
    for (const id of Object.keys(tr)) {
      const e = en[id],
        t = tr[id];
      if (!e || !t) continue;
      if (!/\{\d\}/.test(e)) {
        map.set(e, t);
        continue;
      }
      tpl.set(e, t);
      // A sentence with too few fixed words, like "On {0}", would match far
      // too much on screen, so it is only used through f().
      const fixed = e.replace(/\{\d\}/g, '').replace(/[^A-Za-z]/g, '');
      if (fixed.length >= 3 && fixed !== 'and') pats.push(compile(e, t));
    }
    pats.sort((a, b) => b.re.source.length - a.re.source.length); // longest, most specific first
  }
  // t() translates one string. Words around it (spaces) are kept. What fills
  // a {0} is translated too when it is a known sentence, like "3 tweaks".
  function t(s, depth) {
    if (!map || !s) return s;
    const m = /^(\s*)([\s\S]*?)(\s*)$/.exec(s);
    const core = m[2];
    if (!core || !/[A-Za-z]{2}/.test(core)) return s; // numbers, sizes and symbols stay as they are
    let out = map.get(core);
    if (out === undefined && DATE_RE.test(core)) {
      DATE_RE.lastIndex = 0;
      const d = localDates(core);
      if (d !== core) return t(m[1] + d + m[3], depth);
    }
    DATE_RE.lastIndex = 0;
    if (out === undefined) {
      for (const p of pats) {
        const r = p.re.exec(core);
        if (!r) continue;
        out = p.out.replace(/\{(\d)\}/g, (_, i) => {
          const j = p.order.indexOf(+i);
          return j < 0 ? '' : (depth || 0) < 2 ? t(r[j + 1], (depth || 0) + 1) : r[j + 1];
        });
        break;
      }
    }
    return out === undefined ? s : m[1] + out + m[3];
  }
  // f() fills a sentence with {0}, {1} in the picked language, for words the
  // app sends somewhere else, like the status it shows on Discord.
  function f(en, ...args) {
    const out = (tpl && tpl.get(en)) || (map && map.get(en)) || en;
    return out.replace(/\{(\d)\}/g, (_, i) => (args[+i] === undefined ? '' : String(args[+i])));
  }
  // date() and time() write dates in the picked language, with 0-9 digits.
  const loc = () => (lang === 'ar' ? 'ar-u-nu-latn' : lang);
  function date(d, opts) {
    try {
      return new Date(d).toLocaleDateString(loc(), opts || { month: 'short', day: 'numeric' });
    } catch {
      return new Date(d).toLocaleDateString();
    }
  }
  function time(d) {
    try {
      return new Date(d).toLocaleTimeString(loc(), { hour: 'numeric', minute: '2-digit' });
    } catch {
      return new Date(d).toLocaleTimeString();
    }
  }
  const skipped = el => !el || (el.closest && el.closest(SKIP));

  function doText(n) {
    if (skipped(n.parentElement)) return;
    const cur = n.nodeValue;
    let en = textEn.get(n);
    if (en === undefined || cur !== textOut.get(n)) {
      en = cur;
      textEn.set(n, en);
    } // new words from the app
    const out = t(en);
    textOut.set(n, out);
    if (out !== cur) n.nodeValue = out;
  }
  function doAttr(el, a) {
    if (!el.hasAttribute || !el.hasAttribute(a) || (el.closest && el.closest('.notr'))) return;
    const cur = el.getAttribute(a);
    let st = attrState.get(el);
    if (!st) {
      st = {};
      attrState.set(el, st);
    }
    const s = st[a] || (st[a] = {});
    if (s.en === undefined || cur !== s.out) s.en = cur;
    const out = t(s.en);
    s.out = out;
    if (out !== cur) el.setAttribute(a, out);
  }
  function walk(root) {
    if (!root) return;
    if (root.nodeType === 3) {
      doText(root);
      return;
    }
    if (root.nodeType !== 1 && root.nodeType !== 9 && root.nodeType !== 11) return;
    const w = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
    for (let n = w.nextNode(); n; n = w.nextNode()) doText(n);
    const els = root.querySelectorAll ? root.querySelectorAll('[placeholder],[title],[aria-label],[alt]') : [];
    if (root.nodeType === 1) for (const a of ATTRS) doAttr(root, a);
    for (const el of els) for (const a of ATTRS) doAttr(el, a);
  }
  const obs = new MutationObserver(list => {
    if (busy || !map) return; // English needs no work
    busy = true;
    try {
      for (const m of list) {
        if (m.type === 'childList') m.addedNodes.forEach(walk);
        else if (m.type === 'characterData') doText(m.target);
        else if (m.type === 'attributes') doAttr(m.target, m.attributeName);
      }
    } finally {
      busy = false;
    }
  });

  function load(code) {
    return new Promise(res => {
      if (code === 'en' || (window.LOC || {})[code]) return res();
      const s = document.createElement('script');
      s.src = 'locales/' + code + '.js';
      s.onload = s.onerror = () => res();
      document.head.append(s);
    });
  }
  // set() switches the language and redraws the words already on screen.
  async function set(code) {
    if (!LANGS.some(x => x[0] === code)) code = 'en';
    await load(code);
    lang = code;
    build(code);
    const r = document.documentElement;
    r.lang = code;
    r.dir = RTL[code] ? 'rtl' : 'ltr';
    busy = true;
    try {
      walk(document.body);
    } finally {
      busy = false;
    }
    return code;
  }
  function start() {
    obs.observe(document.body, { childList: true, subtree: true, characterData: true, attributes: true, attributeFilter: ATTRS });
  }
  if (document.body) start();
  else document.addEventListener('DOMContentLoaded', start);
  window.I18n = { LANGS, set, t: s => t(s, 0), f, date, time, get: () => lang };
})();
