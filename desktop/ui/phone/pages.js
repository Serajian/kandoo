// The pages of the phone once it is in: what waits for the user, and the board.
// What stands in them comes from the same functions that draw the window.
import {D, I, S, T, t, fa, esc, txt, when, chTitle, kind, route, whoWrote, isOut, needsMe, pending, projOf, projRoles, roleName, isAside, lent, iso, incoming, LANG, BOARD, MAG, TALK} from '../data.js';
import {btn, conditions, decide, diff, face as person, fileList, whyNot} from '../views.js';
import {acts, asking, calls, COLS, doer, doingWhat, flagged, flags, inColumn, inside, lined, needs, onBoard, PAGE, question, stateName, theirs, who} from '../tasks.js';
import {accessWords, askWords, boardTitle, boardWords, capWords, doing, offeredName, owner, shareWords, undecided, wants} from '../far.js';
import {screenAside, screenKeys, screenOf, screenText} from '../screen.js';
import {canRun, cmdFoot, code, cmdPage, runBody, runFoot, runTitle} from '../run.js';
import {isPlan, planWays} from '../plan.js';
import {picSrc} from '../pics.js';
import {callButtons} from '../call.js';
import {C, composer, line, roomName, rooms, snippet, talk} from '../chat.js';
import {mate, matePage, mateTitle, onRoles, roles, tabs as whom, unheard} from './roles.js';

const svg = (d, size = 22) => `<svg viewBox="0 0 20 20" width="${size}" height="${size}" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">${d}</svg>`;
const PHONE = svg('<rect x="5.6" y="2.4" width="8.8" height="15.2" rx="2"/><path d="M9 15h2"/>'), BELL = svg('<path d="M5.6 8.2a4.4 4.4 0 0 1 8.8 0c0 3.4 1.4 4.6 1.4 4.6H4.2s1.4-1.2 1.4-4.6ZM8.6 15.6a1.6 1.6 0 0 0 2.8 0"/>'), DOWN = svg('<path d="m5.5 8 4.5 4.5L14.5 8"/>', 18),
  FOLDER = svg('<path d="M2.8 6.2a1.6 1.6 0 0 1 1.6-1.6h3.2l1.8 2h6.2a1.6 1.6 0 0 1 1.6 1.6v6a1.6 1.6 0 0 1-1.6 1.6H4.4a1.6 1.6 0 0 1-1.6-1.6Z"/>', 18), EYE = svg('<path d="M2.4 10S5.2 4.8 10 4.8 17.6 10 17.6 10 14.8 15.2 10 15.2 2.4 10 2.4 10Z"/><circle cx="10" cy="10" r="2.3"/><path d="m4 16.4 12-13"/>', 20);
const back = () => svg(LANG === 'fa' ? '<path d="M7.5 4.5 13 10l-5.5 5.5"/>' : '<path d="M12.5 4.5 7 10l5.5 5.5"/>');
export const MORE = 100; // projects of the list at a time

// at is the page in sight: its name, and what it is about.
export const at = {page:'home', id:''};
export const look = {proj:'', column:'', q:''}; // the board: which project, which column, and what is searched among the projects

const icon = (pic, label, action) => `<button class="pico" data-a="${action}" aria-label="${label}">${pic}</button>`;
const top = title => `<header class="phead"><h1>${title}</h1>${icon(PHONE, T('این گوشی', 'This phone'), 'go|me')}</header>`;
export const head = (title, more = '') => `<header class="phead under">${icon(back(), T('برگشت', 'Back'), 'back')}<h1 dir="auto">${title}</h1>${more}</header>`;
export const pane = (body, cls = '') => `<section class="pane ${cls}" data-key="${at.page} ${at.id}">${body}</section>`;
const foot = body => body ? `<footer class="pfoot">${body}</footer>` : '';
const pcard = (action, small, title, more = '') => `<button class="pcard" data-key="${action}" data-a="go|${action}"><span class="pm">${small}</span><b dir="auto">${title}</b>${more}</button>`;
const dots = (...parts) => parts.filter(Boolean).join(' · ');
const bdi = s => s ? `<bdi>${esc(s)}</bdi>` : '';

