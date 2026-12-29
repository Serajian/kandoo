// Calls with other people: ringing, the sound and the pictures, and what the user sees of them.
// Go rings and carries the packets. The two pages agree on the rest with each other.
import {D, I, S, POP, T, fa, esc, zero, when, exact, clock} from './data.js';
import {btn, face} from './views.js';
import {play} from './sounds.js';

const svg = (d, size = 16) => `<svg viewBox="0 0 20 20" width="${size}" height="${size}" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">${d}</svg>`;
const OFF = '<path d="m3.4 3.4 13.2 13.2"/>';
const PHONE = '<path d="M6.9 3.4 4.8 3.6A1.6 1.6 0 0 0 3.3 5.3c.4 5.9 5.5 11 11.4 11.4a1.6 1.6 0 0 0 1.7-1.5l.2-2.1-3.7-1.7-1.5 1.6a9.4 9.4 0 0 1-4.4-4.4l1.6-1.5Z"/>';
const HANGUP = '<path d="M2.6 12.2c-.5-.6-.5-1.4 0-2 3.8-3.9 11-3.9 14.8 0 .5.6.5 1.4 0 2l-1 1.1-3.3-1.3v-2.2a10.6 10.6 0 0 0-6.2 0V12l-3.3 1.3Z"/>';
const CAM = '<rect x="2.4" y="5.2" width="10.4" height="9.6" rx="2"/><path d="m12.8 9 4.8-2.6v7.2L12.8 11"/>';
const MIC = '<rect x="7.4" y="2.6" width="5.2" height="9" rx="2.6"/><path d="M4.4 9.4a5.6 5.6 0 0 0 11.2 0M10 15v2.6"/>';
const SCREEN = '<rect x="2.6" y="3.8" width="14.8" height="10" rx="1.6"/><path d="M7 16.8h6M10 11V6.8M7.9 8.7 10 6.6l2.1 2.1"/>';

const HEARD = 30e3; // after this without a connection the call is over
const name = id => I.peer[id]?.Name || '?';

// K is the call of this page: from the first click until somebody hangs up.
let K = null, gone = '', known = '';
const sound = POP ? null : document.body.appendChild(Object.assign(document.createElement('audio'), {autoplay:true, hidden:true}));

/* ---------- what the user sees ---------- */
const here = () => K && S.view === 'chats' && S.peer === K.peer && !S.ob;
// onStage says that the call covers the chat with this person.
export const onStage = () => !POP && !!here();

// callButtons start a call. When they cannot, they are dim and say why.
export function callButtons(room, online){
  const who = name(room.PeerID);
  const why = K ? T('الان در تماس هستی', 'You are in a call') : !room.Calls ? T(`کندوی ${who} هنوز تماس ندارد. اول باید به‌روز شود`, `The Kandoo of ${who} has no calls yet. It needs an update first`)
    : !online ? T(`${who} الان آنلاین نیست`, `${who} is not online`) : '';
  return [['', PHONE, T('تماس صوتی', 'Voice call')], ['1', CAM, T('تماس تصویری', 'Video call')]].map(([video, icon, label]) =>
    `<button class="ico callico" data-a="callgo|${video}" ${why ? 'aria-disabled="true"' : ''} title="${esc(why || label)}" aria-label="${esc(why ? label + '. ' + why : label)}">${svg(icon)}</button>`).join('');
}

const state = () => !K.since ? K.mine ? K.reached ? T('زنگ می‌خورد…', 'Ringing…') : T('در حال تماس…', 'Calling…') : T('در حال وصل شدن…', 'Connecting…') : !K.up ? T('در حال وصل شدن…', 'Connecting…') : K.weak ? T('ارتباط قطع و وصل می‌شود…', 'The connection is weak…') : clock((Date.now() - Date.parse(K.since)) / 1000);
const time = () => `<span class="calltime" role="timer" data-calm>${state()}</span>`;
const round = (icon, action, label, cls = '', on) => `<button class="cb ${cls}" data-a="${action}" title="${esc(label)}" aria-label="${esc(label)}" ${on === undefined ? '' : `aria-pressed="${!!on}"`}>${svg(icon, 18)}</button>`;
const mic = () => round(K.muted ? MIC + OFF : MIC, 'callmic', K.muted ? T('روشن کردن میکروفون', 'Turn the microphone on') : T('بستن میکروفون', 'Mute the microphone'), '', K.muted);
const hang = () => round(HANGUP, 'callend', K.since ? T('پایان تماس', 'Hang up') : T('لغو تماس', 'Cancel the call'), 'end');

