// The languages that can be spoken: what is installed, the page and the dialog to install more, and what tells the user to.
import {D, LANG, SIDE, S, T, t, bytes, esc, fa, finds} from './data.js';
import {btn, finder, lrow} from './views.js';

export const canHear = !!window.DecompressionStream && !!window.Worker; // not on macOS before 13.3

// What the engine calls a language is mostly what everybody does.
const NAMES = {'ku-Kurmanji':['کردی کرمانجی', 'Kurmanji Kurdish'], 'ku-Sorani':['کردی سورانی', 'Sorani Kurdish'], sr_latn:['صربی لاتین', 'Serbian in Latin'],
  'no-Bokmål':['نروژی بوک‌مل', 'Norwegian Bokmål'], 'no-Nynorsk':['نروژی نی‌نُشک', 'Norwegian Nynorsk'],
  'uz-Latn':['ازبکی لاتین', 'Uzbek in Latin'], 'uz-Cyrl':['ازبکی سیریلیک', 'Uzbek in Cyrillic'], 'zh-Hans':['چینی ساده', 'Simplified Chinese'], 'zh-Hant':['چینی سنتی', 'Traditional Chinese'],
  tr:['ترکی استانبولی', 'Turkish'], az:['ترکی آذربایجانی', 'Azerbaijani'], ba:['باشقیری', 'Bashkir']};
const usual = {};
export const langName = (code, to = LANG) => NAMES[code]?.[to === 'fa' ? 0 : 1] || (usual[to] ||= new Intl.DisplayNames(to, {type:'language'})).of(code);
const packName = p => new Intl.ListFormat(LANG).format([...p.Langs].sort((a, b) => (b === LANG) - (a === LANG)).map(x => langName(x)));

const here = () => D.Speech.filter(p => p.Here), busy = () => D.Speech.filter(p => p.Busy);
export const langs = () => [...new Set(here().flatMap(p => p.Langs))];
// spoken is the language to expect, '' when none is installed.
export const spoken = () => { const all = langs(); return [D.Settings.speech_lang, LANG].find(x => all.includes(x)) || all[0] || ''; };
// packFor takes the model that knows the fewest other languages.
export const packFor = lang => here().filter(p => p.Langs.includes(lang)).sort((a, b) => a.Langs.length - b.Langs.length)[0]?.ID;

/* ---------- what the user sees ---------- */
const weak = p => p.Weak ? ' · ' + T('دقتش هنوز کم است', 'not very accurate yet') : '';
const failed = p => p.Error ? `<span class="path" role="alert" style="direction:inherit;color:var(--bad)">${p.Broke ? T('دانلود نشد. اینترنت را ببین و دوباره بزن', 'The download did not work. Check your internet and try again') : T('نشد: ', 'Did not work: ') + `<bdi>${esc(p.Error)}</bdi>`}</span>` : '';
function bar(p){
  const part = Math.min(100, Math.floor(p.Got / p.Size * 100)), first = busy().find(x => x.Got) || busy()[0];
  return `<span class="dl" data-calm><span class="prog ${p.Got ? '' : 'any'}" role="progressbar" aria-label="${esc(packName(p))}" aria-valuemin="0" aria-valuemax="100" ${p.Got ? `aria-valuenow="${part}"` : ''}><i style="width:${p.Got ? part : 30}%"></i></span>
    <span class="path" style="direction:inherit">${p.Got ? `${fa(part)}${T('٪', '%')} · ${bytes(p.Got)} ${T('از', 'of')} ${bytes(p.Size)}` : p === first ? T('در حال وصل شدن', 'Connecting') : T('در نوبت', 'Waiting for its turn')}</span></span>`;
}
const row = p => p.Busy ? lrow(esc(packName(p)), '', btn(t('cancel'), 'sprm|' + p.ID, 'quiet'), bar(p))
  : p.Here ? lrow(esc(packName(p)), T('نصب شده', 'Installed') + ' · ' + bytes(p.Size) + weak(p), btn(T('حذف', 'Remove'), 'sprm|' + p.ID, 'del'))
  : lrow(esc(packName(p)), bytes(p.Size) + weak(p), btn(p.Error ? T('دوباره', 'Try again') : T('نصب', 'Install'), 'spget|' + p.ID, 'quiet'), failed(p));
// listed: what is here or on its way first, then the first of the list, which is Persian and English, then by name.
const listed = () => D.Speech.map((p, i) => [p.Here ? 0 : p.Busy ? 1 : p.Error ? 2 : i ? 4 : 3, packName(p), p]).sort((a, b) => a[0] - b[0] || a[1].localeCompare(b[1], LANG)).map(x => x[2]);

export function speechPart(){
  if(!canHear) return `<p class="quiet" style="padding:14px 0">${T('نوشتن با صدا به macOS 13.3 یا تازه‌تر نیاز دارد.', 'Writing by voice needs macOS 13.3 or newer.')}</p>`;
  const hits = listed().filter(p => finds(S.spq, ...p.Langs.flatMap(x => [langName(x, 'fa'), langName(x, 'en')])));
  return `<div class="sect">${t('tabSpeech')}</div>
    <p class="hint">${T('برای نوشتن با صدا و متن کردن پیام‌های صوتی، زبانی را که حرف می‌زنی نصب کن. صدا همین‌جا روی مک تو متن می‌شود و جایی نمی‌رود.', 'To write by voice and to turn voice messages into text, install the language you speak. Your voice becomes text here on this Mac and goes nowhere.')}</p>
    ${finder(D.Speech.length, S.spq, 'spq', T('جستجوی زبان', 'Search for a language'))}
    <div class="rows" style="margin-top:10px">${hits.map(row).join('') || `<p class="quiet" style="padding:10px 0">${t('noHit')}</p>`}</div>`;
}

