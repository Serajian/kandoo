// The board that is shared with a colleague: whose a card is, what is on its way between the two, and who may see it.
import {D, I, S, T, t, fa, esc, txt, when, iso, zero, few, sharesOf, STORES} from './data.js';
import {btn, face, theirFace, tog} from './views.js';
import {mark} from './marks.js';
import {attached} from './pics.js';

const plain = p => iso(p?.Name || '?'), name = p => esc(plain(p));
export const owner = j => esc(iso(j.Owner || '?'));
const linesTo = peer => D.Shares.filter(s => s.PeerID === peer);
export const off = j => !!j.PeerID && linesTo(j.PeerID).length > 0 && !linesTo(j.PeerID).some(s => s.Online);
// doing is the name of the role that does the work, wherever it is.
export const doing = j => I.role[j.RoleID]?.Name || I.remote[j.RoleID]?.Role || j.Names?.[j.RoleID] || '';
export const picture = j => I.role[j.RoleID] ? mark(I.role[j.RoleID]) : !j.PeerID ? '' : I.remote[j.RoleID] ? theirFace(j.PeerID, I.remote[j.RoleID]) : face({Name:j.Owner, ...I.peer[j.PeerID]});
// checks says whether the colleague who asked for an own task can look at its result.
export const checks = j => sharesOf(j.ProjectID).some(s => s.PeerID === j.AskedBy && s.Board === 'on' && s.TheirBoard);
export const wants = j => (j.Wishes || []).filter(w => !w.Here);

/* ---------- above the board ---------- */
const inScope = p => p ? sharesOf(p) : D.Shares;
// people are the colleagues whose tasks lie on the board of a project, or on that of all.
export const people = p => [...new Map([...inScope(p).filter(s => s.TheirBoard === 'on').map(s => [s.PeerID, {ID:s.PeerID, Name:I.peer[s.PeerID]?.Name || '?'}]),
  ...D.Jobs.filter(j => j.PeerID && (!p || j.ProjectID === p)).map(j => [j.PeerID, {ID:j.PeerID, Name:j.Owner}])]).values()];

export const undecided = () => D.Shares.filter(s => !s.Board && s.TheirBoard);
const sharedName = s => (I.ws[s.WorkspaceID] || I.proj[s.ProjectID])?.Name;
// boardTitle is plain text.
export const boardTitle = s => T(`${plain(I.peer[s.PeerID])} تختهٔ «${sharedName(s)}» را ببیند؟`, `May ${plain(I.peer[s.PeerID])} see the board of “${sharedName(s)}”?`);
// offeredName is what a colleague calls the thing they offer to share.
export const offeredName = v => v.Part.name || v.Part.projects.find(p => p.id === v.ProjectID)?.name || '?';
// sees is what the two who share a project see of each other. Every place that asks for a yes says it with these words.
export const sees = () => T('متن کارها، گزارش‌ها، یادداشت‌ها و پیوست‌ها. پوشه‌ها و پیام‌ها دیده نمی‌شوند.', 'their text, reports, notes and attachments. Folders and messages stay hidden.');
// third says that a board has more readers than the two who share it.
export const third = ws => ws ? T('اگر این فضای کاری با همکار دیگری هم مشترک باشد، او هم کارهای شما را می‌بیند. فقط برای دیدن.', 'If this workspace is shared with another colleague too, they see your tasks as well, only to look at.')
  : T('اگر این پروژه با همکار دیگری هم مشترک باشد، او هم کارهای شما را می‌بیند. فقط برای دیدن.', 'If this project is shared with another colleague too, they see your tasks as well, only to look at.');
export const boardAsk = s => boardWords(s) + `
    <div class="row2" style="margin-top:14px">${btn(T('ببیند', 'Yes'), `shareboard|${s.ID}|1`, 'pri')}${btn(T('فعلاً نه', 'Not now'), `shareboard|${s.ID}|`)}</div>`;
