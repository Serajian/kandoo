// The comb at the top: a message stands at the visitor and goes on only with their yes. And the button that copies the command.
const say = document.documentElement.lang === 'fa'
  ? {copied:'کپی شد', wait:['سؤال، از frontend به backend', 'نوع فیلد price چیست؟'], yes:['تأیید شد', 'سؤال به backend رسید. دارد نگاه می‌کند.'],
     back:['جواب، از backend به frontend', 'عدد صحیح، به ریال.'], no:['رد شد', 'این سؤال به backend نرسید.']}
  : {copied:'Copied', wait:['Question, from frontend to backend', 'What type does the price field have?'], yes:['Approved', 'The question reached backend. It is looking.'],
     back:['Answer, from backend to frontend', 'An integer, in cents.'], no:['Rejected', 'The question never reached backend.']};

const svg = document.querySelector('.comb svg'), note = document.querySelector('.note'), rtl = document.dir === 'rtl', W = 1000, MID = 120;
const hex = (x, y, r, turn) => Array.from({length:6}, (_, i) => { const a = Math.PI / 3 * i + (turn ? Math.PI / 6 : 0); return (x + r * Math.cos(a)).toFixed(1) + ',' + (y + r * Math.sin(a)).toFixed(1); }).join(' ');
const ends = [95, 500, 905], S = 21, cells = [];
for(const mid of [297.5, 702.5]) for(let col = -3; col <= 3; col++) for(let row = -2; row <= 2; row++){
  const y = MID + (row + Math.abs(col % 2) / 2) * S * Math.sqrt(3);
  if(Math.abs(y - MID) < 60) cells.push({x:mid + col * S * 1.5, y});
}
const flip = x => rtl ? W - x : x;
svg.innerHTML = cells.map(c => `<polygon class="hx" points="${hex(flip(c.x), c.y, S - 1.5)}"/><polygon class="drop" points="${hex(flip(c.x), c.y, S - 5)}"/>`).join('')
  + ends.map(e => `<polygon class="big" points="${hex(flip(e), MID, 92, 1)}"/>`).join('')
  + `<text x="${flip(ends[0])}" y="142">F</text><text x="${flip(ends[2])}" y="142">B</text>`
  + '<g class="you"><circle cx="500" cy="98" r="20"/><path d="M462 158c4-24 18-34 38-34s34 10 38 34"/></g>';
const drops = [...svg.querySelectorAll('.drop')], big = [...svg.querySelectorAll('.big')], calm = matchMedia('(prefers-reduced-motion:reduce)').matches;

/* honey runs from one end to the other; gives the time it needs */
function run(from, to, change){
  const a = Math.min(from, to), b = Math.max(from, to); let last = 0;
  cells.forEach((c, i) => {
    if(c.x < a || c.x > b) return;
    const d = calm ? 0 : Math.abs(c.x - from) * 1.9; last = Math.max(last, d);
    drops[i].style.setProperty('--d', d + 'ms'); change(drops[i].classList);
  });
  return calm ? 0 : last + 340;
}
const lit = n => big.forEach((b, i) => b.classList.toggle('lit', i === n));
const nap = ms => new Promise(r => setTimeout(r, ms));
const yes = note.querySelector('[data-yes]'), no = note.querySelector('[data-no]'), again = note.querySelector('[data-again]'), words = note.querySelector('[aria-live]');
function show([small, strong], buttons){
  words.querySelector('small').textContent = small; words.querySelector('strong').textContent = strong;
  const had = note.contains(document.activeElement);
  for(const b of [yes, no, again]) b.hidden = !buttons.includes(b);
  if(had && buttons.length) buttons[0].focus({preventScroll:true});
}
async function start(){
  show(say.wait, [yes, no]);
  run(0, W, c => c.remove('on', 'back')); await nap(calm ? 0 : 60);
  run(ends[0], ends[1], c => c.add('on')); lit(1);
}
yes.onclick = async () => {
  show(say.yes, []); lit(-1);
  await nap(run(ends[1], ends[2], c => c.add('on'))); lit(2); await nap(1300);
  await nap(run(ends[2], ends[0], c => c.add('back'))); lit(0); show(say.back, [again]);
  again.focus({preventScroll:true});
};
no.onclick = async () => { show(say.no, [again]); lit(-1); run(ends[1], ends[0], c => c.remove('on')); };
again.onclick = start;
start();

for(const b of document.querySelectorAll('[data-copy]')) b.onclick = async () => {
  const code = b.previousElementSibling, was = b.textContent;
  try { await navigator.clipboard.writeText(code.textContent); b.textContent = say.copied; setTimeout(() => b.textContent = was, 1600); }
  catch { getSelection().selectAllChildren(code); }
};
