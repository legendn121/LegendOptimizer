'use strict';

/* Legend Optimizer window. Plain DOM, no libraries. Everything that changes
   the PC goes through a review dialog first. */

const $ = (s, r = document) => r.querySelector(s);
const SVGNS = 'http://www.w3.org/2000/svg';

function h(tag, attrs, ...kids) {
  const el = document.createElement(tag);
  setAttrs(el, attrs);
  add(el, kids);
  return el;
}
function s(tag, attrs, ...kids) {
  const el = document.createElementNS(SVGNS, tag);
  setAttrs(el, attrs);
  add(el, kids);
  return el;
}
function setAttrs(el, attrs) {
  if (!attrs) return;
  for (const [k, v] of Object.entries(attrs)) {
    if (v === null || v === undefined || v === false) continue;
    if (k === 'class') el.setAttribute('class', v);
    else if (k === 'style' && typeof v === 'object') Object.assign(el.style, v);
    else if (k.startsWith('on') && typeof v === 'function') el.addEventListener(k.slice(2), v);
    else if (k === 'text') el.textContent = v;
    else if (v === true) el.setAttribute(k, '');
    else el.setAttribute(k, String(v));
  }
}
function fill(el, ...kids) { el.replaceChildren(); add(el, kids); return el; }
function add(el, kids) {
  for (const k of kids.flat(Infinity)) {
    if (k === null || k === undefined || k === false) continue;
    el.append(k instanceof Node ? k : document.createTextNode(String(k)));
  }
}