export function boardWords(s){
  const who = name(I.peer[s.PeerID]), ws = !!s.WorkspaceID;
  return `<p class="quiet" style="margin-top:8px">${ws ? T(`این فضای کاری را قبلاً با ${who} شریک شده‌ای.`, `You share this workspace with ${who} already.`) : T(`این پروژه را قبلاً با ${who} شریک شده‌ای.`, `You share this project with ${who} already.`)} ${T('از این نسخه، هر دو می‌توانید کارهای هم را روی یک تخته ببینید.', 'From this version on, the two of you can see each other’s tasks on one board.')}</p>
    <p class="hint" style="margin-top:8px">${T(`${who} می‌بیند: متن کارها، گزارش‌ها، یادداشت‌ها و پیوست‌ها، کارهای قبلی هم.`, `${who} sees: the text of tasks, reports, notes and attachments, also of earlier tasks.`)}<br>${T(`${who} نمی‌بیند: پوشهٔ پروژه، پیام‌ها، سؤال‌ها و دستورهای ایجنت.`, `${who} does not see: the folder of the project, messages, and what an agent asks or runs.`)}<br>${third(ws)}</p>`;
}
// shareWords is what an invite of a colleague means.
export function shareWords(v){
  const who = name(I.peer[v.PeerID]), it = iso(esc(offeredName(v))), ws = !!v.WorkspaceID, inside = v.Part.projects.map(x => x.name);
  return `<p class="quiet" style="margin-top:12px">${ws ? T(`${who} می‌خواهد فضای کاری «${it}» را با تو مشترک کند.`, `${who} wants to share the workspace “${it}” with you.`) : T(`${who} می‌خواهد پروژهٔ «${it}» را با تو مشترک کند.`, `${who} wants to share the project “${it}” with you.`)}
    ${ws ? inside.length ? T('پروژه‌هایش: ', 'Its projects: ') + few(inside) + '.' : T('هنوز پروژه‌ای در آن نیست.', 'There is no project in it yet.') : ''}</p>
    <p class="hint" style="margin-top:8px">${T('اگر قبول کنی، بدون نقش به کندوی تو می‌آید. هر دو نام و کارت نقش‌های هم و کارهای هم را روی یک تخته می‌بینید: ', 'If you accept, it comes to your Kandoo without a role. You see the names and cards of each other’s roles, and each other’s tasks on one board: ')}${sees()} ${third(ws)}</p>`;
}
export const askWords = a => { const r = I.remote[a.RemoteID], mine = iso(esc(I.role[a.RoleID]?.Name || '?')); return T(`نقش ${iso(esc(r.Role))} می‌خواهد با نقش ${mine} تو کانال داشته باشد.`, `${iso(esc(r.Role))} asks for a channel with your role ${mine}.`); };
export const accessWords = c => T('طرف مقابل فضای ذخیره‌سازی‌اش را به ' + STORES[c.AccessNew] + ' روی سرور دیگری عوض کرده. تا قبول نکنی پیام‌ها فقط مستقیم می‌روند.', 'They moved their storage to ' + STORES[c.AccessNew] + ' on another server. Until you accept, messages only go directly.');
export const capWords = c => T('طرف مقابل سقف فایل ' + fa(c.CapAskedMB) + ' مگابایت می‌خواهد.', 'They ask for a file cap of ' + c.CapAskedMB + ' MB.');
// told are the warnings that the user has seen. What is not among them is new.
const told = () => JSON.parse(D.Settings.boards_seen || '[]');
// behind is what the board cannot show as it is now, by its reason, and each colleague once. There may be very many
// of them, so the board has one button for all and the names are in a dialog.
export function behind(p){
  const known = new Set(told());
  const some = (id, title, note, fits, more = () => '') => ({id, title, note, all:[...new Map(inScope(p).filter(fits).map(s => { const key = id + ':' + (id === 'ask' ? s.ID : s.PeerID); return [key, {s, key, name:I.peer[s.PeerID]?.Name || '?', more:more(s)}]; })).values()].filter(x => !known.has(x.key))});
  return [
    some('ask', T('جواب تو را می‌خواهد', 'Waits for your answer'), T('این همکارها تختهٔ تو را ببینند یا نه؟', 'May these colleagues see your board?'), s => undecided().includes(s), s => iso(sharedName(s) || '?')),
    some('off', T('مکشان خاموش است', 'Their Mac is off'), T('کارهایشان را آن‌طور می‌بینی که آخرین بار بود.', 'You see their tasks as they were last.'), s => s.TheirBoard === 'on' && !s.Online, s => zero(s.LastSeen) ? '' : T('آخرین بار ', 'Last seen ') + when(s.LastSeen)),
    some('old', T('کندویشان قدیمی است', 'Their Kandoo is old'), T('کارهایشان این‌جا نیست. تختهٔ مشترک نسخهٔ 1.0.9 یا تازه‌تر می‌خواهد.', 'Their tasks are not here. A shared board needs version 1.0.9 or newer.'), s => !s.TheirBoard && s.Online),
    some('shut', T('تخته‌شان را نشان نمی‌دهند', 'They do not show their board'), T('کارهایشان این‌جا نیست.', 'Their tasks are not here.'), s => p && s.TheirBoard && s.TheirBoard !== 'on'),
  ].filter(g => g.all.length);
}
// seenNow is what told becomes when the user has seen all of behind. Of people who are gone nothing is kept.
export const seenNow = p => JSON.stringify([...told().filter(k => { const id = k.slice(k.indexOf(':') + 1); return I.peer[id] || I.share[id]; }), ...behind(p).flatMap(g => g.all.map(x => x.key))]);
const WARN = '<svg viewBox="0 0 20 20" width="15" height="15" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M10 3.2 17.6 16.4H2.4Z"/><path d="M10 8.2v3.6M10 14.1v.1"/></svg>';
export function behindBtn(p){
  const n = new Set(behind(p).flatMap(g => g.all.map(x => x.s.PeerID))).size, l = T(`وضعیت تختهٔ ${fa(n)} همکار`, n === 1 ? 'The board of 1 colleague' : `The boards of ${n} colleagues`);
  return n ? `<button class="ico bwarn" data-key="bwarn" data-a="open|behind|${p}" data-tip="${l}" aria-label="${l}">${WARN}<span>${fa(n)}</span></button>` : '';
}
export const boardSwitch = s => tog(T('تختهٔ کارها را ببیند', 'May see the board'), s.Board === 'on', `shareboard|${s.ID}|${s.Board === 'on' ? '' : 1}`,
  T('متن کارها، گزارش‌ها، یادداشت‌ها و پیوست‌ها. نه پوشهٔ پروژه، نه پیام‌ها', 'The text of tasks, reports, notes and attachments. Not the folder of the project, no messages'));

