// Turns what is on the page into what it should be. What stays keeps its element, so CSS can move
// a switch or a colour, and typed text, focus and scrolling stay too. What comes and goes moves here.
const SWAP = '.pane,.boardp,.list,.desk,.detail,.chatp,.ob,.modal', LAYER = SWAP + ',.body,.ovl,.c';
const IN = 220, OUT = 180, easing = 'cubic-bezier(.2,.7,.3,1)';
const calmly = matchMedia('(prefers-reduced-motion: reduce)');
export const canMove = () => !calmly.matches && !document.hidden;

let came = [], went = [];
const said = new Map(); // whose words are new, and how high it was before
function says(n){
  while(getComputedStyle(n).display === 'inline') n = n.parentElement; // a word can make its paragraph longer
  if(!said.has(n)) said.set(n, n.offsetHeight);
}

/* ---------- which element is which ---------- */
const label = n => { const l = n.querySelector('.l'); return (l?.querySelector('b') || l?.firstChild)?.textContent.trim(); };
// A state at the end of an action is no part of the name: the button stays the same one after a click.
const action = n => n.dataset.a?.replace(/\|(0|1|true|false|null)?$/, '');
const inRow = n => { const x = n.querySelector('input[id],[data-a]'); return x && 'row ' + (x.id || action(x)); };
const own = n => n.dataset.key || n.id || n.dataset.msg || n.getAttribute('role') !== 'switch' && action(n)
  || n.getAttribute('d') || n.matches('.lrow') && label(n) || n.matches('.row2') && inRow(n) || '';
// What has no name is known by its place after the last one that has.
function kids(parent){
  const seen = {}, out = new Map();
  let after = '';
  for(const n of parent.childNodes){
    const el = n.nodeType === 1;
    if(!el && n.nodeType !== 3 || el && 'gone' in n.dataset) continue;
    const name = el && own(n);
    if(name) after = name;
    const key = (name || after + '>') + (el ? n.localName + (name ? '' : '.' + (n.classList[0] || '')) : '#');
    seen[key] = (seen[key] || 0) + 1;
    out.set(key + ' ' + seen[key], n);
  }
  return out;
}

/* ---------- the change itself ---------- */
const HOOKS = ['id', 'data-a', 'data-msg', 'data-close', 'data-drop', 'data-join', 'data-node', 'data-save', 'data-live', 'data-chat', 'data-change', 'data-need', 'data-play', 'data-enter'];
// leave keeps an element for its last motion. Nothing finds it or can use it any more.
function leave(n){
  if(n.nodeType !== 1) return n.remove();
  [n, ...n.querySelectorAll('*')].forEach(x => HOOKS.forEach(h => x.removeAttribute(h)));
  n.dataset.gone = ''; n.inert = true;
  went.push(n);
}
function attributes(was, now){
  const busy = was.classList.contains('busy');
  for(const {name, value} of now.attributes) if(was.getAttribute(name) !== value){
    if(name === 'src') says(was);
    was.setAttribute(name, value);
  }
  for(const {name} of [...was.attributes]) if(!now.hasAttribute(name) && name !== 'data-moving') was.removeAttribute(name);
  if(busy) was.classList.add('busy');
}
function change(was, now, turned){
  if(was.isEqualNode(now)) return;
  if(was.nodeType === 3){ if(now.data.trim()) says(was.parentElement); was.data = now.data; return; }
  attributes(was, now);
  if(was.localName === 'textarea'){ was.defaultValue = now.defaultValue; return; }
  inside(was, now, turned);
}
// here brings what is new from the template to the page. A video has to be made on the page itself: the first
// macOS 27 never draws one that came from another document (WebKit bug 323213).
function here(n, page){
  page.adoptNode(n);
  if(n.nodeType !== 1) return n;
  for(const v of n.matches('video') ? [n] : n.querySelectorAll('video')){
    const made = page.createElement('video');
    for(const {name, value} of v.attributes) made.setAttribute(name, value);
    if(v === n) return made;
    v.replaceWith(made);
  }
  return n;
}
function inside(was, now, turned){
  const old = kids(was), next = kids(now), stays = new Map();
  for(const [key, n] of next) if(old.has(key) && !(turned && n.nodeType === 1 && n.matches(SWAP) && !n.dataset.key)) stays.set(key, old.get(key));
  // What has no name and stood after something that is gone is still the same, if there is one like it.
  const kind = key => /^.*>(.+) \d+$/s.exec(key)?.[1];
  for(const [key, n] of next) if(!stays.has(key) && kind(key) && n.nodeType === 1 && !n.matches(LAYER)){
    const twin = [...old].find(([k, o]) => kind(k) === kind(key) && !next.has(k) && ![...stays.values()].includes(o));
    if(twin) stays.set(key, twin[1]);
  }
  const alive = new Set(stays.values());
  let spot = was.firstChild; // what is new goes in front of what leaves, so that a search finds the new one
  for(const [key, n] of next){
    const o = stays.get(key);
    let at = spot;
    while(at && !alive.has(at)) at = at.nextSibling;
    if(o && o === at) spot = o.nextSibling;
    else {
      if(o?.nodeType === 1){ const ghost = o.cloneNode(true); o.before(ghost); leave(ghost); }
      const it = o || here(n, was.ownerDocument);
      if(it.nodeType === 1) came.push(it); else if(it.data.trim()) says(was);
      was.insertBefore(it, spot);
    }
    if(o){ alive.delete(o); change(o, n, turned); }
  }
  const kept = new Set(stays.values());
  for(const o of old.values()) if(!kept.has(o)) leave(o);
}

