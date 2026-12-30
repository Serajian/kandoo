// The microphone: recording, and speech to text in every field that takes words.
import {D, POP, S, T, clock, esc} from './data.js';
import {canHear, langName, langs, packFor, spoken} from './speech.js';

const svg = d => `<svg viewBox="0 0 20 20" width="16" height="16" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">${d}</svg>`;
// A microphone that writes, so that it is not taken for the one that records a voice message.
const DICTATE = svg('<rect x="4.6" y="2.6" width="4.6" height="8" rx="2.3"/><path d="M2.4 8.8a4.5 4.5 0 0 0 9 0M6.9 13.4v2.8M12.6 16.4h5M14.2 12.6h3.4"/>');
const STOP = svg('<rect x="5.6" y="5.6" width="8.8" height="8.8" rx="1.8" fill="currentColor"/>');
const LIMIT = 300; // seconds
const IDLE = 5 * 60e3; // the model leaves the memory after this

// overhear gives heard what the microphone hears, as the model takes it. Where that is not possible the words come
// only at the end.
function overhear(stream, heard){
  const ctx = new AudioContext({sampleRate:16000});
  ctx.audioWorklet.addModule('/pcm.js').then(() => {
    const node = new AudioWorkletNode(ctx, 'pcm');
    node.port.onmessage = e => heard(e.data);
    ctx.createMediaStreamSource(stream).connect(node).connect(ctx.destination); // it gives no sound, but a node that leads nowhere may not run
  }).catch(e => console.error('speech', e));
  return ctx;
}

// tape starts to record, or says why it cannot. secs grows until the limit, then full is called.
export async function tape(toast, {tick, full, heard}){
  let stream;
  try { stream = await navigator.mediaDevices.getUserMedia({audio:true}); }
  catch(e){
    toast(e?.name === 'NotFoundError' ? T('میکروفونی پیدا نشد', 'No microphone was found')
      : S.phone ? T('کندو اجازهٔ میکروفون ندارد. در تنظیمات گوشی روشنش کن', 'Kandoo may not use the microphone. Turn it on in the settings of the phone')
      : T('کندو اجازهٔ میکروفون ندارد. در تنظیمات مک، بخش Privacy & Security، قسمت Microphone، کندو را روشن کن', 'Kandoo may not use the microphone. Turn it on in System Settings, Privacy & Security, Microphone'), true);
    return null;
  }
  // The first is what every Mac can play; the browser of a phone may pick another sound for the same kind of file.
  const type = [...(S.phone ? ['audio/mp4;codecs=mp4a.40.2'] : []), 'audio/mp4', 'audio/webm'].find(x => MediaRecorder.isTypeSupported(x));
  const parts = [], mr = new MediaRecorder(stream, {mimeType:type, audioBitsPerSecond:48000}), done = new Promise(ok => mr.onstop = ok), from = Date.now();
  mr.ondataavailable = e => parts.push(e.data);
  mr.start();
  let ear;
  try { ear = heard && overhear(stream, heard); } catch(e){ console.error('speech', e); }
  const r = {secs:0, stop(){
    clearInterval(timer);
    if(mr.state !== 'inactive') mr.stop();
    stream.getTracks().forEach(x => x.stop());
    if(ear?.state !== 'closed') ear?.close();
    return done.then(() => new Blob(parts, {type:mr.mimeType}));
  }};
  const timer = setInterval(() => {
    r.secs = Math.min(LIMIT, (Date.now() - from) / 1000);
    tick(r);
    if(r.secs >= LIMIT){ r.stop(); full(r); }
  }, 250);
  return r;
}

/* ---------- speech to text ---------- */
let worker, asked = 0, sleep, drafted = () => {};
const waiting = new Map();
function wake(){
  clearTimeout(sleep);
  if(worker) return;
  worker = new Worker('hear.js');
  worker.onmessage = ({data:{id, live, text, error}}) => { if(live) return drafted(live, text); const w = waiting.get(id); waiting.delete(id); if(error === undefined) w?.ok(text); else { w?.no(new Error(error)); quit(); } rest(); };
  worker.onerror = e => { waiting.forEach(w => w.no(new Error(e.message))); waiting.clear(); quit(); };
}
const quit = () => { clearTimeout(sleep); worker?.terminate(); worker = null; };
const rest = () => { clearTimeout(sleep); if(!waiting.size) sleep = setTimeout(quit, IDLE); };
export async function words(blob, lang){
  // The model takes 16000 values a second, and a context decodes to its own rate.
  const pcm = (await new OfflineAudioContext(1, 1, 16000).decodeAudioData(await blob.arrayBuffer())).getChannelData(0).slice();
  wake();
  return new Promise((ok, no) => { waiting.set(++asked, {ok, no}); worker.postMessage({id:asked, pcm, lang, pack:packFor(lang)}, [pcm.buffer]); });
}

