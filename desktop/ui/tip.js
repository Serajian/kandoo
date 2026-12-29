// The short help next to what the pointer rests on or the keyboard reaches: the words of data-tip,
// or the name of a button that shows only an icon.
const WAIT = 450, NEAR = 6;
const tip = document.createElement('div');
tip.id = 'tip'; tip.className = 'tip'; tip.setAttribute('role', 'tooltip');
document.body.append(tip);

let of = null, timer = 0, left = 0;
const words = n => n.dataset.tip || (n.matches('button:not([role=switch])') && !n.textContent.trim() && n.getAttribute('aria-label')) || '';
function find(n){
  for(n = n.closest?.('[data-tip],button'); n; n = n.parentElement?.closest('[data-tip],button')) if(words(n)) return n;
  return null;
}
function hide(){
  clearTimeout(timer);
  if(tip.classList.contains('on')) left = Date.now();
  tip.classList.remove('on');
  if(of?.getAttribute('aria-describedby') === 'tip') of.removeAttribute('aria-describedby');
  of = null;
}
function show(n){
  if(of !== n || !n.isConnected || !n.getClientRects().length) return;
  tip.textContent = words(n);
  if(n.dataset.keys) tip.append(' ', Object.assign(document.createElement('kbd'), {dir:'ltr', textContent:n.dataset.keys}));
  const at = n.getBoundingClientRect(), {offsetWidth:w, offsetHeight:h} = tip, below = at.bottom + NEAR + h < innerHeight;
  tip.style.left = Math.max(NEAR, Math.min(innerWidth - w - NEAR, at.left + at.width / 2 - w / 2)) + 'px';
  tip.style.top = Math.max(NEAR, below ? at.bottom + NEAR : at.top - NEAR - h) + 'px';
  tip.classList.add('on');
  if(words(n) !== n.getAttribute('aria-label') || n.dataset.keys) n.setAttribute('aria-describedby', 'tip');
}
function rest(n, now){
  if(n === of) return;
  const next = now || Date.now() - left < 300 || tip.classList.contains('on'); // from one button to the next there is no wait
  hide();
  if(!n) return;
  of = n;
  timer = setTimeout(show, next ? 0 : WAIT, n);
}
document.addEventListener('pointerover', e => e.pointerType !== 'touch' && rest(find(e.target)));
document.documentElement.addEventListener('pointerleave', hide);
document.addEventListener('focusin', e => e.target.matches(':focus-visible') && !e.target.matches('input,textarea,select') && rest(find(e.target), true));
document.addEventListener('focusout', hide);
for(const what of ['pointerdown', 'keydown', 'wheel']) document.addEventListener(what, hide, {capture:true, passive:true});