// morph makes the inside of el look like html. turned means that it is another page or dialog now.
export function morph(el, html, turned){
  const t = document.createElement('template');
  t.innerHTML = html;
  inside(el, t.content, turned);
}

// swap does the same and, as long as it is the same page, keeps what the user typed and where they are.
export function swap(el, html, {same, first, focus:keeps}){
  const {activeElement:at} = el.ownerDocument, act = el.contains(at) ? at : null, typed = {};
  if(same) el.querySelectorAll('input[id],textarea[id]').forEach(x => { if(x.value !== x.defaultValue) typed[x.id] = x.value; });
  const focus = act && {id:act.id, a:act.dataset.a, from:act.selectionStart, to:act.selectionEnd, dir:act.selectionDirection};
  morph(el, html, !first && !same);
  el.querySelectorAll('input,textarea').forEach(x => { const v = typed[x.id] ?? x.defaultValue; if(x.value !== v) x.value = v; });
  el.querySelectorAll('select').forEach(x => { const i = [...x.options].findIndex(o => o.defaultSelected); x.selectedIndex = Math.max(0, i); });
  if(focus && keeps && !el.contains(el.ownerDocument.activeElement)){
    const x = focus.id ? el.ownerDocument.getElementById(focus.id) : focus.a ? el.querySelector(`[data-a="${CSS.escape(focus.a)}"]`) : null;
    if(x && el.contains(x)){ x.focus({preventScroll:true}); if(focus.from != null) try { x.setSelectionRange(focus.from, focus.to, focus.dir); } catch {} }
  }
}

