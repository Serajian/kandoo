// Messages between the user and a role, on the phone. A role of the user's own gets them at once, one of a colleague once
// that colleague allows it.
import {D, I, S, T, t, bytes, esc, fa, finds, isAside, iso, kind, statusText, when, CLIP, MAG} from '../data.js';
import {btn, face, seg} from '../views.js';
import {attached} from '../pics.js';
import {mark} from '../marks.js';
import {theirs} from '../tasks.js';
import {canRun} from '../run.js';
import {C} from '../chat.js';
import {agentAt, agentBtn, agentHint} from '../wake.js';

const FIRST = 20, MORE = 100; // roles of the list before and after the user asks for the others
const PICTURE = /\.(png|jpe?g|gif|webp|heic)$/i;
export const list = {who:'', q:'', all:false}; // people or roles, what is searched, and whether the others are shown too

// mate is a role the user can write to.
export function mate(id){
  const r = I.role[id], far = I.remote[id];
  if(r && !r.Removed && I.proj[r.ProjectID]) return {id, name:r.Name, pic:r.Avatar, proj:r.ProjectID, own:r};
  if(far?.shares.length && I.proj[far.project]) return {id, name:far.Role, pic:far.Avatar, proj:far.project, far, who:I.peer[far.peer]?.Name || '?'};
}
// As on the Mac: a role of a colleague without a picture has the face of that colleague.
const picture = m => m.far && !m.pic ? face(I.peer[m.far.peer], true) : mark({ID:m.id, Name:m.name, Avatar:m.pic}, 'big');
const mates = () => [...D.roles.map(r => r.ID), ...Object.keys(I.remote)].map(mate).filter(Boolean);

/* ---------- what was said ---------- */
const mine = m => !!I.role[m.FromRole]?.Person;
let of, talks;
// said are the messages between the user and a role, the oldest first.
function said(id){
  if(of !== D.Messages){
    of = D.Messages; talks = {};
    for(const m of of) if(mine(m) || I.role[m.ToRole]?.Person) (talks[mine(m) ? m.ToRole : m.FromRole] ||= []).push(m);
    Object.values(talks).forEach(ms => ms.sort((a, b) => a.CreatedAt < b.CreatedAt ? -1 : 1));
  }
  return talks[id] || [];
}
// heard are the messages this phone has shown. What was there before the phone was is not new.
let heard;
const keep = () => localStorage.setItem('heard', JSON.stringify([...heard]));
export function took(){
  said();
  const all = Object.values(talks).flat().filter(m => !mine(m)).map(m => m.ID), old = localStorage.getItem('heard');
  heard = new Set(old ? all.filter(id => JSON.parse(old).includes(id)) : all);
  keep();
}
export function hear(id){
  const fresh = said(id).filter(m => !mine(m) && !heard.has(m.ID));
  if(fresh.length){ fresh.forEach(m => heard.add(m.ID)); keep(); }
}
const fresh = id => { const all = said(id); return all.slice(all.findLastIndex(mine) + 1).filter(m => !heard.has(m.ID)).length; };
export const unheard = () => { said(); return Object.keys(talks).filter(mate).reduce((n, id) => n + fresh(id), 0); };

