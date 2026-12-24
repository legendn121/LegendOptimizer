'use strict';

// Legend Optimizer window. Plain DOM, no libraries. Everything that changes the
// PC goes through review() first.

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
function fill(el, ...kids) {
  el.replaceChildren();
  add(el, kids);
  return el;
}
function add(el, kids) {
  for (const k of kids.flat(Infinity)) {
    if (k === null || k === undefined || k === false) continue;
    el.append(k instanceof Node ? k : document.createTextNode(String(k)));
  }
}

const icons = {
  lock: 'M7 11V8a5 5 0 0 1 10 0v3M5 11h14v10H5z',
  search: 'M11 18a7 7 0 1 0 0-14 7 7 0 0 0 0 14zM21 21l-4.3-4.3',
  down: 'M6 9l6 6 6-6',
};
function icon(name, cls) {
  return s(
    'svg',
    {
      viewBox: '0 0 24 24',
      fill: 'none',
      stroke: 'currentColor',
      'stroke-width': 1.8,
      'stroke-linecap': 'round',
      'stroke-linejoin': 'round',
      class: cls || null,
    },
    s('path', { d: icons[name] }),
  );
}

/* ---------- state */
// Choices are saved by the app (the page address changes every launch, and
// browser storage with it). PREFS holds what was loaded at start.
let PREFS = {};
const store = {
  get(k, d) {
    if (k in PREFS) return PREFS[k];
    try {
      const v = localStorage.getItem('lo.' + k);
      return v === null ? d : JSON.parse(v);
    } catch {
      return d;
    }
  },
  set(k, v) {
    PREFS[k] = v;
    try {
      localStorage.setItem('lo.' + k, JSON.stringify(v));
    } catch {
      /* storage can be unavailable */
    }
    fetch('/api/prefs', {
      method: 'POST',
      headers: { 'X-PCOpt': '1', 'Content-Type': 'application/json' },
      body: JSON.stringify({ [k]: v }),
    }).catch(() => {});
  },
};
const S = {
  data: null,
  page: 'overview',
  sel: { t: new Set(), s: new Set(), v: new Set() },
  target: store.get('target', 3.0),
  q: '',
  filter: 'all',
  open: new Set(),
  preset: 0,
  health: null,
  hTimer: null,
  history: null,
  dnsPick: null,
  sitesText: null,
  apps: null,
  appSel: new Set(),
  appTimer: null,
  locked: false,
};

/* ---------- server */
async function api(path, body) {
  const opt =
    body === undefined
      ? {}
      : { method: 'POST', headers: { 'X-PCOpt': '1', 'Content-Type': 'application/json' }, body: JSON.stringify(body) };
  const r = await fetch(path, opt);
  if (!r.ok && r.status !== 400 && r.status !== 409) throw new Error((await r.text()) || r.statusText);
  return r.json();
}
const post = (p, b = {}) => api(p, b);

/* ---------- helpers */
const fmtMB = mb => (Math.abs(mb) >= 1024 ? (mb / 1024).toFixed(1) + ' GB' : Math.round(mb) + ' MB');
const gb = mb => (mb / 1024).toFixed(1);
const plural = (n, one, many) => n + ' ' + (n === 1 ? one : many || one + 's');
const tweaks = () => (S.data ? S.data.tweaks.filter(t => !t.hidden) : []);
const tweakById = id => S.data && S.data.tweaks.find(t => t.id === id);
const stateWord = { on: 'Applied', partial: 'Partly applied', off: '', unavailable: 'Not on this PC' };
const stateClass = { on: 'good', partial: 'caution' };
const riskWord = { low: '', medium: 'Some risk', high: 'High risk' };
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

/* ---------- navigation */
const pages = [
  { id: 'overview', label: 'Overview' },
  { id: 'tweaks', label: 'Tweaks' },
  { id: 'gamemode', label: 'Game mode' },
  { id: 'startup', label: 'Startup', sub: 'Tick the ones that should not start with Windows.' },
  {
    id: 'services',
    label: 'Services',
    sub: 'Background services from other apps. Windows and driver services are always left alone.',
  },
  { id: 'processes', label: 'Processes' },
  { id: 'health', label: 'Health' },
  { id: 'updates', label: 'Updates' },
  { id: 'apps', label: 'Apps' },
  { id: 'tools', label: 'Tools' },
  { id: 'undo', label: 'Undo and log' },
];

function renderNav() {
  const drift = S.data ? S.data.drift.length : 0;
  $('#nav').replaceChildren(
    ...pages.map(p =>
      h(
        'button',
        { class: 'nav-btn', 'aria-current': S.page === p.id ? 'page' : null, onclick: () => go(p.id) },
        p.label,
        p.id === 'updates' && drift ? h('span', { class: 'count', title: 'Settings Windows changed back', text: drift }) : null,
      ),
    ),
  );
}

function go(id) {
  if (S.page === id) return;
  S.page = id;
  if (id === 'apps') loadApps();
  stopHealth();
  stopGameMode();
  if (id === 'gamemode') startGameMode();
  render(true);
  $('#content').scrollTop = 0;
}

/* ---------- top header and action bar */
function renderTop() {
  const p = pages.find(x => x.id === S.page);
  fill(
    $('#top'),
    h('h1', { text: p.label }),
    p.sub ? h('p', { text: p.sub }) : null,
    S.data && S.data.demo ? h('span', { class: 'demo', text: 'Demo data, not your PC' }) : null,
  );
}

function selection() {
  return { tweaks: [...S.sel.t], startup: [...S.sel.s], services: [...S.sel.v] };
}
function selCount() {
  return S.sel.t.size + S.sel.s.size + S.sel.v.size;
}

function renderBar() {
  const bar = $('#bar');
  const d = S.data;
  bar.hidden = !!d && ['gamemode', 'processes', 'health', 'updates', 'tools', 'undo'].includes(S.page) && !selCount();
  if (bar.hidden) return;
  if (!d) {
    fill(bar, h('span', { class: 'summary', text: 'Reading your PC...' }));
    return;
  }
  if (S.page === 'apps') {
    const A = S.apps,
      n = S.appSel.size;
    if (A && A.job && A.job.running) {
      const cur = (A.apps.find(a => a.id === A.job.current) || {}).name || '';
      fill(
        bar,
        h(
          'span',
          { class: 'summary' },
          h('b', {
            text: (() => {
              const k = (A.job.done || []).length + (A.job.same || []).length + Object.keys(A.job.failed || {}).length + 1;
              return A.job.mode === 'update' ? `Updating ${k} of ${A.job.total}` : `Installing ${k} of ${A.job.total}`;
            })(),
          }),
          cur ? [': ', h('span', { class: 'notr', text: cur }), '. ', 'Windows may ask for permission.'] : '',
        ),
      );
      return;
    }
    const nInst = A ? A.apps.filter(a => !a.site && A.installed && A.installed[a.id]).length : 0;
    fill(
      bar,
      h('span', { class: 'summary' }, n ? [h('b', { text: plural(n, 'app') }), ' selected.'] : 'Tick the apps you want.'),
      n
        ? h(
            'button',
            {
              class: 'key ghost',
              onclick: () => {
                S.appSel.clear();
                render();
              },
            },
            'Clear',
          )
        : null,
      h(
        'button',
        {
          class: 'key',
          disabled: !nInst || (A && A.checking),
          title: 'Updates the apps from this list that you already have',
          onclick: updateApps,
        },
        'Update all',
      ),
      h('button', { class: 'key primary', disabled: !n, onclick: installApps }, 'Install'),
    );
    return;
  }
  if (S.page === 'updates' && d.drift.length) {
    fill(
      bar,
      h('span', { class: 'summary' }, h('b', { text: plural(d.drift.length, 'setting') }), ' changed back since you optimized.'),
      h('button', { class: 'key primary', onclick: fixDrift }, 'Fix what Windows reset'),
    );
    return;
  }
  const n = selCount();
  const undoable = [...S.sel.t].filter(id => {
    const t = tweakById(id);
    return t && (t.state === 'on' || t.state === 'partial');
  });
  const parts = [];
  if (S.sel.t.size) parts.push(plural(S.sel.t.size, 'tweak'));
  if (S.sel.s.size) parts.push(plural(S.sel.s.size, 'startup app'));
  if (S.sel.v.size) parts.push(plural(S.sel.v.size, 'service'));
  fill(
    bar,
    h(
      'span',
      { class: 'summary' },
      n
        ? [
            h(
              'b',
              null,
              parts.map((x, i) => [i ? ', ' : '', h('span', { text: x })]),
            ),
            ' selected.',
          ]
        : 'Nothing selected yet. Optimize starts with the Standard preset.',
    ),
    undoable.length
      ? h('button', { class: 'key', onclick: () => undoTweaks(undoable) }, `Undo ${plural(undoable.length, 'selected tweak')}`)
      : null,
    n
      ? h(
          'button',
          {
            class: 'key ghost',
            onclick: () => {
              clearSel();
              render();
            },
          },
          'Clear',
        )
      : null,
    h('button', { class: 'key primary', onclick: optimize }, 'Optimize'),
  );
}
function clearSel() {
  S.sel.t.clear();
  S.sel.s.clear();
  S.sel.v.clear();
  S.preset = 0;
}

