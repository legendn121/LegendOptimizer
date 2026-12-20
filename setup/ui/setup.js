'use strict';
const $ = s => document.querySelector(s);
const STEPS = ['Closing the app if it\'s open', 'Copying files', 'Adding shortcuts', 'Adding it to Apps in Windows Settings'];
let info = null, step = 'welcome', timer = 0;

const post = (p, b) => fetch(p, { method: 'POST', headers: { 'X-Setup': '1', 'Content-Type': 'application/json' }, body: JSON.stringify(b || {}) }).then(r => r.json());

function show(id) {
  step = id;
  for (const s of document.querySelectorAll('.step')) s.hidden = s.id !== 's-' + id;
  const back = $('#back'), next = $('#next');
  back.hidden = id !== 'options';
  next.disabled = false;
  next.hidden = false;
  if (id === 'welcome') next.textContent = 'Next';
  if (id === 'options') next.textContent = info.upgrade ? 'Update' : 'Install';
  if (id === 'progress') { next.hidden = true; }
  if (id === 'done') next.textContent = 'Finish';
}

function options() {
  const profiles = (document.querySelector('input[name="profiles"]:checked') || {}).value || 'ready';
  return {
    dir: $('#dir').value.trim(), desktop: $('#desktop').checked, startMenu: $('#startMenu').checked,
    startup: $('#startup').checked, profiles, launchers: profiles === 'ready' && $('#launchers').checked,
  };
}

function syncProfiles() {
  const empty = (document.querySelector('input[name="profiles"]:checked') || {}).value === 'empty';
  $('#emptyWarn').hidden = !empty;
  $('#launchersRow').hidden = empty;
}

function drawSteps(current, failed) {
  const c = current || '';
  const idx = c === 'Done' ? STEPS.length : /^Clos/.test(c) || c === 'Starting' ? 0 : /^Copy/.test(c) ? 1 : /shortcut/.test(c) ? 2 : 3;
  $('#steps').replaceChildren(...STEPS.map((s, i) => {
    const li = document.createElement('li');
    li.className = i < idx ? 'ok' : i === idx && !failed ? 'now' : '';
    li.append(document.createElement('i'), s);
    return li;
  }));
}

async function startInstall() {
  const o = options();
  $('#err').hidden = true;
  show('progress');
  drawSteps(STEPS[0]);
  const r = await post('/api/install', o);
  if (!r.ok) { fail(r.message || 'Setup could not start.'); return; }
  clearInterval(timer);
  timer = setInterval(async () => {
    const p = await fetch('/api/progress').then(x => x.json());
    drawSteps(p.step, !!p.error);
    if (p.error) { clearInterval(timer); fail(p.error); }
    else if (p.done) {
      clearInterval(timer);
      setTimeout(() => {
        $('#doneText').textContent = `${info.name} is ${info.upgrade ? 'updated' : 'installed'}. You can find it in the Start menu${o.desktop ? ' and on your desktop' : ''}.`;
        show('done');
      }, 400);
    }
  }, 400);
}

function fail(msg) {
  const e = $('#err');
  e.textContent = 'Setup did not finish: ' + msg;
  e.hidden = false;
  const next = $('#next');
  next.hidden = false; next.textContent = 'Try again';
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

fetch('/api/info').then(r => r.json()).then(i => {
  info = i;
  document.title = `${i.name} Setup`;
  $('#title').textContent = `${i.upgrade ? 'Update' : 'Install'} ${i.name}`;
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
