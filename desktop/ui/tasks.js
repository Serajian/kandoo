// The board: the tasks of the agents as cards in columns, and the drawer with everything about one of them.
import {grip} from './widths.js';
import {D, I, PART, S, T, t, fa, esc, txt, when, months, dayIn, count, names, iso, CLIP, GEAR, HELP, TALK, roleName, projRoles, otherEnd, remotesOf, isAside, sessions} from './data.js';
import {btn, inp} from './views.js';
import {attached, base64, chosen, fileAt, MB, MOST} from './pics.js';
import {unseen, steps, PAUSE} from './way.js';
import {byPlace, lead, movable, sorting} from './sort.js';
import {filterLine, lately, picked} from './pick.js';
import {isOpen} from './desk.js';
import {bare, commandOf} from './run.js';
import {isPlan, planText, planWays} from './plan.js';
import {agentAt, agentBtn, agentHint, agentWord, waking, wakeStrip} from './wake.js';
import {behindBtn, about, checks as canCheck, doing, off, onWay, owner, people, picture, seenBy, wants, watchers, wishBox} from './far.js';

export const COLS = ['inbox', 'ready', 'doing', 'waiting', 'review', 'done'];
const STATE = {__proto__:null, inbox:['ورودی', 'Inbox'], ready:['آماده', 'Ready'], doing:['در حال انجام', 'In progress'], waiting:['منتظر', 'Waiting'], review:['بررسی', 'Review'],
  done:['انجام شد', 'Done'], dropped:['لغو شد', 'Cancelled']};
export const stateName = s => T(...(STATE[s] || [esc(s), esc(s)]));

export const working = j => j.PeerID ? j.Live : D.Sessions.some(s => s.ID === j.Session);
// left is work whose session was closed before the end.
export const left = j => j.State === 'doing' && !working(j) && !j.Asked;
export const needs = j => !j.PeerID && ['waiting', 'review'].includes(j.State) && j.ForUser; // this user, and not a colleague
export const calls = j => !j.PeerID && (j.State === 'inbox' || needs(j) || left(j) || wants(j).length > 0); // the dot
// mine counts what stands still until the user says something. What is not allowed yet is counted under "Needs you".
export const mine = () => D.Jobs.filter(needs).length;
export const jobOf = m => D.Jobs.find(j => j.MessageID && j.MessageID === m.ID);

export function who(j, id){
  if(!id) return T('تو', 'You');
  if(id === 'kandoo') return t('brand');
  if(I.role[id]) return roleName(id);
  if(I.peer[id] || id === j.PeerID) return I.peer[id]?.Name || j.Owner;
  const c = I.chan[I.msg[j.MessageID]?.ChannelID], o = c && otherEnd(c, j.RoleID), r = I.remote[id];
  return o ? names(o.role, o.who) : r ? names(r.Role, I.peer[r.peer]?.Name) : j.Names?.[id] ? names(j.Names[id], id === j.RoleID && j.Owner) : T('نقش همکار', 'A colleague’s role');
}
// asker is who wants the work: a role, or the person who wrote by hand.
const asker = j => !j.Manual && j.FromRole ? who(j, j.FromRole) : who(j, j.AskedBy);

function span(ms){
  const m = Math.max(1, Math.round(ms / 60e3)), n = m < 60 ? [m, 'دقیقه', 'min'] : m < 48 * 60 ? [Math.round(m / 60), 'ساعت', 'h'] : [Math.round(m / 1440), 'روز', 'd'];
  return fa(n[0]) + ' ' + T(n[1], n[2]);
}
const since = j => new Date() - new Date(j.Since);
// waited is how long a task stood under "Waiting", from its history.
const waited = j => (j.Log || []).reduce((sum, e, i, all) => sum + (e.State === 'waiting' ? new Date(all[i + 1]?.At || j.DoneAt) - new Date(e.At) : 0), 0);
// took parts the work from the waiting once a task is over.
const took = j => [[j.Worked, 'کار', 'of work'], [waited(j), 'انتظار', 'of waiting']].filter(([ms]) => ms >= 60e3).map(([ms, f, e]) => span(ms) + ' ' + T(f, e)).join(' · ');
const ended = j => new Date(j.DoneAt).toDateString() === new Date().toDateString() ? T('امروز ', 'Today ') + when(j.DoneAt) : when(j.DoneAt);
export function time(j){
  switch(j.State){
    case 'inbox': return T('شروع نشده', 'Not started');
    case 'ready': return j.Asked ? T('به ایجنت سپرده شد', 'Handed to the agent') : T('از ', 'Since ') + when(j.Since);
    case 'doing': return left(j) ? T('رها شده', 'Left unfinished') : T(span(j.Worked + since(j)) + ' کار', span(j.Worked + since(j)) + ' of work');
    case 'waiting': return T(span(since(j)) + ' انتظار', 'For ' + span(since(j)));
    case 'review': return T('دور ' + fa(j.Rounds + 1) + ' بررسی', 'Check ' + (j.Rounds + 1));
    case 'done': return j.Worked ? T(span(j.Worked) + ' کار', span(j.Worked) + ' of work') : when(j.DoneAt);
  }
  return when(j.DoneAt);
}

/* ---------- what a task waits for ---------- */
const svg = d => `<svg viewBox="0 0 20 20" width="14" height="14" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round">${d}</svg>`;
const CLOCK = svg('<circle cx="10" cy="10" r="7.2"/><path d="M10 6v4.2l2.7 1.8"/>'), SHELL = svg('<rect x="2.4" y="3.6" width="15.2" height="12.8" rx="2.4"/><path d="m5.8 7.6 2.6 2.4-2.6 2.4M10.6 12.6h3.6"/>'), EYE = svg('<path d="M2.4 10S5.2 4.8 10 4.8 17.6 10 17.6 10 14.8 15.2 10 15.2 2.4 10 2.4 10Z"/><circle cx="10" cy="10" r="2.3"/>'), TICK = svg('<path d="m4.4 10.6 3.8 3.8 7.4-8.4"/>'), CROSS = svg('<path d="m5.4 5.4 9.2 9.2M14.6 5.4l-9.2 9.2"/>'), GO = svg('<path d="m6.5 4.5 8.5 5.5-8.5 5.5z" fill="currentColor"/>');
export const asking = j => j.State === 'waiting' && j.Ask && !j.Ask.Answer ? j.Ask : null;
export const open = j => (j.Waits || []).filter(w => !w.Over);
// cardOf is the task behind something that is waited for. What another role was asked for lies on the board as well.
export const cardOf = w => w.Job ? I.job[w.Job] : D.Jobs.find(j => j.MessageID === w.Message);
// knot is the last task of the chain, the one that holds up all the others.
function knot(j){
  for(let n = 0; n < 20; n++){
    const next = !asking(j) && j.State === 'waiting' && open(j).map(cardOf).find(Boolean);
    if(!next) break;
    j = next;
  }
  return j;
}
const num = j => j.PeerID && !j.Num ? owner(j) : T('کار #', 'task #') + fa(j.Num) + (j.PeerID ? T(' ', ' of ') + owner(j) : '');
function whose(w){
  const m = I.msg[w.Message], c = m && I.chan[m.ChannelID], o = c && otherEnd(c, m.FromRole);
  return o ? names(o.role, o.who) : T('نقش دیگر', 'another role');
}
const waitsFor = w => w.Job ? (I.job[w.Job] ? num(I.job[w.Job]) : esc(w.Name) || T('یک کار دیگر', 'another task')) : T('جواب ', 'the reply of ') + whose(w);
export const doingWhat = a => isPlan(a) ? T('طرح ایجنت', 'Plan of the agent') : a.Tool === 'Bash' ? T('اجرای یک دستور', 'Run a command') : T('استفاده از ', 'Use ') + `<bdi>${esc(a.Tool)}</bdi>`;

// flags is what a card says at a glance: a word, and the line that explains it.
export function flags(j){
  const a = asking(j), w = open(j), lines = list => list.map(waitsFor).join(T(' و ', ' and '));
  if(a) return a.Questions?.length ? [HELP, T('از تو می‌پرسد', 'Asks you'), txt(a.Questions[0].Text)] : isPlan(a) ? [HELP, T('طرحش آماده است', 'Its plan is ready'), T('بخوان و تأیید کن', 'Read it and approve it')] : [SHELL, T('اجازه می‌خواهد', 'Wants permission'), doingWhat(a)];
  if(left(j)) return [CLOCK, T('رها شده', 'Left unfinished'), ''];
  const days = j.State === 'review' ? Math.floor(since(j) / 864e5) : 0, late = days ? T(`${days > 1 ? fa(days) : 'یک'} روز است بررسی نشده`, `Not checked for ${days > 1 ? days + ' days' : 'a day'}`) : '';
  if(j.State === 'review' && j.ForUser) return [EYE, j.PeerID ? T('منتظر تأیید ', 'To be checked by ') + owner(j) : T('منتظر تأیید تو', 'Waits for your check'), late];
  if(late) return [EYE, '', late];
  if(j.State !== 'waiting') return null;
  if(j.ForUser) return [HELP, j.PeerID ? T('منتظر ', 'Waits for ') + owner(j) : T('منتظر تو', 'Waits for you'), reason(j)];
  if(w.length) return [CLOCK, w.length > 1 ? T(`منتظر ${fa(w.length)} چیز`, `Waits for ${w.length} things`) : T('منتظر', 'Waiting'), lines(w)];
  return j.Reason ? [CLOCK, '', reason(j)] : null;
}

// ending says how a colleague ended a task of the user.
const ending = j => ({refused:T(`${owner(j)} قبول نکرد`, `${owner(j)} did not accept it`), closed:T('با بسته شدن کانال تمام شد', 'It ended with its channel')}[j.Ended] || T(`${owner(j)} لغو کرد`, `${owner(j)} cancelled it`)) + (j.Reason ? `: <bdi>${txt(j.Reason)}</bdi>` : '');
const seen = (j, cls) => btn(T('دیدم', 'Got it'), 'jobsee|' + j.ID, cls);

