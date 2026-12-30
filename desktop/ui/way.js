// The way of a role: the task it finished, the one it stands on, and those ahead of it, from top to bottom.
import {D, I, T, t, fa, esc, txt, roleName, chansOfRole, sessName, snoozed} from './data.js';
import {btn, theirFace} from './views.js';
import {mark} from './marks.js';
import {doing} from './far.js';
import {agentAt, agentBtn, agentHint} from './wake.js';
import {working, left, asking, open, cardOf, flags, news, time, inTurn, newBtn} from './tasks.js';

const svg = d => `<svg viewBox="0 0 20 20" width="14" height="14" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">${d}</svg>`;
export const PAUSE = svg('<path d="M7 4.5v11M13 4.5v11"/>');
const TICK = svg('<path d="m4.4 10.6 3.8 3.8 7.4-8.4"/>'), NEXT = svg('<path d="m4 5 6 5-6 5zM10 5l6 5-6 5z"/>'), PLAY = svg('<path d="m6 4 9 6-9 6z"/>'),
  UP = svg('<path d="M10 16V4.5M5 9l5-5 5 5"/>'), GLASS = svg('<path d="M5 3h10M5 17h10M6 3v2.5c0 2 4 3 4 4.5s-4 2.5-4 4.5V17M14 3v2.5c0 2-4 3-4 4.5s4 2.5 4 4.5V17"/>');

// unseen says that somebody else can send this role a task which nobody has to approve.
export const unseen = r => chansOfRole(r.ID).some(c => c.PeerID && c.Sides.some(s => s.RoleID === r.ID && (!s.AskIn || s.AutoKinds?.includes('task'))));

const title = j => `<button class="wt" data-a="gojob|${j.ID}"><bdi>${txt(j.Title)}</bdi></button>`;
const row = (cls, dot, body, key = '', at = '') => `<div class="${cls}" ${key ? `data-key="${key}" data-job="${at}"` : ''}><div class="k">${dot}</div>${body}</div>`;

export function steps(j){
  const all = j.Steps || [], n = Math.min(all.filter(s => s.Done).length + 1, all.length), said = T(`مرحلهٔ ${fa(n)} از ${fa(all.length)}`, `Step ${n} of ${all.length}`), now = all.find(s => !s.Done);
  return {bar:all.length ? `<div class="wseg" role="img" aria-label="${said}">${all.map((_, i) => `<i class="${i < n ? 'f' : ''}"></i>`).join('')}</div>` : '',
    line:all.length ? now ? `${said} · ${txt(now.Text)}` : T('همهٔ مرحله‌ها انجام شد', 'All steps are done') : time(j)};
}

