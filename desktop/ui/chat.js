// The chat of the user with other people: its page, what clicks do there, and
// recording and playing voice messages.
import {D, I, S, T, t, fa, esc, zero, when, exact, bytes, finds, roleName, chState, clock, MAG, CLIP, TRASH} from './data.js';
import {btn, face} from './views.js';
import {canMove} from './motion.js';
import {tape, words, spoken, canHear} from './mic.js';

const svg = d => `<svg viewBox="0 0 20 20" width="16" height="16" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">${d}</svg>`;
const ROBOT = svg('<rect x="4" y="7" width="12" height="9" rx="2.2"/><path d="M10 7V4M8 11v1.4M12 11v1.4M2.2 10.6v2.6M17.8 10.6v2.6"/><circle cx="10" cy="3.4" r=".8"/>');
const REPLY = svg('<path d="M8 5 3.6 9.2 8 13.4M3.8 9.2h7.4a5 5 0 0 1 5 5v1"/>');
const CHECKS = svg('<path d="m2.4 10.4 3.4 3.4 7-7.6M9.4 12.6l1.4 1.2 6.8-7.6"/>');
const CHECK = svg('<path d="m4.4 10.4 3.8 3.6 7.6-8"/>'), CLOCK = svg('<circle cx="10" cy="10" r="6.4"/><path d="M10 6.4V10l2.4 1.6"/>');
const SELECT = svg('<rect x="3.4" y="3.4" width="13.2" height="13.2" rx="3.4"/><path d="m6.6 10.2 2.5 2.4 4.4-4.9"/>');
const MIC = svg('<rect x="7.4" y="2.6" width="5.2" height="9" rx="2.6"/><path d="M4.4 9.4a5.6 5.6 0 0 0 11.2 0M10 15v2.6"/>');
const PLAY = svg('<path d="M6.4 4.4v11.2l9-5.6Z" fill="currentColor"/>'), PAUSE = svg('<path d="M7 4.6v10.8M13 4.6v10.8" stroke-width="2.6"/>');
const WRITE = svg('<path d="M3.6 5.2h12.8M3.6 10h12.8M3.6 14.8h7.4"/>');
const UP = svg('<path d="m5 12.4 5-5 5 5"/>'), DOWN = svg('<path d="m5 7.6 5 5 5-5"/>'), CROSS = svg('<path d="m5.4 5.4 9.2 9.2M14.6 5.4l-9.2 9.2"/>');

const STEP = 200; // messages shown at once
const PICTURE = /\.(png|jpe?g|gif|webp|heic)$/i, LARGE = 10 << 20;

// What the page holds beside the state from Go. It lasts through a redraw.
export const C = {
  peer:'', all:[], shown:STEP, drafts:{}, files:{}, reply:{}, // of the open conversation, and what is not sent yet by person
  find:null, at:0, picked:null, flash:'', goto:'', media:{}, img:{}, rec:null, audio:null, hearing:new Set(),
  end:true, top:0, below:0, older:false, looking:'',
};

