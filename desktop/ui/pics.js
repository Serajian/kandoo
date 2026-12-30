// The files of tasks: pictures as pictures, others as a line. The key of one is its id, or its path as long as it is only about to be attached.
import {S, T, t, esc, bytes, CLIP} from './data.js';
import {btn} from './views.js';

const PICTURE = /\.(png|jpe?g|gif|webp|heic|svg)$/i, LARGE = 10 << 20;
export const MOST = 20, MB = 100;

// shortcut: a picture that was loaded stays until Kandoo closes, let go of the oldest if that is ever felt.
const P = {}; // key: the address of the picture, '' while it loads, 'bad' when it is none
export const picSrc = key => P[key] !== 'bad' && P[key] || '';
export const fileAt = path => ({ID:path, Name:path.split('/').pop(), Here:true});
const isPic = f => f.Here && PICTURE.test(f.Name) && !(f.Size > LARGE) && P[f.ID] !== 'bad';
const img = f => picSrc(f.ID) ? `<img src="${picSrc(f.ID)}" alt="${esc(f.Name)}">` : `<span class="hint">${esc(f.Name)}</span>`;
const line = (f, end) => `<div class="att" data-key="f ${esc(f.ID)}"><span style="color:var(--mut)">${CLIP}</span><span class="n"><bdi>${esc(f.Name)}</bdi></span>${f.Size == null ? '' : `<span class="s">${bytes(f.Size)}</span>`}${end}</div>`;
const parted = (files, pic, other) => {
  const pics = files.filter(isPic), rest = files.filter(f => !isPic(f));
  return (pics.length ? `<div class="shots">${pics.map(pic).join('')}</div>` : '') + rest.map(other).join('');
};

// filesOf are all the files that a card can show: its own, those of what waits for a yes, and the pictures of a question.
export const filesOf = j => [...j.Files || [], ...(j.Wishes || []).flatMap(w => w.Files || []), ...(j.Ask?.Questions || []).flatMap(q => [...q.Pictures || [], ...(q.Options || []).flatMap(o => o.Picture || [])])];

// chosen are the files in the form. Each can be taken away.
export const chosen = files => parted(files, f => `<div class="shot" data-key="f ${esc(f.ID)}" data-shot="${esc(f.ID)}">${img(f)}<button data-a="unfile|${files.indexOf(f)}" aria-label="${T('برداشتن ', 'Remove ')}${esc(f.Name)}">✕</button></div>`,
  f => line(f, btn(t('remove'), 'unfile|' + files.indexOf(f), 'quiet', 'style="padding:4px 10px"')));

// attached are those of a card. missing says why one is not here.
export const attached = (files, missing) => parted(files, f => `<button class="shot" data-key="f ${esc(f.ID)}" data-shot="${esc(f.ID)}" data-a="open|shot|${esc(f.ID)}" aria-label="${T('بزرگ دیدن ', 'Enlarge ')}${esc(f.Name)}">${img(f)}</button>`,
  f => line(f, f.Here && S.phone ? '' : f.Here ? btn(T('نشان دادن در Finder', 'Show in Finder'), 'file|' + esc(f.ID), 'quiet', 'style="padding:4px 10px"') : `<span class="s">${missing}</span>`));

export const base64 = blob => new Promise((ok, no) => { const f = new FileReader(); f.onload = () => ok(f.result.split(',')[1]); f.onerror = no; f.readAsDataURL(blob); });

// loadPics gets the pictures that the page has a place for.
export function loadPics(call, render){
  document.querySelectorAll('[data-shot]').forEach(async x => {
    const key = x.dataset.shot;
    if(key in P) return;
    P[key] = '';
    const r = await call('file.look', {Key:key}, true), i = new Image();
    if(r.ok && r.value.Type.startsWith('image/')) i.src = URL.createObjectURL(new Blob([Uint8Array.from(atob(r.value.Data), c => c.charCodeAt(0))], {type:r.value.Type}));
    try { await i.decode(); P[key] = i.src; } catch { P[key] = 'bad'; }
    render();
  });
}
