// The comb whose cells wake up and fill with honey when the window opens.
// The picture is design/splash.html, frame for frame.
const DUR = 3.4, VB = 340, C = VB / 2, N = 3;

const pointyNorm = (x, y) => Math.max(Math.abs(x), Math.abs(.5 * x + .8660254 * y), Math.abs(.5 * x - .8660254 * y));
const hex = (cx, cy, s, flat) => Array.from({length:6}, (_, i) => {
  const a = Math.PI / 180 * (60 * i + (flat ? 0 : -90));
  return [cx + s * Math.cos(a), cy + s * Math.sin(a)];
});
const clamp01 = x => Math.min(1, Math.max(0, x));
const seg = (p, a, b) => clamp01((p - a) / (b - a));
const smooth = x => x * x * (3 - 2 * x);
const back = x => 1 + 2.9 * (x - 1) ** 3 + 1.9 * (x - 1) ** 2;

/* the cells, and the hexagon they are cut to */
function comb(){
  const raw = [];
  for(let q = -N; q <= N; q++) for(let r = -N; r <= N; r++)
    if(Math.abs(q) + Math.abs(r) + Math.abs(q + r) <= 2 * N) raw.push([1.5 * q, Math.sqrt(3) * (r + q / 2)]);
  const mx = Math.max(...raw.map(c => Math.abs(c[0]))), my = Math.max(...raw.map(c => Math.abs(c[1])));
  const K = Math.min((C - 8) / (mx + 1), (C - 8) / (my + .8660254)), w = K * .9;
  const cells = raw.map((c, i) => {
    const x = C + c[0] * K, y = C + c[1] * K, inner = hex(x, y, w, true), ys = inner.map(p => p[1]);
    return {x, y, w, inner, top:Math.min(...ys), bot:Math.max(...ys), ph:Math.sin(i * 12.9898) * .5 + .5};
  });
  return {cells, out:hex(C, C, (Math.max(...raw.map(c => pointyNorm(c[0] * K, c[1] * K))) + K * .37) / .8660254, false),
    top:Math.min(...cells.map(c => c.top)) - 2, bot:Math.max(...cells.map(c => c.bot)) + 2};
}

function path(ctx, pts){
  ctx.beginPath();
  pts.forEach((p, i) => i ? ctx.lineTo(...p) : ctx.moveTo(...p));
  ctx.closePath();
}