/* ---------- words ---------- */
export const roomName = id => I.peer[id]?.Name || '?';
export const snippet = m => m.Body.trim().split('\n')[0] || (m.Voice ? T('پیام صوتی', 'Voice message') : m.File ? m.File.Name : '');
export const said = m => (m.Mine ? T('تو', 'You') : roomName(m.PeerID)) + ': ' + (snippet(m) || '…');
// quoted is said with the name and the text each in its own direction.
export const quoted = m => `<bdi>${esc(m.Mine ? T('تو', 'You') : roomName(m.PeerID))}</bdi>: <bdi>${esc(snippet(m) || '…')}</bdi>`;
// How far my message is: a clock, one tick when it arrived, two in colour when it was seen. A failure is said in words.
function ticks(m){
  if(m.Status === 'failed') return `· <span class="badtxt">${T('نرسید', 'Not delivered')}</span>`;
  const [icon, label] = {sent:[CLOCK, T('در راه', 'On its way')], arrived:[CHECK, T('رسید', 'Arrived')], seen:[CHECKS, T('دیده شد', 'Seen')]}[m.Status];
  return `<span class="tk ${m.Status}" role="img" aria-label="${label}" title="${label}">${icon}</span>`;
}
// Two keyboards write these letters differently. Each stays one letter, so that a place in one is a place in the other.
const plain = s => s.replace(/ي/g, 'ی').replace(/ك/g, 'ک').replace(/./gs, c => c.toLowerCase().length === 1 ? c.toLowerCase() : c);
const hits = () => { const q = plain((C.find || '').trim()); return q ? C.all.filter(m => plain(m.Body + '\n' + m.Heard + '\n' + (m.File && !m.Voice ? m.File.Name : '')).includes(q)).reverse() : []; };
function marked(text){
  const q = plain((C.find || '').trim());
  if(!q) return esc(text);
  let out = '', from = 0, i;
  for(const all = plain(text); (i = all.indexOf(q, from)) >= 0; from = i + q.length) out += esc(text.slice(from, i)) + '<mark>' + esc(text.slice(i, i + q.length)) + '</mark>';
  return out + esc(text.slice(from));
}
const line = id => { const all = D.chans.filter(c => c.PeerID === id); return all.find(c => c.Online) || all.find(c => c.AccessKind) || all[0]; };
export const rooms = () => [...D.Chats].sort((a, b) => (b.Last?.CreatedAt || '').localeCompare(a.Last?.CreatedAt || '') || roomName(a.PeerID).localeCompare(roomName(b.PeerID)));

/* ---------- page ---------- */
const ico = (icon, action, label, on) => `<button class="ico ${on ? 'on' : ''}" data-a="${action}" title="${label}" aria-label="${label}" ${on === undefined ? '' : `aria-pressed="${!!on}"`}>${icon}</button>`;

function content(m){
  const f = m.File;
  if(!f) return '';
  // What was heard stays when the recording is cleared. The other language is a click away, because nobody says which one was spoken.
  const en = /[\u0600-\u06FF]/.test(m.Heard), busy = C.hearing.has(m.ID);
  const heard = m.Heard ? `<div class="btxt heard" dir="auto">${marked(m.Heard)}</div>` : '';
  if(!f.Here) return `<div class="hint">${CLIP} <bdi>${m.Voice ? T('پیام صوتی', 'Voice message') : esc(f.Name)}</bdi> · ${T('از این مک پاک شده', 'cleared from this Mac')}</div>${heard}`;
  if(m.Voice){
    const on = C.audio?.id === f.ID && !C.audio.el.paused;
    return `<div class="voice" dir="ltr">${ico(on ? PAUSE : PLAY, 'cplay|' + f.ID + '|' + m.Voice, on ? T('توقف', 'Pause') : T('پخش پیام صوتی', 'Play the voice message'))}<span class="prog"><i data-play="${f.ID}" style="width:${C.audio?.id === f.ID ? C.audio.done : 0}%"></i></span><span class="mt">${clock(m.Voice)}</span>${busy ? `<span class="spin" role="status" aria-label="${T('در حال نوشتن', 'Writing it down')}"></span>` : canHear && !m.Heard ? ico(WRITE, 'chear|' + m.ID, T('متنش را بنویس', 'Write it down')) : ''}</div>${heard}${heard && canHear && !busy ? `<button class="again" data-a="chear|${m.ID}|${en ? 'en' : 'fa'}">${en ? T('انگلیسی بود، دوباره بنویس', 'It was English, write it again') : T('فارسی بود، دوباره بنویس', 'It was Persian, write it again')}</button>` : ''}`;
  }
  if(PICTURE.test(f.Name) && f.Size <= LARGE && C.media[f.ID] !== 'bad') return C.img[f.ID]
    ? `<button class="pic" data-a="open|pic|${f.ID}" aria-label="${T('بزرگ دیدن ', 'Enlarge ')}${esc(f.Name)}"><img src="${C.img[f.ID].src}" ${fit(C.img[f.ID])} alt="${esc(f.Name)}"></button>`
    : `<div class="pic wait0" data-need="${f.ID}">${esc(f.Name)}</div>`;
  return `<div class="att"><span class="mt">${CLIP}</span><span class="n"><bdi>${marked(f.Name)}</bdi></span><span class="s">${bytes(f.Size)}</span>${btn(T('نشان دادن در Finder', 'Show in Finder'), 'cshow|' + f.ID, 'quiet', 'style="padding:3px 8px"')}</div>`;
}