// speechTitle and speechAsk are the dialog that opens when somebody speaks and no language is installed.
export const speechTitle = () => busy().length ? T('در حال نصب', 'Installing') : spoken() ? T('نصب شد', 'Installed') : T('نوشتن با صدا یک بار نصب می‌خواهد', 'Writing by voice needs one installation');
export function speechAsk(m, close){
  const now = busy(), all = listed(), p = all.find(p => p.ID === m.pack) || all[0];
  const foot = html => `<div class="row2" style="margin-top:20px">${html}</div>`;
  if(now.length) return `<div class="rows" style="margin-top:12px">${now.map(row).join('')}</div><p class="hint" style="margin-top:10px">${T('لازم نیست منتظر بمانی. وقتی تمام شد خبرت می‌کنیم.', 'No need to wait. You are told when it is done.')}</p>${foot(close)}`;
  if(spoken()) return `<p class="quiet" style="margin-top:8px">${T('حالا می‌توانی با صدا بنویسی.', 'Now you can write by voice.')}</p>${foot(close)}`;
  return `<p class="quiet" style="margin-top:8px">${T('زبانی که حرف می‌زنی را انتخاب کن. صدایت از این مک بیرون نمی‌رود.', 'Choose the language you speak. Your voice does not leave this Mac.')}</p>
    <label style="display:block;margin-top:14px">${T('زبان', 'Language')}<select id="sp-pack" class="field" style="max-width:100%;margin-top:5px" data-change="speechPack">${all.map(x => `<option value="${x.ID}" ${x === p ? 'selected' : ''}>${esc(packName(x))} · ${bytes(x.Size)}</option>`).join('')}</select></label>
    ${p.Weak ? `<p class="hint" style="margin-top:7px">${T('دقت این زبان هنوز کم است.', 'This language is not very accurate yet.')}</p>` : ''}${failed(p)}
    ${foot(btn(p.Error ? T('دوباره', 'Try again') : T('نصب کن', 'Install'), 'spget|' + p.ID, 'pri') + btn(T('فعلاً نه', 'Not now'), 'close', 'quiet'))}`;
}

// speechBar tells once those who had a Kandoo with the model inside.
export const speechBar = () => !canHear || D.Test || S.ob || D.Settings.speech_told === '1' || here().length || busy().length ? ''
  : `<div class="testbar tell" role="status"><span><b>${T('نوشتن با صدا باید دوباره نصب شود', 'Writing by voice has to be installed again')}</b><br>${T('کندو سبک‌تر شده و زبان‌ها جدا نصب می‌شوند. فقط همین یک بار است.', 'Kandoo is lighter now and languages are installed on their own. It is only this once.')}</span>
    <span class="row2 x">${btn(T('نصب ', 'Install ') + esc(packName(D.Speech[0])), 'spget|' + D.Speech[0].ID, 'pri')}${btn(T('لازم ندارم', 'Not needed'), 'sptold', 'quiet')}</span></div>`;

/* ---------- what the user does ---------- */
export function speaking({call, go, open, render, load, toast}){
  let timer, going = [];
  // follow comes after everything that arrives. It asks how far it is, as long as something is on its way.
  async function follow(){
    clearTimeout(timer);
    if(SIDE || !D) return;
    const seen = S.view === 'prefs' || S.modal === 'speech';
    // The Mac may not let Kandoo send notifications, so the window tells too.
    for(const p of D.Speech) if(!seen && going.includes(p.ID) && !p.Busy && (p.Here || p.Error)) toast(p.Here ? T(`${packName(p)} نصب شد`, `${packName(p)} is installed`) : T(`${packName(p)} نصب نشد`, `${packName(p)} was not installed`));
    going = busy().map(p => p.ID);
    if(!going.length) return;
    timer = setTimeout(async () => {
      const r = await call('speech.packs', {}, true);
      if(r.ok){ D.Speech = r.value; if(S.view === 'prefs' || S.modal === 'speech') render(); }
      follow();
    }, 700);
  }
  const told = () => D.Settings.speech_told === '1' || call('setting', {Key:'speech_told', Value:'1'});
  const ask = () => SIDE ? go('ShowWindow', 'speech') : open('speech', {});
  return {ask, follow, DO:{
    sptold:async () => { await told(); await load(); },
    spget:async id => { await call('speech.install', {ID:id, Name:packName(D.Speech.find(p => p.ID === id))}); await told(); await load(); if(S.view !== 'prefs' && !S.modal) toast(T('در حال نصب است. وقتی تمام شد خبرت می‌کنیم', 'It is being installed. You are told when it is done')); },
    sprm:async id => { await call('speech.remove', {ID:id}); await load(); },
  }};
}