/* ---------- what waits for the user ---------- */
const isCheck = j => needs(j) && j.State === 'review';
function about(j){
  const a = asking(j), at = [bdi(roleName(j.RoleID)), bdi(I.proj[j.ProjectID]?.Name)];
  if(a) return a.Questions?.length ? pcard('ask|' + j.ID, dots(T('سؤال ایجنت', 'Your agent asks'), ...at), txt(a.Questions[0].Text)) : pcard('ask|' + j.ID, dots(doingWhat(a), ...at), txt(j.Title));
  if(isCheck(j)) return pcard('check|' + j.ID, dots(T('آمادهٔ بررسی', 'Ready for your check'), ...at), txt(j.Title));
  return pcard('job|' + j.ID, dots(j.State === 'inbox' ? T('یک کار تازه می‌خواهد', 'Wants something done') + ' · ' + bdi(who(j, j.AskedBy)) : flags(j)?.[1] || T('منتظر جواب تو', 'Waits for your answer'), ...at), txt(j.Title));
}
const mail = m => pcard('msg|' + m.ID, dots(m.Urgent && `<span class="flag">${t('urgent')}</span>`, isOut(m) ? T('پیام ایجنت تو', 'A message of your agent') : T('پیام ', 'A message of ') + bdi(whoWrote(m)), kind(m.Kind), bdi(projOf(isOut(m) ? m.FromRole : m.ToRole)?.Name)), txt(m.Title));
// A task that came as a message is there as that message.
const jobs = () => D.Jobs.filter(j => (calls(j) || wants(j).length) && !(j.State === 'inbox' && I.msg[j.MessageID] && needsMe(I.msg[j.MessageID])));
const unopened = r => pcard('late|' + r.ID, dots(T('سشن باز نشد', 'The session did not open'), bdi(roleName(r.RoleID)), bdi(projOf(r.RoleID)?.Name)), T('<bdi>Claude</bdi> روی مک منتظر جواب توست', 'Claude waits for your answer on the Mac'));
const order = j => asking(j) ? 0 : isCheck(j) ? 2 : 3;
export const waiting = () => { const js = jobs().sort((a, b) => order(a) - order(b) || (a.Since < b.Since ? -1 : 1)); return [...D.Screens.map(stuck), ...D.Late.map(unopened), ...js.filter(j => !order(j)).map(about), ...pending().map(mail), ...js.filter(order).map(about), ...answers().map(x => pcard('want|' + x.id, dots(x.what, bdi(x.who), bdi(x.where)), txt(x.about)))]; };
const stuck = x => pcard('screen|' + x.ID, dots(T('سشن', 'Session'), bdi(roleName(x.RoleID)), bdi(projOf(x.RoleID)?.Name)), T('سشن روی مک منتظر جواب توست', 'A session on the Mac waits for your answer'));

/* ---------- what only wants a yes or a no ---------- */
const card = s => `<p class="flab">${t('theirCard')}</p><p class="ptext" dir="auto">${esc(s) || T('هنوز ننوشته', 'Not written yet')}</p>`;
// S.usual is what a new channel of a role starts with. The Mac has to be asked for it.
const usually = id => S.usual?.role !== id || !S.usual.side ? '' : S.usual.side.AskIn ? T('با تنظیم‌های معمول تو باز می‌شود: هر پیام اول از تو تأیید می‌گیرد. تنظیم دقیق‌ترش روی مک است.', 'It opens with your usual settings: every message asks you first. You can change more on the Mac.')
  : T('با تنظیم‌های معمول تو باز می‌شود: پیام‌ها بدون پرسیدن به ایجنت می‌رسند. تنظیم دقیق‌ترش روی مک است.', 'It opens with your usual settings: messages reach the agent without asking you. You can change more on the Mac.');