// stands is one session on the way, with the task it works on.
function stands(r, j, many){
  const s = D.Sessions.find(s => s.ID === j.Session), a = asking(j), name = `<bdi>${esc(r.Name)}</bdi>` + (many && s ? ` (${txt(sessName(s))})` : ''), {bar, line} = steps(j);
  const says = left(j) ? T(`سشن ${name} بسته شد و این کار نیمه‌تمام ماند`, `The session of ${name} was closed before this was done`)
    : j.Loose ? T(`${name} بیرون از کارها از تو می‌پرسد`, `${name} asks you something outside its tasks`)
    : a ? T(`${name} روی این کار منتظر جواب توست`, `${name} waits for your answer on this`)
    : s?.Busy ? T(`${name} الان روی این کار می‌کند`, `${name} works on this now`) : T(`این کار دست ${name} است، ولی الان بیکار است`, `${name} has this task, but is idle now`);
  return row('now ' + (left(j) ? 'idle' : s?.Busy && !a ? 'works' : ''), mark(r), `<div class="wcard"><div class="hint">${says}</div>${title(j)}${bar}
    <div class="row2" style="margin-top:6px"><span class="hint">${line}</span>${left(j) ? btn(T('از همان‌جا ادامه بده', 'Go on from there'), 'jobgo|' + j.ID, 'pri')
      : a ? btn(T('جواب بده', 'Answer'), 'gojob|' + j.ID, 'pri') : btn(T('نگه دار', 'Hold'), `jobmove|${j.ID}|waiting`)}</div></div>`, j.ID, 'now');
}
// rests is the agent without work: what it takes next, or that nothing is left.
function rests(r, given, next, past){
  const j = given || next, hold = r.Nonstop && !given && next && (snoozed('all') || snoozed('project:' + r.ProjectID)), wait = given ? news(given) : hold ? T('پیام‌ها را نگه داشته‌ای. تا برداشته شود کار بعدی شروع نمی‌شود.', 'You hold messages back. The next task starts once that is over.')
    : r.Nonstop && next && !['', 'open'].includes(agentAt(r)) ? agentHint(r) : '';
  return row('now idle', mark(r), `<div class="wcard"><div class="hint">${given ? T('به ایجنت سپرده شد', 'Handed to the agent') : T(`<bdi>${esc(r.Name)}</bdi> بیکار است`, `<bdi>${esc(r.Name)}</bdi> is idle`)}</div>
    ${j ? `<div class="row2" style="margin-top:4px"><span style="flex:1;min-width:120px;font-weight:600">${given ? '' : T('بعدی: ', 'Next: ')}${txt(j.Title)}</span>${given ? agentBtn(r, 'pri') : btn(PLAY + ' ' + T('شروع کن', 'Start'), 'jobgo|' + j.ID, 'pri')}</div>${wait ? `<p class="hint" role="status" style="margin-top:6px">${wait}</p>` : ''}`
      : `<div style="font-weight:600">${past ? T('همهٔ کارها تمام شد', 'All tasks are done') : T('کاری در صف نیست', 'Nothing is in line')}</div>`}</div>`, 'rest', 'now');
}

// beside is a task that something holds up: what it is, whose, and for how long.
function beside(j){
  const w = open(j), x = !j.ForUser && w.length === 1 && cardOf(w[0]), f = flags(j);
  const why = x ? T('منتظر ', 'Waits for ') + `<b>${txt(x.Title)}</b>` : [f?.[1], f?.[2]].filter(Boolean).join(' · ');
  return `<div data-key="${j.ID}" data-job="side">${title(j)}<span class="hint ${j.ForUser && !j.PeerID ? 'you' : ''}">${why}</span><span class="hint">${x?.RoleID ? T('از ', 'From ') + `<bdi>${esc(doing(x))}</bdi> · ` : ''}${time(j)}</span></div>`;
}

// farWay is the way of a role that a colleague has. It has nothing to press but the names of the tasks.
export function farWay(r){
  const js = D.Jobs.filter(j => j.PeerID && j.RoleID === r.RoleID), who = `<bdi>${esc(I.peer[r.peer]?.Name || '?')}</bdi>`, lit = r.Nonstop ? 'lit' : '', pic = theirFace(r.peer, r);
  const here = js.filter(j => j.State === 'doing'), line = js.filter(j => j.State === 'ready').sort(inTurn), side = js.filter(j => j.State === 'waiting');
  const past = js.filter(j => ['done', 'review'].includes(j.State)).sort((a, b) => a.Since < b.Since ? 1 : -1)[0];
  const at = j => { const {bar, line} = steps(j); return row('now ' + (working(j) ? '' : 'idle'), pic, `<div class="wcard">${title(j)}${bar}<span class="hint">${line}</span></div>`, j.ID, 'now'); };
  return `<div class="wayw"><div class="way ${r.Nonstop && line.length ? 'on' : ''}">
      ${past ? row('past', `<span class="d">${TICK}</span>`, `<div class="wrow">${title(past)}<span>· ${past.State === 'done' ? T('تمام شد', 'done') : T('در بررسی', 'in review')}</span></div>`, past.ID, 'past') : ''}
      ${here.map(at).join('') || row('now idle', pic, `<div class="wcard"><div class="hint">${T('الان کاری در دست ندارد', 'Works on nothing now')}</div></div>`, 'rest', 'now')}
      ${line.length ? row(lit, `<span class="d gd">${r.Nonstop ? NEXT : PAUSE}</span>`, `<div class="wrow hint"><span>${r.Nonstop ? T('بدون توقف می‌رود سراغ بعدی', 'Goes on to the next without stopping') : T(`اینجا می‌ایستد تا ${who} بگوید`, `Stops here until ${who} says so`)}</span></div>`, 'gate', 'gate') : ''}
      ${line.map((j, i) => row(lit, `<span class="d">${fa(i + 1)}</span>`, `<div class="wrow">${title(j)}</div>`, j.ID, 'n' + i)).join('')}</div>
    ${side.length ? `<aside class="wside" aria-label="${T('کنار مسیر', 'Beside the way')}"><h3>${GLASS} ${T('کنار مسیر', 'Beside the way')}</h3>${side.map(beside).join('')}</aside>` : ''}</div>`;
}