// fit gives a picture its size before it is drawn, so that the messages around it lie where they stay.
const fit = ({naturalWidth:w, naturalHeight:h}) => { const k = Math.min(1, 260 / h); return `width="${Math.round(w * k)}" height="${Math.round(h * k)}"`; };

function bubble(m, hit){
  const on = C.picked?.has(m.ID), to = m.ReplyTo && C.all.find(x => x.ID === m.ReplyTo), handed = m.HandedTo && I.role[m.HandedTo];
  const inner = `<div class="bub">${m.ReplyTo ? to && !C.picked ? `<button class="quote" data-a="cgoto|${to.ID}" title="${T('رفتن به پیام اصلی', 'Go to the message')}">${quoted(to)}</button>` : `<span class="quote">${to ? quoted(to) : T('پیام اصلی پاک شده', 'The message was cleared')}</span>` : ''}
    ${content(m)}${m.Body ? `<div class="btxt" dir="auto">${marked(m.Body)}</div>` : ''}
    <div class="mt"><time datetime="${m.CreatedAt}" title="${exact(m.CreatedAt)}">${when(m.CreatedAt)}</time>${m.Mine ? ' ' + ticks(m) : ''}${handed ? ' · ' + (m.HandedAll ? T('کل گفتگو تا اینجا سپرده شد به ', 'The whole chat up to here was handed to ') : T('سپرده شد به ', 'Handed to ')) + `<bdi>${esc(handed.Name)}</bdi>` + (m.Taken ? '' : T('، هنوز نگرفته', ', not taken yet')) : ''}</div></div>`;
  const cls = `say ${m.Mine ? 'mine' : ''} ${on ? 'pk' : ''} ${hit === m.ID || C.flash === m.ID ? 'fl' : ''}`;
  if(C.picked) return `<div class="${cls} picks" data-msg="${m.ID}" data-a="cpick|${m.ID}"><button class="tickbox" id="pick-${m.ID}" role="checkbox" aria-checked="${!!on}" aria-label="${esc(said(m))}">${on ? '✓' : ''}</button><div inert>${inner}</div></div>`;
  return `<div class="${cls}" data-msg="${m.ID}"><div>${inner}</div><span class="acts">${I.room[m.PeerID]?.Open ? ico(REPLY, 'creply|' + m.ID, t('reply')) : ''}${ico(ROBOT, 'chand|' + m.ID, t('handTo'))}</span></div>`;
}

