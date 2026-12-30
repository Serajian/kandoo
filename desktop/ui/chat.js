// The chat of the user with other people: its page, what clicks do there, and
// recording and playing voice messages.
import {grip} from './widths.js';
import {D, I, S, T, t, fa, esc, zero, when, exact, bytes, finds, roleName, chState, clock, MAG, CLIP, TRASH} from './data.js';
import {btn, face} from './views.js';
import {base64} from './pics.js';
import {canMove} from './motion.js';
import {callButtons, callLine, callName, onStage, stage} from './call.js';
import {tape, words} from './mic.js';
import {canHear, langName, langs, spoken} from './speech.js';

const svg = d => `<svg viewBox="0 0 20 20" width="16" height="16" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">${d}</svg>`;
const ROBOT = svg('<rect x="4" y="7" width="12" height="9" rx="2.2"/><path d="M10 7V4M8 11v1.4M12 11v1.4M2.2 10.6v2.6M17.8 10.6v2.6"/><circle cx="10" cy="3.4" r=".8"/>');
const REPLY = svg('<path d="M8 5 3.6 9.2 8 13.4M3.8 9.2h7.4a5 5 0 0 1 5 5v1"/>');
const CHECKS = svg('<path d="m2.4 10.4 3.4 3.4 7-7.6M9.4 12.6l1.4 1.2 6.8-7.6"/>');
const CHECK = svg('<path d="m4.4 10.4 3.8 3.6 7.6-8"/>'), CLOCK = svg('<circle cx="10" cy="10" r="6.4"/><path d="M10 6.4V10l2.4 1.6"/>');
const SELECT = svg('<rect x="3.4" y="3.4" width="13.2" height="13.2" rx="3.4"/><path d="m6.6 10.2 2.5 2.4 4.4-4.9"/>');
const MIC = svg('<rect x="7.4" y="2.6" width="5.2" height="9" rx="2.6"/><path d="M4.4 9.4a5.6 5.6 0 0 0 11.2 0M10 15v2.6"/>');
const PLAY = svg('<path d="M6.4 4.4v11.2l9-5.6Z" fill="currentColor"/>'), PAUSE = svg('<path d="M7 4.6v10.8M13 4.6v10.8" stroke-width="2.6"/>');
const WRITE = svg('<path d="M3.6 5.2h12.8M3.6 10h12.8M3.6 14.8h7.4"/>');
const BOOK = svg('<path d="M5.4 3.6h9.2v13L10 13.2l-4.6 3.4Z"/><path d="M10 6.2v4M8 8.2h4"/>'), BOOKEND = svg('<path d="M5.4 3.6h9.2v13L10 13.2l-4.6 3.4Z"/><path d="m8 8.4 1.5 1.5L12.2 7"/>');
const LIST = svg('<path d="M7.4 5.2h9M7.4 10h9M7.4 14.8h9M3.6 5.2h.1M3.6 10h.1M3.6 14.8h.1"/>');
const UP = svg('<path d="m5 12.4 5-5 5 5"/>'), DOWN = svg('<path d="m5 7.6 5 5 5-5"/>'), CROSS = svg('<path d="m5.4 5.4 9.2 9.2M14.6 5.4l-9.2 9.2"/>');
export {CROSS};

const STEP = 200; // messages shown at once
const PICTURE = /\.(png|jpe?g|gif|webp|heic)$/i, LARGE = 10 << 20;

// What the page holds beside the state from Go. It lasts through a redraw.
export const C = {
  peer:'', all:[], topics:[], shown:STEP, drafts:{}, files:{}, reply:{}, // of the open conversation, and what is not sent yet by person
  find:null, at:0, picked:null, flash:'', goto:'', media:{}, img:{}, anchor:'', rec:null, audio:null, hearing:new Set(), heardAs:{},
  topic:null, list:false, // the topic that is being started, and whether the topics are listed
  end:true, top:0, below:0, older:false, looking:'',
};