/* ---------- Apps */
async function loadApps() {
  let next;
  try {
    next = await api('/api/apps');
  } catch {
    return;
  }
  const key = JSON.stringify(next);
  const changed = key !== S.appsKey;
  S.apps = next;
  S.appsKey = key;
  // only redraw when something changed, so clicks are not eaten mid-redraw
  if (S.page === 'apps' && changed) render();
  clearTimeout(S.appTimer);
  if (S.page === 'apps' && (S.apps.checking || (S.apps.job && S.apps.job.running))) S.appTimer = setTimeout(loadApps, 1500);
}
async function installApps() {
  const ids = [...S.appSel];
  if (!ids.length) return;
  const r = await post('/api/apps/install', { ids });
  if (!r.ok) {
    toast(r.message || 'Could not start.');
    return;
  }
  S.appSel.clear();
  toast(`Installing ${plural(ids.length, 'app')}...`);
  loadApps();
}
async function updateApps() {
  const r = await post('/api/apps/install', { update: true });
  if (!r.ok) {
    toast(r.message || 'Could not start.');
    return;
  }
  toast('Updating your installed apps...');
  loadApps();
}
function pApps() {
  const A = S.apps;
  if (!A) {
    loadApps();
    return h('div', { class: 'page' }, h('div', { class: 'empty' }, 'Loading the app list...'));
  }
  if (!A.winget)
    return h(
      'div',
      { class: 'page' },
      h(
        'div',
        { class: 'panel' },
        h('h2', { text: 'Installer missing' }),
        h('p', {
          class: 'lead',
          text: 'This page uses winget, which comes with Windows 11 as "App Installer". Get App Installer from the Microsoft Store, then come back.',
        }),
      ),
    );
  const job = A.job || {},
    failed = job.failed || {},
    done = new Set(job.done || []),
    same = new Set(job.same || []);
  const upd = job.mode === 'update';
  const groups = [];
  for (const a of A.apps) {
    let g = groups.find(x => x.name === a.group);
    if (!g) groups.push((g = { name: a.group, items: [] }));
    g.items.push(a);
  }
  const tile = a => {
    const text = h('span', null, a.name, h('small', { text: a.note }));
    if (a.site)
      return h(
        'div',
        { class: 'app-tile site' },
        text,
        h('button', { class: 'key sm app-tag', onclick: () => post('/api/open', { id: a.id }) }, 'Open site'),
      );
    const inst = A.installed && A.installed[a.id],
      busy = job.running && job.current === a.id;
    let tag = '',
      cls = '';
    if (busy) tag = upd ? 'Updating' : 'Installing';
    else if (failed[a.id]) {
      tag = failed[a.id];
      cls = ' bad';
    } else if (upd && done.has(a.id)) tag = 'Updated';
    else if (upd && same.has(a.id)) tag = 'Up to date';
    else if (inst || done.has(a.id)) tag = 'Installed';
    return h(
      'label',
      { class: 'app-tile' },
      h('input', {
        type: 'checkbox',
        checked: S.appSel.has(a.id),
        disabled: job.running,
        onchange: e => {
          e.target.checked ? S.appSel.add(a.id) : S.appSel.delete(a.id);
          renderBar();
        },
      }),
      text,
      tag ? h('span', { class: 'app-tag' + cls, text: tag }) : null,
    );
  };
  return h(
    'div',
    { class: 'page' },
    A.checking ? h('p', { class: 'faint', text: 'Checking what is already installed...' }) : null,
    h(
      'div',
      { class: 'grid2' },
      groups.map(g => h('div', { class: 'panel' }, h('h2', { text: g.name }), g.items.map(tile))),
    ),
    h('p', {
      class: 'faint',
      text: 'Apps come from the Windows Package Manager (winget), which downloads each one from its maker. Already installed apps are updated if a newer version exists.',
    }),
  );
}

/* ---------- render */
function render(enter) {
  renderNav();
  renderTop();
  const c = $('#content');
  let page;
  if (!S.data) page = h('div', { class: 'page' }, h('div', { class: 'empty' }, 'Reading your PC. This takes a few seconds.'));
  else
    page = {
      overview: pOverview,
      tweaks: pTweaks,
      gamemode: pGameMode,
      startup: pStartup,
      services: pServices,
      processes: pProcesses,
      health: pHealth,
      updates: pUpdates,
      tools: pTools,
      apps: pApps,
      undo: pUndo,
    }[S.page]();
  const keep = c.scrollTop;
  c.replaceChildren(page);
  if (!enter) c.scrollTop = keep;
  renderBar();
}

/* ---------- Overview */
const catColors = { windows: 'var(--c-win)', system: 'var(--c-sys)', apps: 'var(--c-app)', web: 'var(--c-web)' };

function dimm(d) {
  // a plain stacked bar: what is using memory, plus a line for the target
  const total = d.totalMb;
  const segs = [
    ['windows', d.cats.windows],
    ['system', d.cats.system],
    ['apps', d.cats.apps],
    ['web', d.cats.web],
  ];
  const bar = h(
    'div',
    { class: 'usage', role: 'img', 'aria-label': `${gb(d.usedMb)} of ${gb(total)} GB in use` },
    segs
      .filter(([, mb]) => mb > 0)
      .map(([k, mb]) =>
        h('span', {
          class: 'seg-' + k,
          style: { width: ((mb / total) * 100).toFixed(2) + '%', background: catColors[k] },
          title: fmtMB(mb),
        }),
      ),
  );
  const tp = Math.min(100, ((S.target * 1024) / total) * 100);
  bar.append(
    h('i', { class: 'usage-target', style: { insetInlineStart: tp + '%' } }, h('em', { text: `Target ${S.target} GB` })),
  );
  return bar;
}

function pOverview() {
  const d = S.data;
  const over = d.usedMb / 1024 - S.target;
  const target = h('input', {
    type: 'number',
    min: 1,
    max: 64,
    step: 0.1,
    value: S.target,
    'aria-label': 'Target memory in GB',
    onchange: e => {
      const v = Math.max(1, Math.min(64, Number(e.target.value) || 3));
      S.target = Math.round(v * 10) / 10;
      store.set('target', S.target);
      render();
    },
  });
  const key = (color, name, mb) => h('span', null, h('i', { style: { background: color } }), name, h('b', { text: fmtMB(mb) }));
  return h(
    'div',
    { class: 'page' },
    d.drift.length ? driftBanner(d) : null,
    checkupPanel(d),
    h(
      'div',
      { class: 'panel' },
      h('h2', { text: 'Memory' }),
      h(
        'div',
        { class: 'mem-top' },
        h('span', { class: 'num', text: gb(d.usedMb) }),
        h('span', { class: 'muted' }, h('span', { text: 'GB in use' }), ' ', h('span', { text: `of ${gb(d.totalMb)} GB` })),
        h(
          'label',
          { class: 'target', title: 'Idle means after a restart with only your background apps open.' },
          'Your target',
          target,
          'GB',
        ),
      ),
      dimm(d),
      h(
        'div',
        { class: 'legend' },
        key('var(--c-win)', 'Windows', d.cats.windows),
        key('var(--c-sys)', 'Kernel, drivers and cache', d.cats.system),
        key('var(--c-app)', 'Programs', d.cats.apps),
        key('var(--c-web)', 'Web views', d.cats.web),
        key('var(--well)', 'Free', d.totalMb - d.usedMb),
      ),
      h(
        'div',
        { class: 'line mem-foot' },
        h('span', {
          class: over > 0 ? 'caution' : 'good',
          text: over > 0 ? `${over.toFixed(1)} GB over your target right now` : 'Under your target right now',
        }),
        h('button', { class: 'key primary', style: { marginInlineStart: 'auto' }, onclick: freeDialog }, 'Free up memory'),
        h('button', { class: 'key', onclick: memoryTweaks }, 'Memory tweaks'),
        h('button', { class: 'key', onclick: rescan }, 'Scan again'),
      ),
    ),
    h('div', { class: 'grid2' }, auditPanel(d, 4), factsPanel(d)),
    optimalPanel(d),
  );
}

// Ticks the memory choice on the Tweaks page, ready to look over.
function memoryTweaks() {
  store.set('tweakView', 'simple');
  const goal = GOALS.find(g => g.id === 'memory');
  if (goal) {
    goalTweaks(goal)
      .filter(t => t.state === 'off' || t.state === 'partial')
      .forEach(t => S.sel.t.add(t.id));
    S.open.add('goal:memory');
  }
  go('tweaks');
}