function composer(room){
  const id = room.PeerID, to = C.reply[id] && C.all.find(m => m.ID === C.reply[id]), files = C.files[id] || [];
  if(!room.Open) return `<p class="hint cbar">${T('با این شخص کانال بازی نداری، پس نمی‌شود پیام فرستاد. گفتگو می‌ماند.', 'You have no open channel with this person, so nothing can be sent. The chat stays.')}</p>`;
  if(C.picked) return `<div class="cbar" data-key="picks"><span aria-live="polite" style="flex:1">${C.picked.size ? T(`${fa(C.picked.size)} پیام انتخاب شده`, `${C.picked.size} selected`) : T('پیام‌ها را انتخاب کن', 'Pick the messages')}</span>${btn(t('cancel'), 'cpickmode', 'quiet')}${btn(t('handTo'), 'chand', 'pri', C.picked.size ? '' : 'disabled')}</div>`;
  return `${room.Old ? `<p class="note cnote">${T('کندوی این شخص هنوز گفتگو را نمی‌شناسد، یا از وقتی به‌روز شده به تو وصل نشده. پیام‌هایت در صف می‌مانند تا آن موقع.', 'Their Kandoo does not know the chat yet, or has not connected since its update. Your messages wait until then.')}</p>` : ''}
    ${to ? `<div class="cbar" data-key="reply"><span style="color:var(--tint)">${REPLY}</span><span class="cut">${quoted(to)}</span>${ico(CROSS, 'creply|', T('جواب نده', 'No reply'))}</div>` : ''}
    ${files.map((f, i) => `<div class="cbar" data-key="${esc(f)}"><span class="mt">${CLIP}</span><span class="cut"><bdi>${esc(f.split('/').pop())}</bdi></span>${ico(CROSS, 'cunfile|' + i, T('برداشتن فایل', 'Take the file off'))}</div>`).join('')}
    ${C.rec ? `<div class="cbar crec" data-key="rec"><span class="bell red"></span><span style="flex:1"><span role="status">${C.rec.full ? T('به سقف ۵ دقیقه رسید', 'This is the limit of 5 minutes') : T('در حال ضبط', 'Recording')}</span> <b id="rec-time">${clock(C.rec.secs)}</b></span>${btn(TRASH + ' ' + T('دور بریز', 'Discard'), 'crecoff', 'quiet')}${btn(t('send'), 'crecsend', 'pri')}</div>`
    : `<div class="cbar" data-key="write">${ico(MIC, 'crec', T('ضبط پیام صوتی', 'Record a voice message'))}${ico(CLIP.replace('width="12" height="12"', 'width="16" height="16"'), 'cfiles', T('پیوست عکس یا فایل', 'Attach pictures or files'))}
      <textarea id="chat-in" class="field" rows="1" dir="auto" data-chat="draft" placeholder="${T('پیام بنویس', 'Write a message')}" aria-label="${T('پیام به ', 'Message to ')}${esc(roomName(id))}">${esc(C.drafts[id] || '')}</textarea>${btn(t('send'), 'csend', 'pri', 'id="chat-send"')}</div>`}`;
}