/* ---------- the motion ---------- */
const SIDES = ['paddingTop', 'paddingBottom', 'marginTop', 'marginBottom', 'borderTopWidth', 'borderBottomWidth'];
const ENDS = ['paddingLeft', 'paddingRight', 'marginInlineStart', 'marginInlineEnd', 'borderLeftWidth', 'borderRightWidth'];
function look(n){
  const cs = getComputedStyle(n), p = getComputedStyle(n.parentElement), box = n.getBoundingClientRect();
  const row = /flex/.test(p.display) && !p.flexDirection.startsWith('column'), beside = row || /grid/.test(p.display), out = /absolute|fixed/.test(cs.position);
  const top = n.parentElement.closest('.talk,.list,.pane,.detail,.side,.rows,.c,.modal')?.getBoundingClientRect().top || 0;
  return {n, seen:box.bottom > top && box.top < n.ownerDocument.defaultView.innerHeight, above:box.bottom <= top, layer:n.matches(LAYER), flows:!(beside || !(n instanceof HTMLElement) || out || /^(inline|none|contents)/.test(cs.display)),
    full:{height:n.offsetHeight + 'px', minHeight:'0px', opacity:cs.opacity, ...Object.fromEntries(SIDES.map(k => [k, cs[k]]))},
    // One line in a row, like a button or a number, opens to its width. The space next to it goes with it.
    slim:row && !out && n instanceof HTMLElement && cs.flexGrow === '0' && n.offsetHeight <= 60 && [
      {width:'0px', minWidth:'0px', flexBasis:'0px', opacity:0, ...Object.fromEntries(ENDS.map(k => [k, '0px'])), marginInlineEnd:-(parseFloat(p.columnGap) || 0) + 'px'},
      {width:n.offsetWidth + 'px', minWidth:'0px', flexBasis:n.offsetWidth + 'px', opacity:cs.opacity, ...Object.fromEntries(ENDS.map(k => [k, cs[k]]))}],
    // A window makes room for itself, and gives it back.
    grows:n.matches('.win') && [{flexGrow:0, minWidth:'0px', opacity:0}, {flexGrow:cs.flexGrow, minWidth:cs.minWidth, opacity:1}],
    at:[n.offsetLeft, n.offsetTop, n.offsetWidth, n.offsetHeight, n.scrollTop], out, moves:n.getAnimations().length > 0};
}
const NONE = {height:'0px', minHeight:'0px', opacity:0, ...Object.fromEntries(SIDES.map(k => [k, '0px']))};

// play shows what the last changes did. Without motion they are just there.
export function play(on = canMove()){
  const news = came.filter(n => n.isConnected && n.parentElement), olds = went.filter(n => n.isConnected), words = [...said].filter(([n]) => n.isConnected && !n.closest('[data-calm],[data-gone],select,textarea'));
  came = []; went = []; said.clear();
  if(!on) return olds.forEach(n => n.remove());
  const texts = words.map(([n, before]) => ({...look(n), before})), ins = news.map(look), outs = olds.map(look), covered = new Set(outs.filter(x => x.layer).map(x => x.n.parentElement));
  const filled = p => [...p.children].every(x => 'gone' in x.dataset || news.includes(x)) && p.children.length > 1; // a list that was empty
  const fills = new Map(ins.map(x => [x.n.parentElement, filled(x.n.parentElement)]));
  for(const x of outs){
    const {n} = x;
    if(!x.seen){ n.remove(); continue; }
    if(x.layer){
      const [left, top, width, height, scroll] = x.at;
      if(!x.out) n.style.cssText += `;position:absolute;inset:auto;left:${left}px;top:${top}px;width:${width}px;height:${height}px;max-width:none;margin:0;z-index:1`;
      n.scrollTop = scroll;
      n.querySelector(':scope>.modal')?.animate({transform:'scale(.98)'}, {duration:OUT, easing, fill:'forwards'});
    }
    if(x.slim && !x.layer) n.dataset.gone = 'slim';
    const pair = !x.layer && (x.slim || x.grows);
    n.animate(pair ? [pair[1], pair[0]] : x.layer || !x.flows ? {opacity:0} : [x.full, NONE], {duration:OUT, easing, fill:'forwards'});
    setTimeout(() => n.remove(), OUT); // by the clock: a hidden window ends no animation
  }
  for(const x of ins){
    const {n} = x;
    if(x.above || n.parentElement.closest('[data-calm]') || x.moves || x.layer && covered.has(n.parentElement)) continue; // the old page fades away on top of the new one
    if(x.layer || !x.flows && !x.slim && !x.grows || fills.get(n.parentElement)){ n.animate({opacity:[0, x.full.opacity]}, {duration:IN, easing}); continue; }
    n.dataset.moving = x.slim ? 'slim' : '';
    n.animate(x.slim || x.grows || [NONE, x.full], {duration:IN, easing});
    setTimeout(() => delete n.dataset.moving, IN);
  }
  for(const {n, before, full, flows} of texts) n.animate({opacity:[.25, full.opacity], ...(flows && before && before + 'px' !== full.height ? {height:[before + 'px', full.height]} : {})}, {duration:IN, easing});
}