// Closing programs is what really frees memory, so that is what this does.
async function freeDialog() {
  let apps;
  try {
    apps = (await api('/api/open-apps')).apps;
  } catch (e) {
    toast(e.message);
    return;
  }
  const picked = new Set((store.get('freeApps', []) || []).filter(n => apps.some(a => a.name === n)));
  const nice = n => n.replace(/\.exe$/, '');
  const total = h('span', { class: 'note' });
  const go = h('button', { class: 'key primary', onclick: () => run(false, [...picked]) }, 'Close them');
  const update = () => {
    const mb = apps.filter(a => picked.has(a.name)).reduce((x, a) => x + a.mb, 0);
    total.textContent = picked.size ? `About ${fmtMB(mb)}` : '';
    go.disabled = !picked.size;
  };
  const run = async (end, names) => {
    store.set('freeApps', names);
    fill(
      $('#dlg'),
      h(
        'div',
        { class: 'dlg' },
        h('div', { class: 'dlg-head' }, h('h2', { text: 'Free up memory' })),
        h(
          'div',
          { class: 'dlg-body' },
          h('div', { class: 'progress wait' }, h('span')),
          h('p', { class: 'muted', text: 'Waiting for the programs to close...' }),
        ),
      ),
    );
    let r;
    try {
      r = await post('/api/close-apps', { names, end });
    } catch (e) {
      closeDlg();
      toast(e.message);
      return;
    }
    const still = r.still.map(nice).join(', ');
    openDlg(
      h(
        'div',
        { class: 'dlg' },
        h('div', { class: 'dlg-head' }, h('h2', { text: r.freedMb >= 20 ? `${fmtMB(r.freedMb)} freed` : 'Free up memory' })),
        h(
          'div',
          { class: 'dlg-body' },
          r.still.length
            ? [
                h('p', { text: `Still running: ${still}.` }),
                h('p', {
                  class: 'muted',
                  text: 'They may be asking you to save something, or only hiding next to the clock. End stops them without saving.',
                }),
              ]
            : h('p', { text: 'All of them closed.' }),
        ),
        h(
          'div',
          { class: 'dlg-foot' },
          r.still.length && !end ? h('button', { class: 'key danger', onclick: () => run(true, r.still) }, 'End') : null,
          h(
            'button',
            {
              class: 'key primary',
              onclick: () => {
                closeDlg();
                rescan();
              },
            },
            'Done',
          ),
        ),
      ),
    );
  };
  update();
  openDlg(
    h(
      'div',
      { class: 'dlg' },
      h(
        'div',
        { class: 'dlg-head' },
        h('h2', { text: 'Free up memory' }),
        h('p', { text: 'Pick what to close. It works like clicking their X, so a program can still ask you to save.' }),
      ),
      h(
        'div',
        { class: 'dlg-body' },
        apps.length
          ? h(
              'div',
              { class: 'list' },
              apps.map(a =>
                h(
                  'label',
                  { class: 'item' },
                  h('input', {
                    type: 'checkbox',
                    checked: picked.has(a.name),
                    onchange: e => {
                      e.target.checked ? picked.add(a.name) : picked.delete(a.name);
                      update();
                    },
                  }),
                  h('div', { class: 'notr' }, nice(a.name), a.title ? h('div', { class: 'sub', text: a.title }) : null),
                  h('span', { class: 'v', text: a.mb ? fmtMB(a.mb) : '' }),
                ),
              ),
            )
          : h('p', { class: 'muted', text: 'Nothing is open that can be closed.' }),
      ),
      h('div', { class: 'dlg-foot' }, total, h('button', { class: 'key', onclick: closeDlg }, 'Cancel'), go),
    ),
  );
}

function optimalPanel(d) {
  const o = d.optimal || {};
  const grouped = o.svchostNow && o.svchostNow >= d.facts.ramKb;
  const row = (label, ok, value, why) => [
    h('dt', { text: label, title: why }),
    h('dd', { class: ok ? null : 'caution', title: why, text: value }),
  ];
  return h(
    'div',
    { class: 'panel' },
    h('h2', { text: 'Memory settings' }),
    h(
      'dl',
      { class: 'facts' },
      row(
        'Service grouping',
        grouped,
        grouped ? `${o.svchostNow.toLocaleString()} KB, grouped` : 'Not grouped',
        `SvcHostSplitThresholdInKB. Best for you: ${o.svchostBest.toLocaleString()} KB (twice your RAM).`,
      ),
      row('Page file', /system managed/.test(o.pageFile), o.pageFile, 'Let Windows manage it. Never turn it off.'),
      row(
        'Memory compression',
        o.compression,
        o.compression ? 'On, keep it' : 'Off',
        'It saves RAM by packing idle memory. Turning it off freed nothing in tests.',
      ),
      row(
        'Kernel memory',
        o.kernelNpMb <= 1024,
        `${fmtMB(o.kernelNpMb)} non-paged, ${fmtMB(o.kernelPMb)} paged`,
        'Non-paged above about 1 GB points to a leaking driver.',
      ),
    ),
  );
}

function driftBanner(d) {
  const w = d.win;
  const when = w.afterOptimize && w.lastCu ? `The update installed on ${w.lastCu} came after you optimized.` : '';
  return h(
    'div',
    { class: 'banner' },
    h(
      'div',
      null,
      h('h3', { text: `Windows changed ${plural(d.drift.length, 'setting')} back` }),
      h(
        'p',
        null,
        d.drift.slice(0, 3).map((x, i) => [i ? ', ' : '', h('span', { text: x.title })]),
        d.drift.length > 3 ? [' ', 'and more.'] : '.',
        when ? [' ', h('span', { text: when })] : null,
      ),
    ),
    h('button', { class: 'key primary', onclick: fixDrift }, 'Fix what Windows reset'),
  );
}

function auditPanel(d, max) {
  // The overview already lists the ones that cost performance under PC health.
  const list = max ? d.audit.filter(a => a.level !== 'warn') : d.audit;
  const items = max ? list.slice(0, max) : list;
  return h(
    'div',
    { class: 'panel' },
    h('h2', { text: 'Worth a look' }),
    items.length
      ? items.map(a =>
          h(
            'div',
            { class: 'row' },
            h('div', null, a.title, h('small', { text: a.why })),
            a.fix ? h('button', { class: 'key sm', onclick: () => auditFix(a) }, a.label) : null,
          ),
        )
      : h('p', { class: 'muted', text: 'Nothing on this PC is costing performance right now.' }),
    max && list.length > max
      ? h('button', { class: 'key ghost sm', onclick: () => go('updates') }, `See all ${d.audit.length}`)
      : null,
  );
}

function auditFix(a) {
  if (a.fix === 'free-memory') {
    freeDialog();
    return;
  }
  if (a.fix.startsWith('page:')) {
    const [, page, group] = a.fix.split(':');
    if (group) S.q = group;
    go(page);
    return;
  }
  if (a.fix.startsWith('open:')) {
    openSetting(a.fix.slice(5));
    return;
  }
  const t = tweakById(a.fix);
  if (!t) return;
  review({ tweaks: [t.id], startup: [], services: [], title: a.label, lead: a.why });
}

function factsPanel(d) {
  const f = d.facts;
  const rows = [
    ['Windows', f.windows],
    ['Processor', f.cpu],
    ['Memory', `${gb(d.totalMb)} GB`],
    ['Running for', f.uptime],
    ['Drives', f.disks],
    ['Power plan', f.powerPlan || 'Unknown'],
    ['Security', f.vbsRunning ? (f.memoryIntegrity ? 'VBS on, Memory integrity on' : 'VBS on') : 'VBS off'],
    ['First measured', d.baseline ? `${gb(d.baseline.usedMb)} GB on ${I18n.date(d.baseline.at)}` : 'Now'],
  ];
  return h(
    'div',
    { class: 'panel' },
    h('h2', { text: 'This PC' }),
    h(
      'dl',
      { class: 'facts' },
      rows.map(([k, v]) => [h('dt', { text: k }), h('dd', { text: v })]),
    ),
  );
}

/* ---------- Tweaks */
function applyPreset(n) {
  S.preset = n;
  S.sel.t.clear();
  for (const t of tweaks())
    if (t.preset >= 1 && t.preset <= n && t.state !== 'on' && t.state !== 'unavailable') S.sel.t.add(t.id);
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
  const view = store.get('tweakView', 'simple');
  const seg = (list, now, pick) =>
    h(
      'div',
      { class: 'seg' },
      list.map(([k, l, hint]) => h('button', { class: now === k ? 'on' : null, title: hint, onclick: () => pick(k) }, l)),
    );
  const views = seg(
    [
      ['simple', 'Simple'],
      ['all', 'All tweaks'],
    ],
    view,
    k => {
      store.set('tweakView', k);
      render();
    },
  );
  if (view === 'simple') return h('div', { class: 'page' }, h('div', { class: 'tools' }, views), goalsPanel());
  const search = h('input', {
    type: 'text',
    placeholder: 'Search tweaks, like memory or Copilot',
    value: S.q,
    'aria-label': 'Search tweaks',
    oninput: e => {
      S.q = e.target.value;
      const pos = e.target.selectionStart;
      render();
      const el = $('.search input');
      if (el) {
        el.focus();
        el.setSelectionRange(pos, pos);
      }
    },
  });
  const groups = [];
  for (const g of S.data.groups) {
    const list = tweaks().filter(t => t.group === g && matches(t));
    if (!list.length) continue;
    const open = list.filter(t => t.state !== 'on' && t.state !== 'unavailable');
    const all = open.length && open.every(t => S.sel.t.has(t.id));
    groups.push(
      h(
        'section',
        null,
        h(
          'div',
          { class: 'group-head' },
          h('h2', { text: g }),
          open.length
            ? h(
                'button',
                {
                  class: 'key ghost sm',
                  onclick: () => {
                    open.forEach(t => (all ? S.sel.t.delete(t.id) : S.sel.t.add(t.id)));
                    S.preset = 0;
                    render();
                  },
                },
                all ? 'Untick all' : 'Tick all',
              )
            : null,
        ),
        h('div', { class: 'list' }, list.map(tweakRow)),
      ),
    );
  }
  return h(
    'div',
    { class: 'page' },
    h(
      'div',
      { class: 'tools' },
      views,
      seg(
        presets.map(p => [p.n, p.name, p.hint]),
        S.preset,
        n => {
          applyPreset(n);
          render();
        },
      ),
      seg(
        [
          ['all', 'All'],
          ['todo', 'Not applied'],
          ['done', 'Applied'],
        ],
        S.filter,
        k => {
          S.filter = k;
          render();
        },
      ),
      h('label', { class: 'search' }, icon('search'), search),
    ),
    groups.length ? groups : h('p', { class: 'empty', text: 'No tweaks match. Try another word or show All.' }),
  );
}

function moreButton(open, onclick) {
  return h(
    'button',
    { class: 'more', 'aria-label': open ? 'Hide details' : 'Details', 'aria-expanded': String(open), onclick },
    icon('down'),
  );
}