const ends = c => ({who:I.peer[c.PeerID]?.Name, where:projOf(c.Sides[0]?.RoleID)?.Name, about:chTitle(c)});
export function answers(){
  return [...incoming().map(a => { const r = I.remote[a.RemoteID]; return {id:'ask:' + a.ID, what:T('می‌خواهد کانال بزند', 'Asks for a channel'), who:I.peer[r.peer]?.Name, where:I.proj[r.project]?.Name || r.Project, about:iso(r.Role) + ' ↔ ' + iso(roleName(a.RoleID)),
      title:t('askChan'), body:() => `<h2>${askWords(a)}</h2>${card(r.Card)}<p>${usually(a.RoleID)}</p>`, wait:!usually(a.RoleID), role:a.RoleID, yes:['ask.accept', {ID:a.ID}], no:['ask.decline', {ID:a.ID}]}; }),
    ...D.Invites.filter(v => !v.Here && v.Status === 'asked').map(v => ({id:'share:' + v.ID, what:T('می‌خواهد با تو مشترک کند', 'Wants to share with you'), who:I.peer[v.PeerID]?.Name, about:offeredName(v),
      title:T('دعوت به اشتراک', 'Invite to share'), body:() => shareWords(v), yes:['share.answer', {ID:v.ID, Yes:true}], no:['share.answer', {ID:v.ID, Yes:false}]})),
    ...undecided().map(s => ({id:'board:' + s.ID, what:T('تختهٔ تو را ببیند؟', 'May see your board?'), who:I.peer[s.PeerID]?.Name, about:(I.ws[s.WorkspaceID] || I.proj[s.ProjectID])?.Name || '?',
      title:t('taskBoard'), body:() => `<h2>${txt(boardTitle(s))}</h2>${boardWords(s)}`, yes:['share.board', {ID:s.ID, On:true}], no:['share.board', {ID:s.ID, On:false}]})),
    ...D.roles.filter(r => r.CardNew).map(r => ({id:'card:' + r.ID, what:r.Card ? T('ایجنت کارت نقش را عوض کرده', 'The agent changed the role card') : T('ایجنت کارت نقش را نوشته', 'The agent wrote the role card'), where:projOf(r.ID)?.Name, about:r.Name,
      title:t('roleCard'), body:() => r.Card ? diff(r.Card, r.CardNew) : `<p class="ptext" dir="auto">${esc(r.CardNew)}</p>`, yes:['role.card', {ID:r.ID, Card:r.CardNew}], no:['role.cardReject', {ID:r.ID}]})),
    ...D.chans.filter(c => c.CapAskedMB && !c.CapAskedHere).map(c => ({id:'cap:' + c.ID, what:T('سقف فایل بیشتری می‌خواهد', 'Asks for a larger file cap'), ...ends(c),
      title:t('fileCap'), body:() => `<h2>${txt(chTitle(c))}</h2><p>${capWords(c)}</p>`, yes:['channel.capAnswer', {ID:c.ID, Yes:true}], no:['channel.capAnswer', {ID:c.ID, Yes:false}]})),
    ...D.chans.filter(c => c.AccessNew).map(c => ({id:'access:' + c.ID, what:T('فضای ذخیره‌سازی‌اش را عوض کرده', 'Moved to another storage space'), ...ends(c),
      title:t('storage'), body:() => `<h2>${txt(chTitle(c))}</h2><p>${accessWords(c)}</p>`, yes:['channel.accessAnswer', {ID:c.ID, Yes:true}], no:['channel.accessAnswer', {ID:c.ID, Yes:false}]}))];
}
export const answer = id => answers().find(x => x.id === id);