/* ---------- in the drawer ---------- */
// watchers are the names of those who see the own cards of a project.
export const watchers = p => [...new Set(sharesOf(p).filter(s => s.Board === 'on' && s.TheirBoard).map(s => name(I.peer[s.PeerID])))];
// seenBy says who else looks at an own card, and that its order is the user's alone.
export function seenBy(j){
  const all = watchers(j.ProjectID), many = all.length > 1;
  return !all.length ? '' : T(`${all.join(' و ')} این کارت را ${many ? 'می‌بینند' : 'می‌بیند'}، ولی شروع و ترتیب صف فقط دست توست.`, `${all.join(' and ')} can see this card, but only you start it and set its order.`);
}
const WHAT = {new:['این کار', 'this task'], note:['یادداشت تو', 'your note'], edit:['متن تازه', 'the new text'], drop:['لغو', 'the cancellation'], ok:['«درست است»', '“It is good”'], back:['«برگردان»', '“Send back”']};
const WHY = {__proto__:null, gone:['این کار یا نقش دیگر آن‌جا نیست', 'the task or role is not there any more'], late:['کار از این مرحله گذشته بود', 'the task was past that step'], bad:['کندوی او آن را قبول نکرد', 'their Kandoo did not take it']};
// onWay lists what the user or an own role wants on a card of a colleague.
export const onWay = j => (j.Wishes || []).filter(w => w.Here).map(w => {
  const what = T(...WHAT[w.Kind === 'review' ? w.OK ? 'ok' : 'back' : w.Kind] || ['این تغییر', 'this change']), who = owner(j), no = w.Status === 'refused';
  const says = no ? T(`${what} انجام نشد`, `Not done: ${what}`) + (WHY[w.Reason] ? T('، چون ', ', because ') + T(...WHY[w.Reason]) : T(`، ${who} نپذیرفت`, `, ${who} said no`) + (w.Reason ? ': ' + txt(w.Reason) : ''))
    : w.Status === 'waits' ? T(`${what} منتظر تأیید ${who} است`, `${who} has to allow ${what}`)
    : off(j) ? T(`${what} ثبت شد. وقتی مک ${who} روشن شود می‌رسد`, `Saved: ${what}. It arrives once the Mac of ${who} is on`) : T(`${what} در راه است`, `On its way: ${what}`);
  return `<div class="jwish ${no ? 'no' : ''}" data-key="${w.ID}" role="status"><span>${says}.${w.Text ? `<span class="quiet jtext">${txt(w.Text)}</span>` : ''}</span>${btn(no ? T('باشه', 'OK') : T('پس بگیر', 'Take back'), 'wishforget|' + w.ID, 'quiet')}</div>`;
}).join('');
// wishBox is what a colleague wants on an own card. The agent reads none of it before the yes.
export const wishBox = (j, who) => wants(j).map(w => {
  const by = iso(esc(who(j, w.Who))), list = l => l.map(x => `<br>– ${txt(x)}`).join('');
  const says = w.Kind === 'note' ? T(`${by} برای این کار یادداشت گذاشته:`, `${by} left a note on this task:`)
    : w.Kind === 'edit' ? T(`${by} می‌خواهد متن کار این بشود:`, `${by} wants the task to say:`)
    : w.OK ? T(`${by} کار را تأیید کرده:`, `${by} approves the work:`) : T(`${by} کار را برگردانده:`, `${by} sends the work back:`);
  const has = (all, f) => (all || []).some(x => x.ID === f.ID), more = {fresh:(w.Files || []).filter(f => !has(j.Files, f)), gone:w.Files ? (j.Files || []).filter(f => !has(w.Files, f)) : []};
  // What an edit takes away stands nowhere in the new text.
  const less = w.Checks ? (j.Checks || []).map(c => c.Text).filter(x => !w.Checks.includes(x)) : [], gone = w.Kind !== 'edit' ? [] : [w.Body === '' && j.Body && T('شرح کار پاک می‌شود', 'The description is taken away'),
    less.length && T('این شرط‌ها برداشته می‌شوند: ', 'These conditions are taken away: ') + less.map(x => T(`«<bdi>${txt(x)}</bdi>»`, `“<bdi>${txt(x)}</bdi>”`)).join(T('، ', ', ')), more.gone.length && T('این پیوست‌ها برداشته می‌شوند: ', 'These attachments are taken away: ') + more.gone.map(f => T(`«<bdi>${txt(f.Name)}</bdi>»`, `“<bdi>${txt(f.Name)}</bdi>”`)).join(T('، ', ', ')), w.Urgent === false && j.Urgent && T('دیگر فوری نیست', 'It is not urgent any more')].filter(Boolean);
  const text = w.Kind === 'edit' ? [w.Title && `<b>${txt(w.Title)}</b>`, w.Body && txt(w.Body), w.Checks?.length && T('شرط تمام شدن:', 'Done when:') + list(w.Checks), w.Urgent && t('urgent')].filter(Boolean).join('<br>')
    : txt(w.Text) + (w.Failed?.length ? '<br>' + T('این شرط‌ها برآورده نشده:', 'These conditions are not met:') + list(w.Failed.map(n => j.Checks?.[n - 1]?.Text || fa(n))) : '');
  return `<div class="jask" data-key="${w.ID}"><p>${says}</p><div class="quiet jtext" dir="auto">${text}</div>${attached(more.fresh, T('در راه', 'on its way'))}${gone.map(x => `<div class="jless">− ${x}</div>`).join('')}<div class="row2" style="margin-top:10px">${btn(T('قبول', 'Accept'), `wish|${w.ID}|1`, 'pri')}${btn(T('نه', 'No'), `wish|${w.ID}|`)}</div>
    <span class="hint">${T('تا قبول نکنی، ایجنت تو آن را نمی‌بیند.', 'Your agent does not see it before you accept.')}</span></div>`;
}).join('');