function tweakRow(t) {
  const open = S.open.has(t.id);
  const state = t.pending ? 'Waiting for restart' : stateWord[t.state];
  return h(
    'div',
    { class: 'item' },
    h('input', {
      type: 'checkbox',
      checked: S.sel.t.has(t.id),
      disabled: t.state === 'unavailable',
      'aria-label': t.title,
      onchange: e => {
        e.target.checked ? S.sel.t.add(t.id) : S.sel.t.delete(t.id);
        S.preset = 0;
        renderBar();
      },
    }),
    h('div', null, h('div', { class: 'name', text: t.title }), h('div', { class: 'sub', text: t.effect })),
    h(
      'div',
      { class: 'meta' },
      riskWord[t.risk] ? h('span', { class: t.risk === 'high' ? 'bad' : 'caution', text: riskWord[t.risk] }) : null,
      state ? h('span', { class: stateClass[t.state] || null, text: state }) : null,
      moreButton(open, () => {
        open ? S.open.delete(t.id) : S.open.add(t.id);
        render();
      }),
    ),
    open ? tweakDetail(t) : null,
  );
}

function tweakDetail(t) {
  return h(
    'div',
    { class: 'detail' },
    t.detail ? h('p', { text: t.detail }) : null,
    t.caution ? h('p', { class: 'caution', text: t.caution }) : null,
    t.restart ? h('p', { text: 'Finishes after a restart.' }) : null,
    t.signOut ? h('p', { text: 'Finishes after you sign out and back in.' }) : null,
    h(
      'p',
      { class: 'faint' },
      h('span', { text: `Source: ${t.source}.` }),
      t.saveHi > 0 ? [' ', h('span', { text: `Memory: about ${fmtMB(t.saveLo)} to ${fmtMB(t.saveHi)}.` })] : null,
    ),
    t.changes.length
      ? h(
          'table',
          { class: 'changes' },
          h('thead', null, h('tr', null, h('th', { text: 'Setting' }), h('th', { text: 'Now' }), h('th', { text: 'After' }))),
          h(
            'tbody',
            null,
            t.changes.map(c =>
              h('tr', null, h('td', { class: 'notr', text: c.target }), h('td', { text: c.now }), h('td', { text: c.after })),
            ),
          ),
        )
      : h('p', {
          class: 'faint',
          text:
            t.state === 'unavailable'
              ? 'This PC does not have the parts this tweak changes.'
              : 'Every setting is already in place.',
        }),
  );
}

/* ---------- Startup and services */
function pickBox(set, id, label, disabled) {
  return h('input', {
    type: 'checkbox',
    checked: set.has(id),
    disabled,
    'aria-label': label,
    onchange: e => {
      e.target.checked ? set.add(id) : set.delete(id);
      renderBar();
    },
  });
}
const lockCell = () => h('span', { class: 'lock', title: 'Left alone' }, icon('lock'));

function pStartup() {
  return h(
    'div',
    { class: 'page' },
    h(
      'div',
      { class: 'list' },
      S.data.startup.map(i =>
        h(
          'div',
          { class: 'item' },
          i.protected ? lockCell() : pickBox(S.sel.s, i.id, `Turn off ${i.name}`, !i.enabled),
          h('div', null, h('div', { class: 'name', text: i.name }), h('div', { class: 'sub', text: i.note || i.source })),
          h(
            'div',
            { class: 'meta' },
            i.protected ? h('span', { text: 'Left alone' }) : !i.enabled ? h('span', { text: 'Already off' }) : null,
            h('span', { class: 'mb', text: i.mb ? fmtMB(i.mb) : '' }),
          ),
        ),
      ),
    ),
  );
}

function pServices() {
  const items = S.data.services;
  if (!items.length)
    return h('div', { class: 'page' }, h('p', { class: 'empty', text: 'No automatic services from other apps.' }));
  return h(
    'div',
    { class: 'page' },
    h(
      'div',
      { class: 'list' },
      items.map(i =>
        h(
          'div',
          { class: 'item' },
          i.protected ? lockCell() : pickBox(S.sel.v, i.name, `Set ${i.display} to Manual`, false),
          h(
            'div',
            null,
            h('div', { class: 'name', text: i.display }),
            i.note || i.name !== i.display ? h('div', { class: 'sub', text: i.note || i.name }) : null,
          ),
          h(
            'div',
            { class: 'meta' },
            h('span', { text: i.protected ? 'Left alone' : i.running ? 'Running' : 'Stopped' }),
            h('span', { class: 'mb', text: i.mb ? fmtMB(i.mb) : '' }),
          ),
        ),
      ),
    ),
  );
}

/* ---------- Processes */
function pProcesses() {
  const d = S.data;
  if (!d.procsOk)
    return h(
      'div',
      { class: 'page' },
      h(
        'div',
        { class: 'empty', text: 'The process list could not be read this time. Press Scan again on the Overview.' },
        d.snapErr ? h('span', { class: 'notr', text: ' (' + d.snapErr + ')' }) : null,
      ),
    );
  const max = Math.max(...d.procs.map(p => p.mb), 1);
  const color = k => ({ windows: 'var(--c-win)', web: 'var(--c-web)', app: 'var(--c-app)' })[k] || 'var(--c-app)';
  return h(
    'div',
    { class: 'page' },
    h(
      'div',
      { class: 'panel' },
      d.procs
        .slice(0, 40)
        .map(p =>
          h(
            'div',
            { class: 'bar-row' },
            h('span', { class: 'label', title: p.name, text: p.name + (p.count > 1 ? ` (${p.count})` : '') }),
            h(
              'div',
              { class: 'track' },
              h('span', { style: { width: ((p.mb / max) * 100).toFixed(1) + '%', background: color(p.kind) } }),
            ),
            h('span', { class: 'v', text: fmtMB(p.mb) }),
          ),
        ),
    ),
  );
}

/* ---------- Health */
function meter(label, value, note, pct) {
  return h(
    'div',
    { class: 'meter' },
    h('span', { text: label }),
    h('span', { class: 'v', text: value }),
    pct === undefined
      ? h('span')
      : h(
          'div',
          { class: 'track' },
          h('span', {
            style: {
              width: Math.max(0, Math.min(100, pct)).toFixed(1) + '%',
              background: pct > 90 ? 'var(--warn)' : 'var(--c-app)',
            },
          }),
        ),
    h('small', { text: note || '' }),
  );
}

function pHealth() {
  startHealth();
  return h(
    'div',
    { class: 'page', id: 'h-detail' },
    S.health ? healthDetail(S.health) : h('p', { class: 'empty', text: 'Reading sensors...' }),
  );
}

function healthDetail(hv) {
  const m = hv.mem,
    g = hv.gpu,
    na = 'n/a';
  const rows = [
    meter(
      'CPU load',
      Math.round(hv.cpu.load) + '%',
      `${hv.cpu.threads} threads, ${(hv.cpu.mhz / 1000).toFixed(1)} GHz base`,
      hv.cpu.load,
    ),
    meter(
      'Memory in use',
      gb(m.usedMb) + ' GB',
      `of ${gb(m.totalMb)} GB, ${gb(m.availMb)} GB available`,
      (m.usedMb / m.totalMb) * 100,
    ),
    meter('Committed memory', gb(m.commitMb) + ' GB', `of ${gb(m.commitLimitMb)} GB`, (m.commitMb / m.commitLimitMb) * 100),
    meter('Kernel pools', fmtMB(m.nonPagedMb), `${fmtMB(m.pagedMb)} paged`),
  ];
  if (g)
    rows.push(
      meter('GPU temperature', g.tempC >= 0 ? Math.round(g.tempC) + '°C' : na, `${g.name}, ${Math.round(g.util)}% busy`, g.tempC),
      meter('Video memory', fmtMB(g.memUsed), `of ${gb(g.memTotal)} GB`, (g.memUsed / g.memTotal) * 100),
      meter(
        'GPU power',
        g.powerW >= 0 ? `${g.powerW.toFixed(0)} W` : na,
        g.powerMax > 0 ? `limit ${g.powerMax.toFixed(0)} W` : '',
        g.powerMax > 0 ? (g.powerW / g.powerMax) * 100 : undefined,
      ),
      meter(
        'GPU fan',
        g.fan >= 0 ? `${Math.round(g.fan)}%` : na,
        g.clockMhz >= 0 ? `core ${Math.round(g.clockMhz)} MHz` : '',
        g.fan >= 0 ? g.fan : undefined,
      ),
    );
  else if (hv.gpuNote) rows.push(meter('GPU temperature', na, hv.gpuNote));
  rows.push(
    meter(
      'Running',
      m.processes.toLocaleString(),
      `${m.threads.toLocaleString()} threads, ${m.handles.toLocaleString()} handles`,
    ),
  );
  const sticks = hv.modules.map(x =>
    h(
      'div',
      { class: 'row' },
      h(
        'div',
        null,
        `${x.slot || 'Slot'}: ${Math.round(x.sizeMb / 1024)} GB ${x.type}`,
        h('small', { class: 'notr', text: [x.maker, x.part].filter(Boolean).join(' ') }),
      ),
      h(
        'div',
        { class: 'v' },
        x.configured ? `${x.configured} MT/s` : na,
        x.speed ? h('small', { text: `module rated ${x.speed} MT/s` }) : null,
      ),
    ),
  );
  const disks = hv.disks.map(x =>
    h(
      'div',
      { class: 'row' },
      h('div', null, x.name, h('small', { text: `${x.kind}, ${Math.round(x.sizeGb)} GB, health ${x.health}` })),
      h('span', { class: 'v' + (x.tempC >= (x.warnC || 70) ? ' bad' : ''), text: x.tempC < 0 ? na : x.tempC + '°C' }),
    ),
  );
  const vols = hv.volumes.map(v =>
    h(
      'div',
      { class: 'row' },
      h('span', { text: `${v.letter} ${v.label}` }),
      h('span', { class: 'v' + (v.freeGb / v.totalGb < 0.1 ? ' caution' : ''), text: `${Math.round(v.freeGb)} GB free` }),
    ),
  );
  return [
    h('div', { class: 'panel' }, rows),
    h(
      'div',
      { class: 'grid2' },
      h(
        'div',
        { class: 'panel' },
        h('h2', { text: 'Memory sticks' }),
        sticks.length ? sticks : h('p', { class: 'muted', text: 'Memory stick details were not available.' }),
      ),
      h('div', { class: 'panel' }, h('h2', { text: 'Drives' }), disks, vols),
    ),
    h(
      'p',
      { class: 'muted' },
      `Running for ${hv.uptime}.`,
      ' ',
      hv.restartPending ? h('span', { class: 'caution', text: 'Windows is waiting for a restart to finish an update.' }) : null,
      ' ',
      hv.cpuTempNote ? h('span', { class: 'faint', text: hv.cpuTempNote }) : null,
    ),
  ];
}

