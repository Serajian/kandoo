// The window: asks Go for the state, draws it, and turns clicks into calls.
import {Call, Events} from '/wails/runtime.js';
import {D, I, S, isAside, NOFILTER, POP, PART, WHOLE, SIDE, LANG, take, T, t, names, fa, esc, GITS, when, zero, HEX, needsMe, pending, chansOf, chansOfRole, projRoles, projOf, chTitle, sideOf, canWipe, joins, sender, oldSkills, between, asking, reach, link, apart, ownRoles as mine, inSpace, iso} from './data.js';
import {sentence} from './says.js';
import {sidebar, MAINS, FEW, vAll, vPending, vWs, vProject, vRole, vPrefs, popover, testBar, btn, wsMap, projMap} from './views.js';
import {vChats, chatting} from './chat.js';
import {loadPics} from './pics.js';
import {calls, callBar, ringCard, ringing, stage} from './call.js';
import {dictation} from './mic.js';
import {speaking, speechBar} from './speech.js';
import {vTasks, tasking, jobOf} from './tasks.js';
import {choosing, followCommands, running as starting} from './run.js';
import {screens} from './screen.js';
import {picking, keptBoard} from './pick.js';
import {helpDrawer, helping} from './help.js';
import {ctxMenu, menuing} from './menu.js';
import {desk, desking, idOf, kindOf, onDesk, partName, put, there, windows} from './desk.js';
import {morph, swap, play, canMove} from './motion.js';
import {moving} from './map.js';
import './tip.js';
import {widths, settle as settleWidths} from './widths.js';
import {modal, onboarding, paletteHits, spacePicked, first, homeOf} from './dialogs.js';
import {seenNow} from './far.js';

const $ = id => document.getElementById(id);
const val = id => $(id)?.value.trim() ?? '';
const go = (method, ...args) => Call.ByName('github.com/Serajian/kandoo/desktop.UI.' + method, ...args);

/* ---------- calls ---------- */

// call returns {ok, value}, or {ok, code, text, error}. Trouble shows as a toast unless quiet.
async function call(method, args = {}, quiet){
  let r;
  try { r = await go('Call', method, args); } catch(e){ r = {Code:'other', Error:String(e?.message || e)}; }
  if(!r.Code) return {ok:true, value:r.Value};
  const text = sentence(r);
  if(!quiet) toast(text, true);
  return {ok:false, code:r.Code, text, error:r.Error};
}
let toastEnd;
function toast(text, bad){
  const all = [$('toast'), phone.page()?.doc.getElementById('toast')].filter(Boolean), look = on => all.forEach(el => el.className = 'toast' + on + (bad ? ' bad' : ''));
  all.forEach(el => el.textContent = text); look(' on');
  clearTimeout(toastEnd); toastEnd = setTimeout(look, bad ? 7000 : 3500, '');
}
const note = (key, r, good) => { S.msg[key] = {bad:!r.ok, text:r.ok ? good : r.text}; };

let loading = false, again = false;
async function load(){
  if(loading){ again = true; return; }
  loading = true;
  try {
    do {
      again = false;
      const first = !D;
      take(await go('State'));
      if(first) JSON.parse(D.Settings.open || '[]').forEach(x => S.open[x] = true);
      if(D.Update.Ready || D.Update.Error || !D.Update.Version) S.dl = null;
      if(!SIDE && !S.zoom){ S.zoom = Number(D.Settings.zoom) || 1; if(S.zoom !== 1) go('Zoom', S.zoom); }
      arrived();
      render();
      chat.refresh();
    } while(again);
  } catch(e){
    if(!D) $('shell').innerHTML = `<div class="ob"><div style="max-width:520px"><h1>${T('کندو باز نشد', 'Kandoo could not open')}</h1><p class="errbox" style="margin-top:14px"><bdi>${esc(e?.message || e)}</bdi></p>
      <div class="row2" style="margin-top:14px">${btn(T('دوباره', 'Try again'), 'reload', 'pri')}${btn(T('بستن کندو', 'Quit'), 'quit', 'quiet')}</div></div></div>`;
  } finally { loading = false; }
}

// What a new state changes in this window by itself.
function arrived(){
  if(PART){ if(S.view === 'role') S.project = I.role[S.role]?.ProjectID || ''; if(WHOLE ? !there(PART.w) : !windows().some(x => there(x.w))) go('CloseWindow', partName(PART)); } // what it showed is gone
  if(SIDE) return;
  phone.follow();
  speech.follow();
  if(S.test !== undefined && S.test !== D.Test){ S.ob = null; if(S.view !== 'prefs') show('all'); } // other data, other pages
  S.test = D.Test;
  if(D.Settings.welcomed !== '1' && !D.Roles.length && !D.Peers.length) S.ob ||= {step:1, folders:null, agent:'claude'};
  if(S.modal === 'wiz' && S.m.link && !S.m.done){
    const c = D.chans.find(c => c.PeerID && !S.m.before.has(c.ID) && c.Sides.some(s => s.RoleID === S.m.role));
    if(c) S.m.done = c.ID;
  }
  if(S.modal === 'share' && S.m.link && D.Shares.some(s => !S.m.before.has(s.ID))){ S.m.link = null; toast(T('قبول کرد. از حالا مشترک است', 'Accepted. It is shared now')); }
  if(D.Link && D.Link !== S.link){
    S.link = D.Link;
    call('link.done');
    if(/^kandoo:\/\/device/.test(S.link)) open('join', {link:S.link});
    else { open('invite', {link:S.link}); readInvite(S.link); }
  } else if(!D.Link) S.link = '';
}

/* ---------- drawing ---------- */
const VIEW = {pending:vPending, all:vAll, tasks:vTasks, chats:vChats, ws:vWs, project:vProject, role:vRole, prefs:vPrefs};
function crumb(){
  if(S.ob) return t('onboarding');
  if(S.view === 'tasks') return t('taskBoard');
  if(['pending', 'all', 'chats', 'prefs'].includes(S.view)) return t(S.view);
  if(S.view === 'ws') return I.ws[S.ws]?.Name || '';
  const p = I.proj[S.project];
  return names(I.ws[p?.WorkspaceID]?.Name, p?.Name, S.view === 'role' && I.role[S.role]?.Name);
}
function page(){
  if(POP) return popover();
  if(PART) return `<div class="tbar"><span class="ttl">${esc(crumb())}</span></div><div class="body">${WHOLE ? VIEW[S.view]() : desk('')}</div>${ctxMenu()}`;
  const problem = D.Problem ? `<div class="testbar" role="alert" style="color:var(--bad)"><span>${T('ایجنت‌ها به کندو وصل نمی‌شوند: ', 'Agents cannot reach Kandoo: ')}<bdi>${esc(D.Problem)}</bdi></span></div>` : '';
  return `<div class="tbar"><span class="ttl">${t('brand')} · ${esc(crumb())}</span></div>${D.Test ? testBar() : ''}${problem}${speechBar()}${callBar()}
    ${S.ob ? onboarding() : `<div class="body">${sidebar()}${(VIEW[S.view] || vAll)()}${helpDrawer()}</div>${ctxMenu()}`}`;
}

const last = {};
// paint changes a part of the page.
function paint(part, el, html, sig){
  const same = last[part]?.sig === sig;
  if(same && last[part].html === html) return;
  swap(el, html, {same, first:!last[part], focus:!S.focus});
  last[part] = {html, sig};
}

