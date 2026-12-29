// The cards of a column in the order the user likes: held and moved with the mouse, or with ⌥↑ and ⌥↓.
import {T, fa} from './data.js';
import {canMove} from './motion.js';

export const movable = j => !j.PeerID && !j.DeviceID; // the order of a colleague is theirs
// Where the newest belongs on top, a card without a place comes before those that have one.
const FRESH = ['waiting', 'done'];
export const byPlace = state => (a, b) => (!a.Rank - !b.Rank) * (FRESH.includes(state) ? -1 : 1) || a.Rank - b.Rank;
// placed names the cards that get a place when id goes in front of another, or to the end. In the other columns those
// behind it stay without one, so that an urgent task still comes before them.
export function placed(all, state, id, before){
  const js = all.filter(j => j.ID !== id), at = before ? js.findIndex(j => j.ID === before) : js.length;
  js.splice(at < 0 ? js.length : at, 0, all.find(j => j.ID === id));
  return js.slice(0, FRESH.includes(state) ? js.length : js.findLastIndex(j => j.ID === id || j.Rank) + 1).map(j => j.ID);
}

// sorting gets column(state): all cards of the user in a column, in order, also those a filter hides.
export function sorting({call, render, column}){
  let held = null, dropped = false;
  const cards = col => [...col.querySelectorAll(':scope>:is(.jcard,.jend):not([data-gone])')];
  const top = n => n.getBoundingClientRect().top;

  // put brings a card to its new place on the page, and tells Go.
  async function put(card, spot){
    const col = card.parentElement, state = card.dataset.job, id = card.dataset.key, was = new Map(cards(col).map(n => [n, top(n)])), focus = document.activeElement === card;
    clear(col);
    const next = cards(col).filter(n => n !== card).slice(spot), before = next.find(n => n.dataset.move)?.dataset.key || col.dataset.next || ''; // the first that is not shown yet
    next[0] ? col.insertBefore(card, next[0]) : col.append(card);
    if(focus) card.focus({preventScroll:true});
    if(canMove()) for(const [n, y] of was) if(Math.abs(y - top(n)) > 1) n.animate({transform:[`translateY(${y - top(n)}px)`, 'none']}, {duration:200, easing:'cubic-bezier(.2,.7,.3,1)'});
    const js = column(state), ids = js.some(j => j.ID === id) ? placed(js, state, id, before) : [];
    if(!ids.length) return render(); // it left the column meanwhile
    const old = js.map(j => [j, j.Rank]);
    js.forEach(j => j.Rank = ids.indexOf(j.ID) + 1);
    render();
    if(!(await call('job.order', {State:state, IDs:ids})).ok){ old.forEach(([j, n]) => j.Rank = n); render(); }
  }
  function clear(col){
    delete col.dataset.sorting;
    cards(col).forEach(n => { n.style.transform = ''; n.classList.remove('held'); });
  }
  // follow keeps the card under the pointer and lets the others make room.
  function follow(){
    const {card, all, from, y, at, box} = held, dy = y - held.start + box.scrollTop - held.scroll;
    const up = at[from].top + dy, down = up + at[from].height, room = at[from].height + 8;
    held.spot = 0;
    all.forEach((n, i) => {
      if(n === card) return n.style.transform = `translateY(${dy}px)`;
      const mid = at[i].top + at[i].height / 2, behind = i > from ? down < mid : up < mid;
      if(!behind) held.spot++;
      n.style.transform = behind === i > from ? '' : `translateY(${behind ? room : -room}px)`;
    });
  }
  function start(){
    const {card, box} = held, col = card.parentElement;
    held.all = cards(col); held.from = held.all.indexOf(card); held.at = held.all.map(n => n.getBoundingClientRect());
    held.scroll = box.scrollTop; held.on = true;
    col.dataset.sorting = ''; card.classList.add('held'); card.setPointerCapture(held.pointer);
    // Near an edge the board goes on by itself.
    held.timer = setInterval(() => {
      const r = box.getBoundingClientRect(), by = held.y < r.top + 40 ? -9 : held.y > r.bottom - 40 ? 9 : 0, was = box.scrollTop;
      if(by){ box.scrollTop += by; if(box.scrollTop !== was) follow(); }
    }, 16);
  }
  // letGo ends it without a change. It says whether there was one in the hand.
  function letGo(){
    const h = held; held = null;
    if(!h?.on) return false;
    clearInterval(h.timer); clear(h.card.parentElement); dropped = true; render();
    return true;
  }
  document.addEventListener('pointerdown', e => {
    dropped = false;
    const card = e.button === 0 && e.target.closest?.('[data-move]');
    if(card) held = {card, pointer:e.pointerId, start:e.clientY, y:e.clientY, box:card.closest('.cols')};
  });
  document.addEventListener('pointermove', e => {
    if(!held) return;
    if(!held.on){
      if(Math.abs(e.clientY - held.start) < 6) return; // a click that shook
      if(!held.card.isConnected) return held = null;
      start();
    }
    held.y = e.clientY; follow();
  });
  document.addEventListener('pointerup', () => {
    const h = held; held = null;
    if(!h?.on) return;
    clearInterval(h.timer); dropped = true; // the click that follows is none
    if(h.spot === h.from){ clear(h.card.parentElement); render(); } else put(h.card, h.spot);
  });
  document.addEventListener('pointercancel', letGo);
  window.addEventListener('blur', letGo);
  document.addEventListener('scroll', e => { if(held?.on && e.target === held.box) follow(); }, true);
  document.addEventListener('click', e => { if(dropped){ dropped = false; e.stopPropagation(); e.preventDefault(); } }, true);
  document.addEventListener('keydown', e => {
    const card = e.altKey && !e.metaKey && !e.ctrlKey && e.target.closest?.('[data-move]'), by = {ArrowUp:-1, ArrowDown:1}[e.key];
    if(!card || !by || held) return;
    e.preventDefault();
    const all = cards(card.parentElement), to = all.indexOf(card) + by;
    if(to < 0 || to >= all.length) return;
    put(card, to);
    card.scrollIntoView({block:'nearest'});
    const says = document.getElementById('sorted');
    if(says) says.textContent = T(`جای ${fa(to + 1)} از ${fa(all.length)}`, `Place ${to + 1} of ${all.length}`);
  });
  return {letGo, holding:() => !!held?.on};
}