const icons = {
  overview: 'M4 14a8 8 0 1 1 16 0M12 14l4-5M3 18h18',
  tweaks: 'M4 6h10M18 6h2M4 12h4M12 12h8M4 18h12M20 18h0M14 4v4M8 10v4M16 16v4',
  startup: 'M12 3v8M6.3 7.3a8 8 0 1 0 11.4 0',
  services: 'M12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6zM19.4 15a1.7 1.7 0 0 0 .3 1.8l.1.1a2 2 0 1 1-2.8 2.8l-.1-.1a1.7 1.7 0 0 0-1.8-.3 1.7 1.7 0 0 0-1 1.5V21a2 2 0 1 1-4 0v-.1a1.7 1.7 0 0 0-1.1-1.5 1.7 1.7 0 0 0-1.8.3l-.1.1a2 2 0 1 1-2.8-2.8l.1-.1a1.7 1.7 0 0 0 .3-1.8 1.7 1.7 0 0 0-1.5-1H3a2 2 0 1 1 0-4h.1a1.7 1.7 0 0 0 1.5-1.1 1.7 1.7 0 0 0-.3-1.8l-.1-.1a2 2 0 1 1 2.8-2.8l.1.1a1.7 1.7 0 0 0 1.8.3H9a1.7 1.7 0 0 0 1-1.5V3a2 2 0 1 1 4 0v.1a1.7 1.7 0 0 0 1 1.5 1.7 1.7 0 0 0 1.8-.3l.1-.1a2 2 0 1 1 2.8 2.8l-.1.1a1.7 1.7 0 0 0-.3 1.8V9a1.7 1.7 0 0 0 1.5 1H21a2 2 0 1 1 0 4h-.1a1.7 1.7 0 0 0-1.5 1z',
  processes: 'M4 6h16M4 12h10M4 18h6',
  health: 'M3 12h4l2-5 4 10 2-5h6',
  updates: 'M20 11a8 8 0 0 0-14.9-3M4 5v4h4M4 13a8 8 0 0 0 14.9 3M20 19v-4h-4',
  apps: 'M12 3v12M7 10l5 5 5-5M4 19h16',
  tools: 'M14.7 6.3a4 4 0 0 0 5 5L21 13l-8 8-3-3 8-8-1.3-1.3a4 4 0 0 0-5-5L13 5zM3 21l6-6',
  undo: 'M9 14L4 9l5-5M4 9h10a6 6 0 0 1 0 12h-3',
  lock: 'M7 11V8a5 5 0 0 1 10 0v3M5 11h14v10H5z',
  search: 'M11 18a7 7 0 1 0 0-14 7 7 0 0 0 0 14zM21 21l-4.3-4.3',
  warn: 'M12 3l10 18H2L12 3zM12 10v5M12 18h0',
  check: 'M5 12l4 4 10-10',
  play: 'M7 5l12 7-12 7z',
};
function icon(name, cls) {
  return s('svg', { viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor', 'stroke-width': 1.8, 'stroke-linecap': 'round', 'stroke-linejoin': 'round', class: cls || null },
    s('path', { d: icons[name] }));
}

/* ---------- state */
const store = {
  get(k, d) { try { const v = localStorage.getItem('lo.' + k); return v === null ? d : JSON.parse(v); } catch { return d; } },
  set(k, v) { try { localStorage.setItem('lo.' + k, JSON.stringify(v)); } catch { /* storage can be unavailable */ } },
};
const S = {
  data: null, page: 'overview',
  sel: { t: new Set(), s: new Set(), v: new Set() },
  target: store.get('target', 3.0), q: '', filter: 'all', open: new Set(), preset: 0,
  planApps: null, health: null, hTimer: null, hRefs: null, history: null, dnsPick: null, sitesText: null,
  apps: null, appSel: new Set(), appTimer: null,
  anim: store.get('anim', true), locked: false, firstLoad: true, groupsOpen: null,
};

/* ---------- server */
async function api(path, body) {
  const opt = body === undefined ? {} : { method: 'POST', headers: { 'X-PCOpt': '1', 'Content-Type': 'application/json' }, body: JSON.stringify(body) };
  const r = await fetch(path, opt);
  if (!r.ok && r.status !== 400 && r.status !== 409) throw new Error((await r.text()) || r.statusText);
  return r.json();
}
const post = (p, b = {}) => api(p, b);

/* ---------- helpers */
const fmtMB = mb => (Math.abs(mb) >= 1024 ? (mb / 1024).toFixed(1) + ' GB' : Math.round(mb) + ' MB');
const gb = mb => (mb / 1024).toFixed(1);
const plural = (n, one, many) => n + ' ' + (n === 1 ? one : (many || one + 's'));
const tweaks = () => (S.data ? S.data.tweaks.filter(t => !t.hidden) : []);
const tweakById = id => S.data && S.data.tweaks.find(t => t.id === id);
const stateWord = { on: 'Applied', partial: 'Partly applied', off: 'Not applied', unavailable: 'Not on this PC' };
const stateLed = { on: 'green', partial: 'amber', off: '', unavailable: '' };
const presets = [
  { n: 1, name: 'Minimal', hint: 'Privacy basics' },
  { n: 2, name: 'Standard', hint: 'Recommended' },
  { n: 3, name: 'Advanced', hint: 'More memory' },
  { n: 4, name: 'Clean', hint: 'As far as is safe' },
];

function toast(msg) {
  const t = $('#toast');
  t.textContent = msg;
  t.classList.add('show');
  clearTimeout(t._h);
  t._h = setTimeout(() => t.classList.remove('show'), 2600);
}

function countUp(el, to, fmt, dur = 900) {
  if (!S.anim) { el.textContent = fmt(to); return; }
  const from = Number(el.dataset.v || 0);
  const t0 = performance.now();
  const step = now => {
    const p = Math.min(1, (now - t0) / dur);
    const e = 1 - Math.pow(1 - p, 3);
    el.textContent = fmt(from + (to - from) * e);
    if (p < 1) requestAnimationFrame(step);
  };
  el.dataset.v = to;
  requestAnimationFrame(step);
}

/* ---------- navigation */
const pages = [
  { id: 'overview', label: 'Overview', sub: 'What your PC is using now, and a plan to reach your target.' },
  { id: 'tweaks', label: 'Tweaks', sub: 'Pick a preset or switch on single settings, then press Optimize.' },
  { id: 'startup', label: 'Startup', sub: 'Programs that start with Windows. Switch on the ones to stop.' },
  { id: 'services', label: 'Services', sub: 'Background services from other apps. Windows and driver services are always left alone.' },
  { id: 'processes', label: 'Processes', sub: 'Everything running right now, grouped by program.' },
  { id: 'health', label: 'Health', sub: 'Live readings from your CPU, GPU, memory and drives.' },
  { id: 'updates', label: 'Updates', sub: 'What Windows Update changed, and what costs performance on this PC.' },
  { id: 'apps', label: 'Apps', sub: 'Tick the apps you want and install them in one go, straight from their official sources.' },
  { id: 'tools', label: 'Tools', sub: 'DNS, blocked websites, repair tools and Windows panels.' },
  { id: 'undo', label: 'Undo and log', sub: 'Every change is recorded first, so it can be put back.' },
];

function navCount(id) {
  const d = S.data;
  if (!d) return null;
  switch (id) {
    case 'tweaks': { const n = tweaks().filter(t => t.state === 'off' || t.state === 'partial').length; return n ? { n } : null; }
    case 'startup': { const n = d.startup.filter(i => i.enabled && !i.protected).length; return n ? { n } : null; }
    case 'services': { const n = d.services.filter(i => !i.protected).length; return n ? { n } : null; }
    case 'updates': { const n = d.drift.length + d.audit.filter(a => a.level === 'warn').length; return n ? { n, alert: d.drift.length > 0 } : null; }
    case 'undo': return d.journal ? { n: d.journal } : null;
  }
  return null;
}

function renderNav() {
  const nav = $('#nav');
  const glow = $('#nav-glow');
  nav.replaceChildren(glow);
  for (const p of pages) {
    const c = navCount(p.id);
    nav.append(h('button', { class: 'nav-btn', 'aria-current': S.page === p.id ? 'page' : null, onclick: () => go(p.id) },
      icon(p.id), p.label, c ? h('span', { class: 'count' + (c.alert ? ' alert' : ''), text: c.n }) : null));
  }
  requestAnimationFrame(placeGlow);
}
function placeGlow() {
  const cur = $('#nav .nav-btn[aria-current="page"]');
  const glow = $('#nav-glow');
  if (cur) glow.style.transform = `translateY(${cur.offsetTop}px)`;
}

function go(id) {
  if (S.page === id) return;
  S.page = id;
  if (id === 'apps') loadApps();
  stopHealth();
  render(true);
  $('#content').scrollTop = 0;
}

/* ---------- top header and action bar */
function renderTop() {
  const d = S.data;
  const p = pages.find(x => x.id === S.page);
  const chips = [];
  if (d && d.demo) chips.push(h('span', { class: 'chip demo', text: 'Demo data, not your PC' }));
  if (d) {
    const w = d.win;
    chips.push(h('span', { class: 'chip' }, h('span', { class: 'led ' + (w.status === 'behind' ? 'amber' : 'green') }), 'Windows 11 ' + w.version));
    chips.push(h('span', { class: 'chip', text: 'Build ' + w.full }));
  }
  $('#top').replaceChildren(h('div', null, h('h1', { text: p.label }), h('p', { class: 'sub', text: p.sub })), h('div', { class: 'chips' }, chips));
}

function selection() {
  return { tweaks: [...S.sel.t], startup: [...S.sel.s], services: [...S.sel.v] };
}
function selCount() { return S.sel.t.size + S.sel.s.size + S.sel.v.size; }

function renderBar() {
  const bar = $('#bar');
  const d = S.data;
  if (!d) { fill(bar, h('span', { class: 'summary', text: 'Reading your PC...' })); return; }
  if (S.page === 'apps') {
    const A = S.apps, n = S.appSel.size;
    if (A && A.job && A.job.running) {
      const cur = (A.apps.find(a => a.id === A.job.current) || {}).name || '';
      fill(bar, h('span', { class: 'summary' }, h('b', { text: `${A.job.mode === 'update' ? 'Updating' : 'Installing'} ${(A.job.done || []).length + (A.job.same || []).length + Object.keys(A.job.failed || {}).length + 1} of ${A.job.total}` }), cur ? ': ' + cur + '. Windows may ask for permission.' : ''));
      return;
    }
    const nInst = A ? A.apps.filter(a => !a.site && A.installed && A.installed[a.id]).length : 0;
    fill(bar, h('span', { class: 'summary' }, n ? [h('b', { text: plural(n, 'app') }), ' selected.'] : 'Tick the apps you want.'),
      n ? h('button', { class: 'key ghost', onclick: () => { S.appSel.clear(); render(); } }, 'Clear') : null,
      h('button', { class: 'key', disabled: !nInst || (A && A.checking), title: 'Updates the apps from this list that you already have', onclick: updateApps }, icon('updates'), 'Update all'),
      h('button', { class: 'key primary big', disabled: !n, onclick: installApps }, icon('apps'), 'Install'));
    return;
  }
  if (S.page === 'updates' && d.drift.length) {
    fill(bar, h('span', { class: 'summary' }, h('b', { text: plural(d.drift.length, 'setting') }), ' changed back since you optimized.'),
      h('button', { class: 'key primary big', onclick: fixDrift }, 'Fix what Windows reset'));
    return;
  }
  if (S.page === 'health') {
    fill(bar, h('span', { class: 'summary' }, h('span', { class: 'led green pulse', style: { display: 'inline-block', marginRight: '8px' } }), 'Live. Readings refresh every 2.5 seconds while this page is open.'));
    return;
  }
  if (S.page === 'tools' || S.page === 'undo') {
    fill(bar, h('span', { class: 'summary', text: 'Changes made here are recorded too, and Undo can put them back.' }));
    return;
  }
  const n = selCount();
  const undoable = [...S.sel.t].filter(id => { const t = tweakById(id); return t && (t.state === 'on' || t.state === 'partial'); });
  const parts = [];
  if (S.sel.t.size) parts.push(plural(S.sel.t.size, 'tweak'));
  if (S.sel.s.size) parts.push(plural(S.sel.s.size, 'startup app'));
  if (S.sel.v.size) parts.push(plural(S.sel.v.size, 'service'));
  fill(bar, 
    h('span', { class: 'summary' }, n ? [h('b', { text: parts.join(', ') }), ' selected. You will see every change before anything happens.'] : 'Nothing selected yet. Optimize starts with the Standard preset.'),
    undoable.length ? h('button', { class: 'key', onclick: () => undoTweaks(undoable) }, icon('undo'), 'Undo ' + plural(undoable.length, 'selected tweak')) : null,
    n ? h('button', { class: 'key ghost', onclick: () => { clearSel(); render(); } }, 'Clear') : null,
    h('button', { class: 'key primary big', onclick: optimize }, icon('play'), 'Optimize'),
  );
}
function clearSel() { S.sel.t.clear(); S.sel.s.clear(); S.sel.v.clear(); S.preset = 0; }

/* ---------- Apps */
async function loadApps() {
  let next; try { next = await api('/api/apps'); } catch { return; }
  const key = JSON.stringify(next);
  const changed = key !== S.appsKey;
  S.apps = next; S.appsKey = key;
  // only redraw when something changed, so clicks are not eaten mid-redraw
  if (S.page === 'apps' && changed) render();
  clearTimeout(S.appTimer);
  if (S.page === 'apps' && (S.apps.checking || (S.apps.job && S.apps.job.running))) S.appTimer = setTimeout(loadApps, 1500);
}
async function installApps() {
  const ids = [...S.appSel];
  if (!ids.length) return;
  const r = await post('/api/apps/install', { ids });
  if (!r.ok) { toast(r.message || 'Could not start.'); return; }
  S.appSel.clear();
  toast('Installing ' + plural(ids.length, 'app') + '...');
  loadApps();
}
async function updateApps() {
  const r = await post('/api/apps/install', { update: true });
  if (!r.ok) { toast(r.message || 'Could not start.'); return; }
  toast('Updating your installed apps...');
  loadApps();
}
function pApps() {
  const A = S.apps;
  if (!A) { loadApps(); return h('div', { class: 'page' }, h('div', { class: 'panel empty' }, 'Loading the app list...')); }
  if (!A.winget) return h('div', { class: 'page' }, h('div', { class: 'panel' }, h('h2', { text: 'Installer missing' }),
    h('p', { class: 'lead', text: 'This page uses winget, which comes with Windows 11 as "App Installer". Get App Installer from the Microsoft Store, then come back.' })));
  const job = A.job || {}, failed = job.failed || {}, done = new Set(job.done || []), same = new Set(job.same || []);
  const upd = job.mode === 'update';
  const groups = [];
  for (const a of A.apps) { let g = groups.find(x => x.name === a.group); if (!g) groups.push(g = { name: a.group, items: [] }); g.items.push(a); }
  const tile = a => {
    if (a.site) return h('button', { class: 'app-tile site', onclick: () => post('/api/open', { id: a.id }) },
      h('span', { class: 'app-box' }), h('span', { class: 'app-txt' }, h('b', { text: a.name }), h('small', { text: a.note })),
      h('span', { class: 'app-tag', text: 'Open site' }));
    const inst = A.installed && A.installed[a.id], busy = job.running && job.current === a.id, on = S.appSel.has(a.id);
    let tag = null;
    if (busy) tag = h('span', { class: 'app-tag busy', text: upd ? 'Updating' : 'Installing' });
    else if (failed[a.id]) tag = h('span', { class: 'app-tag bad', text: failed[a.id] });
    else if (upd && done.has(a.id)) tag = h('span', { class: 'app-tag ok', text: 'Updated' });
    else if (upd && same.has(a.id)) tag = h('span', { class: 'app-tag ok', text: 'Up to date' });
    else if (inst || done.has(a.id)) tag = h('span', { class: 'app-tag ok', text: 'Installed' });
    return h('label', { class: 'app-tile' + (on ? ' on' : '') + (inst ? ' inst' : '') },
      h('input', { type: 'checkbox', checked: on, disabled: job.running, onchange: e => { e.target.checked ? S.appSel.add(a.id) : S.appSel.delete(a.id); render(); } }),
      h('span', { class: 'app-box' }),
      h('span', { class: 'app-txt' }, h('b', { text: a.name }), h('small', { text: a.note })), tag);
  };
  return h('div', { class: 'page' },
    h('div', { class: 'app-trust' }, h('b', { text: 'Every app here comes straight from its official source.' }),
      h('span', { text: 'No mirrors, no repacks, nothing modified.' })),
    A.checking ? h('div', { class: 'faint', text: 'Checking what is already installed...' }) : null,
    h('div', { class: 'app-groups' }, groups.map(g => h('div', { class: 'panel app-group' }, h('h2', { text: g.name }), h('div', { class: 'app-list' }, g.items.map(tile))))),
    h('p', { class: 'faint', text: 'Apps come from the Windows Package Manager (winget), which downloads each one from its maker. Already installed apps are updated if a newer version exists.' }));
}

/* ---------- render */
function render(enter) {
  renderNav();
  renderTop();
  const c = $('#content');
  let page;
  if (!S.data) page = h('div', { class: 'page' }, h('div', { class: 'panel empty' }, 'Reading your PC. This takes a few seconds.'));
  else page = ({ overview: pOverview, tweaks: pTweaks, startup: pStartup, services: pServices, processes: pProcesses, health: pHealth, updates: pUpdates, tools: pTools, apps: pApps, undo: pUndo }[S.page])();
  if (enter) page.classList.add('enter');
  const keep = c.scrollTop;
  c.replaceChildren(page);
  if (!enter) c.scrollTop = keep;
  renderBar();
}

/* ---------- Overview */
const catColors = { windows: 'var(--c-win)', system: 'var(--c-sys)', apps: 'var(--c-app)', web: 'var(--c-web)' };

function dimm(d) {
  const W = 880, H = 214, total = d.totalMb, used = d.usedMb;
  const chipsN = 8, cx0 = 46, cw = 86, gap = 13, cy = 46, ch = 96;
  const segs = [['windows', d.cats.windows], ['system', d.cats.system], ['apps', d.cats.apps], ['web', d.cats.web]];
  const svg = s('svg', { class: 'dimm', viewBox: `0 0 ${W} ${H}`, role: 'img', 'aria-label': `Memory module: ${gb(used)} of ${gb(total)} GB in use` });
  const defs = s('defs', null,
    s('linearGradient', { id: 'pcb', x1: 0, y1: 0, x2: 0, y2: 1 }, s('stop', { offset: 0, 'stop-color': '#173a2c' }), s('stop', { offset: 1, 'stop-color': '#0d2a1f' })),
    s('linearGradient', { id: 'chip', x1: 0, y1: 0, x2: 0, y2: 1 }, s('stop', { offset: 0, 'stop-color': '#2a2f36' }), s('stop', { offset: 1, 'stop-color': '#14171b' })),
    s('linearGradient', { id: 'gold', x1: 0, y1: 0, x2: 0, y2: 1 }, s('stop', { offset: 0, 'stop-color': '#f5d27a' }), s('stop', { offset: 1, 'stop-color': '#b8862b' })),
    s('filter', { id: 'glow', x: '-20%', y: '-20%', width: '140%', height: '140%' }, s('feGaussianBlur', { stdDeviation: 3, result: 'b' }), s('feMerge', null, s('feMergeNode', { in: 'b' }), s('feMergeNode', { in: 'SourceGraphic' }))));
  svg.append(defs);
  // board with the DDR4 key notch
  svg.append(s('path', { d: `M14 18 h${W - 28} a8 8 0 0 1 8 8 v${H - 70} h-${W / 2 - 40} v10 a6 6 0 0 1 -12 0 v-10 H6 v-${H - 70} a8 8 0 0 1 8 -8z`, fill: 'url(#pcb)', stroke: '#2b5a45', 'stroke-width': 1 }));
  for (let i = 0; i < 14; i++) svg.append(s('rect', { x: 20 + i * 61, y: 152, width: 46, height: 3, rx: 1.5, fill: '#1f4a39' }));
  // gold contacts
  for (let x = 16; x < W - 16; x += 7.2) {
    if (Math.abs(x - W / 2 + 6) < 9) continue;
    svg.append(s('rect', { x, y: H - 52 + 18, width: 4.6, height: 26, rx: 1, fill: 'url(#gold)' }));
  }
  // label sticker
  const mods = (S.health && S.health.modules) || [];
  const speed = mods.length && mods[0].configured ? mods[0].configured : 0;
  svg.append(s('rect', { x: W - 214, y: 24, width: 180, height: 16, rx: 3, fill: '#e9ecef', opacity: .9 }));
  svg.append(s('text', { x: W - 206, y: 36, fill: '#1b2027', 'font-family': 'Bahnschrift, sans-serif', 'font-size': 10.5, 'font-weight': 600 },
    `LEGEND ${Math.round(total / 1024)}GB${speed ? ' DDR4-' + speed : ''}`));
  // chips, each a slice of the memory
  const per = total / chipsN;
  for (let i = 0; i < chipsN; i++) {
    const x = cx0 + i * (cw + gap);
    svg.append(s('rect', { x, y: cy, width: cw, height: ch, rx: 4, fill: 'url(#chip)', stroke: '#363c45' }));
    for (let p = 0; p < 6; p++) {
      svg.append(s('rect', { x: x - 3, y: cy + 10 + p * 14, width: 3, height: 6, fill: '#8d939b' }));
      svg.append(s('rect', { x: x + cw, y: cy + 10 + p * 14, width: 3, height: 6, fill: '#8d939b' }));
    }
    const lo = i * per, hi = lo + per;
    let acc = 0;
    const g = s('g', { class: 'chipfill', style: `animation-delay:${80 + i * 70}ms` });
    for (const [k, mb] of segs) {
      const a = Math.max(lo, acc), b = Math.min(hi, acc + mb);
      if (b > a) g.append(s('rect', { x: x + 4 + (a - lo) / per * (cw - 8), y: cy + 6, width: (b - a) / per * (cw - 8), height: ch - 12, rx: 2, fill: catColors[k], opacity: .92 }));
      acc += mb;
    }
    svg.append(g);
    svg.append(s('text', { x: x + cw / 2, y: cy + ch - 10, fill: 'rgba(255,255,255,.35)', 'text-anchor': 'middle', 'font-family': 'Bahnschrift, sans-serif', 'font-size': 9 }, 'D4 ' + Math.round(per / 1024 * 8) + 'Gb'));
  }
  // target marker across the chip row
  const tx = cx0 + Math.min(1, S.target * 1024 / total) * (chipsN * (cw + gap) - gap);
  svg.append(s('g', { class: 'target', id: 'dimm-target', style: `transform: translateX(${tx}px)` },
    s('line', { x1: 0, y1: cy - 14, x2: 0, y2: cy + ch + 10 }),
    s('text', { x: 6, y: cy - 18 }, 'Target ' + S.target + ' GB')));
  return svg;
}

function defaultClose(name) { return /claude|brave|discord|spotify|obs|javaw|minecraft|tiktok|veadotube|steam|epic|chrome|msedge$|whatsapp|prism|sharex|roblox/i.test(name); }

function planCalc(d) {
  const o = d.optimal || {};
  const apps = o.topApps || [];
  if (!S.planApps) S.planApps = new Set(apps.filter(a => defaultClose(a.name)).map(a => a.name));
  const close = apps.filter(a => S.planApps.has(a.name)).reduce((x, a) => x + a.mb, 0);
  let picked = tweaks().filter(t => S.sel.t.has(t.id) && t.state !== 'on' && t.state !== 'unavailable');
  let assumed = false;
  if (!picked.length) { picked = tweaks().filter(t => t.preset >= 1 && t.preset <= 3 && t.state !== 'on' && t.state !== 'unavailable'); assumed = true; }
  const lo = picked.reduce((x, t) => x + Math.max(0, t.saveLo), 0);
  const hi = picked.reduce((x, t) => x + Math.max(0, t.saveHi), 0);
  return { used: d.usedMb, close, lo, hi, best: d.usedMb - close - hi, worst: d.usedMb - close - lo, picked: picked.length, assumed, apps };
}

function pOverview() {
  const d = S.data;
  const page = h('div', { class: 'page' });
  if (d.drift.length) page.append(driftBanner(d));
  const num = h('span', { class: 'num', text: '0.0' });
  const over = d.usedMb / 1024 - S.target;
  const verdict = h('div', { class: 'verdict ' + (over > 0 ? 'over' : 'under'), text: over > 0 ? `${over.toFixed(1)} GB over your target right now` : 'Under your target right now' });
  const tInput = h('input', { type: 'number', min: 1, max: 64, step: 0.1, value: S.target, 'aria-label': 'Target memory in GB',
    onchange: e => { const v = Math.max(1, Math.min(64, Number(e.target.value) || 3)); S.target = Math.round(v * 10) / 10; store.set('target', S.target); render(); } });
  page.append(h('div', { class: 'hero' },
    h('div', { class: 'panel' },
      h('div', { class: 'readout' }, num, h('span', { class: 'unit', text: 'GB in use' })),
      h('div', { class: 'readout-sub', text: `out of ${gb(d.totalMb)} GB. This window uses about ${fmtMB(d.ownMb)} and is not counted.` }),
      h('div', { class: 'dimm-wrap' }, dimm(d)),
      h('div', { class: 'legend' },
        h('span', null, h('i', { style: { background: 'var(--c-win)' } }), 'Windows', h('b', { text: fmtMB(d.cats.windows) })),
        h('span', null, h('i', { style: { background: 'var(--c-sys)' } }), 'Kernel, drivers and cache', h('b', { text: fmtMB(d.cats.system) })),
        h('span', null, h('i', { style: { background: 'var(--c-app)' } }), 'Programs', h('b', { text: fmtMB(d.cats.apps) })),
        h('span', null, h('i', { style: { background: 'var(--c-web)' } }), 'Web views', h('b', { text: fmtMB(d.cats.web) })),
        h('span', null, h('i', { style: { background: 'var(--well)' } }), 'Free', h('b', { text: fmtMB(d.totalMb - d.usedMb) })))),
    h('div', { class: 'panel target-box' },
      h('div', { class: 't-label', text: 'YOUR TARGET' }),
      h('div', { class: 'target-input' }, tInput, h('span', { class: 'muted', text: 'GB idle' })),
      verdict,
      h('p', { class: 'muted', style: { margin: 0, fontSize: '13px' }, text: 'Idle means after a restart with only your background apps open.' }),
      h('button', { class: 'key primary', onclick: () => { applyPreset(2); go('tweaks'); } }, 'Pick the Standard tweaks'),
      h('button', { class: 'key', onclick: rescan }, 'Scan again'))));
  requestAnimationFrame(() => countUp(num, d.usedMb / 1024, v => v.toFixed(1)));

  // Plan calculator
  const p = planCalc(d);
  const est = h('span', { class: 'v' });
  const reach = p.best <= S.target * 1024;
  page.append(h('div', { class: 'grid2' },
    h('div', { class: 'panel' },
      h('h2', { text: 'Plan to reach your target' }),
      h('p', { class: 'lead', text: 'Tick the programs you would close when idle. The estimate uses real numbers from this PC where it can, and typical results for the rest.' }),
      h('div', { class: 'plan-rows' },
        h('div', { class: 'plan-row' }, h('span', null, 'In use now'), h('span', { class: 'v', text: gb(p.used) + ' GB' })),
        h('div', { class: 'plan-row' },
          h('div', null, 'Programs you would close', h('div', { class: 'apps-pick' }, p.apps.map(a => h('label', { class: 'app-pill' + (S.planApps.has(a.name) ? ' on' : '') },
            h('input', { type: 'checkbox', checked: S.planApps.has(a.name), onchange: () => { S.planApps.has(a.name) ? S.planApps.delete(a.name) : S.planApps.add(a.name); render(); } }),
            h('span', { class: 'box' }), a.name, h('b', { text: fmtMB(a.mb) }))))),
          h('span', { class: 'v minus', text: '−' + gb(p.close) + ' GB' })),
        h('div', { class: 'plan-row' }, h('span', null, p.assumed ? `If you pick the Advanced preset (${plural(p.picked, 'tweak')} not applied yet)` : `The ${plural(p.picked, 'tweak')} you picked`),
          h('span', { class: 'v minus', text: `−${gb(p.lo)} to ${gb(p.hi)} GB` })),
        h('div', { class: 'plan-row plan-total' }, h('span', null, h('b', { text: 'Estimated idle' })), est)),
      h('p', { class: 'verdict ' + (reach ? 'under' : 'over'), style: { margin: '10px 0 0' },
        text: reach ? `About ${gb(Math.max(0, p.best))} to ${gb(Math.max(0, p.worst))} GB. Your ${S.target} GB target looks reachable.`
          : `About ${gb(Math.max(0, p.best))} to ${gb(Math.max(0, p.worst))} GB. To get under ${S.target} GB you would need to close more, or accept the Security trade-offs tweaks.` })),
    optimalPanel(d)));
  requestAnimationFrame(() => countUp(est, Math.max(0, p.best) / 1024, v => v.toFixed(1) + ' GB'));

  page.append(h('div', { class: 'grid2' }, auditPanel(d, 4), factsPanel(d)));
  return page;
}

function optimalPanel(d) {
  const o = d.optimal || {};
  const ramKB = d.facts.ramKb;
  const svcOK = o.svchostNow && o.svchostNow >= ramKB;
  const row = (label, led, value, note) => [h('dt', { text: label }), h('dd', null, h('span', { class: 'state' }, h('span', { class: 'led ' + led }), value), note ? h('div', { class: 'faint', style: { fontSize: '12.5px' }, text: note }) : null)];
  return h('div', { class: 'panel' },
    h('h2', { text: `Optimal settings for ${Math.round(o.totalGb)} GB` }),
    h('p', { class: 'lead', text: 'Worked out for the RAM in this PC.' }),
    h('dl', { class: 'opt-list' },
      row('Service grouping', svcOK ? 'green' : 'amber', svcOK ? `${o.svchostNow.toLocaleString()} KB, grouped` : 'Not grouped',
        `SvcHostSplitThresholdInKB. Best for you: ${o.svchostBest.toLocaleString()} KB (twice your RAM).`),
      row('Page file', /system managed/.test(o.pageFile) ? 'green' : o.pageFile === 'none' ? 'red' : 'amber', o.pageFile,
        'System managed is right for 16 GB. Never turn it off.'),
      row('Memory compression', o.compression ? 'green' : 'amber', o.compression ? 'On, keep it' : 'Off',
        'It saves RAM by packing idle memory. Turning it off freed nothing in tests.'),
      row('Kernel memory', o.kernelNpMb > 1024 ? 'red' : 'green', `${fmtMB(o.kernelNpMb)} non-paged, ${fmtMB(o.kernelPMb)} paged`,
        'Non-paged above about 1 GB points to a leaking driver.'),
      row('Cache', 'green', 'Free RAM works as cache', 'Cached files count as available, not in use, so they never hurt.')));
}

function driftBanner(d) {
  const w = d.win;
  const when = w.afterOptimize && w.lastCu ? ` The update installed on ${w.lastCu} came after you optimized.` : '';
  return h('div', { class: 'banner' },
    icon('warn', 'b-icon'),
    h('div', null, h('h3', { text: `Windows changed ${plural(d.drift.length, 'setting')} back` }),
      h('p', { text: d.drift.slice(0, 3).map(x => x.title).join(', ') + (d.drift.length > 3 ? ' and more.' : '.') + when })),
    h('button', { class: 'key primary', onclick: fixDrift }, 'Fix what Windows reset'));
}

function auditPanel(d, max) {
  const items = max ? d.audit.slice(0, max) : d.audit;
  return h('div', { class: 'panel' },
    h('h2', { text: 'Worth a look' }),
    h('p', { class: 'lead', text: items.length ? 'Things on this PC that cost performance or start by themselves.' : 'Nothing on this PC is costing performance right now.' }),
    h('div', { class: 'audit' }, items.map(a => h('div', { class: 'audit-item' },
      h('span', { class: 'led ' + (a.level === 'warn' ? 'red' : 'amber') }),
      h('div', null, h('h4', { text: a.title }), h('p', { text: a.why })),
      a.fix ? h('button', { class: 'key sm', onclick: () => auditFix(a) }, a.label) : null))),
    max && d.audit.length > max ? h('button', { class: 'key ghost sm', style: { marginTop: '10px' }, onclick: () => go('updates') }, `See all ${d.audit.length}`) : null);
}

function auditFix(a) {
  if (a.fix.startsWith('page:')) {
    const [, page, group] = a.fix.split(':');
    if (group) S.q = group;
    go(page);
    return;
  }
  if (a.fix.startsWith('open:')) { openSetting(a.fix.slice(5)); return; }
  const t = tweakById(a.fix);
  if (!t) return;
  review({ tweaks: [t.id], startup: [], services: [], title: a.label, lead: a.why });
}

function factsPanel(d) {
  const f = d.facts;
  const rows = [
    ['Windows', f.windows], ['Processor', f.cpu], ['Memory', `${gb(d.totalMb)} GB`], ['Running for', f.uptime],
    ['Drives', f.disks], ['Power plan', f.powerPlan || 'Unknown'], ['Security', f.vbsRunning ? 'VBS on' + (f.memoryIntegrity ? ', Memory integrity on' : '') : 'VBS off'],
    ['First measured', d.baseline ? `${gb(d.baseline.usedMb)} GB on ${new Date(d.baseline.at).toLocaleDateString(undefined, { month: 'short', day: 'numeric' })}` : 'Now'],
  ];
  return h('div', { class: 'panel' }, h('h2', { text: 'This PC' }), h('dl', { class: 'facts', style: { marginTop: '12px' } }, rows.map(([k, v]) => [h('dt', { text: k }), h('dd', { text: v })])));
}

/* ---------- Tweaks */
function applyPreset(n) {
  S.preset = n;
  S.sel.t.clear();
  for (const t of tweaks()) if (t.preset >= 1 && t.preset <= n && t.state !== 'on' && t.state !== 'unavailable') S.sel.t.add(t.id);
  toast(`${presets[n - 1].name}: ${plural(S.sel.t.size, 'tweak')} picked`);
}

function matches(t) {
  if (S.filter === 'todo' && (t.state === 'on' || t.state === 'unavailable')) return false;
  if (S.filter === 'done' && t.state !== 'on' && t.state !== 'partial') return false;
  if (!S.q) return true;
  const q = S.q.toLowerCase();
  return (t.title + ' ' + t.effect + ' ' + t.detail + ' ' + t.group + ' ' + t.id + ' ' + t.source).toLowerCase().includes(q);
}

function pTweaks() {
  const page = h('div', { class: 'page' });
  const search = h('input', { type: 'text', placeholder: 'Search tweaks, like memory or Copilot', value: S.q, 'aria-label': 'Search tweaks',
    oninput: e => { S.q = e.target.value; const pos = e.target.selectionStart; render(); const el = $('.search input'); if (el) { el.focus(); el.setSelectionRange(pos, pos); } } });
  page.append(h('div', { class: 'panel' },
    h('div', { class: 'toolbar' },
      h('div', { class: 'presets' }, presets.map(p => h('button', { class: 'key preset' + (S.preset === p.n ? ' on' : ''), onclick: () => { applyPreset(p.n); render(); } }, p.name, h('small', { text: p.hint }))),
        h('button', { class: 'key preset', onclick: () => { clearSel(); render(); toast('Selection cleared'); } }, 'Clear', h('small', { text: 'Untick all' }))),
      h('div', { class: 'spacer' }),
      h('div', { class: 'seg' }, [['all', 'All'], ['todo', 'Not applied'], ['done', 'Applied']].map(([k, l]) => h('button', { class: S.filter === k ? 'on' : null, onclick: () => { S.filter = k; render(); } }, l)))),
    h('div', { class: 'toolbar', style: { marginTop: '12px' } },
      h('label', { class: 'search' }, icon('search'), search),
      h('span', { class: 'faint', text: `${tweaks().length} tweaks. ${tweaks().filter(t => t.state === 'on').length} already applied.` }))));
  // Two fixed columns, balanced by size, so opening details never moves a group.
  const blocks = [];
  for (const g of S.data.groups) {
    const list = tweaks().filter(t => t.group === g && matches(t));
    if (!list.length) continue;
    const pickable = list.filter(t => t.state !== 'on' && t.state !== 'unavailable');
    const allOn = pickable.length && pickable.every(t => S.sel.t.has(t.id));
    blocks.push({ size: list.length + 2, el: h('div', { class: 'panel group' },
      h('div', { class: 'group-head' }, h('h3', { text: g }), h('span', { class: 'faint', text: plural(list.length, 'tweak') }),
        pickable.length ? h('button', { class: 'key ghost sm', onclick: () => { pickable.forEach(t => allOn ? S.sel.t.delete(t.id) : S.sel.t.add(t.id)); S.preset = 0; render(); } }, allOn ? 'Untick all' : 'Tick all') : null),
      list.map(tweakRow)) });
  }
  const groups = h('div', { class: 'groups' });
  if (!blocks.length) groups.append(h('div', { class: 'panel empty', text: 'No tweaks match. Try another word or show All.' }));
  else {
    const total = blocks.reduce((x, b) => x + b.size, 0);
    const left = h('div', { class: 'gcol' }), right = h('div', { class: 'gcol' });
    let acc = 0;
    for (const b of blocks) {
      (acc < total / 2 ? left : right).append(b.el);
      acc += b.size;
    }
    groups.append(left);
    if (right.childNodes.length) groups.append(right);
  }
  page.append(groups);
  return page;
}

function tweakRow(t) {
  const open = S.open.has(t.id);
  const tags = [];
  if (t.pending) tags.push(h('span', { class: 'chip', text: 'Waiting for restart' }));
  else if (t.restart) tags.push(h('span', { class: 'chip', text: 'Restart' }));
  if (t.signOut) tags.push(h('span', { class: 'chip', text: 'Sign out' }));
  const disabled = t.state === 'unavailable';
  return h('div', { class: 'tw' + (open ? ' open' : '') },
    h('div', { class: 'tw-row' },
      h('label', { class: 'sw', title: disabled ? 'Not available on this PC' : 'Select' },
        h('input', { type: 'checkbox', checked: S.sel.t.has(t.id), disabled, 'aria-label': t.title,
          onchange: e => { e.target.checked ? S.sel.t.add(t.id) : S.sel.t.delete(t.id); S.preset = 0; renderBar(); renderNav(); } }),
        h('span', { class: 'trk' }), h('span', { class: 'kn' })),
      h('div', null,
        h('div', { class: 'tw-title' }, t.title, tags),
        h('div', { class: 'tw-eff', text: t.effect }),
        h('button', { class: 'more', onclick: () => { open ? S.open.delete(t.id) : S.open.add(t.id); render(); } }, open ? 'Hide details' : 'Details')),
      h('div', { class: 'tw-meta' },
        h('span', { class: 'risk ' + t.risk, text: t.risk === 'low' ? 'Low risk' : t.risk === 'medium' ? 'Some risk' : 'High risk' }),
        h('span', { class: 'state' }, h('span', { class: 'led ' + (stateLed[t.state] || '') }), stateWord[t.state]))),
    h('div', { class: 'tw-detail' }, h('div', null, h('div', { class: 'inner' },
      t.detail ? h('p', { text: t.detail }) : null,
      t.caution ? h('p', { class: 'caution', text: t.caution }) : null,
      h('p', { class: 'faint', text: `Helps with: ${t.helps}. Source: ${t.source}.` + (t.saveHi > 0 ? ` Memory: about ${fmtMB(t.saveLo)} to ${fmtMB(t.saveHi)}.` : '') }),
      t.changes.length ? h('table', { class: 'changes' }, h('thead', null, h('tr', null, h('th', { text: 'Setting' }), h('th', { text: 'Now' }), h('th', { text: 'After' }))),
        h('tbody', null, t.changes.map(c => h('tr', null, h('td', { text: c.target }), h('td', { text: c.now }), h('td', { text: c.after })))))
        : h('p', { class: 'faint', text: t.state === 'unavailable' ? 'This PC does not have the parts this tweak changes.' : 'Every setting is already in place.' })))));
}

/* ---------- Startup and services */
function itemSwitch(set, id, label, disabled) {
  return h('label', { class: 'sw' },
    h('input', { type: 'checkbox', checked: set.has(id), disabled, 'aria-label': label, onchange: e => { e.target.checked ? set.add(id) : set.delete(id); renderBar(); } }),
    h('span', { class: 'trk' }), h('span', { class: 'kn' }));
}
const lockCell = () => h('span', { class: 'lock', title: 'Left alone' }, icon('lock'));

function pStartup() {
  const d = S.data;
  const items = d.startup;
  return h('div', { class: 'page' },
    h('div', { class: 'panel', style: { padding: 0 } },
      h('div', { class: 'group-head' }, h('h3', { text: 'Starts with Windows' }), h('span', { class: 'faint', text: `${items.filter(i => i.enabled).length} on, ${items.length} found` })),
      h('div', { class: 'list' }, items.map(i => h('div', { class: 'item' },
        i.protected ? lockCell() : itemSwitch(S.sel.s, i.id, 'Turn off ' + i.name, !i.enabled),
        h('div', null, h('div', { class: 'name', text: i.name }), h('div', { class: 'sub', text: i.source }), i.note ? h('div', { class: 'note', text: i.note }) : null),
        h('span', { class: 'state' }, h('span', { class: 'led ' + (i.protected ? '' : i.enabled ? 'amber' : '') }), i.protected ? 'Left alone' : i.enabled ? 'On at startup' : 'Already off'),
        h('span', { class: 'mb', text: i.mb ? fmtMB(i.mb) : '' }))))));
}

function pServices() {
  const d = S.data;
  const items = d.services;
  const proton = items.find(i => /proton/i.test(i.name + i.display) && !i.protected);
  return h('div', { class: 'page' },
    proton ? h('div', { class: 'banner' }, icon('warn', 'b-icon'),
      h('div', null, h('h3', { text: 'Proton VPN starts itself through this service' }),
        h('p', { text: 'Its app is already off at startup. Setting the service to Manual stops it running in the background. If you use Proton VPN again, undo this first.' }))) : null,
    h('div', { class: 'panel', style: { padding: 0 } },
      h('div', { class: 'group-head' }, h('h3', { text: 'Automatic services from other apps' }), h('span', { class: 'faint', text: plural(items.length, 'service') })),
      items.length ? h('div', { class: 'list' }, items.map(i => h('div', { class: 'item' },
        i.protected ? lockCell() : itemSwitch(S.sel.v, i.name, 'Set ' + i.display + ' to Manual', false),
        h('div', null, h('div', { class: 'name', text: i.display }), h('div', { class: 'sub', text: i.name }), i.note ? h('div', { class: 'note', text: i.note }) : null),
        h('span', { class: 'state' }, h('span', { class: 'led ' + (i.running ? 'green' : '') }), i.protected ? 'Left alone' : i.running ? 'Running' : 'Stopped'),
        h('span', { class: 'mb', text: i.mb ? fmtMB(i.mb) : '' }))))
        : h('div', { class: 'empty', text: 'No automatic services from other apps.' })));
}

/* ---------- Processes */
function pProcesses() {
  const d = S.data;
  if (!d.procsOk) return h('div', { class: 'page' }, h('div', { class: 'panel empty', text: 'The process list could not be read this time. Press Scan again on the Overview.' + (d.snapErr ? ' (' + d.snapErr + ')' : '') }));
  const max = Math.max(...d.procs.map(p => p.mb), 1);
  const color = k => ({ windows: 'var(--c-win)', web: 'var(--c-web)', app: 'var(--c-app)' }[k] || 'var(--c-app)');
  return h('div', { class: 'page' }, h('div', { class: 'panel' },
    h('h2', { text: 'Memory by program' }),
    h('p', { class: 'lead', text: 'Private memory, the same figure Task Manager shows. Blue are your programs, grey is Windows, teal is web views.' }),
    d.procs.slice(0, 40).map((p, i) => h('div', { class: 'bar-row' },
      h('span', { class: 'label', title: p.name, text: p.name + (p.count > 1 ? ` (${p.count})` : '') }),
      h('div', { class: 'track well' }, h('div', { class: 'fill', style: { width: (p.mb / max * 100).toFixed(1) + '%', background: color(p.kind), animationDelay: Math.min(i * 25, 600) + 'ms' } })),
      h('span', { class: 'val', text: fmtMB(p.mb) })))));
}

/* ---------- Health */
function gauge(key, title, max, unit, color) {
  const R = 96, C = Math.PI * R;
  const arc = s('path', { d: 'M24 120 A96 96 0 0 1 216 120', fill: 'none', stroke: color, 'stroke-width': 14, 'stroke-linecap': 'round', class: 'arcv', 'stroke-dasharray': C, 'stroke-dashoffset': C });
  const needle = s('g', { class: 'needle', style: 'transform: rotate(-90deg)' },
    s('path', { d: 'M117 120 L120 34 L123 120 Z', fill: 'var(--ink)' }), s('circle', { cx: 120, cy: 120, r: 9, fill: 'var(--panel-hi)', stroke: 'var(--ink-3)', 'stroke-width': 2 }));
  const ticks = s('g', null);
  for (let i = 0; i <= 10; i++) {
    const a = Math.PI - i / 10 * Math.PI;
    const r1 = 76, r2 = i % 5 === 0 ? 64 : 70;
    ticks.append(s('line', { x1: 120 + r1 * Math.cos(a), y1: 120 - r1 * Math.sin(a), x2: 120 + r2 * Math.cos(a), y2: 120 - r2 * Math.sin(a), stroke: 'var(--ink-3)', 'stroke-width': i % 5 === 0 ? 2 : 1 }));
  }
  const svg = s('svg', { viewBox: '0 0 240 136' },
    s('path', { d: 'M24 120 A96 96 0 0 1 216 120', fill: 'none', stroke: 'var(--well)', 'stroke-width': 14, 'stroke-linecap': 'round' }), arc, ticks, needle,
    s('text', { x: 24, y: 134, fill: 'var(--ink-3)', 'font-size': 11, 'text-anchor': 'middle', 'font-family': 'Bahnschrift, sans-serif' }, '0'),
    s('text', { x: 216, y: 134, fill: 'var(--ink-3)', 'font-size': 11, 'text-anchor': 'middle', 'font-family': 'Bahnschrift, sans-serif' }, String(max)));
  const val = h('div', { class: 'g-val', text: '...' });
  const cap = h('div', { class: 'g-cap', text: ' ' });
  S.hRefs[key] = { arc, needle, val, cap, C, max, unit };
  return h('div', { class: 'panel gauge' }, h('div', { class: 'g-title', text: title }), svg, val, cap);
}
function setGauge(key, v, text, caption) {
  const g = S.hRefs && S.hRefs[key];
  if (!g) return;
  const known = v !== null && v >= 0;
  const p = known ? Math.max(0, Math.min(1, v / g.max)) : 0;
  g.arc.setAttribute('stroke-dashoffset', String(g.C * (1 - p)));
  g.needle.style.transform = `rotate(${-90 + p * 180}deg)`;
  g.val.textContent = known ? text : 'n/a';
  g.cap.textContent = caption || '';
}

function tile(label, value, sub, pct) {
  return h('div', { class: 'panel stat' }, h('div', { class: 's-label', text: label }), h('div', { class: 's-val', text: value }),
    sub ? h('div', { class: 's-sub', text: sub }) : null,
    pct !== undefined ? h('div', { class: 'minibar well' }, h('span', { style: { width: Math.max(0, Math.min(100, pct)) + '%' } })) : null);
}

function pHealth() {
  S.hRefs = {};
  const page = h('div', { class: 'page' },
    h('div', { class: 'gauges' },
      gauge('cpu', 'CPU LOAD', 100, '%', 'var(--lapis)'),
      gauge('gpu', 'GPU TEMPERATURE', 100, '°C', 'var(--amber)'),
      gauge('ram', 'MEMORY IN USE', 100, '%', 'var(--teal)')),
    h('div', { id: 'h-detail', class: 'page', style: { gap: '18px' } }, h('div', { class: 'panel empty', text: 'Reading sensors...' })));
  startHealth();
  return page;
}

function renderHealthDetail(hv) {
  const box = $('#h-detail');
  if (!box) return;
  const m = hv.mem, g = hv.gpu;
  setGauge('cpu', hv.cpu.load, Math.round(hv.cpu.load) + '%', `${hv.cpu.threads} threads, ${(hv.cpu.mhz / 1000).toFixed(1)} GHz base`);
  setGauge('gpu', g ? g.tempC : null, g ? Math.round(g.tempC) + '°C' : '', g ? `${g.name}, ${Math.round(g.util)}% busy` : hv.gpuNote);
  setGauge('ram', m.usedMb / m.totalMb * 100, gb(m.usedMb) + ' GB', `of ${gb(m.totalMb)} GB, ${gb(m.availMb)} GB available`);
  const tiles = [];
  if (g) {
    tiles.push(tile('Video memory', `${fmtMB(g.memUsed)} of ${fmtMB(g.memTotal)}`, null, g.memUsed / g.memTotal * 100));
    tiles.push(tile('GPU power', g.powerW >= 0 ? `${g.powerW.toFixed(0)} W` : 'n/a', g.powerMax > 0 ? `limit ${g.powerMax.toFixed(0)} W` : null, g.powerMax > 0 ? g.powerW / g.powerMax * 100 : undefined));
    tiles.push(tile('GPU fan', g.fan >= 0 ? `${Math.round(g.fan)}%` : 'n/a', g.clockMhz >= 0 ? `core ${Math.round(g.clockMhz)} MHz` : null, g.fan >= 0 ? g.fan : undefined));
  }
  tiles.push(tile('Committed memory', `${gb(m.commitMb)} of ${gb(m.commitLimitMb)} GB`, 'RAM plus page file promised to programs', m.commitMb / m.commitLimitMb * 100));
  tiles.push(tile('Kernel pools', `${fmtMB(m.nonPagedMb)} non-paged`, `${fmtMB(m.pagedMb)} paged`));
  tiles.push(tile('Running', `${m.processes} processes`, `${m.threads.toLocaleString()} threads, ${m.handles.toLocaleString()} handles`));
  const mods = hv.modules.length ? hv.modules.map(x => h('div', { class: 'plan-row' },
    h('div', null, h('b', { text: `${x.slot || 'Slot'}: ${Math.round(x.sizeMb / 1024)} GB ${x.type}` }), h('div', { class: 'faint', text: [x.maker, x.part].filter(Boolean).join(' ') })),
    h('div', { style: { textAlign: 'right' } }, h('div', { class: 'v', text: x.configured ? x.configured + ' MT/s' : 'n/a' }), h('div', { class: 'faint', text: x.speed ? `module rated ${x.speed} MT/s` : '' }))))
    : [h('p', { class: 'muted', text: 'Memory stick details were not available.' })];
  const temp = c => c < 0 ? 'n/a' : c + '°C';
  const disks = hv.disks.map(x => h('div', { class: 'plan-row' },
    h('div', { class: 'therm' }, h('span', { class: 't-bulb well' }, h('span', { style: { height: (x.tempC > 0 ? Math.min(100, x.tempC / 80 * 100) : 0) + '%', background: x.tempC >= (x.warnC || 70) ? 'var(--redstone)' : x.tempC >= 55 ? 'var(--amber)' : 'var(--emerald)' } })),
      h('div', null, h('b', { text: x.name }), h('div', { class: 'faint', text: `${x.kind}, ${Math.round(x.sizeGb)} GB, health ${x.health}` }))),
    h('span', { class: 'v', text: temp(x.tempC) })));
  const vols = hv.volumes.map(v => h('div', { class: 'bar-row' }, h('span', { class: 'label', text: `${v.letter} ${v.label}` }),
    h('div', { class: 'track well' }, h('div', { class: 'fill', style: { width: ((v.totalGb - v.freeGb) / v.totalGb * 100).toFixed(1) + '%', background: v.freeGb / v.totalGb < .1 ? 'var(--redstone)' : 'var(--lapis)', animation: 'none' } })),
    h('span', { class: 'val', text: `${Math.round(v.freeGb)} GB free` })));
  box.replaceChildren(
    h('div', { class: 'grid3' }, tiles),
    h('div', { class: 'grid2' },
      h('div', { class: 'panel' }, h('h2', { text: 'Memory sticks' }), h('p', { class: 'lead', text: 'Configured speed is what your RAM runs at now, after XMP.' }), mods),
      h('div', { class: 'panel' }, h('h2', { text: 'Drives' }), h('p', { class: 'lead', text: 'Temperature comes straight from the drive. Under 60°C is comfortable for an SSD.' }), disks, vols)),
    h('div', { class: 'panel' }, h('h2', { text: 'Uptime and restarts' }),
      h('p', { class: 'muted', style: { margin: 0 } }, `Running for ${hv.uptime}. `, hv.restartPending ? h('b', { class: 'caution', text: 'Windows is waiting for a restart to finish an update.' }) : 'No restart is waiting.', ' ', hv.cpuTempNote)));
}

async function pollHealth() {
  try {
    const hv = await api('/api/health');
    S.health = hv;
    if (S.page === 'health') renderHealthDetail(hv);
  } catch { /* the next tick tries again */ }
}
function startHealth() {
  stopHealth();
  pollHealth();
  setTimeout(pollHealth, 900);
  S.hTimer = setInterval(() => { if (!document.hidden) pollHealth(); }, 2500);
}
function stopHealth() { if (S.hTimer) clearInterval(S.hTimer); S.hTimer = null; }

/* ---------- Updates */
function pUpdates() {
  const d = S.data, w = d.win;
  const status = { latest: ['green', `You have the newest update I know of (${w.latestKb}, ${w.latestDate}).`],
    behind: ['amber', `A newer update is out: ${w.latestKb} from ${w.latestDate}.`],
    newer: ['green', 'Your build is newer than anything I knew about when this version was made.'],
    unknown: ['', 'This Windows version is not in my list.'] }[w.status] || ['', ''];
  const page = h('div', { class: 'page' });
  if (d.drift.length) page.append(driftBanner(d));
  page.append(h('div', { class: 'grid2' },
    h('div', { class: 'panel' },
      h('h2', { text: `Windows 11 ${w.version}, build ${w.full}` }),
      h('p', { class: 'state', style: { margin: '6px 0 10px', whiteSpace: 'normal' } }, h('span', { class: 'led ' + status[0] }), status[1]),
      h('dl', { class: 'facts' },
        h('dt', { text: 'Last update installed' }), h('dd', { text: w.lastCu || 'Unknown' }),
        h('dt', { text: 'Changed since last check' }), h('dd', { text: w.prev ? `${w.prev} to ${w.full}` : 'No change seen yet' }),
        h('dt', { text: 'Feature previews early' }), h('dd', { text: w.asap ? 'On' : 'Off' })),
      h('p', { class: 'faint', style: { marginTop: '12px' }, text: `The app never goes online. It knows updates up to ${w.knowledge}. Every time it opens, it checks which settings Windows changed back.` }),
      h('div', { class: 'row-gap', style: { marginTop: '6px' } },
        h('button', { class: 'key sm', onclick: () => openSetting('windowsupdate') }, 'Open Windows Update'),
        h('button', { class: 'key sm', onclick: loadHistory }, 'Show update history'))),
    h('div', { class: 'panel' },
      h('h2', { text: 'Settings Windows changed back' }),
      d.drift.length ? [h('p', { class: 'lead', text: 'Fix them all at once. You will see each change first.' }),
        d.drift.map(x => h('div', { class: 'rv-item' }, h('div', { class: 't', text: x.title }), x.changes.slice(0, 3).map(c => h('div', { class: 'e mono', text: `${c.target}: ${c.now} → ${c.after}` })))),
        h('button', { class: 'key primary', style: { marginTop: '12px' }, onclick: fixDrift }, 'Fix what Windows reset')]
        : h('p', { class: 'muted', text: 'Nothing. Every setting this app made is still in place.' }))));
  page.append(auditPanel(d));
  if (S.history) page.append(h('div', { class: 'panel' }, h('h2', { text: 'Update history' }),
    S.history.length ? S.history.map(u => h('div', { class: 'plan-row' }, h('div', null, h('b', { text: u.title }), h('div', { class: 'faint', text: u.date })), h('span', { class: 'state' }, h('span', { class: 'led ' + (u.result === 'Installed' ? 'green' : 'red') }), u.result))) : h('p', { class: 'muted', text: 'No history returned.' })));
  return page;
}

async function loadHistory() {
  toast('Asking Windows Update...');
  try {
    const r = await post('/api/history');
    if (!r.ok) { toast(r.message); return; }
    S.history = r.updates;
    render();
  } catch (e) { toast(String(e.message || e)); }
}

/* ---------- Tools */
const panels = [
  ['control', 'Control Panel'], ['devmgmt', 'Device Manager'], ['services', 'Services'], ['taskschd', 'Task Scheduler'],
  ['eventvwr', 'Event Viewer'], ['perf', 'Performance options'], ['ncpa', 'Network connections'], ['sound', 'Sound'],
  ['power', 'Power options'], ['resmon', 'Resource Monitor'], ['msinfo', 'System Information'], ['cleanmgr', 'Disk Cleanup'],
  ['storage', 'Storage settings'], ['security', 'Windows Security'], ['taskmgr', 'Task Manager'], ['startupapps', 'Startup apps'],
];
const repairs = [
  ['sfc', 'Check system files', 'sfc /scannow. Finds and repairs damaged Windows files.'],
  ['dism', 'Repair the Windows image', 'DISM RestoreHealth. Fixes what sfc cannot. Needs internet.'],
  ['trim', 'Retrim SSDs now', 'Tells your SSDs which blocks are free. Safe at any time.'],
  ['flushdns', 'Clear the DNS cache', 'Fixes sites that will not load after a network change.'],
];

function pTools() {
  const d = S.data, n = d.network;
  if (S.dnsPick === null) S.dnsPick = n.provider;
  if (S.sitesText === null) S.sitesText = n.sites.join('\n');
  const card = (id, name, note) => h('label', { class: 'dns-card' + (S.dnsPick === id ? ' on' : '') },
    h('input', { type: 'radio', name: 'dns', checked: S.dnsPick === id, onchange: () => { S.dnsPick = id; render(); } }),
    h('div', { class: 'n' }, h('span', { class: 'led ' + (S.dnsPick === id ? 'blue' : '') }), name), h('div', { class: 'd', text: note }),
    n.provider === id || (id === 'auto' && n.provider === 'auto') ? h('span', { class: 'now', text: 'NOW' }) : null);
  const ta = h('textarea', { class: 'sites', placeholder: 'One website per line, like example.com', spellcheck: 'false', oninput: e => { S.sitesText = e.target.value; } });
  ta.value = S.sitesText;
  return h('div', { class: 'page' },
    h('div', { class: 'panel' },
      h('h2', { text: 'DNS' }),
      h('p', { class: 'lead', text: `Which servers turn website names into addresses. Applies to ${n.adapters.map(a => a.name).join(' and ') || 'your network card'} only, never to VPN adapters like Windscribe.` }),
      h('div', { class: 'dns-grid' }, card('auto', 'Automatic', 'Whatever your router gives. The Windows default.'), n.providers.map(p => card(p.id, p.name, p.note))),
      h('div', { class: 'row-gap', style: { marginTop: '14px' } },
        h('button', { class: 'key primary', disabled: S.dnsPick === n.provider, onclick: () => review({ tweaks: [], startup: [], services: [], dns: S.dnsPick, title: 'Change DNS', lead: 'Your network card will use these DNS servers.' }) }, 'Apply DNS'),
        h('span', { class: 'faint', text: 'If a site stops loading, switch back to Automatic.' }))),
    h('div', { class: 'grid2' },
      h('div', { class: 'panel' },
        h('h2', { text: 'Block websites' }),
        h('p', { class: 'lead', text: 'Sites listed here cannot be opened on this PC, in any browser or app. Microsoft, Windows Update and Claude addresses are never blocked, because Defender treats that as a threat and Windows needs them.' }),
        ta,
        h('div', { class: 'row-gap', style: { marginTop: '12px' } }, h('button', { class: 'key primary', onclick: saveSites }, 'Save blocked sites'), h('span', { class: 'faint', text: `${n.sites.length} blocked now` }))),
      h('div', { class: 'panel' },
        h('h2', { text: 'Repair tools' }),
        h('p', { class: 'lead', text: 'Each opens in its own window so you can watch it. Windows asks for permission first.' }),
        repairs.map(([id, name, note]) => h('div', { class: 'plan-row' }, h('div', null, h('b', { text: name }), h('div', { class: 'faint', text: note })),
          h('button', { class: 'key sm', onclick: () => runTool(id) }, 'Run'))))),
    h('div', { class: 'panel' }, h('h2', { text: 'Windows panels' }), h('p', { class: 'lead', text: 'Shortcuts to the classic tools.' }),
      h('div', { class: 'tool-grid' }, panels.map(([id, name]) => h('button', { class: 'key', onclick: () => openSetting(id) }, name)))),
    h('div', { class: 'panel' }, h('h2', { text: 'Windows settings worth checking' }),
      d.guided.map(g => h('div', { class: 'plan-row' }, h('div', null, h('b', { text: g.title + (g.status ? `: ${g.status}` : '') }), h('div', { class: 'faint', text: g.why })),
        h('button', { class: 'key sm', onclick: () => openSetting(g.id) }, 'Open')))));
}

async function saveSites() {
  const raw = S.sitesText.split(/[\s,]+/).filter(Boolean);
  const r = await post('/api/sites-clean', { sites: raw });
  const cur = S.data.network.sites;
  if (r.sites.join(' ') === cur.join(' ')) { toast(r.rejected.length ? 'Nothing to change. Skipped: ' + r.rejected.join(', ') : 'Nothing to change'); return; }
  review({ tweaks: [], startup: [], services: [], sites: r.sites, title: 'Update blocked sites',
    lead: r.rejected.length ? `These were skipped because they are not valid or must not be blocked: ${r.rejected.join(', ')}.` : 'The hosts file gets a clearly marked block. The rest of the file is kept as it is.' });
}

async function runTool(id) {
  const r = await post('/api/tool', { id });
  toast(r.ok ? (id === 'flushdns' ? 'DNS cache cleared' : 'Opened in its own window') : r.message);
}
async function openSetting(id) {
  const r = await post('/api/open', { id });
  if (!r.ok) toast(r.message || 'Could not open that');
}

/* ---------- Undo and log */
function pUndo() {
  const page = h('div', { class: 'page' });
  const logBox = h('pre', { class: 'mono well', style: { padding: '14px', maxHeight: '380px', overflow: 'auto', whiteSpace: 'pre-wrap', margin: 0 }, text: 'Loading...' });
  const recent = h('div', null);
  page.append(h('div', { class: 'grid2' },
    h('div', { class: 'panel' },
      h('h2', { text: 'Undo' }),
      h('p', { class: 'lead', text: S.data.journal ? `${plural(S.data.journal, 'change')} recorded. Undo all puts every one back exactly as it was. To undo single tweaks, select them on the Tweaks page and press Undo.` : 'There is nothing to undo.' }),
      h('div', { class: 'row-gap' },
        h('button', { class: 'key danger', disabled: !S.data.journal, onclick: undoAll }, icon('undo'), 'Undo all changes'),
        h('button', { class: 'key', onclick: () => openSetting('logs') }, 'Open log folder')),
      recent),
    h('div', { class: 'panel' }, h('h2', { text: 'Log' }), logBox)));
  api('/api/log').then(r => {
    logBox.textContent = r.lines.join('\n') || 'Empty';
    logBox.scrollTop = logBox.scrollHeight;
    recent.replaceChildren(r.recent.length ? h('div', { style: { marginTop: '14px' } }, h('h4', { class: 'faint', style: { margin: '0 0 6px' }, text: 'Newest records' }),
      r.recent.slice(0, 12).map(l => h('div', { class: 'mono faint', style: { padding: '3px 0' }, text: l }))) : '');
  });
  return page;
}

/* ---------- Review, run and results */
function openDlg(content, opts = {}) {
  const dlg = $('#dlg');
  S.locked = !!opts.locked;
  dlg.replaceChildren(content);
  if (!dlg.open) dlg.showModal();
}
function closeDlg() {
  const dlg = $('#dlg');
  S.locked = false;
  if (!dlg.open) return;
  if (!S.anim) { dlg.close(); return; }
  dlg.classList.add('closing');
  setTimeout(() => { dlg.classList.remove('closing'); dlg.close(); }, 170);
}

function optimize() {
  if (!selCount()) {
    applyPreset(2);
    if (!S.sel.t.size) { toast('Everything in the Standard preset is already applied'); return; }
    render();
  }
  review({ ...selection(), title: 'Review before applying' });
}

function fixDrift() {
  const d = S.data;
  const plan = { tweaks: [], startup: [], services: [], dns: '', sites: null };
  for (const x of d.drift) {
    if (x.kind === 'tweak') plan.tweaks.push(x.id);
    if (x.kind === 'startup') plan.startup.push(x.id);
    if (x.kind === 'service') plan.services.push(x.id);
    if (x.kind === 'dns') plan.dns = x.id;
  }
  review({ ...plan, title: 'Fix what Windows reset', lead: 'These are settings this app made that are no longer in place, most likely after a Windows update. Each is put back the same way as before.', label: 'fix' });
}

function review(plan) {
  const d = S.data;
  const ts = (plan.tweaks || []).map(tweakById).filter(Boolean);
  const st = (plan.startup || []).map(id => d.startup.find(i => i.id === id)).filter(Boolean);
  const sv = (plan.services || []).map(n => d.services.find(i => i.name === n) || { display: n, name: n });
  const restartNeeded = ts.some(t => t.restart);
  const signOut = ts.some(t => t.signOut);
  const risky = ts.filter(t => t.risk === 'high');
  const restore = h('input', { type: 'checkbox', checked: ts.length > 0 || st.length > 0 || sv.length > 0 });
  const enable = h('input', { type: 'checkbox' });
  const groups = [];
  if (ts.length) groups.push(h('div', { class: 'rv-group' }, h('h4', { text: `TWEAKS (${ts.length})` }), ts.map(t => h('div', { class: 'rv-item' },
    h('div', { class: 't' }, t.title, ' ', h('span', { class: 'risk ' + t.risk, text: t.risk === 'low' ? 'Low risk' : t.risk === 'medium' ? 'Some risk' : 'High risk' })),
    h('div', { class: 'e', text: t.effect + (t.changes.length ? ` ${plural(t.changes.length, 'setting')} will change.` : ' Already in place.') }),
    t.caution ? h('div', { class: 'e caution', text: t.caution }) : null))));
  if (st.length) groups.push(h('div', { class: 'rv-group' }, h('h4', { text: 'TURN OFF AT STARTUP' }), st.map(i => h('div', { class: 'rv-item' }, h('div', { class: 't', text: i.name }), h('div', { class: 'e', text: 'It stays installed. You can still open it yourself.' })))));
  if (sv.length) groups.push(h('div', { class: 'rv-group' }, h('h4', { text: 'SET SERVICES TO MANUAL' }), sv.map(i => h('div', { class: 'rv-item' }, h('div', { class: 't', text: i.display }), h('div', { class: 'e', text: 'Starts only when its app asks for it.' })))));
  if (plan.dns) groups.push(h('div', { class: 'rv-group' }, h('h4', { text: 'DNS' }), h('div', { class: 'rv-item' }, h('div', { class: 't', text: plan.dns === 'auto' ? 'Automatic (from your router)' : (d.network.providers.find(p => p.id === plan.dns) || {}).name }), h('div', { class: 'e', text: 'On ' + d.network.adapters.map(a => a.name).join(', ') }))));
  if (plan.sites) groups.push(h('div', { class: 'rv-group' }, h('h4', { text: 'BLOCKED SITES' }), h('div', { class: 'rv-item' }, h('div', { class: 't', text: plan.sites.length ? plural(plan.sites.length, 'site') : 'Remove the block list' }), h('div', { class: 'e mono', text: plan.sites.slice(0, 20).join(', ') + (plan.sites.length > 20 ? '...' : '') }))));
  const notes = [];
  if (restartNeeded) notes.push('Some changes finish after a restart.');
  if (signOut) notes.push('Some finish after you sign out and back in.');
  openDlg(h('div', { class: 'dlg' },
    h('div', { class: 'dlg-head' }, h('h2', { text: plan.title || 'Review' }), h('p', { text: plan.lead || 'Nothing is deleted or uninstalled, and every change is recorded so it can be undone.' })),
    h('div', { class: 'dlg-body' }, groups,
      risky.length ? h('p', { class: 'caution', text: `You picked ${plural(risky.length, 'high risk tweak')}. These lower Windows security. Only keep them if you are sure.` }) : null,
      notes.length ? h('p', { class: 'muted', text: notes.join(' ') }) : null,
      h('label', { class: 'check' }, restore, h('span', null, h('b', { text: 'Make a restore point first' }), h('div', { class: 'faint', text: 'Recommended. Takes about a minute.' }))),
      h('label', { class: 'check', style: { marginLeft: '27px' } }, enable, h('span', { class: 'faint', text: 'If System Protection is off for C:, turn it on so the restore point can be made.' }))),
    h('div', { class: 'dlg-foot' }, h('span', { class: 'note', text: 'Windows will ask for permission once.' }),
      h('button', { class: 'key', onclick: closeDlg }, 'Cancel'),
      h('button', { class: 'key primary', onclick: () => apply({ ...plan, restore: restore.checked, enableProtection: enable.checked }) }, 'Apply changes'))));
}

async function apply(plan) {
  const body = { tweaks: plan.tweaks || [], startup: plan.startup || [], services: plan.services || [], restore: plan.restore, enableProtection: plan.enableProtection, label: plan.label || '' };
  if (plan.dns) body.dns = plan.dns;
  if (plan.sites) body.sites = plan.sites;
  progressDlg('Applying changes');
  let r;
  try { r = await post('/api/apply', body); } catch (e) { r = { ok: false, message: String(e.message || e) }; }
  if (!r.ok) { failDlg(r.message, r.declined); return; }
  watchRun(r.id);
}

async function undoTweaks(ids) {
  const names = ids.map(id => tweakById(id).title);
  openDlg(h('div', { class: 'dlg' },
    h('div', { class: 'dlg-head' }, h('h2', { text: 'Undo ' + plural(ids.length, 'tweak') }), h('p', { text: 'Each setting goes back to exactly what it was before this app changed it.' })),
    h('div', { class: 'dlg-body' }, names.map(n => h('div', { class: 'rv-item' }, h('div', { class: 't', text: n })))),
    h('div', { class: 'dlg-foot' }, h('span', { class: 'note', text: 'Windows will ask for permission once.' }), h('button', { class: 'key', onclick: closeDlg }, 'Cancel'),
      h('button', { class: 'key primary', onclick: async () => {
        progressDlg('Putting settings back');
        const r = await post('/api/undo-tweaks', { tweaks: ids });
        if (!r.ok) { failDlg(r.message, r.declined); return; }
        ids.forEach(id => S.sel.t.delete(id));
        watchRun(r.id);
      } }, 'Undo'))));
}

function undoAll() {
  openDlg(h('div', { class: 'dlg' },
    h('div', { class: 'dlg-head' }, h('h2', { text: 'Undo all changes?' }), h('p', { text: `All ${plural(S.data.journal, 'recorded change')} go back to how they were before this app touched them.` })),
    h('div', { class: 'dlg-foot' }, h('span', { class: 'note', text: 'Windows will ask for permission once.' }), h('button', { class: 'key', onclick: closeDlg }, 'Cancel'),
      h('button', { class: 'key danger', onclick: async () => {
        progressDlg('Putting everything back');
        const r = await post('/api/undo');
        if (!r.ok) { failDlg(r.message, r.declined); return; }
        watchRun(r.id);
      } }, 'Undo all'))));
}

function progressDlg(title) {
  const C = 2 * Math.PI * 62;
  const fg = s('circle', { class: 'rfg', cx: 75, cy: 75, r: 62, fill: 'none', 'stroke-width': 10, 'stroke-dasharray': C, 'stroke-dashoffset': C * .82 });
  const pct = s('text', { x: 75, y: 84, 'text-anchor': 'middle' }, '');
  const ring = s('svg', { class: 'ring', viewBox: '0 0 150 150' }, s('circle', { class: 'rbg', cx: 75, cy: 75, r: 62, fill: 'none', 'stroke-width': 10 }), s('g', { class: 'spin' }, fg), pct);
  const step = h('div', { class: 'step-text', text: 'Waiting for Windows to ask for permission' });
  openDlg(h('div', { class: 'dlg' }, h('div', { class: 'dlg-head' }, h('h2', { text: title })), h('div', { class: 'dlg-body' }, h('div', { class: 'ring-wrap' }, ring), step)), { locked: true });
  S.prog = { fg, pct, step, C, ring };
}

async function watchRun(id) {
  for (;;) {
    await new Promise(r => setTimeout(r, 450));
    let st;
    try { st = await api('/api/run?id=' + encodeURIComponent(id)); } catch { continue; }
    if (S.prog) {
      const p = st.total ? st.step / st.total : 0;
      if (st.total) {
        const sp = S.prog.ring.querySelector('.spin');
        if (sp) sp.classList.remove('spin');
        S.prog.fg.setAttribute('stroke-dashoffset', String(S.prog.C * (1 - p)));
        S.prog.pct.textContent = Math.round(p * 100) + '%';
      }
      S.prog.step.textContent = st.message || '';
    }
    if (st.finished) { resultDlg(st); return; }
  }
}

function resultDlg(st) {
  S.locked = false;
  const undo = st.kind === 'undo';
  const ok = st.state === 'done';
  const mark = s('svg', { class: 'done-mark', viewBox: '0 0 80 80' }, s('circle', { cx: 40, cy: 40, r: 34 }), s('path', { d: 'M25 41 l10 10 l21 -22' }));
  const restoreLine = st.restore === 'created' ? h('p', { class: 'state', style: { color: 'var(--emerald)' } }, h('span', { class: 'led green' }), 'A restore point was made first.')
    : st.restore === 'failed' ? h('p', { class: 'caution', text: 'No restore point was made: ' + (st.restoreNote || 'Windows refused') + '. Undo still works.' }) : null;
  openDlg(h('div', { class: 'dlg' },
    h('div', { class: 'dlg-head', style: { textAlign: 'center' } }, ok ? mark : null, h('h2', { text: ok ? (undo ? 'Put back' : 'Done') : 'Stopped' }), h('p', { text: st.message })),
    h('div', { class: 'dlg-body' },
      h('div', { class: 'stats' },
        h('div', null, h('b', { text: st.changed }), h('span', { text: undo ? 'settings restored' : 'settings changed' })),
        h('div', null, h('b', { text: st.skipped }), h('span', { text: 'already in place' })),
        h('div', null, h('b', { text: st.failed }), h('span', { text: 'could not be changed' }))),
      restoreLine,
      st.errors.length ? h('ul', { class: 'errs' }, st.errors.slice(0, 12).map(e => h('li', { text: e }))) : null,
      st.needsSignOut ? h('p', { class: 'muted', text: 'Some changes finish after you sign out and back in.' }) : null,
      st.needsRestart ? h('p', { class: 'muted', text: 'Some changes finish after a restart.' }) : null),
    h('div', { class: 'dlg-foot' }, h('span', { class: 'note' }),
      st.needsRestart ? h('button', { class: 'key', onclick: () => { closeDlg(); rescan(); } }, 'Restart later') : null,
      st.needsRestart ? h('button', { class: 'key primary', onclick: restartNow }, 'Restart now') : h('button', { class: 'key primary', onclick: () => { closeDlg(); rescan(); } }, 'Close'))));
  if (!undo) clearSel();
}

function failDlg(msg, declined) {
  openDlg(h('div', { class: 'dlg' },
    h('div', { class: 'dlg-head' }, h('h2', { text: declined ? 'Permission declined' : 'Could not start' }), h('p', { text: msg || 'Something went wrong. Nothing was changed.' })),
    h('div', { class: 'dlg-foot' }, h('span', { class: 'note' }), h('button', { class: 'key primary', onclick: closeDlg }, 'Close'))));
}

async function restartNow() {
  await post('/api/restart');
  let n = 20;
  const t = h('h2', { text: `Restarting in ${n} seconds` });
  openDlg(h('div', { class: 'dlg' }, h('div', { class: 'dlg-head' }, t, h('p', { text: 'Save anything you have open. You can cancel this.' })),
    h('div', { class: 'dlg-foot' }, h('span', { class: 'note' }), h('button', { class: 'key', onclick: async () => { clearInterval(iv); await post('/api/restart-cancel'); closeDlg(); toast('Restart cancelled'); rescan(); } }, 'Cancel restart'))), { locked: true });
  const iv = setInterval(() => { n--; t.textContent = `Restarting in ${Math.max(0, n)} seconds`; if (n <= 0) clearInterval(iv); }, 1000);
}

/* ---------- loading */
async function rescan() {
  try {
    const d = await post('/api/scan');
    load(d);
  } catch (e) { toast('Scan failed: ' + (e.message || e)); }
}

function load(d) {
  S.data = d;
  $('#brand-sub').textContent = 'Version ' + d.appVersion;
  // Keep only selections that still make sense.
  for (const id of [...S.sel.t]) if (!tweakById(id)) S.sel.t.delete(id);
  for (const id of [...S.sel.s]) { const i = d.startup.find(x => x.id === id); if (!i || !i.enabled || i.protected) S.sel.s.delete(id); }
  for (const n of [...S.sel.v]) { const i = d.services.find(x => x.name === n); if (!i || i.protected) S.sel.v.delete(n); }
  if (S.firstLoad) {
    S.firstLoad = false;
    // You asked for Proton VPN to stop starting by itself, so it starts ticked.
    for (const i of d.services) if (!i.protected && /proton/i.test(i.name + ' ' + i.display)) S.sel.v.add(i.name);
  }
  render(S.page === 'overview' && !$('#content .page'));
  if (!S.health) api('/api/health').then(hv => { S.health = hv; if (S.page === 'overview') render(); }).catch(() => {});
}

/* ---------- motion, ripples and the cursor */
function setAnim(on) {
  S.anim = on;
  store.set('anim', on);
  document.documentElement.classList.toggle('still', !on);
}
function setTheme(light) {
  document.documentElement.dataset.theme = light ? 'light' : 'dark';
  store.set('light', light);
}

function initFeel() {
  const ring = $('#cursor-ring');
  let x = -100, y = -100, rx = -100, ry = -100, raf = 0;
  const loop = () => {
    rx += (x - rx) * .28; ry += (y - ry) * .28;
    ring.style.transform = `translate3d(${rx}px, ${ry}px, 0)`;
    raf = Math.abs(x - rx) + Math.abs(y - ry) > .3 ? requestAnimationFrame(loop) : 0;
  };
  const hotSel = 'button, a, label, select, summary, .hot, input[type="checkbox"], input[type="radio"]';
  document.addEventListener('pointermove', e => {
    if (!S.anim || e.pointerType !== 'mouse') return;
    x = e.clientX; y = e.clientY;
    ring.classList.add('live');
    ring.classList.toggle('hot', !!e.target.closest(hotSel));
    if (!raf) raf = requestAnimationFrame(loop);
  }, { passive: true });
  document.addEventListener('pointerleave', () => ring.classList.remove('live'));
  document.documentElement.addEventListener('mouseleave', () => ring.classList.remove('live'));
  document.addEventListener('pointerdown', e => {
    if (!S.anim) return;
    ring.classList.add('down');
    const b = h('span', { class: 'burst', style: { left: e.clientX + 'px', top: e.clientY + 'px' } });
    document.body.append(b);
    setTimeout(() => b.remove(), 520);
    const key = e.target.closest('.key, .dns-card, .app-pill');
    if (key) {
      const r = key.getBoundingClientRect();
      const size = Math.max(r.width, r.height) * 2.2;
      const ink = h('span', { class: 'ink', style: { width: size + 'px', height: size + 'px', left: (e.clientX - r.left - size / 2) + 'px', top: (e.clientY - r.top - size / 2) + 'px' } });
      key.append(ink);
      setTimeout(() => ink.remove(), 650);
    }
  });
  document.addEventListener('pointerup', () => ring.classList.remove('down'));
}

/* ---------- start */
function init() {
  const reduce = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  setAnim(!reduce);
  setTheme(false);
  $('#dlg').addEventListener('cancel', e => { if (S.locked) e.preventDefault(); else { e.preventDefault(); closeDlg(); } });
  window.addEventListener('resize', placeGlow);
  initFeel();
  render(true);
  api('/api/state').then(d => (d.empty ? rescan() : load(d))).catch(() => rescan());
  setInterval(() => post('/api/ping').catch(() => {}), 5000);
  post('/api/ping').catch(() => {});
  window.addEventListener('pagehide', () => { try { navigator.sendBeacon('/api/bye'); } catch { /* window is closing */ } });
}
init();
