// Calls with other people: ringing, the sound and the pictures, and what the user sees of them.
// Go rings and carries the packets. The two pages agree on the rest with each other.
import {D, I, S, SIDE, T, fa, esc, zero, when, exact, clock, snoozed} from './data.js';
import {btn, face} from './views.js';
import {play} from './sounds.js';
import {macSound} from './macsound.js';
import {cleanVoice} from './clean.js';
import {tips} from './tip.js';

export const svg = (d, size = 16) => `<svg viewBox="0 0 20 20" width="${size}" height="${size}" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">${d}</svg>`;
const OFF = '<path d="m3.4 3.4 13.2 13.2"/>';
const PHONE = '<path d="M6.9 3.4 4.8 3.6A1.6 1.6 0 0 0 3.3 5.3c.4 5.9 5.5 11 11.4 11.4a1.6 1.6 0 0 0 1.7-1.5l.2-2.1-3.7-1.7-1.5 1.6a9.4 9.4 0 0 1-4.4-4.4l1.6-1.5Z"/>';
const HANGUP = '<path d="M2.6 12.2c-.5-.6-.5-1.4 0-2 3.8-3.9 11-3.9 14.8 0 .5.6.5 1.4 0 2l-1 1.1-3.3-1.3v-2.2a10.6 10.6 0 0 0-6.2 0V12l-3.3 1.3Z"/>';
export const CAM = '<rect x="2.4" y="5.2" width="10.4" height="9.6" rx="2"/><path d="m12.8 9 4.8-2.6v7.2L12.8 11"/>';
export const MIC = '<rect x="7.4" y="2.6" width="5.2" height="9" rx="2.6"/><path d="M4.4 9.4a5.6 5.6 0 0 0 11.2 0M10 15v2.6"/>';
const SCREEN = '<rect x="2.6" y="3.8" width="14.8" height="10" rx="1.6"/><path d="M7 16.8h6M10 11V6.8M7.9 8.7 10 6.6l2.1 2.1"/>';
export const SPEAKER = '<path d="M3 8v4h2.8l4.2 3.6V4.4L5.8 8Z"/><path d="M12.8 7.4a3.6 3.6 0 0 1 0 5.2M14.9 5.2a6.7 6.7 0 0 1 0 9.6"/>';

const BIG = '<path d="M12 3.4h4.6V8M8 16.6H3.4V12M16.2 3.8 11.6 8.4M3.8 16.2l4.6-4.6"/>';
const WHOLE = '<path d="M3.4 7V4.6a1.2 1.2 0 0 1 1.2-1.2H7M13 3.4h2.4a1.2 1.2 0 0 1 1.2 1.2V7M16.6 13v2.4a1.2 1.2 0 0 1-1.2 1.2H13M7 16.6H4.6a1.2 1.2 0 0 1-1.2-1.2V13"/>';
const PART = '<path d="M7 3.4v2.4A1.2 1.2 0 0 1 5.8 7H3.4M16.6 7h-2.4A1.2 1.2 0 0 1 13 5.8V3.4M13 16.6v-2.4a1.2 1.2 0 0 1 1.2-1.2h2.4M3.4 13h2.4A1.2 1.2 0 0 1 7 14.2v2.4"/>';
const TIDY = '<rect x="3" y="3.4" width="4.2" height="5.6" rx="1"/><rect x="3" y="11.4" width="4.2" height="5.2" rx="1"/><rect x="9.6" y="3.4" width="7.4" height="13.2" rx="1"/>';

export const APART = '<path d="M8.4 4H5a1.6 1.6 0 0 0-1.6 1.6V15A1.6 1.6 0 0 0 5 16.6h9.4A1.6 1.6 0 0 0 16 15v-3.4M11.6 3.4h5v5M16.2 3.8 9.4 10.6"/>';
export const HOME = '<path d="M8.4 4H5a1.6 1.6 0 0 0-1.6 1.6V15A1.6 1.6 0 0 0 5 16.6h9.4A1.6 1.6 0 0 0 16 15v-3.4M14.6 10.6h-5v-5M10 10.2l6.8-6.8"/>';

const TURN = '<path d="M4 8.2A6.4 6.4 0 0 1 15.6 7M16 11.8A6.4 6.4 0 0 1 4.4 13"/><path d="M15.9 3.6v3.6h-3.6M4.1 16.4v-3.6h3.6"/>';

const UP = '<path d="m6 12 4-4 4 4"/>', CHECK = '<path d="m4.6 10.6 3.6 3.6 7.2-8"/>';

const TRIES = 10; // so often a microphone is taken anew until it gives a sound
const EAR = 5; // seconds between two looks at the own voice
const PATIENCE = 4e3; // the next microphone mostly comes sooner, and then nobody needs to know
const HEARD = 30e3; // after this without a connection the call is over
const name = id => I.peer[id]?.Name || '?';

// K is the call of this page: from the first click until somebody hangs up.
let K = null, gone = '', known = '';
const [sound, played] = SIDE ? [] : [0, 1].map(() => document.body.appendChild(Object.assign(document.createElement('audio'), {autoplay:true, hidden:true}))); // the voice, and what goes with their screen

/* ---------- what the user sees ---------- */
// The call has its place in the window of Kandoo, or a window of its own.
const doc = () => K?.win?.document || document;
const here = () => K && !K.win && S.view === 'chats' && S.peer === K.peer && !S.ob;
// onStage says that the call covers the chat with this person.
export const onStage = () => !SIDE && !!here();

// callButtons start a call. When they cannot, they are dim and say why.
export function callButtons(room, online){
  const who = name(room.PeerID);
  const why = K ? T('الان در تماس هستی', 'You are in a call') : !room.Calls ? T(`کندوی ${who} هنوز تماس ندارد. اول باید به‌روز شود`, `The Kandoo of ${who} has no calls yet. It needs an update first`)
    : !online ? T(`${who} الان آنلاین نیست`, `${who} is not online`) : '';
  return [['', PHONE, T('تماس صوتی', 'Voice call')], ['1', CAM, T('تماس تصویری', 'Video call')]].map(([video, icon, label]) =>
    `<button class="ico callico" data-a="callgo|${video}" ${why ? 'aria-disabled="true"' : ''} data-tip="${esc(why || label)}" aria-label="${esc(why ? label + '. ' + why : label)}">${svg(icon)}</button>`).join('');
}