let drawn = '';
function render(){
  if(!D || S.hold || tasks.holding()) return; // a new page would take the node or card out of the hand
  const now = LANG + '|' + (D.Settings.theme || ''), other = drawn && now !== drawn;
  drawn = now;
  // Other colours or another language change everything, so the window as a whole fades into its new look.
  if(other && canMove() && document.startViewTransition) document.startViewTransition(() => draw(false)).ready.catch(() => {});
  else draw();
}
function draw(moving){
  const out = phone.page();
  for(const root of [document.documentElement, out?.doc.documentElement].filter(Boolean)){
    root.lang = LANG; root.dir = LANG === 'en' ? 'ltr' : 'rtl';
    if(D.Settings.theme) root.dataset.theme = D.Settings.theme; else delete root.dataset.theme;
  }
  document.title = t('brand') + ' · ' + crumb();
  const where = [S.view, S.ws, S.project, S.role, S.wsTab, S.prefTab, S.connTab, LANG, S.ob?.step, S.view === 'chats' && S.peer].join('|');
  settleWidths();
  const fly = tasks.flights();
  paint('page', $('shell'), page(), where);
  if(moving ?? canMove()) fly();
  paint('call', $('call'), ringCard(), D.Call?.ID || '');
  if(out){ out.doc.title = out.title; paint('callwin', out.doc.getElementById('shell'), `<div class="body">${stage()}</div>`, out.sig); }
  phone.settle();
  chat.settle();
  help.settle();
  let dialog = POP ? '' : modal();
  if(!dialog) S.modal = null;
  const opened = dialog && last.modal?.sig.split('|')[0] !== String(S.serial);
  paint('modal', $('modal'), dialog, S.modal ? S.serial + '|' + (S.m.step || '') + '|' + !!S.m.info + '|' + LANG : '');
  loadPics(call, render); tasks.follow();
  followCommands(call, render, S.view === 'prefs' && S.prefTab === 'jobs');
  if(running.size) showBusy();
  $('shell').inert = !!S.modal;
  if(opened && !S.focus) ($('modal').querySelector('input:not([type=password]),textarea') || $('modal').querySelector('.modal>.row2:last-child .btn:not(:disabled)') || $('modal').querySelector('.modal button'))?.focus({preventScroll:true});
  if(S.focus){ const x = $(S.focus); S.focus = null; if(x){ x.focus(); x.select?.(); } }
  if(S.scroll){ S.scroll = false; document.querySelector('.row.on,.prow.on')?.scrollIntoView({block:'nearest'}); }
  play(moving);
  if(S.look){
    const n = document.querySelector(`[data-key="${S.look}"]`); S.look = '';
    // A window that grows with its new tab has its full width only at the end.
    if(n) Promise.allSettled(n.getAnimations().map(a => a.finished)).then(() => n.scrollIntoView({block:'nearest', inline:'nearest', behavior:canMove() ? 'smooth' : 'auto'}));
  }
}

const only = all => all.length === 1 ? all[0] : null;
/* ---------- moving around ---------- */
let back = null;
function open(name, m = {}){
  if(!S.modal) back = document.activeElement?.dataset?.a;
  S.modal = name; S.m = m; S.no = ''; S.pickQ = ''; S.pickOn = false; S.serial = (S.serial || 0) + 1; S.nodeMenu = null;
  render();
}
function close(){
  S.modal = null; S.m = {};
  render();
  if(back){ document.querySelector(`#shell [data-a="${CSS.escape(back)}"]`)?.focus({preventScroll:true}); back = null; }
}
// spread opens or closes a row of the sidebar. It stays that way, also when Kandoo was closed, until the user changes it.
function spread(id, on = true){
  if(!!S.open[id] === on) return;
  S.open[id] = on;
  if(!SIDE) call('setting', {Key:'open', Value:JSON.stringify(Object.keys(S.open).filter(x => S.open[x] && (x === id || x === 'aside' || I.ws[x] || I.proj[x])))}, true);
}
function show(view, more = {}){
  if(PART){ Object.assign(S, {modal:null, nodeMenu:null}); return render(); } // it stays what it is
  Object.assign(S, {view, modal:null, nodeMenu:null, cardEdit:false, editName:false, sel:'', rq:'', sideq:'', msg:{}, job:'', jobRole:[], jobWho:[], jobMore:{}, pickOn:false, pickQ:'', lit:'', jobWord:'', jobPast:false, arch:null, past:0, fOpen:false, qOpen:false, ...NOFILTER(), ...(view === 'tasks' ? keptBoard() : {})}, more);
  const p = view === 'project' || view === 'role' ? I.proj[S.project] : null;
  if(p) spread(p.ID);
  if(p?.WorkspaceID){ S.ws = p.WorkspaceID; spread(S.ws); }
  render();
  chat.refresh();
  if(view === 'prefs') access();
}
// access looks again at what the Mac allows. The user may change it outside of Kandoo.
async function access(){
  try { S.access = await go('Access') || []; } catch { S.access = []; }
  render();
}
const ofProject = c => { const s = c.Sides.find(s => I.role[s.RoleID]?.ProjectID === S.project) || c.Sides[0]; return s?.RoleID; };
// showTab opens the settings of a project at one of their tabs.
const showTab = (project, pTab, more) => { put('set:' + project, {at:project}); show('project', {project, pTab, ...more}); };
const showChannel = id => { const c = I.chan[id], p = c && (chansOf(S.project).includes(c) ? I.proj[S.project] : projOf(c.Sides[0]?.RoleID)); if(p){ showTab(p.ID, 'chan', {chan:id}); S.look = 'cc ' + id; render(); } };

/* ---------- what clicks do ---------- */
const parse = v => v === 'true' ? true : v === 'false' ? false : v === 'null' ? null : v;
const digits = v => v.replace(/[۰-۹٠-٩]/g, d => d.charCodeAt(0) & 15);
const whole = v => { const n = Number(digits(v.trim())); return v.trim() && Number.isInteger(n) && n >= 0 ? n : NaN; };
const NEVER = '0001-01-01T00:00:00Z';
const until = k => { const d = new Date(); if(k === '1') d.setHours(d.getHours() + 1); else { d.setDate(d.getDate() + 1); d.setHours(9, 0, 0, 0); } return d.toISOString(); };

const role = () => { const {Skill, Repo, Writing, CardError, Logoless, InClaude, Deaf, ...r} = I.role[S.role]; return r; };
const setRole = change => call('role.set', {...role(), ...change});
const setProject = change => call('project.set', {...I.proj[S.project], ...change});
const setSpace = change => call('workspace.set', {...I.ws[S.ws], ...change});
const setRepo = change => { const {URL, On, Poll, Every, Own} = I.role[S.role].Repo; return call('repo.set', {RoleID:S.role, Repo:{URL, On, Poll, Every, Own, ...change}}); };
const mySide = () => { const c = I.chan[S.m.id]; return c.Sides.find(s => s.RoleID === S.m.role) || c.Sides[0]; };
const setSide = change => call('channel.side', {ID:S.m.id, Side:{...mySide(), ...change}});
const toggle = (list, x) => list.includes(x) ? list.filter(y => y !== x) : [...list, x];

async function move(ids, ws){
  const args = {ID:ids[0], With:ids.slice(1), WorkspaceID:ws, Keep:true};
  const lost = await call('project.lost', args);
  if(!lost.ok) return;
  if(lost.value?.length) return open('movech', {args, lost:lost.value.filter(id => I.chan[id])});
  if((await call('project.move', args)).ok) S.modal && close();
}
// keep takes back a no that waits for its reason.
function keep(){
  const id = S.no;
  S.no = ''; render();
  document.querySelector(`[data-a="no|${id}"]`)?.focus({preventScroll:true});
}
async function decide(yes, id){
  const job = yes && jobOf(I.msg[id]);
  const r = await call(yes ? 'message.approve' : 'message.reject', yes ? {ID:id} : {ID:id, Reason:val('why-' + id)});
  if(r.ok) S.no = '';
  if(r.ok && S.modal === 'msg') close();
  if(r.ok && job && !POP) await tasks.wake(job.RoleID);
}
async function loadFolders(m){
  const r = await call('folders');
  m.folders = (r.value || []).map(f => ({...f, on:false, use:[...f.Agents]}));
  if(m.folders.length && !m.folders.some(f => f.Agents.includes(m.agent))) m.agent = m.folders[0].Agents[0];
  render();
}
async function addFolders(m){
  const picked = m.folders.filter(f => f.on);
  if(picked.some(f => !f.use.length)) return toast(T('برای هر پوشه دست‌کم یک ایجنت انتخاب کن', 'Pick at least one agent for every folder'), true);
  const r = await call('roles.add', {ProjectID:m.project, Card:!m.nocard, Folders:picked.map(f => ({Path:f.Path, Agents:f.use, Home:homeOf(f), Name:f.name ?? ''}))});
  if(!r.ok) await loadFolders(m); // some of them may be in
  return r.ok;
}
async function readInvite(link){
  const m = S.m, r = await call('invite.read', {Link:link});
  if(r.ok){ m.link = link; m.info = r.value; render(); }
}
async function sideFor(m, id){
  m.role = id;
  const r = await call('channel.defaults', {ID:id});
  if(r.ok){ m.side = {...r.value.Side, RoleID:id}; m.cap = r.value.FileCapMB; }
}
const afterChange = async (key, promise, good) => { const r = await promise; note(key, r, good); render(); return r.ok; };

