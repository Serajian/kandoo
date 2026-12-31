// Kandoo on a phone. The user's own Mac sends these pages and answers them, see
// app/phone.go.
import {take, T, t, esc, D, I, S, LANG, LAPTOP, isAside} from '../data.js';
import {swap, play} from '../motion.js';
import {btn, sw} from '../views.js';
import {tasking, jobOf} from '../tasks.js';
import {cmdText, running, startCmd} from '../run.js';
import {loadPics} from '../pics.js';
import {C, chatting} from '../chat.js';
import {calls, inCall, phoneCall, ringing, ringPage} from '../call.js';
import {sentence} from '../says.js';
import {dictation} from '../mic.js';
import {splash} from '../splash.js';
import {screens} from '../screen.js';
import {answer, at, head, look, over, page, pane} from './pages.js';
import {bringing, mark, sized} from './voice.js';
import {hear, mating, took} from './roles.js';

const $ = id => document.getElementById(id);
const icon = d => `<svg class="pbig" viewBox="0 0 20 20" aria-hidden="true">${d}</svg>`;
const PHONE = '<rect x="5.6" y="2.4" width="8.8" height="15.2" rx="2"/><path d="M9 15h2"/>', LOAD = '<path d="M10 3v9M6.4 8.6 10 12.2l3.6-3.6M4 16.4h12"/>', BELL = '<path d="M5.6 8.2a4.4 4.4 0 0 1 8.8 0c0 3.4 1.4 4.6 1.4 4.6H4.2s1.4-1.2 1.4-4.6ZM8.6 15.6a1.6 1.6 0 0 0 2.8 0"/>', CUT = '<path d="M7 7 4.8 9.2a3.4 3.4 0 0 0 4.8 4.8M13 13l2.2-2.2A3.4 3.4 0 0 0 10.4 6M3.4 3.4l13.2 13.2"/>';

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
    await sized; mark(s.Speech);
    take(s); took(); clearTimeout(timer);
    const first = stage !== 'in';
    stage = 'in'; listen();
    phone.follow();
    if(first) arrived();
  } catch { gone(); }
  render();
  if(stage === 'in') chats.refresh();
}
// arrived is what is to be done once, when the Mac answers for the first time.
function arrived(){
  // The worker that shows the notifications cannot see localStorage.
  window.caches?.open('kandoo').then(c => c.put('/lang', new Response(LANG))).catch(() => {});
  if(pushed()) subscribe().catch(() => {}); // the phone may have another address by now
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

/* ---------- notifications ---------- */
const worker = navigator.serviceWorker;
const canPush = !!worker && 'PushManager' in window && 'Notification' in window;
const pushed = () => canPush && localStorage.getItem('push') === 'on' && Notification.permission === 'granted';
const asksPush = () => canPush && !!D.Phone?.PushKey && !localStorage.getItem('push') && Notification.permission !== 'denied';
const post = async (path, body) => (await get(path, {method:'POST', body:JSON.stringify(body)})).json();
const raw = s => Uint8Array.from(atob(s.replace(/-/g, '+').replace(/_/g, '/')), c => c.charCodeAt(0));
// subscribe tells the Mac where this phone is reached.
async function subscribe(){
  const {pushManager} = await worker.ready, key = raw(D.Phone.PushKey);
  let sub = await pushManager.getSubscription();
  if(sub && new Uint8Array(sub.options.applicationServerKey).join() !== key.join()){ await sub.unsubscribe(); sub = null; } // it was for another Mac
  sub ||= await pushManager.subscribe({userVisibleOnly:true, applicationServerKey:key});
  if(D.Phone.Push && localStorage.getItem('pushto') === sub.endpoint) return;
  const {Code} = await post('/push', {Endpoint:sub.endpoint});
  if(Code) throw Error(Code);
  localStorage.setItem('pushto', sub.endpoint);
  await load();
}
// What stands in the page needs no notification any more.
const sweep = () => canPush && worker.ready.then(r => r.getNotifications()).then(all => all.forEach(n => n.close())).catch(() => {});

/* ---------- calls ---------- */
const READS = ['channel.defaults', 'command.list', 'file.look', 'chat.list', 'chat.look', 'chat.media']; // these change nothing that the page shows
// Files and recordings go as they are.
function upload(what, about, files){
  const form = new FormData();
  form.append(what, JSON.stringify(about));
  files.forEach(f => form.append('file', f, f.name || 'voice'));
  return get('/' + what, {method:'POST', body:form, signal:AbortSignal.timeout(15 * 60e3)});
}
// call returns {ok, value}, or {ok, code, text}, like the one of the window.
async function call(method, args = {}, quiet){
  let r;
  try {
    const {File:file, Sound:sound, Files:files, ...about} = args;
    const a = method === 'chat.send' && (file || sound) ? await upload('chat', about, [file || sound]) : /^(role|message).write$/.test(method) && files.length ? await upload('message', about, files)
      : await get('/call', {method:'POST', body:JSON.stringify({Method:method, Args:args}), keepalive:method === 'call.end', ...(method === 'chat.media' && {signal:AbortSignal.timeout(120e3)})});
    if(a.status === 401) load();
    if(!a.ok) throw Error(a.status);
    r = await a.json();
  } catch { r = {Code:'away'}; }
  if(!r.Code){ if(!READS.includes(method)) load(); return {ok:true, value:r.Value}; }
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
  in:() => asksPush() ? mid(icon(BELL), `<h1>${T('وقتی چیزی منتظر توست خبر بدهم؟', 'Shall I tell you when something waits for you?')}</h1>`, `<p>${T('متن پیام در اعلان نمی‌آید.', 'The notification does not say what is in the message.')}</p>`, `<div class="two wide">${btn(T('روشن کن', 'Turn on'), 'push|on', 'pri')}${btn(T('بعداً', 'Later'), 'push|later')}</div>`)
    : at.page === 'me' ? me() : page(),
};
function bell(){
  const denied = canPush && Notification.permission === 'denied';
  const why = !canPush ? T('این مرورگر اعلان ندارد', 'This browser has no notifications') : denied ? T('در تنظیمات گوشی به کندو اجازهٔ اعلان بده', 'Allow notifications for Kandoo in the settings of the phone')
    : D.Settings.notify_mac === '0' ? T('اعلان‌ها روی مک خاموش‌اند، پس گوشی هم خبر نمی‌دهد', 'Notifications are off on the Mac, so the phone does not tell you either') : '';
  return `<div class="line"><span class="l">${T('اعلان', 'Notifications')}${why && `<span class="pm">${why}</span>`}</span>${sw(pushed(), 'push|' + (pushed() ? 'off' : 'on'), T('اعلان', 'Notifications'), !canPush || denied)}</div>`;
}
const me = () => head(T('این گوشی', 'This phone')) + pane(`
    <div class="pcard line">${LAPTOP}<span class="l"><bdi>${esc(D.DeviceName)}</bdi></span><span class="ok">${T('وصل است', 'Connected')}</span></div>
    ${bell()}<label class="line"><span class="l">${T('زبان', 'Language')}</span><select class="field" data-change="lang">${[['fa', 'فارسی'], ['en', 'English']].map(([v, l]) => `<option value="${v}" ${v === LANG ? 'selected' : ''}>${l}</option>`).join('')}</select></label>
    <span class="push"></span>
    ${leaving ? `<p>${T('برای وصل شدن دوباره باید روی مک اجازه بدهی.', 'To connect again you will have to allow it on the Mac.')}</p><div class="two">${btn(T('قطع کن', 'Disconnect'), 'leave|yes', 'del')}${btn(T('نه', 'No'), 'leave|')}</div>` : btn(T('قطع کردن از مک', 'Disconnect from the Mac'), 'leave|ask')}`);

let shown = '';
function render(){
  Object.assign(document.documentElement, {lang:LANG, dir:LANG === 'fa' ? 'rtl' : 'ltr'});
  const calling = inCall(), rings = stage === 'in' && ringing(); // a call goes on without the Mac for a while, so nothing hides it
  if(stage === 'in' && over() && !calling && !rings) return DO.back(); // what the page was about is done
  if(stage === 'in' && at.page === 'mate' && !document.hidden) hear(at.id);
  if(stage === 'in' && at.page === 'want') usual(answer(at.id)?.role);
  const where = calling ? 'call' : rings ? 'ring' : [stage, stage === 'in' && asksPush(), LANG, at.page, at.id].join('|'), html = calling ? phoneCall() : rings ? ringPage() : VIEW[stage](), same = shown === where;
  swap($('app'), html, {same, first:!shown, focus:!S.focus});
  shown = where;
  if(stage === 'in') loadPics(call, render);
  chats.settle();
  phone.settle();
  if(S.focus){ const x = $(S.focus); S.focus = null; x?.focus(); }
  play();
}

// usual asks what a new channel of a role starts with, before the user says yes to it.
async function usual(role){
  if(!role || S.usual?.role === role) return;
  S.usual = {role};
  const r = await call('channel.defaults', {ID:role});
  S.usual = r.ok ? {role, side:r.value.Side} : null;
  if(r.ok) render();
}

/* ---------- from page to page ---------- */
// The history of the browser holds the way, so that the back button of the phone works. n is how far it is from the first page.
function stand({page = 'home', id = '', n = 0}){
  Object.assign(at, {page, id, n});
  Object.assign(S, {job:id, jobWord:'', jobPast:false, no:'', replan:'', view:page === 'chat' ? 'chats' : ''});
  leaving = false;
}
const open = ({y = 0, ...to}) => {
  stand(to);
  if(at.page === 'chat') chats.enter(at.id);
  if(at.page === 'mate') C.end = true; // the newest is in sight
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
addEventListener('popstate', e => {
  turning = false;
  if(inCall()) return history.pushState({...at}, ''); // the way back is the button that ends it
  open(e.state || {page:'home'});
});
stand(history.state || {});
if(at.page === 'chat') S.peer = at.id;
history.replaceState({...at}, '');

/* ---------- what a tap does ---------- */
const starter = running({call, toast, show:() => at.page === 'sure' ? render() : go('sure', at.id), leave:() => { S.cmd = null; if(at.page === 'sure') DO.back(); else render(); }});
const tasks = tasking({call, render, toast, close:() => DO.back(), open:() => {}, show:() => {}, setRole:() => {}, run:starter.run});
const voice = bringing({render, toast});
const chats = chatting({call, render, toast, open:(what, id) => DO.open(what, id), close:() => {}, install:voice.ask, make:() => {}});
const phone = calls({call, render, toast, go:() => {}, show:() => {}, quiet:chats.quiet, clicked:() => {}});
const files = Object.assign(document.createElement('input'), {type:'file', multiple:true, onchange:() => { chats.attach(S.peer, files.files); files.value = ''; }});
const mates = mating({at, call, go, render, chats});
const decided = () => toast(T('ثبت شد', 'Done'));
const DO = {
  ...tasks.DO, ...chats.DO, ...phone.DO, ...voice.DO, ...mates.DO, ...starter,
  go, back:() => { if(!at.n) return open({page:'home'}); if(!turning){ turning = true; history.back(); } },
  // The first page is always under the others.
  tab:page => { if(page === at.page) return; if(!at.n) return go(page); if(page === 'home') return DO.back(); open({page, n:at.n}); history.replaceState({...at}, ''); },
  open:(what, id) => { if(what === 'shot') go('shot', id); if(what === 'pic') go('photo', id); },
  cfiles:() => files.click(),
  gojob:id => go('job', id),
  cmd:async id => {
    const m = startCmd(id);
    go('run', id);
    const r = await call('command.list', {RoleID:m.role});
    m.list = r.ok ? r.value : [];
    render();
  },
  cmdpick:name => { S.cmd.pick = name; render(); }, cmdall:() => { S.cmd.all = true; render(); },
  told:id => call('command.told', {ID:id}), ...screens({call, toast, render, gone:() => {}}),
  want:async (id, yes) => { const x = answer(id); if(x && (await call(...(yes ? x.yes : x.no))).ok) decided(); },
  cmdgo:() => starter.run(S.cmd.role, S.cmd.job, cmdText()),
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
  planok:async (id, edits) => { if((await tasks.DO.planok(id, edits)).ok) decided(); },
  plansay:async id => { if((await tasks.DO.plansay(id))?.ok) decided(); },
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
  push:async want => {
    // The phone asks only right after a tap.
    if(want === 'on' && await Notification.requestPermission() !== 'granted'){ want = 'off'; toast(T('گوشی اجازهٔ اعلان نداد', 'The phone did not allow notifications'), true); }
    localStorage.setItem('push', want);
    render();
    try {
      if(want === 'on') await subscribe();
      else if(want === 'off'){ await post('/push', {Endpoint:''}); await load(); }
    } catch {
      if(want === 'on') localStorage.setItem('push', 'off');
      toast(T('نشد. دوباره بزن', 'It did not work. Try again'), true);
      render();
    }
  },
  load, pair:() => pair(true),
  install:async () => { const o = offer; offer = null; await o.prompt(); render(); },
  leave:async sure => {
    leaving = sure === 'ask';
    if(sure !== 'yes') return render();
    try { await get('/leave', {method:'POST'}); } catch { /* load says what is wrong */ }
    await load();
  },
};
const CHANGE = {lang:async v => { localStorage.setItem('lang', v); await load(); arrived(); }, formproj:v => { Object.assign(S.m, {proj:v, role:undefined, text:$('t-text').value}); render(); }, heardAs:(v, id) => v && DO.chear(id, v)};
dictation({call, toast, install:voice.ask});
document.addEventListener('click', async e => {
  const el = e.target.closest('[data-a]');
  if(!el || el.disabled) return;
  const [name, ...args] = el.dataset.a.split('|');
  el.disabled = true;
  try { await DO[name](...args); } finally { el.disabled = false; }
});
const INPUT = {findproj:v => { look.q = v; render(); }, cmdq:v => { S.cmd.q = v; render(); }, cmdwords:v => { S.cmd.words = v; render(); }, ...mates.INPUT};
document.addEventListener('input', e => INPUT[e.target.dataset.input]?.(e.target.value));
document.addEventListener('keydown', e => { if(e.key === 'Enter' && !e.isComposing && e.target.dataset.enter){ e.preventDefault(); const [name, ...args] = e.target.dataset.enter.split('|'); DO[name](...args); } });
document.addEventListener('change', e => CHANGE[e.target.dataset.change]?.(e.target.value, e.target.dataset.folder));

addEventListener('beforeinstallprompt', e => { e.preventDefault(); offer = e; render(); });
addEventListener('appinstalled', () => { added = true; render(); });
document.addEventListener('visibilitychange', () => { if(document.hidden) hush(); else if(stage !== 'install'){ load(); sweep(); } });
document.addEventListener('mousedown', e => { if(e.target.closest('#chat-send')) e.preventDefault(); }); // the keyboard stays
// An iPhone lays its keyboard over the page instead of making it smaller.
window.visualViewport?.addEventListener('resize', () => { $('app').style.height = visualViewport.scale === 1 ? visualViewport.height + 'px' : ''; scrollTo(0, 0); chats.settle(); });
// What came before the worker was there is kept too, so that the next start needs no Mac.
worker?.register('/sw.js');
worker?.addEventListener('message', () => { if(at.n) history.go(-at.n); }); // a notification leads to the first page
sweep();
if(worker && !worker.controller) worker.ready.then(async () => (await caches.open('kandoo')).addAll(performance.getEntriesByType('resource').map(r => new URL(r.name).pathname).filter(p => /\.(js|css|woff2|png|mp4)$/.test(p) && p !== '/sw.js'))).catch(() => {});
if(!isApp()) stage = 'install';
splash({busy:() => stage === 'start' || D.Syncing, urgent:() => inCall() || ringing(), word:() => T('در حال همگام‌سازی…', 'Syncing…')});
if(isApp()) load();
render();