export function vChats(){
  const all = rooms(), list = all.filter(r => finds(plain(S.pq || ''), plain(roomName(r.PeerID))));
  const people = `<section class="list people" data-key="people"><div class="head"><h1>${t('chats')}</h1></div>
    <input id="find-pq" class="srch" placeholder="${T('جستجوی آدم‌ها', 'Search people')}" aria-label="${T('جستجوی آدم‌ها', 'Search people')}" value="${esc(S.pq || '')}" data-chat="people" autocomplete="off" spellcheck="false">
    <div class="rows" style="margin-top:8px">${list.map(r => `<button class="person ${r.PeerID === S.peer ? 'on' : ''}" data-a="chat|${r.PeerID}" ${r.PeerID === S.peer ? 'aria-current="true"' : ''}>${face(I.peer[r.PeerID], true)}
      <span class="l"><b><bdi>${esc(roomName(r.PeerID))}</bdi></b><span class="cut mt" dir="auto">${r.Last ? esc((r.Last.Mine ? T('تو: ', 'You: ') : '') + snippet(r.Last)) : T('هنوز پیامی نیست', 'No messages yet')}</span></span>
      <span class="pr"><span class="rwhen">${r.Last ? when(r.Last.CreatedAt) : ''}</span>${r.Unread ? `<span class="new">${fa(r.Unread)}</span>` : ''}</span></button>`).join('') || `<p class="quiet" style="padding:10px 0" role="status">${all.length ? T('کسی پیدا نشد', 'Nobody found') : ''}</p>`}</div></section>`;
  const room = I.room[S.peer];
  if(!room) return people + `<section class="detail"><div class="head"><h1>${T('هنوز کسی نیست', 'Nobody here yet')}</h1></div><p class="quiet">${T('با هر کسی که کانال باز داشته باشی، اینجا می‌توانی گفتگو کنی.', 'You can chat here with everybody you have an open channel with.')}</p><div class="row2" style="margin-top:14px">${btn(t('newChannel'), 'wiz', 'pri')}</div></section>`;
  const c = line(S.peer), found = hits(), hit = found[C.at]?.ID, here = C.peer === S.peer ? C.all : [];
  const n = found.length ? T(`${fa(C.at + 1)} از ${fa(found.length)}`, `${C.at + 1} of ${found.length}`) : (C.find || '').trim() ? t('noHit') : '';
  return people + `<section class="chatp" ${room.Open && !C.picked ? `data-file-drop-target="${T('فایل را اینجا رها کن', 'Let go of the file here')}"` : ''} aria-label="${T('گفتگو با ', 'Chat with ')}${esc(roomName(S.peer))}">
    <div class="chead">${face(I.peer[S.peer], true)}<div class="l"><b><bdi>${esc(roomName(S.peer))}</bdi></b><div class="mt">${c ? esc(chState(c)) : T('کانال بازی نیست', 'No open channel')}</div></div>
      ${ico(MAG.replace('width="12" height="12"', 'width="15" height="15"'), 'cfind', T('جستجو در گفتگو', 'Search in this chat'), C.find !== null)}${ico(SELECT, 'cpickmode', T('انتخاب چند پیام', 'Select messages'), !!C.picked)}${here.length ? ico(ROBOT, 'chandall', T('سپردن کل گفتگو به ایجنت', 'Hand the whole chat to an agent')) : ''}</div>
    ${C.find !== null ? `<div class="cbar cfind" data-key="find"><input id="chat-find" class="srch" data-chat="find" placeholder="${T('در پیام‌ها بگرد', 'Search the messages')}" aria-label="${T('جستجو در گفتگو', 'Search in this chat')}" value="${esc(C.find)}" autocomplete="off" spellcheck="false"><span class="mt" role="status" style="min-width:52px;text-align:center">${n}</span>${ico(UP, 'chit|1', T('قدیمی‌تر', 'Older'))}${ico(DOWN, 'chit|-1', T('تازه‌تر', 'Newer'))}</div>` : ''}
    <div class="talk" ${C.older ? 'data-calm' : ''} tabindex="0" role="log" aria-label="${T('پیام‌ها', 'Messages')}">${here.length > C.shown ? btn(T('پیام‌های قدیمی‌تر', 'Older messages'), 'colder', 'quiet', 'style="align-self:center"') : ''}
      ${here.slice(-C.shown).map(m => bubble(m, hit)).join('') || (C.peer === S.peer ? `<p class="quiet" style="margin:auto">${T('هنوز پیامی نیست. اولی را تو بنویس.', 'No messages yet. Write the first one.')}</p>` : '')}</div>
    ${composer(room)}</section>`;
}

