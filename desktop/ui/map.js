// The cards of a map: where they lie, the lines between them, and moving them by hand. Where the user left them is
// kept on this Mac. Until they move the first one, each map lays itself out.
import {D, I, S} from './data.js';

const WIDE = 720, W = 196, H = 54, GRID = 10;
const hits = (a, b) => Math.abs(a.x - b.x) < W + GRID && Math.abs(a.y - b.y) < H + GRID;
const inside = (x, y) => ({x:Math.min(WIDE - W, Math.max(0, Math.round(x / GRID) * GRID)), y:Math.max(0, Math.round(y / GRID) * GRID)});
let own = null, shown = null; // what was moved counts before Go has it; and the map on the page, as it lies without the one in the hand
const kept = () => { if(own) return own; try { return JSON.parse(D.Settings.maps || '{}'); } catch { return {}; } };

// near is the free place next to the one a card was dropped on. The nearest one always touches the edge of a card in the way.
export function near(spot, others){
  const to = inside(spot.x, spot.y), free = p => !others.some(o => hits(p, o));
  if(free(to)) return to;
  const up = n => Math.ceil(n / GRID) * GRID, down = n => Math.floor(n / GRID) * GRID;
  const by = others.filter(o => Math.abs(o.x - to.x) < 3 * W && Math.abs(o.y - to.y) < 6 * H);
  const xs = [to.x, ...by.flatMap(o => [down(o.x - W - GRID), up(o.x + W + GRID)])].filter(x => x >= 0 && x <= WIDE - W);
  const ys = [to.y, ...by.flatMap(o => [down(o.y - H - GRID), up(o.y + H + GRID)])].filter(y => y >= 0);
  const far = p => Math.hypot(p.x - to.x, p.y - to.y);
  return xs.flatMap(x => ys.map(y => ({x, y}))).filter(free).sort((a, b) => far(a) - far(b))[0] || below(to, others);
}
// below is for a card that came later: its usual place, or the first free one under it.
function below(spot, others){
  const p = {...spot};
  while(others.some(o => hits(p, o))) p.y += GRID;
  return p;
}

// arrange says where the cards of a map lie. first has the places the map would give them.
export function arrange(map, first){
  const was = kept()[map], at = {};
  for(const id in first) if(was?.[id]) at[id] = {x:was[id][0], y:was[id][1]};
  for(const id in first) at[id] ||= was ? below(first[id], Object.values(at)) : first[id];
  shown = {map, at};
  const h = S.hold, held = h?.map === map && at[h.id];
  const all = held ? {...at, [h.id]:{x:h.x, y:h.y}} : at;
  return {at:all, moved:!!was, held:held && h, high:Math.max(170, held ? h.high : 0, ...Object.values(all).map(p => p.y + 94))};
}
export const hand = (m, id) => ` data-node="${id}"` + (m.held?.id === id ? ' data-held' : m.held?.over === id ? ' data-over' : '');

// wire is a line between two cards. Side by side it goes straight over, above each other it bows out where there is room.
// soft bends the ends of the first kind. spot is where its button fits: in the middle, or where no other one and no card lies.
export function wire(a, b, soft, cards = []){
  if(a.x > b.x) [a, b] = [b, a];
  const beside = b.x - a.x >= W + 20, right = b.x + W <= WIDE - 70, y1 = a.y + H / 2, y2 = b.y + H / 2;
  const x1 = beside || right ? a.x + W : a.x, x2 = beside || !right ? b.x : b.x + W;
  const room = ((right ? WIDE - x2 : x1) - 30) / .75, bow = (right ? 1 : -1) * Math.min(50 + Math.abs(y1 - y2) / 6, room);
  const [b1, b2] = beside ? soft ? [(x2 - x1) * .42, (x1 - x2) * .42] : [0, 0] : [bow, bow];
  return {d:`M${x1} ${y1} C ${x1 + b1} ${y1}, ${x2 + b2} ${y2}, ${x2} ${y2}`,
    spot:used => {
      const all = [.5, .36, .64, .24, .76, .15, .85].map(k => { const m = 1 - k; return [m ** 3 * x1 + 3 * m * m * k * (x1 + b1) + 3 * m * k * k * (x2 + b2) + k ** 3 * x2, (m ** 3 + 3 * m * m * k) * y1 + (3 * m * k * k + k ** 3) * y2]; });
      const alone = all.filter(([x, y]) => !used.some(u => Math.abs(u[0] - x) < 58 && Math.abs(u[1] - y) < 23));
      const at = alone.find(([x, y]) => !cards.some(c => Math.abs(c.x + W / 2 - x) < W / 2 + 30 && Math.abs(c.y + H / 2 - y) < H / 2 + 12)) || alone[0] || all[0];
      used.push(at);
      return at.map(Math.round);
    }};
}

// under is the card that the one in the hand is meant for: the one under the pointer, or else the one it covers most, from a quarter on, when can(id) says the two can be joined.
export function under(card, tip, others, can){
  const hit = others.find(o => tip.x >= o.x && tip.x <= o.x + W && tip.y >= o.y && tip.y <= o.y + H);
  if(hit) return hit.id;
  const lap = o => Math.max(0, W - Math.abs(card.x - o.x)) * Math.max(0, H - Math.abs(card.y - o.y)) / (W * H);
  return others.map(o => [lap(o), o.id]).filter(([part, id]) => part >= .25 && can(id)).sort((a, b) => b[0] - a[0])[0]?.[1] || '';
}

