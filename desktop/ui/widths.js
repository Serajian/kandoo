// The columns beside the page are as wide as the user pulls their edge. Kandoo remembers it, and a double click gives the first width back.
import {D, T} from './data.js';

// usual width, the least, and the most as a part of the window, so that the page beside it always has room. style.css keeps the same parts.
const COLS = {side:[226, 160, .26], list:[342, 240, .36], people:[264, 190, .36], drawer:[320, 280, .45]};
const NAME = {side:() => T('پهنای منو', 'Width of the menu'), list:() => T('پهنای فهرست', 'Width of the list'), people:() => T('پهنای فهرست گفتگوها', 'Width of the list of chats'), drawer:() => T('پهنای کشو', 'Width of the drawer')};
const root = document.documentElement, pulled = {}; // what was pulled counts before Go has it
const most = name => Math.round(innerWidth * COLS[name][2]);
const limit = (name, w) => Math.round(Math.max(COLS[name][1], Math.min(most(name), w)));
const saved = name => Number(pulled[name] ?? D.Settings[name]) || 0;

// grip is the edge to pull. It stands after a column, and inside the drawer.
export const grip = name => `<div class="grip" data-key="grip-${name}" data-grip="${name}" role="separator" aria-orientation="vertical" tabindex="0" aria-label="${NAME[name]()}" aria-valuenow="${limit(name, saved(name) || COLS[name][0])}" aria-valuemin="${COLS[name][1]}" aria-valuemax="${most(name)}"></div>`;

// settle gives the columns their widths. Without one the style sheet decides.
export function settle(){
  for(const name in COLS){ const w = saved(name); if(w) root.style.setProperty('--' + name, w + 'px'); else root.style.removeProperty('--' + name); }
}

export function widths({call, render}){
  const column = g => g.dataset.grip === 'drawer' ? g.parentElement : g.previousElementSibling;
  // The drawer has its edge at its start, the others at their end.
  const sign = g => (g.dataset.grip === 'drawer') === (root.dir === 'rtl') ? 1 : -1;
  const set = (name, w) => { pulled[name] = w && limit(name, w); settle(); };
  const keep = name => { call('setting', {Key:name, Value:String(pulled[name] || '')}, true); render(); };
  const at = e => e.target.closest?.('[data-grip]');
  document.addEventListener('pointerdown', e => {
    const g = e.button === 0 && at(e);
    if(!g) return;
    e.preventDefault(); g.setPointerCapture(e.pointerId);
    const {grip:name} = g.dataset, was = column(g).offsetWidth;
    let moved = false;
    g.onpointermove = x => {
      if(!moved && Math.abs(x.clientX - e.clientX) < 3) return; // a click that shook
      moved = true; root.dataset.pull = '';
      set(name, was + (x.clientX - e.clientX) * sign(g));
    };
    g.onpointerup = g.onpointercancel = () => { g.onpointermove = g.onpointerup = g.onpointercancel = null; delete root.dataset.pull; if(moved) keep(name); };
  });
  document.addEventListener('dblclick', e => { const g = at(e); if(g){ set(g.dataset.grip, 0); keep(g.dataset.grip); } });
  document.addEventListener('keydown', e => {
    const g = at(e), by = {ArrowRight:20, ArrowLeft:-20}[e.key];
    if(!g || !by && e.key !== 'Home') return;
    e.preventDefault();
    const name = g.dataset.grip;
    set(name, by ? limit(name, saved(name) || column(g).offsetWidth) + by * sign(g) : 0); keep(name);
  });
}