const VIEW = {
  home:() => {
    return top(T('منتظر تو', 'Needs you')) + pane(waiting().join('') || `<p class="none">${T('چیزی منتظر تو نیست', 'Nothing waits for you')}</p>`);
  },
  screen:id => {
    const x = screenOf(id);
    return head(bdi(roleName(x.RoleID))) + pane(`<p>${T('سشن روی مک این را می‌پرسد. با فلش‌ها گزینه را عوض کن و بعد بزن «تأیید».', 'The session on the Mac asks this. Change the choice with the arrows, then press “Confirm”.')}</p>
      ${screenText(x, true)}<div class="tkeys">${screenKeys(x, ['esc', 'up', 'down', 'enter'])}</div>
      <p class="pm">${T('فقط همین چهار کلید فرستاده می‌شود. نوشتن دستور از این‌جا ممکن نیست.', 'Only these four keys are sent. A command cannot be written from here.')}</p>${screenAside(x)}`);
  },
  want:id => { const x = answer(id); return head(x.title) + pane(`<p class="pm">${dots(bdi(x.who), bdi(x.where))}</p>${x.body()}`) + foot(btn(T('قبول', 'Accept'), `want|${id}|1`, 'pri', x.wait ? 'disabled' : '') + btn(t('reject'), `want|${id}|`)); },
  ask:id => {
    const j = I.job[id], a = asking(j);
    return head(a.Questions?.length ? T('سؤال ایجنت', 'Your agent asks') : isPlan(a) ? T('طرح ایجنت', 'Plan of the agent') : T('اجازه می‌خواهد', 'Wants permission')) + pane(`<p class="pm">${dots(bdi(roleName(j.RoleID)), bdi(I.proj[j.ProjectID]?.Name), txt(j.Title))}</p>
      <div class="${isPlan(a) ? '' : 'jask'}" data-key="${a.ID}">${question(j, a)}</div>${j.Loose ? '' : `<span class="push"></span>${btn(T('دیدن کار', 'Look at the task'), 'go|job|' + id)}`}`) + foot(isPlan(a) ? planWays(j, a) : '');
  },
  check:id => {
    const j = I.job[id], said = (j.Log || []).findLast(e => e.Text && ['report', 'result'].includes(e.Kind));
    return head(txt(j.Title)) + pane(`<p class="pm">${dots(T('گزارش ', 'Report of ') + bdi(who(j, said?.Who || j.RoleID)), bdi(I.proj[j.ProjectID]?.Name), said && when(said.At))}</p>
      <p class="ptext" dir="auto">${said ? txt(said.Text) : T('ایجنت گزارشی ننوشته', 'The agent wrote no report')}</p>${conditions({Checks:(j.Checks || []).map(c => c.Text)})}<span class="push"></span>${btn(T('دیدن کار', 'Look at the task'), 'go|job|' + id)}`) + foot(acts(j));
  },
  msg:id => {
    const m = I.msg[id];
    return head(isOut(m) ? T('پیام ایجنت تو', 'A message of your agent') : T('پیام همکار', 'A message for you')) + pane(`<p class="pm">${dots(kind(m.Kind), route(m), when(m.CreatedAt))}${m.Urgent ? ` <span class="flag">${t('urgent')}</span>` : ''}</p><h2 dir="auto">${txt(m.Title)}</h2>
      <p class="ptext" dir="auto">${esc(m.Body)}</p>${conditions(m)}${fileList(m)}`) + foot(S.no === m.ID ? whyNot(m) : decide(m, true));
  },
  job:id => { const j = I.job[id]; return head(txt(j.Title)) + pane(inside(j) + (j.State === 'ready' && !j.PeerID && canRun(I.role[j.RoleID]) ? btn(T('اجرای دستور', 'Run a command'), 'cmd|' + id) : ''), 'pjob'); },
  run:() => head(T('اجرای دستور', 'Run a command')) + pane(cmdPage(MAG)) + foot(cmdFoot()),
  late:id => {
    const r = D.Late.find(r => r.ID === id);
    return head(T('سشن باز نشد', 'The session did not open')) + pane(`<p class="pm">${dots(bdi(roleName(r.RoleID)), bdi(projOf(r.RoleID)?.Name), I.job[r.JobID] && txt(I.job[r.JobID].Title))}</p><h2>${T('Claude روی مک منتظر جواب توست', 'Claude waits for your answer on the Mac')}</h2>
      <p>${T('پنجرهٔ Terminal باز شد، ولی سشن تا یک دقیقه شروع نشد. معمولاً Claude Code اول یک سؤال می‌پرسد، مثل اعتماد به پوشه.', 'The Terminal window opened, but the session did not start within a minute. Mostly Claude Code asks something first, such as whether you trust the folder.')}</p>
      <p>${r.Command ? T('روی مک جواب بده؛ بعدش دستورت همان‌جا اجرا می‌شود و این خبر خودش می‌رود.', 'Answer on the Mac. Then your command runs there, and this goes away by itself.') : T('روی مک جواب بده؛ بعدش سشن شروع می‌شود و این خبر خودش می‌رود.', 'Answer on the Mac. Then the session starts, and this goes away by itself.')}</p>
      ${r.Command ? `<p class="flab">${T('دستور تو', 'Your command')}</p>${code(r.Command)}` : ''}`) + foot(btn(T('کنار بگذار', 'Put it aside'), 'told|' + id));
  },
  sure:() => head(runTitle()) + pane(`<div class="runbox">${runBody()}</div>`) + foot(runFoot('back')),
  photo:id => head(T('عکس', 'Picture')) + pane(`<img class="pshot" src="${C.img[id].src}" alt="">`),
  chats:() => top(t('chats')) + pane(whom(unread()) + (onRoles() ? roles() : rooms().map(r => `<button class="pcard proom" data-key="r ${r.PeerID}" data-a="go|chat|${r.PeerID}">${person(I.peer[r.PeerID], true)}<b><bdi>${esc(roomName(r.PeerID))}</bdi></b><span class="pm rwhen">${r.Last ? when(r.Last.CreatedAt) : ''}</span>
      <span class="pm cut" dir="auto">${r.Last ? esc((r.Last.Mine ? T('تو: ', 'You: ') : '') + snippet(r.Last)) : T('هنوز پیامی نیست', 'No messages yet')}</span>${r.Unread ? `<span class="new">${fa(r.Unread)}</span>` : ''}</button>`).join('') || `<p class="none">${T('با هر کسی که کانال باز داشته باشی، اینجا می‌توانی گفتگو کنی.', 'You can chat here with everybody you have an open channel with.')}</p>`)),
  mate:id => head(mateTitle(id)) + pane(matePage(id), 'pchat'),
  chat:id => head(`<span class="pwith">${person(I.peer[id], true)}<bdi>${esc(roomName(id))}</bdi></span>`, I.room[id].Open ? callButtons(I.room[id], line(id)?.Online) : '') + pane(talk(C.peer === id ? C.all : []) + composer(I.room[id]), 'pchat'),
  shot:id => head(T('عکس', 'Picture')) + pane(`<img class="pshot" src="${picSrc(id)}" alt="">`),

  board:() => {
    if(!I.proj[look.proj]) look.proj = '';
    const mine = D.Jobs.filter(j => onBoard(j) && (!look.proj || j.ProjectID === look.proj)), of = Object.fromEntries(COLS.map(s => [s, inColumn(mine, s)]));
    const s = look.column || ['doing', 'waiting', 'ready', 'review', 'inbox', 'done'].find(s => of[s].length) || 'doing', n = S.jobMore[s] || PAGE;
    return top(t('taskBoard')) + pane(`<button class="field pickp" data-a="go|pick">${FOLDER}<span class="l">${look.proj ? bdi(I.proj[look.proj]?.Name) : T('همهٔ پروژه‌ها', 'All projects')}</span>${DOWN}</button>
      <div class="chips" role="group" aria-label="${T('ستون', 'Column')}">${COLS.map(c => `<button class="chip" aria-pressed="${c === s}" data-a="column|${c}">${stateName(c)}${of[c].length ? ' ' + fa(of[c].length) : ''}</button>`).join('')}</div>
      ${of[s].slice(0, n).map(face).join('') || `<p class="none">${T('در این ستون کاری نیست', 'No task in this column')}</p>`}${of[s].length > n ? btn(T('بیشتر', 'More'), 'jobmore|' + s) : ''}`) + foot(btn(t('newTask'), 'new', 'pri wide'));
  },
  pick:() => {
    const q = look.q.trim().toLowerCase(), all = D.projects.filter(p => p.Name.toLowerCase().includes(q)), away = D.Projects.filter(p => isAside(p.ID) && p.Name.toLowerCase().includes(q));
    const row = (id, name, more = '', end = '') => `<div class="prow2" data-key="p ${id}"><button data-a="proj|${id}" aria-current="${look.proj === id}"><span>${name}</span>${more}</button>${end}</div>`;
    return head(T('کدام پروژه؟', 'Which project?')) + pane(`<label class="psrch">${MAG}<input id="p-q" class="field" type="search" data-input="findproj" value="${esc(look.q)}" placeholder="${T('جستجو', 'Search')}" aria-label="${T('جستجوی پروژه', 'Search projects')}" autocomplete="off"></label>
      ${q ? '' : row('', T('همهٔ پروژه‌ها', 'All projects'))}${all.slice(0, MORE).map(p => row(p.ID, bdi(p.Name), lent(p.ID) ? `<span class="pm">${T('مال همکار', 'of a colleague')}</span>` : '', icon(EYE, T('کنار گذاشتن ', 'Set aside: ') + esc(p.Name), 'aside|' + p.ID))).join('')}
      ${all.length > MORE ? `<p class="pm">${T(`${fa(all.length - MORE)} پروژهٔ دیگر هم هست. جستجو کن.`, `There are ${all.length - MORE} more. Search for them.`)}</p>` : all.length || away.length || !q ? '' : `<p class="none">${t('noHit')}</p>`}
      ${away.length ? `<h2 class="sect">${T('کنار گذاشته‌شده', 'Set aside')}</h2>${away.slice(0, MORE).map(p => `<div class="prow2 gone" data-key="p ${p.ID}"><span class="l">${bdi(p.Name)}</span>${btn(T('برگردان', 'Bring back'), 'aside|' + p.ID, 'quiet')}</div>`).join('')}${away.length > MORE ? `<p class="pm">${T(`${fa(away.length - MORE)} پروژهٔ دیگر هم کنار گذاشته شده. جستجو کن.`, `${away.length - MORE} more are set aside. Search for them.`)}</p>` : ''}` : ''}`, 'plist');
  },
  form:() => {
    const m = S.m, own = D.Projects.filter(p => !p.DeviceID && (!isAside(p.ID) || p.ID === m.proj)), p = own.find(p => p.ID === m.proj), role = doer(m, p), far = I.remote[role];
    const chip = (id, l) => `<button class="chip" aria-pressed="${role === id}" data-a="role|${id}">${l}</button>`, wrong = (id, on, l) => `<p id="${id}" class="badtxt" role="alert">${on ? l : ''}</p>`;
    return head(t('newTask')) + pane(!own.length ? `<p>${T('اول روی مک یک پروژه بساز. هر کار در تختهٔ یک پروژه است.', 'Make a project on the Mac first. Every task is on the board of a project.')}</p>` : `<label class="flab" for="t-text">${T('چه کاری انجام شود؟', 'What is to be done?')}</label>
      <textarea id="t-text" class="field" rows="4" dir="auto" aria-describedby="t-bad" placeholder="${T('خط اول عنوان کار می‌شود، بقیه شرح آن', 'The first line is the title, the rest describes it')}">${esc(m.text || '')}</textarea>${wrong('t-bad', m.bad === 'text', T('اول بنویس چه کاری انجام شود', 'First write what is to be done'))}
      <label class="flab" for="t-proj">${t('project')}</label><select id="t-proj" class="field" data-change="formproj" aria-describedby="t-noproj">${p ? '' : `<option value="" selected disabled>${T('پروژه را انتخاب کن', 'Choose the project')}</option>`}${own.map(x => `<option value="${x.ID}" ${x === p ? 'selected' : ''}>${esc(x.Name)}</option>`).join('')}</select>${wrong('t-noproj', m.bad === 'proj' && !p, T('بگو کار برای کدام پروژه است', 'Say which project it is for'))}
      ${p ? `<div class="flab" id="t-who" tabindex="-1">${T('چه کسی انجام دهد؟', 'Who does it?')}</div><div class="chips" role="group" aria-labelledby="t-who">${projRoles(p.ID).filter(r => !r.DeviceID).map(r => chip(r.ID, bdi(r.Name))).join('')}${theirs(p.ID).map(r => chip(r.RoleID, esc(names(r.Role, I.peer[r.peer]?.Name || '?')))).join('')}${chip('', T('بعداً معلوم می‌کنم', 'I decide later'))}</div>${wrong('t-nobody', m.bad === 'who' && role === undefined, T('بگو چه کسی انجامش دهد', 'Say who does it'))}` : `<p class="pm">${T('نقش‌ها بعد از انتخاب پروژه می‌آیند.', 'The roles come once you chose the project.')}</p>`}`)
      + foot(!own.length ? '' : far ? btn(T('بفرست برای ', 'Send to ') + iso(esc(I.peer[far.peer]?.Name || '?')), 'mktask|', 'pri wide') : role === '' ? btn(t('make'), 'mktask|', 'pri wide') : btn(T('بگذار در صف', 'Put it in line'), 'mktask|1', 'pri wide'));
  },
};
const face = j => `<button class="pcard ${calls(j) ? 'calls' : ''}" data-key="${j.ID}" data-a="go|job|${j.ID}"><b dir="auto">${txt(j.Title)}</b><span class="pm">${dots(!look.proj && bdi(I.proj[j.ProjectID]?.Name), j.RoleID ? bdi(doing(j)) : T('بدون نقش', 'No role'), j.PeerID && owner(j))}</span>${j.Ended ? '' : lined(j)}${flagged(j)}</button>`;