/* ---------- the board ---------- */
// inTurn is how those that are ready are taken, from the top down. Those of one role are a line of their own.
export const inTurn = (a, b) => lead(a) - lead(b) || byPlace('ready')(a, b);
// turns puts them in one column: those in line, where every role has its own order and the user says which role is above, and below them what is not started.
export const turns = js => {
  const all = [...js].sort(byPlace('ready')), line = all.filter(j => lead(j) < 2), of = {};
  [...line].sort(inTurn).forEach(j => (of[j.RoleID] ||= []).push(j));
  return [...line.map(j => of[j.RoleID].shift()), ...all.filter(j => lead(j) > 1)];
};
// lined says when the turn of a task that is ready comes, or that it still has to be started. A role that works nonstop takes all of its own.
export function lined(j){
  if(j.State !== 'ready') return '';
  const r = I.remote[j.RoleID] || I.role[j.RoleID];
  if(lead(j) > 1) return `<span class="jflag idle">${T('شروع نشده', 'Not started')}</span>`;
  const turn = D.Jobs.filter(x => x.State === 'ready' && x.RoleID === j.RoleID && lead(x) < 2).sort(inTurn).findIndex(x => x.ID === j.ID);
  return `<span class="jflag next">${GO}<span>${turn ? T(`نوبت ${fa(turn + 1)}`, `No. ${turn + 1} in line`) : T('بعدی در صف', 'Next in line')}${turn || j.PeerID || ['', 'open'].includes(agentAt(r)) ? '' : ' · ' + agentWord(r)}</span></span>`;
}
export function flagged(j){
  if(j.Ended) return `<span class="jwhy bad">${CROSS} ${ending(j)}</span>`;
  const f = flags(j), w = j.Wishes?.[0], tag = !w ? '' : !w.Here ? T('منتظر جواب تو', 'Waits for your answer') : w.Status === 'refused' ? T('انجام نشد', 'Not done') : w.Status === 'waits' ? T('منتظر تأیید ', 'To be allowed by ') + owner(j) : T('در راه', 'On its way');
  return (tag ? `<span class="jflag">${TALK}<span>${tag}</span></span>` : '') + (f ? `${f[1] ? `<span class="jflag">${f[0]}<span>${f[1]}</span></span>` : ''}${f[2] ? `<span class="jwhy">${f[2]}</span>` : ''}` : '');
}
export const PAGE = 50; // cards of a column at a time
// starts and stops say what the keys S and P do with a task: the same as its buttons.
export const starts = j => !!j.RoleID && !j.PeerID && !j.Ended && !asking(j) && !!{inbox:!j.MessageID, ready:!j.Asked, doing:left(j), waiting:!open(j).length || j.ForUser}[j.State];
// A role that works without stopping would take it again at once, so there it is held.
export const stops = j => j.PeerID || j.Ended ? '' : j.State === 'doing' || j.State === 'ready' && lead(j) < 2 && I.role[j.RoleID]?.Nonstop ? 'waiting' : j.State === 'ready' && j.Asked ? 'ready' : '';
const keyed = j => `<span class="jkeys" aria-hidden="true">${starts(j) ? `<span><kbd>S</kbd> ${started(j) ? T('ادامه', 'Go on') : T('شروع', 'Start')}</span>` : ''}${stops(j) ? `<span><kbd>P</kbd> ${T('توقف', 'Stop')}</span>` : ''}<span><kbd>↵</kbd> ${T('باز کردن', 'Open')}</span></span>`;
// line is what "Stop the line" stops: what stands in line on the board that is shown.
let line = [];
const inLine = j => movable(j) && j.State === 'ready' && lead(j) < 2;
export const stopping = ids => ids.filter(id => I.job[id] && inLine(I.job[id]));
const mixed = () => D.Jobs.some(j => j.PeerID); // without a colleague the pictures say nothing new
const card = j => j.Ended ? `<div class="jend" data-key="end ${j.ID}">${face(j)}${seen(j)}</div>` : face(j);
const face = j => `<button class="jcard ${S.job === j.ID ? 'on' : ''} ${needs(j) || left(j) && !j.PeerID || wants(j).length ? 'calls' : ''} ${off(j) ? 'old' : ''}" data-key="${j.ID}" data-job="${j.State}" ${movable(j) ? 'data-move="1" aria-keyshortcuts="Alt+ArrowUp Alt+ArrowDown"' : ''} ${j.State === 'ready' && lead(j) < 2 ? 'data-line="1"' : ''} data-a="job|${j.ID}" aria-expanded="${S.job === j.ID}">
    <span class="jt" dir="auto">${txt(j.Title)}</span>${j.Ended ? '' : lined(j)}${flagged(j)}<span class="jf">${mixed() ? picture(j) : ''}<span class="cut" dir="auto">${j.RoleID ? esc(doing(j)) : T('بدون نقش', 'No role')}${j.PeerID ? `<span class="vh"> · ${T('نقش ', 'role of ')}${owner(j)}</span>` : ''}</span>${calls(j) ? `<i class="bell" role="img" aria-label="${T('منتظر تو', 'Waits for you')}"></i>` : ''}${j.Loose ? `<span class="jn">${T('بدون کار', 'No task')}</span>` : j.Num ? `<span class="jn"><bdi dir="ltr">#${fa(j.Num)}</bdi></span>` : ''}</span>${S.phone ? '' : keyed(j)}</button>`;
const SORT = {waiting:(a, b) => needs(b) - needs(a) || (a.Since < b.Since ? -1 : 1), done:(a, b) => a.DoneAt < b.DoneAt ? 1 : -1}; // the others keep the order in which agents take them
export const inColumn = (jobs, s) => { const place = byPlace(s), js = jobs.filter(j => (j.Ended ? 'waiting' : j.State) === s); return s === 'ready' ? turns(js) : js.sort((a, b) => !!b.Ended - !!a.Ended || place(a, b) || (SORT[s]?.(a, b) ?? 0)); };
// bin is the way into the archive, n how many tasks lie there when that is known.
function board(jobs, bin){
  const shown = jobs.find(j => j.ID === S.job) || S.old?.ID === S.job && I.job[S.job]; // one of the archive that another task led to
  line = jobs.filter(inLine).map(j => j.ID);
  return `<div class="bwrap"><div class="cols" tabindex="-1">${COLS.map(s => {
    // The one that is open is always among those that are shown.
    const js = inColumn(jobs, s), n = Math.max(S.jobMore[s] || PAGE, js.findIndex(j => j.ID === S.job) + 1), rest = js.slice(n);
    return `<section class="jcol" data-key="${s}" data-next="${rest.find(movable)?.ID || ''}" aria-label="${stateName(s)}"><h2><span>${stateName(s)}</span>${js.length ? `<span class="n">${fa(js.length)}</span>` : ''}${s === 'ready' && line.length ? `<button class="btn quiet stopl" data-key="stopline" data-a="stopline" aria-keyshortcuts="Shift+P">${PAUSE}<span>${T('توقف صف', 'Stop the line')}</span><kbd dir="ltr">⇧P</kbd></button>` : ''}</h2>${js.slice(0, n).map(card).join('')}${rest.length ? btn(T(`${fa(Math.min(PAGE, rest.length))} کار دیگر`, `${Math.min(PAGE, rest.length)} more`), 'jobmore|' + s, 'quiet more') : ''}${s === 'done' ? bin : ''}</section>`;
  }).join('')}</div>${shown ? drawer(shown) : ''}<p id="sorted" class="vh" role="status"></p></div>`;
}
export const newBtn = (p, r) => btn('+ ' + t('newTask'), `newtask|${p}|${r}`, 'pri', 'data-key="newtask"');

// onBoard leaves out what lies in a project that was set aside, unless it waits for the user.
export const onBoard = j => !isAside(j.ProjectID) || calls(j) || !!j.Ended;
// barOf is the line above the board, and what of the tasks it lets through.
function barOf(first, of, hint, p){
  const all = people(p), whose = {key:'jobWho', name:T('آدم', 'People'), one:['نفر', 'person', 'people'], all:all.length ? [{ID:'me', Name:T('خودم', 'Me')}, ...lately(all, j => j.PeerID)] : []};
  const at = picked(first), who = picked(whose), fits = (list, id) => !list.length || list.some(x => x.ID === id);
  const only = at.length === 1 ? at[0].ID : '';
  if(S.arch) return [`<div class="row2 bbar">${archFind()}${filterLine([first, whose], hint)}${archKinds()}</div>`, []];
  return [`<div class="row2 bbar">${filterLine([first, whose], hint)}<span class="row2 x">${behindBtn(p || only)}<button class="ico" data-a="jobprefs" data-tip="${T('تنظیمات کارها', 'Settings of tasks')}" aria-label="${T('تنظیمات کارها', 'Settings of tasks')}">${GEAR}</button>${newBtn(p || only, p ? only : '')}</span></div>`,
    D.Jobs.filter(j => (p ? j.ProjectID === p : onBoard(j)) && fits(at, of(j)) && fits(who, j.PeerID || 'me')), only,
    archBtn(p ? D.Archived[p] : Object.entries(D.Archived).reduce((n, [id, k]) => n + (!isAside(id) && fits(at, id) ? k : 0), 0), who.length || p && at.length)];
}