// about says how a task of a colleague stands for the one who looks at it.
export function about(j, live){
  const o = owner(j), mine = !j.AskedBy, role = mine && !j.Manual && I.role[j.FromRole];
  if(!j.Direct) return T(`این کار از راه یک همکار دیگر به تو می‌رسد. فقط می‌توانی ببینی.`, 'This task reaches you through another colleague. You can only look at it.');
  if(!j.Num) return T(`اول در «ورودی» ${o} می‌نشیند. تا ${o} قبول نکند شروع نمی‌شود.`, `It goes to the inbox of ${o} first, and does not start before they accept.`);
  const says = j.State === 'inbox' ? T(`منتظر قبول ${o} است.`, `Waits until ${o} accepts it.`) : j.State === 'ready' ? T(`در صف نقش ${o}. فقط ${o} شروعش می‌کند.`, `In line at the role of ${o}. Only they start it.`)
    : j.State === 'doing' && live ? T(`ایجنت ${o} روی این کار است.`, `The agent of ${o} works on this.`) : j.State === 'waiting' && j.ForUser ? T(`این کار منتظر ${o} است.`, `This task waits for ${o}.`)
    : j.State === 'review' ? j.ForUser ? T(`کار تمام شده و ${o} باید تأییدش کند.`, `The work is finished, and ${o} has to check it.`) : !mine ? T('گزارشش آمده و در بررسی کسی است که خواسته.', 'The report is there. Whoever asked for it checks it.') : role ? T(`${o} گزارش داده و ایجنت تو باید چک کند. خودت هم می‌توانی جواب بدهی.`, `${o} has reported, and your agent has to check it. You can answer as well.`) : '' : '';
  const may = mine && ['ready', 'doing', 'waiting'].includes(j.State) ? role ? T('چون نقش تو خواسته‌اش، می‌توانی متنش را عوض یا لغوش کنی.', 'Your role asked for it, so you can change its text or cancel it.') : T('چون خودت خواسته‌ای، می‌توانی متنش را عوض یا لغوش کنی.', 'You asked for it, so you can change its text or cancel it.') : '';
  return [says, may].filter(Boolean).join(' ');
}