/* ---------- the list ---------- */
const where = m => [m.name !== I.proj[m.proj].Name && I.proj[m.proj].Name, m.who].filter(Boolean).map(x => `<bdi>${esc(x)}</bdi>`).concat(isAside(m.proj) ? T('کنار گذاشته‌شده', 'Set aside') : []).join(' · ');
const badge = n => n ? `<span class="new">${fa(n)}</span>` : '';
const flat = m => (mine(m) ? T('تو: ', 'You: ') : '') + (m.Wiped ? t('cleared') : m.Title);
function row(m){
  const last = said(m.id).at(-1);
  return `<button class="pcard pmate" data-key="m ${m.id}" data-a="go|mate|${m.id}">${picture(m)}<span class="l"><b><bdi>${esc(m.name)}</bdi></b><span class="pm">${where(m)}</span>${last ? `<span class="pm cut" dir="auto">${esc(flat(last))}</span>` : ''}</span>
    <span class="pr">${last ? `<span class="pm rwhen">${when(last.CreatedAt)}</span>` : ''}${badge(fresh(m.id))}</span></button>`;
}
export const tabs = people => !mates().length ? '' : seg([['people', T('همکارها', 'People') + badge(people)], ['roles', T('نقش‌ها', 'Roles') + badge(unheard())]], onRoles() ? 'roles' : 'people', 'mates');
export const onRoles = () => mates().length && (list.who || (D.Chats.length ? 'people' : 'roles')) === 'roles';
export function roles(){
  const last = m => said(m.id).at(-1)?.CreatedAt || '', name = m => [I.proj[m.proj].Name, m.name].join(' ');
  const all = mates().filter(m => finds(list.q, m.name, I.proj[m.proj].Name, m.who || '')).sort((a, b) => last(b).localeCompare(last(a)) || name(a).localeCompare(name(b), undefined, {numeric:true}));
  const open = list.all || !!list.q.trim(), n = open ? MORE : Math.min(MORE, Math.max(FIRST, all.filter(last).length)), rest = all.length - n;
  return `<label class="psrch">${MAG}<input id="m-q" class="field" type="search" data-input="findmate" value="${esc(list.q)}" placeholder="${T('نقش، پروژه یا آدم', 'Role, project or person')}" aria-label="${T('جستجوی نقش‌ها', 'Search roles')}" autocomplete="off"></label>
    ${all.slice(0, n).map(row).join('') || `<p class="none">${t('noHit')}</p>`}
    ${rest <= 0 ? '' : open ? `<p class="pm">${T(`${fa(rest)} نقش دیگر هم هست. جستجو کن.`, `There are ${rest} more. Search for them.`)}</p>` : btn(T(`${fa(rest)} نقش دیگر`, `${rest} more roles`), 'matesall')}`;
}

/* ---------- one role ---------- */
const file = f => f.Here && PICTURE.test(f.Name) ? attached([f]) : `<div class="att"><span class="mt">${CLIP}</span><span class="n"><bdi>${esc(f.Name)}</bdi></span><span class="s">${bytes(f.Size)}</span>${f.Here ? `<a class="btn quiet" href="/message/${f.ID}" download>${T('ذخیره', 'Save')}</a>` : `<span class="s">${T('روی مک نیست', 'not on the Mac')}</span>`}</div>`;
// A long message has its own start as its title, and an agent often says the title again.
function text(m){
  if(m.Wiped) return `<p class="hint">${t('cleared')}</p>`;
  const body = m.Body.trim(), line = (tag, s) => s ? `<${tag} class="btxt" dir="auto">${esc(s)}</${tag}>` : '';
  if(body.startsWith(m.Title.replace(/…$/, ''))) return line('div', body);
  if(m.Files.some(f => f.Name === m.Title)) return line('div', body);
  return mine(m) ? line('div', [m.Title, body].filter(Boolean).join('\n')) : line('b', m.Title) + line('div', body);
}
const state = (m, own) => m.Error || !own ? statusText(m) : {approved:T('منتظر ایجنت', 'Waits for the agent'), delivered:T('به ایجنت رسید', 'The agent has it'), done:T('جواب داد', 'Answered')}[m.Status] || statusText(m);
const bubble = own => m => `<div class="say ${mine(m) ? 'mine' : ''}" data-msg="${m.ID}"><div><div class="bub">${m.Wiped ? '' : m.Files.map(file).join('')}${text(m)}
    <div class="mt">${['question', 'answer'].includes(m.Kind) ? '' : kind(m.Kind) + ' · '}${when(m.CreatedAt)}${mine(m) ? ' · ' + state(m, own) : ''}${m.Reason ? `<br>${T('دلیل: ', 'Reason: ')}<bdi>${esc(m.Reason)}</bdi>` : ''}</div></div></div></div>`;