// spotIn says where a point of the page lies on a map, which may be shown smaller.
const spotIn = (box, x, y) => { const r = box.getBoundingClientRect(), k = r.width / WIDE || 1; return [(x - r.left) / k, (y - r.top) / k]; };
// moving gets draw, which shows the map again, and join(from, to), which links two cards. pairs(from, to) says whether that is possible.
export function moving({call, render, draw, pairs, join}){
  let held = null, dropped = false;
  function keep(map, at){
    const was = own, all = {...kept()};
    for(const id in all) if(!I.ws[id] && !I.proj[id]) delete all[id];
    if(at) all[map] = Object.fromEntries(Object.entries(at).map(([id, p]) => [id, [p.x, p.y]])); else delete all[map];
    own = all;
    call('setting', {Key:'maps', Value:JSON.stringify(all)}).then(r => { if(!r.ok && own === all){ own = was; render(); } });
  }
  // follow keeps the card under the pointer, also while the page scrolls below it.
  function follow(){
    const [x, y] = spotIn(held.box, held.x, held.y), {at} = shown;
    const card = {x:Math.min(WIDE - W, Math.max(0, x - held.dx)), y:Math.max(0, y - held.dy)};
    const ends = held.joins ? [...held.box.querySelectorAll('[data-join]')].map(n => n.dataset.join).filter(id => id !== held.id && at[id]) : [];
    Object.assign(S.hold, card, {over:under(card, {x, y}, ends.map(id => ({id, ...at[id]})), id => pairs(held.id, id).length > 0)});
    S.hold.can = !!S.hold.over && pairs(held.id, S.hold.over).length > 0;
    draw();
  }
  function start(){
    const {box, id} = held, [x, y] = spotIn(box, held.fromX, held.fromY), was = shown.at[id], pane = box.closest('.pane');
    held.on = true; held.dx = x - was.x; held.dy = y - was.y;
    S.nodeMenu = null;
    S.hold = {map:shown.map, id, ...was, high:box.offsetHeight};
    let top = pane.scrollTop;
    // Near an edge the page goes on by itself.
    held.timer = setInterval(() => {
      const p = pane.getBoundingClientRect();
      pane.scrollTop += held.y < p.top + 40 ? -9 : held.y > p.bottom - 40 && S.hold.y + H < box.offsetHeight ? 9 : 0;
      if(pane.scrollTop !== top){ top = pane.scrollTop; follow(); }
    }, 16);
  }
  // letGo ends it without a change. It says whether there was one in the hand.
  function letGo(){
    const h = held; held = null;
    if(!h?.on) return false;
    clearInterval(h.timer); S.hold = null; dropped = true;
    draw(); render();
    return true;
  }
  document.addEventListener('pointerdown', e => {
    letGo(); dropped = false;
    const n = e.button === 0 && e.target.closest?.('[data-node]');
    if(n && shown) held = {id:n.dataset.node, joins:'join' in n.dataset, box:n.closest('.mapin'), fromX:e.clientX, fromY:e.clientY};
  });
  document.addEventListener('pointermove', e => {
    if(!held) return;
    if(!held.on && Math.hypot(e.clientX - held.fromX, e.clientY - held.fromY) < 6) return; // a click that shook
    if(!shown.at[held.id] || !held.box.isConnected) return void letGo(); // it is gone meanwhile
    held.x = e.clientX; held.y = e.clientY;
    if(!held.on) start();
    follow();
  });
  document.addEventListener('pointerup', () => {
    setTimeout(() => dropped = false); // there may be no click, and the next one counts
    if(!held?.on) return held = null;
    const {id} = held, {map, at} = shown, {over, x, y} = S.hold;
    if(!over && at[id]){
      const {[id]:_, ...others} = at;
      keep(map, {...at, [id]:near({x, y}, Object.values(others))});
    }
    letGo();
    if(over) join(id, over);
  });
  document.addEventListener('pointercancel', letGo);
  window.addEventListener('blur', letGo);
  document.addEventListener('click', e => { if(dropped){ dropped = false; e.stopPropagation(); } }, true); // the click that follows is none
  document.addEventListener('keydown', e => {
    const id = e.altKey && !held && e.target.dataset?.node, by = {ArrowLeft:[-GRID, 0], ArrowRight:[GRID, 0], ArrowUp:[0, -GRID], ArrowDown:[0, GRID]}[e.key];
    if(!id || !by || !shown?.at[id]) return;
    e.preventDefault();
    const {[id]:p, ...rest} = shown.at, others = Object.values(rest);
    let {x, y} = p;
    do { x += by[0]; y += by[1]; } while(others.some(o => hits({x, y}, o))); // over the one in the way
    const to = inside(x, y);
    if(x < 0 || y < 0 || x > WIDE - W || others.some(o => hits(to, o))) return;
    keep(shown.map, {...shown.at, [id]:to}); render();
  });
  return {letGo, holding:() => !!held?.on, DO:{mapauto:id => { keep(id); render(); }}};
}