const OPEN = { // what a dialog starts with
  task:id => tasks.edit(id),
  addroles:id => { const m = {folders:null, agent:'claude', project:id}; loadFolders(m); return m; },
  movestore:id => { const to = D.Stores.filter(s => s.ID !== id); return {id, to:to.length === 1 ? to[0].ID : '', drop:1}; },
  newproj:() => { const ws = S.view === 'ws' ? S.ws : S.view === 'project' || S.view === 'role' ? I.proj[S.project]?.WorkspaceID : ''; return {ws:I.ws[ws] && !I.ws[ws].DeviceID ? ws : ''}; },
  askin:id => { const m = {id}; sideFor(m, D.asks.find(a => a.ID === id)?.RoleID).then(render); return m; },
  space:() => ({sel:{}, age:'all', q:''}), snooze:() => ({scope:'all'}), palette:() => ({q:'', at:0}),
};

// reveal brings the project that was just opened, and so its roles, into sight.
const reveal = () => setTimeout(() => document.querySelector('.picklist [aria-expanded="true"]')?.scrollIntoView({block:'start', behavior:canMove() ? 'smooth' : 'auto'}), 230); // once it is open

// welcomed ends the first run. Whoever starts now never had the model inside the app, so they are not told to install it again.
const welcomed = async () => { await call('setting', {Key:'speech_told', Value:'1'}); return call('setting', {Key:'welcomed', Value:'1'}); };