/* ---------- the archive ---------- */
// It stands in the place of the columns. S.arch is {kind, q, n, want, got}: what is looked for, how many lines are
// shown, what was asked of Go last and what came. The filter above it is the one of the board.
const archBtn = (n, narrow) => n ? btn(T('بایگانی', 'Archive') + (narrow ? '' : ' · ' + count(n, 'کار', n === 1 ? 'task' : 'tasks')), 'archive', 'quiet more', 'data-key="archive"') : '';
const archFind = () => { const l = T('جستجو در عنوان، شرح و نتیجه', 'Search titles, descriptions and results'); return `<input id="archq" class="srch" placeholder="${l}" aria-label="${l}" value="${esc(S.arch.q)}" data-live="archq" autocomplete="off" spellcheck="false">`; };
const archKinds = () => `<span class="chips" role="group" aria-label="${T('کدام کارها', 'Which tasks')}">${[['', T('همه', 'All')], ['done', T('انجام‌شده', 'Done')], ['dropped', T('لغو و رد شده', 'Cancelled and rejected')]]
  .map(([k, l]) => `<button class="chip ${S.arch.kind === k ? 'on' : ''}" aria-pressed="${S.arch.kind === k}" data-a="archkind|${k}">${l}</button>`).join('')}</span>`;
const archBack = () => btn(T('→ تختهٔ کارها', '← Task board'), 'archive', 'quiet', 'id="arch-x"');
// archQuery is what Go is asked for, p the project whose board it is.
const archQuery = p => ({Text:S.arch.q.trim(), State:S.arch.kind, Projects:p ? [p] : S.jobProj, Without:p ? [] : [...I.aside], Roles:p ? S.jobRole : [], People:S.jobWho.map(id => id === 'me' ? '' : id), Limit:S.arch.n});
function archive(p){
  const a = S.arch, {Jobs:js = [], in:groups = []} = a.got || {}, all = groups.reduce((n, g) => n + g.n, 0), shown = I.job[S.job];
  a.want = archQuery(p);
  const row = j => `<button class="arow ${S.job === j.ID ? 'on' : ''}" data-key="${j.ID}" data-job="${j.State}" data-a="job|${j.ID}" aria-expanded="${S.job === j.ID}"><span class="an">${j.Num ? `<bdi dir="ltr">#${fa(j.Num)}</bdi>` : ''}</span><span class="at"><bdi>${txt(j.Title)}</bdi>${j.State === 'dropped' ? ` <span class="tagm">${stateName('dropped')}</span>` : ''}</span><span class="aw">${esc(names(p ? '' : I.proj[j.ProjectID]?.Name, j.RoleID ? who(j, j.RoleID) : j.PeerID ? j.Owner : T('بدون نقش', 'No role')))}</span><span class="ad">${dayIn(j.DoneAt)}</span></button>`;
  let at = 0;
  const lists = groups.map(g => { const part = js.slice(at, at + g.n); at += g.n; return part.length ? `<div class="sect" data-key="m ${g.id}">${g.name} · ${count(g.n, 'کار', g.n === 1 ? 'task' : 'tasks')}</div>${part.map(row).join('')}` : ''; }).join('');
  const none = a.got && !all ? `<p class="quiet" role="status">${a.q.trim() || a.kind || S.jobProj.length || S.jobRole.length || S.jobWho.length ? T('چیزی پیدا نشد', 'Nothing found') : T('هنوز کاری در بایگانی نیست', 'No task is in the archive yet')}</p>` : '';
  const more = all - js.length;
  return `<div class="bwrap"><div class="arch" tabindex="-1">${lists}${none}${more > 0 ? btn(T(`${fa(Math.min(PAGE, more))} کار دیگر`, `${Math.min(PAGE, more)} more`), 'archmore', 'quiet more') : ''}</div>${shown ? drawer(shown) : ''}</div>`;
}

// logoStrip offers to ask the agents for the logos that are missing, a few at a time.
const LOGOS = 10; // Go takes no more at once
const logoless = () => D.Settings.logos_shut === '1' ? [] : lately(D.roles.filter(r => r.Logoless && !isAside(r.ProjectID)), j => j.RoleID);
function logoStrip(){
  const n = logoless().length, all = n <= LOGOS;
  return !n ? '' : `<div class="box bask logos" data-key="logos"><span><b>${n === 1 ? T('یک نقش هنوز لوگو ندارد', 'One role has no logo yet') : T(`${fa(n)} نقش هنوز لوگو ندارند`, `${n} roles have no logo yet`)}</b>
    <span class="hint">${all ? T('برای هر کدام یک کار در «آماده» می‌آید و هر وقت خواستی شروعش می‌کنی.', 'Each gets a task in “Ready”, and you start it when you like.') : T(`هر بار برای ${fa(LOGOS)} نقش یک کار در «آماده» می‌آید و هر وقت خواستی شروعش می‌کنی.`, `Each time ${LOGOS} of them get a task in “Ready”, and you start it when you like.`)}</span></span>
    ${btn(all ? T('از ایجنت‌ها بخواه', 'Ask the agents') : T(`از ${fa(LOGOS)} تای اول بخواه`, `Ask the first ${LOGOS}`), 'logoask')}<button class="ico" data-a="setting|logos_shut|1" data-tip="${T('دیگر نشان نده', 'Do not show again')}" aria-label="${T('دیگر نشان نده', 'Do not show again')}">×</button></div>`;
}

export function vTasks(){
  const of = j => j.ProjectID, [bar, jobs, , bin] = barOf({key:'jobProj', name:T('پروژه', 'Projects'), one:['پروژه', 'project', 'projects'], all:lately(D.projects, of)}, of, T('نام پروژه یا آدم', 'Name of a project or person'), '');
  if(S.arch) return `<section class="boardp"><div class="head">${archBack()}<h1>${T('بایگانی کارها', 'Archive of tasks')}</h1></div>${bar}${archive('')}</section>`;
  return `<section class="boardp"><div class="head"><h1>${t('taskBoard')}</h1></div>${bar}${wakeStrip()}${logoStrip()}${board(jobs, bin)}</section>`;
}
// projTasks is the board of one project.
export function projTasks(p){
  const of = j => j.RoleID, [bar, jobs, , bin] = barOf({key:'jobRole', name:T('نقش', 'Roles'), one:['نقش', 'role', 'roles'], all:lately(projRoles(p.ID), of)}, of, T('نام نقش یا آدم', 'Name of a role or person'), p.ID);
  if(S.arch) return `<div class="boardp" data-key="arch ${p.ID}"><div class="head">${archBack()}<h2>${T('بایگانی کارها', 'Archive of tasks')}</h2></div>${bar}${archive(p.ID)}</div>`;
  return `<div class="boardp" data-key="jobs ${p.ID}">${bar}${wakeStrip(p.ID)}${board(jobs, bin)}</div>`;
}

/* ---------- the drawer ---------- */
const part = (title, body) => `<div class="sect">${title}</div>${body}`;
export const checks = l => `<ul class="checks">${l.map(c => `<li class="${c.Done ? 'ok' : ''}"><i role="img" aria-label="${c.Done ? T('انجام شده', 'Done') : T('مانده', 'Open')}">${c.Done ? '✓' : ''}</i><span dir="auto">${txt(c.Text)}</span></li>`).join('')}</ul>`;

// waits lists everything a task waited or waits for, and who holds up the ones that are open.
function waits(j){
  const line = (icon, cls, body) => `<li class="${cls}">${icon}<span>${body}</span></li>`;
  let end = null;
  const list = j.Waits.map(w => {
    const x = cardOf(w), title = w.Job ? (x ? `${num(x)} · ${txt(x.Title)}` : esc(w.Name) || T('یک کار دیگر', 'Another task')) : T('جواب ', 'The reply of ') + whose(w);
    if(w.Over === 'ok') return line(TICK, 'ok', `${title} · ${w.Job ? T('انجام شد', 'done') : T('آمد', 'it is there')}`);
    if(w.Over) return line(CROSS, 'lost', `${title} · ${T('دیگر نمی‌آید', 'it will not come')}`);
    const k = x && knot(x), you = k && !k.PeerID && (k.State === 'waiting' && k.ForUser || k.State === 'inbox');
    if(k && (!end || you)) end = k;
    if(w.Message && k === x && !you) return line(TALK, '', `${title} · ${I.msg[w.Message]?.Kind === 'task' ? T('کار فرستاده شده، هنوز نتیجه نیامده', 'the task is sent, no result yet') : T('سؤال فرستاده شده، هنوز جواب نیامده', 'the question is sent, no answer yet')}`);
    return line(w.Message ? TALK : CLOCK, '', title + ' · ' + (k !== x ? T(`خودش منتظر ${num(k)} است؛ گره اصلی: `, `waits for ${num(k)} itself; what holds up all: `) + (you ? T('جواب تو', 'your answer') : txt(k.Title)) : you ? T('منتظر جواب تو', 'waits for your answer') : stateName(x.State)));
  });
  const on = open(j).length && !j.ForUser && !asking(j);
  return `<ul class="jwaits">${list.join('')}</ul>${on ? `<div class="row2" style="margin-top:10px">${end ? btn(T('باز کردن ', 'Open ') + num(end), 'gojob|' + end.ID) : ''}${j.PeerID ? '' : btn(T('دیگر منتظر نمان', 'Stop waiting'), started(j) && j.RoleID ? 'jobgo|' + j.ID : `jobmove|${j.ID}|ready`, 'quiet')}</div>` : ''}`;
}
const started = j => j.StartedAt && !j.StartedAt.startsWith('0001-');
const REASON = {__proto__:null, held:['خودت نگهش داشته‌ای', 'You put it on hold'], rounds:['سه بار از بررسی برگشته. تصمیم با توست', 'It came back from the check three times. You decide'],
  lost:['چیزی که منتظرش بود دیگر نمی‌آید. تصمیم با توست', 'What it waited for will not come. You decide']};
const THEIRS = {__proto__:null, held:['نگه داشته شده', 'On hold'], rounds:['سه بار از بررسی برگشته', 'It came back from the check three times'], lost:['چیزی که منتظرش بود دیگر نمی‌آید', 'What it waited for will not come']};
const reason = j => j.PeerID && THEIRS[j.Reason] ? T(...THEIRS[j.Reason]) : REASON[j.Reason] ? T(...REASON[j.Reason]) : txt(j.Reason);

