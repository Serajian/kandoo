// Kandoo on a phone. The user's own Mac sends these pages and answers them, see
// app/phone.go.
import {take, T, t, esc, D, LANG, LAPTOP} from '../data.js';
import {morph, play} from '../motion.js';

const $ = id => document.getElementById(id);
const btn = (label, action, cls = '', attr = '') => `<button class="btn ${cls}" data-a="${action}" ${attr}>${label}</button>`;
const icon = d => `<svg class="pic" viewBox="0 0 20 20" aria-hidden="true">${d}</svg>`;
const PHONE = '<rect x="5.6" y="2.4" width="8.8" height="15.2" rx="2"/><path d="M9 15h2"/>', LOAD = '<path d="M10 3v9M6.4 8.6 10 12.2l3.6-3.6M4 16.4h12"/>', CUT = '<path d="M7 7 4.8 9.2a3.4 3.4 0 0 0 4.8 4.8M13 13l2.2-2.2A3.4 3.4 0 0 0 10.4 6M3.4 3.4l13.2 13.2"/>';

/* ---------- how far this phone is ---------- */
// start: nothing is known yet. install: it is in the browser. pair: the Mac has
// not said yes. in: it shows what the Mac has. off: the Mac does not answer.
let stage = 'start', number = 0, refused = false, offer = null, added = false, leaving = false;
const standing = matchMedia('(display-mode: standalone)'), isApp = () => standing.matches || navigator.standalone;
// Each phone has a language of its own. The first one is that of the Mac, which stands in the QR code.
const speak = mac => localStorage.getItem('lang') || mac || (navigator.language.startsWith('fa') ? 'fa' : 'en');
if(/^#(fa|en)$/.test(location.hash)) localStorage.setItem('lang', speak(location.hash.slice(1)));
const nothing = () => ({Lang:speak(), Me:{}, Net:{}, Settings:{}});
take(nothing());

let timer;
const later = (work, ms) => { clearTimeout(timer); timer = setTimeout(() => document.hidden || work(), ms); };
const get = (path, more) => fetch(path, {cache:'no-store', signal:AbortSignal.timeout(15000), ...more});

let loading = false, again = false;
async function load(){
  if(loading){ again = true; return; }
  loading = true;
  try { do { again = false; await once(); } while(again); } finally { loading = false; }
}
async function once(){
  try {
    const r = await get('/state');
    if(r.status === 401) return await pair();
    if(!r.ok) throw Error(r.status);
    const s = await r.json();
    localStorage.setItem('lang', s.Lang = speak(s.Lang));
    take(s); clearTimeout(timer); stage = 'in'; listen();
  } catch { gone(); }
  render();
}
function gone(){ hush(); stage = 'off'; later(load, 5000); }

// The Mac says when something changed, as long as the page is in sight.
let line;
const hush = () => { line?.close(); line = null; };
function listen(){
  if(line || document.hidden) return;
  line = new EventSource('/events');
  line.onmessage = load;
  line.onerror = load; // this tells what is wrong
}

async function pair(retry){
  hush();
  try {
    const p = await (await get('/pair' + (retry ? '?again' : ''), {method:'POST'})).json();
    if(p.In) return load();
    stage = 'pair'; number = p.Number; refused = p.Refused; take({...nothing(), Lang:speak(p.Lang)});
    if(!refused) later(pair, 2000);
  } catch { gone(); }
  render();
}

/* ---------- the pages ---------- */
const mid = (...parts) => `<section class="pane mid" data-key="${stage}">${parts.join('')}</section>`;
const VIEW = {
  start:() => mid(''),
  install:() => mid(icon(LOAD), `<h1>${T('کندو را روی گوشی بگذار', 'Put Kandoo on your phone')}</h1>`,
    added ? `<p>${T('آمادهٔ استفاده است. از این به بعد کندو را از آیکونش باز کن.', 'It is ready. From now on open Kandoo with its icon.')}</p>`
    : `<div class="pcard"><b>${T('اندروید', 'Android')}</b><p>${offer ? T('دکمهٔ پایین را بزن.', 'Press the button below.') : T('در منوی مرورگر، Add to Home screen را بزن.', 'In the menu of the browser, press Add to Home screen.')}</p></div>
      <div class="pcard"><b>${T('آیفون', 'iPhone')}</b><p>${T('در Safari دکمهٔ اشتراک‌گذاری را بزن، بعد Add to Home Screen.', 'In Safari press the share button, then Add to Home Screen.')}</p></div>
      ${offer ? btn(T('نصب کن', 'Install'), 'install', 'pri wide') : ''}`),
  pair:() => refused ? mid(icon(PHONE), `<h1>${T('روی مک اجازه داده نشد', 'The Mac said no')}</h1>`, btn(T('دوباره بپرس', 'Ask again'), 'pair', 'pri wide'))
    : mid(icon(PHONE), `<h1>${T('روی مک اجازه بده', 'Allow it on the Mac')}</h1>`, `<p>${T('در تنظیمات کندو، تب «گوشی». این عدد باید آنجا هم همین باشد:', 'In the settings of Kandoo, under “Phone”. This number has to be the same there:')}</p>`, `<p class="num">${number.toLocaleString(LANG === 'fa' ? 'fa-IR' : 'en')}</p>`),
  off:() => mid(icon(CUT), `<h1>${T('به مک نمی‌رسم', 'The Mac does not answer')}</h1>`, `<p>${T('مک روشن و کندو باز باشد. Tailscale گوشی هم روشن باشد.', 'The Mac has to be on, with Kandoo open. Tailscale has to be on here too.')}</p>`, btn(T('دوباره امتحان کن', 'Try again'), 'load', 'pri wide')),
  in:() => me(),
};
const me = () => `<header class="phead"><h1>${T('این گوشی', 'This phone')}</h1></header><section class="pane" data-key="me">
    <div class="pcard line">${LAPTOP}<span class="l"><bdi>${esc(D.DeviceName)}</bdi></span><span class="ok">${T('وصل است', 'Connected')}</span></div>
    <label class="line"><span class="l">${T('زبان', 'Language')}</span><select class="field" data-change="lang">${[['fa', 'فارسی'], ['en', 'English']].map(([v, l]) => `<option value="${v}" ${v === LANG ? 'selected' : ''}>${l}</option>`).join('')}</select></label>
    <span class="push"></span>
    ${leaving ? `<p>${T('برای وصل شدن دوباره باید روی مک اجازه بدهی.', 'To connect again you will have to allow it on the Mac.')}</p><div class="two">${btn(T('قطع کن', 'Disconnect'), 'leave|yes', 'del')}${btn(T('نه', 'No'), 'leave|')}</div>` : btn(T('قطع کردن از مک', 'Disconnect from the Mac'), 'leave|ask')}</section>`;

let shown = '';
function render(){
  Object.assign(document.documentElement, {lang:LANG, dir:LANG === 'fa' ? 'rtl' : 'ltr'});
  const where = stage + LANG;
  morph($('app'), VIEW[stage](), shown !== where);
  shown = where;
  play();
}

/* ---------- what a tap does ---------- */
const DO = {
  load, pair:() => pair(true),
  install:async () => { const o = offer; offer = null; await o.prompt(); render(); },
  leave:async sure => {
    leaving = sure === 'ask';
    if(sure !== 'yes') return render();
    try { await get('/leave', {method:'POST'}); } catch { /* load says what is wrong */ }
    await load();
  },
};
const CHANGE = {lang:v => { localStorage.setItem('lang', v); load(); }};
document.addEventListener('click', async e => {
  const el = e.target.closest('[data-a]');
  if(!el || el.disabled) return;
  const [name, ...args] = el.dataset.a.split('|');
  el.disabled = true;
  try { await DO[name](...args); } finally { el.disabled = false; }
});
document.addEventListener('change', e => CHANGE[e.target.dataset.change]?.(e.target.value));

addEventListener('beforeinstallprompt', e => { e.preventDefault(); offer = e; render(); });
addEventListener('appinstalled', () => { added = true; render(); });
document.addEventListener('visibilitychange', () => { if(document.hidden) hush(); else if(stage !== 'install') load(); });
// What came before the worker was there is kept too, so that the next start needs no Mac.
const worker = navigator.serviceWorker;
worker?.register('/sw.js');
if(worker && !worker.controller) worker.ready.then(async () => (await caches.open('kandoo')).addAll(performance.getEntriesByType('resource').map(r => new URL(r.name).pathname).filter(p => /\.(js|css|woff2|png)$/.test(p) && p !== '/sw.js'))).catch(() => {});
if(isApp()) load(); else stage = 'install';
render();