const DO = {
  reload:() => load(), quit:() => go('Quit'), window:page => go('ShowWindow', page || ''),
  close, open:(name, id) => open(name, OPEN[name]?.(id) || {id}), set:(k, v) => { S[k] = v; if(k === 'editName' && v) S.focus = 'pname'; if(k === 'cardEdit' && v) S.focus = 'card'; if(k.endsWith('Tab')){ S.msg = {}; S.rq = ''; if(k === 'pTab') S.look = 'win ' + windows().find(x => kindOf(x.w) === 'set')?.n; else S.sel = S.job = ''; } render(); },
  m:(k, v) => { S.m[k] = v; if(S.ob && !S.modal) S.ob[k] = v; render(); },
  go:view => show(view), prefs:(a, b) => show('prefs', {prefTab:a, connTab:b || 'ts'}), sysview:() => show('all', {fDir:'sys'}),
  project:id => S.view === 'project' && S.project === id && !S.sideq && !S.modal ? DO.fold(id) : show('project', {project:id, pTab:projRoles(id).length ? S.pTab : 'role', chan:chansOf(id)[0]?.ID || ''}),
  role:id => show('role', {role:id, project:I.role[id].ProjectID}),
  fold:id => { spread(id, !S.open[id]); render(); },
  ws:id => { if(S.view === 'ws' && S.ws === id && !S.sideq) DO.fold(id); else { spread(id); show('ws', {ws:id, wsTab:S.view === 'ws' ? S.wsTab : 'map'}); } },
  look:async id => {
    const x = thing(id);
    open('look', {id});
    if(!I.store[x?.Photo?.split('/')[0]]) return;
    const m = S.m, r = await call('avatar.large', {Photo:x.Photo}, true);
    if(S.m !== m || thing(id)?.Photo !== x.Photo) return;
    if(r.ok) m.large = r.value; else m.lost = true;
    render();
  },
  setlook:async a => { const m = S.m; if((await call('avatar.set', {ID:m.id, Avatar:a})).ok) m.large = m.lost = null; },
  lookpick:store => {
    picker = Object.assign(document.createElement('input'), {type:'file', accept:'image/*'});
    picker.onchange = () => setPhoto(picker.files[0], store);
    picker.click();
  },
  projchans:id => showTab(id, 'chan', {chan:chansOf(id)[0]?.ID || ''}),
  connect:id => { const pairs = joins(S.project, id); return pairs.length ? open('pair', {pairs}) : toast(FULL()); },
  link:async (a, b) => { if((await call('project.link', {A:a, B:b})).ok) toast(T('وصل شدند. حالا در تب کانال‌های هر کدام می‌توانی نقش‌هایشان را به هم کانال کنی', 'Linked. Now you can open channels between their roles, in the channels of either')); },
  unlink:async (a, b) => {
    const n = between(a, b).length;
    S.nodeMenu = null; render();
    if(n) return toast(T(`اول ${fa(n)} کانال بین این دو پروژه را ببند`, `Close the ${n} channels between these projects first`), true);
    if((await call('project.unlink', {A:a, B:b})).ok) toast(T('از هم جدا شدند', 'They are parted'));
  },
  gochan:showChannel, gomsg:id => show('all', {sel:I.msg[id].ThreadID, scroll:true}),
  // setup opens the settings of a project, role or workspace from anywhere.
  setup:id => { if(I.ws[id]) return show('ws', {ws:id, wsTab:'prefs'}); if(I.proj[id]) return showTab(id, 'role'); put('rset:' + id, {at:id}); DO.role(id); },
  sel:id => { if(onDesk()) put('msg:' + id); else S.sel = id; render(); },
  rolecard:id => { put('card:' + id, {at:id}); DO.role(id); },
  chan:id => { S.chan = S.chan === id ? '' : id; if(S.chan) S.look = 'cc ' + id; render(); }, node:id => { S.nodeMenu = S.nodeMenu === id ? null : id; render(); },
  f:(k, v) => { S[k] = v; if(k === 'fDir') S.sel = ''; render(); }, fopen:() => { S.fOpen = !S.fOpen; render(); }, fclear:() => { Object.assign(S, NOFILTER()); render(); }, morepast:() => { S.past += 20; render(); },
  qopen:() => { S.qOpen = !(S.qOpen || S.q); if(S.qOpen) S.focus = 'q'; else S.q = ''; render(); },

  ok:id => decide(true, id), nono:keep,
  // The first press shows where the reason goes, if that is not on the page yet.
  no:id => { if($('why-' + id)) return decide(false, id); S.no = id; S.focus = 'why-' + id; render(); },
  okall:async () => { for(const m of pending()) if(!(await call('message.approve', {ID:m.ID})).ok) break; close(); },
  reopen:id => call('message.reopen', {ID:id}), file:id => call('file.show', {ID:id}),
  remind:async id => { if((await call('message.remind', {ID:id, Role:I.msg[id].FromRole})).ok) toast(T('یادآوری فرستاده شد', 'The reminder was sent')); },
  url:id => call('url.open', {URL:D.Events.find(e => e.ID === id).URL}), openurl:u => call('url.open', {URL:u}), login:() => call('net.login'),
  wipe:async () => { const ids = I.thread[S.m.id].filter(canWipe).map(m => m.ID); if((await call('message.wipe', {IDs:ids})).ok) close(); },

  compose:id => {
    if(id) return DO.onchan(id);
    if(S.view === 'role' && mine().some(r => r.ID === S.role)) return DO.write(S.role);
    const p = S.view === 'project' ? S.project : '', to = [...apart(p).map(r => r.RoleID), ...mine(p).map(r => r.ID)];
    return to.length && !(p ? chansOf(p) : D.chans).length ? DO.write(only(to)) : DO.onchan();
  },
  // onchan is a message of one of the roles of the user.
  onchan:id => {
    const own = S.view === 'project' ? chansOf(S.project) : S.view === 'role' ? chansOfRole(S.role) : [];
    // Nothing is chosen for the user, unless there is only one.
    open('compose', {chan:id || only(own.length ? own : D.chans)?.ID || '', from:'', fixed:!!id, kind:'notice', urgent:'', files:[]});
  },
  // write is a message from the user themself: to a role of their own, or to one of a colleague in a project where they have none.
  write:id => { if(id) S.focus = 'c-sub'; open('write', {far:id || '', kind:'question', urgent:'', files:[]}); },
  sendself:async () => {
    const m = S.m, Title = val('c-sub');
    const own = mine().some(r => r.ID === m.far);
    if(!own && !I.remote[m.far]?.shares.length){ m.bad = 'far'; S.focus = 'c-far'; return render(); }
    if(!Title){ m.bad = 'title'; S.focus = 'c-sub'; return render(); }
    const r = await call(own ? 'role.write' : 'message.write', {[own ? 'ID' : 'RemoteID']:m.far, Kind:m.kind, Urgent:!!m.urgent, Title, Body:$('c-body').value.trim(), Files:m.files});
    if(r.ok){ close(); toast(T('پیام در راه است', 'The message is on its way')); }
  },
  reply:id => { const m = I.msg[id]; open('compose', {chan:m.ChannelID, from:m.ToRole, fixed:true, replyTo:id, kind:{task:'result', question:'answer'}[m.Kind] || 'question', urgent:'', files:[]}); },
  pickfiles:async () => { const r = await call('pick.files'); if(r.ok && r.value){ if(S.modal === 'task') return tasks.attach(r.value); S.m.files = [...new Set([...S.m.files, ...r.value])]; render(); } },
  unfile:i => { S.m.files.splice(i, 1); render(); },
  send:async () => {
    const m = S.m, c = I.chan[m.chan];
    if(!c){ m.bad = 'chan'; m.fixed = false; S.focus = 'c-chan'; return render(); }
    const r = await call('message.send', {ChannelID:c.ID, FromRole:sender(m, c).RoleID, Kind:m.kind, Urgent:!!m.urgent, Manual:true, Title:val('c-sub'), Body:$('c-body').value.trim(), ReplyTo:m.replyTo || '', Files:m.files});
    if(r.ok){ close(); toast(T('پیام در راه است', 'The message is on its way')); }
  },

  // wiz starts from a role, from the two projects of a line on the map, or from the page the user is on.
  wiz:(id, a, b) => {
    const near = a ? [a, b] : S.view === 'project' ? [S.project] : [], mine = a ? D.roles.filter(r => near.includes(r.ProjectID)) : D.roles;
    open('wiz', {near, to:''});
    const role = id || (S.view === 'role' ? S.role : '') || (mine.length === 1 ? mine[0].ID : '');
    if(role) DO.wizrole(role);
  },
  wizrole:id => {
    const m = S.m, here = projOf(id)?.ID;
    Object.assign(m, {role:id || '', step:id ? 2 : 1, to:'', q:'', open:m.near.includes(here) && m.near.find(x => x !== here) || ''});
    S.focus = 'find-mq'; render(); reveal();
  },
  wizopen:place => { S.m.open = S.m.open === place ? '' : place; render(); reveal(); },
  wizgo:async () => {
    const m = S.m, x = reach(m.role).find(x => x.id === m.to);
    if(m.to === 'link') return DO.mkinvite();
    if(!x) return;
    if(x.chan) return DO.compose(x.chan.ID);
    if(x.ask) return x.ask.Here ? DO.askcancel(x.ask.ID) : open('askin', OPEN.askin(x.ask.ID));
    if(!x.role) return DO.asknew(m.role, x.id);
    const r = await call(x.invited ? 'channel.openOwn' : 'channel.open', {A:m.role, B:x.id});
    if(!r.ok) return;
    S.project = I.role[m.role].ProjectID;
    await load(); showChannel(r.value.ID); toast(T('کانال ساخته شد', 'The channel is open'));
  },
  pair:async (a, b) => {
    if(!(await call('channel.open', {A:a, B:b})).ok) return;
    if(S.modal) close();
    await load(); toast(T('کانال ساخته شد', 'The channel is open'));
  },
  share:(k, id) => { open('share', {id, link:null, here:'', to:[]}); S.focus = 'sh-to'; render(); },
  shareway:way => { S.m.way = way; S.m.link = null; S.m.q = ''; S.focus = way ? '' : 'sh-to'; render(); },
  offershare:async () => {
    const m = S.m, ws = !!I.ws[m.id];
    if(!m.to.length){ m.bad = 1; S.focus = 'sh-to'; return render(); }
    if(!(await call('share.offer', {WorkspaceID:ws ? m.id : '', ProjectID:ws ? '' : m.id, Peers:m.to})).ok) return;
    m.to = []; render();
    toast(T('دعوت رفت. با قبول آن‌ها مشترک می‌شود', 'The invite is out. It is shared once they accept'));
  },
  unoffer:id => call('share.cancel', {ID:id}),
  answershare:async yes => {
    if(!(await call('share.answer', {ID:S.m.id, Yes:!!yes})).ok) return;
    close(); if(yes) toast(T('قبول شد. همین که کندوی او روشن باشد می‌آید', 'Accepted. It comes as soon as their Kandoo is on'));
  },
  mkshare:async () => {
    const m = S.m;
    m.before = new Set(D.Shares.map(s => s.ID));
    const r = await call('share.new', {WorkspaceID:I.ws[m.id] ? m.id : '', ProjectID:I.ws[m.id] ? '' : m.id, Here:!!m.here});
    if(r.ok){ m.link = r.value; render(); }
  },
  endshare:async () => { const who = I.share[S.m.id]?.PeerID; if((await call('share.end', {ID:S.m.id})).ok){ close(); await leftover(who); } },
  guests:async () => { const r = await call('net.guests'); if(r.ok) open('guests', {list:r.value, q:''}); },
  askrevoke:login => open('revoke', {...S.m.list.find(g => g.Login === login), back:true}),
  revoke:async () => { const {Login, back} = S.m; if(!(await call('net.revoke', {Login})).ok) return; close(); toast(T('دسترسی برداشته شد', 'The access is gone')); if(back) await DO.guests(); },
  remote:id => { const a = asking(id).map(r => link(r.ID, id).ask).find(a => a && !a.Here); return a ? open('askin', OPEN.askin(a.ID)) : open('remote', {id}); },
  asknew:async (role, remote) => {
    if(!(await call('ask.new', {RoleID:role, RemoteID:remote})).ok) return;
    if(S.modal) close();
    toast(T('درخواست رفت. با قبول او کانال باز می‌شود', 'The request is out. The channel opens on their yes'));
  },
  askcancel:id => call('ask.cancel', {ID:id}),
  askno:async () => { if((await call('ask.decline', {ID:S.m.id})).ok) close(); },
  askyes:async () => {
    const r = await call('ask.accept', {ID:S.m.id, Side:S.m.side});
    if(!r.ok) return;
    await load(); showChannel(r.value.ID); toast(T('کانال ساخته شد', 'The channel is open'));
  },
  side:(k, v) => { S.m.side[k] = parse(v); render(); },
  mkinvite:async () => {
    const m = S.m;
    m.side = null;
    await sideFor(m, m.role);
    if(!m.side) return;
    m.before = new Set(D.Channels.map(c => c.ID));
    const r = await call('invite.new', {Side:m.side, FileCapMB:m.cap, Here:!!m.here});
    if(r.ok){ m.link = r.value; m.step = 3; render(); }
  },
  copylink:async () => { if((await call('copy', {Text:S.m.link.Link})).ok) toast(T('کپی شد', 'Copied')); },
  readinvite:() => readInvite(val('i-link')), inviterole:async id => { await sideFor(S.m, id); render(); },
  acceptinvite:async () => {
    const m = S.m; m.waiting = true; render();
    const r = await call('invite.accept', {Link:m.link, Side:m.side});
    m.waiting = false;
    if(!r.ok) return render();
    if(S.ob){ await welcomed(); S.ob = null; }
    await load();
    if(!m.info.Space){
      if(S.m === m) showChannel(r.value.ID);
      return toast(T('کانال ساخته شد', 'The channel is open'));
    }
    if(S.m === m && r.value.WorkspaceID) show('ws', {ws:r.value.WorkspaceID, wsTab:'map'}); else if(S.m === m) DO.project(r.value.ProjectID);
    if(r.value.WorkspaceID) spread(r.value.WorkspaceID);
    render();
    toast(T('اضافه شد. پروژه را باز کن و نقش خودت را بساز', 'Added. Open the project and add your role'));
  },

  chanprefs:id => open('chanprefs', {id, role:ofProject(I.chan[id])}), chside:(k, v) => setSide({[k]:parse(v)}), autokind:k => setSide({AutoKinds:toggle(mySide().AutoKinds, k)}),
  access:yes => call('channel.accessAnswer', {ID:S.m.id, Yes:!!yes}), capanswer:yes => call('channel.capAnswer', {ID:S.m.id, Yes:!!yes}),
  closechan:async () => { const who = I.chan[S.m.id]?.PeerID; if((await call('channel.close', {ID:S.m.id, Drop:!!S.m.drop})).ok){ close(); await leftover(who); } },
  block:async (id, yes) => { if((await call('peer.block', {ID:id, Blocked:!!yes})).ok){ if(S.modal) close(); if(yes) await leftover(id); } },
  chanstore:async (id, store) => { if((await call('channel.store', {ID:id, StoreID:store})).ok && S.modal) close(); },
  snz:async (k, scope) => { if((await call('snooze', {Scope:scope, Until:until(k)})).ok && S.modal === 'snooze') close(); },
  unsnooze:async scope => { if((await call('snooze', {Scope:scope, Until:NEVER})).ok && S.modal === 'snooze') close(); },
  snooze1:() => call('snooze', {Scope:'all', Until:until('1')}),

  mkws:async () => {
    const r = await call('workspace.add', {Name:val('nw-name'), Note:''});
    if(!r.ok) return S.focus = 'nw-name';
    await load(); show('ws', {ws:r.value.ID, wsTab:'map'}); spread(r.value.ID);
  },
  mkproj:async () => {
    const r = await call('project.add', {Name:val('np-name'), WorkspaceID:S.m.ws});
    if(!r.ok) return S.focus = 'np-name';
    await load(); DO.project(r.value.ID);
  },
  move:(id, ws) => move([id], ws),
  moved:async keep => { if((await call('project.move', {...S.m.args, Keep:!!keep})).ok) close(); },
  wsset:(k, v) => setSpace({[k]:parse(v)}), projset:(k, v) => setProject({[k]:parse(v)}),
  rmws:async () => { if((await call('workspace.remove', {ID:S.ws})).ok) show('all'); }, rmproj:async () => { if((await call('project.remove', {ID:S.project})).ok) show('all'); },

  roleset:(k, v) => setRole({[k]:parse(v)}),
  roleagent:a => {
    const r = I.role[S.role], now = toggle(r.Agents, a);
    if(!now.length) return toast(T('دست‌کم یک ایجنت باید بماند', 'At least one agent has to stay'), true);
    return setRole({Agents:now, DefaultAgent:now.includes(r.DefaultAgent) ? r.DefaultAgent : now[0]});
  },
  savecard:async () => { if((await call('role.card', {ID:S.role, Card:$('card').value.trim()})).ok){ S.cardEdit = false; await load(); } },
  cardok:() => call('role.card', {ID:S.role, Card:I.role[S.role].CardNew}), cardno:() => call('role.cardReject', {ID:S.role}), reinstall:() => call('role.install', {ID:S.role}),
  cardwrite:() => call('role.cardWrite', {ID:S.role}), signin:(a, home) => call('agent.signIn', {Agent:a, Home:home}),
  // skill shows what is new for one role or for all, once for those who have the same old text.
  skill:async id => {
    const roles = oldSkills().filter(r => !id || r.ID === id), got = await Promise.all(roles.map(r => call('role.skill', {ID:r.ID}))), diffs = {};
    if(!roles.length || !got.every(r => r.ok)) return;
    got.forEach(({value:v}, i) => (diffs[v.Old] ||= {...v, roles:[]}).roles.push(roles[i].Name));
    open('skill', {ids:roles.map(r => r.ID), diffs:Object.values(diffs)});
  },
  skillinstall:async () => {
    const ids = S.modal === 'skill' ? S.m.ids : oldSkills().map(r => r.ID);
    for(const ID of ids) if(!(await call('role.skillInstall', {ID})).ok) return;
    if(S.modal === 'skill') close();
    toast(T('نصب شد. ایجنت در سشن بعدی‌اش آن را می‌خواند.', 'Installed. The agent reads it in its next session.'));
  },
  rmrole:async () => { const r = await call('role.undelivered', {ID:S.role}); if(r.ok) open('rmrole', {left:r.value}); },
  rmrolego:async () => { const p = I.role[S.role].ProjectID; if((await call('role.remove', {ID:S.role})).ok) showTab(p, 'role'); },

  repo:(k, v) => setRepo({[k]:k === 'Every' ? Number(v) : parse(v)}),
  repofind:async () => { const r = await call('repo.find', {RoleID:S.role}); if(!r.ok) return; if(r.value) setRepo({URL:r.value}); else toast(T('این پوشه ریپویی با آدرس ندارد', 'This folder has no repository with an address'), true); },
  repotest:() => { let r; return afterChange('repo', call('repo.check', {RoleID:S.role}, true).then(x => r = x), '').then(ok => { if(ok){ S.msg.repo = {text:T('جواب داد. آخرین خبر: ', 'It answers. Latest: ') + (r.value?.Title || r.value?.Ref || '—')}; render(); } }); },
  repotoken:off => afterChange('repo', call('repo.token', {RoleID:S.role, Token:off ? '' : val('r-tok')}, true), off ? T('توکن پاک شد', 'The token is gone') : T('ذخیره شد', 'Saved')).then(() => wipeField('r-tok')),
  gittoken:(k, off) => afterChange('git-' + k, call('git.token', {Service:k, Token:off ? '' : val('g-' + k)}, true), off ? T('توکن پاک شد', 'The token is gone') : T('درست است و ذخیره شد', 'Works, saved')).then(ok => ok && wipeField('g-' + k)),
  gittest:k => afterChange('git-' + k, call('git.check', {Service:k}, true), GITS[k] + T(' جواب داد', ' answers')),
  tstoken:off => afterChange('ts', call('net.token', {Token:off ? '' : val('ts-tok')}, true), off ? T('توکن پاک شد', 'The token is gone') : T('درست است و ذخیره شد', 'Works, saved')).then(ok => ok && wipeField('ts-tok')),

  setting:(k, v) => call('setting', {Key:k, Value:v}),
  phoneanswer:(id, yes) => call('phone.answer', {ID:id, Yes:!!yes}), phoneremove:id => call('phone.remove', {ID:id}),
  boardseen:async p => { if((await call('setting', {Key:'boards_seen', Value:seenNow(p)})).ok) close(); },
  aside:id => { const off = !isAside(id); if(off) spread('aside'); return call('setting', {Key:'aside', Value:JSON.stringify(off ? [...I.aside, id] : [...I.aside].filter(x => x !== id))}); },
  asideall:() => show('prefs', {prefTab:'jobs', asideOnly:'1', asideq:'', asideMax:0}),
  sidemore:key => { S.sideMore[key] = (S.sideMore[key] || FEW) + 20; render(); },
  asideopen:() => DO.fold('aside'),
  savename:async () => { if((await call('profile.set', {Name:val('pname')})).ok){ S.editName = false; await load(); } },
  adddev:async () => { const m = {}; open('adddev', m); const r = await call('device.link'); if(r.ok){ m.link = r.value; render(); } else if(S.m === m) close(); },
  join:async () => {
    if(!(await call('device.join', {Link:val('j-link')})).ok) return;
    await welcomed();
    S.ob = null; close(); toast(T('این مک وصل شد. صندوقت تا چند لحظهٔ دیگر اینجاست', 'This Mac is joined. Your mailbox is here in a moment'));
  },
  rmdev:async () => { if((await call('device.remove', {ID:S.m.id})).ok) close(); },
  editstore:id => open('store', {id, kind:I.store[id]?.Kind || 'r2', keep:I.store[id]?.Keep ? 1 : ''}),
  savestore:async () => {
    const m = S.m, r = await call('store.put', {Store:{ID:m.id || '', Kind:m.kind, Name:val('s-name'), Endpoint:val('s-end'), Admin:val('s-admin'), Bucket:val('s-bucket'), KeyID:val('s-key'), Keep:!!m.keep}, Secret:val('s-secret')});
    if(r.ok){ close(); toast(T('آزمایش شد و کار می‌کند', 'Tested, it works')); }
  },
  movestore:async () => {
    const {id, to, drop} = S.m, {chans, photos} = inSpace(id), from = I.store[id]?.Name, into = I.store[to]?.Name;
    S.moving = {from:id, to, all:chans.length + photos.length}; close();
    const r = await call('store.move', {From:id, To:to, Remove:!!drop}, true);
    S.moving = null; render();
    if(!r.ok) toast(T('انتقال کامل نشد. چیزی گم نشده؛ دوباره بزن تا ادامه بدهد. ', 'The move did not finish. Nothing is lost; press again to go on. ') + r.text, true);
    else toast(T(`همه چیز به ${iso(into)} رفت. ${iso(from)} خالی است و می‌توانی ببندی‌اش`, `Everything is in ${iso(into)} now. ${iso(from)} is empty and can be closed`));
  },
  rmstore:async () => { if((await call('store.remove', {ID:S.m.id})).ok) close(); },
  spacesel:k => { S.m.sel[k] = !S.m.sel[k]; render(); },
  purge:async () => { const ids = spacePicked(S.m), r = await call('message.wipe', {IDs:ids}); if(r.ok){ S.msg.purge = {text:t('purgeDone', fa(ids.length))}; close(); } },

  test:on => call('test.set', {On:!!on}), testreset:async () => { const r = await call('test.reset'); note('test', r, t('testDone')); close(); },
  logs:async bad => {
    if(S.prefTab !== 'logs') S.msg = {};
    S.prefTab = 'logs'; S.logBad = bad || '';
    const r = await call('logs.read', {Trouble:!!bad});
    if(r.ok) S.logs = r.value;
    render();
  },
  logcopy:async () => { if((await call('copy', {Text:S.logs.map(l => `${l.At} ${l.Level} ${l.Text}`).reverse().join('\n')})).ok) toast(T('کپی شد', 'Copied')); },
  logsave:async () => { const r = await call('logs.save', {Trouble:!!S.logBad}); if(r.ok && r.value){ S.msg.logs = {text:t('reportMade', r.value)}; render(); } },
  report:async () => { const r = await call('report.make'); if(r.ok && r.value){ S.msg.report = {text:t('reportMade', r.value)}; render(); } },
  backup:async () => {
    if(val('b-pw') !== val('b-pw2')) return toast(T('دو رمز یکی نیستند', 'The two passwords differ'), true);
    const r = await call('backup.make', {Password:$('b-pw').value});
    if(r.ok){ if(r.value) S.msg.backup = {text:t('backupMade', r.value)}; close(); }
  },
  restore:async () => { const r = await call('backup.restore', {Password:$('b-pw').value}); if(r.ok && r.value){ show('all'); toast(T('پشتیبان برگشت', 'The backup is back')); } },
  logout:async wipe => { if((await call('logout', {Wipe:!!wipe})).ok){ S.ob = null; show('all'); } },
  accessask:async only => {
    if(S.asking) return;
    try {
      for(const {Kind, State} of S.access) if(only ? Kind === only : State === 'unasked'){ S.asking = Kind; render(); await go('AskAccess', Kind); await access(); }
    } catch(e){ toast(T('نشد: ', 'Did not work: ') + (e?.message || e), true); }
    S.asking = ''; render();
  },
  accessopen:k => go('OpenAccess', k).catch(e => toast(T('نشد: ', 'Did not work: ') + (e?.message || e), true)),
  updcheck:() => afterChange('update', call('update.check', {}, true), t('updLatest')), updinstall:async () => { fetching(0, 0); await call('update.install'); S.dl = null; await load(); }, updrestart:() => call('update.restart'),

  folder:i => { const f = area().folders[i]; f.on = !f.on; render(); }, folderagent:(i, a) => { const f = area().folders[i]; f.use = toggle(f.use, a); render(); },
  pickfolder:async () => {
    const m = area(), r = await call('pick.folder');
    if(!r.ok || !r.value) return;
    if(D.roles.some(x => !x.DeviceID && x.Folder === r.value)) return toast(T('این پوشه از قبل صندوق دارد', 'This folder has a mailbox already'), true);
    let f = m.folders.find(f => f.Path === r.value);
    if(!f) m.folders.unshift(f = {Path:r.value, Agents:[], use:[m.agent]});
    f.on = f.added = true; render();
  },
  addroles:async () => { if(await addFolders(S.m)) close(); },
  ob:n => {
    const m = S.ob, mine = D.Projects.find(p => !p.DeviceID);
    m.step = Number(n);
    if(m.step === 3 && mine){ m.step = 4; m.project ||= mine.ID; } // the first run broke off after the project
    if(m.step === 4) loadFolders(m);
    render();
  },
  obproj:async () => {
    const m = S.ob, ws = val('ob-ws'), name = val('ob-proj');
    if(!ws || !name){ S.focus = ws ? 'ob-proj' : 'ob-ws'; return toast(sentence({Code:'invalid'}), true); }
    const w = await call('workspace.add', {Name:ws, Note:''});
    if(!w.ok) return;
    const p = await call('project.add', {Name:name, WorkspaceID:w.value.ID});
    if(!p.ok) return;
    m.project = p.value.ID; spread(w.value.ID);
    DO.ob(4);
  },
  obname:async () => { if((await call('profile.set', {Name:val('ob-name')})).ok) DO.ob(3); },
  obroles:async () => { if(await addFolders(S.ob)) DO.ob(5); else render(); },
  obdone:async next => { await welcomed(); S.ob = null; await load(); show(D.Projects[0] && next ? 'project' : 'all', {project:D.Projects[0]?.ID || ''}); if(next === 'wiz') DO.wiz(); if(next === 'invite') open('invite', {}); },
};
const speech = speaking({call, go, open, render, load, toast});
const chat = chatting({call, render, toast, open, close, install:speech.ask, pop:SIDE, make:text => DO.newtask('', '', text)});
const starter = starting({call, toast, show:() => S.modal === 'run' ? render() : open('run'), leave:() => { if(S.modal === 'run') close(); }});
const tasks = tasking({call, render, toast, open, close, show, setRole, run:starter.run});
const terminal = screens({call, toast, render, gone:() => { if(S.modal === 'screen') close(); }});
const pick = picking({call, render});
const phone = calls({call, go, render, toast, show, quiet:chat.quiet, clicked});
const help = helping({call, render});
const desks = desking({render, go, toast, show:(view, id) => DO[view]?.(id)});
widths({call, render});
Object.assign(DO, starter, terminal, choosing(call), chat.DO, phone.DO, speech.DO, tasks.DO, pick.DO, help.DO, desks.DO);
dictation({call, toast, install:speech.ask});
// leftover offers to take the Tailscale access away once nothing with a person is open.
async function leftover(id){
  if(!id || !D.Net.Token) return;
  const r = await call('net.guests', {}, true), g = r.value?.find(g => g.PeerID === id && !g.Open);
  if(!S.modal && (g || r.code === 'ts_token')) open('revoke', g || {lost:true, Name:I.peer[id]?.Name});
}
const area = () => S.modal ? S.m : S.ob;
const wipeField = id => { const x = $(id); if(x) x.value = ''; };