function how({far, own, who}){
  const name = iso(esc(who || ''));
  if(far) return `<span>${I.share[far.share]?.OldLines ? T(`نسخهٔ کندوی ${name} قدیمی است. پیام در صف می‌ماند تا به‌روزش کند.`, `The Kandoo of ${name} is too old. The message waits until they update it.`) : T(`اول ${name} پیام را تأیید می‌کند، بعد به ایجنت این نقش می‌رسد.`, `${name} allows the message first, then the agent of this role gets it.`)}</span>`;
  if(own.DeviceID) return `<span>${T('این نقش روی مک دیگرت است.', 'This role is on another Mac of yours.')}</span>`;
  const at = agentAt(own);
  if(at === 'open') return `<span>${T('ایجنت باز است. پیام بین دو نوبت کارش به او می‌رسد.', 'The agent is open. It gets the message between two turns of its work.')}</span>`;
  return `<span>${agentHint(own)} ${at === 'waking' ? '' : own.OpenSession && at !== 'deaf' ? T('با رسیدن پیام، کندو روی مک بازش می‌کند.', 'Kandoo opens it on the Mac once a message is there.') : T('پیام تا آن موقع می‌ماند.', 'Until then the message waits.')}</span>${agentBtn(own)}`;
}
const fits = m => !I.proj[m.proj].DeviceID && (m.own ? !m.own.DeviceID : theirs(m.proj).some(r => r.RoleID === m.id));
export function mateTitle(id){ const m = mate(id); return `<span class="pwith">${picture(m)}<span><bdi>${esc(m.name)}</bdi><span class="pm">${where(m)}</span></span></span>`; }
export function matePage(id){
  const m = mate(id), all = said(id), files = C.files[id] || [];
  return `<div class="phow">${how(m)}${fits(m) ? btn(T('به‌جایش کار جدید برای این نقش', 'A new task for this role instead'), 'matetask') : ''}${canRun(m.own) ? btn(T('اجرای دستور', 'Run a command'), 'cmd|' + id) : ''}</div>
    <div class="talk" tabindex="0" role="log" aria-label="${T('پیام‌ها', 'Messages')}">${all.map(bubble(m.own)).join('') || `<p class="quiet" style="margin:auto">${T('هنوز پیامی نیست. اولی را تو بنویس.', 'No messages yet. Write the first one.')}</p>`}</div>
    ${files.map((f, i) => `<div class="cbar" data-key="${esc(f.name)}"><span class="mt">${CLIP}</span><span class="cut"><bdi>${esc(f.name)}</bdi></span><button class="ico" data-a="mateunfile|${i}" aria-label="${T('برداشتن فایل', 'Take the file off')}">✕</button></div>`).join('')}
    <div class="cbar" data-key="write"><button class="ico" data-a="matefiles" aria-label="${T('پیوست عکس یا فایل', 'Attach pictures or files')}">${CLIP}</button>
      <textarea id="chat-in" class="field" rows="1" dir="auto" data-input="tomate" placeholder="${T('پیام بنویس', 'Write a message')}" aria-label="${T('پیام به ', 'Message to ')}${esc(m.name)}">${esc(C.drafts[id] || '')}</textarea>${btn(t('send'), 'matesend', 'pri', 'id="chat-send"')}</div>`;
}

// titled makes a message of what was written: its title is one line.
export function titled(words, files){
  const [first, ...rest] = words.split('\n'), line = first.trim();
  if(!line) return {Title:files[0].name, Body:''};
  if(line.length <= 120) return {Title:line, Body:rest.join('\n').trim()};
  return {Title:[...line].slice(0, 80).join('').replace(/\s+\S*$/, '') + '…', Body:words};
}
// next is how a message goes on with what was said: it answers what the agent asked, and else it stays with the same session.
export function next(id){
  const open = said(id).filter(m => I.chan[m.ChannelID]?.Open), asked = open.findLast(m => !mine(m) && m.Kind === 'question' && m.Status === 'delivered');
  return asked ? {Kind:'answer', ReplyTo:asked.ID} : {Kind:'question', ReplyTo:open.at(-1)?.ID || ''};
}

export function mating({at, call, go, render, chats}){
  const box = Object.assign(document.createElement('input'), {type:'file', multiple:true, onchange:() => { C.files[at.id] = [...(C.files[at.id] || []), ...box.files]; box.value = ''; render(); }});
  let going = false;
  return {
    INPUT:{findmate:v => { list.q = v; render(); }, tomate:v => { C.drafts[at.id] = v; chats.settle(); }},
    DO:{
      mates:who => { list.who = who; render(); }, matesall:() => { list.all = true; render(); },
      matefiles:() => box.click(), mateunfile:i => { C.files[at.id].splice(i, 1); render(); },
      matetask:() => { const m = mate(at.id); S.m = {proj:m.proj, role:m.id, text:C.drafts[m.id] || '', files:[]}; go('form'); },
      matesend:async () => {
        const id = at.id, words = (C.drafts[id] || '').trim(), files = C.files[id] || [];
        if(going) return;
        if(!words && !files.length) return document.getElementById('chat-in').focus();
        going = true;
        const r = await call(mate(id).own ? 'role.write' : 'message.write', {[mate(id).own ? 'ID' : 'RemoteID']:id, ...titled(words, files), ...next(id), Files:files}).finally(() => { going = false; });
        if(!r.ok) return;
        C.files[id] = []; C.end = true;
        const x = at.id === id && document.getElementById('chat-in');
        if((C.drafts[id] || '').trim() === words){ C.drafts[id] = ''; if(x) x.value = ''; }
        S.focus = 'chat-in'; render();
      },
    },
  };
}