// Moves that need a word first: what the button says, what is asked, and whether it may stay empty.
const WORD = {
  no:[['رد', 'Reject'], ['دلیل رد، اگر لازم بود', 'Reason, if you want to give one'], true],
  drop:[['لغو کار', 'Cancel the task'], ['دلیل لغو، اگر لازم بود', 'Reason, if you want to give one'], true],
  back:[['برگردان', 'Send back'], ['چه چیزی درست نیست؟', 'What is not right?']],
  again:[['دوباره باز کن', 'Open again'], ['چرا دوباره باز می‌شود؟', 'Why is it open again?']],
};
// question is what the session on a task asks, with everything that is needed to answer.
export function question(j, a){
  const terminal = j.Loose ? (isPlan(a) ? T('همین طرح در پنجرهٔ سشن هم باز است.', 'The same plan is open in the window of the session.') : a.Tool ? T('در پنجرهٔ سشن هم همین را می‌پرسد.', 'The window of the session asks the same.') : T('همین سؤال در پنجرهٔ سشن هم باز است.', 'The same question is open in the window of the session.')) + T(' هر جا جواب بدهی، از اینجا می‌رود.', ' Wherever you answer, it leaves the board.') : T('در ترمینال هم می‌توانی جواب بدهی؛ هر کدام زودتر باشد.', 'You can answer in the terminal as well, whichever comes first.');
  // A phone has the answers at the foot of the page, a plan can be long.
  if(isPlan(a)) return planText(a) + (S.phone ? '' : planWays(j, a)) + `<span class="hint">${terminal}</span>`;
  if(!a.Questions?.length) return `<p>${a.Tool === 'Bash' ? T('می‌خواهد این دستور را اجرا کند:', 'It wants to run this command:') : T('می‌خواهد از این ابزار استفاده کند: ', 'It wants to use this tool: ') + `<bdi>${esc(a.Tool)}</bdi>`}</p>
    <pre class="jcode" dir="ltr" tabindex="0" aria-label="${T('همهٔ آنچه اجرا می‌شود', 'All that will run')}">${esc(bare(a.Text))}</pre>
    <span class="hint">${T('پوشه: ', 'Folder: ')}<bdi>${esc(I.proj[j.ProjectID]?.Name)}</bdi> / <bdi>${esc(roleName(j.RoleID))}</bdi>${a.Folder ? `<span class="path">${esc(a.Folder)}</span>` : ''}</span>
    <div class="row2" style="margin-top:10px">${btn(T('همین یک بار اجازه بده', 'Allow it this once'), `joballow|${j.ID}|1`, 'pri')}${btn(T('رد کن', 'Say no'), `joballow|${j.ID}|`)}</div><span class="hint">${terminal}</span>`;
  const at = picks(a), {own} = S.jobPick, one = a.Questions.length === 1;
  // Where there is something to choose from, the field for another answer comes only when it is asked for.
  const other = i => a.Questions[i].Options?.length ? `<button class="wordbtn" data-a="jobown|${i}" aria-expanded="${!!own[i]}">${own[i] ? T('بستن', 'Close') : T('جواب دیگری دارم', 'I have another answer')}</button>` : '';
  return a.Questions.map((q, i) => `<div data-key="q${i}" role="group" aria-label="${esc(q.Text)}"><p>${txt(q.Text)}</p>${q.Pictures?.length ? attached(q.Pictures, absent(j)) : ''}
      ${(q.Options || []).map((o, k) => {
        const b = `<button class="jopt" aria-pressed="${at[i].includes(k)}" data-a="jobpick|${i}|${k}"><b>${txt(o.Label)}</b>${o.Note ? ` · ${txt(o.Note)}` : ''}${commandOf(j, o) ? `<code class="cmdtext" dir="ltr">${esc(bare(o.Command))}</code>` : ''}</button>`;
        return o.Picture ? `<div class="joptp">${b}${attached([o.Picture], absent(j))}</div>` : b;
      }).join('')}
      ${q.Options?.length && !own[i] ? '' : `<label class="flab" for="jans-${a.ID}-${i}">${q.Options?.length ? T('جواب خودت', 'Your own answer') : T('جواب تو', 'Your answer')}</label>${inp(`jans-${a.ID}-${i}`, '', {w:'none', label:T('جواب خودت', 'Your own answer'), ph:T('بنویس یا بگو', 'Write or say it'), enter:'jobanswer'})}`}${one || !q.Options?.length ? '' : `<div class="row2" style="margin-top:8px">${other(i)}</div>`}</div>`).join('')
    + `<div class="row2" style="margin-top:10px">${btn(launches(j, a) ? T('اجرا کن…', 'Run it…') : T('جواب بده', 'Answer'), 'jobanswer', 'pri')}${one ? other(0) : ''}</div><span class="hint">${a.Questions.some(q => q.Options?.some(o => commandOf(j, o))) ? T('گزینه‌ای که دستور دارد، در یک سشن تازه روی مک اجرا می‌شود و این کار هم به همان سشن می‌رود.', 'An answer with a command runs in a new session on the Mac, and this task goes to that session.') : a.Hook ? terminal : working(j) ? T('سشن باز است و همان‌جا ادامه می‌دهد.', 'The session is open and goes on right there.') : T('سشنش بسته است. جواب روی کارت می‌ماند و سشن بعدی آن را می‌خواند.', 'Its session is closed. The answer stays on the card for the next one.')}</span>`;
}
// launches is the command of the answer that is pressed.
const launches = (j, a) => a.Questions.length === 1 && !S.jobPick.own[0] && picks(a)[0].length === 1 ? commandOf(j, a.Questions[0].Options[picks(a)[0][0]]) : '';
// picks is what the user has pressed so far, one list for each question.
function picks(a){
  if(S.jobPick?.id !== a.ID) S.jobPick = {id:a.ID, at:a.Questions.map(() => []), own:[]};
  return S.jobPick.at;
}

// acts is what the user is most likely to do now, rest the other moves.
export function acts(j){
  const word = WORD[S.jobWord];
  if(word) return `<div class="jword">${inp('jword-' + j.ID, '', {w:'none', label:T(...word[1]), ph:T(...word[1]), enter:'jobword'})}<div class="row2" style="margin-top:8px">${btn(T(...word[0]), 'jobword', S.jobWord === 'no' || S.jobWord === 'drop' ? 'del' : 'pri')}${btn(t('cancel'), 'jobask|', 'quiet')}</div></div>`;
  const ask = k => btn(T(...WORD[k][0]), 'jobask|' + k, 'quiet');
  if(asking(j)) return '';
  if(j.Ended) return seen(j, 'pri');
  if(j.PeerID && j.State === 'done') return j.Direct && theirs(j.ProjectID).some(r => r.RoleID === j.RoleID) ? onward(j) : '';
  if(j.PeerID) return j.State === 'review' && j.Direct && !j.AskedBy && !(j.Wishes || []).some(w => w.Kind === 'review' && w.Status !== 'refused') ? btn(T('درست است', 'It is good'), 'jobok|' + j.ID, 'pri') + ask('back') : '';
  const go = l => starts(j) ? btn(l, 'jobgo|' + j.ID, 'pri') : '';
  switch(j.State){
    case 'inbox': return I.msg[j.MessageID] ? btn(T('الان انجام بده', 'Do it now'), 'ok|' + j.MessageID, 'pri') + btn(T('برای بعد', 'For later'), 'later|' + j.MessageID) + ask('no') : j.MessageID ? '' : go(T('الان انجام بده', 'Do it now')) + btn(T('برای بعد', 'For later'), `jobmove|${j.ID}|ready`) + ask('no');
    // A role that works without stopping would take it again at once. "Hold" is for that.
    case 'ready': return !j.Asked ? go(T('شروع', 'Start')) : agentBtn(I.role[j.RoleID], 'pri')
      + (I.role[j.RoleID]?.Nonstop ? '' : btn(T('فعلاً شروع نکن', 'Do not start yet'), `jobmove|${j.ID}|ready`));
    case 'doing': return left(j) ? go(T('از همان‌جا ادامه بده', 'Go on from there')) + btn(T('برگردان به آماده', 'Back to Ready'), `jobmove|${j.ID}|ready`) : '';
    case 'waiting': if(open(j).length && !j.ForUser) return '';
      return go(started(j) ? T('ادامه بده', 'Go on') : T('شروع', 'Start')) + btn(T('برگردان به آماده', 'Back to Ready'), `jobmove|${j.ID}|ready`, 'quiet');
    case 'review': if(j.AskedBy) return canCheck(j) ? '' : btn(T('انجام شده', 'It is done'), `jobmove|${j.ID}|done`, 'pri');
      return btn(T('درست است', 'It is good'), 'jobok|' + j.ID, 'pri') + ask('back');
  }
  // The next step is a task of its own. To open this one again is for work that was not finished after all.
  return (j.State === 'done' ? onward(j) : '') + ask('again');
}
const onward = j => S.phone ? '' : btn(T('کار دنباله‌دار', 'Follow-up task'), `newtask|${j.ProjectID}|${j.RoleID}||${j.ID}`);
export function rest(j){
  if(j.PeerID) return j.Num && j.Direct && !j.AskedBy && !['done', 'dropped'].includes(j.State) && !(j.Wishes || []).some(w => w.Kind === 'drop' && w.Status !== 'refused') ? btn(T('لغو', 'Cancel it'), 'jobask|drop', 'quiet') : '';
  if(j.State === 'inbox' || j.State === 'done' || j.State === 'dropped') return '';
  // Work that a colleague asked for ends with a result, never by hand.
  return (j.State === 'ready' || j.State === 'doing' ? btn(T('نگه دار', 'Hold'), `jobmove|${j.ID}|waiting`, 'quiet') : '')
    + (j.State !== 'review' && (j.Manual || !j.FromRole || I.role[j.FromRole]) ? btn(T('انجام شده', 'It is done'), `jobmove|${j.ID}|done`, 'quiet') : '') + btn(T('لغو', 'Cancel it'), 'jobask|drop', 'quiet');
}
// due is a task that the user started and no agent has taken yet.
const due = j => !j.PeerID && j.State === 'ready' && j.Asked;
function asks(j){
  if(j.Ended) return ending(j);
  if(j.PeerID) return '';
  if(due(j)) return (resumes(j) || (j.Log || []).at(-1)?.Kind === 'back' ? '' : T('شروع را زده‌ای. ', 'You pressed start. ')) + news(j);
  if(j.State === 'inbox' && !j.MessageID) return T(`${iso(esc(asker(j)))} این کار را برای نقش تو فرستاده. تا قبول نکنی، ایجنت آن را نمی‌بیند.`, `${iso(esc(asker(j)))} sent this for your role. Your agent does not see it before you accept.`);
  if(j.State === 'inbox') return T(`${iso(esc(asker(j)))} این کار را از نقش تو خواسته`, `${iso(esc(asker(j)))} asks your role for this`);
  if(left(j)){
    const at = (j.Log || []).findLast(e => e.Kind === 'left')?.At, all = j.Steps || [], n = all.filter(s => s.Done).length;
    return (at ? T(`سشنش ${span(new Date() - new Date(at))} پیش بسته شد.`, `Its session was closed ${span(new Date() - new Date(at))} ago.`) : T('سشنش بسته شده و کار نیمه‌تمام است.', 'Its session was closed and the work is not finished.'))
      + (all.length ? ' ' + T(`${fa(n)} قدم از ${fa(all.length)} قدم انجام شده.`, `${n} of ${all.length} steps are done.`) : '');
  }
  if(j.State === 'review' && j.ForUser) return T('ایجنت می‌گوید تمام شده. نگاهش کن: اگر درست است به «انجام شد» می‌رود، وگرنه با دلیل تو به همان ایجنت برمی‌گردد.', 'The agent says it is finished. Take a look: good work goes to “Done”, the rest goes back to the same agent with your reason.');
  return j.State === 'waiting' && j.ForUser ? reason(j) : '';
}
// resumes is a task that goes on by itself, in the session that worked on it.
const resumes = j => working(j) && (j.Log || []).findLast(e => e.Kind === 'free' || e.Kind === 'ask')?.Kind === 'free';
export function news(j){
  if(j.PeerID) return about(j, working(j));
  if(j.State === 'review' && j.AskedBy) return canCheck(j) ? T(`منتظر بررسی ${iso(esc(asker(j)))} است.`, `Waits for the check of ${iso(esc(asker(j)))}.`) : T('کسی که این کار را خواسته دیگر این تخته را نمی‌بیند، پس تو ببندش.', 'Whoever asked for this does not see the board any more, so you close it.');
  if(j.State === 'waiting' && !j.ForUser && j.Reason) return reason(j);
  if(j.State === 'ready' && !j.RoleID) return T('تا نقش نگیرد شروع نمی‌شود. از «ویرایش» انتخابش کن.', 'It does not start without a role. Choose one under “Edit”.');
  if(!j.Asked) return j.State === 'ready' ? seenBy(j) : '';
  if(resumes(j)) return T('همان سشن که رویش کار می‌کرد، همین که آزاد شود ادامه می‌دهد.', 'The session that worked on it goes on as soon as it is free.');
  const all = sessions(j.RoleID), r = I.role[j.RoleID];
  return !['', 'open'].includes(agentAt(r)) ? agentHint(r) : !all.length ? T('منتظر باز شدن سشن این نقش است.', 'Waits for a session of this role to open.') : all.every(s => s.Busy) ? T('منتظر آزاد شدن ایجنت است. اولین سشن آزاد برش می‌دارد.', 'It waits until the agent is free. The first free session takes it.') : T('ایجنت همین الان برش می‌دارد.', 'The agent takes it now.');
}