const state = () => !K.since ? K.mine ? K.reached ? T('زنگ می‌خورد…', 'Ringing…') : T('در حال تماس…', 'Calling…') : T('در حال وصل شدن…', 'Connecting…') : !K.up ? T('در حال وصل شدن…', 'Connecting…') : K.weak ? T('ارتباط قطع و وصل می‌شود…', 'The connection is weak…') : clock((Date.now() - Date.parse(K.since)) / 1000);
const time = () => `<span class="calltime" role="timer" data-calm>${state()}</span>`;
const round = (icon, action, label, cls = '', on, keys = '') => `<button class="cb ${cls}" data-a="${action}" data-tip="${esc(label)}" ${keys && `data-keys="${keys}"`} aria-label="${esc(label)}" ${on === undefined ? '' : `aria-pressed="${!!on}"`}>${svg(icon, 18)}</button>`;
const mic = () => round(K.muted && !K.talk ? MIC + OFF : MIC, 'callmic', K.muted ? T('روشن کردن میکروفون', 'Turn the microphone on') : T('بستن میکروفون', 'Mute the microphone'), K.talk ? 'on' : '', K.muted, '⌘D');
// noise is how the user's voice is cleaned: strong unless they chose the usual way of the Mac. A phone does it by itself.
const strong = () => !S.phone && D.Settings.noise !== 'normal';
function noiseMenu(){
  const row = (is, value, name, what) => `<button class="nsrow" data-a="callclean|${value}" data-key="ns-${value}" aria-pressed="${is}"><span class="nsck">${is ? svg(CHECK) : ''}</span><span>${name}<small>${what}</small></span></button>`;
  return `<div class="noise" data-key="noise" role="group" aria-labelledby="ns-h"><p id="ns-h">${T('حذف نویز میکروفون', 'Noise removal for your microphone')}</p>${
    row(!strong(), 'normal', T('معمولی', 'Usual'), T('صدایت طبیعی‌تر می‌ماند', 'Your voice stays more natural'))}${
    row(strong(), 'strong', T('قوی', 'Strong'), T('پنکه، تایپ و سروصدای اطراف هم حذف می‌شود', 'Also takes out fans, typing and the sounds around you'))}</div>`;
}
const micSet = () => `<span class="micset" data-key="micset">${mic()}<button class="nsar" data-a="callnoise" aria-expanded="${!!K.menu}" data-tip="${T('حذف نویز میکروفون', 'Noise removal for your microphone')}" aria-label="${T('حذف نویز میکروفون', 'Noise removal for your microphone')}">${svg(UP, 13)}</button></span>${K.menu ? noiseMenu() : ''}`;
const hang = () => round(HANGUP, 'callend', K.since ? T('پایان تماس', 'Hang up') : T('لغو تماس', 'Cancel the call'), 'end');

/* ---------- the windows of the call ---------- */
// windows are the pictures there are now: the screen and the face of the other, the face and the screen of the user.
const windows = () => ['screen', 'them', 'me', 'mine'].filter(id => ({screen:K.them.screen, them:true, me:K.cam || K.screen || K.them.screen, mine:K.screen})[id]);
const main = all => all.includes(K.big) ? K.big : all.includes('screen') ? 'screen' : all.includes('mine') ? 'mine' : 'them';
// They stand in order until the user moves one. A moved one keeps its part of the stage, also when that changes its size.
// A shared screen takes the whole stage, as far as its shape allows. The small ones and the buttons lie over it, or in
// the part that it leaves free if they fit there.
const SMALL = [146, 92], GAP = 12, EDGE = 14, LEAST = 110; // no window is narrower than LEAST
const BUTTONS = [420, 72]; // the most room the buttons of the call take, at the bottom in the middle
const shared = () => K.them.screen || K.screen;
const fit = (w, h, ratio) => w / h > ratio ? [h * ratio, h] : [w, w / ratio];
const ratio = id => K.ratio[id] || 16 / 9;
const px = (x, y, w, h, z) => `left:${x.toFixed(1)}px;top:${y.toFixed(1)}px;width:${w.toFixed(1)}px;height:${h.toFixed(1)}px;z-index:${z}`;
function spot(id, {x, y, w, r, z}){
  const {w:W, h:H} = K.box, [a, b] = fit(Math.min(Math.max(w * W, LEAST), W), H, K.ratio[id] && /screen|mine/.test(id) ? K.ratio[id] : r);
  return px(Math.min(x * W, W - a), Math.min(y * H, H - b), a, b, z);
}
function where(id, all){
  const big = main(all), small = all.filter(x => x !== big), i = small.indexOf(id);
  if(K.full || id === big && !shared() && !K.place[id]) return 'left:0;top:0;width:100%;height:100%';
  if(K.place[id]) return spot(id, K.place[id]);
  if(!shared()) return `left:${EDGE}px;top:calc(100% - 109px);width:168px;height:105px;z-index:1`;
  const {w:W, h:H} = K.box, [sw, sh] = SMALL, [bw, bh] = fit(W, H, ratio(big)), line = small.length * (sw + GAP);
  const lift = wide => wide + GAP > (W - BUTTONS[0]) / 2 ? BUTTONS[1] : 0; // the small ones stand above the buttons, or left of them
  const below = sh + 2 * GAP + lift(line), row = H - bh >= below && line + GAP <= W, aside = !row && W - bw >= sw + 2 * GAP ? sw + GAP : 0;
  const left = (W - bw + aside) / 2, top = (H - bh - (row ? below : 0)) / 2;
  if(id === big) return px(left, top, bw, bh, 0);
  const [a, b] = /screen|mine/.test(id) ? fit(sw, sh, ratio(id)) : SMALL;
  const x = GAP + (row ? i * (sw + GAP) : 0);
  const y = row ? top + bh + GAP : Math.max(0, H - lift(sw + GAP) - (small.length - i) * (sh + GAP));
  return px(x + (sw - a) / 2, y + (sh - b) / 2, a, b, 1);
}
// nearer is a picture that is seen s times as large and moved by x and y, as parts of its window, after one more step:
// times larger at the point px, py, which stays where it is, and moved by dx, dy. It never leaves a gap at an edge.
export function nearer({s, x, y}, times, px, py, dx = 0, dy = 0){
  const to = Math.max(1, Math.min(5, s * times)), at = (was, p, d) => Math.max(1 - to, Math.min(0, p - (p - was) * to / s + d));
  return {s:to, x:at(x, px, dx), y:at(y, py, dy)};
}
const lens = z => `translate(${(z.x * 100).toFixed(2)}%,${(z.y * 100).toFixed(2)}%) scale(${z.s.toFixed(3)})`;
const pct = z => T(fa(Math.round(z.s * 100)) + '٪', Math.round(z.s * 100) + '%');
// zoomed is how the user sees the screen id now.
const zoomed = id => K.zoom?.id === id && id === (K.full || main(windows())) ? K.zoom : null;

function tile(id, all){
  const who = name(K.peer), person = {them:I.peer[K.peer], me:D.Me}[id], on = !person || (id === 'me' ? K.cam : K.them.cam);
  const is = {screen:T(`صفحهٔ ${who}`, `The screen of ${who}`), them:who, me:T('تو', 'You'), mine:T('صفحهٔ تو', 'Your screen')}[id];
  const whole = K.full === id, big = main(all) === id, alone = big && !K.place[id], plain = alone && !shared(), z = zoomed(id);
  const tool = (icon, action, label, keys = '') => `<button class="tbn" data-a="${action}|${id}" data-tip="${label}" ${keys && `data-keys="${keys}"`} aria-label="${label}: ${esc(is)}">${svg(icon, 15)}</button>`;
  return `<div class="tile ${id} ${big || whole ? 'big' : ''} ${plain || whole ? 'plain' : alone ? 'bare' : ''} ${K.held === id ? 'held' : ''} ${z ? 'near' : ''}" data-key="tile-${id}" data-tile="${id}" tabindex="0" role="group" aria-label="${esc(is)}" style="${where(id, all)}">
    ${on ? `<video id="v-${id}" autoplay playsinline muted aria-label="${esc(is)}" ${z ? `style="transform:${lens(z)}"` : ''}></video>${plain ? '' : `<span class="nm">${id === 'mine' && K.sound ? svg(SPEAKER, 12) : ''}<bdi>${esc(is)}</bdi></span>`}` : `${face(person, true)}<b><bdi>${esc(id === 'me' ? is : who)}</bdi></b>`}
    <span class="tbs">${whole || big ? '' : tool(BIG, 'callbig', T('بزرگ کردن', 'Make it the big one'))}${tool(whole ? PART : WHOLE, 'callfull', whole ? T('خروج از تمام‌صفحه', 'Leave full screen') : T('تمام‌صفحه', 'Full screen'), big || whole ? '⌃⌘F' : '')}</span>${id === 'screen' && K.them.sound ? `<span class="tbs snd">${tool(K.hushed ? SPEAKER + OFF : SPEAKER, 'callhush', K.hushed ? T('پخش صدای صفحه', 'Hear the sound of the screen') : T('قطع صدای صفحه، فقط برای تو', 'Mute the sound of the screen, only for you'))}</span>` : ''}${z ? `<span class="tbs zm"><button class="tbn pct" data-a="callzoom" data-tip="${T('برگشت به اندازهٔ کامل', 'Back to the whole screen')}" aria-label="${T('برگشت به اندازهٔ کامل', 'Back to the whole screen')}"><span>${pct(z)}</span> ×</button></span>` : ''}${whole ? '' : '<span class="rz" aria-hidden="true"></span>'}</div>`;
}

