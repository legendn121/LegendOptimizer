'use strict';
const $ = s => document.querySelector(s);
const STEPS = ["Closing the app if it's open", 'Copying files', 'Adding shortcuts', 'Adding it to Apps in Windows Settings'];
let info = null,
  step = 'welcome',
  timer = 0;

const post = (p, b) =>
  fetch(p, {
    method: 'POST',
    headers: { 'X-Setup': '1', 'Content-Type': 'application/json' },
    body: JSON.stringify(b || {}),
  }).then(r => r.json());

function show(id) {
  step = id;
  for (const s of document.querySelectorAll('.step')) s.hidden = s.id !== 's-' + id;
  const back = $('#back'),
    next = $('#next');
  back.hidden = id !== 'options';
  next.disabled = false;
  next.hidden = false;
  if (id === 'welcome') next.textContent = 'Next';
  if (id === 'options') next.textContent = info.upgrade ? 'Update' : 'Install';
  if (id === 'progress') {
    next.hidden = true;
  }
  if (id === 'done') next.textContent = 'Finish';
}

function options() {
  const profiles = (document.querySelector('input[name="profiles"]:checked') || {}).value || 'ready';
  return {
    dir: $('#dir').value.trim(),
    desktop: $('#desktop').checked,
    startMenu: $('#startMenu').checked,
    startup: $('#startup').checked,
    profiles,
    launchers: profiles === 'ready' && $('#launchers').checked,
    lang: I18n.get(),
  };
}

function syncProfiles() {
  const empty = (document.querySelector('input[name="profiles"]:checked') || {}).value === 'empty';
  $('#emptyWarn').hidden = !empty;
  $('#launchersRow').hidden = empty;
}

function drawSteps(current, failed) {
  const c = current || '';
  const idx =
    c === 'Done' ? STEPS.length : /^Clos/.test(c) || c === 'Starting' ? 0 : /^Copy/.test(c) ? 1 : /shortcut/.test(c) ? 2 : 3;
  $('#steps').replaceChildren(
    ...STEPS.map((s, i) => {
      const li = document.createElement('li');
      li.className = i < idx ? 'ok' : i === idx && !failed ? 'now' : '';
      li.append(document.createElement('i'), s);
      return li;
    }),
  );
}

async function startInstall() {
  const o = options();
  $('#err').hidden = true;
  show('progress');
  drawSteps(STEPS[0]);
  const r = await post('/api/install', o);
  if (!r.ok) {
    fail(r.message || 'Setup could not start.');
    return;
  }
  clearInterval(timer);
  timer = setInterval(async () => {
    const p = await fetch('/api/progress').then(x => x.json());
    drawSteps(p.step, !!p.error);
    if (p.error) {
      clearInterval(timer);
      fail(p.error);
    } else if (p.done) {
      clearInterval(timer);
      setTimeout(() => {
        const n = info.name;
        $('#doneText').textContent = info.upgrade
          ? o.desktop
            ? `${n} is updated. You can find it in the Start menu and on your desktop.`
            : `${n} is updated. You can find it in the Start menu.`
          : o.desktop
            ? `${n} is installed. You can find it in the Start menu and on your desktop.`
            : `${n} is installed. You can find it in the Start menu.`;
        show('done');
      }, 400);
    }
  }, 400);
}

function fail(msg) {
  const e = $('#err');
  e.textContent = `Setup did not finish: ${msg}`;
  e.hidden = false;
  const next = $('#next');
  next.hidden = false;
  next.textContent = 'Try again';
  $('#back').hidden = false;
  step = 'failed';
}

$('#next').onclick = async () => {
  if (step === 'welcome') show('options');
  else if (step === 'options' || step === 'failed') startInstall();
  else if (step === 'done') {
    $('#next').disabled = true;
    await post('/api/finish', { launch: $('#launch').checked, dir: options().dir });
    document.body.innerHTML = '<p style="padding:40px;color:#c4c4c4">You can close this window.</p>';
  }
};
$('#back').onclick = () => show('options');
for (const r of document.querySelectorAll('input[name="profiles"]')) r.onchange = syncProfiles;

// The language starts as the app's own (on an update) or the PC's, and the
// installed app opens in the one picked here.
function setupLang(saved) {
  const nav = (navigator.language || 'en').slice(0, 2).toLowerCase();
  const pick = saved || (I18n.LANGS.some(x => x[0] === nav) ? nav : 'en');
  const sel = $('#lang');
  sel.replaceChildren(
    ...I18n.LANGS.map(([c, n]) => {
      const o = document.createElement('option');
      o.value = c;
      o.textContent = n;
      o.selected = c === pick;
      return o;
    }),
  );
  sel.onchange = () => I18n.set(sel.value);
  if (pick !== 'en') I18n.set(pick);
}

fetch('/api/info')
  .then(r => r.json())
  .then(i => {
    info = i;
    setupLang(i.lang);
    document.title = `${i.name} Setup`;
    $('#title').textContent = i.upgrade ? `Update ${i.name}` : `Install ${i.name}`;
    $('#sub').textContent = `Version ${i.version}`;
    $('#ver').textContent = `${i.name} ${i.version}`;
    $('#blurb').textContent = i.blurb;
    $('#dir').value = i.dir;
    $('#launchText').textContent = `Open ${i.name} now`;
    $('#closeNote').textContent = `If ${i.name} is open, setup closes it first.`;
    $('#profilesBox').hidden = !i.presence || i.hasProfiles;
    $('#keptNote').hidden = !(i.presence && i.hasProfiles);
    $('#startupRow').hidden = !i.presence;
    if (i.presence) $('#shortHead').textContent = 'Shortcuts and start-up';
    syncProfiles();
    show('welcome');
  });