async function pollHealth() {
  try {
    const hv = await api('/api/health');
    S.health = hv;
    const box = $('#h-detail');
    if (box) fill(box, healthDetail(hv));
  } catch {
    /* the next tick tries again */
  }
}
function startHealth() {
  stopHealth();
  pollHealth();
  setTimeout(pollHealth, 900);
  S.hTimer = setInterval(() => {
    if (!document.hidden) pollHealth();
  }, 2500);
}
function stopHealth() {
  if (S.hTimer) clearInterval(S.hTimer);
  S.hTimer = null;
}

/* ---------- Updates */
function pUpdates() {
  const d = S.data,
    w = d.win;
  const status =
    {
      latest: `Up to date (${w.latestKb}, ${w.latestDate}).`,
      behind: `A newer update is out: ${w.latestKb} from ${w.latestDate}.`,
      newer: 'Your build is newer than this version of the app.',
      unknown: "This Windows version is not in the app's list.",
    }[w.status] || '';
  const page = h('div', { class: 'page' });
  if (d.drift.length) page.append(driftBanner(d));
  page.append(
    h(
      'div',
      { class: 'grid2' },
      h(
        'div',
        { class: 'panel' },
        h('h2', { text: `Windows 11 ${w.version}, build ${w.full}` }),
        h('p', { class: 'lead' + (w.status === 'behind' ? ' caution' : ''), text: status }),
        h(
          'dl',
          { class: 'facts' },
          h('dt', { text: 'Last update installed' }),
          h('dd', { text: w.lastCu || 'Unknown' }),
          h('dt', { text: 'Changed since last check' }),
          h('dd', { text: w.prev ? `${w.prev} → ${w.full}` : 'No change seen yet' }),
          h('dt', { text: 'Feature previews early' }),
          h('dd', { text: w.asap ? 'On' : 'Off' }),
        ),
        h(
          'div',
          {
            class: 'line',
            style: { marginTop: '14px' },
            title: `This page never goes online. It knows updates up to ${w.knowledge}.`,
          },
          h('button', { class: 'key sm', onclick: () => openSetting('windowsupdate') }, 'Open Windows Update'),
          h('button', { class: 'key sm', onclick: loadHistory }, 'Show update history'),
        ),
      ),
      h(
        'div',
        { class: 'panel' },
        h('h2', { text: 'Settings Windows changed back' }),
        d.drift.length
          ? [
              d.drift.map(x =>
                h(
                  'div',
                  { class: 'rv-item' },
                  h('div', { class: 't', text: x.title }),
                  x.changes
                    .slice(0, 3)
                    .map(c =>
                      h(
                        'div',
                        { class: 'e mono' },
                        h('span', { class: 'notr', text: c.target + ': ' }),
                        h('span', { text: c.now }),
                        ' → ',
                        h('span', { text: c.after }),
                      ),
                    ),
                ),
              ),
              h('button', { class: 'key primary', style: { marginTop: '12px' }, onclick: fixDrift }, 'Fix what Windows reset'),
            ]
          : h('p', { class: 'muted', text: 'Nothing. Every setting this app made is still in place.' }),
      ),
    ),
  );
  page.append(auditPanel(d));
  if (S.history)
    page.append(
      h(
        'div',
        { class: 'panel' },
        h('h2', { text: 'Update history' }),
        S.history.length
          ? S.history.map(u =>
              h(
                'div',
                { class: 'row' },
                h('div', null, u.title, h('small', { text: u.date })),
                h('span', { class: u.result === 'Installed' ? 'muted' : 'bad', text: u.result }),
              ),
            )
          : h('p', { class: 'muted', text: 'No history returned.' }),
      ),
    );
  return page;
}

async function loadHistory() {
  toast('Asking Windows Update...');
  try {
    const r = await post('/api/history');
    if (!r.ok) {
      toast(r.message);
      return;
    }
    S.history = r.updates;
    render();
  } catch (e) {
    toast(String(e.message || e));
  }
}

/* ---------- Tools */
const panels = [
  ['control', 'Control Panel'],
  ['devmgmt', 'Device Manager'],
  ['services', 'Services'],
  ['taskschd', 'Task Scheduler'],
  ['eventvwr', 'Event Viewer'],
  ['perf', 'Performance options'],
  ['ncpa', 'Network connections'],
  ['sound', 'Sound'],
  ['power', 'Power options'],
  ['resmon', 'Resource Monitor'],
  ['msinfo', 'System Information'],
  ['cleanmgr', 'Disk Cleanup'],
  ['storage', 'Storage settings'],
  ['security', 'Windows Security'],
  ['taskmgr', 'Task Manager'],
  ['startupapps', 'Startup apps'],
];
const repairs = [
  ['sfc', 'Check system files', 'sfc /scannow. Finds and repairs damaged Windows files.'],
  ['dism', 'Repair the Windows image', 'DISM RestoreHealth. Fixes what sfc cannot. Needs internet.'],
  ['trim', 'Retrim SSDs now', 'Tells your SSDs which blocks are free. Safe at any time.'],
  ['flushdns', 'Clear the DNS cache', 'Fixes sites that will not load after a network change.'],
];

function pTools() {
  const d = S.data,
    n = d.network;
  if (S.dnsPick === null) S.dnsPick = n.provider;
  if (S.sitesText === null) S.sitesText = n.sites.join('\n');
  const dns = (id, name, note) =>
    h(
      'label',
      { class: 'dns' },
      h('input', {
        type: 'radio',
        name: 'dns',
        checked: S.dnsPick === id,
        onchange: () => {
          S.dnsPick = id;
          render();
        },
      }),
      h('span', null, name, h('small', { text: note })),
      n.provider === id ? h('span', { class: 'app-tag', text: 'In use' }) : null,
    );
  const ta = h('textarea', {
    class: 'sites',
    placeholder: 'One website per line, like example.com',
    'aria-label': 'Block websites',
    spellcheck: 'false',
    oninput: e => {
      S.sitesText = e.target.value;
    },
  });
  ta.value = S.sitesText;
  return h(
    'div',
    { class: 'page' },
    h(
      'div',
      { class: 'grid2' },
      h(
        'div',
        { class: 'panel' },
        h('h2', { text: 'DNS' }),
        dns('auto', 'Automatic', 'Whatever your router gives. The Windows default.'),
        n.providers.map(p => dns(p.id, p.name, p.note)),
        h(
          'div',
          { class: 'line', style: { marginTop: '12px' } },
          h(
            'button',
            {
              class: 'key primary',
              disabled: S.dnsPick === n.provider,
              onclick: () =>
                review({
                  tweaks: [],
                  startup: [],
                  services: [],
                  dns: S.dnsPick,
                  title: 'Change DNS',
                  lead: 'Your network card will use these DNS servers.',
                }),
            },
            'Apply DNS',
          ),
        ),
      ),
      h(
        'div',
        { class: 'panel' },
        h('h2', { text: 'Block websites' }),
        h('p', {
          class: 'lead',
          text: 'Blocked in every browser and app on this PC. Microsoft addresses are skipped, because Windows needs them.',
        }),
        ta,
        h(
          'div',
          { class: 'line' },
          h('button', { class: 'key primary', onclick: saveSites }, 'Save blocked sites'),
          n.sites.length ? h('span', { class: 'faint', text: `${n.sites.length} blocked now` }) : null,
        ),
      ),
    ),
    h(
      'div',
      { class: 'panel' },
      h('h2', { text: 'Repair tools' }),
      repairs.map(([id, name, note]) =>
        h(
          'div',
          { class: 'row' },
          h('div', null, name, h('small', { text: note })),
          h('button', { class: 'key sm', onclick: () => runTool(id) }, 'Run'),
        ),
      ),
    ),
    h(
      'div',
      { class: 'panel' },
      h('h2', { text: 'Windows settings worth checking' }),
      d.guided.map(g =>
        h(
          'div',
          { class: 'row' },
          h(
            'div',
            null,
            h('span', { text: g.title }),
            g.status ? [': ', h('span', { text: g.status })] : null,
            h('small', { text: g.why }),
          ),
          h('button', { class: 'key sm', onclick: () => openSetting(g.id) }, 'Open'),
        ),
      ),
    ),
    h(
      'div',
      { class: 'panel' },
      h('h2', { text: 'Windows panels' }),
      h(
        'div',
        { class: 'panel-links' },
        panels.map(([id, name]) => h('button', { class: 'key ghost', onclick: () => openSetting(id) }, name)),
      ),
    ),
  );
}