const SAVE = { // fields that save when the user leaves them
  ws:(k, v) => setSpace({[k]:k === 'FileCapMB' ? whole(v) : v.trim()}), proj:(k, v) => setProject({[k]:k === 'FileCapMB' ? v.trim() ? whole(v) : null : v.trim()}),
  role:(k, v) => setRole({[k]:v.trim()}), repo:(k, v) => setRepo({[k]:v.trim()}), side:(k, v) => setSide({[k]:whole(v)}),
  cap:(_, v) => call('channel.cap', {ID:S.m.id, MB:whole(v)}), device:(_, v) => call('setting', {Key:'device_name', Value:v.trim()}),
};
const CHANGE = {roleHome:v => setRole({Home:v}), folderHome:(v, i) => { const f = area().folders[i]; (f.home ||= {})[first(f)] = v; render(); },
  moveTo:v => move([S.project], v), chanStore:v => call('channel.store', {ID:S.m.id, StoreID:v}), lookStore:v => { S.m.store = v; render(); },
  taskProj:v => { Object.assign(S.m, {...tasks.typed(), proj:v, role:undefined, after:''}); render(); }, taskAfter:v => { Object.assign(S.m, {...tasks.typed(), after:v}); render(); },
  speechPack:v => { S.m.pack = v; render(); }, heardAs:(v, id) => v && DO.chear(id, v)};

