// The windows that stand side by side next to the list of a project or a role. What is open there waits until the user comes back to it.
import {I, S, T, esc} from './data.js';
import {CONTENT, ico} from './views.js';
import {svg} from './call.js';

const CLOSE = '<path d="m5.4 5.4 9.2 9.2M14.6 5.4l-9.2 9.2"/>';
// A window is {n, w}. w says what is in it, "kind:id". n keeps it the same window when that changes.
let made = 0;
const page = () => S.view === 'role' ? S.role : S.project;
const kindOf = w => w.split(':')[0], idOf = w => w.slice(w.indexOf(':') + 1);
const there = w => ({msg:I.thread, set:I.proj, jobs:I.proj}[kindOf(w)] || I.role)[idOf(w)];
export const onDesk = () => S.view === 'project' || S.view === 'role';
export const windows = () => onDesk() ? S.desks[page()] || [] : [];
export const isOpen = w => windows().some(x => x.w === w);

// put opens a window on a page. A message takes the place of the one that was read last, unless it is to stand beside it.
export function put(w, {at = page(), beside} = {}){
  const all = S.desks[at] ||= [], msg = kindOf(w) === 'msg';
  let x = all.find(x => x.w === w);
  if(!x && msg && !beside) x = all.find(x => x.w === 'msg:' + S.sel) || all.findLast(x => kindOf(x.w) === 'msg');
  if(!x) all.push(x = {n:++made});
  x.w = w;
  if(msg) S.sel = idOf(w);
  S.look = 'win ' + x.n; // the page brings it into sight
}
export function drop(n){
  const all = S.desks[page()] || [], i = all.findIndex(x => x.n === Number(n));
  if(i >= 0) all.splice(i, 1);
}
// first is what a page shows until the user has opened something there. Nothing is kept as long as there is nothing to show.
export const first = w => { if(w && !S.desks[page()]) put(w); };

export function desk(hint){
  const all = windows().filter(x => there(x.w)), msgs = all.filter(x => kindOf(x.w) === 'msg').map(x => idOf(x.w));
  if(!msgs.includes(S.sel)) S.sel = msgs.at(-1) || '';
  return `<div class="desk">${all.map(({n, w}) => {
    const {title, body} = CONTENT[kindOf(w)](idOf(w));
    return `<section class="win ${kindOf(w)} ${msgs.length > 1 && w === 'msg:' + S.sel ? 'at' : ''}" data-key="win ${n}" data-win="${w}" aria-label="${esc(title)}">
      <div class="wbar"><span class="cut"><bdi>${esc(title)}</bdi></span>${ico(svg(CLOSE, 14), T('بستن', 'Close'), 'winclose|' + n)}</div>${body}</section>`;
  }).join('') || `<p class="quiet nowin">${hint}</p>`}</div>`;
}

export function desking({render, go}){
  // The message in the window under the hand is the one that the next click in the list replaces.
  document.addEventListener('pointerdown', e => {
    const w = e.target.closest?.('[data-win^="msg:"]')?.dataset.win;
    if(w && idOf(w) !== S.sel){ S.sel = idOf(w); render(); }
  });
  document.addEventListener('contextmenu', e => {
    const row = e.target.closest?.('.rbox');
    if(!row) return;
    e.preventDefault(); S.nodeMenu = row.dataset.key; render();
  });
  return {DO:{
    win:kind => { const w = kind + ':' + page(), x = windows().find(x => x.w === w); S.nodeMenu = null; if(x) drop(x.n); else put(w); render(); },
    winclose:n => { drop(n); render(); },
    beside:id => { S.nodeMenu = null; put('msg:' + id, {beside:true}); render(); },
  }};
}
