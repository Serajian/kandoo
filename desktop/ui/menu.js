// The menu of a right click. It comes from the thing under the hand, not from the page, so a thing has the same menu everywhere.
// Where the user writes, and on text that is selected, the Mac shows its own menu with copy and paste.
import {PART, WHOLE, POP, D, I, S, T, t, esc, chTitle, isAside, names, ownRoles, projOf, threadOf} from './data.js';
import {acts as steps} from './views.js';
import {acts, rest} from './tasks.js';
import {C, roomName, said} from './chat.js';
import {idOf, isOpen, kindOf, onDesk} from './desk.js';

// What a button leads to, by the name of what it does.
const LEADS = {sel:'msg', gomsg:'msg', project:'project', projchans:'project', role:'role', rolecard:'role', ws:'ws', job:'job', gojob:'job', chat:'person', gochan:'chan', chan:'chan', remote:'far', fold:'any', look:'any'};
const WINDOW = {msg:'msg', set:'project', jobs:'project', card:'role', rset:'role', job:'job'};
const placeOf = id => I.proj[id] ? 'project' : I.role[id] ? 'role' : I.ws[id] ? 'ws' : '';
const HAS = {msg:id => I.thread[id] || I.msg[id], project:id => I.proj[id], role:id => I.role[id], ws:id => I.ws[id], job:id => I.job[id], person:id => I.peer[id], chan:id => I.chan[id], far:id => I.remote[id]};
function under(el){
  for(let n = el; n; n = n.parentElement){
    const {a = '', win, msg} = n.dataset || {}, [name, x, y] = a.split('|');
    const [kind, id] = msg ? ['line', msg] : win ? [WINDOW[kindOf(win)], idOf(win)] : n.id === 'drawer' ? ['job', S.job] : a.startsWith('open|msg|') ? ['msg', y] : [LEADS[name] === 'any' ? placeOf(x) : LEADS[name], x];
    if(kind === 'line' || HAS[kind]?.(id)) return [kind, id, n];
  }
  const id = {project:S.project, role:S.role, ws:S.ws}[S.view];
  return id && !PART ? [S.view, id] : ['page', ''];
}

// offered are the buttons that a thing shows by itself, so the menu can do no more and no less. Those that need a word of the user, or approve something, stay there.
function offered(html, fits){
  const box = document.createElement('template'); box.innerHTML = html;
  return [...box.content.querySelectorAll('[data-a]:not(:disabled):not([aria-disabled="true"])')].filter(b => fits(b.dataset.a)).map(b => [b.ariaLabel || b.textContent.trim(), b.dataset.a]);
}
const MAC = () => T('باز کردن در پنجرهٔ جدای مک', 'Open in a window of the Mac'), BESIDE = () => T('باز کردن کنار بقیه', 'Open beside the others'), COPY = (what, id) => [T('کپی متن', 'Copy the text'), `copyof|${what}|${id}`];
const beside = w => onDesk() && (!PART || WHOLE) && !isOpen(w);
const there = (kind, id) => S.view === kind && S[kind] === id; // it is the page that is open
const mine = id => ownRoles().some(r => r.ID === id);
// Each gives the name of the thing and groups of [label, what it does].
export const MENU = {
  msg:id => {
    const th = threadOf(I.msg[id] || I.thread[id][0]), m = th.err || th.ask || th.last, c = I.chan[m.ChannelID], r = I.role[m.ToRole] || I.role[m.FromRole];
    return [th.root.Title, [[t('open'), (S.list || []).includes(th.id) && S.view !== 'pending' ? 'sel|' + th.id : 'gomsg|' + th.root.ID], beside('msg:' + th.id) && [BESIDE(), 'beside|' + th.id], r && [MAC(), 'apart|msg:' + th.id]],
      offered(steps(m), a => /^(reply|remind|reopen)\|/.test(a)),
      [r && S.role !== r.ID && [T('صفحهٔ نقش', 'Open the role'), 'role|' + r.ID], c && [T('کانال این پیام', 'The channel of this message'), 'gochan|' + c.ID], !th.root.Wiped && COPY('msg', th.root.ID)]];
  },
  project:id => {
    const p = I.proj[id], own = ownRoles(id);
    return [p.Name, [!there('project', id) && [t('open'), 'project|' + id], beside('jobs:' + id) && [T('کارهایش کنار بقیه', 'Its tasks beside the others'), 'putup|jobs:' + id], [MAC(), 'apart|page:' + id]],
      [own.length && [t('newMsg'), 'write|' + (own.length === 1 ? own[0].ID : '')], !p.DeviceID && [t('newTask'), `newtask|${id}|${own.length === 1 ? own[0].ID : ''}`]],
      [!p.DeviceID && [t('share'), 'share|project|' + id], [t('tabPrefs'), 'setup|' + id], isAside(id) ? [T('برگرداندن به فهرست', 'Back into the list'), 'aside|' + id] : [T('کنار گذاشتن پروژه', 'Set the project aside'), 'aside|' + id]]];
  },
  role:id => {
    const r = I.role[id];
    return [names(projOf(id)?.Name, r.Name), [!there('role', id) && [t('open'), 'role|' + id], beside('card:' + id) && [T('پروفایلش کنار بقیه', 'Its profile beside the others'), 'putup|card:' + id], [MAC(), 'apart|page:' + id]],
      [mine(id) && [t('newMsg'), 'write|' + id], [t('newTask'), `newtask|${r.ProjectID}|${id}`], [t('newChannel'), 'wiz|' + id]],
      [S.view !== 'project' && [T('صفحهٔ پروژه', 'Page of the project'), 'project|' + r.ProjectID], [t('tabPrefs'), 'setup|' + id], r.Folder && [T('کپی مسیر پوشه', 'Copy the path of the folder'), 'copyof|role|' + id]]];
  },
  ws:id => {
    const w = I.ws[id];
    return [w.Name, [!there('ws', id) && [t('open'), 'ws|' + id]], [!w.DeviceID && [t('share'), 'share|ws|' + id], [t('wsPrefs'), 'setup|' + id]]];
  },
  job:id => {
    const j = I.job[id], open = !['done', 'dropped'].includes(j.State) && !j.PeerID && !I.proj[j.ProjectID]?.DeviceID && !j.Loose;
    return [j.Title, [[t('open'), 'gojob|' + id], !j.Loose && !PART && [MAC(), 'apart|job:' + id]],
      j.Loose ? [] : offered(acts(j) + rest(j), a => a.split('|').includes(id) && !/^job(ask|ok)\|/.test(a)),
      [open && [T('ویرایش', 'Edit'), 'open|task|' + id], COPY('job', id)]];
  },
  person:id => [roomName(id), [[T('باز کردن گفتگو', 'Open the chat'), 'chat|' + id]]],
  chan:id => {
    const c = I.chan[id];
    return [chTitle(c), [[t('open'), 'gochan|' + id]], [c.Open && [t('newMsg'), 'compose|' + id], [t('chanPrefs'), 'chanprefs|' + id], [t('closeChan'), 'open|close|' + id]]];
  },
  far:id => [I.remote[id].Role, [[t('open'), 'remote|' + id], I.remote[id].shares.length && [t('newMsg'), 'write|' + id]]],
  line:(id, el) => { const m = C.all.find(m => m.ID === id); return !m ? null : [said(m), offered(el.querySelector('.acts')?.innerHTML || '', () => true), [m.Body && COPY('line', id)]]; },
  page:() => ['', [[t('newMsg'), 'compose'], [t('newTask'), 'newtask||'], !PART && [t('keyPal'), 'open|palette']]],
};
const TEXT = {msg:id => [I.msg[id].Title, I.msg[id].Body], job:id => [`#${I.job[id].Num || ''} ${I.job[id].Title}`, I.job[id].Body], role:id => [I.role[id].Folder], line:id => [C.all.find(m => m.ID === id)?.Body]};