const BACK = () => T('برگرداندن به کندو', 'Back into Kandoo');
export function stage(){
  const who = name(K.peer), all = windows(), whole = all.includes(K.full), seen = K.them.cam || all.length > 1, loud = K.screen && D.HearsMac;
  return `<section class="chatp stage ${whole ? 'full laid' : shared() ? 'laid' : ''}" id="stage" data-key="call" aria-label="${T('تماس با ', 'Call with ')}${esc(who)}">
    <div class="calltop">${time()}${seen ? ` · <bdi>${esc(who)}</bdi>` : ''}</div>
    <div class="tiles">${(whole ? [K.full] : all).map(id => tile(id, all)).join('')}</div>
    <div class="callbtns">${micSet()}${round(K.cam ? CAM : CAM + OFF, 'callcam', K.cam ? T('خاموش کردن دوربین', 'Turn the camera off') : T('روشن کردن دوربین', 'Turn the camera on'), K.cam ? 'on' : '', K.cam, '⌘E')}${round(SCREEN, 'callshare', K.screen ? T('پایان اشتراک صفحهٔ تو', 'Stop sharing your screen') : T('اشتراک صفحه', 'Share the screen'), K.screen ? 'on' : '', K.screen, '⌃⌘T')}${loud ? round(K.sound ? SPEAKER : SPEAKER + OFF, 'callsound', K.sound ? T('قطع صدای مک', 'Stop sending the sound of the Mac') : T('فرستادن صدای مک', 'Send the sound of the Mac'), K.sound ? 'on' : '', K.sound) : ''}${all.length > 1 && !whole ? round(TIDY, 'calltidy', T('مرتب کردن پنجره‌ها', 'Put the windows in order')) : ''}${whole ? '' : round(K.win ? HOME : APART, 'callwin', K.win ? BACK() : T('باز کردن در پنجرهٔ جدا', 'Open in a window of its own'), '', undefined, '⇧M')}${hang()}${loud ? `<p class="callnote" aria-live="polite"><span>${K.sound ? T('همهٔ صداهای این مک فرستاده می‌شود، جز صدای خود کندو', 'Every sound of this Mac is sent, except those of Kandoo') : T('صدای مک فرستاده نمی‌شود', 'The sound of the Mac is not sent')}</span></p>` : ''}</div></section>`;
}

// callBar keeps the call at hand on every other page.
export const callBar = () => !K || SIDE || here() ? '' : `<div class="callbar" data-key="callbar">${face(I.peer[K.peer])}<span class="cut"><b><bdi>${esc(name(K.peer))}</bdi></b> <span class="mt">${time()}</span></span>${mic()}${K.win ? btn(BACK(), 'callwin', 'quiet') : btn(T('برگشت', 'Back'), 'callback', 'quiet')}${hang()}</div>`;

// phoneCall is the call on a phone. It has the whole page, because it ends with it.
export const inCall = () => !!K;
// A phone shows no tips, so every button has its word under it.
const named = (word, button) => `<span>${button}<small aria-hidden="true">${word}</small></span>`;
export function phoneCall(){
  const id = K.them.screen ? 'screen' : K.them.cam ? 'them' : '', who = esc(name(K.peer));
  const video = (id, label, cls = '') => `<video id="v-${id}" data-key="v-${id}" class="${cls}" autoplay playsinline muted aria-label="${label}"></video>`;
  return `<section class="pcallp ${id && 'seen'}" data-key="call" aria-label="${T('تماس با ', 'Call with ')}${who}">
    ${id ? video(id, id === 'screen' ? T(`صفحهٔ ${who}`, `The screen of ${who}`) : who) : ''}${K.cam ? video('me', T('تو', 'You'), K.back ? 'back' : '') : ''}
    <div class="pwho" data-key="who">${id ? '' : face(I.peer[K.peer], true)}<h1><bdi>${who}</bdi></h1><p>${time()}</p><p>${T('از این صفحه بیرون نرو، تماس قطع می‌شود', 'Stay on this page, or the call ends')}</p>
    <div class="pbtns">${named(K.muted ? T('بسته است', 'Muted') : T('میکروفون', 'Mic'), round(K.muted ? MIC + OFF : MIC, 'callmic', K.muted ? T('روشن کردن میکروفون', 'Turn the microphone on') : T('بستن میکروفون', 'Mute the microphone'), K.muted ? 'shut' : '', K.muted))}${
      named(T('دوربین', 'Camera'), round(K.cam ? CAM : CAM + OFF, 'callcam', K.cam ? T('خاموش کردن دوربین', 'Turn the camera off') : T('روشن کردن دوربین', 'Turn the camera on'), K.cam ? '' : 'shut', K.cam))}${
      K.cam && K.turns ? named(T('چرخاندن', 'Flip'), round(TURN, 'callturn', K.back ? T('رفتن به دوربین جلو', 'Use the front camera') : T('رفتن به دوربین پشت', 'Use the back camera'))) : ''}${
      named(T('تمام', 'End'), hang())}</div></div></section>`;
}

// ringing is the call that waits for an answer.
export const ringing = () => { const c = D.Call; return SIDE || K || !c || c.Mine || !zero(c.Since) || c.ID === gone ? null : c; };
// ringPage is what rings on a phone, whatever it showed before.
export function ringPage(){
  const c = ringing();
  return `<section class="pcallp" data-key="ring" role="alertdialog" aria-labelledby="ring-who" aria-describedby="ring-what"><div class="pwho">${face(I.peer[c.PeerID], true)}
    <h1 id="ring-who">${T(`<bdi>${esc(name(c.PeerID))}</bdi> زنگ می‌زند`, `<bdi>${esc(name(c.PeerID))}</bdi> is calling`)}</h1><p id="ring-what">${c.Video ? T('تماس تصویری', 'Video call') : T('تماس صوتی', 'Voice call')}</p>
    <div class="pask">${c.Video ? btn(svg(CAM, 20) + T('جواب با تصویر', 'Answer with video'), 'callyes|1', 'pri') + btn(T('فقط صدا', 'Voice only'), 'callyes') : btn(T('جواب', 'Answer'), 'callyes', 'pri')}${btn(T('رد کن', 'Decline'), 'callend', 'pend')}</div>
    <p>${T('مکت هم زنگ می‌خورد. هر جا جواب بدهی، بقیه ساکت می‌شوند.', 'Your Mac rings too. Once you answer on one, the others stop.')}</p></div></section>`;
}
// ringCard is what rings, on whatever page the user is.
export function ringCard(){
  const c = ringing();
  if(!c) return '';
  return `<div class="ring" data-key="ring" role="alertdialog" aria-labelledby="ring-who" aria-describedby="ring-what">${face(I.peer[c.PeerID], true)}
    <h2 id="ring-who">${T(`<bdi>${esc(name(c.PeerID))}</bdi> زنگ می‌زند`, `<bdi>${esc(name(c.PeerID))}</bdi> is calling`)}</h2><p class="mt" id="ring-what">${c.Video ? T('تماس تصویری', 'Video call') : T('تماس صوتی', 'Voice call')}</p>
    <div class="row2">${c.Video ? btn(T('جواب با تصویر', 'Answer with video'), 'callyes|1', 'pri') + btn(T('فقط صدا', 'Voice only'), 'callyes') : btn(T('جواب', 'Answer'), 'callyes', 'pri')}${btn(T('رد کن', 'Decline'), 'callend', 'del')}</div></div>`;
}

