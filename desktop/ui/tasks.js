// The board: the tasks of the agents as cards in columns, and the drawer with everything about one of them.
import {D, I, S, T, t, fa, esc, txt, when, names, iso, CLIP, roleName, projRoles, otherEnd, sessions} from './data.js';
import {btn, inp, fileList} from './views.js';

const COLS = ['inbox', 'ready', 'doing', 'waiting', 'review', 'done'];
const STATE = {inbox:['ورودی', 'Inbox'], ready:['آماده', 'Ready'], doing:['در حال انجام', 'In progress'], waiting:['منتظر', 'Waiting'], review:['بررسی', 'Review'],
  done:['انجام شد', 'Done'], dropped:['لغو شد', 'Cancelled']};
const stateName = s => T(...(STATE[s] || [s, s]));

const working = j => D.Sessions.some(s => s.ID === j.Session);
// left is work whose session was closed before the end.
const left = j => j.State === 'doing' && !working(j) && !j.Asked;
const calls = j => j.State === 'inbox' || j.State === 'waiting' && j.ForUser || left(j); // the dot
// mine counts what stands still until the user says something. What is not allowed yet is counted under "Needs you".
export const mine = () => D.Jobs.filter(j => j.State === 'waiting' && j.ForUser).length;
export const jobOf = m => D.Jobs.find(j => j.MessageID && j.MessageID === m.ID);

function who(j, id){
  if(!id) return T('تو', 'You');
  if(id === 'kandoo') return t('brand');
  if(I.role[id]) return roleName(id);
  const c = I.chan[I.msg[j.MessageID]?.ChannelID], o = c && otherEnd(c, j.RoleID), r = I.remote[id];
  return o ? names(o.role, o.who) : r ? names(r.Role, I.peer[r.peer]?.Name) : T('نقش همکار', 'A colleague’s role');
}
// asker is who wants the work: a role, or the person who wrote by hand.
const asker = j => !j.Manual ? who(j, j.FromRole) : !j.FromRole || I.role[j.FromRole] ? T('تو', 'You') : I.peer[I.chan[I.msg[j.MessageID]?.ChannelID]?.PeerID]?.Name || who(j, j.FromRole);