const TABS = [['home', BELL, () => T('منتظر تو', 'Needs you')], ['board', BOARD, () => t('taskBoard')], ['chats', TALK, () => t('chats')]];
const unread = () => D.Chats.reduce((n, r) => n + r.Unread, 0);
const isTab = page => TABS.some(([k]) => k === page);
const tabs = () => { const n = {home:waiting().length, chats:unread() + unheard()}; return `<nav class="ptabs">${TABS.map(([k, pic, l]) => `<button data-a="tab|${k}" ${at.page === k ? 'aria-current="page"' : ''}>${pic}<span>${l()}${n[k] ? ' ' + fa(n[k]) : ''}</span></button>`).join('')}</nav>`; };

// over says that the page has lost what it is about: it was answered, here or on the Mac, or is gone.
export const over = () => { const j = I.job[at.id]; return {ask:() => !j || !asking(j), check:() => !j || !isCheck(j), job:() => !j, msg:() => !I.msg[at.id] || !needsMe(I.msg[at.id]), shot:() => !picSrc(at.id), photo:() => !C.img[at.id], chat:() => !I.room[at.id], mate:() => !mate(at.id), run:() => !S.cmd || !canRun(I.role[S.cmd.role]), sure:() => !S.run, late:() => !D.Late.some(r => r.ID === at.id), screen:() => !screenOf(at.id), want:() => !answer(at.id)}[at.page]?.() || false; };
export const page = () => over() || !VIEW[at.page] ? '' : VIEW[at.page](at.id) + (isTab(at.page) ? tabs() : '');