// What was started and is not done yet, so that a second click does not do it
// twice. Not kept on the button: a new page brings a new one.
const running = new Map();
const workOf = el => [el.dataset.a, S.serial, S.project, S.role].join(' ');
const showBusy = () => [document, phone.page()?.doc].forEach(d => d?.querySelectorAll('[data-a]').forEach(x => x.classList.toggle('busy', !!running.get(workOf(x)))));

// AWAY are the clicks that lead to another page. In a window of its own they go to the main one.
const AWAY = new Set(['go', 'prefs', 'sysview', 'project', 'role', 'rolecard', 'ws', 'projchans', 'gochan', 'gomsg', 'gojob', 'jobprefs', 'asideall', 'chat', 'winback', 'setup', 'remote', 'share', 'wiz']);
async function clicked(e){
  // What was pressed is read first: with the menu closed, its button may stand for something else. A click beside the menu only closes it.
  const el = e.target.closest('[data-a]'), a = el?.dataset.a, key = el && workOf(el), inMenu = el?.matches('#ctx *');
  if(menu.shut() && !inMenu) return;
  if(e.target.dataset?.close) return close();
  if(!el){ if(S.nodeMenu){ S.nodeMenu = null; render(); } return; }
  if(running.has(key)) return;
  const [name, ...args] = a.split('|');
  if(PART && AWAY.has(name) && !(name === 'gojob' && PART.w === 'jobs:' + I.job[args[0]]?.ProjectID)){ if(S.modal) close(); return go('ShowWindow', 'do:' + a); }
  const work = DO[name]?.(...args);
  if(!(work instanceof Promise)) return;
  running.set(key, false);
  const slow = setTimeout(() => { running.set(key, true); showBusy(); }, 150); // only what takes a moment shows it
  try { await work; } finally { clearTimeout(slow); running.delete(key); showBusy(); if(S.focus) render(); }
}
document.addEventListener('click', clicked);
const thing = id => I.ws[id] || I.proj[id] || I.role[id];
// square cuts the middle out of a picture. What it draws has no place or date of the photo in it.
function square(pic, side){
  const c = document.createElement('canvas'), n = Math.min(pic.width, pic.height), to = Math.min(side, n);
  c.width = c.height = to;
  const g = c.getContext('2d');
  g.fillStyle = '#fff'; g.fillRect(0, 0, to, to); g.imageSmoothingQuality = 'high';
  g.drawImage(pic, (pic.width - n) / 2, (pic.height - n) / 2, n, n, 0, 0, to, to);
  return c.toDataURL('image/jpeg', .88);
}
let picker; // not on the page, where a redraw would take it away while the user looks for the file
async function setPhoto(file, store){
  const m = S.m;
  if(!file || m.sending) return;
  let pic;
  try { pic = await createImageBitmap(file); } catch { return toast(T('این فایل عکسی نیست که خوانده شود', 'This file is not a picture that can be read'), true); }
  const large = square(pic, 1024);
  m.sending = true; toast(T('در حال فرستادن عکس به فضای تو', 'Sending the picture to your space'));
  const r = await call('avatar.photo', {ID:m.id, StoreID:store, Small:square(pic, 96), Large:large});
  m.sending = false;
  if(!r.ok) return;
  m.large = large; m.lost = null;
  toast(T('عکس گذاشته شد', 'The picture is set'));
  render();
}
document.addEventListener('change', async e => {
  const d = e.target.dataset || {};
  if(d.change) await CHANGE[d.change](e.target.value, d.folder);
  else if(d.save){
    const el = e.target, old = el.defaultValue, [name, k] = d.save.split('|');
    el.defaultValue = el.value;
    const r = await SAVE[name](k, el.value);
    if(r?.ok === false && el.isConnected) el.value = el.defaultValue = old;
  } else return;
  last.page = last.modal = undefined; // what could not be saved goes back to what it was
  load();
});
document.addEventListener('input', e => {
  const live = e.target.dataset?.live;
  if(live === 'q'){ S.q = e.target.value; render(); }
  if(live === 'pick') pick.typed(e.target);
  if(live === 'help') help.typed(e.target.value);
  if(live === 'archq') tasks.find(e.target.value);
  if(live === 'rq'){ S.rq = e.target.value; render(); }
  if(live === 'wakeq'){ S.wakeq = e.target.value; S.wakeMax = 0; render(); }
  if(live === 'sideq'){ S.sideq = e.target.value; render(); }
  if(live === 'cmdq'){ S.cmdq = e.target.value; S.cmdMax = 0; render(); }
  if(live === 'asideq'){ S.asideq = e.target.value; S.asideMax = 0; render(); }
  if(live === 'spq'){ S.spq = e.target.value; render(); }
  if(live === 'mq'){ const m = area(); m.q = e.target.value; m.at = 0; render(); }
  if(e.target.dataset?.folder && !e.target.dataset.change) area().folders[e.target.dataset.folder].name = e.target.value;
});

