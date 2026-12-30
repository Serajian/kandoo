// The help about Kandoo itself: a drawer beside the page with the guide to read, and Claude to ask when it is on this Mac.
import {S, LANG, T, t, esc, txt} from './data.js';
import {btn} from './views.js';
import {grip} from './widths.js';
import {onDesk, windows} from './desk.js';

const H = {open:false, view:'home', topic:'', entry:'', q:'', asked:'', busy:false, answer:null, trouble:null, guide:null, lang:''};

/* ---------- the guide ---------- */
// The form is told in core/agent/guide.go.
function read(text){
  const topics = [], entries = [];
  for(const line of text.split('\n')){
    const e = entries.at(-1);
    if(line.startsWith('## ')) topics.push({name:line.slice(3), entries:[]});
    else if(line.startsWith('### ')){
      const [id, pages, ...q] = line.slice(4).split(' | '), x = {id, pages:pages.split(' '), q:q.join(' | '), body:[]};
      entries.push(x); topics.at(-1).entries.push(x);
    } else if(line.startsWith('> ')) [e.action, e.label] = line.slice(2).split(' | ');
    else if(line) e.body.push(line);
  }
  return {topics, entries};
}
const entry = id => H.guide.entries.find(e => e.id === id);

// here is where the user is, the narrowest word first.
function here(){
  const open = windows().map(x => x.w.split(':')[0]).reverse().flatMap(k => ({msg:'all', jobs:'tasks', set:{role:'role', chan:'chan'}[S.pTab]}[k] || [])); // the last one that was opened first
  return onDesk() ? [...S.view === 'role' ? ['role'] : open, S.view === 'role' ? 'all' : 'project'] : [S.view];
}
function aboutPage(){
  const at = here(), tab = S.view === 'prefs' ? 'prefs|' + S.prefTab + (S.prefTab === 'conn' ? '|' + S.connTab : '') : '';
  const far = e => tab && e.action === tab ? -1 : at.findIndex(p => e.pages.includes(p));
  return H.guide.entries.filter(e => at.some(p => e.pages.includes(p))).sort((a, b) => far(a) - far(b)).slice(0, 5);
}
const plain = s => s.toLowerCase().replace(/[يى]/g, 'ی').replace(/ك/g, 'ک').replace(/\u200c/g, ' ');
// find goes by the words of a question: the rarer a word is in the guide, the more it says, and in a title three times as much.
function find(q){
  const all = H.guide.entries.map(e => ({e, head:plain(e.q), body:plain(e.body.join(' ')), n:0}));
  for(const w of new Set(plain(q).split(/[\s؟?.,،!«»“”"]+/).filter(w => w.length > 2))){
    const hit = all.filter(x => x.head.includes(w) || x.body.includes(w));
    hit.forEach(x => x.n += Math.log(all.length / hit.length) * (x.head.includes(w) ? 3 : 1));
  }
  return all.filter(x => x.n).sort((a, b) => b.n - a.n).slice(0, 5).map(x => x.e);
}

/* ---------- what is on it ---------- */
// say draws lines with "1. " or "- " in front as a list. The names of buttons stand out.
function say(lines){
  const words = s => txt(s).replace(/«[^»]+»|“[^”]+”/g, '<b>$&</b>'), out = [];
  for(const line of lines){
    const [, n, dash, text] = /^\s*(?:([\d۰-۹]+)[.)]\s*|([-•])\s+)?(.*)$/.exec(line), kind = n ? 'ol' : dash ? 'ul' : 'p';
    if(!text) continue;
    if(kind !== 'p' && out.at(-1)?.kind === kind) out.at(-1).items.push(text); else out.push({kind, items:[text]});
  }
  return out.map(({kind, items}) => kind === 'p' ? `<p>${words(items[0])}</p>` : `<${kind}>${items.map(x => `<li>${words(x)}</li>`).join('')}</${kind}>`).join('');
}
const rows = es => `<div class="rows">${es.map(e => `<button class="lrow" data-a="helpread|${e.id}"><span class="l">${txt(e.q)}</span></button>`).join('')}</div>`;
const jump = e => e?.action ? `<div class="row2" style="margin-top:14px">${btn(esc(e.label), e.action, 'pri')}</div>` : '';
const others = () => btn(T('سؤال‌های دیگر', 'Other questions'), 'helphome', 'quiet');

function home(){
  const found = !H.guide.claude && H.q.trim() ? find(H.q) : null;
  if(found) return `<div class="sect">${T('در راهنما', 'In the guide')}</div>${found.length ? rows(found) : `<p class="quiet" role="status">${t('noHit')}</p>`}`;
  const page = aboutPage();
  return `${H.asked ? `<div class="sect">${T('آخرین سؤالت', 'Your last question')}</div><div class="rows"><button class="lrow" data-a="helpback"><span class="l">${txt(H.asked)}</span>${H.busy ? `<span class="wait" role="status" aria-label="${T('در حال خواندن راهنما', 'Reading the guide')}"></span>` : ''}</button></div>` : ''}
    ${page.length ? `<div class="sect">${T('دربارهٔ این صفحه', 'About this page')}</div>${rows(page)}` : ''}
    <div class="sect">${T('موضوع‌ها', 'Topics')}</div>
    <div class="rows">${H.guide.topics.map((x, i) => { const on = H.topic === String(i); return `<button class="lrow" data-key="topic-${i}" data-a="helptopic|${on ? '' : i}" aria-expanded="${on}"><span class="l">${esc(x.name)}</span><span class="caret" aria-hidden="true">${on ? '▾' : T('◂', '▸')}</span></button>${on ? `<div class="hsub" data-key="in-${i}">${rows(x.entries)}</div>` : ''}`; }).join('')}</div>`;
}
function reading(){
  const e = entry(H.entry);
  return e ? `<div data-key="read-${e.id}"><h3>${txt(e.q)}</h3><div class="hsay">${say(e.body)}</div>${jump(e)}<div class="row2" style="margin-top:14px">${others()}</div></div>` : home();
}
function answered(){
  const a = H.answer, bad = H.trouble, near = bad ? find(H.asked) : [];
  return `<div data-key="answer"><h3>${txt(H.asked)}</h3><div aria-live="polite">
    ${H.busy ? `<p class="wait">${T('در حال خواندن راهنما…', 'Reading the guide…')}</p>` : ''}
    ${a ? `<div class="hsay">${say(a.Text.split('\n'))}</div>${jump(entry(a.Entry))}` : ''}
    ${bad ? `<p class="errbox">${bad.out ? T('به Claude وارد نشده‌ای، پس نمی‌تواند جواب بدهد.', 'You are not signed in to Claude, so it cannot answer.') : T('Claude جواب نداد.', 'Claude did not answer.') + `<br><bdi>${esc(bad.text)}</bdi>`}</p>
      <div class="row2" style="margin-top:10px">${bad.out ? btn(T('ورود در ترمینال', 'Sign in, in Terminal'), 'signin|claude|') : ''}${btn(t('tryAgain'), 'helpagain', 'quiet')}</div>
      ${near.length ? `<div class="sect">${T('شاید این‌ها کمک کند', 'These may help')}</div>${rows(near)}` : ''}` : ''}</div>
    <div class="row2" style="margin-top:14px">${others()}</div></div>`;
}

export function helpDrawer(){
  if(!H.open) return '';
  const ai = H.guide?.claude, ask = ai ? T('سؤالت دربارهٔ کندو', 'Your question about Kandoo') : T('جستجو در راهنما', 'Search the guide');
  return `<aside class="drawer help" id="help" data-key="help" aria-label="${T('راهنما', 'Help')}">${grip('drawer')}<div class="hcol">
    <div class="dh"><h2>${T('راهنما', 'Help')}</h2>${btn('✕', 'help', 'quiet', `aria-label="${T('بستن راهنما', 'Close the help')}"`)}</div>
    <div class="din" data-key="in">${!H.guide ? '' : H.view === 'read' ? reading() : H.view === 'answer' ? answered() : home()}</div>
    <div class="hask"><div class="row2"><input id="help-q" class="field" value="${esc(H.q)}" data-live="help" ${ai ? 'data-enter="helpask"' : ''} maxlength="500" placeholder="${ask}" aria-label="${ask}" autocomplete="off" dir="auto">${ai ? btn(T('بپرس', 'Ask'), 'helpask', 'pri', H.busy ? 'disabled' : '') : ''}</div>
      <p class="hint">${!H.guide ? '' : ai ? T('جواب با Claude خودت، از روی راهنمای کندو', 'Answered by your own Claude, from the guide of Kandoo') : T('Claude روی این مک نیست. راهنما را جستجو می‌کند', 'Claude is not on this Mac. This searches the guide')}</p></div></div></aside>`;
}

/* ---------- what clicks do ---------- */
export function helping({call, render}){
  // The guide comes again in another language, and Claude may have been installed since the last look.
  async function load(){
    H.lang = LANG;
    const lang = LANG, r = await call('guide.read', {Lang:lang});
    if(r.ok && lang === LANG){ H.guide = {...read(r.value.Text), claude:r.value.Claude}; render(); }
    if(!r.ok) H.lang = '';
  }
  async function ask(q){
    if(!q || H.busy) return;
    Object.assign(H, {view:'answer', asked:q, q:'', busy:true, answer:null, trouble:null});
    const field = document.getElementById('help-q');
    if(field) field.value = ''; // what is typed would stay
    render();
    const r = await call('guide.ask', {Lang:LANG, Page:here()[0], Question:q}, true);
    Object.assign(H, {busy:false, answer:r.ok ? r.value : null, trouble:r.ok ? null : {text:r.error.replace(/^claude: /, ''), out:r.code === 'signed_out'}});
    render();
  }
  function toggle(){
    H.open = !H.open;
    if(H.open){ S.focus = 'help-q'; load(); }
    render();
    if(!H.open) document.querySelector('.foot [data-a="help"]')?.focus({preventScroll:true});
  }
  const go = more => { Object.assign(H, more); render(); document.querySelector('.help .din')?.scrollTo(0, 0); };
  return {
    // Escape in the drawer closes it first. From elsewhere it is the last thing to close.
    back:last => { if(!H.open || !last && !document.activeElement?.closest('.help')) return false; toggle(); return true; },
    typed:q => { H.q = q; if(H.guide && !H.guide.claude){ H.view = 'home'; render(); } },
    settle:() => { if(H.open && H.lang !== LANG) load(); },
    DO:{
      help:toggle, helphome:() => go({view:'home'}), helpback:() => go({view:'answer'}), helpread:id => go({view:'read', entry:id}),
      helptopic:i => { H.topic = i; render(); }, helpask:() => ask(document.getElementById('help-q').value.trim()), helpagain:() => ask(H.asked),
    },
  };
}
export const helpOpen = () => H.open;
