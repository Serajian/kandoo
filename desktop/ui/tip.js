// The short help next to what the pointer rests on or the keyboard reaches: the words of data-tip,
// the name of a button that shows only an icon, or that of a button with a key.
const WAIT = 450, NEAR = 6;
// tips gives a window its short help.
export function tips(d){
  const tip = d.createElement('div');
  tip.id = 'tip'; tip.className = 'tip'; tip.setAttribute('role', 'tooltip');
  d.body.append(tip);

  let of = null, timer = 0, left = 0;
  // A name that does not fit is shown whole.
  const cut = n => { const x = n.querySelector(':scope > .l,.cut'); return x && x.scrollWidth > x.clientWidth ? x.textContent.trim() : ''; };
  const words = n => [cut(n), n.dataset.tip].filter(Boolean).join(' · ') || (n.matches('button:not([role=switch])') && !n.textContent.trim() && n.getAttribute('aria-label')) || n.dataset.keys && n.querySelector(':scope > .l')?.textContent || '';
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
    if(n.dataset.keys) tip.append(' ', Object.assign(d.createElement('kbd'), {dir:'ltr', textContent:n.dataset.keys}));
    const at = n.getBoundingClientRect(), {offsetWidth:w, offsetHeight:h} = tip, below = at.bottom + NEAR + h < d.defaultView.innerHeight;
    tip.style.left = Math.max(NEAR, Math.min(d.defaultView.innerWidth - w - NEAR, at.left + at.width / 2 - w / 2)) + 'px';
    tip.style.top = Math.max(NEAR, below ? at.bottom + NEAR : at.top - NEAR - h) + 'px';
    tip.classList.add('on');
    if(n.dataset.tip || n.dataset.keys) n.setAttribute('aria-describedby', 'tip');
  }
  function rest(n, now){
    if(n === of) return;
    const next = now || Date.now() - left < 300 || tip.classList.contains('on'); // from one button to the next there is no wait
    hide();
    if(!n) return;
    of = n;
    timer = setTimeout(show, next ? 0 : WAIT, n);
  }
  d.addEventListener('pointerover', e => e.pointerType !== 'touch' && rest(find(e.target)));
  d.documentElement.addEventListener('pointerleave', hide);
  d.addEventListener('focusin', e => e.target.matches(':focus-visible') && !e.target.matches('input,textarea,select') && rest(find(e.target), true));
  d.addEventListener('focusout', hide);
  for(const what of ['pointerdown', 'keydown', 'wheel']) d.addEventListener(what, hide, {capture:true, passive:true});
}
tips(document);