async function saveSites() {
  const raw = S.sitesText.split(/[\s,]+/).filter(Boolean);
  const r = await post('/api/sites-clean', { sites: raw });
  const cur = S.data.network.sites;
  if (r.sites.join(' ') === cur.join(' ')) {
    toast(r.rejected.length ? `Nothing to change. Skipped: ${r.rejected.join(', ')}` : 'Nothing to change');
    return;
  }
  review({
    tweaks: [],
    startup: [],
    services: [],
    sites: r.sites,
    title: 'Update blocked sites',
    lead: r.rejected.length
      ? `These were skipped because they are not valid or must not be blocked: ${r.rejected.join(', ')}.`
      : 'The hosts file gets a clearly marked block. The rest of the file is kept as it is.',
  });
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
  const logBox = h('pre', { class: 'mono log', text: 'Loading...' });
  const recent = h('div', null);
  page.append(
    h(
      'div',
      { class: 'panel' },
      h('h2', { text: 'Undo' }),
      h('p', {
        class: 'lead',
        text: S.data.journal
          ? `${plural(S.data.journal, 'change')} recorded. Undo all puts every one back exactly as it was. To undo single tweaks, select them on the Tweaks page and press Undo.`
          : 'There is nothing to undo.',
      }),
      h(
        'div',
        { class: 'line' },
        h('button', { class: 'key danger', disabled: !S.data.journal, onclick: undoAll }, 'Undo all changes'),
        h('button', { class: 'key', onclick: () => openSetting('logs') }, 'Open log folder'),
      ),
      recent,
    ),
    h('div', { class: 'panel' }, h('h2', { text: 'Log' }), logBox),
  );
  api('/api/log').then(r => {
    logBox.textContent = r.lines.join('\n') || 'Empty';
    logBox.scrollTop = logBox.scrollHeight;
    recent.replaceChildren(
      r.recent.length
        ? h(
            'div',
            { style: { marginTop: '14px' } },
            h('h3', { text: 'Newest records' }),
            r.recent.slice(0, 12).map(l => h('div', { class: 'mono faint', style: { padding: '3px 0' }, text: l })),
          )
        : '',
    );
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
  S.locked = false;
  if ($('#dlg').open) $('#dlg').close();
}

function optimize() {
  if (!selCount()) {
    applyPreset(2);
    if (!S.sel.t.size) {
      toast('Everything in the Standard preset is already applied');
      return;
    }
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
  review({
    ...plan,
    title: 'Fix what Windows reset',
    lead: 'These are settings this app made that are no longer in place, most likely after a Windows update. Each is put back the same way as before.',
    label: 'fix',
  });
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
  if (ts.length)
    groups.push(
      h(
        'section',
        null,
        h('h3', { text: 'Tweaks' }),
        ts.map(t =>
          h(
            'div',
            { class: 'rv-item' },
            h('div', { class: 't' }, t.title),
            h(
              'div',
              { class: 'e' },
              h('span', { text: t.effect }),
              ' ',
              h('span', { text: t.changes.length ? `${plural(t.changes.length, 'setting')} will change.` : 'Already in place.' }),
            ),
            t.caution ? h('div', { class: 'e caution', text: t.caution }) : null,
          ),
        ),
      ),
    );
  if (st.length)
    groups.push(
      h(
        'section',
        null,
        h('h3', { text: 'Turn off at startup' }),
        st.map(i =>
          h(
            'div',
            { class: 'rv-item' },
            h('div', { class: 't', text: i.name }),
            h('div', { class: 'e', text: 'It stays installed. You can still open it yourself.' }),
          ),
        ),
      ),
    );
  if (sv.length)
    groups.push(
      h(
        'section',
        null,
        h('h3', { text: 'Set services to manual' }),
        sv.map(i =>
          h(
            'div',
            { class: 'rv-item' },
            h('div', { class: 't', text: i.display }),
            h('div', { class: 'e', text: 'Starts only when its app asks for it.' }),
          ),
        ),
      ),
    );
  if (plan.dns)
    groups.push(
      h(
        'section',
        null,
        h('h3', { text: 'DNS' }),
        h(
          'div',
          { class: 'rv-item' },
          h('div', {
            class: 't',
            text:
              plan.dns === 'auto'
                ? 'Automatic (from your router)'
                : (d.network.providers.find(p => p.id === plan.dns) || {}).name,
          }),
          h('div', { class: 'e', text: `Network adapter: ${d.network.adapters.map(a => a.name).join(', ')}` }),
        ),
      ),
    );
  if (plan.sites)
    groups.push(
      h(
        'section',
        null,
        h('h3', { text: 'Blocked sites' }),
        h(
          'div',
          { class: 'rv-item' },
          h('div', { class: 't', text: plan.sites.length ? plural(plan.sites.length, 'site') : 'Remove the block list' }),
          h('div', { class: 'e mono', text: plan.sites.slice(0, 20).join(', ') + (plan.sites.length > 20 ? '...' : '') }),
        ),
      ),
    );
  const notes = [];
  if (restartNeeded) notes.push('Some changes finish after a restart.');
  if (signOut) notes.push('Some finish after you sign out and back in.');
  openDlg(
    h(
      'div',
      { class: 'dlg' },
      h(
        'div',
        { class: 'dlg-head' },
        h('h2', { text: plan.title || 'Review' }),
        h('p', { text: plan.lead || 'Nothing is deleted or uninstalled, and every change is recorded so it can be undone.' }),
      ),
      h(
        'div',
        { class: 'dlg-body' },
        groups,
        risky.length
          ? h('p', {
              class: 'caution',
              text: `You picked ${plural(risky.length, 'high risk tweak')}. These lower Windows security. Only keep them if you are sure.`,
            })
          : null,
        notes.length ? h('p', { class: 'muted', text: notes.join(' ') }) : null,
        h('label', { class: 'check' }, restore, h('span', null, 'Make a restore point first')),
        h(
          'label',
          { class: 'check', style: { marginInlineStart: '26px' } },
          enable,
          h('span', { class: 'faint', text: 'If System Protection is off for C:, turn it on so the restore point can be made.' }),
        ),
      ),
      h(
        'div',
        { class: 'dlg-foot' },
        h('span', { class: 'note', text: 'Windows will ask for permission once.' }),
        h('button', { class: 'key', onclick: closeDlg }, 'Cancel'),
        h(
          'button',
          { class: 'key primary', onclick: () => apply({ ...plan, restore: restore.checked, enableProtection: enable.checked }) },
          'Apply changes',
        ),
      ),
    ),
  );
}

async function apply(plan) {
  const body = {
    tweaks: plan.tweaks || [],
    startup: plan.startup || [],
    services: plan.services || [],
    restore: plan.restore,
    enableProtection: plan.enableProtection,
    label: plan.label || '',
  };
  if (plan.dns) body.dns = plan.dns;
  if (plan.sites) body.sites = plan.sites;
  progressDlg('Applying changes');
  let r;
  try {
    r = await post('/api/apply', body);
  } catch (e) {
    r = { ok: false, message: String(e.message || e) };
  }
  if (!r.ok) {
    failDlg(r.message, r.declined);
    return;
  }
  watchRun(r.id);
}

async function undoTweaks(ids) {
  const names = ids.map(id => tweakById(id).title);
  openDlg(
    h(
      'div',
      { class: 'dlg' },
      h(
        'div',
        { class: 'dlg-head' },
        h('h2', { text: `Undo ${plural(ids.length, 'tweak')}` }),
        h('p', { text: 'Each setting goes back to exactly what it was before this app changed it.' }),
      ),
      h(
        'div',
        { class: 'dlg-body' },
        names.map(n => h('div', { class: 'rv-item' }, h('div', { class: 't', text: n }))),
      ),
      h(
        'div',
        { class: 'dlg-foot' },
        h('span', { class: 'note', text: 'Windows will ask for permission once.' }),
        h('button', { class: 'key', onclick: closeDlg }, 'Cancel'),
        h(
          'button',
          {
            class: 'key primary',
            onclick: async () => {
              progressDlg('Putting settings back');
              const r = await post('/api/undo-tweaks', { tweaks: ids });
              if (!r.ok) {
                failDlg(r.message, r.declined);
                return;
              }
              ids.forEach(id => S.sel.t.delete(id));
              watchRun(r.id);
            },
          },
          'Undo',
        ),
      ),
    ),
  );
}

function undoAll() {
  openDlg(
    h(
      'div',
      { class: 'dlg' },
      h(
        'div',
        { class: 'dlg-head' },
        h('h2', { text: 'Undo all changes?' }),
        h('p', {
          text: `All ${plural(S.data.journal, 'recorded change')} go back to how they were before this app touched them.`,
        }),
      ),
      h(
        'div',
        { class: 'dlg-foot' },
        h('span', { class: 'note', text: 'Windows will ask for permission once.' }),
        h('button', { class: 'key', onclick: closeDlg }, 'Cancel'),
        h(
          'button',
          {
            class: 'key danger',
            onclick: async () => {
              progressDlg('Putting everything back');
              const r = await post('/api/undo');
              if (!r.ok) {
                failDlg(r.message, r.declined);
                return;
              }
              watchRun(r.id);
            },
          },
          'Undo all',
        ),
      ),
    ),
  );
}

function progressDlg(title) {
  const fill = h('span');
  const bar = h('div', { class: 'progress wait' }, fill);
  const step = h('p', { class: 'muted', text: 'Waiting for Windows to ask for permission' });
  openDlg(
    h(
      'div',
      { class: 'dlg' },
      h('div', { class: 'dlg-head' }, h('h2', { text: title })),
      h('div', { class: 'dlg-body' }, bar, step),
    ),
    { locked: true },
  );
  S.prog = { bar, fill, step };
}

async function watchRun(id) {
  for (;;) {
    await new Promise(r => setTimeout(r, 200));
    let st;
    try {
      st = await api('/api/run?id=' + encodeURIComponent(id));
    } catch {
      continue;
    }
    if (S.prog) {
      if (st.total) {
        S.prog.bar.classList.remove('wait');
        S.prog.fill.style.width = Math.round((st.step / st.total) * 100) + '%';
      }
      S.prog.step.textContent = st.message || '';
    }
    if (st.finished) {
      resultDlg(st);
      return;
    }
  }
}

function resultDlg(st) {
  S.locked = false;
  const undo = st.kind === 'undo';
  const ok = st.state === 'done';
  const count = (n, words) => h('div', { class: 'row cap' }, h('span', { text: words }), h('span', { class: 'v', text: n }));
  const restoreLine =
    st.restore === 'created'
      ? h('p', { class: 'muted', text: 'A restore point was made first.' })
      : st.restore === 'kept'
        ? h('p', {
            class: 'muted',
            text: `The restore point from ${I18n.time(st.restoreNote)} was kept, so there was no need for a new one.`,
          })
        : st.restore === 'failed'
          ? h('p', {
              class: 'caution',
              text: `No restore point was made: ${st.restoreNote || 'Windows refused'}. Undo still works.`,
            })
          : null;
  openDlg(
    h(
      'div',
      { class: 'dlg' },
      h(
        'div',
        { class: 'dlg-head' },
        h('h2', { text: ok ? (undo ? 'Put back' : 'Done') : 'Stopped' }),
        ok ? null : h('p', { text: st.message }),
      ),
      h(
        'div',
        { class: 'dlg-body' },
        count(st.changed, undo ? 'settings restored' : 'settings changed'),
        st.skipped ? count(st.skipped, 'already in place') : null,
        st.failed ? count(st.failed, 'could not be changed') : null,
        restoreLine,
        st.errors.length
          ? h(
              'ul',
              { class: 'errs' },
              st.errors.slice(0, 12).map(e => h('li', { text: e })),
            )
          : null,
        st.needsSignOut ? h('p', { class: 'muted', text: 'Some changes finish after you sign out and back in.' }) : null,
        st.needsRestart ? h('p', { class: 'muted', text: 'Some changes finish after a restart.' }) : null,
      ),
      h(
        'div',
        { class: 'dlg-foot' },
        h('span', { class: 'note' }),
        st.needsRestart
          ? h(
              'button',
              {
                class: 'key',
                onclick: () => {
                  closeDlg();
                  rescan();
                },
              },
              'Restart later',
            )
          : null,
        st.needsRestart
          ? h('button', { class: 'key primary', onclick: restartNow }, 'Restart now')
          : h(
              'button',
              {
                class: 'key primary',
                onclick: () => {
                  closeDlg();
                  rescan();
                },
              },
              'Close',
            ),
      ),
    ),
  );
  if (!undo) clearSel();
}

function failDlg(msg, declined) {
  openDlg(
    h(
      'div',
      { class: 'dlg' },
      h(
        'div',
        { class: 'dlg-head' },
        h('h2', { text: declined ? 'Permission declined' : 'Could not start' }),
        h('p', { text: msg || 'Something went wrong. Nothing was changed.' }),
      ),
      h('div', { class: 'dlg-foot' }, h('button', { class: 'key primary', onclick: closeDlg }, 'Close')),
    ),
  );
}

async function restartNow() {
  await post('/api/restart');
  let n = 20;
  const t = h('h2', { text: `Restarting in ${n} seconds` });
  openDlg(
    h(
      'div',
      { class: 'dlg' },
      h('div', { class: 'dlg-head' }, t, h('p', { text: 'Save anything you have open. You can cancel this.' })),
      h(
        'div',
        { class: 'dlg-foot' },
        h(
          'button',
          {
            class: 'key',
            onclick: async () => {
              clearInterval(iv);
              await post('/api/restart-cancel');
              closeDlg();
              toast('Restart cancelled');
              rescan();
            },
          },
          'Cancel restart',
        ),
      ),
    ),
    { locked: true },
  );
  const iv = setInterval(() => {
    n--;
    t.textContent = `Restarting in ${Math.max(0, n)} seconds`;
    if (n <= 0) clearInterval(iv);
  }, 1000);
}

/* ---------- loading */
async function rescan() {
  try {
    const d = await post('/api/scan');
    load(d);
  } catch (e) {
    toast(`Scan failed: ${e.message || e}`);
  }
}

function load(d) {
  S.data = d;
  // Keep only selections that still make sense.
  for (const id of [...S.sel.t]) if (!tweakById(id)) S.sel.t.delete(id);
  for (const id of [...S.sel.s]) {
    const i = d.startup.find(x => x.id === id);
    if (!i || !i.enabled || i.protected) S.sel.s.delete(id);
  }
  for (const n of [...S.sel.v]) {
    const i = d.services.find(x => x.name === n);
    if (!i || i.protected) S.sel.v.delete(n);
  }
  render(S.page === 'overview' && !$('#content .page'));
  if (!S.health)
    api('/api/health')
      .then(hv => {
        S.health = hv;
        if (S.page === 'overview') render();
      })
      .catch(() => {});
}

/* ---------- PC health */
function checkupPanel(d) {
  const c = d.checkup;
  if (!c) return null;
  let trend = '';
  if (c.prev) {
    const when = I18n.date(c.prev.at);
    trend = c.delta > 0 ? `Up ${c.delta} since ${when}` : c.delta < 0 ? `Down ${-c.delta} since ${when}` : `Same as ${when}`;
  }
  const hist = c.history || [];
  const spark =
    hist.length > 2
      ? s(
          'svg',
          { viewBox: '0 0 96 24', class: 'spark', 'aria-hidden': 'true' },
          s('polyline', {
            points: hist
              .map((v, i) => `${((i / (hist.length - 1)) * 94 + 1).toFixed(1)},${(22 - (v / 100) * 20).toFixed(1)}`)
              .join(' '),
          }),
        )
      : null;
  return h(
    'div',
    { class: 'panel' },
    h(
      'div',
      { class: 'cu-top' },
      h('h2', { text: `PC health: ${c.grade}` }),
      trend ? h('span', { class: 'faint', text: trend }) : null,
      spark,
      h('span', { class: 'score', text: c.score }),
      h('span', { text: 'out of 100' }),
    ),
    (c.reasons || [])
      .slice(0, 7)
      .map(r =>
        h(
          'div',
          { class: 'row' },
          h('div', { class: r.good ? 'muted' : null }, h('span', { text: r.text }), r.why ? h('small', { text: r.why }) : null),
          r.fix ? h('button', { class: 'key sm', onclick: () => auditFix(r) }, r.label) : null,
        ),
      ),
    c.change && c.change.length
      ? h(
          'p',
          { class: 'cu-more' },
          'Since last time:',
          ' ',
          c.change.map((x, i) => [i ? ', ' : '', h('span', { text: x })]),
          '.',
        )
      : null,
    c.savedMb
      ? h('p', {
          class: 'cu-more',
          text: `${fmtMB(c.savedMb)} less memory in use than your first scan on ${I18n.date(c.savedAt)}.`,
        })
      : null,
  );
}

const GOALS = [
  {
    id: 'games',
    name: 'Smoother games',
    hint: 'Less lag and fewer hiccups while you play',
    groups: ['Gaming and streaming', 'Network'],
  },
  {
    id: 'privacy',
    name: 'More privacy',
    hint: 'Less data sent to Microsoft, fewer AI features',
    groups: ['Privacy and telemetry', 'Windows AI'],
  },
  {
    id: 'clean',
    name: 'No ads or clutter',
    hint: 'No suggestions, pop-ups or ads in Windows',
    groups: ['Ads and suggestions', 'File Explorer and taskbar'],
  },
  {
    id: 'memory',
    name: 'Lighter on memory',
    hint: 'Fewer apps and services running in the background',
    groups: ['Background and memory', 'Services', 'Scheduled tasks'],
  },
];
// Only the recommended tweaks (Minimal and Standard presets) are in the simple view.
const goalTweaks = g => tweaks().filter(t => g.groups.includes(t.group) && t.preset >= 1 && t.preset <= 2);
function goalsPanel() {
  const row = g => {
    const all = goalTweaks(g),
      todo = all.filter(t => t.state !== 'on' && t.state !== 'unavailable');
    const picked = todo.length > 0 && todo.every(t => S.sel.t.has(t.id));
    const open = S.open.has('goal:' + g.id);
    return h(
      'div',
      { class: 'item' },
      h('input', {
        type: 'checkbox',
        checked: picked,
        disabled: !todo.length,
        'aria-label': g.name,
        onchange: () => {
          todo.forEach(t => (picked ? S.sel.t.delete(t.id) : S.sel.t.add(t.id)));
          S.preset = 0;
          render();
        },
      }),
      h('div', null, h('div', { class: 'name', text: g.name }), h('div', { class: 'sub', text: g.hint })),
      h(
        'div',
        { class: 'meta' },
        todo.length ? h('span', { text: plural(todo.length, 'change') }) : h('span', { class: 'good', text: 'All done' }),
        moreButton(open, () => {
          open ? S.open.delete('goal:' + g.id) : S.open.add('goal:' + g.id);
          render();
        }),
      ),
      open
        ? h(
            'div',
            { class: 'detail' },
            h(
              'ul',
              null,
              all.map(t =>
                h(
                  'li',
                  { class: t.state === 'on' ? 'faint' : null },
                  t.title,
                  t.state === 'on' ? h('span', { text: ' (already on)' }) : null,
                ),
              ),
            ),
          )
        : null,
    );
  };
  return h('div', { class: 'list' }, GOALS.map(row));
}

// ---- Game mode page
let GM = null;
async function loadGameMode() {
  try {
    GM = await api('/api/gamemode');
  } catch {
    GM = null;
  }
  if (S.page === 'gamemode') render();
}
function startGameMode() {
  loadGameMode();
  stopGameMode();
  S.gmTimer = setInterval(async () => {
    const before = JSON.stringify(GM && GM.status);
    await loadGameMode();
    if (JSON.stringify(GM && GM.status) === before) return;
  }, 3000);
}
function stopGameMode() {
  if (S.gmTimer) clearInterval(S.gmTimer);
  S.gmTimer = null;
}
async function saveGameMode(change) {
  const c = Object.assign({}, GM.status.config, change);
  GM = await post('/api/gamemode', c);
  render();
}
function swi(checked, onchange, label) {
  return h('input', { type: 'checkbox', checked, 'aria-label': label, onchange: e => onchange(e.target.checked) });
}
function optRow(title, sub, checked, onchange) {
  return h(
    'label',
    { class: 'opt-row' },
    swi(checked, onchange, title),
    h('div', null, title, sub ? h('small', { text: sub }) : null),
  );
}
function exeList(list, onremove) {
  return h(
    'div',
    { class: 'exe-list' },
    list.map(n =>
      h(
        'div',
        null,
        h('span', { class: 'notr', text: n.replace(/\.exe$/, '') }),
        h('button', { class: 'key ghost sm', onclick: () => onremove(n) }, 'Remove'),
      ),
    ),
  );
}
function addPicker(running, skip, label, onadd) {
  const sel = h(
    'select',
    { 'aria-label': label },
    h('option', { value: '', text: label }),
    running
      .filter(r => !skip.includes(r.name))
      .map(r => h('option', { value: r.name, class: 'notr', text: `${r.name.replace(/\.exe$/, '')}  (${r.title})` })),
  );
  const typed = h('input', { type: 'text', placeholder: 'or type a program, like opera.exe', 'aria-label': 'Program name' });
  return h(
    'div',
    { class: 'add-row' },
    sel,
    typed,
    h(
      'button',
      {
        class: 'key',
        onclick: () => {
          const v = (sel.value || typed.value).trim();
          if (!v) {
            toast('Pick a program or type its name first');
            return;
          }
          onadd(v);
        },
      },
      'Add',
    ),
  );
}
function pGameMode() {
  const page = h('div', { class: 'page' });
  if (!GM) {
    page.append(h('div', { class: 'empty', text: 'Loading game mode...' }));
    return page;
  }
  const st = GM.status,
    c = st.config;
  const playing = !!st.playing;
  const since = playing ? I18n.time(st.since) : '';
  const sentences = (...l) => l.filter(Boolean).map((x, i) => [i ? ' ' : '', h('span', { text: x })]);
  page.append(
    h(
      'div',
      { class: 'panel game' },
      swi(c.on, v => saveGameMode({ on: v }), 'Game mode'),
      h(
        'div',
        null,
        h('h2', { text: !c.on ? 'Game mode is off' : playing ? `Playing ${st.playing}` : 'Waiting for a game' }),
        h(
          'p',
          { class: 'muted' },
          !c.on
            ? 'Turn it on and it starts by itself when a game opens.'
            : playing
              ? sentences(
                  `Playing since ${since}.`,
                  st.closed && st.closed.length ? `Closed ${st.closed.map(x => x.name.replace(/\.exe$/, '')).join(', ')}.` : '',
                  st.freedMb >= 100 ? `${fmtMB(st.freedMb)} of memory back.` : '',
                  st.power ? `Power plan: ${st.power}.` : '',
                )
              : sentences(
                  'It starts when a game opens, and puts everything back when the game closes.',
                  st.last ? `Last time: ${st.last}.` : '',
                ),
        ),
      ),
    ),
  );
  const running = GM.running || [];
  page.append(
    h(
      'div',
      { class: 'grid2' },
      h(
        'div',
        { class: 'panel' },
        h('h2', { text: 'Close while I play' }),
        h('p', { class: 'lead', text: 'They are asked to close, like clicking their X, so unsaved work is safe.' }),
        exeList(c.close || [], n => saveGameMode({ close: (c.close || []).filter(x => x !== n) })),
        addPicker(running, c.close || [], 'Pick a program that is open now', v =>
          saveGameMode({ close: [...(c.close || []), v] }),
        ),
      ),
      h(
        'div',
        { class: 'panel' },
        h('h2', { text: 'Games' }),
        h('p', {
          class: 'lead',
          text: `${(GM.known || []).length} games are found by name, like Minecraft, Fortnite, Valorant and Rocket League. Add any other game here.`,
        }),
        exeList(c.games || [], n => saveGameMode({ games: (c.games || []).filter(x => x !== n) })),
        addPicker(running, c.games || [], 'Pick a game that is open now', v => saveGameMode({ games: [...(c.games || []), v] })),
        optRow('Also any full-screen program', 'Browsers and video players never count.', c.fullscreen, v =>
          saveGameMode({ fullscreen: v }),
        ),
      ),
    ),
  );
  page.append(
    h(
      'div',
      { class: 'panel' },
      h('h2', { text: 'While I play' }),
      optRow(
        'Fast power plan',
        'Switches to Ultimate or High performance if your PC has it, then back to your plan.',
        c.power,
        v => saveGameMode({ power: v }),
      ),
      optRow('Open the closed programs again after', '', c.reopen, v => saveGameMode({ reopen: v })),
      optRow('Notifications', 'When game mode starts and stops.', c.notify, v => saveGameMode({ notify: v })),
      h('p', {
        class: 'faint',
        style: { marginTop: '10px' },
        text: 'Game mode needs Legend Optimizer running, so keep it in the tray (Settings, at the bottom left).',
      }),
    ),
  );
  return page;
}

// ---- Settings dialog: look, language, and running in the background
async function settingsDialog() {
  let bg = { tray: true, autostart: false };
  try {
    bg = await api('/api/background');
  } catch {
    /* shown as defaults */
  }
  const setBg = async change => {
    const r = await post('/api/background', change);
    if (r && r.ok === false) toast(r.message || 'That did not work');
  };
  const lang = h(
    'select',
    {
      class: 'notr',
      'aria-label': 'Language',
      onchange: e => {
        store.set('lang', e.target.value);
        I18n.set(e.target.value);
      },
    },
    I18n.LANGS.map(([c, n]) => h('option', { value: c, selected: I18n.get() === c, text: n })),
  );
  openDlg(
    h(
      'div',
      { class: 'dlg' },
      h('div', { class: 'dlg-head' }, h('h2', { text: 'Settings' })),
      h(
        'div',
        { class: 'dlg-body' },
        Themes.picker(),
        h('div', { class: 'th-pick' }, h('div', { class: 'th-label', text: 'Language' }), lang),
        h('h3', { text: 'In the background' }),
        optRow('Keep running in the tray when I close the window', 'Needed for game mode.', bg.tray, v => setBg({ tray: v })),
        optRow('Start with Windows, in the tray', '', bg.autostart, v => setBg({ autostart: v })),
        optRow('Health check when it starts', 'A notification with your PC health score.', store.get('healthNotify', true), v =>
          store.set('healthNotify', v),
        ),
      ),
      h('div', { class: 'dlg-foot' }, h('button', { class: 'key primary', onclick: closeDlg }, 'Done')),
    ),
  );
}

/* ---------- start */

function aboutDialog() {
  const link = (id, t) => h('button', { class: 'key ghost sm', onclick: () => post('/api/open', { id }).catch(() => {}) }, t);
  openDlg(
    h(
      'div',
      { class: 'dlg' },
      h(
        'div',
        { class: 'dlg-head' },
        h('h2', { class: 'notr', text: 'Legend Optimizer' }),
        h('p', { text: `Version ${S.data ? S.data.appVersion : ''}. Made by Legend.` }),
      ),
      h(
        'div',
        { class: 'dlg-body' },
        h('p', { text: 'Free and open source under the MIT License.' }),
        h('p', {
          text: 'Everything it finds and changes stays on this PC. It only goes online when you install or update apps.',
        }),
        h('p', { text: 'Every change can be undone, but it does change Windows settings, so it comes with no warranty.' }),
        h('p', { class: 'notr', text: 'LegendN121121@gmail.com' }),
        h(
          'div',
          { class: 'about-links' },
          link('site:privacy', 'Privacy policy'),
          link('site:terms', 'Terms of use'),
          link('site:repo', 'Source code'),
          link('site:releases', 'Updates'),
        ),
      ),
      h('div', { class: 'dlg-foot' }, h('button', { class: 'key primary', onclick: closeDlg }, 'Close')),
    ),
  );
}

async function init() {
  try {
    PREFS = await api('/api/prefs');
  } catch {
    PREFS = {};
  }
  S.target = store.get('target', S.target);
  Themes.init(
    () => PREFS.theme,
    t => store.set('theme', t),
  );
  let lang = PREFS.lang;
  if (!lang) {
    const nav = (navigator.language || 'en').slice(0, 2).toLowerCase();
    lang = I18n.LANGS.some(x => x[0] === nav) ? nav : 'en';
    store.set('lang', lang);
  }
  if (lang !== 'en') I18n.set(lang);
  $('.rail-foot').append(
    h('button', { class: 'nav-btn', onclick: settingsDialog }, 'Settings'),
    h('button', { class: 'nav-btn', onclick: aboutDialog }, 'About'),
  );
  $('#dlg').addEventListener('cancel', e => {
    if (S.locked) e.preventDefault();
    else {
      e.preventDefault();
      closeDlg();
    }
  });
  render(true);
  api('/api/state')
    .then(d => (d.empty ? rescan() : load(d)))
    .catch(() => rescan());
  setInterval(() => post('/api/ping').catch(() => {}), 5000);
  post('/api/ping').catch(() => {});
  window.addEventListener('pagehide', () => {
    try {
      navigator.sendBeacon('/api/bye');
    } catch {
      /* window is closing */
    }
  });
}
init();