// By the place of the key, because on a Persian keyboard it types something else.
const ZOOM = {Equal:.1, NumpadAdd:.1, Minus:-.1, NumpadSubtract:-.1, Digit0:0, Numpad0:0};
function zoom(to){
  S.zoom = to ? Math.min(2, Math.max(.5, Math.round(to * 10) / 10)) : 1;
  go('Zoom', S.zoom);
  call('setting', {Key:'zoom', Value:String(S.zoom)});
}
document.addEventListener('keydown', e => {
  if(!D) return;
  // On a Persian keyboard ⌘K may come as ⌘ن, so the place of the key counts then.
  const cmd = e.metaKey || e.ctrlKey, key = /^[^\x00-\x7f]$/.test(e.key) ? {KeyK:'k', KeyN:'n', Comma:','}[e.code] || e.key : e.key.toLowerCase(), typing = e.target.matches?.('input,textarea,select');
  if(e.key === 'Escape'){
    if(S.sideq && e.target.id === 'find-sideq'){ S.sideq = ''; render(); } else if(menu.shut(true)); else if(maps.letGo()); else if(tasks.letGo()); else if(S.modal) close(); else if(S.no) keep(); else if(pick.back()); else if(help.back() || phone.back() || chat.back() || tasks.back()); else if(S.nodeMenu){ S.nodeMenu = null; render(); } else if(S.q || S.qOpen){ S.q = ''; S.qOpen = false; render(); } else if(POP) go('HidePopover'); else help.back(true);
    return;
  }
  const step = cmd && !SIDE && ZOOM[e.code];
  if(step !== undefined && step !== false){ e.preventDefault(); return zoom(step && S.zoom + step); }
  if(cmd && !POP && !S.ob && (PART ? ['n'] : ['k', 'n', ',']).includes(key)){
    e.preventDefault();
    if(key === 'k') open('palette', OPEN.palette()); else if(key === 'n') DO.compose(); else show('prefs');
    return;
  }
  // An open dialog may hold something that was just written, so it stays.
  const main = e.metaKey && !e.ctrlKey && !e.altKey && !e.shiftKey && !SIDE && !S.ob && MAINS[/^Digit([1-9])$/.exec(e.code)?.[1] - 1];
  if(main){ e.preventDefault(); if(!S.modal) DO.go(main); return; }
  if(menu.key(e) || pick.key(e)) return;
  if(e.key === 'Enter' && e.target.dataset?.enter && !e.isComposing) return document.querySelector(`[data-a="${e.target.dataset.enter}"]`)?.click();
  if(S.modal){
    if(e.key === 'Tab') return trap(e);
    if(S.modal === 'palette' && ['ArrowDown', 'ArrowUp', 'Enter'].includes(e.key)){
      e.preventDefault();
      const hits = paletteHits(), at = S.m.at || 0;
      if(e.key === 'Enter'){ const [name, ...args] = (hits[at]?.[2] || 'close').split('|'); if(hits[at]){ S.modal = null; DO[name](...args); } }
      else { S.m.at = Math.max(0, Math.min(hits.length - 1, at + (e.key === 'ArrowDown' ? 1 : -1))); render(); }
    } else if(e.key === 'Enter' && e.target.matches?.('input')) $('modal').querySelector('.btn.pri:not(:disabled)')?.click();
    return;
  }
  if(typing || cmd || e.altKey || S.ob) return;
  if(['?', '؟'].includes(e.key)) return open('keys');
  if(!POP && tasks.key(e)) return;
  const at = e.target.dataset?.a || '', onRow = !at || /^(sel|open\|msg)\|/.test(at) || POP && !/^(ok|no)\|/.test(at) && !e.target.matches('button');
  const list = POP ? pending().map(m => m.ID) : PART && !WHOLE ? [S.sel].filter(Boolean) : ['all', 'pending'].includes(S.view) || S.view === 'ws' && S.wsTab === 'in' || onDesk() && !e.target.closest?.('.win:not(.msg)') ? S.list : [];
  if(!list.length) return;
  if(e.key === 'ArrowDown' || e.key === 'ArrowUp'){
    e.preventDefault();
    const i = list.indexOf(S.sel);
    const to = list[Math.max(0, Math.min(list.length - 1, i + (e.key === 'ArrowDown' ? 1 : -1)))]; S.scroll = true;
    if(onDesk()) put('msg:' + to); else S.sel = to;
    if(onRow && at) document.activeElement.blur();
    return render();
  }
  if(!onRow || !['Enter', 'Backspace', 'Delete'].includes(e.key)) return;
  const m = I.msg[S.sel] || (I.thread[S.sel] || []).find(needsMe);
  if(m && needsMe(m) && !I.wait[m.ID]){ e.preventDefault(); if(e.key === 'Enter') decide(true, m.ID); else if($('why-' + m.ID)) $('why-' + m.ID).focus(); else DO.no(m.ID); }
});
// While ⌘ is held for a moment the sidebar shows the keys of its pages. A quick ⌘C shows nothing.
let held;
const letCmd = () => { clearTimeout(held); delete document.documentElement.dataset.cmd; };
document.addEventListener('keydown', e => { clearTimeout(held); if(e.key === 'Meta' && !SIDE && !S.modal) held = setTimeout(() => document.documentElement.dataset.cmd = 1, 300); });
document.addEventListener('keyup', e => e.key === 'Meta' && letCmd());
window.addEventListener('blur', letCmd);
function trap(e){
  const all = [...$('modal').querySelectorAll('button:not(:disabled),input,textarea,select')].filter(x => x.offsetParent);
  const i = all.indexOf(document.activeElement), next = e.shiftKey ? i <= 0 ? all.length - 1 : -1 : i === all.length - 1 || i < 0 ? 0 : -1;
  if(next >= 0 && all[next]){ e.preventDefault(); all[next].focus(); }
}