const length = s => {
  if(s < 60) return T(`${fa(s)} ثانیه`, s === 1 ? '1 second' : `${s} seconds`);
  const all = Math.round(s / 60), h = Math.floor(all / 60), m = all % 60, min = T(`${fa(m)} دقیقه`, m === 1 ? '1 minute' : `${m} minutes`);
  return h ? T(`${fa(h)} ساعت`, h === 1 ? '1 hour' : `${h} hours`) + (m ? T(' و ', ' and ') + min : '') : min;
};
export const callName = m => !m.CallSecs ? T('تماس بی‌پاسخ', 'Missed call') : m.Call === 'video' ? T('تماس تصویری', 'Video call') : T('تماس صوتی', 'Voice call');
export const callLine = m => `<div class="callline ${m.CallSecs ? '' : 'badtxt'}" data-key="cl-${m.ID}">${svg(m.Call === 'video' ? CAM : PHONE, 14)}<span>${callName(m)}${m.CallSecs ? ' · ' + length(m.CallSecs) : ''} · <time datetime="${m.CreatedAt}" data-tip="${exact(m.CreatedAt)}">${when(m.CreatedAt)}</time></span></div>`;

/* ---------- the call itself ---------- */
export function calls({call, go, render, toast, show, quiet, clicked}){
  const settings = {Microphone:T => T('میکروفون', 'Microphone'), Camera:T => T('دوربین', 'Camera')};
  // media is asked by the window that the user sees. WebKit lets a hidden one wait, or refuses it.
  const media = () => (document.hidden && K?.win || window).navigator.mediaDevices;
  // source asks for the microphone or the camera, or says why there is none.
  async function source(what, wants){
    try { return (await media().getUserMedia(wants)).getTracks()[0]; }
    catch(e){
      if(K) K.trouble = what + ' ' + e?.name;
      if(K && what === 'Microphone') K.none = e?.name === 'NotFoundError';
      const it = settings[what](T), ways = S.phone ? T(`در تنظیمات گوشی، اجازهٔ ${it} را به کندو بده`, `Allow Kandoo the ${it.toLowerCase()} in the settings of the phone`)
        : T(`کندو اجازهٔ ${it} ندارد. در تنظیمات مک، بخش Privacy & Security، قسمت ${what}، کندو را روشن کن`, `Kandoo may not use the ${it.toLowerCase()}. Turn it on in System Settings, Privacy & Security, ${what}`);
      toast(e?.name === 'NotFoundError' ? T(`${it} پیدا نشد`, `No ${it.toLowerCase()} was found`) : ways, true);
      return null;
    }
  }
  const microphone = () => source('Microphone', {audio:{echoCancellation:true, noiseSuppression:true, autoGainControl:true}});
  // camera is the one of the Mac, or the front or the back one of a phone. Only a phone with both can turn.
  async function camera(back = K?.back){
    const cam = await source('Camera', {video:{width:{ideal:1280}, height:{ideal:720}, frameRate:{ideal:30}, ...(S.phone && {facingMode:back ? 'environment' : 'user'})}});
    if(cam && S.phone && K) K.turns = (await media().enumerateDevices()).filter(d => d.kind === 'videoinput').length > 1;
    return cam;
  }

  // The voice goes out as it is until the cleaning runs, and again when that breaks off.
  const spoken = k => k.clean?.track || k.mic;
  // tidyVoice does what the user chose, one change after the other.
  function tidyVoice(k){
    const broke = e => {
      console.error('cleaning of the voice', e); k.trouble = 'Noise';
      if(K === k) toast(T('حذف نویز قوی روی این مک کار نکرد. صدایت با حذف نویز معمولی می‌رود', 'The strong noise removal did not work on this Mac. Your voice goes out with the usual one'), true);
    };
    return k.tidying = (k.tidying || Promise.resolve()).then(async () => {
      if(K !== k || strong() === !!k.clean) return;
      const was = k.clean;
      k.clean = was ? null : await cleanVoice(k.mic, e => { k.clean = null; if(K === k) swap(0, k.mic); broke(e); });
      if(K !== k) return k.clean?.stop();
      await swap(0, spoken(k));
      was?.stop();
    }).catch(broke);
  }
  // sounds tells whether anything comes from a microphone. Even a quiet room is not all zeros.
  async function sounds(mic){
    const ac = new AudioContext(), look = new AnalyserNode(ac), seen = new Float32Array(look.fftSize), from = ac.createMediaStreamSource(new MediaStream([mic]));
    from.connect(look); ac.resume().catch(() => {}); // when it does not wake, nothing is heard below
    for(let i = 0; i < 20 && !seen.some(x => x !== 0); i++){ await new Promise(r => setTimeout(r, 50)); look.getFloatTimeDomainData(seen); }
    from.disconnect(); ac.close();
    return seen.some(x => x !== 0);
  }
  // A microphone ends with the headphones it is in, or when WebKit hears nothing from it for a while. The call takes the next one, or waits until there is one.
  const keep = k => { k.mic.onended = () => { k.gone++; k.lost = Date.now(); again(k); }; };
  // unheard has the Mac tell the user that the microphone is gone. Only a window that is seen gets the next one.
  function unheard(k){
    const unseen = document.hidden && (!k.win || k.win.document.hidden), long = k.lost && !K.muted && Date.now() - k.lost > PATIENCE;
    const why = !long ? '' : k.none && !k.seeks ? 'none' : unseen ? 'hidden' : '';
    if(S.phone || why === k.why) return;
    k.why = why;
    call('call.unheard', {ID:k.id, Why:why}, true);
  }
  async function again(k){
    if(K !== k || k.seeks) return;
    k.seeks = true;
    let mic = await microphone();
    // Right after one ended, WebKit gives the next one without a sound. Given back and taken again, it has one.
    for(let n = 1; n < TRIES && K === k && mic && !await sounds(mic); n++){ mic.stop(); mic = await microphone(); }
    k.seeks = false;
    if(K !== k || !mic) return mic?.stop();
    k.mic = mic; k.lost = 0; keep(k); voice(); // it stays closed when the user closed it
    unheard(k);
    k.tidying = (k.tidying || Promise.resolve()).then(async () => { // the cleaning belongs to the one that ended
      const was = k.clean;
      k.clean = null;
      await swap(0, mic);
      was?.stop();
    }).catch(e => console.error('the next microphone', e));
    tidyVoice(k);
  }
  if(!SIDE) navigator.mediaDevices?.addEventListener('devicechange', () => K?.mic?.readyState === 'ended' && again(K));
  // hearken counts the seconds that no sound went out, for the log. Nobody at this end hears that.
  async function hearken(k){
    unheard(k);
    if(!k.mic.enabled){ k.energy = NaN; return; }
    const now = [...(await k.out[0].getStats()).values()].find(x => x.type === 'media-source')?.totalAudioEnergy;
    if(k.mic.muted || k.mic.readyState === 'ended' || now !== undefined && now === k.energy) k.quiet += EAR;
    k.energy = now;
  }
  // begin makes the call of this page once it has a voice. The camera may be missing.
  async function begin(k, video){
    K = {id:'', since:'', up:false, read:0, work:Promise.resolve(), them:{}, mic:null, clean:null, cam:null, screen:null, sound:null, place:{}, ratio:{}, box:{w:900, h:640}, big:'', full:'', held:'', top:1, gone:0, quiet:0, lost:0, none:false, why:'', energy:NaN, ...k};
    k = K;
    chime();
    if(S.phone) navigator.wakeLock?.request('screen').then(x => K === k ? k.lock = x : x.release()).catch(() => {}); // a dark screen would end the call
    show('chats'); // the chat of this person becomes the stage
    k.mic = await microphone();
    if(K === k && k.mic && video){ const cam = await camera(); if(k.cam) cam?.stop(); else k.cam = cam; } // the user may have turned it on meanwhile
    if(K === k && k.mic){ keep(k); tidyVoice(k); return k; }
    [k.mic, k.cam].forEach(x => x?.stop());
    if(K === k) over();
    return null;
  }
  // report puts in the log what became of the pictures, in numbers. Nobody can see that of the other end.
  async function report(k){
    const camera = !!k.cam, v = (k.win?.document || document).getElementById('v-them'); // before the page is drawn anew
    const shown = {Shown:!!v && !v.paused, ShownWidth:v?.videoWidth || 0}, lines = [], all = await k.pc.getStats();
    for(const x of all.values()) if(x.type === 'inbound-rtp' || x.type === 'outbound-rtp'){
      const into = x.type === 'inbound-rtp';
      lines.push({In:into, Kind:x.kind, Codec:[all.get(x.codecId)?.mimeType, x.decoderImplementation || x.encoderImplementation].filter(Boolean).join(' '), Packets:(into ? x.packetsReceived : x.packetsSent) || 0, Lost:Math.max(0, x.packetsLost || 0), Frames:(into ? x.framesDecoded : x.framesEncoded) || 0, Width:x.frameWidth || 0});
    }
    await call('call.report', {Camera:camera, TheirCamera:!!k.them.cam, Trouble:k.trouble || '', MicGone:k.gone, MicQuiet:k.quiet, ...shown, Lines:lines}, true);
  }
  // over leaves nothing of the call but the sound of its end.
  function over(last = ''){
    const k = K;
    play(last);
    part();
    K = null; gone = k.id || gone;
    clearTimeout(k.limit); clearInterval(k.ear);
    k.lock?.release().catch(() => {});
    if(k.pc) report(k).catch(e => console.error('report of the call', e)).finally(() => k.pc.close());
    [k.clean, k.mic, k.cam, k.screen, k.sound].forEach(x => x?.stop());
    sound.srcObject = played.srcObject = null; played.muted = false;
    k.win?.close();
    render();
  }
  function end(why = ''){
    const id = K ? K.id : D.Call?.ID;
    if(K) over(K.since ? 'down' : ''); else { gone = id; chime(); render(); }
    return id && call('call.end', {ID:id, Why:why}, true); // without an id it ends as soon as Go has given it one
  }
  const lost = k => { if(K !== k) return; toast(T('ارتباط تماس قطع شد', 'The connection of the call was lost'), true); return end('lost'); };

  /* the way to the other page */
  // Only the bridge leads there. Other addresses would tell where a Mac is, or send this one to places the other end names.
  const clean = d => ({type:d.type, sdp:d.sdp.split(/\r?\n/).filter(l => !/^a=(candidate|end-of-candidates)/.test(l)).join('\r\n')});
  const tell = () => K?.far?.readyState === 'open' && K.far.send(JSON.stringify({cam:!!K.cam, screen:!!K.screen, sound:!!K.sound, both:true}));
  async function connect(k){
    const pc = k.pc = new RTCPeerConnection({iceServers:[]});
    k.limit = setTimeout(() => k.up || lost(k), HEARD);
    k.far = pc.createDataChannel('state', {negotiated:true, id:0});
    k.far.onopen = tell;
    k.far.onmessage = e => {
      if(K !== k) return;
      const x = JSON.parse(e.data);
      k.them = {cam:!!x.cam, screen:!!x.screen, sound:!!x.sound, both:!!x.both}; // both: it is newer than 1.0.7, so it shows two screens at once and plays their sound
      if(!x.both && k.them.screen && k.screen && !k.mine) unshare(k); // a Kandoo up to 1.0.7 shows one screen at a time, so one of them has to give way
      render();
    };
    pc.onconnectionstatechange = () => {
      if(K !== k) return;
      if(pc.connectionState === 'failed') return lost(k);
      if(!k.up && pc.connectionState === 'connected'){ k.up = true; play('up'); k.ear = setInterval(() => hearken(k).catch(e => console.error('own voice', e)), EAR * 1e3); }
      k.weak = pc.connectionState === 'disconnected';
      render();
    };
    if(!k.mine) return;
    // All four are there from the start, so that a camera or a screen can come and go without a new agreement.
    // The last is the sound of a screen. A Kandoo up to 1.0.7 agrees to it and plays nothing.
    ['audio', 'video', 'video', 'audio'].forEach(kind => pc.addTransceiver(kind, {direction:'sendrecv'}));
    await agree(k);
  }
  async function agree(k){
    const ways = k.pc.getTransceivers();
    k.out = ways.map(w => w.sender);
    ways.forEach(w => w.direction = 'sendrecv');
    await Promise.all([spoken(k), k.cam, k.screen].map((track, i) => k.out[i]?.replaceTrack(track)));
    const [voice, face, screen, loud] = ways.map(w => new MediaStream([w.receiver.track]));
    k.in = {face, screen};
    sound.srcObject = voice; played.srcObject = loud || null;
    [sound, loud && played].forEach(x => x?.play().catch(e => console.error('sound of the call', e)));
    await k.pc.setLocalDescription();
    await call('call.say', {ID:k.id, Text:JSON.stringify(clean(k.pc.localDescription))}, true);
  }
  async function heard(k, text){
    const d = JSON.parse(text);
    if(d.type !== (k.mine ? 'answer' : 'offer') || k.pc.remoteDescription) return;
    await k.pc.setRemoteDescription(clean(d));
    if(!k.mine) await agree(k);
    const [host, port] = k.bridge.split(':');
    await k.pc.addIceCandidate({candidate:`candidate:1 1 udp 2130706431 ${host} ${port} typ host`, sdpMid:k.pc.getTransceivers()[0].mid, sdpMLineIndex:0});
  }
  const next = (k, work) => { k.work = k.work.then(() => K === k && work(k)).catch(e => { console.error('call', e); return lost(k); }); };

  const WHY = {declined:w => T(`${w} تماس را رد کرد`, `${w} declined the call`), busy:w => T(`${w} در تماس دیگری است`, `${w} is in another call`), nobody:w => T(`${w} جواب نداد`, `${w} did not answer`), lost:() => T('ارتباط تماس قطع شد', 'The connection of the call was lost')};
  // chime rings on a phone while somebody calls. A page that nobody touched yet may stay silent.
  let chimes = '';
  function chime(){
    const id = S.phone && !snoozed('all') && ringing()?.ID || '';
    if(id === chimes) return;
    chimes = id;
    play(id && 'ring');
    navigator.vibrate?.(id ? Array(17).fill([600, 400, 600, 1400]).flat() : 0);
  }
  // follow takes what Go knows about the call.
  function follow(){
    if(SIDE) return;
    const c = D.Call?.Phone && !S.phone ? null : D.Call, k = K; // a phone of the user looks after its own
    if(c && c.ID !== known){ known = c.ID; quiet(); } // a voice message gives way
    chime();
    if(!k){
      // This page knows nothing of a call that goes on: it was loaded anew.
      if(c && c.ID !== gone && (c.Mine || !zero(c.Since))) end('lost');
      return;
    }
    if(c && c.ID === k.id){
      k.seen = true; k.since = zero(c.Since) ? '' : c.Since; k.bridge = c.Bridge;
      if(k.mine && c.Reached && !k.reached){ k.reached = true; if(!k.since) play('ringing'); }
      if(k.since && !k.answered){ k.answered = true; play(''); }
      if(k.bridge && !k.pc && !k.began){ k.began = true; next(k, connect); }
      for(const all = c.Said || []; k.began && k.read < all.length; k.read++){ const text = all[k.read]; next(k, k => heard(k, text)); }
      return;
    }
    if(!k.id || !k.seen && D.CallOver.ID !== k.id) return; // Go has not heard of it yet
    const {ID, Why} = D.CallOver;
    if(ID === k.id && k.mine && WHY[Why]) toast(WHY[Why](name(k.peer)), Why === 'lost');
    over(k.mine && {declined:'busy', busy:'busy', nobody:'nobody'}[Why] || (k.since ? 'down' : ''));
  }

  // The stage has a size of its own, and so has every picture. A new one puts the windows in place anew.
  const resized = ([{contentRect:{width:w, height:h}}]) => {
    if(!K || !w || !h || K.box.w === w && K.box.h === h) return;
    K.box = {w, h};
    const r = root();
    r.dataset.sizing = ''; clearTimeout(sizing); sizing = setTimeout(() => delete r.dataset.sizing, 150); // the windows go along at once
    render();
  };
  const shaped = v => { const id = v.id.slice(2), is = v.videoWidth / v.videoHeight; if(K && is && K.ratio[id] !== is){ K.ratio[id] = is; render(); } };
  let sizing = 0, tiles = null, sized = null;
  // settle gives the pictures on the page their streams. They are properties, so a redraw keeps them.
  function settle(){
    if(!K) return;
    if(K.full && (S.modal && !K.win || !doc().querySelector(`.stage .tile.${K.full}:not([data-gone])`)) && part()) queueMicrotask(render); // it is over, or something asks for the user
    if(K.zoom && !windows().includes(K.zoom.id)) K.zoom = null;
    const lies = laid() ? root() : null;
    if(lain !== lies){ lain = lies; awake(); } // a screen came or went, or the call moved to another window
    const now = doc().querySelector('.stage .tiles');
    if(now !== tiles){ sized?.disconnect(); tiles = now; sized = now && new (now.ownerDocument.defaultView.ResizeObserver)(resized); sized?.observe(now); } // one of the same window, because that of a hidden window rests
    const mine = (key, track) => { if(K[key + 'Of'] !== track){ K[key + 'Of'] = track; K[key + 'Now'] = track && new MediaStream([track]); } return K[key + 'Now']; };
    for(const [id, stream] of [['v-them', K.in?.face], ['v-me', mine('cam', K.cam)], ['v-screen', K.in?.screen], ['v-mine', mine('screen', K.screen)]]){
      const v = doc().getElementById(id);
      if(!v || !stream || v.srcObject === stream) continue;
      v.onresize = v.onloadedmetadata = () => shaped(v);
      v.muted = true; v.srcObject = stream;
      v.play().catch(e => { if(e.name === 'AbortError') return; if(K) K.trouble = id + ' ' + e.name; console.error('picture of the call', e); });
    }
  }
  if(!SIDE) setInterval(() => K && [document, K.win?.document].forEach(d => d?.querySelectorAll('.calltime').forEach(x => { const now = state(); if(x.textContent !== now) x.textContent = now; })), 500);

  function unshare(k){
    if(!k.screen) return;
    k.screen.stop(); k.screen = null;
    go('Sharing', false);
    silence(k);
    if(K === k){ swap(2, null); tell(); render(); }
  }
  // silence ends the sound of this Mac in the call.
  function silence(k){
    k.sound?.stop(); k.sound = null;
    if(K === k) swap(3, null);
  }
  /* moving the windows, and one on the whole screen */
  const root = () => doc().documentElement;
  const laid = () => K && (K.full || shared());
  let still = 0, parted = 0, lain = null;
  // awake shows the buttons that lie over a picture until the pointer rests.
  function awake(){
    clearTimeout(still); delete root().dataset.still;
    if(laid()) still = setTimeout(() => { if(laid()) root().dataset.still = ''; }, 3000);
  }
  // part ends the full screen.
  function part(){
    if(!K?.full) return false;
    K.full = ''; parted = Date.now(); awake();
    if(doc().fullscreenElement) doc().exitFullscreen().catch(e => console.error('leave the full screen', e));
    return true;
  }
  // put moves or sizes a window by so much from where it was, and keeps it on the stage. The big one stays behind the others.
  function put(n, r, dx, dy, size){
    const box = n.parentElement.getBoundingClientRect(), into = (v, most) => Math.max(0, Math.min(most, v)), ratio = r.width / r.height;
    const left = r.left - box.left, top = r.top - box.top;
    const w = size ? Math.max(LEAST, Math.min(r.width + dx, box.width - left, (box.height - top) * ratio)) : r.width, h = w / ratio;
    const x = size ? left : into(left + dx, box.width - w), y = size ? top : into(top + dy, box.height - h);
    n.style.cssText = spot(n.dataset.tile, K.place[n.dataset.tile] = {x:x / box.width, y:y / box.height, w:w / box.width, r:ratio, z:n.matches('.big') ? 0 : K.top});
  }
  // aim is the shared screen under the pointer, if it is the one to look at closely.
  const aim = e => { const n = K && !e.target.closest?.('button') && e.target.closest?.('.tile'), id = n?.dataset.tile; return /screen|mine/.test(id) && id === (K.full || main(windows())) ? n : null; };
  const as = n => zoomed(n.dataset.tile) || {s:1, x:0, y:0};
  // look takes a step closer, further away or to the side.
  function look(n, times, e, dx = 0, dy = 0){
    const id = n.dataset.tile, r = n.getBoundingClientRect(), was = zoomed(id);
    awake();
    const z = nearer(as(n), times, (e.clientX - r.left) / r.width, (e.clientY - r.top) / r.height, dx / r.width, dy / r.height);
    K.zoom = z.s > 1 ? {id, ...z} : null;
    if(!was || !K.zoom) return was !== K.zoom && render();
    n.querySelector('video').style.transform = lens(z); // without a new page for every step
    n.querySelector('.pct span').textContent = pct(z);
  }
  // listen hears what the user does with the call, in the window d of it.
  function listen(d){
    // Two fingers that part come as gestures in WebKit, and as a wheel with ctrl elsewhere. A mouse has ⌘ and its wheel.
    let from = 1;
    d.addEventListener('gesturestart', e => { const n = aim(e); if(n){ e.preventDefault(); from = as(n).s; } });
    d.addEventListener('gesturechange', e => { const n = aim(e); if(n){ e.preventDefault(); look(n, from * e.scale / as(n).s, e); } });
    d.addEventListener('wheel', e => {
      const n = aim(e), closer = e.ctrlKey || e.metaKey;
      if(!n || !closer && !zoomed(n.dataset.tile)) return;
      e.preventDefault();
      if(closer) look(n, Math.exp(-Math.max(-30, Math.min(30, e.deltaY)) / 100), e); else look(n, 1, e, -e.deltaX, -e.deltaY);
    }, {passive:false});
    d.addEventListener('pointerdown', e => {
      const n = e.button === 0 && aim(e);
      if(!n || !zoomed(n.dataset.tile) || e.target.matches('.rz')) return;
      e.stopImmediatePropagation(); // the picture moves, not its window
      n.setPointerCapture(e.pointerId);
      let {clientX:x, clientY:y} = e;
      n.onpointermove = m => { if(K && zoomed(n.dataset.tile)) look(n, 1, m, m.clientX - x, m.clientY - y); x = m.clientX; y = m.clientY; };
      n.onpointerup = n.onpointercancel = () => { n.onpointermove = n.onpointerup = n.onpointercancel = null; };
    });
    d.addEventListener('pointerdown', e => {
      const n = e.button === 0 && K && !K.full && !e.target.closest?.('button') && e.target.closest?.('.tile'), k = K;
      if(!n) return;
      const r = n.getBoundingClientRect(), size = e.target.matches('.rz');
      if(!size && n.matches('.plain')) return; // it fills the stage and has nowhere to go
      n.setPointerCapture(e.pointerId);
      n.onpointermove = x => {
        const dx = x.clientX - e.clientX, dy = x.clientY - e.clientY;
        if(K !== k || !k.held && Math.hypot(dx, dy) < 4) return; // a click that shook
        if(!k.held){ k.held = n.dataset.tile; k.top++; n.classList.add('held'); }
        put(n, r, dx, dy, size);
      };
      n.onpointerup = n.onpointercancel = () => { n.onpointermove = n.onpointerup = n.onpointercancel = null; if(K === k && k.held){ k.held = ''; render(); } };
    });
    d.addEventListener('dblclick', e => { const z = aim(e); if(z && zoomed(z.dataset.tile)) return DO.callzoom(); const n = K && !K.full && !e.target.closest?.('button') && e.target.closest?.('.tile'); if(n) DO.callbig(n.dataset.tile); });
    d.addEventListener('keydown', e => {
      const n = K && e.target.matches?.('.tile') && !e.metaKey && aim(e), step = {'+':1.25, '=':1.25, '-':.8}[e.key];
      if(n && (step || zoomed(n.dataset.tile) && e.key.startsWith('Arrow'))){
        const r = n.getBoundingClientRect(), [dx, dy] = {ArrowLeft:[60, 0], ArrowRight:[-60, 0], ArrowUp:[0, 60], ArrowDown:[0, -60]}[e.key] || [0, 0];
        e.preventDefault();
        return look(n, step || 1, {clientX:r.left + r.width / 2, clientY:r.top + r.height / 2}, dx, dy);
      }
      const by = {ArrowLeft:[-20, 0], ArrowRight:[20, 0], ArrowUp:[0, -20], ArrowDown:[0, 20]}[e.key];
      if(!by || !K || K.full || !e.target.matches?.('.tile')) return;
      e.preventDefault(); K.top++;
      put(e.target, e.target.getBoundingClientRect(), e.shiftKey ? by[0] + by[1] : by[0], by[1], e.shiftKey);
      render();
    });
    d.addEventListener('pointermove', e => laid() && e.target.closest?.('.stage') && awake());
    d.addEventListener('fullscreenchange', () => {
      if(!d.fullscreenElement){ if(part()) render(); }
      else if(!K?.full) d.exitFullscreen().catch(e => console.error('leave the full screen', e)); // it was over before it began
    });
    d.addEventListener('pointerdown', e => K?.menu && !e.target.closest?.('.noise,.nsar') && shut());
    d.addEventListener('keydown', pressed);
    d.addEventListener('keyup', e => { if(e.code === 'Space' && K?.talk){ e.preventDefault(); hush(); } });
    d.defaultView.addEventListener('blur', hush);
  }
  // shut closes the menu of the noise, and gives the keyboard its place back.
  function shut(){
    const inside = doc().activeElement?.closest?.('.noise');
    K.menu = false; render();
    if(inside) doc().querySelector('.nsar')?.focus({preventScroll:true});
  }
  /* the keys */
  const voice = () => { K.mic.enabled = !K.muted || !!K.talk; };
  // Those of Google Meet, and the one of the Mac for a full screen. By their place, because on a Persian keyboard they type something else.
  const PLAIN = {KeyD:'callmic', KeyE:'callcam'}, CTRL = {KeyT:'callshare', KeyF:'callfull'};
  // hush ends the talk of a closed microphone.
  const hush = () => { if(K?.talk){ K.talk = false; voice(); render(); } };
  function pressed(e){
    if(!K || e.altKey) return;
    const on = K.win ? K.win.document === e.currentTarget : onStage() && !S.modal, takes = e.target.matches?.('input,textarea,select');
    if(e.shiftKey){
      if(on && !takes && !e.repeat && e.code === 'KeyM' && !e.metaKey && !e.ctrlKey){ e.preventDefault(); DO.callwin(); }
      return;
    }
    // Held, the space bar opens a closed microphone. A button or a field that the keyboard is on needs it for itself.
    if(e.code === 'Space' && !e.metaKey && !e.ctrlKey){
      if(!K.mic || !K.muted || !on || takes || e.target.matches?.('button:focus-visible')) return;
      e.preventDefault();
      if(!K.talk){ K.talk = true; voice(); render(); }
      return;
    }
    const act = e.metaKey && (e.ctrlKey ? CTRL : PLAIN)[e.code];
    if(!act) return;
    e.preventDefault();
    if(e.repeat) return;
    if(act !== 'callfull') return DO[act]();
    if(!K.win && !onStage()) DO.callback();
    DO.callfull(main(windows()));
  }
  if(!SIDE) listen(document);

  /* a window of its own */
  // The window is empty and belongs to this page, so the call stays here with its sound and only the pictures go there.
  // desktop/callwin makes it a window of the Mac.
  async function leave(k){
    if(k.leaves) return;
    const w = window.open('about:blank', '_blank', 'popup,width=960,height=640');
    if(!w){ k.trouble = 'Window'; return toast(T('پنجرهٔ جدا باز نشد', 'The window could not be opened'), true); }
    k.leaves = true;
    const d = w.document;
    d.open();
    d.write(`<!doctype html><html style="background:#2C2C2C"><head><title>Kandoo</title><link rel="stylesheet" href="${new URL('style.css', location.href)}"></head><body><div class="shell" id="shell"></div><div class="toast" id="toast" role="status" aria-live="polite"></div></body></html>`);
    d.close();
    await new Promise(done => { d.querySelector('link').onload = d.querySelector('link').onerror = done; setTimeout(done, 3000); }); // a window closed by now loads nothing
    k.leaves = false;
    if(K !== k || w.closed) return w.close();
    part();
    k.win = w; k.wins = (k.wins || 0) + 1;
    listen(d); tips(d);
    d.addEventListener('click', clicked);
    d.addEventListener('keydown', e => { if(e.key === 'Escape') back(d); });
    w.addEventListener('leave', e => { // from desktop/callwin, when the user closes the window
      e.preventDefault();
      if(K !== k || k.win !== w) return w.close();
      home(k);
      if(document.hidden) go('ShowWindow', ''); // or the call would go on where nobody sees it
    });
    render();
  }
  // home takes the call back into the window of Kandoo.
  function home(k){
    part();
    const w = k.win;
    k.win = null;
    if(k.screen && k.from !== navigator.mediaDevices){ // WebKit ends it with the window that asked for it
      unshare(k);
      toast(T('اشتراک صفحه‌ات با پنجرهٔ تماس بسته شد. اگر لازم است، دوباره شروعش کن', 'Your screen is no longer shared, because the window of the call was closed. Start again if you need it'));
    }
    w.close();
    render();
  }
  if(!SIDE) addEventListener('pagehide', () => S.phone ? K && end() : K?.win?.close());
  const swap = (i, track) => K.out?.[i]?.replaceTrack(track);
  const DO = {
    callzoom:() => { K.zoom = null; render(); },
    callgo:async video => {
      const room = I.room[S.peer], blocked = document.querySelector(`[data-a="callgo|${video}"][aria-disabled]`);
      if(blocked || K || D.Call) return toast(blocked?.dataset.tip || T('الان در تماس هستی', 'You are in a call'), true);
      const k = await begin({peer:room.PeerID, mine:true}, video);
      if(!k) return;
      render();
      const r = await call('call.start', {PeerID:k.peer, Video:!!video}, K !== k);
      if(!r.ok){ if(K === k) over(); return; }
      k.id = r.value.ID;
      if(K !== k){ gone = k.id; return call('call.end', {ID:k.id, Why:''}, true); }
      follow(); render();
    },
    callyes:async video => {
      const c = D.Call;
      if(!c || K) return;
      S.peer = c.PeerID;
      const k = await begin({id:c.ID, peer:c.PeerID, mine:false, seen:true}, video);
      if(!k) return S.phone ? (chime(), render()) : D.Call?.ID === c.ID && !K ? end() : null; // without a microphone the phone leaves it to the Mac
      render();
      if(!(await call('call.answer', {ID:k.id})).ok && K === k) over();
    },
    callend:() => end(),
    callback:() => { S.peer = K.peer; show('chats'); },
    callmic:() => { if(!K.mic) return; K.muted = !K.muted; K.talk = false; voice(); unheard(K); render(); },
    callcam:async () => {
      const k = K, was = k.cam;
      if(was){ k.cam = null; was.stop(); } else { const cam = await camera(); if(K !== k || k.cam) return cam?.stop(); k.cam = cam; }
      await swap(1, k.cam); tell(); render();
    },
    callturn:async () => {
      const k = K, was = k.cam, still = () => K === k && k.cam === was;
      if(!was || k.turning) return;
      k.turning = true;
      was.stop(); // many phones open only one camera at a time
      let cam = await camera(!k.back);
      if(cam && still()) k.back = !k.back; else if(still()) cam = await camera(); // back to the one that worked
      k.turning = false;
      if(!still()) return cam?.stop();
      k.cam = cam;
      await swap(1, cam); tell(); render();
    },
    callbig:id => { delete K.place[main(windows())]; delete K.place[id]; K.big = id; render(); },
    callwin:() => {
      if(!K.win) return leave(K);
      home(K); DO.callback(); go('ShowWindow', '');
    },
    calltidy:() => { K.big = ''; K.place = {}; render(); },
    callfull:id => {
      if(part()) return render();
      K.full = id; render(); awake();
      root().requestFullscreen?.().catch(e => console.error('full screen', e)); // the page as a whole, so that messages and dialogs still show
    },
    callnoise:() => { clearTimeout(K.shut); K.menu = !K.menu; render(); },
    callclean:value => {
      const k = K;
      D.Settings.noise = value; call('setting', {Key:'noise', Value:value}, true);
      tidyVoice(k); render();
      clearTimeout(k.shut); k.shut = setTimeout(() => { if(K === k && k.menu) shut(); }, 350); // the mark is seen first
    },
    callhush:() => { played.muted = K.hushed = !K.hushed; render(); },
    callsound:async () => {
      const k = K, who = name(k.peer), broke = e => { console.error('sound of the Mac', e); k.trouble = 'MacSound'; toast(T('کندو نتوانست صدای مک را بگیرد', 'Kandoo could not get the sound of the Mac'), true); };
      if(k.sound){ silence(k); tell(); return render(); }
      if(!k.them.both || !k.out[3]) return toast(T(`کندوی ${who} قدیمی است و صدای صفحه را پخش نمی‌کند. اول باید به‌روز شود`, `The Kandoo of ${who} is old and does not play the sound of a screen. It needs an update first`), true);
      if(k.asks) return;
      k.asks = true;
      const it = await macSound({
        quiet:() => K === k && toast(T('هنوز صدایی از مک نیامده. اگر چیزی پخش می‌شود، در تنظیمات مک، بخش Privacy & Security، قسمت Screen & System Audio Recording، کندو را روشن کن', 'No sound of the Mac so far. If something plays, turn Kandoo on in System Settings, Privacy & Security, Screen & System Audio Recording'), true),
        lost:e => { if(K !== k) return; broke(e); silence(k); tell(); render(); },
      }).catch(broke);
      k.asks = false;
      if(!it) return;
      if(K !== k || !k.screen) return it.stop();
      k.sound = it;
      const way = k.out[3], wants = way.getParameters();
      if(wants.encodings?.[0]){ wants.encodings[0].maxBitrate = 96e3; way.setParameters(wants).catch(e => console.error('quality of the sound', e)); } // music needs more than a voice
      await swap(3, it.track); tell(); render();
    },
    callshare:async () => {
      const k = K, busy = () => k.them.screen && !k.them.both, taken = () => toast(T(`کندوی ${name(k.peer)} قدیمی است و دو صفحه را با هم نشان نمی‌دهد. وقتی اشتراک او تمام شد نوبت توست`, `The Kandoo of ${name(k.peer)} is old and shows one screen at a time. It is your turn after theirs`), true);
      if(k.picks) return;
      if(k.screen) return unshare(k);
      if(busy()) return taken();
      let track;
      const from = media();
      k.picks = true;
      try { track = (await from.getDisplayMedia({video:{frameRate:{ideal:30}}})).getVideoTracks()[0]; }
      catch(e){ console.info('share the screen', e); return toast(T('صفحه‌ای به اشتراک گذاشته نشد', 'No screen was shared'), true); }
      finally { k.picks = false; }
      if(K !== k || busy()){ track.stop(); return K === k && taken(); }
      track.contentHint = 'detail'; // text has to stay sharp, even if it moves less smoothly
      track.onended = () => unshare(k); // stopped from the menu bar of the Mac
      k.screen = track; k.from = from;
      go('Sharing', true);
      await swap(2, track); tell(); render();
    },
  };
  // back answers Escape. The system may have ended the full screen with the same key.
  const back = (d = document) => doc() !== d ? false : K?.menu ? (shut(), true) : part() ? (render(), true) : Date.now() - parted < 500;
  // page is the window of the call, if it has one.
  const page = () => K?.win ? {doc:K.win.document, sig:K.id + ' ' + K.wins, title:T('تماس با ', 'Call with ') + name(K.peer)} : null;
  return {DO, follow, settle, back, page};
}