// What is written from left to right is a link, an address, a key or a token. Nobody says those aloud, and secrets must not be said.
const FIELD = 'textarea, input:not([type]), input[type="text"]', NOT = '.ltr, .num, [readonly], :disabled';
const count = text => text.split(/\s+/).filter(Boolean).length;
const takes = el => !!el?.matches?.(FIELD) && !el.matches(NOT);

export function dictation({call, toast, install}){
  if(!canHear) return;
  const box = document.body.appendChild(Object.assign(document.createElement('div'), {id:'dict'}));
  let el = null, label = '', state = '', rec = null, turn = 0, send = false, draft = '', from = 0, cut = '', room = null; // state: '', ask, on, busy

  function draw(){
    const on = state === 'on', say = on ? T('تمام شد، بنویس', 'Done, write it') : T('با صدا بنویس', 'Write by voice');
    box.className = el ? 'show ' + state : '';
    box.innerHTML = !el ? '' : state === 'busy' ? `<span class="spin" role="status" aria-label="${T('در حال نوشتن', 'Writing it down')}"></span>`
      : (on ? `<span class="bell red"></span><span id="dict-time" role="timer">${clock(rec?.secs || 0)}</span>
        ${langs().length > 1 ? `<select data-tip="${T('زبانی که حرف می‌زنی', 'The language you speak')}" aria-label="${T('زبانی که حرف می‌زنی', 'The language you speak')}">${langs().map(x => `<option value="${esc(x)}" ${x === spoken() ? 'selected' : ''}>${esc(langName(x))}</option>`).join('')}</select>` : ''}` : '')
      + `<button type="button" class="go" data-d="go" ${S.phone ? '' : `data-tip="${esc(say)} (⇧⌘D)"`} aria-label="${esc(say)}">${on ? STOP : DICTATE}</button>`;
    place();
  }
  // While it records the box is wide. roomy finds where it stands then, and bare gives the field its room back.
  function roomy(r, w, h, low, side){
    const pad = h + 12 + 'px';
    if(r.height >= 100) return low ? {paddingBottom:pad, [side]:'12px'} : {paddingTop:pad};
    if(r.width > w * 2.2) return {[side]:w + 12 + 'px'};
    return el.localName === 'textarea' && low ? {paddingBottom:pad, [side]:'12px', minHeight:h + 60 + 'px'} : {};
  }
  function bare(x){ if(room && x) for(const k in room) x.style[k] = ''; room = null; }
  // place keeps the button in its field while the page scrolls, grows or is drawn again.
  function place(){
    if(!el) return;
    if(!el.isConnected) el = document.getElementById(el.id || '-');
    // The field of the chat stays when another person is chosen, and what was said is not for them.
    if(!el || state && el.getAttribute('aria-label') !== label) return leave();
    const r = el.getBoundingClientRect(), left = document.documentElement.dir === 'rtl', h = box.offsetHeight;
    const w = box.offsetWidth, low = getComputedStyle(el).resize === 'none', x = left ? r.left + 5 : r.right - w - 5;
    let y = r.height < 60 ? r.top + (r.height - h) / 2 : low ? r.bottom - h - 6 : r.top + 6; // away from the grip
    if(state === 'on'){
      room ||= roomy(r, w, h, low, left ? 'paddingLeft' : 'paddingRight');
      Object.assign(el.style, room); // it may have been drawn anew
      if(!Object.keys(room).length) y = r.top - h - 6;
    }
    box.style.transform = `translate(${Math.round(x)}px,${Math.round(Math.max(6, Math.min(innerHeight - h - 6, y)))}px)`;
    // Hidden with a field that is under something or scrolled away, but never while it records.
    box.classList.toggle('off', !state && document.elementFromPoint(left ? r.right - 6 : r.left + 6, r.top + r.height / 2) !== el);
  }
  // leave forgets the field, and what was said for it.
  function leave(){ turn++; deaf(); rec?.stop(); rec = null; bare(el); el = null; state = ''; draw(); }

  // show writes what was heard so far where the cursor is, in place of the last draft. Without text it is as it was before.
  function show(text){
    if(!el?.isConnected) return;
    if(draft && !el.value.startsWith(draft, from)) draft = ''; // the field was filled anew
    if(!draft){ if(!text) return; from = el.selectionStart; cut = el.value.slice(from, el.selectionEnd); }
    if(text && /\S$/.test(el.value.slice(0, from))) text = ' ' + text;
    const to = from + (draft || cut).length;
    el.setRangeText(text || cut, from, to, text ? 'end' : 'select');
    draft = text;
    el.dispatchEvent(new Event('input', {bubbles:true}));
    if(text && el.selectionEnd === el.value.length) el.scrollTop = el.scrollHeight;
  }
  const deaf = () => worker?.postMessage({live:0});
  drafted = (of, text) => { if(of === turn && state === 'on') show(text); };

  async function begin(){
    if(!spoken()) return install();
    const mine = ++turn, lang = spoken(), pack = packFor(lang);
    state = 'ask'; send = false; draft = ''; label = el.getAttribute('aria-label'); draw();
    wake(); worker.postMessage({pack}); rest(); // the model loads while the user speaks
    const r = await tape(toast, {tick:r => { const s = box.querySelector('#dict-time'); if(s) s.textContent = clock(r.secs); }, full:() => mine === turn && write(), heard:pcm => { if(mine === turn && state === 'on') worker?.postMessage({live:mine, pcm}, [pcm.buffer]); }});
    if(mine !== turn) return r?.stop();
    rec = r; state = r ? 'on' : ''; draw();
    if(r) worker?.postMessage({live:mine, lang, pack});
  }
  async function write(){
    const mine = turn, r = rec;
    rec = null; state = 'busy'; deaf(); draw();
    let text = '';
    try {
      text = await words(await r.stop(), spoken());
      if(mine === turn && !text && !draft) toast(T('حرفی شنیده نشد', 'No words were heard'), true);
    } catch(e){
      console.error('speech', e);
      if(mine === turn && !draft) toast(T('صدا به متن تبدیل نشد', 'The speech could not be turned into text'), true);
    }
    place(); // the field may have changed since
    if(mine !== turn) return;
    state = '';
    if(count(draft) > count(text)) text = draft.trim(); // the model stops too early now and then, and what stood there must not get lost
    bare(el); show('');
    if(text) insert(text); else if(document.activeElement !== el) el = null;
    draw();
    if(text && send && el.id === 'chat-in') document.getElementById('chat-send')?.click();
  }
  // insert types the text, so the field takes it as if the user had written it: it can be undone and is saved.
  function insert(text){
    el.focus({preventScroll:true});
    if(/\S$/.test(el.value.slice(0, el.selectionStart))) text = ' ' + text;
    if(!document.execCommand('insertText', false, text)){ el.setRangeText(text, el.selectionStart, el.selectionEnd, 'end'); el.dispatchEvent(new Event('input', {bubbles:true})); }
  }
  const press = () => state === 'on' ? write() : state === '' && el && begin();

  setInterval(place, 250);
  addEventListener('scroll', place, true); addEventListener('resize', place); document.addEventListener('input', place);
  if(POP) document.addEventListener('visibilitychange', () => { if(document.hidden && state) leave(); }); // it is closed by a click elsewhere
  document.addEventListener('focusin', e => { if(!state && !box.contains(e.target)){ el = takes(e.target) ? e.target : null; draw(); } });
  document.addEventListener('focusout', () => setTimeout(() => { if(!state && el && document.activeElement !== el && !box.contains(document.activeElement)){ el = null; draw(); } }));
  box.addEventListener('mousedown', e => { if(e.target.tagName !== 'SELECT') e.preventDefault(); }); // the field keeps the cursor
  box.addEventListener('click', e => {
    const what = e.target.closest('[data-d]')?.dataset.d;
    if(what === 'go') press();
  });
  box.addEventListener('change', e => {
    D.Settings.speech_lang = e.target.value; call('setting', {Key:'speech_lang', Value:e.target.value}); el?.focus({preventScroll:true});
    if(state === 'on'){ show(''); worker?.postMessage({live:turn, lang:spoken(), pack:packFor(spoken())}); }
  });
  // The draft changes until the end, so nobody can type into it. What was said is sent once it is written.
  document.addEventListener('beforeinput', e => { if(draft && state && e.target === el) e.preventDefault(); }, true);
  document.addEventListener('click', e => { if(state === 'on' && el.id === 'chat-in' && e.target.closest('#chat-send')){ e.preventDefault(); e.stopPropagation(); send = true; write(); } }, true);
  document.addEventListener('keydown', e => {
    if(e.metaKey && e.shiftKey && e.code === 'KeyD'){ e.preventDefault(); press(); }
    // Enter ends the recording. In the chat the message goes too, once it is written; in other fields nothing else happens.
    else if(e.key === 'Enter' && !e.shiftKey && !e.isComposing && state && (e.target === el || e.target === document.body)){
      e.preventDefault(); e.stopPropagation();
      if(state !== 'ask') send = true;
      if(state === 'on') write();
    }
    else if(e.key === 'Escape' && state && state !== 'busy'){ e.stopPropagation(); const was = el; bare(el); show(''); leave(); if(was.isConnected){ el = was; el.focus(); draw(); } }
  }, true);
}