/* ---------- moving a project by hand ---------- */
let drag = null;
const target = e => e.target.closest?.('[data-drop]');
document.addEventListener('dragstart', e => { drag = e.target.closest?.('[data-drag]')?.dataset.drag; if(drag){ e.dataTransfer.effectAllowed = 'move'; e.dataTransfer.setData('text/plain', drag); } });
document.addEventListener('dragend', () => { drag = null; document.querySelectorAll('.drop').forEach(x => x.classList.remove('drop')); });
document.addEventListener('dragover', e => { const x = target(e); if(x && drag){ e.preventDefault(); x.classList.add('drop'); } });
document.addEventListener('dragleave', e => target(e)?.classList.remove('drop'));
document.addEventListener('drop', e => {
  e.preventDefault();
  const x = target(e), id = drag; drag = null;
  if(x && id && (I.proj[id].WorkspaceID || '') !== x.dataset.drop){ x.classList.remove('drop'); move([id], x.dataset.drop); }
});

/* ---------- the cards of a map, moved and joined by hand ---------- */
const FULL = () => T('بین این دو دیگر جایی برای کانال تازه نیست', 'There is no room for another channel between these two');
function joinCards(from, to){
  const pairs = joins(from, to);
  if(I.proj[from]) pairs.length ? DO.link(from, to) : toast(T('این دو پروژه از قبل وصل‌اند', 'These two are linked already'));
  else if(pairs.length === 1) (I.remote[pairs[0][1]] ? DO.asknew : DO.pair)(...pairs[0]);
  else if(pairs.length) open('pair', {pairs});
  else toast(FULL());
}
// While a card is in the hand only its map is drawn, without any motion.
function drawMap(){
  const el = document.querySelector('.map:not([data-gone])'), it = S.view === 'ws' ? I.ws[S.ws] : I.proj[S.project];
  if(!el || !it) return;
  const now = document.createElement('template');
  now.innerHTML = (S.view === 'ws' ? wsMap : projMap)(it);
  morph(el, now.content.querySelector('.map')?.innerHTML || '');
  play(false);
}
const maps = moving({call, render, draw:drawMap, pairs:joins, join:joinCards});
Object.assign(DO, maps.DO);
const menu = menuing({call, render, toast});
Object.assign(DO, menu.DO);

/* ---------- start ---------- */
if(POP) document.documentElement.classList.add('popover');
if(PART){ Object.assign(S, {view:PART.view, [PART.view]:PART.at, pTab:PART.tab || 'role'}); if(kindOf(PART.w) === 'job') S.job = idOf(PART.w); if(!WHOLE) put(PART.w); }
Events.On('changed', load);
// The updater says by itself how far the download is, also when Kandoo started it on its own.
const fetching = (got, size) => { S.dl = {got, size}; if(!SIDE && S.view === 'prefs') render(); };
Events.On('wails:updater:download-started', () => fetching(0, 0));
Events.On('wails:updater:download-progress', e => { const p = [].concat(e.data)[0]; fetching(p.written, p.total); });
Events.On('dropped', e => SIDE || (S.modal === 'task' ? tasks : chat).dropped([].concat(e.data)[0]));
document.addEventListener('paste', e => { if(S.modal === 'task' && tasks.pasted(e.clipboardData)) e.preventDefault(); });
// Wails finds what lies under a held file by the points of the window, and a zoomed page has others. Go takes only whole ones.
if(window._wails) for(const [name, at] of [['handleDragOver', 0], ['handlePlatformFileDrop', 1]]){
  const was = _wails[name];
  _wails[name] = (...a) => { for(const i of [at, at + 1]) a[i] = Math.round(a[i] / (S.zoom || 1)); return was?.(...a); };
}
Events.On('page', e => { if(!SIDE && D && !S.ob){ const p = [].concat(e.data)[0]; if(p?.startsWith('do:')){ const [name, ...args] = p.slice(3).split('|'); if(AWAY.has(name)) DO[name](...args); } else if(I.msg[p]) DO.gomsg(p); else if(p?.startsWith('no:')){ const m = I.msg[p.slice(3)]; if(m && needsMe(m)){ show('pending', {sel:m.ID, scroll:true}); DO.no(m.ID); } else show('pending'); } else if(p?.startsWith('chat:')){ show('chats'); DO.chat(p.slice(5)); } else if(p?.startsWith('job:')) DO.gojob(p.slice(4)); else if(p?.startsWith('role:')) DO.role(p.slice(5)); else if(p?.startsWith('screen:')){ show('pending'); open('screen', {id:p.slice(7)}); } else if(p === 'update') DO.prefs('gen'); else if(p === 'speech') DO.prefs('speech'); else if(p) show(p); } });
setInterval(() => document.hidden || render(), 60000); // “yesterday” and a snooze end by themselves
document.addEventListener('visibilitychange', () => document.hidden || load());
if(!SIDE) window.addEventListener('focus', () => D && S.view === 'prefs' && access());
load();
if(!SIDE) import('./splash.js').then(s => s.splash({busy:() => !D || D.Syncing, urgent:() => D && ringing(), word:() => T('در حال همگام‌سازی…', 'Syncing…')}));