/* ---------- words ---------- */
export const roomName = id => I.peer[id]?.Name || '?';
export const snippet = m => m.Call ? callName(m) : m.Body.trim().split('\n')[0] || (m.Voice ? T('پیام صوتی', 'Voice message') : m.File ? m.File.Name : '');
export const said = m => (m.Mine ? T('تو', 'You') : roomName(m.PeerID)) + ': ' + (snippet(m) || '…');
// quoted is said with the name and the text each in its own direction.
export const quoted = m => `<bdi>${esc(m.Mine ? T('تو', 'You') : roomName(m.PeerID))}</bdi>: <bdi>${esc(snippet(m) || '…')}</bdi>`;
// How far my message is: a clock, one tick when it arrived, two in colour when it was seen. A failure is said in words.
function ticks(m){
  if(m.Status === 'failed') return `· <span class="badtxt">${T('نرسید', 'Not delivered')}</span>`;
  const [icon, label] = {sent:[CLOCK, T('در راه', 'On its way')], arrived:[CHECK, T('رسید', 'Arrived')], seen:[CHECKS, T('دیده شد', 'Seen')]}[m.Status];
  return `<span class="tk ${m.Status}" role="img" aria-label="${label}" data-tip="${label}">${icon}</span>`;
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
export const line = id => { const all = D.chans.filter(c => c.PeerID === id); return all.find(c => c.Online) || all.find(c => c.AccessKind) || all[0]; };
export const rooms = () => [...D.Chats].sort((a, b) => (b.Last?.CreatedAt || '').localeCompare(a.Last?.CreatedAt || '') || roomName(a.PeerID).localeCompare(roomName(b.PeerID)));

/* ---------- topics ---------- */
const at = id => C.all.findIndex(m => m.ID === id);
export const ofTopic = t => t?.Count ? C.all.slice(at(t.First), at(t.Last) + 1).filter(m => !m.Call) : [];
// written leaves the calls out: there is nothing in them to read.
export const written = () => C.all.filter(m => !m.Call);
// fresh is what came after the last time a role got the whole chat, or all of it.
export const fresh = role => { const all = written(); return all.slice(all.map(m => m.HandedAll && m.HandedTo === role).lastIndexOf(true) + 1); };
export const topicOf = id => C.topics.find(t => t.ID === id);
// about is the two roles of a channel, mine first.
const about = c => c && `<bdi>${esc(roleName(c.Sides[0].RoleID))}</bdi> ↔ <bdi>${esc(c.Remote.Role)}</bdi>`;
const count = n => T(`${fa(n)} پیام`, n === 1 ? '1 message' : `${n} messages`);
const starts = x => `<div class="topic" data-key="ts-${x.ID}"><span>${T('موضوع: ', 'Topic: ')}<b><bdi>${esc(x.Name)}</bdi></b>${I.chan[x.ChannelID] ? ` <span class="mt">${about(I.chan[x.ChannelID])}</span>` : ''}</span></div>`;
const ends = x => `<div class="topic" data-key="te-${x.ID}"><span>${T('پایان', 'End')} · ${count(x.Count)}</span>${C.picked || S.phone ? '' : btn(t('handTo'), 'chandtopic|' + x.ID, 'quiet')}</div>`;
// lines puts the messages in sight and the marks of the topics in one row.
function lines(all, hit){
  const first = {}, last = {};
  let inside = null;
  C.topics.forEach(x => { if(x.Count){ first[x.First] = x; last[x.Last] = x; } });
  for(const m of C.all.slice(0, C.all.length - all.length)){ inside = first[m.ID] || inside; if(last[m.ID] && !last[m.ID].Open) inside = null; }
  return all.map(m => {
    if(m.Call) return callLine(m);
    inside = first[m.ID] || inside;
    const x = inside, over = last[m.ID] && !x.Open;
    if(over) inside = null;
    return (first[m.ID] ? starts(x) : '') + bubble(m, hit, x, over) + (over ? ends(x) : '');
  }).join('') + C.topics.filter(x => !x.Count).map(starts).join('');
}
function topicForm(){
  const w = C.topic, m = w.from && C.all[at(w.from)], all = D.chans.filter(c => c.PeerID === S.peer && !c.DeviceID);
  return `<div class="cbar ctopic" data-key="topic"><div class="l"><label for="topic-name">${m ? T('موضوع تازه از این پیام: ', 'New topic from this message: ') + `<span class="cut mt">${quoted(m)}</span>` : T('موضوع تازه از پیام بعدی', 'New topic from the next message')}</label>
    <div class="row2"><input id="topic-name" class="field" dir="auto" maxlength="100" data-chat="topic" placeholder="${T('نام موضوع، مثل «تخفیف در سفارش»', 'Its name, such as “Discount in orders”')}" value="${esc(w.name)}" autocomplete="off">
    ${all.length ? `<select id="topic-chan" class="field" data-chat="topicchan" aria-label="${T('دربارهٔ کدام کانال', 'About which channel')}"><option value="">${T('بدون کانال', 'No channel')}</option>${all.map(c => `<option value="${c.ID}" ${c.ID === w.chan ? 'selected' : ''}>${esc(roleName(c.Sides[0].RoleID))} ↔ ${esc(c.Remote.Role)}</option>`).join('')}</select>` : ''}
    ${btn(T('شروع', 'Start'), 'ctopicgo', 'pri', 'id="topic-go"')}${btn(t('cancel'), 'ctopic', 'quiet')}</div>
    ${I.room[S.peer].Topics ? '' : `<p class="hint">${T('این شخص موضوع را بعد از به‌روز کردن کندویش می‌بیند. پیام‌ها مثل قبل می‌رسند.', 'This person sees the topic once their Kandoo is up to date. Messages arrive as before.')}</p>`}</div></div>`;
}
const topicList = () => `<div class="tlist" data-key="topics">${[...C.topics].reverse().map(x => `<div class="lr" data-key="tl-${x.ID}"><button class="l" data-a="ctopicat|${x.ID}" ${x.Count ? '' : 'disabled'}><b><bdi>${esc(x.Name)}</bdi></b><span class="mt">${[about(I.chan[x.ChannelID]), count(x.Count), x.Open ? T('باز', 'open') : ''].filter(Boolean).join(' · ')}</span></button>
  ${x.Count ? btn(t('handTo'), 'chandtopic|' + x.ID, 'quiet') : ''}${I.room[S.peer].Open ? ico(TRASH, 'cuntopic|' + x.ID, T('برداشتن موضوع برای هر دو نفر. پیام‌ها می‌مانند', 'Take the topic away for both of you. The messages stay')) : ''}</div>`).join('')}</div>`;

/* ---------- page ---------- */
const ico = (icon, action, label, on) => `<button class="ico ${on ? 'on' : ''}" data-a="${action}" data-tip="${label}" aria-label="${label}" ${on === undefined ? '' : `aria-pressed="${!!on}"`}>${icon}</button>`;

function content(m){
  const f = m.File, hears = canHear && !S.phone; // the languages are on the Mac
  if(!f) return '';
  // What was heard stays when the recording is cleared. Another language is a click away, because nobody says which one was spoken.
  const busy = C.hearing.has(m.ID), was = C.heardAs[m.ID] || (/[\u0600-\u06FF]/.test(m.Heard) ? 'fa' : 'en'), others = hears ? langs().filter(x => x !== was) : [];
  const again = others.length === 1 ? `<button class="again" data-a="chear|${m.ID}|${esc(others[0])}">${T(`${langName(others[0])} بود، دوباره بنویس`, `It was ${langName(others[0])}, write it again`)}</button>`
    : others.length ? `<select class="again" data-change="heardAs" data-folder="${m.ID}" aria-label="${T('زبان دیگری بود', 'It was another language')}"><option value="">${T('زبان دیگری بود؟', 'Another language?')}</option>${others.map(x => `<option value="${esc(x)}">${esc(langName(x))}</option>`).join('')}</select>` : '';
  const heard = m.Heard ? `<div class="btxt heard" dir="auto">${marked(m.Heard)}</div>` : '';
  if(!f.Here) return `<div class="hint">${CLIP} <bdi>${m.Voice ? T('پیام صوتی', 'Voice message') : esc(f.Name)}</bdi> · ${T('از این مک پاک شده', 'cleared from this Mac')}</div>${heard}`;
  if(m.Voice){
    const on = C.audio?.id === f.ID && !C.audio.el.paused;
    return `<div class="voice" dir="ltr">${ico(on ? PAUSE : PLAY, 'cplay|' + f.ID + '|' + m.Voice, on ? T('توقف', 'Pause') : T('پخش پیام صوتی', 'Play the voice message'))}<span class="prog"><i data-play="${f.ID}" style="width:${C.audio?.id === f.ID ? C.audio.done : 0}%"></i></span><span class="mt">${clock(m.Voice)}</span>${busy ? `<span class="spin" role="status" aria-label="${T('در حال نوشتن', 'Writing it down')}"></span>` : hears && !m.Heard ? ico(WRITE, 'chear|' + m.ID, T('متنش را بنویس', 'Write it down')) : ''}</div>${heard}${heard && hears && !busy ? again : ''}`;
  }
  if(PICTURE.test(f.Name) && f.Size <= LARGE && C.media[f.ID] !== 'bad') return C.img[f.ID]
    ? `<button class="pic" data-a="open|pic|${f.ID}" aria-label="${T('بزرگ دیدن ', 'Enlarge ')}${esc(f.Name)}"><img src="${C.img[f.ID].src}" ${fit(C.img[f.ID])} alt="${esc(f.Name)}"></button>`
    : `<div class="pic wait0" data-need="${f.ID}">${esc(f.Name)}</div>`;
  return `<div class="att"><span class="mt">${CLIP}</span><span class="n"><bdi>${marked(f.Name)}</bdi></span><span class="s">${bytes(f.Size)}</span>${S.phone ? `<a class="btn quiet" href="/chat/${f.ID}" download>${T('ذخیره', 'Save')}</a>` : btn(T('نشان دادن در Finder', 'Show in Finder'), 'cshow|' + f.ID, 'quiet', 'style="padding:3px 8px"')}</div>`;
}
// A phone attaches the file itself, the window its path.
const fileName = f => f.name || f.split('/').pop();

// fit gives a picture its size before it is drawn, so that the messages around it lie where they stay.
const fit = ({naturalWidth:w, naturalHeight:h}) => { const k = Math.min(1, 260 / h); return `width="${Math.round(w * k)}" height="${Math.round(h * k)}"`; };

function bubble(m, hit, topic, over){
  const on = C.picked?.has(m.ID), to = m.ReplyTo && C.all.find(x => x.ID === m.ReplyTo), handed = m.HandedTo && I.role[m.HandedTo];
  const inner = `<div class="bub">${m.ReplyTo ? to && !C.picked ? `<button class="quote" data-a="cgoto|${to.ID}" data-tip="${T('رفتن به پیام اصلی', 'Go to the message')}">${quoted(to)}</button>` : `<span class="quote">${to ? quoted(to) : T('پیام اصلی پاک شده', 'The message was cleared')}</span>` : ''}
    ${content(m)}${m.Body ? `<div class="btxt" dir="auto">${marked(m.Body)}</div>` : ''}
    <div class="mt"><time datetime="${m.CreatedAt}" data-tip="${exact(m.CreatedAt)}">${when(m.CreatedAt)}</time>${m.Mine ? ' ' + ticks(m) : ''}${handed ? ' · ' + (m.HandedAll ? T('کل گفتگو تا اینجا سپرده شد به ', 'The whole chat up to here was handed to ') : T('سپرده شد به ', 'Handed to ')) + `<bdi>${esc(handed.Name)}</bdi>` + (m.Taken ? '' : T('، هنوز نگرفته', ', not taken yet')) : ''}</div></div>`;
  const cls = `say ${m.Mine ? 'mine' : ''} ${on ? 'pk' : ''} ${hit === m.ID || C.flash === m.ID ? 'fl' : ''}`;
  if(C.picked) return `<div class="${cls} picks" data-msg="${m.ID}" data-a="cpick|${m.ID}"><button class="tickbox" id="pick-${m.ID}" role="checkbox" aria-checked="${!!on}" aria-label="${esc(said(m))}">${on ? '✓' : ''}</button><div inert>${inner}</div>${C.anchor && C.anchor !== m.ID && !on ? btn(T('تا اینجا', 'Up to here'), 'crange|' + m.ID, 'quiet') : ''}</div>`;
  return `<div class="${cls}" data-msg="${m.ID}"><div>${inner}</div>${S.phone ? '' : `<span class="acts">${I.room[m.PeerID]?.Open ? ico(REPLY, 'creply|' + m.ID, t('reply')) : ''}${ico(ROBOT, 'chand|' + m.ID, t('handTo'))}${!I.room[m.PeerID]?.Open || over ? '' : topic ? ico(BOOKEND, `cend|${topic.ID}|${m.ID}`, T('موضوع اینجا تمام شد', 'The topic ended here')) : ico(BOOK, 'ctopic|' + m.ID, T('موضوع از اینجا شروع شد', 'A topic started here'))}</span>`}</div>`;
}

export function composer(room){
  const id = room.PeerID, to = C.reply[id] && C.all.find(m => m.ID === C.reply[id]), files = C.files[id] || [];
  if(!room.Open) return `<p class="hint cbar">${T('با این شخص کانال بازی نداری، پس نمی‌شود پیام فرستاد. گفتگو می‌ماند.', 'You have no open channel with this person, so nothing can be sent. The chat stays.')}</p>`;
  if(C.picked) return `<div class="cbar" data-key="picks"><span aria-live="polite" style="flex:1">${C.picked.size ? T(`${fa(C.picked.size)} پیام انتخاب شده`, `${C.picked.size} selected`) : T('پیام‌ها را انتخاب کن', 'Pick the messages')}</span>${btn(t('cancel'), 'cpickmode', 'quiet')}${btn(t('makeTask'), 'ctask', '', C.picked.size ? '' : 'disabled')}${btn(t('handTo'), 'chand', 'pri', C.picked.size ? '' : 'disabled')}</div>`;
  const live = !S.phone && C.topics.find(x => x.Open);
  return `${C.topic ? topicForm() : live ? `<div class="cbar" data-key="live"><span style="color:var(--tint)">${BOOK}</span><span class="cut">${T('موضوع باز: ', 'Open topic: ')}<bdi>${esc(live.Name)}</bdi></span>${btn(T('پایان موضوع', 'End the topic'), 'cend|' + live.ID, 'quiet')}</div>` : ''}${room.Old ? `<p class="note cnote">${T('کندوی این شخص هنوز گفتگو را نمی‌شناسد، یا از وقتی به‌روز شده به تو وصل نشده. پیام‌هایت در صف می‌مانند تا آن موقع.', 'Their Kandoo does not know the chat yet, or has not connected since its update. Your messages wait until then.')}</p>` : ''}
    ${to ? `<div class="cbar" data-key="reply"><span style="color:var(--tint)">${REPLY}</span><span class="cut">${quoted(to)}</span>${ico(CROSS, 'creply|', T('جواب نده', 'No reply'))}</div>` : ''}
    ${files.map((f, i) => `<div class="cbar" data-key="${esc(fileName(f))}"><span class="mt">${CLIP}</span><span class="cut"><bdi>${esc(fileName(f))}</bdi></span>${ico(CROSS, 'cunfile|' + i, T('برداشتن فایل', 'Take the file off'))}</div>`).join('')}
    ${C.rec ? `<div class="cbar crec" data-key="rec"><span class="bell red"></span><span style="flex:1"><span role="status">${C.rec.full ? T('به سقف ۵ دقیقه رسید', 'This is the limit of 5 minutes') : T('در حال ضبط', 'Recording')}</span> <b id="rec-time">${clock(C.rec.secs)}</b></span>${btn(TRASH + ' ' + T('دور بریز', 'Discard'), 'crecoff', 'quiet')}${btn(t('send'), 'crecsend', 'pri')}</div>`
    : `<div class="cbar" data-key="write">${ico(MIC, 'crec', T('ضبط پیام صوتی', 'Record a voice message'))}${ico(CLIP.replace('width="12" height="12"', 'width="16" height="16"'), 'cfiles', T('پیوست عکس یا فایل', 'Attach pictures or files'))}
      <textarea id="chat-in" class="field" rows="1" dir="auto" data-chat="draft" placeholder="${T('پیام بنویس', 'Write a message')}" aria-label="${T('پیام به ', 'Message to ')}${esc(roomName(id))}">${esc(C.drafts[id] || '')}</textarea>${btn(t('send'), 'csend', 'pri', 'id="chat-send"')}</div>`}`;
}

// talk is the messages of the open chat.
export const talk = (here, hit) => `<div class="talk" ${C.older ? 'data-calm' : ''} tabindex="0" role="log" aria-label="${T('پیام‌ها', 'Messages')}">${here.length > C.shown ? btn(T('پیام‌های قدیمی‌تر', 'Older messages'), 'colder', 'quiet', 'style="align-self:center"') : ''}
      ${lines(here.slice(-C.shown), hit) || (C.peer === S.peer ? `<p class="quiet" style="margin:auto">${T('هنوز پیامی نیست. اولی را تو بنویس.', 'No messages yet. Write the first one.')}</p>` : '')}</div>`;

export function vChats(){
  const all = rooms(), list = all.filter(r => finds(plain(S.pq || ''), plain(roomName(r.PeerID))));
  const people = `<section class="list people" data-key="people"><div class="head"><h1>${t('chats')}</h1></div>
    <input id="find-pq" class="srch" placeholder="${T('جستجوی آدم‌ها', 'Search people')}" aria-label="${T('جستجوی آدم‌ها', 'Search people')}" value="${esc(S.pq || '')}" data-chat="people" autocomplete="off" spellcheck="false">
    <div class="rows" style="margin-top:8px">${list.map(r => `<button class="person ${r.PeerID === S.peer ? 'on' : ''}" data-a="chat|${r.PeerID}" ${r.PeerID === S.peer ? 'aria-current="true"' : ''}>${face(I.peer[r.PeerID], true)}
      <span class="l"><b><bdi>${esc(roomName(r.PeerID))}</bdi></b><span class="cut mt" dir="auto">${r.Last ? esc((r.Last.Mine ? T('تو: ', 'You: ') : '') + snippet(r.Last)) : T('هنوز پیامی نیست', 'No messages yet')}</span></span>
      <span class="pr"><span class="rwhen">${r.Last ? when(r.Last.CreatedAt) : ''}</span>${r.Unread ? `<span class="new">${fa(r.Unread)}</span>` : ''}</span></button>`).join('') || `<p class="quiet" style="padding:10px 0" role="status">${all.length ? T('کسی پیدا نشد', 'Nobody found') : ''}</p>`}</div></section>${grip('people')}`;
  const room = I.room[S.peer];
  if(!room && all.length) return people + `<section class="chatp" data-key="nobody"><p class="quiet" style="margin:auto">${T('یک نفر را برای گفتگو انتخاب کن', 'Choose somebody to chat with')}</p></section>`;
  if(!room) return people + `<section class="detail"><div class="head"><h1>${T('هنوز کسی نیست', 'Nobody here yet')}</h1></div><p class="quiet">${T('با هر کسی که کانال باز داشته باشی، اینجا می‌توانی گفتگو کنی.', 'You can chat here with everybody you have an open channel with.')}</p><div class="row2" style="margin-top:14px">${btn(t('newChannel'), 'wiz', 'pri')}</div></section>`;
  const c = line(S.peer), found = hits(), hit = found[C.at]?.ID, here = C.peer === S.peer ? C.all : [];
  const n = found.length ? T(`${fa(C.at + 1)} از ${fa(found.length)}`, `${C.at + 1} of ${found.length}`) : (C.find || '').trim() ? t('noHit') : '';
  if(onStage()) return people + stage();
  return people + `<section class="chatp" ${room.Open && !C.picked ? `data-file-drop-target="${T('فایل را اینجا رها کن', 'Let go of the file here')}"` : ''} aria-label="${T('گفتگو با ', 'Chat with ')}${esc(roomName(S.peer))}">
    <div class="chead">${face(I.peer[S.peer], true)}<div class="l"><b><bdi>${esc(roomName(S.peer))}</bdi></b><div class="mt">${c ? esc(chState(c)) : T('کانال بازی نیست', 'No open channel')}</div></div>
      ${room.Open ? callButtons(room, c?.Online) : ''}${ico(MAG.replace('width="12" height="12"', 'width="15" height="15"'), 'cfind', T('جستجو در پیام‌های این گفتگو', 'Search the messages of this chat'), C.find !== null)}${ico(SELECT, 'cpickmode', T('انتخاب چند پیام، برای سپردن به ایجنت', 'Select messages, to hand them to an agent'), !!C.picked)}${C.topics.length && here.length ? ico(LIST, 'ctopics', T('فهرست موضوع‌های این گفتگو', 'The topics of this chat'), C.list) : ''}${room.Open && !C.picked ? ico(BOOK, 'ctopic', T('شروع موضوع تازه: پیام‌های بعدی زیر یک نام جمع می‌شوند', 'Start a topic: the next messages come together under one name'), !!C.topic) : ''}${written().length && here.length ? ico(ROBOT, 'chandall', T('سپردن کل گفتگو به ایجنت', 'Hand the whole chat to an agent')) : ''}${here.length ? ico(TRASH.replace('width="12" height="12"', 'width="16" height="16"'), 'cwipe|' + S.peer, T('پاک کردن این گفتگو از این مک', 'Clear this chat from this Mac')) : ''}</div>
    ${C.find !== null ? `<div class="cbar cfind" data-key="find"><input id="chat-find" class="srch" data-chat="find" placeholder="${T('در پیام‌ها بگرد', 'Search the messages')}" aria-label="${T('جستجو در گفتگو', 'Search in this chat')}" value="${esc(C.find)}" autocomplete="off" spellcheck="false"><span class="mt" role="status" style="min-width:52px;text-align:center">${n}</span>${ico(UP, 'chit|1', T('قدیمی‌تر', 'Older'))}${ico(DOWN, 'chit|-1', T('تازه‌تر', 'Newer'))}</div>` : ''}
    ${C.list && C.topics.length && here.length ? topicList() : ''}
    ${talk(here, hit)}
    ${composer(room)}</section>`;
}

/* ---------- behaviour ---------- */
export function chatting({call, render, toast, open, close, install, pop, make}){
  const $ = id => document.getElementById(id), talks = () => document.querySelector('.talk');
  const reach = id => { const i = C.all.findIndex(m => m.ID === id); if(i >= 0) C.shown = Math.max(C.shown, C.all.length - i + 20); C.goto = id; };
  const toHit = () => { const m = hits()[C.at]; if(m) reach(m.ID); };
  const quiet = () => { C.audio?.el.pause(); C.audio = null; };

  async function refresh(){
    const id = S.peer;
    if(pop || S.view !== 'chats' || !id) return;
    const r = await call('chat.list', {ID:id}, true);
    if(!r.ok || S.peer !== id) return;
    if(C.peer !== id) C.end = true;
    C.peer = id; C.all = r.value.Messages || []; C.topics = r.value.Topics || [];
    if(C.topic?.from && at(C.topic.from) < 0) C.topic = null;
    if(C.reply[id] && at(C.reply[id]) < 0) delete C.reply[id];
    if(!C.topics.length) C.list = false;
    C.at = Math.min(C.at, Math.max(0, hits().length - 1));
    if(C.picked) C.picked = new Set([...C.picked].filter(x => C.all.some(m => m.ID === x)));
    render();
  }
  // look tells Go which conversation is really in front of the user.
  function look(){
    const id = !pop && S.view === 'chats' && !onStage() && (S.phone || document.hasFocus()) && !document.hidden && I.room[S.peer] ? S.peer : '';
    if(id === C.looking && !(id && I.room[id].Unread)) return;
    C.looking = id;
    call('chat.look', {ID:id}, true);
  }
  function enter(id){
    if(S.peer !== id || C.peer !== id){
      quiet(); drop();
      Object.values(C.media).forEach(u => u.startsWith('blob:') && URL.revokeObjectURL(u));
      Object.assign(C, {all:[], topics:[], topic:null, list:false, anchor:'', peer:'', shown:STEP, find:null, at:0, picked:null, flash:'', goto:'', media:{}, img:{}, end:true});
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
    if(S.view === 'chats' && S.peer !== null && !I.room[S.peer] && D.Chats.length) enter(rooms()[0].PeerID);
    if(C.rec && (S.view !== 'chats' || onStage() || S.peer !== C.rec.peer)) drop();
    if(S.view !== 'chats' || onStage()) quiet();
    look();
    const el = talks();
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
    cpickmode:() => { C.picked = C.picked ? null : new Set(); C.anchor = ''; C.topic = null; render(); },
    cpick:id => { if(C.picked.delete(id)) C.anchor = ''; else { C.picked.add(id); C.anchor = id; } render(); },
    crange:id => { const [a, b] = [at(C.anchor), at(id)].sort((x, y) => x - y); C.all.slice(a, b + 1).forEach(m => m.Call || C.picked.add(m.ID)); C.anchor = id; render(); },
    ctopics:() => { C.list = !C.list; render(); },
    ctopicat:id => DO.cgoto(topicOf(id).First),
    ctopic:from => {
      const near = D.chans.filter(c => c.PeerID === S.peer && !c.DeviceID);
      if(C.topic && !from) C.topic = null;
      else { C.topic = {from:from || '', name:C.topic?.name || '', chan:C.topic?.chan ?? (near.length === 1 ? near[0].ID : '')}; S.focus = 'topic-name'; }
      render();
    },
    ctopicgo:async () => {
      const w = C.topic;
      if(!w.name.trim()) return $('topic-name').focus();
      if(!(await call('chat.topic', {PeerID:S.peer, Name:w.name, ChannelID:w.chan, From:w.from})).ok) return;
      if(C.topic === w) C.topic = null;
      if(!w.from) C.end = true;
      S.focus = 'chat-in';
      await refresh();
    },
    cend:async (id, last) => { if((await call('chat.end', {ID:id, At:last || ''})).ok) await refresh(); },
    cuntopic:async id => { if((await call('chat.untopic', {ID:id})).ok) await refresh(); },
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
      if(await send({Sound:S.phone ? sound : await base64(sound), Voice:secs})){ C.rec = null; S.focus = 'chat-in'; await refresh(); }
      else { r.full = true; render(); } // it stays to be sent again
    },
    chear:async (id, lang) => {
      const m = C.all.find(m => m.ID === id), to = lang || spoken();
      if(!m || C.hearing.has(id)) return;
      if(!to) return install();
      C.hearing.add(id); render();
      try {
        const sound = await loaded(m.File.ID);
        // Nobody chose the language: when it hears nothing, the next one may.
        let text = '', as = to;
        for(as of lang ? [to] : [to, ...langs().filter(x => x !== to)].slice(0, 3)) if(text = await words(sound, as)) break;
        C.heardAs[id] = as;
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
    ctask:() => {
      const text = C.all.filter(m => C.picked.has(m.ID)).map(m => (m.Body || m.Heard || '').trim()).filter(Boolean).join('\n');
      if(!text) return toast(T('در این پیام‌ها متنی نیست. پیام صوتی را اول با دکمهٔ کنارش بنویس', 'There is no text in these. Write a voice message down first, with the button beside it'), true);
      C.picked = null; make(text);
    },
    chandtopic:id => {
      const role = I.chan[topicOf(id).ChannelID]?.Sides[0].RoleID;
      open('hand', {topic:id, role:D.roles.some(r => r.ID === role && !r.DeviceID) ? role : '', q:''});
    },
    chandall:() => open('hand', {all:S.peer, role:'', q:''}),
    chandto:async () => {
      const m = S.m;
      if(!(await call('chat.hand', {RoleID:m.role, Note:$('h-note').value.trim(), ...(m.topic ? {TopicID:m.topic} : m.all ? {PeerID:m.all, New:!!m.fresh && fresh(m.role).length < written().length} : {IDs:m.ids})})).ok) return;
      C.picked = null; close(); toast(T('سپرده شد به ', 'Handed to ') + roleName(m.role));
      await refresh();
    },
    cwipe:peer => { const m = {peer, age:'0', files:''}; open('chatwipe', m); return measure(m); },
    cw:(k, v) => { S.m[k] = v; render(); return measure(S.m); },
    cwipego:async () => {
      const r = await call('chat.wipe', wipeOf(S.m));
      if(!r.ok) return;
      const text = T(`پاک شد. ${bytes(r.value.Size)} آزاد شد.`, `Cleared. ${bytes(r.value.Size)} are free now.`);
      if(S.view === 'chats'){ quiet(); close(); toast(text); return refresh(); }
      S.msg.chat = {text};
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
      if(k === 'topic') C.topic.name = e.target.value;
      if(k === 'topicchan') C.topic.chan = e.target.value;
      if(k === 'find'){ C.find = e.target.value; C.at = 0; toHit(); render(); }
    });
    document.addEventListener('keydown', e => {
      if(e.key !== 'Enter' || e.isComposing) return;
      if(C.rec && !S.modal && !e.repeat && !e.target.closest('button, input, textarea, select')) document.querySelector('[data-a="crecsend"]')?.click();
      if(e.target.id === 'chat-in' && !e.shiftKey && !S.phone){ e.preventDefault(); $('chat-send')?.click(); }
      if(e.target.id === 'topic-name'){ e.preventDefault(); $('topic-go')?.click(); }
      if(e.target.id === 'chat-find'){ e.preventDefault(); DO.chit(e.shiftKey ? -1 : 1); }
    });
    document.addEventListener('scroll', e => { if(e.target === talks()) scrolled(e.target); }, true);
    window.addEventListener('focus', look); window.addEventListener('blur', look);
  }
  // back leaves what is open inside the page, and says whether there was something.
  function back(){
    if(S.view !== 'chats' || !I.room[S.peer]) return false;
    if(onStage()) enter(null); // the call goes on in its bar
    else if(C.rec) drop(); else if(C.picked) C.picked = null; else if(C.topic) C.topic = null; else if(C.find !== null) C.find = null; else if(C.list) C.list = false; else if(C.reply[S.peer]) delete C.reply[S.peer]; else enter(null); // null is a chat the user closed, and no other one opens in its place
    render();
    return true;
  }
  return {DO, refresh, settle, back, dropped, quiet, enter, attach};
}