export const tidy = groups => groups.map(g => g.filter(Boolean)).filter(g => g.length);
let from = null;
const WIDE = 236, LINE = 33;
export function ctxMenu(){
  if(S.nodeMenu !== 'ctx') return '';
  const {x, y, name, groups} = S.ctx, high = 20 + (name ? 24 : 0) + groups.flat().length * LINE + groups.length * 9, left = document.documentElement.dir === 'rtl' ? x - WIDE : x;
  return `<div class="nmenu ctx" id="ctx" data-key="ctx ${S.ctx.n}" role="menu" tabindex="-1" aria-label="${esc(name || t('brand'))}" style="left:${Math.max(6, Math.min(left, innerWidth - WIDE - 6))}px;top:${Math.max(6, Math.min(y, innerHeight - high - 6))}px">
    ${name ? `<div class="mh">${esc(name)}</div>` : ''}${groups.map(g => `<div role="group">${g.map(([label, a]) => `<button class="mi" role="menuitem" tabindex="-1" data-a="${esc(a)}"><span class="l">${esc(label)}</span></button>`).join('')}</div>`).join('')}</div>`;
}
export function menuing({call, render, toast}){
  const shut = back => { if(S.nodeMenu !== 'ctx') return false; S.nodeMenu = null; render(); if(back) from?.focus?.({preventScroll:true}); return true; };
  let n = 0;
  document.addEventListener('contextmenu', e => {
    if(!D || POP || S.ob || e.target.closest?.('input,textarea,[contenteditable],#modal,#call')) return;
    if(String(getSelection()).trim() && getSelection().containsNode(e.target, true)) return;
    e.preventDefault();
    if(e.target.closest('#ctx')) return;
    const [kind, id, el] = under(e.target), all = MENU[kind](id, el);
    if(!all) return;
    const [name, ...groups] = all, box = e.target.getBoundingClientRect(), keys = !e.clientX && !e.clientY; // opened by the keyboard
    from = document.activeElement;
    S.ctx = {n:++n, name, groups:tidy(groups), x:keys ? box.left + 20 : e.clientX, y:keys ? box.bottom : e.clientY};
    S.nodeMenu = 'ctx'; S.focus = 'ctx'; render();
  });
  for(const gone of ['blur', 'resize']) window.addEventListener(gone, () => shut());
  document.addEventListener('wheel', e => e.target.closest?.('#ctx') || shut(), {passive:true});
  return {shut, key:e => {
    if(S.nodeMenu !== 'ctx') return false;
    const all = [...document.querySelectorAll('#ctx .mi')], at = all.indexOf(document.activeElement), to = {ArrowDown:at + 1, ArrowUp:at < 0 ? -1 : at - 1, Home:0, End:-1}[e.key];
    if(to !== undefined){ e.preventDefault(); all.at(to % all.length)?.focus(); }
    else if(e.key === 'Tab') { e.preventDefault(); shut(true); }
    return to !== undefined || ['Enter', ' ', 'Tab'].includes(e.key);
  }, DO:{copyof:async (what, id) => { if((await call('copy', {Text:TEXT[what](id).filter(Boolean).join('\n\n')})).ok) toast(T('کپی شد', 'Copied')); }}};
}
