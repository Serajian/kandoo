// Kandoo on a phone. The user's own Mac sends these pages and answers them, see
// app/phone.go.
import {take, T, t, esc, D, I, S, LANG, LAPTOP, isAside} from '../data.js';
import {swap, play} from '../motion.js';
import {btn} from '../views.js';
import {tasking, jobOf} from '../tasks.js';
import {loadPics} from '../pics.js';
import {sentence} from '../says.js';
import {at, head, look, over, page, pane} from './pages.js';

const $ = id => document.getElementById(id);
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
S.phone = true; // what only the Mac can do has no button here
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

/* ---------- calls ---------- */
// call returns {ok, value}, or {ok, code, text}, like the one of the window.
async function call(method, args = {}, quiet){
  let r;
  try {
    const a = await get('/call', {method:'POST', body:JSON.stringify({Method:method, Args:args})});
    if(a.status === 401) load();
    if(!a.ok) throw Error(a.status);
    r = await a.json();
  } catch { r = {Code:'away'}; }
  if(!r.Code){ if(method !== 'file.look') load(); return {ok:true, value:r.Value}; }
  const text = r.Code === 'away' ? T('به مک نرسید. دوباره بزن', 'It did not reach the Mac. Try again') : sentence(r);
  if(!quiet) toast(text, true);
  return {ok:false, code:r.Code, text};
}
let toastEnd;
function toast(text, bad){
  const el = $('toast'), show = on => el.className = 'toast' + on + (bad ? ' bad' : '');
  el.textContent = text; show(' on');
  clearTimeout(toastEnd); toastEnd = setTimeout(show, bad ? 7000 : 3500, '');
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
  in:() => at.page === 'me' ? me() : page(),
};
const me = () => head(T('این گوشی', 'This phone')) + pane(`
    <div class="pcard line">${LAPTOP}<span class="l"><bdi>${esc(D.DeviceName)}</bdi></span><span class="ok">${T('وصل است', 'Connected')}</span></div>
    <label class="line"><span class="l">${T('زبان', 'Language')}</span><select class="field" data-change="lang">${[['fa', 'فارسی'], ['en', 'English']].map(([v, l]) => `<option value="${v}" ${v === LANG ? 'selected' : ''}>${l}</option>`).join('')}</select></label>
    <span class="push"></span>
    ${leaving ? `<p>${T('برای وصل شدن دوباره باید روی مک اجازه بدهی.', 'To connect again you will have to allow it on the Mac.')}</p><div class="two">${btn(T('قطع کن', 'Disconnect'), 'leave|yes', 'del')}${btn(T('نه', 'No'), 'leave|')}</div>` : btn(T('قطع کردن از مک', 'Disconnect from the Mac'), 'leave|ask')}`);

let shown = '';
function render(){
  Object.assign(document.documentElement, {lang:LANG, dir:LANG === 'fa' ? 'rtl' : 'ltr'});
  if(stage === 'in' && over()) return DO.back(); // what the page was about is done
  const where = [stage, LANG, at.page, at.id].join('|'), html = VIEW[stage](), same = shown === where;
  swap($('app'), html, {same, first:!shown, focus:!S.focus});
  shown = where;
  if(stage === 'in') loadPics(call, render);
  if(S.focus){ const x = $(S.focus); S.focus = null; x?.focus(); }
  play();
}

/* ---------- from page to page ---------- */
// The history of the browser holds the way, so that the back button of the phone works. n is how far it is from the first page.
const open = ({page, id = '', n = 0, y = 0}) => {
  Object.assign(at, {page, id, n});
  Object.assign(S, {job:id, jobWord:'', jobPast:false, no:''});
  leaving = false;
  render();
  const x = $('app').querySelector('.pane:not([data-gone])');
  if(x) x.scrollTop = y;
};
function go(page, id = ''){
  history.replaceState({...at, y:$('app').querySelector('.pane:not([data-gone])')?.scrollTop}, '');
  open({page, id, n:at.n + 1});
  history.pushState({...at}, '');
}
let turning = false; // on the way back already
addEventListener('popstate', e => { turning = false; open(e.state || {page:'home'}); });
Object.assign(at, {n:0}, history.state);
history.replaceState({...at}, '');

/* ---------- what a tap does ---------- */
const tasks = tasking({call, render, toast, close:() => DO.back(), open:() => {}, show:() => {}, setRole:() => {}});
const decided = () => toast(T('ثبت شد', 'Done'));
const DO = {
  ...tasks.DO,
  go, back:() => { if(!at.n) return open({page:'home'}); if(!turning){ turning = true; history.back(); } },
  // The first page is always under the others.
  tab:page => { if(page === at.page) return; if(!at.n) return go(page); if(page === 'home') return DO.back(); open({page, n:at.n}); history.replaceState({...at}, ''); },
  open:(what, id) => { if(what === 'shot') go('shot', id); },
  gojob:id => go('job', id), openrole:id => call('role.open', {ID:id}),
  ok:async id => {
    const job = jobOf(I.msg[id]);
    if(!(await call('message.approve', {ID:id})).ok) return;
    decided();
    if(job) await tasks.wake(job.RoleID);
  },
  no:async id => {
    const why = $('why-' + id);
    if(!why){ S.no = id; S.focus = 'why-' + id; return render(); }
    if((await call('message.reject', {ID:id, Reason:why.value.trim()})).ok) decided();
  },
  nono:() => { S.no = ''; render(); },
  jobanswer:async () => { if((await tasks.DO.jobanswer())?.ok) decided(); },
  joballow:async (id, yes) => { if((await tasks.DO.joballow(id, yes)).ok) decided(); },
  column:c => { look.column = c; render(); },
  proj:id => { look.proj = id; look.q = ''; DO.back(); },
  aside:id => {
    const off = !isAside(id);
    if(off && look.proj === id) look.proj = '';
    return call('setting', {Key:'aside', Value:JSON.stringify(off ? [...I.aside, id] : [...I.aside].filter(x => x !== id))});
  },
  new:() => { const own = D.projects.filter(p => !p.DeviceID); S.m = {proj:own.some(p => p.ID === look.proj) ? look.proj : own.length === 1 ? own[0].ID : '', files:[]}; go('form'); },
  role:id => { S.m.role = id; render(); },
  load, pair:() => pair(true),
  install:async () => { const o = offer; offer = null; await o.prompt(); render(); },
  leave:async sure => {
    leaving = sure === 'ask';
    if(sure !== 'yes') return render();
    try { await get('/leave', {method:'POST'}); } catch { /* load says what is wrong */ }
    await load();
  },
};
const CHANGE = {lang:v => { localStorage.setItem('lang', v); load(); }, formproj:v => { Object.assign(S.m, {proj:v, role:undefined, text:$('t-text').value}); render(); }};
document.addEventListener('click', async e => {
  const el = e.target.closest('[data-a]');
  if(!el || el.disabled) return;
  const [name, ...args] = el.dataset.a.split('|');
  el.disabled = true;
  try { await DO[name](...args); } finally { el.disabled = false; }
});
document.addEventListener('input', e => { if(e.target.dataset.input === 'findproj'){ look.q = e.target.value; render(); } });
document.addEventListener('keydown', e => { if(e.key === 'Enter' && !e.isComposing && e.target.dataset.enter){ e.preventDefault(); const [name, ...args] = e.target.dataset.enter.split('|'); DO[name](...args); } });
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