function span(ms){
  const m = Math.max(1, Math.round(ms / 60e3)), n = m < 60 ? [m, 'دقیقه', 'min'] : m < 48 * 60 ? [Math.round(m / 60), 'ساعت', 'h'] : [Math.round(m / 1440), 'روز', 'd'];
  return fa(n[0]) + ' ' + T(n[1], n[2]);
}
const since = j => new Date() - new Date(j.Since);
function time(j){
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

/* ---------- the board ---------- */
const card = j => `<button class="jcard ${S.job === j.ID ? 'on' : ''}" data-key="${j.ID}" data-job="${j.State}" data-a="job|${j.ID}" aria-expanded="${S.job === j.ID}">
    <span class="jt">${txt(j.Title)}</span><span class="jf"><span class="cut">${j.RoleID ? `<bdi>${esc(roleName(j.RoleID))}</bdi>` : T('بدون نقش', 'No role')}</span>${calls(j) ? `<i class="bell" role="img" aria-label="${T('منتظر تو', 'Waits for you')}"></i>` : ''}</span></button>`;
const SORT = {waiting:(a, b) => b.ForUser - a.ForUser, done:(a, b) => a.DoneAt < b.DoneAt ? 1 : -1}; // the others keep the order in which agents take them
function board(jobs){
  const open = jobs.find(j => j.ID === S.job);
  return `<div class="bwrap"><div class="cols" tabindex="-1">${COLS.map(s => {
    const js = jobs.filter(j => j.State === s).sort(SORT[s] || (() => 0));
    return `<section class="jcol" data-key="${s}" aria-label="${stateName(s)}"><h2><span>${stateName(s)}</span>${js.length ? `<span class="n">${fa(js.length)}</span>` : ''}</h2>${js.map(card).join('')}</section>`;
  }).join('')}</div>${open ? drawer(open) : ''}</div>`;
}
const chips = (all, items, cur, key) => items.length > 1 ? `<div class="chips">${[['', all], ...items.map(x => [x.ID, `<bdi>${esc(x.Name)}</bdi>`])].map(([id, l]) => `<button class="chip ${cur === id ? 'on' : ''}" aria-pressed="${cur === id}" data-a="jobfilter|${key}|${id}">${l}</button>`).join('')}</div>` : '';
const newBtn = (p, r) => btn('+ ' + t('newTask'), `newtask|${p}|${r}`, 'pri');

export function vTasks(){
  const at = I.proj[S.jobProj] ? S.jobProj : '';
  return `<section class="boardp"><div class="head"><h1>${t('tasks')}</h1></div>
    <div class="row2 bbar">${chips(T('همهٔ پروژه‌ها', 'All projects'), D.Projects, at, 'jobProj')}<span class="x">${newBtn(at, '')}</span></div>
    ${board(D.Jobs.filter(j => !at || j.ProjectID === at))}</section>`;
}
// projTasks is the board of one project, under its head.
export function projTasks(p, head){
  const rs = projRoles(p.ID), at = rs.some(r => r.ID === S.jobRole) ? S.jobRole : '';
  return `<section class="boardp">${head}
    <div class="row2 bbar">${chips(T('همهٔ نقش‌ها', 'All roles'), rs, at, 'jobRole')}<span class="x">${newBtn(p.ID, at)}</span></div>
    ${board(D.Jobs.filter(j => j.ProjectID === p.ID && (!at || j.RoleID === at)))}</section>`;
}

/* ---------- the drawer ---------- */
const part = (title, body) => `<div class="sect">${title}</div>${body}`;
const checks = l => `<ul class="checks">${l.map(c => `<li class="${c.Done ? 'ok' : ''}"><i role="img" aria-label="${c.Done ? T('انجام شده', 'Done') : T('مانده', 'Open')}">${c.Done ? '✓' : ''}</i><span>${txt(c.Text)}</span></li>`).join('')}</ul>`;
const named = j => `<button class="jl" data-a="gojob|${j.ID}">${fa(j.Num)} · ${txt(j.Title)}</button>`;

// chain follows what a task waits for, down to the one that holds up all of them.
function chain(j){
  const out = [];
  for(let x = I.job[j.AfterID]; x && x.State !== 'done' && x.State !== 'dropped' && out.length < 20; x = I.job[x.AfterID]) out.push(x);
  if(!out.length) return '';
  const end = out.at(-1);
  return out.map((x, i) => `<p>${i ? T('آن هم منتظر ', 'which waits for ') : T('منتظر ', 'Waits for ')}${named(x)}</p>`).join('') + (end.State === 'waiting' && end.ForUser ? `<p>${T('آن هم منتظر تو', 'which waits for you')}</p>` : '');
}
const REASON = {held:['خودت نگهش داشته‌ای', 'You put it on hold'], rounds:['سه بار از بررسی برگشته. تصمیم با توست', 'It came back from the check three times. You decide']};
const reason = j => REASON[j.Reason] ? T(...REASON[j.Reason]) : txt(j.Reason);

// Moves that need a word first: what the button says, what is asked, and whether it may stay empty.
const WORD = {
  no:[['رد', 'Reject'], ['دلیل رد، اگر لازم بود', 'Reason, if you want to give one'], true],
  drop:[['لغو کار', 'Cancel the task'], ['دلیل لغو، اگر لازم بود', 'Reason, if you want to give one'], true],
  back:[['برگردان', 'Send back'], ['چه چیزی درست نیست؟', 'What is not right?']],
  again:[['دوباره باز کن', 'Open again'], ['چرا دوباره باز می‌شود؟', 'Why is it open again?']],
};
// acts is what the user is most likely to do now, rest the other moves.
function acts(j){
  const word = WORD[S.jobWord];
  if(word) return `<div class="jword">${inp('jword-' + j.ID, '', {w:'none', label:T(...word[1]), ph:T(...word[1]), enter:'jobword'})}<div class="row2" style="margin-top:8px">${btn(T(...word[0]), 'jobword', S.jobWord === 'no' || S.jobWord === 'drop' ? 'del' : 'pri')}${btn(t('cancel'), 'jobask|', 'quiet')}</div></div>`;
  const ask = k => btn(T(...WORD[k][0]), 'jobask|' + k, 'quiet');
  const go = l => j.RoleID ? btn(l, 'jobgo|' + j.ID, 'pri') : '';
  switch(j.State){
    case 'inbox': return I.msg[j.MessageID] ? btn(T('الان انجام بده', 'Do it now'), 'ok|' + j.MessageID, 'pri') + btn(T('برای بعد', 'For later'), 'later|' + j.MessageID) + ask('no') : '';
    case 'ready': return j.Asked ? '' : go(T('شروع', 'Start'));
    case 'doing': return left(j) ? go(T('ادامه بده', 'Go on')) : '';
    case 'waiting': return go(j.StartedAt && !j.StartedAt.startsWith('0001-') ? T('ادامه بده', 'Go on') : T('شروع', 'Start')) + btn(T('به صف برگردد', 'Back in line'), `jobmove|${j.ID}|ready`, 'quiet');
    case 'review': return btn(T('درست است', 'It is good'), 'jobok|' + j.ID, 'pri') + ask('back');
  }
  return ask('again');
}
function rest(j){
  if(j.State === 'inbox' || j.State === 'done' || j.State === 'dropped') return '';
  // Work that a colleague asked for ends with a result, never by hand.
  return (j.State === 'ready' || j.State === 'doing' ? btn(T('نگه دار', 'Hold'), `jobmove|${j.ID}|waiting`, 'quiet') : '')
    + (j.State !== 'review' && (j.Manual || !j.FromRole || I.role[j.FromRole]) ? btn(T('انجام شده', 'It is done'), `jobmove|${j.ID}|done`, 'quiet') : '') + btn(T('لغو', 'Cancel it'), 'jobask|drop', 'quiet');
}
function asks(j){
  if(j.State === 'inbox') return T(`${iso(esc(asker(j)))} این کار را از نقش تو خواسته`, `${iso(esc(asker(j)))} asks your role for this`);
  if(left(j)) return T('سشن بسته شده و کار نیمه‌تمام است', 'The session was closed and the work is not finished');
  return j.State === 'waiting' && j.ForUser ? reason(j) : '';
}
function news(j){
  if(j.State === 'waiting' && !j.ForUser && j.Reason) return reason(j);
  if(j.State === 'ready' && !j.RoleID) return T('تا نقش نگیرد شروع نمی‌شود. از «ویرایش» انتخابش کن.', 'It does not start without a role. Choose one under “Edit”.');
  if(!j.Asked) return '';
  const all = sessions(j.RoleID);
  return !all.length ? T('منتظر باز شدن سشن این نقش است.', 'Waits for a session of this role to open.') : all.every(s => s.Busy) ? T('همهٔ سشن‌های این نقش مشغول‌اند. اولین سشن آزاد برش می‌دارد.', 'All sessions of this role are busy. The first free one takes it.') : '';
}

const SAID = {made:['ساخت', 'made it'], edit:['متن را عوض کرد', 'changed the text'], ask:['گفت شروع شود', 'said to start'], note:['یادداشت گذاشت', 'left a note'], report:['گزارش داد', 'reported'],
  result:['نتیجه داد', 'gave the result'], back:['برگرداند', 'sent it back'], ok:['تأیید کرد', 'approved it'], cancel:['لغو کرد', 'cancelled it']};
const step = e => e.Kind === 'move' ? T('برد به «' + stateName(e.State) + '»', 'moved it to “' + stateName(e.State) + '”') : T(...(SAID[e.Kind] || [e.Kind, e.Kind]));
// What Kandoo writes when another task ended is a number and a state.
const words = e => { const m = e.Who === 'kandoo' && /^#(\d+): (\w+)$/.exec(e.Text); return m ? T(`کار ${fa(m[1])}: ${stateName(m[2])}`, `Task ${m[1]}: ${stateName(m[2])}`) : e.Text; };
function drawer(j){
  const log = j.Log || [], talk = log.filter(e => e.Text && e.Kind !== 'edit'), q = asks(j), row = acts(j), n = news(j), wait = j.State === 'waiting' ? chain(j) : '', far = I.proj[j.ProjectID]?.DeviceID;
  return `<aside class="drawer" id="drawer" aria-label="${esc(j.Title)}" style="width:${width()}px"><div class="grip" role="separator" aria-orientation="vertical" tabindex="0" aria-valuenow="${width()}" aria-valuemin="${LEAST}" aria-valuemax="${MOST}" aria-label="${T('پهنای کشو', 'Width of the drawer')}"></div>
    <div class="din" data-key="in ${j.ID}"><div class="dh"><h2>${txt(j.Title)}</h2>${btn('✕', 'job|', 'quiet', `id="job-x" aria-label="${T('بستن', 'Close')}"`)}</div>
    <div class="dmeta"><span class="tagm">${stateName(j.State)}</span>${j.Urgent && !['done', 'dropped'].includes(j.State) ? `<span class="flag">${t('urgent')}</span>` : ''}<span>${fa(j.Num)} · <bdi>${esc(I.proj[j.ProjectID]?.Name)}</bdi> · ${time(j)}</span></div>
    <p class="hint">${T('انجام‌دهنده: ', 'Does it: ')}<bdi>${esc(j.RoleID ? roleName(j.RoleID) : T('معلوم نشده', 'not chosen'))}</bdi> · ${T('درخواست‌دهنده: ', 'Asked by: ')}<bdi>${esc(asker(j))}</bdi></p>
    ${q ? `<div class="jask" role="status"><p>${q}</p><div class="row2">${row}</div></div>` : row ? `<div class="row2" style="margin-top:12px">${row}</div>` : ''}
    ${n ? `<p class="hint" role="status" style="margin-top:8px">${n}</p>` : ''}
    ${j.Body ? part(T('شرح', 'Description'), `<p class="quiet jtext">${txt(j.Body)}</p>`) : ''}
    ${j.Checks?.length ? part(T('شرط تمام شدن', 'Done when'), checks(j.Checks)) : ''}${j.Steps?.length ? part(T('مرحله‌ها', 'Steps'), checks(j.Steps)) : ''}
    ${wait ? part(T('زنجیرهٔ انتظار', 'What holds it up'), `<div class="quiet">${wait}</div>`) : ''}
    ${j.Files?.length ? fileList({Files:j.Files, ToRole:j.RoleID}) : ''}
    ${talk.length ? part(T('گفتگوی کار', 'Talk'), talk.map(e => `<div class="jsay" data-key="${e.ID}"><span class="mt"><bdi>${esc(who(j, e.Who))}</bdi> · ${step(e)} · ${when(e.At)}</span><p class="quiet jtext">${txt(words(e))}</p></div>`).join('')) : ''}
    ${j.State === 'dropped' ? '' : `<div class="row2 jnote">${inp('jnote-' + j.ID, '', {w:'none', label:T('یادداشت برای ایجنت', 'A note for the agent'), ph:T('یادداشت برای ایجنت', 'A note for the agent'), enter:'jobnote'})}${btn(t('send'), 'jobnote', 'quiet')}</div>`}
    <div class="row2 jrest">${['done', 'dropped'].includes(j.State) || far ? '' : btn(T('ویرایش', 'Edit'), 'open|task|' + j.ID, 'quiet')}${rest(j)}${btn(T('تاریخچه', 'History'), 'jobpast', 'quiet', `aria-expanded="${!!S.jobPast}"`)}</div>
    ${S.jobPast ? `<div class="hint" data-key="past">${log.map(e => `<p><bdi>${esc(who(j, e.Who))}</bdi> ${step(e)} · ${when(e.At)}</p>`).join('')}</div>` : ''}</div></aside>`;
}

const LEAST = 280, MOST = 620;
const width = () => Math.max(LEAST, Math.min(MOST, S.drawer || Number(D.Settings.drawer) || 320));

/* ---------- a new task, or another text for one ---------- */
// doer is who gets the task: '' is nobody yet, and without a choice the first role of the project.
const doer = (m, p) => { const rs = projRoles(p.ID).filter(r => !r.DeviceID); return m.role === '' ? '' : (rs.find(r => r.ID === m.role) || rs[0])?.ID || ''; };
export function taskForm(m, box, cancel){
  const j = I.job[m.id];
  if(m.id && !j) return '';
  const own = D.Projects.filter(p => !p.DeviceID), p = own.find(x => x.ID === m.proj) || own[0];
  if(!p) return box(t('newTask'), `<p class="quiet" style="margin-top:8px">${T('اول یک پروژه بساز. هر کار در تختهٔ یک پروژه است.', 'Make a project first. Every task is on the board of a project.')}</p><div class="row2" style="margin-top:16px">${btn(t('newProject'), 'open|newproj', 'pri')}${cancel()}</div>`, {w:480});
  const rs = projRoles(p.ID).filter(r => !r.DeviceID), role = doer(m, p);
  const free = !j || !j.MessageID && ['ready', 'waiting'].includes(j.State), row = !j || ['ready', 'waiting'].includes(j.State);
  const before = D.Jobs.filter(x => x.ProjectID === p.ID && x.ID !== m.id && !['done', 'dropped'].includes(x.State));
  const lbl = (id, l) => `<label class="flab" for="${id}">${l}</label>`;
  return box(j ? T('ویرایش کار', 'Edit the task') : t('newTask'), `
    ${lbl('t-text', T('چه کاری انجام شود؟', 'What is to be done?'))}<textarea id="t-text" class="field" style="max-width:none" dir="auto" aria-label="${T('چه کاری انجام شود؟', 'What is to be done?')}" aria-describedby="t-bad" placeholder="${T('خط اول عنوان کار می‌شود، بقیه شرح آن', 'The first line is the title, the rest describes it')}">${esc(m.text || '')}</textarea>
    <p id="t-bad" class="badtxt" role="alert" style="font-size:var(--t2)">${m.bad ? T('اول بنویس چه کاری انجام شود', 'First write what is to be done') : ''}</p>
    ${m.files.map((f, i) => `<div class="att"><span style="color:var(--mut)">${CLIP}</span><span class="n"><bdi>${esc(f.split('/').pop())}</bdi></span>${btn(t('remove'), 'unfile|' + i, 'quiet', 'style="padding:4px 10px"')}</div>`).join('')}
    ${j ? '' : `<div class="row2" style="margin-top:8px">${btn(CLIP + ' ' + t('attach'), 'pickfiles', 'quiet')}</div>
    ${lbl('t-proj', t('project'))}<select id="t-proj" class="field" data-change="taskProj">${own.map(x => `<option value="${x.ID}" ${x === p ? 'selected' : ''}>${esc(x.Name)}</option>`).join('')}</select>`}
    ${free ? `<div class="flab" id="t-who">${T('چه کسی انجام دهد؟', 'Who does it?')}</div><div class="chips" role="group" aria-labelledby="t-who">${[...rs.map(r => [r.ID, `<bdi>${esc(r.Name)}</bdi>`]), ['', T('بعداً معلوم می‌کنم', 'I decide later')]].map(([id, l]) => `<button class="chip ${role === id ? 'on' : ''}" aria-pressed="${role === id}" data-a="m|role|${id}">${l}</button>`).join('')}</div>` : ''}
    <div class="row2" style="margin-top:14px">${btn(t('urgent'), 'm|urgent|' + (m.urgent ? '' : 1), m.urgent ? 'on' : '', `aria-pressed="${!!m.urgent}"`)}${btn(m.more ? T('کمتر', 'Less') : T('بیشتر', 'More'), 'm|more|' + (m.more ? '' : 1), 'quiet', `aria-expanded="${!!m.more}"`)}</div>
    <div ${m.more ? '' : 'hidden'}>${lbl('t-checks', T('شرط تمام شدن، هر خط یکی', 'Done when, one on each line'))}<textarea id="t-checks" class="field" style="max-width:none;min-height:70px" dir="auto" aria-label="${T('شرط تمام شدن', 'Done when')}">${esc(m.checks || '')}</textarea>
      ${row && before.length ? `${lbl('t-after', T('بعد از کدام کار شروع شود؟', 'Which task comes first?'))}<select id="t-after" class="field" style="max-width:100%" data-change="taskAfter"><option value="">${T('هیچ‌کدام', 'None')}</option>${before.map(x => `<option value="${x.ID}" ${x.ID === m.after ? 'selected' : ''}>${fa(x.Num)} · ${esc(x.Title)}</option>`).join('')}</select>` : ''}</div>
    ${free && !role ? `<p class="hint" style="margin-top:14px">${T('در «آماده» می‌ماند و تا نقش نگیرد شروع نمی‌شود.', 'It stays under “Ready” and does not start without a role.')}</p>` : ''}
    <div class="row2" style="margin-top:16px">${j ? btn(T('ذخیره', 'Save'), 'savetask', 'pri') : !role ? btn(t('make'), 'mktask|', 'pri') : m.after ? btn(T('بگذار در صف', 'Put it in line'), 'mktask|', 'pri') : btn(T('همین الان شروع کن', 'Start right now'), 'mktask|1', 'pri') + btn(T('بگذار در صف', 'Put it in line'), 'mktask|')}${cancel()}</div>`, {w:500});
}

/* ---------- what clicks do ---------- */
export function tasking({call, render, toast, open, close, show}){
  const val = id => document.getElementById(id)?.value.trim() ?? '';
  const byKey = id => document.querySelector(`[data-key="${CSS.escape(id)}"][data-job]:not([data-gone])`);
  // wake opens the agent of a role that has no session, unless Kandoo does that by itself for this role.
  const wake = id => { const r = I.role[id]; if(r && !r.DeviceID && !r.OpenSession && !sessions(id).length) return call('role.open', {ID:id}); };
  const parts = () => { const [title, ...rest] = val('t-text').split('\n'); return {Title:title.trim(), Body:rest.join('\n').trim()}; };
  const lines = id => val(id).split('\n').map(x => x.trim()).filter(Boolean);
  const missing = m => { if(val('t-text')) return false; m.bad = true; S.focus = 't-text'; render(); return true; };

  function shut(){
    const id = S.job;
    S.job = ''; S.jobWord = ''; S.jobPast = false;
    render();
    byKey(id)?.focus({preventScroll:true});
  }
  const DO = {
    job:id => {
      if(!id || S.job === id) return shut();
      Object.assign(S, {job:id, jobWord:'', jobPast:false, focus:'job-x'});
      render();
      byKey(id)?.scrollIntoView({block:'nearest', inline:'nearest'});
    },
    gojob:id => {
      const j = I.job[id];
      if(!j) return toast(T('این کار دیگر روی تخته نیست', 'This task is not on the board any more'));
      if(S.view === 'tasks' && (!S.jobProj || S.jobProj === j.ProjectID) || S.view === 'project' && S.pTab === 'job' && S.project === j.ProjectID){ S.jobRole = ''; if(S.job !== id) DO.job(id); }
      else { show('tasks', {jobProj:''}); DO.job(id); }
    },
    jobfilter:(k, id) => { S[k] = id; S.job = ''; render(); },
    jobask:k => { S.jobWord = k; if(k) S.focus = 'jword-' + S.job; render(); },
    jobpast:() => { S.jobPast = !S.jobPast; render(); },
    jobgo:async id => { const j = I.job[id]; if((await call('job.ask', {ID:id})).ok) await wake(j.RoleID); },
    jobmove:(id, to) => call('job.move', {ID:id, To:to}),
    jobok:id => call('job.review', {ID:id, OK:true}),
    jobword:async () => {
      const j = I.job[S.job], k = S.jobWord, id = 'jword-' + S.job, text = val(id);
      if(!text && !WORD[k][2]) return S.focus = id;
      const r = await (k === 'no' ? call('message.reject', {ID:j.MessageID, Reason:text}) : k === 'back' ? call('job.review', {ID:j.ID, OK:false, Note:text}) : call('job.move', {ID:j.ID, To:k === 'drop' ? 'dropped' : 'ready', Note:text}));
      if(r.ok){ S.jobWord = ''; render(); }
    },
    jobnote:async () => {
      const x = document.getElementById('jnote-' + S.job), text = x?.value.trim();
      if(text && (await call('job.note', {ID:S.job, Text:text})).ok) x.value = '';
    },
    later:async id => { if((await call('message.approve', {ID:id, Later:true})).ok && S.modal === 'msg') close(); },
    newtask:(proj, role, text) => open('task', {proj:proj || '', role:role || undefined, text:text || '', files:[]}),
    mktask:async start => {
      const m = S.m, p = D.Projects.find(x => x.ID === m.proj) || D.Projects.find(x => !x.DeviceID);
      if(missing(m)) return;
      const role = doer(m, p);
      const r = await call('job.add', {...parts(), ProjectID:p.ID, RoleID:role, Checks:lines('t-checks'), Urgent:!!m.urgent, AfterID:m.after || '', Files:m.files, Start:!!start});
      if(!r.ok) return;
      close();
      toast(start ? T('کار به ایجنت ' + roleName(role) + ' سپرده شد', 'The task goes to the agent of ' + roleName(role)) : T('کار روی تخته گذاشته شد', 'The task is on the board'));
      if(start) await wake(role);
    },
    savetask:async () => {
      const m = S.m, j = I.job[m.id];
      if(missing(m)) return;
      const free = !j.MessageID && ['ready', 'waiting'].includes(j.State);
      const r = await call('job.edit', {ID:j.ID, ...parts(), Checks:lines('t-checks'), Urgent:!!m.urgent, ...(free && m.role !== j.RoleID ? {RoleID:m.role} : {}), ...((m.after || '') !== (j.AfterID || '') ? {AfterID:m.after || ''} : {})});
      if(r.ok) close();
    },
  };
  // edit is what the form starts with for a task that is there.
  const edit = id => { const j = I.job[id]; return {id, proj:j.ProjectID, role:j.RoleID, text:[j.Title, j.Body].filter(Boolean).join('\n'), checks:(j.Checks || []).map(c => c.Text).join('\n'), urgent:j.Urgent ? 1 : '', after:j.AfterID || '', more:j.Checks?.length || j.AfterID ? 1 : '', files:[]}; };

  document.addEventListener('input', e => { if(e.target.id === 't-text' && S.m.bad){ S.m.bad = false; render(); } });

  /* The drawer is as wide as the user pulls it. */
  const wider = w => { S.drawer = Math.round(Math.max(LEAST, Math.min(MOST, w))); const d = document.querySelector('.drawer:not([data-gone])'); if(d) d.style.width = S.drawer + 'px'; };
  const keep = () => { call('setting', {Key:'drawer', Value:String(S.drawer)}, true); render(); };
  document.addEventListener('pointerdown', e => {
    const g = e.button === 0 && e.target.closest?.('.grip');
    if(!g) return;
    e.preventDefault(); g.setPointerCapture(e.pointerId);
    const from = e.clientX, was = g.parentElement.offsetWidth, sign = document.documentElement.dir === 'rtl' ? 1 : -1;
    g.onpointermove = x => wider(was + (x.clientX - from) * sign);
    g.onpointerup = g.onpointercancel = () => { g.onpointermove = g.onpointerup = g.onpointercancel = null; if(S.drawer) keep(); };
  });
  document.addEventListener('keydown', e => {
    if(!e.target.matches?.('.grip') || !['ArrowLeft', 'ArrowRight'].includes(e.key)) return;
    e.preventDefault();
    wider(width() + (e.key === 'ArrowRight' ? 20 : -20) * (document.documentElement.dir === 'rtl' ? 1 : -1)); keep();
  });

  // flights remembers where each card is. What it returns lets the ones that changed the column travel there.
  function flights(){
    const was = new Map([...document.querySelectorAll('[data-job]:not([data-gone])')].map(n => [n.dataset.key, [n.dataset.job, n.getBoundingClientRect()]]));
    return () => was.size && document.querySelectorAll('[data-job]:not([data-gone])').forEach(n => {
      const [state, r] = was.get(n.dataset.key) || [];
      if(!state || state === n.dataset.job) return;
      const to = n.getBoundingClientRect();
      n.style.zIndex = 2;
      n.animate({transform:[`translate(${r.left - to.left}px,${r.top - to.top}px)`, 'none']}, {duration:320, easing:'cubic-bezier(.2,.7,.3,1)'}).onfinish = () => n.style.zIndex = '';
    });
  }
  // typed is what the form holds, for a redraw that would lose it.
  const typed = () => ({text:document.getElementById('t-text').value, checks:document.getElementById('t-checks').value});
  return {DO, edit, wake, flights, typed, back:() => !!S.job && (S.jobWord ? (S.jobWord = '', render()) : shut(), true)};
}