/* one frame, p from 0 to 1 */
function draw(ctx, {cells, out, top, bot}, p){
  const px = ctx.canvas.width / VB;
  ctx.setTransform(px, 0, 0, px, 0, 0);
  ctx.clearRect(0, 0, VB, VB);
  ctx.save();

  /* the whole mark arrives, then breathes once at the end */
  const arrive = smooth(seg(p, 0, .14)), size = (.955 + .045 * arrive) * (1 + Math.sin(Math.PI * seg(p, .74, .96)) * .012);
  ctx.translate(C, C); ctx.scale(size, size); ctx.translate(-C, -C);
  ctx.globalAlpha = arrive;
  path(ctx, out); ctx.clip();
  ctx.fillStyle = '#171310'; ctx.fill();

  /* how high the honey is: a slow, thick start and a damped settle */
  const wob = Math.sin(seg(p, .62, 1) * Math.PI * 3.4) * Math.exp(-seg(p, .62, 1) * 4.2) * 4.5;
  const level = bot - smooth(seg(p, .08, .7)) * (bot - top) + wob;
  const resolve = smooth(seg(p, .68, .94)), wave = Math.sin(Math.PI * seg(p, .7, .98)); // one ripple runs through at the end

  for(const c of cells){
    const h = c.bot - c.top, y = level + (c.ph - .5) * h * .1, lead = h * 1.8;
    const app = clamp01((c.bot + lead - y) / lead); // a cell wakes up just before the honey reaches it
    if(app <= 0) continue;
    const ab = back(app), f = clamp01((c.bot - y) / h);
    const pop = Math.sin(Math.PI * clamp01((f - .7) / .3)) * .075; // it jumps as it tops up
    const sc = .82 + .18 * ab + pop + wave * .05 * Math.sin((c.bot - top) / (bot - top) * 7 + wave * 3);
    ctx.save();
    ctx.translate(c.x, c.y); ctx.rotate((1 - ab) * -Math.PI / 3); ctx.scale(sc, sc); ctx.translate(-c.x, -c.y);
    ctx.globalAlpha = Math.min(1, app * 1.6);
    path(ctx, c.inner); ctx.clip();
    ctx.fillStyle = '#241B10'; ctx.fill(); // an empty cell is a dark socket

    if(y < c.bot){
      const g = ctx.createLinearGradient(0, c.bot, 0, Math.max(y, c.top) - h * .2);
      g.addColorStop(0, '#A35C06'); g.addColorStop(.45, '#D18E22'); g.addColorStop(1, '#F3BE60');
      ctx.fillStyle = g;
      const m = Math.min(h * .16, 5.5) * (1 - f * .45); // honey climbs the walls
      ctx.beginPath();
      ctx.moveTo(c.x - c.w * 1.3, y); ctx.quadraticCurveTo(c.x, y + m, c.x + c.w * 1.3, y);
      ctx.lineTo(c.x + c.w * 1.3, c.bot + 5); ctx.lineTo(c.x - c.w * 1.3, c.bot + 5);
      ctx.closePath(); ctx.fill();

      if(f < .995){ // the bright line where the honey meets the air
        ctx.strokeStyle = 'rgba(255,224,160,.75)'; ctx.lineWidth = 1.1;
        ctx.beginPath();
        ctx.moveTo(c.x - c.w * 1.1, y); ctx.quadraticCurveTo(c.x, y + m, c.x + c.w * 1.1, y);
        ctx.stroke();
      }

      const gx = c.x - c.w * .3, gy = Math.max(y + m * .6, c.top + h * .18) + h * .1;
      const gloss = ctx.createRadialGradient(gx, gy, 0, gx, gy, c.w * .85);
      gloss.addColorStop(0, `rgba(255,241,206,${(.34 * f * (1 - resolve)).toFixed(3)})`);
      gloss.addColorStop(1, 'rgba(255,241,206,0)');
      ctx.fillStyle = gloss; path(ctx, c.inner); ctx.fill();

      if(resolve > 0 && f > .995){ ctx.globalAlpha = resolve; ctx.fillStyle = '#E09B2D'; ctx.fill(); }
    }
    ctx.restore();
  }

  const sw = seg(p, .66, .94); // one slow gloss across the finished comb
  if(sw > 0 && sw < 1){
    const band = ctx.createLinearGradient(0, 0, VB, VB * .35);
    band.addColorStop(Math.max(0, sw - .22), 'rgba(255,255,255,0)');
    band.addColorStop(sw, `rgba(255,255,255,${(.3 * Math.sin(Math.PI * sw)).toFixed(3)})`);
    band.addColorStop(Math.min(1, sw + .22), 'rgba(255,255,255,0)');
    ctx.fillStyle = band; path(ctx, out); ctx.fill();
  }
  ctx.restore();
}

export function splash(brand){
  if(matchMedia('(prefers-reduced-motion: reduce)').matches || document.hidden) return;
  const el = document.createElement('div');
  el.className = 'splash'; el.setAttribute('aria-hidden', 'true');
  el.style.setProperty('--dur', DUR + 's');
  el.innerHTML = '<canvas></canvas><b></b>';
  const cv = el.firstChild, ctx = cv.getContext('2d');
  if(!ctx) return; // without a picture the window just opens
  el.lastChild.textContent = brand;
  document.body.append(el);
  let over = false;
  const end = () => { if(over) return; over = true; el.classList.add('off'); setTimeout(() => el.remove(), 400); };
  el.addEventListener('click', end);
  addEventListener('keydown', end, {once:true});
  cv.width = cv.height = Math.round(cv.clientWidth * Math.min(devicePixelRatio || 1, 2.5));
  const shape = comb(), t0 = performance.now();
  requestAnimationFrame(function frame(now){
    if(over) return;
    const p = clamp01((now - t0) / (DUR * 1000));
    draw(ctx, shape, p);
    if(p < 1) requestAnimationFrame(frame);
  });
  setTimeout(end, DUR * 1000 + 500); // by the clock: a covered window draws no frames. The rest is the glow of the name.
}