export function stage(){
  const who = name(K.peer), sharing = K.them.screen || K.screen, seen = K.them.cam || K.cam || sharing;
  const tile = (id, on, person, label) => `<div class="tile ${id}" data-key="tile-${id}">${on ? `<video id="v-${id}" autoplay playsinline muted aria-label="${esc(label)}"></video>` : `${face(person, true)}<b><bdi>${esc(person?.Name)}</bdi></b>`}</div>`;
  return `<section class="chatp stage ${sharing ? 'shares' : ''}" data-key="call" aria-label="${T('تماس با ', 'Call with ')}${esc(who)}">
    <div class="calltop">${time()}${seen ? ` · <bdi>${esc(who)}</bdi>` : ''}</div>
    <div class="tiles">${sharing ? `<div class="tile screen" data-key="tile-screen"><video id="v-screen" autoplay playsinline muted aria-label="${K.them.screen ? T('صفحهٔ ', 'The screen of ') + esc(who) : T('صفحهٔ خودت', 'Your screen')}"></video></div>` : ''}
      ${tile('them', K.them.cam, I.peer[K.peer], T('تصویر ', 'Picture of ') + who)}${K.cam || sharing ? tile('me', K.cam, D.Me, T('تصویر خودت', 'Your picture')) : ''}</div>
    <div class="callbtns">${mic()}${round(K.cam ? CAM : CAM + OFF, 'callcam', K.cam ? T('خاموش کردن دوربین', 'Turn the camera off') : T('روشن کردن دوربین', 'Turn the camera on'), K.cam ? 'on' : '', K.cam)}${round(SCREEN, 'callshare', K.screen ? T('پایان اشتراک صفحه', 'Stop sharing the screen') : T('اشتراک صفحه', 'Share the screen'), K.screen ? 'on' : '', K.screen)}${hang()}</div></section>`;
}

// callBar keeps the call at hand on every other page.
export const callBar = () => !K || POP || here() ? '' : `<div class="callbar" data-key="callbar">${face(I.peer[K.peer])}<span class="cut"><b><bdi>${esc(name(K.peer))}</bdi></b> <span class="mt">${time()}</span></span>${mic()}${btn(T('برگشت', 'Back'), 'callback', 'quiet')}${hang()}</div>`;