export function way(r){
  const js = D.Jobs.filter(j => !j.PeerID && j.RoleID === r.ID), here = js.filter(j => j.State === 'doing' || asking(j)?.Hook && working(j));
  const given = js.filter(j => j.State === 'ready' && j.Asked), line = js.filter(j => j.State === 'ready' && !j.Asked), side = js.filter(j => j.State === 'waiting' && !here.includes(j));
  const past = js.filter(j => ['done', 'review'].includes(j.State)).sort((a, b) => a.Since < b.Since ? 1 : -1)[0];
  const first = here.length ? [] : given.splice(0, 1), lit = r.Nonstop ? 'lit' : '';
  const ahead = [...given.map(j => [j, `<span class="hint">${T('به ایجنت سپرده شد', 'Handed to the agent')}</span>`]),
    ...line.map((j, i) => [j, i ? btn(UP, 'jobraise|' + j.ID, 'quiet', `aria-label="${T('جلو انداختن ', 'Move up: ')}${esc(j.Title)}"`) : ''])];
  return `<div class="head" style="padding-bottom:0"><div class="row2" style="justify-content:space-between"><h1 style="font-size:20px">${t('tasks')}</h1>${newBtn(r.ProjectID, r.ID)}</div></div>
    <div class="wayw"><div class="way ${r.Nonstop && line.length ? 'on' : ''}">
      ${past ? row('past', `<span class="d">${TICK}</span>`, `<div class="wrow">${title(past)}<span>· ${past.State === 'done' ? T('تمام شد', 'done') : T('در بررسی', 'in review')}</span></div>`, past.ID, 'past') : ''}
      ${here.map(j => stands(r, j, here.length > 1)).join('') || rests(r, first[0], line[0], past)}
      ${line.length ? row(lit, `<span class="d gd">${r.Nonstop ? NEXT : PAUSE}</span>`, `<button class="btn gate" aria-pressed="${r.Nonstop}" data-a="nonstop|${r.Nonstop ? '' : 1}">${r.Nonstop ? T('بدون توقف می‌رود سراغ بعدی', 'Goes on to the next without stopping') : T('اینجا می‌ایستد تا تو بگویی', 'Stops here until you say so')}</button>`, 'gate', 'gate') : ''}
      ${ahead.map(([j, end], i) => row(lit, `<span class="d">${fa(i + 1)}</span>`, `<div class="wrow">${title(j)}${end}</div>`, j.ID, 'n' + i)).join('')}</div>
    ${side.length ? `<aside class="wside" aria-label="${T('کنار مسیر', 'Beside the way')}"><h3>${GLASS} ${T('کنار مسیر', 'Beside the way')}</h3>
      ${side.map(beside).join('')}
      ${side.some(j => !j.ForUser && j.Waits?.some(w => !w.Over)) ? `<p class="hint" style="margin-top:10px">${T('گره که باز شود، به مسیر برمی‌گردد.', 'Once nothing holds it up, it comes back to the way.')}</p>` : ''}</aside>` : ''}</div>`;
}