/* ---------- behaviour ---------- */
export function chatting({call, render, toast, open, close, pop}){
  const $ = id => document.getElementById(id), talk = () => document.querySelector('.talk');
  const reach = id => { const i = C.all.findIndex(m => m.ID === id); if(i >= 0) C.shown = Math.max(C.shown, C.all.length - i + 20); C.goto = id; };
  const toHit = () => { const m = hits()[C.at]; if(m) reach(m.ID); };
  const quiet = () => { C.audio?.el.pause(); C.audio = null; };

  async function refresh(){
    const id = S.peer;
    if(pop || S.view !== 'chats' || !id) return;
    const r = await call('chat.list', {ID:id}, true);
    if(!r.ok || S.peer !== id) return;
    if(C.peer !== id) C.end = true;
    C.peer = id; C.all = r.value || [];
    C.at = Math.min(C.at, Math.max(0, hits().length - 1));
    if(C.picked) C.picked = new Set([...C.picked].filter(x => C.all.some(m => m.ID === x)));
    render();
  }
  // look tells Go which conversation is really in front of the user.
  function look(){
    const id = !pop && S.view === 'chats' && document.hasFocus() && !document.hidden && I.room[S.peer] ? S.peer : '';
    if(id === C.looking && !(id && I.room[id].Unread)) return;
    C.looking = id;
    call('chat.look', {ID:id}, true);
  }
  function enter(id){
    if(S.peer !== id || C.peer !== id){
      quiet(); drop();
      Object.values(C.media).forEach(u => u.startsWith('blob:') && URL.revokeObjectURL(u));
      Object.assign(C, {all:[], peer:'', shown:STEP, find:null, at:0, picked:null, flash:'', goto:'', media:{}, img:{}, end:true});
    }
    S.peer = id;
    return refresh();
  }

  async function loaded(id){
    const r = await call('chat.media', {ID:id}, true);
    return r.ok ? new Blob([Uint8Array.from(atob(r.value.Data), c => c.charCodeAt(0))], {type:r.value.Type}) : null;
  }
  async function media(id){
    if(C.media[id]) return C.media[id];
    const b = await loaded(id);
    return C.media[id] = b ? URL.createObjectURL(b) : 'bad';
  }
  const seen = new IntersectionObserver(all => all.filter(x => x.isIntersecting).forEach(async x => {
    seen.unobserve(x.target);
    const id = x.target.dataset.need;
    if(id in C.media) return;
    C.media[id] = '';
    const img = new Image();
    img.alt = x.target.textContent; img.src = await media(id);
    try { await img.decode(); C.img[id] = img; } catch { C.media[id] = 'bad'; }
    render();
  }));

  // settle puts the messages where they were, or where the user wants to go.
  function settle(){
    if(S.view === 'chats' && !I.room[S.peer] && D.Chats.length) enter(rooms()[0].PeerID);
    if(C.rec && (S.view !== 'chats' || S.peer !== C.rec.peer)) drop();
    if(S.view !== 'chats') quiet();
    look();
    const el = talk();
    if(!el) return;
    const to = C.goto && el.querySelector(`[data-msg="${CSS.escape(C.goto)}"]`);
    if(to){ C.goto = ''; C.end = false; to.scrollIntoView({block:'center', behavior:canMove() ? 'smooth' : 'auto'}); }
    else {
      if(C.older){ // they come in above what is in sight, and nothing there moves
        el.querySelectorAll(':scope>[data-gone]').forEach(x => x.remove());
        el.scrollTop = el.scrollHeight - C.below;
      }
      else if(C.end) stay(el);
      scrolled(el);
    }
    C.older = false;
    el.querySelectorAll('[data-need]').forEach(x => seen.observe(x));
    grow();
  }
  // stay keeps the last message in sight while it grows into its place.
  function stay(el, until = performance.now() + 300){
    if(!C.end || !el.isConnected) return;
    el.scrollTop = el.scrollHeight;
    if(performance.now() < until) requestAnimationFrame(() => stay(el, until));
  }
  const scrolled = el => { C.top = el.scrollTop; C.below = el.scrollHeight - el.scrollTop; C.end = C.below - el.clientHeight < 40; };
  function grow(){ const x = $('chat-in'); if(x){ x.style.height = 'auto'; x.style.height = Math.min(x.scrollHeight + 2, 150) + 'px'; } }

  /* a recording */
  function drop(){ const r = C.rec; C.rec = null; r?.stop(); }
  async function record(){
    const peer = S.peer;
    quiet();
    const r = await tape(toast, {tick:r => { if($('rec-time')) $('rec-time').textContent = clock(r.secs); }, full:r => { r.full = true; render(); }});
    if(!r) return;
    if(S.view !== 'chats' || S.peer !== peer || C.rec) return r.stop();
    r.peer = peer; C.rec = r; render();
  }
  const base64 = blob => new Promise((ok, no) => { const f = new FileReader(); f.onload = () => ok(f.result.split(',')[1]); f.onerror = no; f.readAsDataURL(blob); });

  function attach(id, files){ C.files[id] = [...new Set([...(C.files[id] || []), ...files])]; S.focus = 'chat-in'; render(); }
  // dropped takes the files that were let go over the open chat.
  function dropped({Files, Others}){
    if(S.view !== 'chats' || S.modal || C.picked || !I.room[S.peer]?.Open) return;
    if(Files?.length) attach(S.peer, Files);
    if(Others) toast(T('پوشه را نمی‌شود فرستاد. اول آن را فشرده کن', 'A folder cannot be sent. Compress it first'), true);
  }

  const failed = r => toast(r.code === 'too_big' ? T('هر فایل حداکثر ۵۰ مگابایت است', 'A file can have up to 50 MB') : r.text, true);
  async function send(args){
    const r = await call('chat.send', {PeerID:S.peer, ReplyTo:C.reply[S.peer] || '', ...args}, true);
    if(!r.ok) failed(r);
    else if(C.reply[r.value.PeerID]) delete C.reply[r.value.PeerID];
    return r.ok;
  }

  const DO = {
    chat:id => enter(id).then(() => { if(I.room[id]?.Open) S.focus = 'chat-in'; }),
    colder:() => { C.shown += STEP; C.older = true; C.end = false; render(); },
    creply:id => { if(id) C.reply[S.peer] = id; else delete C.reply[S.peer]; S.focus = 'chat-in'; render(); },
    cgoto:id => { reach(id); C.flash = id; render(); setTimeout(() => { if(C.flash === id){ C.flash = ''; render(); } }, 1400); },
    cfind:() => { C.find = C.find === null ? '' : null; C.at = 0; if(C.find !== null) S.focus = 'chat-find'; render(); },
    chit:step => { const n = hits().length; if(n){ C.at = (C.at + Number(step) + n) % n; toHit(); render(); } },
    cpickmode:() => { C.picked = C.picked ? null : new Set(); render(); },
    cpick:id => { C.picked.has(id) ? C.picked.delete(id) : C.picked.add(id); render(); },
    cshow:id => call('chat.show', {ID:id}),
    cfiles:async () => { const id = S.peer, r = await call('pick.files'); if(r.ok && r.value) attach(id, r.value); },
    cunfile:i => { C.files[S.peer].splice(i, 1); render(); },
    csend:async () => {
      const id = S.peer, x = $('chat-in'), files = C.files[id] || [];
      let text = (C.drafts[id] || '').trim();
      if(!text && !files.length) return x?.focus();
      C.end = true;
      do { // the text goes with the first file
        if(!await send({Body:text, File:files[0] || ''})) return render();
        text = C.drafts[id] = ''; files.shift();
        if($('chat-in') && S.peer === id) $('chat-in').value = '';
      } while(files.length && S.peer === id);
      S.focus = 'chat-in';
      await refresh();
    },
    crec:record, crecoff:() => { drop(); S.focus = 'chat-in'; render(); },
    crecsend:async () => {
      const r = C.rec, secs = Math.max(1, Math.round(r.secs));
      const sound = await r.stop();
      if(C.rec !== r) return;
      C.end = true;
      if(await send({Sound:await base64(sound), Voice:secs})){ C.rec = null; S.focus = 'chat-in'; await refresh(); }
      else { r.full = true; render(); } // it stays to be sent again
    },
    chear:async (id, lang) => {
      const m = C.all.find(m => m.ID === id), to = lang || spoken();
      if(!m || C.hearing.has(id)) return;
      C.hearing.add(id); render();
      try {
        const sound = await loaded(m.File.ID);
        const text = await words(sound, to) || !lang && await words(sound, to === 'fa' ? 'en' : 'fa');
        if(text) await call('chat.heard', {ID:id, Text:text}); else toast(T('حرفی شنیده نشد', 'No words were heard'), true);
      } catch(e){ console.error('speech', e); toast(T('متن این پیام صوتی نوشته نشد', 'This voice message could not be written down'), true); }
      C.hearing.delete(id);
      render(); await refresh();
    },
    cplay:async (id, secs) => {
      if(C.audio?.id === id){ const a = C.audio.el; if(a.paused) await a.play().catch(() => {}); else a.pause(); return render(); }
      quiet();
      const url = await media(id);
      if(url === 'bad') return toast(T('این پیام صوتی خوانده نشد', 'This voice message could not be read'), true);
      const a = C.audio = {id, el:new Audio(url), done:0};
      a.el.ontimeupdate = () => { a.done = Math.min(100, a.el.currentTime / secs * 100); const x = document.querySelector(`[data-play="${CSS.escape(id)}"]`); if(x) x.style.width = a.done + '%'; };
      a.el.onended = () => { if(C.audio === a) C.audio = null; render(); };
      try { await a.el.play(); } catch { C.audio = null; toast(T('این پیام صوتی پخش نشد', 'This voice message could not be played'), true); }
      render();
    },
    chand:id => { const ids = id ? [id] : C.all.filter(m => C.picked.has(m.ID)).map(m => m.ID); open('hand', {ids, role:'', q:''}); },
    chandall:() => open('hand', {all:S.peer, role:'', q:''}),
    chandto:async () => {
      const m = S.m;
      if(!(await call('chat.hand', {RoleID:m.role, Note:$('h-note').value.trim(), ...(m.all ? {PeerID:m.all} : {IDs:m.ids})})).ok) return;
      C.picked = null; close(); toast(T('سپرده شد به ', 'Handed to ') + roleName(m.role));
      await refresh();
    },
    cwipe:peer => { const m = {peer, age:'0', files:''}; open('chatwipe', m); return measure(m); },
    cw:(k, v) => { S.m[k] = v; render(); return measure(S.m); },
    cwipego:async () => {
      const r = await call('chat.wipe', wipeOf(S.m));
      if(!r.ok) return;
      S.msg.chat = {text:T(`پاک شد. ${bytes(r.value.Size)} آزاد شد.`, `Cleared. ${bytes(r.value.Size)} are free now.`)};
      C.peer = ''; close();
    },
  };
  const wipeOf = m => ({PeerID:m.peer, FilesOnly:!!m.files, ...(m.age === '0' ? {} : {Before:new Date(Date.now() - m.age * 864e5).toISOString()})});
  async function measure(m){
    const args = wipeOf(m), r = await call('chat.wipe', {...args, Dry:true});
    if(r.ok && S.m === m && args.FilesOnly === !!m.files && !args.Before === (m.age === '0')){ m.count = r.value; render(); }
  }

  if(!pop){
    document.addEventListener('input', e => {
      const k = e.target.dataset?.chat;
      if(k === 'draft'){ C.drafts[S.peer] = e.target.value; grow(); }
      if(k === 'people'){ S.pq = e.target.value; render(); }
      if(k === 'find'){ C.find = e.target.value; C.at = 0; toHit(); render(); }
    });
    document.addEventListener('keydown', e => {
      if(e.key !== 'Enter' || e.isComposing) return;
      if(e.target.id === 'chat-in' && !e.shiftKey){ e.preventDefault(); $('chat-send')?.click(); }
      if(e.target.id === 'chat-find'){ e.preventDefault(); DO.chit(e.shiftKey ? -1 : 1); }
    });
    document.addEventListener('scroll', e => { if(e.target === talk()) scrolled(e.target); }, true);
    window.addEventListener('focus', look); window.addEventListener('blur', look);
  }
  // back leaves what is open inside the page, and says whether there was something.
  function back(){
    if(S.view !== 'chats' || !C.picked && C.find === null && !C.reply[S.peer]) return false;
    if(C.picked) C.picked = null; else if(C.find !== null) C.find = null; else delete C.reply[S.peer];
    render();
    return true;
  }
  return {DO, refresh, settle, back, dropped};
}