// ringCard is what rings, on whatever page the user is.
export function ringCard(){
  const c = D.Call;
  if(POP || K || !c || c.Mine || !zero(c.Since) || c.ID === gone) return '';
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
export const callLine = m => `<div class="callline ${m.CallSecs ? '' : 'badtxt'}" data-key="cl-${m.ID}">${svg(m.Call === 'video' ? CAM : PHONE, 14)}<span>${callName(m)}${m.CallSecs ? ' · ' + length(m.CallSecs) : ''} · <time datetime="${m.CreatedAt}" title="${exact(m.CreatedAt)}">${when(m.CreatedAt)}</time></span></div>`;

/* ---------- the call itself ---------- */
export function calls({call, render, toast, show, quiet}){
  const settings = {Microphone:T => T('میکروفون', 'Microphone'), Camera:T => T('دوربین', 'Camera')};
  // source asks for the microphone or the camera, or says why there is none.
  async function source(what, wants){
    try { return (await navigator.mediaDevices.getUserMedia(wants)).getTracks()[0]; }
    catch(e){
      if(K) K.trouble = what + ' ' + e?.name;
      const it = settings[what](T);
      toast(e?.name === 'NotFoundError' ? T(`${it} پیدا نشد`, `No ${it.toLowerCase()} was found`)
        : T(`کندو اجازهٔ ${it} ندارد. در تنظیمات مک، بخش Privacy & Security، قسمت ${what}، کندو را روشن کن`, `Kandoo may not use the ${it.toLowerCase()}. Turn it on in System Settings, Privacy & Security, ${what}`), true);
      return null;
    }
  }
  const microphone = () => source('Microphone', {audio:{echoCancellation:true, noiseSuppression:true, autoGainControl:true}});
  const camera = () => source('Camera', {video:{width:{ideal:1280}, height:{ideal:720}, frameRate:{ideal:30}}});

  // begin makes the call of this page once it has a voice. The camera may be missing.
  async function begin(k, video){
    K = {id:'', since:'', up:false, read:0, work:Promise.resolve(), them:{}, mic:null, cam:null, screen:null, ...k};
    k = K;
    show('chats'); // the chat of this person becomes the stage
    k.mic = await microphone();
    if(K === k && k.mic && video) k.cam = await camera();
    if(K === k && k.mic) return k;
    [k.mic, k.cam].forEach(x => x?.stop());
    if(K === k) over();
    return null;
  }
  // report puts in the log what became of the pictures, in numbers. Nobody can see that of the other end.
  async function report(k){
    const camera = !!k.cam, v = document.getElementById('v-them'); // before the page is drawn anew
    const shown = {Shown:!!v && !v.paused, ShownWidth:v?.videoWidth || 0}, lines = [], all = await k.pc.getStats();
    for(const x of all.values()) if(x.type === 'inbound-rtp' || x.type === 'outbound-rtp'){
      const into = x.type === 'inbound-rtp';
      lines.push({In:into, Kind:x.kind, Codec:[all.get(x.codecId)?.mimeType, x.decoderImplementation || x.encoderImplementation].filter(Boolean).join(' '), Packets:(into ? x.packetsReceived : x.packetsSent) || 0, Lost:Math.max(0, x.packetsLost || 0), Frames:(into ? x.framesDecoded : x.framesEncoded) || 0, Width:x.frameWidth || 0});
    }
    await call('call.report', {Camera:camera, TheirCamera:!!k.them.cam, Trouble:k.trouble || '', ...shown, Lines:lines}, true);
  }
  // over leaves nothing of the call but the sound of its end.
  function over(last = ''){
    const k = K;
    play(last);
    K = null; gone = k.id || gone;
    clearTimeout(k.limit);
    if(k.pc) report(k).catch(e => console.error('report of the call', e)).finally(() => k.pc.close());
    [k.mic, k.cam, k.screen].forEach(x => x?.stop());
    sound.srcObject = null;
    render();
  }
  function end(why = ''){
    const id = K ? K.id : D.Call?.ID;
    if(K) over(K.since ? 'down' : ''); else { gone = id; render(); }
    return id && call('call.end', {ID:id, Why:why}, true); // without an id it ends as soon as Go has given it one
  }
  const lost = k => { if(K !== k) return; toast(T('ارتباط تماس قطع شد', 'The connection of the call was lost'), true); return end('lost'); };

  /* the way to the other page */
  // Only the bridge leads there. Other addresses would tell where a Mac is, or send this one to places the other end names.
  const clean = d => ({type:d.type, sdp:d.sdp.split(/\r?\n/).filter(l => !/^a=(candidate|end-of-candidates)/.test(l)).join('\r\n')});
  const tell = () => K?.far?.readyState === 'open' && K.far.send(JSON.stringify({cam:!!K.cam, screen:!!K.screen}));
  async function connect(k){
    const pc = k.pc = new RTCPeerConnection({iceServers:[]});
    k.limit = setTimeout(() => k.up || lost(k), HEARD);
    k.far = pc.createDataChannel('state', {negotiated:true, id:0});
    k.far.onopen = tell;
    k.far.onmessage = e => {
      if(K !== k) return;
      const x = JSON.parse(e.data);
      k.them = {cam:!!x.cam, screen:!!x.screen};
      if(k.them.screen && k.screen && !k.mine) unshare(k); // both began at once, and one of them has to give way
      render();
    };
    pc.onconnectionstatechange = () => {
      if(K !== k) return;
      if(pc.connectionState === 'failed') return lost(k);
      if(!k.up && pc.connectionState === 'connected'){ k.up = true; play('up'); }
      k.weak = pc.connectionState === 'disconnected';
      render();
    };
    if(!k.mine) return;
    // All three are there from the start, so that a camera or a screen can come and go without a new agreement.
    ['audio', 'video', 'video'].forEach(kind => pc.addTransceiver(kind, {direction:'sendrecv'}));
    await agree(k);
  }
  async function agree(k){
    const ways = k.pc.getTransceivers();
    k.out = ways.map(w => w.sender);
    ways.forEach(w => w.direction = 'sendrecv');
    await Promise.all([k.mic, k.cam, k.screen].map((track, i) => k.out[i]?.replaceTrack(track)));
    const [voice, face, screen] = ways.map(w => new MediaStream([w.receiver.track]));
    k.in = {face, screen};
    sound.srcObject = voice;
    sound.play().catch(e => console.error('sound of the call', e));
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
  // follow takes what Go knows about the call.
  function follow(){
    if(POP) return;
    const c = D.Call, k = K;
    if(c && c.ID !== known){ known = c.ID; quiet(); } // a voice message gives way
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

  // settle gives the pictures on the page their streams. They are properties, so a redraw keeps them.
  function settle(){
    if(!K) return;
    const mine = (key, track) => { if(K[key + 'Of'] !== track){ K[key + 'Of'] = track; K[key + 'Now'] = track && new MediaStream([track]); } return K[key + 'Now']; };
    for(const [id, stream] of [['v-them', K.in?.face], ['v-me', mine('cam', K.cam)], ['v-screen', K.them.screen ? K.in?.screen : mine('screen', K.screen)]]){
      const v = document.getElementById(id);
      if(!v || !stream || v.srcObject === stream) continue;
      v.muted = true; v.srcObject = stream;
      v.play().catch(e => { if(e.name === 'AbortError') return; if(K) K.trouble = id + ' ' + e.name; console.error('picture of the call', e); });
    }
  }
  if(!POP) setInterval(() => K && document.querySelectorAll('.calltime').forEach(x => { const now = state(); if(x.textContent !== now) x.textContent = now; }), 500);

  function unshare(k){
    if(!k.screen) return;
    k.screen.stop(); k.screen = null;
    if(K === k){ swap(2, null); tell(); render(); }
  }
  const swap = (i, track) => K.out?.[i].replaceTrack(track);
  const DO = {
    callgo:async video => {
      const room = I.room[S.peer], blocked = document.querySelector(`[data-a="callgo|${video}"][aria-disabled]`);
      if(blocked || K || D.Call) return toast(blocked?.title || T('الان در تماس هستی', 'You are in a call'), true);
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
      if(!k) return D.Call?.ID === c.ID && !K ? end() : null;
      render();
      if(!(await call('call.answer', {ID:k.id})).ok && K === k) over();
    },
    callend:() => end(),
    callback:() => { S.peer = K.peer; show('chats'); },
    callmic:() => { K.muted = !K.muted; K.mic.enabled = !K.muted; render(); },
    callcam:async () => {
      const k = K, was = k.cam;
      if(was){ k.cam = null; was.stop(); } else { const cam = await camera(); if(K !== k || k.cam) return cam?.stop(); k.cam = cam; }
      await swap(1, k.cam); tell(); render();
    },
    callshare:async () => {
      const k = K, taken = () => k.them.screen && toast(T(`${name(k.peer)} دارد صفحه‌اش را نشان می‌دهد. وقتی تمام شد نوبت توست`, `${name(k.peer)} is sharing. It is your turn after that`), true);
      if(k.screen) return unshare(k);
      if(k.them.screen) return taken();
      let track;
      try { track = (await navigator.mediaDevices.getDisplayMedia({video:{frameRate:{ideal:30}}})).getVideoTracks()[0]; }
      catch(e){ console.info('share the screen', e); return toast(T('صفحه‌ای به اشتراک گذاشته نشد', 'No screen was shared'), true); }
      if(K !== k || k.them.screen){ track.stop(); return K === k && taken(); }
      track.contentHint = 'detail'; // text has to stay sharp, even if it moves less smoothly
      track.onended = () => unshare(k); // stopped from the menu bar of the Mac
      k.screen = track;
      await swap(2, track); tell(); render();
    },
  };
  return {DO, follow, settle};
}