const SAID = {__proto__:null, made:['ساخت', 'made it'], edit:['متن را عوض کرد', 'changed the text'], ask:['گفت شروع شود', 'said to start'], note:['یادداشت گذاشت', 'left a note'], report:['گزارش داد', 'reported'],
  result:['نتیجه داد', 'gave the result'], back:['برگرداند', 'sent it back'], ok:['تأیید کرد', 'approved it'], cancel:['لغو کرد', 'cancelled it'], question:['پرسید', 'asked'], run:['این دستور را اجرا کرد', 'ran this command'], plan:['طرحش را نشان داد', 'showed its plan'], command:['اجازه خواست', 'asked for permission'], answer:['جواب داد', 'answered'], allow:['اجازه داد', 'allowed it'],
  deny:['اجازه نداد', 'said no'], free:['گره را باز کرد', 'saw that nothing holds it up'], lost:['خبر داد که این نمی‌آید', 'said that this will not come'], left:['دید که سشن بسته شد', 'saw its session close']};
const step = e => e.Kind === 'move' ? T('برد به «' + stateName(e.State) + '»', 'moved it to “' + stateName(e.State) + '”') : T(...(SAID[e.Kind] || [esc(e.Kind), esc(e.Kind)]));
// What Kandoo writes when another task ended is a number and a state.
const words = e => { const m = e.Who === 'kandoo' && /^#(\d+): (\w+)$/.exec(e.Text); return m ? T(`کار ${fa(m[1])}: ${stateName(m[2])}`, `Task ${m[1]}: ${stateName(m[2])}`) : e.Text; };
// absent says why a file of a card is not on this Mac.
const absent = j => I.proj[j.ProjectID]?.DeviceID || I.role[j.RoleID]?.DeviceID ? T('روی دستگاه دیگر', 'on another device') : ['done', 'dropped'].includes(j.State) ? T('روی این مک نیست', 'not on this Mac') : T('در راه', 'on its way');
const over = j => ['done', 'dropped'].includes(j.State);
// linked leads to another task. A phone has only those of the board.
const linked = r => { const l = `<bdi dir="ltr">#${fa(r.Num)}</bdi> · <bdi>${txt(r.Title)}</bdi>`; return `<p class="quiet">${S.phone && !I.job[r.ID] ? l : `<button class="wordbtn" data-a="gojob|${r.ID}">${l}</button>`}</p>`; };
// inside is everything about a task under its title. A phone shows it as a page.
export function inside(j){
  if(j.Loose) return `<div class="dmeta"><span class="tagm">${isPlan(j.Ask) ? T('طرح سشن', 'Plan of a session') : j.Ask.Tool ? T('اجازه برای سشن', 'Permission for a session') : T('سؤال سشن', 'Question of a session')}</span><span><bdi>${esc(I.proj[j.ProjectID]?.Name)}</bdi> · ${time(j)}</span></div>
    <p class="hint">${T(`از سشن باز ${iso(esc(roleName(j.RoleID)))} · روی هیچ کاری نیست`, `From an open session of ${iso(esc(roleName(j.RoleID)))} · it is on no task`)}</p>
    ${asking(j) ? `<div class="jask" data-key="${j.ID}">${question(j, j.Ask)}</div>` : ''}`;
  const log = j.Log || [], talk = log.filter(e => e.Text && e.Kind !== 'edit'), q = asks(j), row = acts(j), n = due(j) ? '' : news(j), a = asking(j), wait = j.State === 'waiting' && j.Waits?.length ? waits(j) : '', far = j.PeerID ? !j.Direct || !!j.AskedBy || !j.Num || j.State === 'review' : I.proj[j.ProjectID]?.DeviceID, bar = steps(j);
  const noted = j.PeerID ? T('یادداشت برای ' + iso(j.Owner) + ' و ایجنتش', 'A note for ' + iso(j.Owner) + ' and their agent') : T('یادداشت برای ایجنت', 'A note for the agent');
  return `<div class="dmeta"><span class="tagm">${stateName(j.State)}</span>${j.Urgent && !['done', 'dropped'].includes(j.State) ? `<span class="flag">${t('urgent')}</span>` : ''}<span>${j.PeerID ? num(j) : fa(j.Num)} · <bdi>${esc(I.proj[j.ProjectID]?.Name)}</bdi> · ${over(j) ? ended(j) : time(j)}</span></div>
    <p class="hint">${T('انجام‌دهنده: ', 'Does it: ')}<bdi>${esc(j.RoleID ? who(j, j.RoleID) : T('معلوم نشده', 'not chosen'))}</bdi> · ${T('درخواست‌دهنده: ', 'Asked by: ')}<bdi>${esc(asker(j))}</bdi></p>${over(j) && took(j) ? `<p class="hint">${took(j)}</p>` : ''}
    ${a ? `<div class="jask" data-key="${a.ID}">${question(j, a)}</div>` : q ? `<div class="jask" role="status"><p>${q}</p>${row ? `<div class="row2">${row}</div>` : ''}</div>` : row ? `<div class="row2" style="margin-top:12px">${row}</div>` : ''}
    ${wishBox(j, who)}${onWay(j)}
    ${j.State === 'doing' && bar.bar ? `<div style="margin-top:12px">${bar.bar}<span class="hint">${bar.line}</span></div>` : ''}
    ${wait ? part(T('تا همهٔ این‌ها باز نشود شروع نمی‌شود:', 'It does not start before all of this is over:'), wait) : ''}
    ${n ? `<p class="hint" role="status" style="margin-top:8px">${n}</p>` : ''}
    ${j.Follows ? part(T('دنبالهٔ این کار است', 'It goes on from'), linked(j.Follows)) : ''}${j.Next?.length ? part(T('کار دنباله‌دار', 'Follow-up task'), j.Next.map(linked).join('')) : ''}
    ${j.Body ? part(T('شرح', 'Description'), `<p class="quiet jtext" dir="auto">${txt(j.Body)}</p>`) : ''}
    ${j.Checks?.length ? part(T('شرط تمام شدن', 'Done when'), checks(j.Checks)) : ''}${j.Steps?.length ? part(T('مرحله‌ها', 'Steps'), checks(j.Steps)) : ''}
    ${j.Files?.length ? part(t('attachments'), attached(j.Files, absent(j))) : ''}
    ${talk.length ? part(T('گفتگوی کار', 'Talk'), talk.map(e => `<div class="jsay" data-key="${esc(e.ID)}"><span class="mt"><bdi>${esc(who(j, e.Who))}</bdi> · ${step(e)} · ${when(e.At)}</span><p class="quiet jtext" dir="auto">${txt(words(e))}</p></div>`).join('')) : ''}
    ${j.State === 'dropped' || j.PeerID && (!j.Direct || !j.Num) ? '' : `<div class="row2 jnote">${inp('jnote-' + j.ID, '', {w:'none', label:noted, ph:noted, enter:'jobnote'})}${btn(t('send'), 'jobnote', 'quiet')}</div>`}
    <div class="row2 jrest">${['done', 'dropped'].includes(j.State) || far || S.phone ? '' : btn(T('ویرایش', 'Edit'), 'open|task|' + j.ID, 'quiet')}${rest(j)}${btn(T('تاریخچه', 'History'), 'jobpast', 'quiet', `aria-expanded="${!!S.jobPast}"`)}</div>
    ${S.jobPast ? `<div class="hint" data-key="past">${log.map(e => `<p><bdi>${esc(who(j, e.Who))}</bdi> ${step(e)} · ${when(e.At)}</p>`).join('')}</div>` : ''}`;
}
const drawer = j => `<aside class="drawer" id="drawer" aria-label="${esc(j.Title)}">${grip('drawer')}
    <div class="din" data-key="in ${j.ID}"><div class="dh">${mixed() ? picture(j) : ''}<h2 dir="auto">${txt(j.Title)}</h2>${btn('✕', 'job|', 'quiet', `id="job-x" aria-label="${T('بستن', 'Close')}"`)}</div>
    ${inside(j)}</div></aside>`;

/* ---------- a new task, or another text for one ---------- */
// doer is who gets the task: '' is nobody yet, and undefined is not chosen. The only role of a project needs no choice.
export const doer = (m, p) => {
  if(!p || m.role === '') return m.role;
  const all = [...projRoles(p.ID).filter(r => !r.DeviceID).map(r => r.ID), ...theirs(p.ID).map(r => r.RoleID)];
  return all.includes(m.role) ? m.role : m.id || all.length > 1 ? undefined : all[0] || '';
};
const projOf = m => D.Projects.find(p => p.ID === m.proj && !p.DeviceID);
// theirs are the roles of colleagues who take tasks from this board.
export const theirs = p => remotesOf(p).filter(r => r.shares.some(s => s.TheirBoard === 'on'));
// before is the finished task that the form goes on from. Another project, or a role of somebody else, does not have it.
const before = (m, p, role) => { const j = !m.id && I.job[m.follows]; return j && j.ProjectID === p?.ID && (j.PeerID || '') === (I.remote[role]?.peer || '') ? j : null; };
export function taskForm(m, box, cancel){
  const j = I.job[m.id];
  if(m.id && !j) return '';
  const own = D.Projects.filter(p => !p.DeviceID), p = projOf(m);
  if(!own.length) return box(t('newTask'), `<p class="quiet" style="margin-top:8px">${T('اول یک پروژه بساز. هر کار در تختهٔ یک پروژه است.', 'Make a project first. Every task is on the board of a project.')}</p><div class="row2" style="margin-top:16px">${btn(t('newProject'), 'open|newproj', 'pri')}${cancel()}</div>`, {w:480});
  const rs = p ? projRoles(p.ID).filter(r => !r.DeviceID) : [], role = doer(m, p);
  const far = !j && I.remote[role], to = far && iso(esc(I.peer[far.peer]?.Name || '?'));
  const free = !j || !j.PeerID && !j.MessageID && ['ready', 'waiting'].includes(j.State), row = !far && (!j || !j.PeerID && ['ready', 'waiting'].includes(j.State));
  const earlier = before(m, p, role), first = D.Jobs.filter(x => x.ProjectID === p?.ID && x.ID !== m.id && x.Num && !['done', 'dropped'].includes(x.State));
  const pick = (all, attr) => `<div class="chips" role="group" ${attr}>${all.map(([id, l]) => `<button class="chip ${role === id ? 'on' : ''}" aria-pressed="${role === id}" data-a="m|role|${id}">${l}</button>`).join('')}</div>`;
  // whom lists the own roles, and those of each colleague under their name.
  const whom = others => {
    const own = [...rs.map(r => [r.ID, `<bdi>${esc(r.Name)}</bdi>`]), ['', T('بعداً معلوم می‌کنم', 'I decide later')]];
    if(!others.length) return pick(own, 'aria-labelledby="t-who"');
    return [[T('نقش‌های تو', 'Your roles'), own], ...[...new Set(others.map(r => r.peer))].map(id => [T('نقش‌های ', 'Roles of ') + iso(esc(I.peer[id]?.Name || '?')), others.filter(r => r.peer === id).map(r => [r.RoleID, `<bdi>${esc(r.Role)}</bdi>`])])]
      .map(([l, all]) => `<div class="hint" style="margin:6px 0 4px">${l}</div>${pick(all, `aria-label="${l}"`)}`).join('');
  };
  // Only a role that works nonstop takes it without a press on "Start", see lined.
  const later = I.role[role]?.Nonstop ? T('بگذار در صف', 'Put it in line') : T('بگذار برای بعد', 'Leave it for later');
  const files = m.files.map(x => (m.had || []).find(f => f.ID === x) || fileAt(x)), old = m.files.length && (far ? I.share[far.share]?.OldFiles : j?.PeerID && D.Shares.some(s => s.PeerID === j.PeerID && s.OldFiles)), seers = p && !far && !j?.PeerID && m.files.length ? watchers(p.ID) : [];
  const wrong = (id, on, l) => `<p id="${id}" class="badtxt" role="alert" style="font-size:var(--t2)">${on ? l : ''}</p>`;
  const lbl = (id, l) => `<label class="flab" for="${id}">${l}</label>`;
  return box(j ? T('ویرایش کار', 'Edit the task') : t('newTask'), `<div class="tform" data-file-drop-target="${T('فایل را اینجا رها کن', 'Let go of the file here')}">
    ${earlier ? `<p class="hint" style="margin-top:8px">${T('دنبالهٔ کار ', 'Goes on from task ')}<bdi dir="ltr">#${fa(earlier.Num)}</bdi> · <bdi>${txt(earlier.Title)}</bdi></p>` : ''}
    ${lbl('t-text', T('چه کاری انجام شود؟', 'What is to be done?'))}<textarea id="t-text" class="field" style="max-width:none" dir="auto" aria-label="${T('چه کاری انجام شود؟', 'What is to be done?')}" aria-describedby="t-bad" placeholder="${T('خط اول عنوان کار می‌شود، بقیه شرح آن', 'The first line is the title, the rest describes it')}">${esc(m.text || '')}</textarea>
    ${wrong('t-bad', m.bad === 'text', T('اول بنویس چه کاری انجام شود', 'First write what is to be done'))}
    ${chosen(files)}
    <div class="row2" style="margin-top:8px">${btn(CLIP + ' ' + t('attach'), 'pickfiles', 'quiet')}<span class="hint">${T('عکس یا فایل را بچسبان <bdi dir="ltr">(⌘V)</bdi> یا اینجا رها کن.', 'Paste a picture or a file (⌘V), or let go of it here.')}</span></div>
    ${old ? `<p class="hint" role="status">${T('کندوی این همکار قدیمی است. پیوست‌ها به او نمی‌رسد تا به‌روزش کند.', 'The Kandoo of this colleague is old. The attachments do not reach them before they update.')}</p>` : ''}
    ${seers.length ? `<p class="hint" role="status">${T(`${seers.join(' و ')} هم پیوست‌ها را ${seers.length > 1 ? 'می‌بینند' : 'می‌بیند'}.`, `${seers.join(' and ')} can see the attachments too.`)}</p>` : ''}
    ${j ? '' : `${lbl('t-proj', t('project'))}<select id="t-proj" class="field" data-change="taskProj" aria-describedby="t-noproj">${p ? '' : `<option value="" selected disabled>${T('پروژه را انتخاب کن', 'Choose the project')}</option>`}${own.map(x => `<option value="${x.ID}" ${x === p ? 'selected' : ''}>${esc(x.Name)}</option>`).join('')}</select>${wrong('t-noproj', m.bad === 'proj' && !p, T('بگو کار برای کدام پروژه است', 'Say which project it is for'))}`}
    ${free && p ? `<div class="flab" id="t-who" tabindex="-1">${T('چه کسی انجام دهد؟', 'Who does it?')}</div>${whom(j ? [] : theirs(p.ID))}${wrong('t-nobody', m.bad === 'who' && role === undefined, T('بگو چه کسی انجامش دهد', 'Say who does it'))}` : ''}
    <div class="row2" style="margin-top:14px">${btn(t('urgent'), 'm|urgent|' + (m.urgent ? '' : 1), m.urgent ? 'on' : '', `aria-pressed="${!!m.urgent}"`)}${btn(m.more ? T('کمتر', 'Less') : T('بیشتر', 'More'), 'm|more|' + (m.more ? '' : 1), 'quiet', `aria-expanded="${!!m.more}"`)}</div>
    <div ${m.more ? '' : 'hidden'}>${lbl('t-checks', T('شرط تمام شدن، هر خط یکی', 'Done when, one on each line'))}<textarea id="t-checks" class="field" style="max-width:none;min-height:70px" dir="auto" aria-label="${T('شرط تمام شدن', 'Done when')}">${esc(m.checks || '')}</textarea>
      ${row && first.length ? `${lbl('t-after', T('بعد از کدام کار شروع شود؟', 'Which task comes first?'))}<select id="t-after" class="field" style="max-width:100%" data-change="taskAfter"><option value="">${T('هیچ‌کدام', 'None')}</option>${first.map(x => `<option value="${x.ID}" ${x.ID === m.after ? 'selected' : ''}>${x.PeerID ? num(x) : fa(x.Num)} · ${esc(x.Title)}</option>`).join('')}</select>` : ''}</div>
    ${free && role === '' ? `<p class="hint" style="margin-top:14px">${T('در «آماده» می‌ماند و تا نقش نگیرد شروع نمی‌شود.', 'It stays under “Ready” and does not start without a role.')}</p>` : ''}
    ${far ? `<p class="hint" style="margin-top:14px" role="status">${T(`اول در «ورودی» ${to} می‌نشیند. تا ${to} قبول نکند شروع نمی‌شود.`, `It goes to the inbox of ${to} first, and does not start before they accept.`)}</p>` : ''}
    <div class="row2" style="margin-top:16px">${far ? btn(T(`بفرست برای ${to}`, `Send to ${to}`), 'mktask|', 'pri') : j ? btn(T('ذخیره', 'Save'), 'savetask', 'pri') : role === '' ? btn(t('make'), 'mktask|', 'pri') : m.after ? btn(later, 'mktask|', 'pri') : btn(T('همین الان شروع کن', 'Start right now'), 'mktask|1', 'pri') + btn(later, 'mktask|')}${cancel()}</div></div>`, {w:500});
}

/* ---------- what clicks do ---------- */
export function tasking({call, render, toast, open:dialog, close, show, setRole, run}){
  const val = id => document.getElementById(id)?.value.trim() ?? '';
  const byKey = id => document.querySelector(`[data-key="${CSS.escape(id)}"][data-job]:not([data-gone])`);
  const awake = waking({call, render});
  // wake opens the agent of a role that has no session. A second Terminal window is not opened where Kandoo opens one by itself.
  const wake = id => { const r = I.role[id]; if(['asleep', 'stuck'].includes(agentAt(r)) || agentAt(r) === 'none' && !r.OpenSession) return awake.wake(id); };
  const parts = () => { const [title, ...rest] = val('t-text').split('\n'); return {Title:title.trim(), Body:rest.join('\n').trim()}; };
  const lines = id => val(id).split('\n').map(x => x.trim()).filter(Boolean);
  // lacks points at what the form still needs.
  const lacks = (what, id) => { S.m.bad = what; S.focus = id; render(); return true; };
  const missing = () => !val('t-text') && lacks('text', 't-text');

  // sent says what becomes of a word about a card that a colleague has.
  const sent = j => { if(j?.PeerID) toast(off(j) ? T(`ثبت شد. وقتی مک ${iso(j.Owner)} روشن شود می‌رسد`, `Saved. It arrives once the Mac of ${iso(j.Owner)} is on`) : T(`برای ${iso(j.Owner)} فرستاده شد`, `Sent to ${iso(j.Owner)}`)); };

  // answer sends what the user says. The question of a session without a task is gone with that, and its drawer too.
  const answer = async (j, a) => { const out = await call('job.answer', {ID:j.ID, Ask:asking(j).ID, ...a}); if(!S.phone && out.ok && j.Loose && S.job === j.ID) shut(); return out; };
  function shut(){
    const id = S.job;
    if(!PART?.w.startsWith('job:')) S.job = ''; // a window of its own always shows its task
    S.jobWord = ''; S.jobPast = false;
    render();
    byKey(id)?.focus({preventScroll:true});
  }
  const failed = r => toast(r.code === 'too_big' ? T(`هر فایل حداکثر ${fa(MB)} مگابایت است`, `A file can have up to ${MB} MB`) : r.text, true);
  // attach puts files into the form that is open.
  function attach(paths){
    const all = [...new Set([...S.m.files, ...paths])];
    if(all.length > MOST) toast(T(`هر کار حداکثر ${fa(MOST)} پیوست دارد`, `A task can have up to ${MOST} attachments`), true);
    S.m.files = all.slice(0, MOST);
    render();
  }
  function dropped({Files, Others}){
    if(Files?.length) attach(Files);
    if(Others) toast(T('پوشه را نمی‌شود پیوست کرد. اول آن را فشرده کن', 'A folder cannot be attached. Compress it first'), true);
  }
  // pasted takes the files of the clipboard. Text that brings a picture of itself along stays text.
  function pasted(data){
    const files = [...data?.files || []], m = S.m;
    if(!files.length || data.getData('text/plain').trim()) return false;
    (async () => {
      for(const f of files){
        const r = f.size > MB << 20 ? {code:'too_big'} : await call('file.paste', {Name:f.name || 'image.png', Data:await base64(f)}, true);
        if(!r.ok) failed(r);
        else if(S.m === m) attach([r.value]);
      }
    })();
    return true;
  }
  const DO = {
    ...awake.DO,
    job:async id => {
      if(!id || S.job === id) return shut();
      if(!here(id) && !await fetched(id)) return;
      Object.assign(S, {job:id, jobWord:'', jobPast:false, focus:'job-x'});
      render();
      byKey(id)?.scrollIntoView({block:'nearest', inline:'nearest'});
    },
    gojob:async id => {
      const j = here(id) ? I.job[id] : await fetched(id);
      if(!j) return toast(T('این کار دیگر روی تخته نیست', 'This task is not on the board any more'));
      if(S.modal) close();
      S.jobWho = []; S.arch = null;
      if(S.view === 'tasks' && (!S.jobProj.length || S.jobProj.includes(j.ProjectID)) || S.view === 'project' && isOpen('jobs:' + j.ProjectID)){ S.jobRole = []; if(S.job !== id) DO.job(id); }
      else { show('tasks', {jobProj:[], jobWho:[]}); DO.job(id); } // only for this look: what was chosen is kept
    },
    jobmore:s => { S.jobMore = {...S.jobMore, [s]:(S.jobMore[s] || PAGE) + PAGE}; render(); },
    archive:() => {
      Object.assign(S, {arch:S.arch ? null : {kind:'', q:'', n:PAGE}, job:'', jobWord:'', jobPast:false});
      S.focus = S.arch ? 'archq' : '';
      render();
    },
    archkind:k => { Object.assign(S.arch, {kind:k, n:PAGE}); S.job = ''; render(); },
    archmore:() => { S.arch.n += PAGE; render(); },
    jobprefs:() => show('prefs', {prefTab:'jobs', lit:'job_check'}),
    jobask:k => { S.jobWord = k; if(k) S.focus = 'jword-' + S.job; render(); },
    jobpast:() => { S.jobPast = !S.jobPast; render(); },
    jobgo:async id => { const j = I.job[id]; if((await call('job.ask', {ID:id})).ok) await wake(j.RoleID); },
    logoask:async () => { if((await call('job.logos', {Roles:logoless().slice(0, LOGOS).map(r => r.ID)})).ok) toast(T('کارهای لوگو در «آماده» هستند', 'The tasks for the logos are in “Ready”')); },
    jobraise:id => call('job.raise', {ID:id}),
    nonstop:async (on, sure) => {
      const r = I.role[S.role];
      if(on && !sure && unseen(r)) return dialog('nonstop');
      if(S.modal === 'nonstop') close();
      if((await setRole({Nonstop:!!on})).ok && on && D.Jobs.some(j => j.RoleID === r.ID && j.State === 'ready')) await wake(r.ID);
    },
    jobmove:(id, to) => call('job.move', {ID:id, To:to}),
    stopline:() => line.length ? dialog('stopline', {ids:line}) : toast(T('کاری در صف نیست', 'Nothing is in line')),
    stoplined:async () => { if((await call('job.stop', {IDs:S.m.ids})).ok && S.modal === 'stopline') close(); },
    jobpick:(i, k) => {
      const a = asking(I.job[S.job]), at = picks(a), q = a.Questions[i], had = at[i].includes(+k);
      at[i] = q.Multi ? had ? at[i].filter(x => x !== +k) : [...at[i], +k] : had ? [] : [+k];
      if(!q.Multi && !had) S.jobPick.own[i] = false;
      render();
    },
    jobown:i => {
      const a = asking(I.job[S.job]), at = picks(a), {own} = S.jobPick;
      if(own[i] = !own[i]){ S.focus = `jans-${a.ID}-${i}`; if(!a.Questions[i].Multi) at[i] = []; }
      render();
    },
    // What is written counts more than what is pressed. Where several can be pressed it is one more.
    jobanswer:() => {
      const j = I.job[S.job], a = asking(j), at = picks(a), texts = a.Questions.map((q, i) => {
        const own = val(`jans-${a.ID}-${i}`), on = [...at[i]].sort((x, y) => x - y).map(k => q.Options[k].Label);
        return (own && !q.Multi ? [own] : [...on, own]).filter(Boolean).join(', ');
      });
      const miss = texts.findIndex(x => !x);
      if(miss >= 0){ toast(T('یکی را انتخاب کن یا جواب خودت را بنویس', 'Choose one or write your own answer')); document.getElementById(`jans-${a.ID}-${miss}`)?.focus(); return; }
      const command = launches(j, a);
      return command ? run(j.RoleID, j.ID, command) : answer(j, {Texts:texts});
    },
    joballow:(id, yes) => answer(I.job[id], {OK:!!yes}),
    planok:(id, edits) => answer(I.job[id], {OK:true, Edits:!!edits}),
    replan:ask => { S.replan = ask; if(ask) S.focus = 'replan-' + ask; render(); },
    plansay:id => {
      const j = I.job[id], field = 'replan-' + asking(j).ID, note = val(field);
      if(note) return answer(j, {OK:false, Note:note});
      toast(T('بنویس چه چیزی عوض شود', 'Write what should be different')); document.getElementById(field)?.focus();
    },
    jobok:async id => { const j = I.job[id]; if((await call('job.review', {ID:id, OK:true})).ok) sent(j); },
    wish:(id, yes) => call('wish.answer', {ID:id, OK:!!yes}),
    jobsee:async id => { if((await call('job.see', {ID:id})).ok && S.job === id) shut(); },
    wishforget:id => call('wish.forget', {ID:id}),
    shareboard:async (id, yes) => { if((await call('share.board', {ID:id, On:!!yes})).ok && S.modal === 'boardask') close(); },
    jobword:async () => {
      const j = I.job[S.job], k = S.jobWord, id = 'jword-' + S.job, text = val(id);
      if(!text && !WORD[k][2]) return S.focus = id;
      const r = await (k === 'no' && j.MessageID ? call('message.reject', {ID:j.MessageID, Reason:text}) : k === 'back' ? call('job.review', {ID:j.ID, OK:false, Note:text}) : call('job.move', {ID:j.ID, To:k === 'again' ? 'ready' : 'dropped', Note:text}));
      if(!r.ok) return;
      S.jobWord = ''; render(); sent(j);
      if(k === 'back' && j.ForUser) await wake(j.RoleID);
    },
    jobnote:async () => {
      const x = document.getElementById('jnote-' + S.job), text = x?.value.trim();
      const j = I.job[S.job];
      if(text && (await call('job.note', {ID:j.ID, Text:text})).ok){ x.value = ''; sent(j); }
    },
    later:async id => { if((await call('message.approve', {ID:id, Later:true})).ok && S.modal === 'msg') close(); },
    newtask:(proj, role, text, follows) => dialog('task', {proj:proj || '', role:role || undefined, text:text || '', follows:follows || '', files:[]}),
    mktask:async start => {
      const m = S.m, p = projOf(m), role = doer(m, p);
      if(missing() || !p && lacks('proj', 't-proj') || role === undefined && lacks('who', 't-who')) return;
      const far = I.remote[role];
      const r = await call('job.add', {...parts(), ProjectID:p.ID, RoleID:role, Checks:lines('t-checks'), Urgent:!!m.urgent, After:m.after && !far ? [m.after] : [], Follows:before(m, p, role)?.ID || '', Files:m.files, Start:!!start}, true);
      if(!r.ok) return failed(r);
      close();
      if(far) return I.share[far.share].Online ? toast(T(`فرستاده شد. در «ورودی» ${iso(I.peer[far.peer]?.Name || '?')} منتظر قبول است`, `Sent. It waits in the inbox of ${iso(I.peer[far.peer]?.Name || '?')}`)) : sent({PeerID:far.peer, Owner:I.peer[far.peer]?.Name});
      toast(start ? T('کار به ایجنت ' + roleName(role) + ' سپرده شد', 'The task goes to the agent of ' + roleName(role)) : T('کار روی تخته گذاشته شد', 'The task is on the board'));
      if(start) await wake(role);
    },
    savetask:async () => {
      const m = S.m, j = I.job[m.id];
      if(missing()) return;
      const free = !j.MessageID && ['ready', 'waiting'].includes(j.State);
      const r = await call('job.edit', {ID:j.ID, ...parts(), Checks:lines('t-checks'), Urgent:!!m.urgent, ...(free && m.role !== j.RoleID ? {RoleID:m.role} : {}), ...((m.after || '') !== first(j) ? {After:m.after ? [m.after] : []} : {}), ...(m.files.join() !== m.had.map(f => f.ID).join() ? {Files:m.files} : {})}, true);
      if(!r.ok) return failed(r);
      close(); sent(j);
    },
  };
  const here = id => S.old?.ID === id || D.Jobs.some(j => j.ID === id);
  // fetched gets a task that is not on the board any more.
  async function fetched(id){
    const r = await call('job.one', {ID:id}, true);
    if(!r.ok) return null;
    S.old = r.value;
    return I.job[id] ||= S.old;
  }
  // follow keeps what is not on the board in step with it: the list of the archive, and the one of its tasks that is open.
  let state = null;
  async function follow(){
    const a = S.arch, fresh = state !== D, want = a && JSON.stringify(a.want);
    state = D;
    if(S.old && S.old.ID !== S.job && S.old.ID !== S.m.follows) S.old = null;
    if(fresh && S.old){
      const r = await call('job.one', {ID:S.old.ID}, true);
      if(r.ok && S.old?.ID === r.value.ID && !D.Jobs.some(j => j.ID === r.value.ID)){ I.job[r.value.ID] = S.old = r.value; render(); }
    }
    if(!a || !fresh && a.asked === want) return;
    a.asked = want;
    const r = await call('job.archive', a.want);
    if(S.arch !== a || a.asked !== want || !r.ok) return; // something else is looked for by now
    a.got = {Jobs:r.value.Jobs, in:months(r.value.Ends)};
    render();
  }
  const find = q => { Object.assign(S.arch, {q, n:PAGE}); S.job = ''; render(); };
  // back lets go of the innermost thing that is open.
  function back(){
    if(S.job){ if(S.jobWord){ S.jobWord = ''; render(); } else shut(); return true; }
    if(!S.arch || !document.querySelector('.arch')) return false;
    if(S.arch.q) find(''); else DO.archive();
    return true;
  }
  // first is the task the form shows as the one that comes before. Agents can name more; those stay until this one is changed.
  const first = j => open(j).find(w => w.Job)?.Job || '';
  // edit is what the form starts with for a task that is there: at a colleague's, with the text that is still on its way to them.
  const edit = id => {
    const j = I.job[id], w = (j.Wishes || []).find(w => w.Here && w.Kind === 'edit' && w.Status !== 'refused') || {}, checks = w.Checks ?? (j.Checks || []).map(c => c.Text), had = w.Files ?? j.Files ?? [];
    return {id, proj:j.ProjectID, role:j.RoleID, text:[w.Title ?? j.Title, w.Body ?? j.Body].filter(Boolean).join('\n'), checks:checks.join('\n'), urgent:w.Urgent ?? j.Urgent ? 1 : '', after:first(j), more:checks.length || first(j) ? 1 : '', had, files:had.map(f => f.ID)};
  };

  document.addEventListener('input', e => { if(e.target.id === 't-text' && S.m.bad === 'text'){ S.m.bad = ''; render(); } });

  // flights remembers where each card of the page is. What it returns lets the ones that changed the column travel there.
  function flights(){
    const was = new Map([...document.querySelectorAll('[data-job]:not([data-gone],.modal *)')].map(n => [n.dataset.key, [n.dataset.job, n.getBoundingClientRect()]]));
    return () => was.size && document.querySelectorAll('[data-job]:not([data-gone],.modal *)').forEach(n => {
      const [state, r] = was.get(n.dataset.key) || [];
      if(!state || state === n.dataset.job) return;
      const to = n.getBoundingClientRect();
      n.style.zIndex = 2;
      n.animate({transform:[`translate(${r.left - to.left}px,${r.top - to.top}px)`, 'none']}, {duration:320, easing:'cubic-bezier(.2,.7,.3,1)'}).onfinish = () => n.style.zIndex = '';
    });
  }
  const sorts = sorting({call, render, column:s => inColumn(D.Jobs.filter(movable), s)});
  // typed is what the form holds, for a redraw that would lose it.
  const typed = () => ({text:document.getElementById('t-text').value, checks:document.getElementById('t-checks').value});
  // The keys of the board. They act on the card under the mouse, or on the one the keyboard is at, whichever moved last.
  let last = '';
  const root = document.documentElement, focused = () => document.activeElement?.closest?.('.jcard');
  document.addEventListener('pointermove', () => delete root.dataset.bykeys, {passive:true});
  document.addEventListener('keydown', e => { if(e.key === 'Tab') root.dataset.bykeys = 1; });
  function key(e){
    const cols = document.querySelector('.cols'), inside = e.target.closest?.('.drawer'), hovered = root.dataset.bykeys ? null : document.querySelector('.jcard:hover');
    if(!cols) return false;
    const card = hovered || focused(), by = {ArrowUp:[0, -1], ArrowDown:[0, 1], ArrowLeft:[-1, 0], ArrowRight:[1, 0]}[e.key];
    if(by || e.key === 'Enter'){
      if(inside || !card && S.view !== 'tasks' || !card && e.target !== document.body && !e.target.closest?.('.cols')) return false;
      if(!by){ if(!card || e.target.closest?.('button:not(.jcard),a')) return false; e.preventDefault(); if(!e.repeat) DO.job(card.dataset.key); return true; }
      e.preventDefault();
      const all = [...cols.querySelectorAll('.jcol')].map(c => [...c.querySelectorAll('.jcard')].filter(n => !n.closest('[data-gone]'))).filter(c => c.length), from = card || last && byKey(last);
      const x = all.findIndex(c => c.includes(from)), y = x < 0 ? 0 : all[x].indexOf(from), way = by[0] * (getComputedStyle(cols).direction === 'rtl' ? -1 : 1);
      const col = all[x < 0 ? 0 : Math.max(0, Math.min(all.length - 1, x + way))], to = col?.[x < 0 ? 0 : Math.max(0, Math.min(col.length - 1, y + by[1]))];
      if(!to) return true;
      root.dataset.bykeys = 1; last = to.dataset.key;
      to.focus({preventScroll:true}); to.scrollIntoView({block:'nearest', inline:'nearest'});
      return true;
    }
    // On a Persian keyboard the place of the key counts.
    const k = /^[a-z]$/i.test(e.key) ? e.key.toLowerCase() : {KeyS:'s', KeyP:'p', KeyC:'c'}[e.code], j = I.job[card?.dataset.key || S.job];
    if(!'spc'.includes(k || '?') || e.repeat || e.shiftKey && k !== 'p') return false;
    e.preventDefault();
    if(k === 'c') document.querySelector('[data-key="newtask"]')?.click();
    else if(e.shiftKey) DO.stopline();
    else if(j && k === 's' && starts(j)) DO.jobgo(j.ID);
    else if(j && k === 'p' && stops(j)) DO.jobmove(j.ID, stops(j));
    return true;
  }
  return {DO, key, edit, wake, flights, typed, attach, dropped, pasted, ...sorts, follow, find, back};
}
