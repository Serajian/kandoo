// Choosing out of very many: a search line that holds what is chosen, and offers a few with what is typed.
import {D, S, T, fa, esc, finds, count, MAG} from './data.js';

const SHOWN = 2, OFFERED = 5, LINES = ['bq', 'fq']; // the search lines of a page: of the board, and of the messages. S.pickOn is the one in use
// A group is {key, name, one, all:[{ID, Name, Mail}]}, one its word in Persian and in English, one and many. What is chosen of it are ids in S[key], or in the dialog.
// Of a channel, a role of a colleague and a workspace only one is chosen: there it is the ID itself, or ''.
const ONE = ['chan', 'far', 'ws'], home = key => key === 'to' || ONE.includes(key) ? S.m : S;
const chosen = key => [].concat(home(key)[key] || []);
export const picked = g => g.all.filter(x => chosen(g.key).includes(x.ID));
export const hits = g => { const on = picked(g); return g.all.filter(x => !on.includes(x) && S.pickQ.trim().split(/\s+/).every(w => finds(w, x.Name, x.Mail || ''))); };
export const token = (key, x) => `<span class="tok" data-key="tok ${key} ${x.ID}"><bdi class="cut">${esc(x.Name)}</bdi><button data-a="pickrm|${key}|${x.ID}" aria-label="${T('برداشتن ', 'Take out ')}${esc(x.Name)}">×</button></span>`;
export const offers = (g, most = OFFERED) => hits(g).slice(0, most).map(x => `<button class="chip offer" data-key="offer ${g.key} ${x.ID}" data-a="pickadd|${g.key}|${x.ID}" aria-label="${T('انتخاب ', 'Choose ')}${esc(x.Name)}"><bdi class="cut">${esc(x.Name)}</bdi></button>`).join('');
export const field = (id, hint, keys, label = hint) => `<input id="${id}" data-live="pick" data-pick="${keys}" value="${LINES.includes(id) && S.pickOn !== id ? '' : esc(S.pickQ)}" placeholder="${hint}" aria-label="${label}" autocomplete="off" spellcheck="false">`;

// lately puts those first that had a task last.
export function lately(all, of){
  const last = {};
  D.Jobs.forEach(j => { const k = of(j), at = j.Since || j.CreatedAt; if(!(last[k] > at)) last[k] = at; });
  return [...all].sort((a, b) => (last[b.ID] || '').localeCompare(last[a.ID] || ''));
}

// filterLine keeps its height, whatever is chosen. What it offers floats above the page.
export function filterLine(groups, hint, id = 'bq'){
  groups = groups.filter(g => g.all.length > 1);
  if(!groups.length) return '';
  const on = S.pickOn === id;
  const tokens = groups.flatMap(g => picked(g).map(x => token(g.key, x))), rest = tokens.slice(SHOWN);
  const line = (name, body) => `<div class="pline"><span class="hint">${name}</span><div class="chips">${body}</div></div>`;
  const found = groups.map(g => [hits(g).length, g]).filter(([n]) => n).map(([n, g]) => count(n, g.one[0], n === 1 ? g.one[1] : g.one[2])).join(T(' و ', ' and '));
  return `<div class="pickf">${MAG}${tokens.slice(0, SHOWN).join('')}${rest.length ? `<button class="tok" data-a="pickopen|${id}" aria-label="${T(`${fa(rest.length)} انتخاب دیگر`, `${rest.length} more chosen`)}">+${fa(rest.length)}</button>` : ''}${field(id, tokens.length ? '' : hint, groups.map(g => g.key), hint)}
    ${on ? `<div class="pickbox" data-calm>${rest.length ? line(T('انتخاب‌شده', 'Chosen'), rest.join('')) : ''}
      ${groups.map(g => line(g.name, offers(g) || `<span class="quiet">${S.pickQ.trim() ? T('پیدا نشد', 'Nothing found') : T('همه انتخاب شده‌اند', 'All of them are chosen')}</span>`)).join('')}
      <p class="hint" role="status">${S.pickQ.trim() ? found ? T(found + ' پیدا شد', found + ' found') : T('چیزی با این نام نیست', 'There is nothing by that name') : T('آن‌هایی که تازه با آن‌ها کار کرده‌ای. برای بقیه بنویس.', 'Those you worked with last. Type for the others.')}</p></div>` : ''}</div>`;
}

// The board of all projects keeps what was chosen above it, also when Kandoo was closed. What was just chosen counts before Go has it.
const BOARD = ['jobProj', 'jobWho'];
let own = null;
export function keptBoard(){
  if(own) return own;
  let was; try { was = JSON.parse(D.Settings.board || '{}'); } catch {}
  return Object.fromEntries(BOARD.map(k => [k, Array.isArray(was?.[k]) ? was[k] : []]));
}

export function picking({call, render}){
  const typed = el => { S.pickQ = el.value; S.pickOn = LINES.includes(el.id) && el.id; render(); };
  const set = (key, ids) => { home(key)[key] = ONE.includes(key) ? ids.at(-1) || '' : ids; S.pickQ = ''; if(key === 'chan') S.m.from = ''; S.focus = S.pickOn || document.querySelector(`[data-pick~="${key}"],[data-pick^="${key},"],[data-pick*=",${key}"]`)?.id; if(ONE.includes(key) && ids.length) S.focus = key === 'ws' ? 'np-name' : 'c-sub'; if(home(key) === S.m) S.m.bad = ''; else if(key.startsWith('job')) S.job = '';
    if(S.view === 'tasks' && BOARD.includes(key)){ own = {jobProj:S.jobProj, jobWho:S.jobWho}; call('setting', {Key:'board', Value:JSON.stringify(own)}, true); }
    render(); };
  const back = () => { if(!S.pickOn) return false; S.pickOn = false; S.pickQ = ''; render(); return true; };
  const DO = {
    pickadd:(key, id) => set(key, [...chosen(key).filter(x => x !== id), id]),
    pickrm:(key, id) => set(key, chosen(key).filter(x => x !== id)),
    pickopen:id => { S.pickOn = S.focus = id; render(); },
  };
  // What is offered on the board is open as long as the line is in use.
  const follow = e => {
    if(LINES.includes(e.target.id)){ if(S.pickOn !== e.target.id){ S.pickOn = e.target.id; S.pickQ = ''; render(); } }
    else if(S.pickOn && !e.target.closest?.('.pickf,#dict')) back();
  };
  document.addEventListener('pointerdown', follow);
  document.addEventListener('focusin', follow);
  // key takes ⏎ for the first offer, and ⌫ in the empty field for the last one chosen.
  function key(e){
    const keys = e.target.dataset?.pick?.split(','), q = e.target.value;
    if(!keys || e.isComposing || e.metaKey || e.ctrlKey) return false;
    if(e.key === 'Enter' && q.trim()) document.querySelector('.offer:not([data-gone])')?.click();
    else if(e.key === 'Backspace' && !q){ const k = keys.findLast(k => chosen(k).length); if(!k) return false; DO.pickrm(k, chosen(k).at(-1)); }
    else return false;
    e.preventDefault();
    return true;
  }
  return {DO, back, key, typed};
}
