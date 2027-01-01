// The dialogs and the first run. S.m holds what the user chose inside the open one.
import {D, I, S, T, t, fa, esc, txt, count, when, bytes, SEP, iso, names, KINDS, AGENTS, STORES, ARROW, kind,
  roleName, projOf, projRoles, chansOfRole, deviceName, chKind, otherEnd, endName, chTitle, chState, chBad,
  sharesOf, sharedWith, invitedTo, few, apart, reach, link, asking, near, threadOf, pending, needsMe, snoozed, sizeOf, inStore, canWipe, staying, HEX, CLIP, homesOf, homeName, sessName, finds, sender, ownRoles, inSpace} from './data.js';
import {sw, seg, lrow, tog, btn, inp, face, diff, threadBody, tokenForm, theirFace, finder, homeSelect, chanName} from './views.js';
import {C, roomName, quoted, CROSS, topicOf, ofTopic, fresh, written} from './chat.js';
import {MARKS, markName, mark} from './marks.js';
import {speechAsk, speechTitle} from './speech.js';
import {taskForm, onBoard, stopping} from './tasks.js';
import {filesOf, picSrc} from './pics.js';
import {farWay} from './way.js';
import {runBody, runFoot, runTitle} from './run.js';
import {accessWords, askWords, behind, boardAsk, boardSwitch, boardTitle, capWords, sees, shareWords, third} from './far.js';
import {screenAside, screenKeys, screenOf, screenText, screenWhose} from './screen.js';
import {picked, hits, token, offers, field, lately} from './pick.js';

// Every dialog closes with the cross at its top, Esc or a click beside it. One that does something has “Cancel” next to its button too.
const cross = () => `<button class="ico cross" data-a="close" data-tip="${T('بستن', 'Close')}" aria-label="${T('بستن', 'Close')}">${CROSS}</button>`;
const cancel = () => btn(t('cancel'), 'close');
const SOME = 6; // of every reason at first
const box = (title, body, o = {}) => `<div class="ovl ${o.top ? 'top' : ''}" data-close="1"><div class="modal ${o.cls || ''}" role="dialog" aria-modal="true" aria-label="${esc(title)}" ${o.w ? `style="width:min(${o.w}px,100%)"` : ''}>
    ${o.bare ? '' : `<div class="mtop"><h2>${txt(title)}</h2>${cross()}</div>`}${body}</div></div>`;
const ask = (title, text, yes, action, o = {}) => box(title, `<p class="quiet" style="margin-top:8px">${text}</p>${o.more || ''}<div class="row2" style="margin-top:20px">${btn(yes, action, o.bad ? 'del' : 'pri')}${cancel()}</div>`, {w:o.w || 480});
const row2 = (html, top = 20) => `<div class="row2" style="margin-top:${top}px">${html}</div>`;
const pickRow = (on, action, title, note, right = '') => `<button class="lrow ${on ? 'on' : ''}" aria-pressed="${!!on}" data-a="${action}"><span class="tickbox">${on ? '✓' : ''}</span><span class="l"><b>${title}</b><span class="path" style="direction:inherit">${note}</span></span><span class="v">${right}</span></button>`;
const none = text => `<p class="quiet" style="padding:10px 0">${text}</p>`;
const delivers = () => `<p class="note">${txt(t('notKandoo'))}</p>`;
const mbUnit = () => `<span class="v">${T('مگابایت', 'MB')}</span>`;

const sideForm = (s, cap) => `<div class="sect">${t('mySide')}</div><div class="rows">
    ${lrow(t('incoming'), T('اول از من بپرس، یا مستقیم به ایجنت بده', 'Ask me first, or hand straight to the agent'), seg([[true, t('withOk')], [false, t('direct')]], s.AskIn, 'side|AskIn'))}
    ${lrow(t('outgoing'), T('چیزی که ایجنتت می‌نویسد', 'What your agent writes'), seg([[true, t('withOk')], [false, t('auto')]], s.AskOut, 'side|AskOut'))}
    ${cap || ''}</div>${s.AskIn ? '' : delivers()}`;

export const qr = l => l.QR ? `<div style="display:flex;justify-content:center;margin-top:16px"><svg viewBox="-2 -2 ${l.Size + 4} ${l.Size + 4}" width="230" height="230" role="img" aria-label="QR" shape-rendering="crispEdges"><rect x="-2" y="-2" width="${l.Size + 4}" height="${l.Size + 4}" fill="#fff"/><path d="${l.QR}" fill="#1B1915"/></svg></div>` : '';
export const linkBox = l => `${qr(l)}
  ${row2(`<span class="link" style="white-space:nowrap;font-size:var(--t2);font-weight:500">${esc(l.Link)}</span>${btn(T('کپی', 'Copy'), 'copylink', 'pri')}`, 14)}
  <p class="hint" style="margin-top:7px">${T('یک‌بارمصرف · تا ۱۰ دقیقه معتبر · تا آن موقع کندو را باز نگه دار', 'One time · expires in 10 minutes · keep Kandoo open until then')}</p>`;

/* ---------- picking folders ---------- */
// The agent a new role starts with, and the config folder it was used with.
export const first = f => Object.keys(AGENTS).find(a => f.use.includes(a));
export const homeOf = f => f.home?.[first(f)] ?? f.Homes?.[first(f)]?.[0] ?? '';
export function folders(m){
  if(!m.folders) return `<p class="wait" style="margin-top:14px">${T('در حال پیدا کردن پوشه‌هایی که ایجنت‌ها در آن‌ها کار کرده‌اند', 'Looking for folders your agents worked in')}</p>`;
  const all = m.folders.filter(f => f.added || f.Agents.includes(m.agent)), homes = f => f.Homes?.[m.agent] || [];
  const list = all.filter(f => finds(m.q, f.name, f.Path, ...homes(f).map(h => homeName(m.agent, h))));
  return `<div class="row2" style="margin-top:12px">${seg(Object.keys(AGENTS).map(a => [a, `<bdi>${AGENTS[a]}</bdi>`]), m.agent, 'm|agent')}
      <span style="margin-inline-start:auto">${btn(T('افزودن پوشهٔ دستی', 'Add a folder by hand'), 'pickfolder', 'quiet')}</span></div>
    ${finder(all.length, m.q, 'mq', homesOf(m.agent).length ? T('جستجو در نام، مسیر یا نام Claude', 'Search by name, path or Claude') : T('جستجو در نام یا مسیر پوشه', 'Search by name or path'))}
    ${m.agent === 'claude' ? `<div class="rows" style="margin-top:6px">${tog(T('Claude کارت نقش را بنویسد', 'Let Claude write the role card'), !m.nocard, 'm|nocard|' + (m.nocard ? '' : 1), t('cardWriteNote'))}</div>` : ''}
    <div class="rows" style="margin-top:10px;max-height:380px;overflow:auto">${list.map(f => {
      const i = m.folders.indexOf(f), name = f.Path.split('/').pop();
      return pickRow(f.on, 'folder|' + i, `<bdi>${esc(name)}</bdi>`, `<bdi>${esc(f.Path)}</bdi>`, f.Agents.map(a => f.Homes?.[a] && homesOf(a).length ? `<bdi>${AGENTS[a]}</bdi> · ` + f.Homes[a].map(h => `<bdi>${esc(homeName(a, h))}</bdi>`).join(SEP()) : `<bdi>${AGENTS[a]}</bdi>`).join(SEP())) + (f.on ? `<div class="pick2">
        <label>${t('role')}<input id="f-role-${i}" class="field" value="${esc(f.name ?? name)}" data-folder="${i}" autocomplete="off"></label>
        ${homesOf(first(f)).length ? `<label>${t('whichHome')}${homeSelect('f-home-' + i, first(f), homeOf(f), `data-change="folderHome" data-folder="${i}"`)}</label>` : '<span></span>'}
        <span class="row2"><span class="hint">${t('agents')}</span>${Object.keys(AGENTS).map(a => `<button class="chip ${f.use.includes(a) ? 'on' : ''}" aria-pressed="${f.use.includes(a)}" data-a="folderagent|${i}|${a}"><bdi>${AGENTS[a]}</bdi></button>`).join('')}</span></div>` : '');
    }).join('') || none(all.length ? t('noHit') : T('چیزی پیدا نشد. یک پوشه را دستی اضافه کن.', 'Nothing found. Add a folder by hand.'))}</div>`;
}

/* ---------- first run ---------- */
export function onboarding(){
  const m = S.ob, n = D.Net, picked = (m.folders || []).filter(f => f.on).length;
  const skipped = i => m.step > i && ({1:!n.Running, 3:!D.Projects.length, 4:!D.Roles.length}[i] || false), done = i => m.step > i && !skipped(i);
  const step = (i, name, note) => `<div class="step"><b class="${done(i) ? 'ok' : m.step === i ? 'now' : ''}">${done(i) ? '✓' : fa(i)}</b><span><span class="d">${name}</span><span class="m">${note}</span></span></div>`;
  const now = i => skipped(i) ? T('برای بعد', 'Later') : m.step > i ? T('انجام شد', 'Done') : m.step === i ? T('همین حالا', 'Now') : T('قدم بعد', 'Next');
  const head = (title, sub) => `<div class="head" style="padding-top:0"><h1>${title}</h1><p class="sub">${sub}</p></div>`;
  let main;
  if(m.step === 1) main = head(T('اول به Tailscale وارد شو', 'First, sign in to Tailscale'), T('کندو سرور ندارد. دو کندو مستقیم و رمزشده با هم حرف می‌زنند و Tailscale راه را بین آن‌ها باز می‌کند. نام و عکست هم از همان‌جا می‌آید.', 'Kandoo has no server. Two Kandoos talk directly and encrypted, and Tailscale opens the way between them. Your name and picture come from there too.')) +
    (n.Running ? `<p class="quiet">${T('وارد شدی: ', 'Signed in: ')}<bdi>${esc(n.Name)}</bdi></p>${row2(btn(T('ادامه', 'Continue'), 'ob|2', 'pri'))}`
    : n.Login ? row2(btn(T('ورود در مرورگر', 'Sign in with the browser'), 'login', 'pri') + btn(T('فعلاً بدون آن', 'Without it for now'), 'ob|2', 'quiet')) + `<p class="hint" style="margin-top:12px">${T('بدون Tailscale هم کانال بین پروژه‌های خودت روی همین مک کار می‌کند. هر وقت خواستی از تنظیمات وارد شو.', 'Channels between your own projects on this Mac work without Tailscale. Sign in from the settings whenever you want.')}</p>`
    : `<p class="wait">${n.Approval ? T('مدیر شبکه باید این دستگاه را تأیید کند', 'The admin of the network has to approve this device') : n.Error ? esc(n.Error) : T('در حال آماده شدن', 'Getting ready')}</p>${row2(btn(T('فعلاً بدون آن', 'Without it for now'), 'ob|2', 'quiet'))}`)
    + `<div class="sect">${T('کندو را روی دستگاه دیگری داری؟', 'Do you have Kandoo on another device?')}</div>${row2(btn(T('این مک را به آن وصل کن', 'Join this Mac to it'), 'open|join'), 6)}`;
  else if(m.step === 2) main = head(T('تو را به چه نامی بشناسند؟', 'What should people call you?'), T('این نام را کسی می‌بیند که با او کانال داری.', 'Whoever has a channel with you sees this name.')) +
    `<div class="row2">${face(D.Me, true)}${inp('ob-name', D.Me.Name, {w:'260px', label:t('nameLbl')})}</div>${row2(btn(T('ادامه', 'Continue'), 'obname', 'pri') + btn(T('قبلی', 'Back'), 'ob|1', 'quiet'))}`;
  else if(m.step === 3) main = head(T('اولین پروژه‌ات چیست؟', 'What is your first project?'), T('پروژه‌هایی که به هم ربط دارند در یک فضای کاری کنار هم می‌نشینند. حالا فقط نامشان را بگو، نقش‌ها در قدم بعد می‌آیند.', 'Projects that belong together sit in one workspace. Only name them now, the roles come next.')) +
    `<div class="rows">${lrow(t('wsName'), '', inp('ob-ws', '', {ph:T('مثلاً فروشگاه آنلاین', 'Online store, for example'), label:t('wsName')}))}${lrow(t('projName'), '', inp('ob-proj', '', {ph:T('مثلاً وب‌سایت', 'Website, for example'), label:t('projName')}))}</div>` +
    row2(btn(T('ادامه', 'Continue'), 'obproj', 'pri') + btn(t('skip'), 'ob|5', 'quiet'), 22) + `<div class="sect">${T('همکارت چیزی با تو به اشتراک گذاشته؟', 'Did a colleague share something with you?')}</div>${row2(btn(T('لینک دعوت دارم', 'I have an invite'), 'obdone|invite'), 6)}`;
  else if(m.step === 4) main = head(T('کدام پوشه‌ها در این پروژه نقش بگیرند؟', 'Which folders get a role in this project?'), T('هر پوشه‌ای که تیک بخورد یک نقش می‌شود و MCP و hook و اسکیل کندو خودکار برایش نصب می‌شود.', 'Every folder you tick becomes a role, and Kandoo installs its MCP, hook and skill there.')) +
    folders(m) + row2(btn(t('continueWith', fa(picked)), 'obroles', 'pri', picked ? '' : 'disabled') + btn(t('skip'), 'ob|5', 'quiet'), 22);
  else main = head(t('firstChannel'), T('کانال یک لولهٔ دوطرفه بین یکی از نقش‌های تو و یک نقش دیگر است، مال خودت یا همکارت.', 'A channel is a pipe between one of your roles and another role, your own or a colleague’s.')) + delivers() +
    row2((D.roles.length ? btn(t('newChannel'), 'obdone|wiz', 'pri') + btn(T('لینک دعوت دارم', 'I have an invite'), 'obdone|invite') : '') + btn(T('تمام', 'Finish'), 'obdone', D.roles.length ? 'quiet' : 'pri'), 22);
  return `<div class="ob"><div class="obin"><div class="obside"><div class="row2" style="gap:7px;color:var(--accent)">${HEX}<b style="font-size:19px;color:var(--ink)">${t('brand')}</b></div>
      ${step(1, '<bdi>Tailscale</bdi>', now(1))}${step(2, t('profile'), esc(D.Me.Name) || now(2))}${step(3, T('فضای کاری و پروژه', 'Workspace and project'), now(3))}${step(4, T('نقش‌ها', 'Roles'), now(4))}${step(5, t('firstChannel'), now(5))}</div>
    <div class="obmain">${main}</div></div></div>`;
}

/* ---------- an invite link: how the other one gets here ---------- */
const needToken = m => !m.here && !D.Net.Token;
const reachForm = m => `<div class="rows">${tog(T('طرف مقابل از قبل به این کندو راه دارد', 'They can reach this Kandoo already'), m.here, 'm|here|' + (m.here ? '' : 1), T('یعنی هر دو در یک شبکهٔ Tailscale هستید، یا قبلاً با هم کانال یا اشتراک داشته‌اید. آن وقت اشتراک دستگاه لازم نیست.', 'Both of you are in one Tailscale network, or you had a channel or a share before. Then no device has to be shared.'))}</div>` +
  (D.Net.Running ? '' : `<p class="errbox" style="margin-top:10px">${T('کندو به Tailscale وصل نیست. اول از تنظیمات وارد شو.', 'Kandoo is not connected to Tailscale. Sign in from the settings first.')} ${btn(t('connTs'), 'prefs|conn|ts', 'quiet')}</p>`) +
  (needToken(m) ? `<div class="note">${T('برای ساختن دعوت یک بار توکن Tailscale لازم است. از صفحهٔ توکن‌ها یک Access token بساز و اینجا بگذار.', 'To make an invite, Kandoo needs a Tailscale token once. Make an access token on the token page and put it here.')}</div>${tokenForm()}` : '');
const canInvite = m => !needToken(m) && D.Net.Running;
const linkBtn = (m, action) => btn(T('ساختن لینک دعوت', 'Make the invite link'), action, 'pri', canInvite(m) ? '' : 'disabled');

/* ---------- sharing with a colleague ---------- */
function share(m){
  const x = I.ws[m.id] || I.proj[m.id];
  if(!x) return '';
  const ws = !!I.ws[m.id], name = esc(x.Name), all = sharesOf(x.ID), sent = invitedTo(x.ID);
  const what = ws ? T(`همکارت فضای کاری «${name}» و پروژه‌هایش را بدون نقش می‌گیرد و نقش خودش را اضافه می‌کند. پروژه‌هایی که هر کدام از شما بعداً بسازد هم برای دیگری می‌آید.`, `Your colleague gets the workspace “${name}” and its projects without a role, and adds their own. Projects that either of you adds later reach the other one too.`)
    : T(`همکارت پروژهٔ «${name}» را بدون نقش می‌گیرد و نقش خودش را در آن اضافه می‌کند.`, `Your colleague gets the project “${name}” without a role, and adds their own to it.`);
  return box(T('اشتراک ', 'Share ') + x.Name, `<p class="quiet" style="margin-top:8px">${what}</p>
    <p class="hint" style="margin-top:8px">${T('هر دو نام و کارت نقش‌های هم و تختهٔ کارها را می‌بینید: ', 'You see the names and cards of each other’s roles and one board of tasks: ')}${sees()} ${T('هر کانالی قبول صاحب نقش را می‌خواهد.', 'Every channel needs the yes of the one who owns the role.')} ${third(ws)}</p>
    ${m.way === 'link' ? shareLink(m) : m.way === 'who' ? shareWho(m, all, sent, ws) : shareTo(m, all, sent)}`);
}

const back = row => row2(btn(T('برگشت', 'Back'), 'shareway|', 'quiet') + row);
const shareLink = m => `<div class="sect">${T('لینک دعوت', 'Invite link')}</div>` + (m.link ? `<p class="hint">${T('این لینک را برایش بفرست تا در کندوی خودش باز کند. هر لینک برای یک نفر است.', 'Send them this link to open in their own Kandoo. One link is for one person.')}</p>${linkBox(m.link)}<p class="wait" style="margin-top:12px">${T('منتظر قبول کردن طرف مقابل', 'Waiting for them to accept')}</p>${back('')}`
  : reachForm(m) + back(linkBtn(m, 'mkshare')));

// Those this Kandoo is connected with are found by name: there can be very many.
function shareTo(m, all, sent){
  const gone = [...all, ...sent].map(x => x.PeerID), g = {key:'to', all:lately(D.Peers.filter(p => !p.Blocked && !gone.includes(p.ID)).map(p => ({ID:p.ID, Name:p.Name, Mail:p.Email})), j => j.PeerID || j.AskedBy)};
  const to = picked(g), found = hits(g).length, q = S.pickQ.trim(), old = to.filter(p => D.OldPeers.includes(p.ID)), left = g.all.length - to.length;
  const says = m.bad && !to.length ? T('اول یک نفر را انتخاب کن.', 'Choose somebody first.') : q ? !found ? T('کسی با این نام پیدا نشد. با لینک دعوتش کن.', 'Nobody by that name. Invite them with a link.') : found > OFFER ? T(`${fa(found)} نفر پیدا شد، بیشتر بنویس.`, `${found} people found, type more.`) : ''
    : left > OFFER ? T(`از ${fa(g.all.length)} نفری که با آن‌ها وصل هستی. برای بقیه نام را بنویس.`, `Out of ${g.all.length} people you are connected with. Type a name for the others.`) : '';
  const known = [all.length ? T('الان با ', 'Shared with ') + few(names1(all)) + T(' مشترک است.', '.') : '', sent.length ? T('منتظر جواب ', 'Waiting for ') + few(names1(sent)) + '.' : ''].filter(Boolean).join(' ');
  const link = btn(T('لینک دعوت برای آدم تازه', 'Invite link for somebody new'), 'shareway|link', g.all.length ? 'quiet' : 'pri');
  return `<div class="sect">${T('با چه کسی؟', 'With whom?')}</div>
    ${g.all.length ? `<div class="tofield">${to.map(p => token('to', p)).join('')}${field('sh-to', to.length ? '' : T('نام یا ایمیل همکار', 'Name or email of a colleague'), 'to', T('نام یا ایمیل همکار', 'Name or email of a colleague'))}</div>
      <div class="chips tooffer">${offers(g, OFFER)}</div><p class="hint" role="status" ${m.bad && !to.length ? 'style="color:var(--bad)"' : ''}>${says}</p>
      ${old.length ? `<p class="errbox" style="margin-top:8px">${T(`کندوی ${few(old.map(p => p.Name))} قدیمی است و دعوت بدون لینک را نمی‌شناسد. باید به‌روز شود، یا با لینک دعوتش کن.`, `The Kandoo of ${few(old.map(p => p.Name))} is too old for an invite without a link. It needs an update, or invite them with a link.`)}</p>` : ''}
      ${row2(btn(to.length > 1 ? T(`فرستادن دعوت برای ${fa(to.length)} نفر`, `Send the invite to ${to.length} people`) : T('فرستادن دعوت', 'Send the invite'), 'offershare', 'pri', old.length ? 'disabled' : '') + cancel() + link, 14)}`
    : `<p class="quiet">${known ? T('با همهٔ کسانی که با آن‌ها وصل هستی مشترک است یا دعوت شده‌اند.', 'Everybody you are connected with has it or is invited.') : T('هنوز با کسی وصل نیستی. اولین بار با لینک دعوت کن.', 'You are not connected with anybody yet. The first time takes a link.')}</p>${row2(link, 14)}`}
    ${known ? `<div class="row2 toknown"><span class="hint">${known}</span>${btn(T('مدیریت', 'Manage'), 'shareway|who', 'quiet')}</div>` : ''}`;
}
const OFFER = 4, names1 = list => list.map(x => I.peer[x.PeerID]?.Name || '?');

function shareWho(m, all, sent, ws){
  const fit = x => fits(m.q, I.peer[x.PeerID]?.Name || '');
  const row = (x, note, action, more = '') => `<div class="lrow">${face(I.peer[x.PeerID])}<span class="l"><b><bdi>${esc(I.peer[x.PeerID]?.Name || '?')}</bdi></b><span class="path" style="direction:inherit">${note}</span></span>${action}</div>${more}`;
  const rows = sent.filter(fit).map(v => row(v, T('منتظر جواب', 'No answer yet'), btn(T('پس گرفتن', 'Take back'), 'unoffer|' + v.ID, 'quiet')))
    .concat(all.filter(fit).map(s => row(s, txt(chState(s)) + (!ws && s.WorkspaceID ? SEP() + T('با همهٔ فضای کاری', 'with the whole workspace') : ''), btn(T('پایان اشتراک', 'Stop sharing'), 'open|endshare|' + s.ID, 'quiet'), boardSwitch(s))));
  return `<div class="sect">${T('مشترک با', 'Shared with')}</div>${finder(all.length + sent.length > 5 ? 2 : 0, m.q, 'mq', T('جستجو در نام‌ها', 'Search the names'))}
    <div class="rows towho">${rows.join('') || none(all.length + sent.length ? t('noHit') : T('با کسی مشترک نیست.', 'Not shared with anybody.'))}</div>${back('')}`;
}

// sharein is the invite of a colleague.
function sharein(m){
  const v = D.Invites.find(v => v.ID === m.id && !v.Here && v.Status === 'asked'), p = v && I.peer[v.PeerID];
  if(!v) return '';
  const who = iso(esc(p?.Name || '?'));
  return box(T('دعوت به اشتراک', 'Invite to share'), `<div class="row2" style="gap:11px;margin-top:12px">${face(p, true)}<div style="font-weight:600">${who}</div></div>
    ${shareWords(v)}
    ${row2(btn(T('قبول', 'Accept'), 'answershare|1', 'pri') + btn(t('reject'), 'answershare|'), 22)}`);
}

function remote(m){
  const r = I.remote[m.id];
  if(!r) return '';
  const who = esc(I.peer[r.peer]?.Name || '?'), first = x => (x.ProjectID === r.project) * 2 + near(x, r.RoleID), mine = asking(r.RoleID).sort((a, b) => first(b) - first(a));
  const row = x => { const l = link(x.ID, r.RoleID);
    const [state, action] = l.chan ? [t('chanOpen'), btn(t('open'), 'gochan|' + l.chan.ID, 'quiet')] : !l.ask ? ['', btn(t('askChan'), `asknew|${x.ID}|${r.RoleID}`)]
      : l.ask.Here ? [t('askWait'), btn(T('پس گرفتن', 'Take back'), 'askcancel|' + l.ask.ID, 'quiet')] : [T('از تو کانال خواسته', 'Asks you for a channel'), btn(T('دیدن', 'Look'), 'open|askin|' + l.ask.ID, 'pri')];
    return lrow(`<b>${esc(x.Name)}</b>`, [x.ProjectID === r.project ? '' : iso(esc(projOf(x.ID)?.Name)), near(x, r.RoleID) ? '' : T(`با ${who} مشترک نیست`, `not shared with ${who}`), state].filter(Boolean).join(' · '), action); };
  const board = r.shares.some(s => s.TheirBoard === 'on'), alone = apart(r.project).includes(r), task = cls => btn(T('کار جدید برای این نقش', 'New task for this role'), `newtask|${r.project}|${r.RoleID}`, cls);
  return box(r.Role, `<p class="hint" style="margin-top:8px">${T('نقش ' + who + ' در پروژهٔ ', 'A role of ' + who + ' in ')}${iso(esc(I.proj[r.project]?.Name))}</p>
    ${alone ? row2(btn(T('پیام به این نقش', 'Message to this role'), 'write|' + r.RoleID, 'pri') + (board ? task('') : ''), 14) + `<p class="hint" style="margin-top:8px">${T('تو در این پروژه نقشی نداری. پیام از طرف خودت می‌رود.', 'You have no role in this project. The message goes out in your own name.')}</p>` : ''}
    ${board ? `<div class="row2" style="justify-content:space-between;margin-top:12px"><h3 style="font-size:var(--t3);font-weight:600">${t('tasks')}</h3>${alone ? '' : task('pri')}</div>${farWay(r)}` : ''}
    <div class="sect">${t('theirCard')}</div><p class="quiet body" dir="auto">${esc(r.Card) || T('هنوز ننوشته', 'Not written yet')}</p>
    <div class="sect">${T('از طرف کدام نقش تو؟', 'From which of your roles?')}</div>
    ${mine.length ? `<div class="rows">${mine.map(row).join('')}</div><p class="hint" style="margin-top:8px">${T('کانال وقتی باز می‌شود که ' + who + ' قبول کند.', 'The channel opens once ' + who + ' accepts.')}${mine.every(x => near(x, r.RoleID)) ? '' : ' ' + T(`از پروژه‌ای که مشترک نیست، ${who} فقط نام پروژه و نام و کارت همان نقش را می‌بیند.`, `Of a project that is not shared, ${who} sees only its name, and the name and card of that role.`)}</p>` : none(T('هنوز نقشی نداری.', 'You have no role yet.')) + row2(btn(t('addRole'), 'open|addroles|' + r.project, 'pri'), 4)}`);
}

function askin(m){
  const a = D.asks.find(a => a.ID === m.id), r = I.remote[a?.RemoteID];
  if(!a) return '';
  const who = esc(I.peer[r.peer]?.Name || '?');
  return box(t('askChan'), `<div class="row2" style="gap:11px;margin-top:12px">${face(I.peer[r.peer], true)}<div><div style="font-weight:600">${who}</div><div class="hint">${T('در پروژهٔ ', 'In ')}${iso(esc(I.proj[r.project]?.Name || r.Project))}${r.shares.length ? '' : ' · ' + T('با تو مشترک نیست', 'not shared with you')}</div></div></div>
    <p class="quiet" style="margin-top:12px">${askWords(a)}</p>
    <div class="sect">${t('theirCard')}</div><p class="quiet body" dir="auto">${esc(r.Card) || T('هنوز ننوشته', 'Not written yet')}</p>
    ${m.side ? sideForm(m.side) : ''}${row2(btn(t('accept'), 'askyes', 'pri', m.side ? '' : 'disabled') + btn(t('reject'), 'askno'), 22)}`);
}

/* ---------- a new channel ---------- */
// The user picks an own role, then who it talks to. Kandoo knows by itself how the two get a channel.
const roleRow = (on, action, pic, name, note, right = '') => `<button class="lrow ${on ? 'on' : ''}" aria-pressed="${!!on}" data-a="${action}">${pic}<span class="l"><b><bdi>${esc(name)}</bdi></b><span class="path" style="direction:inherit">${note}</span></span><span class="v">${right}${on ? ' ✓' : ''}</span></button>`;
const fits = (q, ...texts) => (q || '').trim().split(/\s+/).every(w => finds(w, ...texts));
const caret = on => `<span class="caret" aria-hidden="true">${on ? '▾' : T('◂', '▸')}</span>`;

function newChannel(m){
  const r = I.role[m.role], c = I.chan[m.done];
  const page = (body, foot) => box(t('newChannel'), body + (foot ? row2(foot, 14) : ''));
  if(m.done) return page(`<p style="font-weight:600;margin-top:14px">${T('کانال ساخته شد', 'The channel is open')}</p><p class="quiet">${esc(c ? chTitle(c) : '')}</p>`,
    btn(t('newMsg'), 'compose|' + m.done, 'pri') + btn(t('chanPrefs'), 'chanprefs|' + m.done));
  if(m.link) return page(`<p class="quiet" style="margin-top:8px">${T('این لینک را بفرست. طرف مقابل آن را در کندوی خودش باز می‌کند، کارت نقش تو را می‌بیند و نقش خودش را انتخاب می‌کند.', 'Send this link. The other person opens it in their own Kandoo, sees your role card and picks their role.')}</p>
    ${linkBox(m.link)}<p class="wait" style="margin-top:12px">${T('منتظر قبول کردن طرف مقابل', 'Waiting for them to accept')}</p>${D.Test ? `<p class="hint" style="margin-top:6px;color:var(--accent-ink)">${t('testChanNote')}</p>` : ''}`);
  const list = rows => `<div class="rows picklist ${m.to === 'link' ? 'less' : ''}">${rows}</div>`;
  if(!r){
    const far = x => !m.near.includes(x.ProjectID), mine = [...D.roles].sort((a, b) => far(a) - far(b));
    return page(`<div class="sect">${T('کدام نقش من؟', 'Which of my roles?')}</div>${mine.length ? finder(2, m.q, 'mq', T('جستجو در نقش‌های خودم', 'Search my roles')) : ''}
      ${list(mine.filter(x => fits(m.q, x.Name, projOf(x.ID)?.Name, x.Folder)).map(x => roleRow(false, 'wizrole|' + x.ID, mark(x), x.Name, esc(names(projOf(x.ID)?.Name, x.DeviceID && deviceName(x.DeviceID))))).join('')
        || none(mine.length ? t('noHit') : T('هنوز نقشی نداری. اول در یک پروژه نقش خودت را بساز.', 'You have no role yet. Add yours to a project first.')))}`);
  }
  const all = reach(r.ID), who = x => x.role ? T('نقش خودت', 'Your own role') : T('نقش ', 'Role of ') + iso(esc(I.peer[x.peer]?.Name || '?'));
  const state = x => x.chan ? T('کانال دارد', 'Has a channel') : !x.ask ? '' : x.ask.Here ? t('askWait') : T('از تو کانال خواسته', 'Asks you for a channel');
  const row = (x, far) => roleRow(m.to === x.id, 'm|to|' + x.id, x.role ? mark(x.role) : theirFace(x.peer, x.look), x.name, who(x) + (far ? ' · ' + iso(esc(x.project)) : ''), state(x));
  const places = Object.values(all.reduce((o, x) => ((o[x.place] ||= []).push(x), o), {})).map(xs => xs.sort((a, b) => !!a.chan - !!b.chan));
  const order = xs => D.Projects.indexOf(I.proj[xs[0].place]) >>> 0; // one that is not here comes last
  const here = places.find(xs => xs[0].place === r.ProjectID), others = places.filter(xs => xs !== here).sort((a, b) => order(a) - order(b));
  const cap = text => `<div class="cap">${text}</div>`;
  const found = all.filter(x => fits(m.q, x.name, x.project, x.role ? T('خودت', 'own') : I.peer[x.peer]?.Name));
  const rows = m.q?.trim() ? found.map(x => row(x, true)).join('') || none(t('noHit'))
    : (here ? cap(T('همین پروژه، ', 'This project, ') + iso(esc(here[0].project))) + here.map(x => row(x)).join('') : '')
      + (others.length ? cap(T('پروژه‌های دیگر', 'Other projects')) + others.map(xs => { const {place, project} = xs[0], on = m.open === place;
        return `<button class="lrow" data-a="wizopen|${place}" aria-expanded="${on}">${I.proj[place] ? mark(I.proj[place]) : face({Name:project})}<span class="l"><b><bdi>${esc(project)}</bdi></b></span><span class="v">${count(xs.length, 'نقش', xs.length === 1 ? 'role' : 'roles')} ${caret(on)}</span></button>${on ? `<div class="inner" data-key="in ${place}">${xs.map(x => row(x)).join('')}</div>` : ''}`; }).join('') : '')
      || none(T('هنوز نقش دیگری نیست که بشود به آن وصل شد.', 'There is no other role to connect to yet.'));
  const x = all.find(x => x.id === m.to), link = m.to === 'link', name = n => `<b><bdi>${esc(n)}</bdi></b>`;
  const says = link ? T('لینک را می‌فرستی و او نقش خودش را انتخاب می‌کند.', 'You send the link and they pick their role.')
    : !x ? T('هنوز طرف مقابل را انتخاب نکرده‌ای.', 'Nobody is picked yet.')
    : `${name(r.Name)} ${T('با', 'with')} ${name(x.name)} ${T('در', 'in')} <bdi>${esc(x.project)}</bdi><br>` + (x.chan ? T('از قبل کانال دارند.', 'They have a channel already.')
      : x.ask ? x.ask.Here ? T('درخواست تو رفته و منتظر قبول اوست.', 'Your request is out and waits for their yes.') : T('او از تو کانال خواسته و منتظر جواب توست.', 'They asked you for a channel and wait for your answer.')
      : x.role ? T('همین لحظه باز می‌شود.', 'It opens right away.') : T(`با قبول ${iso(esc(I.peer[x.peer]?.Name || '?'))} باز می‌شود.`, `It opens once ${iso(esc(I.peer[x.peer]?.Name || '?'))} accepts.`)
        + (near(r, x.id) ? '' : ' ' + T('نام پروژه و کارت این نقش را می‌بیند.', 'They see the name of the project and the card of your role.')));
  const [label, cls] = link ? [T('ساختن لینک', 'Make the link'), 'pri'] : x?.chan ? [t('newMsg'), 'pri'] : x?.ask ? x.ask.Here ? [T('پس گرفتن درخواست', 'Take it back'), ''] : [T('دیدن درخواست', 'See the request'), 'pri'] : [T('وصل کن', 'Connect'), 'pri'];
  return page(`<div class="row2" style="margin-top:12px"><span class="hint">${T('نقش من', 'My role')}</span>${mark(r)}<b><bdi>${esc(r.Name)}</bdi></b><span class="hint"><bdi>${esc(projOf(r.ID)?.Name)}</bdi></span>${D.roles.length > 1 ? btn(T('عوض کردن', 'Change'), 'wizrole|', 'quiet') : ''}</div>
    <div class="sect">${T('به کی وصل شود؟', 'Who should it talk to?')}</div>${finder(2, m.q, 'mq', T('جستجوی نقش، پروژه یا آدم', 'Search a role, project or person'))}${list(rows)}
    ${r.DeviceID ? '' : `<div class="rows" style="border-top:1px solid var(--line);padding-top:4px">${roleRow(link, 'm|to|link', '<span class="av" aria-hidden="true">＋</span>', T('کسی که در این فهرست نیست', 'Somebody who is not in this list'), T('با لینک دعوت', 'With an invite link'))}</div>${link ? reachForm(m) : ''}`}`,
    `<span class="l hint" role="status" style="flex:1;min-width:0;min-height:3.8em;align-content:center">${says}</span>${btn(label, 'wizgo', cls, link ? canInvite(m) ? '' : 'disabled' : x ? '' : 'disabled')}${cancel()}`);
}

const spaceInvite = v => { const ws = v.Space.n, list = v.Space.l.map(n => iso(esc(n))).join(SEP());
  return `<h1 style="font-size:22px;margin-top:14px">${ws ? T(`${esc(v.Name)} یک فضای کاری را با تو به اشتراک گذاشته`, `${esc(v.Name)} shares a workspace with you`) : T(`${esc(v.Name)} یک پروژه را با تو به اشتراک گذاشته`, `${esc(v.Name)} shares a project with you`)}</h1>
    <p class="quiet" style="margin-top:6px">${T('در کندوی تو هم ساخته می‌شود، بدون نقش. بعد نقش خودت را در پروژه اضافه می‌کنی. هر دو در این پروژه‌ها نام و کارت نقش‌ها و کارهای هم را روی یک تخته می‌بینید: ', 'It is created in your Kandoo too, without a role. You add your own to the project afterwards. In these projects the two of you see the names and cards of each other’s roles, and each other’s tasks on one board: ')}${sees()} ${third(ws)}</p>
    <div class="rows" style="margin-top:14px">${ws ? lrow(T('فضای کاری', 'Workspace'), '', `<span class="v">${esc(ws)}</span>`) : ''}${lrow(ws ? T('پروژه‌ها', 'Projects') : t('project'), '', `<span class="v">${list || T('هنوز ندارد', 'None yet')}</span>`)}</div>`; };
function invite(m){
  const v = m.info;
  if(!v) return box(t('invite'), `<p class="quiet" style="margin-top:8px">${T('لینک دعوتی را که گرفته‌ای اینجا بگذار. با kandoo://invite شروع می‌شود.', 'Paste the invite link you were given. It starts with kandoo://invite.')}</p>
    <input id="i-link" class="field ltr" style="max-width:100%;margin-top:14px" value="${esc(m.link || '')}" autocomplete="off" aria-label="${t('invite')}">${row2(btn(T('ادامه', 'Continue'), 'readinvite', 'pri') + cancel())}`);
  const bad = v.Own ? T('این دعوت را خودت ساخته‌ای. باید همکارت بازش کند.', 'You made this invite yourself. Your colleague has to open it.')
    : v.Expired ? T('وقت این دعوت تمام شده. یک لینک تازه بگیر.', 'This invite has expired. Ask for a new link.') : v.Blocked ? T('این شخص را مسدود کرده‌ای.', 'You blocked this person.')
    : v.Test !== D.Test ? (v.Test ? T('این دعوت مال حالت آزمایشی است. اول آن را از تنظیمات روشن کن.', 'This invite is for the test mode. Turn it on in the settings first.') : T('این دعوت واقعی است و حالا در حالت آزمایشی هستی.', 'This is a real invite and you are in test mode.'))
    : !D.Net.Running ? T('کندو به Tailscale وصل نیست. اول از تنظیمات وارد شو.', 'Kandoo is not connected to Tailscale. Sign in from the settings first.') : '';
  return box(t('invite'), `<div class="row2" style="justify-content:space-between"><div class="row2" style="gap:11px">${face({Name:v.Name}, true)}<div><div style="font-weight:600">${esc(v.Name)}</div><div class="hint">${v.Known ? T('از قبل با او در ارتباطی', 'You are in touch with them already') : T('اولین ارتباطت با اوست. مطمئن شو لینک را خودش فرستاده.', 'This is your first contact. Make sure they sent the link themselves.')}</div></div></div>${cross()}</div>
    ${v.Space ? spaceInvite(v) + (bad ? `<p class="errbox" style="margin-top:16px">${bad}</p>` : '') : `<h1 style="font-size:22px;margin-top:14px">${t('inviteFrom', esc(v.Name))}</h1>
    <p class="quiet" style="margin-top:6px">${T('با قبول کردن، یک کانال دوطرفه ساخته می‌شود. تا قبول نکنی هیچ پیامی رد و بدل نمی‌شود.', 'Accepting opens a two way channel. Nothing is sent until you say so.')}</p>
    <div class="sect">${t('theirSide')}</div><div class="rows">${lrow(t('project'), '', `<span class="v">${esc(v.Role.Project)}</span>`)}${lrow(t('role'), '', `<span class="v">${esc(v.Role.Role)}</span>`)}${lrow(t('fileCap'), '', `<span class="v">${fa(v.FileCapMB)}</span>${mbUnit()}`)}</div>
    <div class="sect">${t('theirCard')}</div><p class="quiet body" dir="auto">${esc(v.Role.Card) || T('هنوز ننوشته', 'Not written yet')}</p>
    ${bad ? `<p class="errbox" style="margin-top:16px">${bad}</p>` : `<div class="sect">${t('pickMyRole')}</div><p class="hint">${t('pickMyRoleNote')}</p>
    ${find(m, D.roles.filter(r => !r.DeviceID))}<div class="rows">${D.roles.filter(r => !r.DeviceID && roleHit(m, r)).map(r => roleRow(r, m.role === r.ID, 'inviterole|' + r.ID)).join('') || none(m.q ? t('noHit') : T('اول یک پروژه بساز و نقش خودت را در آن اضافه کن.', 'Create a project and a role in it first.'))}</div>${m.side ? sideForm(m.side) : ''}`}`}
    ${m.waiting ? `<p class="wait" style="margin-top:18px">${T('در حال وصل شدن به کندوی او. اگر صفحهٔ Tailscale در مرورگر باز شد، آن‌جا هم اشتراک را قبول کن.', 'Connecting to their Kandoo. If a Tailscale page opened in the browser, accept the share there too.')}</p>` : ''}
    ${row2(btn(v.Space ? T('قبول', 'Accept') : t('accept'), 'acceptinvite', 'pri', bad || !v.Space && !m.role || m.waiting ? 'disabled' : '') + btn(t('decline'), 'close'), 22)}`, {bare:true});
}

/* ---------- a channel ---------- */
function chanPrefs(m){
  const c = I.chan[m.id];
  if(!c) return '';
  const s = c.Sides.find(x => x.RoleID === m.role) || c.Sides[0], peer = I.peer[c.PeerID], held = snoozed('channel:' + c.ID);
  const num = (k, l, n) => lrow(l, n, inp('ch-' + k, fa(s[k]), {save:'side|' + k, cls:'num', label:l}));
  return box(chTitle(c, projOf(s.RoleID)?.ID), `
    <p class="${chBad(c) ? 'errbox' : 'hint'}" style="margin-top:10px">${txt(chState(c))}</p>
    ${c.AccessNew ? `<div class="note">${accessWords(c)}${row2(btn(t('approveShort'), 'access|1', 'pri') + btn(t('reject'), 'access|', 'quiet'), 8)}</div>` : ''}
    ${c.CapAskedMB && !c.CapAskedHere ? `<div class="note">${capWords(c)}${row2(btn(t('approveShort'), 'capanswer|1', 'pri') + btn(t('reject'), 'capanswer|', 'quiet'), 8)}</div>` : ''}
    ${c.Sides.length > 1 ? `<div class="sect">${T('تنظیم کدام سر؟', 'Which end?')}</div>${seg(c.Sides.map(x => [x.RoleID, esc(roleName(x.RoleID))]), s.RoleID, 'm|role')}` : ''}
    ${c.PeerID && c.Remote.Card ? `<div class="sect">${t('theirCard')}</div><p class="quiet body" dir="auto">${esc(c.Remote.Card)}</p>` : ''}
    <div class="sect">${t('incoming')}</div><div class="rows">${lrow(T('همهٔ پیام‌های این کانال', 'Everything from this channel'), '', seg([[true, t('withOk')], [false, t('direct')]], s.AskIn, 'chside|AskIn'))}
      ${tog(T('پیام فوری بپذیر', 'Accept urgent messages'), s.AcceptUrgent, 'chside|AcceptUrgent|' + !s.AcceptUrgent)}</div>
    ${s.AskIn ? `<div class="sect">${t('autoRules')}</div><p class="hint">${t('autoRulesNote')}</p><div class="rows" style="margin-top:6px">${Object.keys(KINDS).map(k => tog(kind(k), s.AutoKinds.includes(k), 'autokind|' + k)).join('')}</div>` : delivers()}
    <div class="sect">${t('outgoing')}</div><div class="rows">${lrow(T('چیزی که ایجنتم می‌نویسد', 'What my agent writes'), '', seg([[true, t('withOk')], [false, t('auto')]], s.AskOut, 'chside|AskOut'))}</div>
    <div class="sect">${t('reminders')}</div><div class="rows">${num('RemindIn', T('حداکثر یادآوری که می‌پذیرم', 'Reminders I accept'), t('remCapNote'))}${num('RemindOut', T('حداکثر یادآوری که ایجنتم می‌فرستد', 'Reminders my agent may send'), T('برای هر پیام', 'For one message'))}</div>
    <div class="sect">${t('notifs')}</div><div class="rows">${tog(T('اعلان پیام‌های این کانال', 'Notifications for this channel'), s.Notify, 'chside|Notify|' + !s.Notify)}
      ${lrow(t('snooze'), held ? t('snoozeOn', when(held)) : '', held ? btn(t('snoozeOff'), 'unsnooze|channel:' + c.ID, 'quiet') : btn(t('snoozeHour'), 'snz|1|channel:' + c.ID, 'quiet') + btn(t('snoozeTomorrow'), 'snz|2|channel:' + c.ID, 'quiet'))}</div>
    <div class="sect">${t('storage')}</div><div class="rows">
      ${c.PeerID && !c.DeviceID ? lrow(T('وقتی این مک خاموش است، پیام‌ها کجا منتظر بمانند؟', 'Where should messages wait while this Mac is off?'), '', `<select id="ch-store" class="field" data-change="chanStore" aria-label="${t('storage')}"><option value="">${T('نزد فرستنده', 'With the sender')}</option>${D.Stores.map(x => `<option value="${x.ID}" ${x.ID === c.StoreID ? 'selected' : ''}>${esc(x.Name)}</option>`).join('')}</select>`) : ''}
      ${lrow(t('fileCap'), c.CapAskedMB && c.CapAskedHere ? T('منتظر قبول طرف مقابل: ', 'Waiting for their yes: ') + fa(c.CapAskedMB) : c.PeerID ? T('بیشتر کردنش قبول طرف مقابل را می‌خواهد', 'A change needs their yes') : '', inp('ch-cap', fa(c.FileCapMB), {save:'cap', cls:'num', label:t('fileCap')}) + mbUnit())}</div>
    ${row2(btn(t('newMsg'), 'compose|' + c.ID, 'pri') + btn(t('closeChan'), 'open|close|' + c.ID, 'del') + (peer ? btn(T('مسدود کردن ', 'Block ') + esc(peer.Name), 'open|block|' + peer.ID, 'quiet') : ''), 24)}`);
}

/* ---------- chats ---------- */
function hand(m){
  const topic = m.topic && topicOf(m.topic), since = m.all && m.role ? fresh(m.role) : [], again = m.all && since.length < written().length;
  const ms = m.topic ? ofTopic(topic) : m.all ? again && m.fresh ? since : written() : C.all.filter(x => m.ids.includes(x.ID)), mine = D.roles.filter(r => !r.DeviceID), list = mine.filter(r => finds(m.q, r.Name, projOf(r.ID)?.Name));
  if(m.topic && !topic) return '';
  const state = r => D.Sessions.some(s => s.RoleID === r.ID) ? T('سشن باز است', 'A session is open') : r.OpenSession ? T('کندو برایش سشن باز می‌کند', 'Kandoo opens a session for it') : T('می‌ماند تا ایجنت را باز کنی', 'Waits until you open the agent');
  const files = ms.filter(x => x.File).length;
  const what = m.all || topic ? `<p class="hint">${topic ? `«<bdi>${esc(topic.Name)}</bdi>»: ` : `${T('گفتگو با ', 'The chat with ')}<bdi>${esc(roomName(m.all))}</bdi>: `}${T(`${fa(ms.length)} پیام`, `${ms.length} messages`)}${files ? T(`، ${fa(files)} تا با عکس، فایل یا صدا`, `, ${files} with a picture, file or recording`) : ''}</p>`
    : `<div style="margin-top:12px">${ms.slice(0, 4).map(x => `<span class="quote">${quoted(x)}</span>`).join('')}${ms.length > 4 ? `<p class="hint">${T(`و ${fa(ms.length - 4)} پیام دیگر`, `and ${ms.length - 4} more`)}</p>` : ''}</div>`;
  return box(topic ? T('سپردن موضوع به ایجنت', 'Hand a topic to an agent') : m.all ? T('سپردن کل گفتگو به ایجنت', 'Hand the whole chat to an agent') : t('handTo'), `${what}
    ${finder(mine.length > 6 ? mine.length : 0, m.q, 'mq', T('جستجو در نقش‌ها', 'Search the roles'))}
    <div class="rows" style="margin:8px -10px 0;padding:0 10px;max-height:260px;overflow:auto">${list.map(r => pickRow(m.role === r.ID, 'm|role|' + r.ID, `<bdi>${esc(r.Name)}</bdi>`, `<bdi>${esc(projOf(r.ID)?.Name)}</bdi> · ` + state(r))).join('') || none(mine.length ? t('noHit') : T('هنوز نقشی روی این مک نداری.', 'You have no role on this Mac yet.'))}</div>
    ${again ? `<div style="margin-top:12px">${seg([['', T('کل گفتگو', 'The whole chat')], ['1', T('فقط از دفعهٔ قبل تا حالا', 'Only since the last time')]], m.fresh || '', 'm|fresh')}</div>` : ''}
    <input id="h-note" class="field" style="max-width:none;margin-top:12px" dir="auto" placeholder="${T('توضیح تو برای ایجنت، اگر لازم است', 'A word of yours for the agent, if it needs one')}" aria-label="${T('توضیح برای ایجنت', 'A word for the agent')}" autocomplete="off">
    ${ms.some(x => x.Voice && !x.Heard) ? `<p class="hint" style="margin-top:8px">${T('ایجنت معمولاً صدا را نمی‌شنود. اول متن پیام صوتی را با دکمهٔ کنارش بنویس، یا در توضیح بگو چه گفته شده.', 'An agent usually cannot listen. First write the voice message down with the button beside it, or say in your note what was said.')}</p>` : ''}
    ${row2(btn(T('بسپار', 'Hand over'), 'chandto', 'pri', m.role && ms.length ? '' : 'disabled') + cancel(), 16)}`, {w:480});
}

function chatWipe(m){
  const n = m.count, what = n && [!m.files && T(`${fa(n.Messages)} پیام`, `${n.Messages} messages`), T(`${fa(n.Files)} عکس، فایل و صدا`, `${n.Files} pictures, files and recordings`)].filter(Boolean).join(T(' و ', ' and '));
  return box(m.peer ? T('پاک کردن گفتگو با ', 'Clear the chat with ') + roomName(m.peer) : T('پاک کردن همهٔ گفتگوها', 'Clear all chats'), `
    <div class="sect" style="padding-top:16px">${T('چه پیام‌هایی', 'Which messages')}</div>${seg([['0', T('همه', 'All')], ['30', T('قدیمی‌تر از ۳۰ روز', 'Older than 30 days')], ['90', T('قدیمی‌تر از ۹۰ روز', 'Older than 90 days')]], m.age, 'cw|age')}
    <div class="sect" style="padding-top:16px">${T('چه چیزهایی', 'What of them')}</div>${seg([['', T('همه چیز', 'Everything')], ['1', T('فقط عکس، فایل و صدا', 'Only pictures, files and recordings')]], m.files, 'cw|files')}
    <p role="status" style="margin-top:16px;font-size:var(--t2)">${!n ? '…' : n.Messages ? T(`${what} پاک می‌شود (${bytes(n.Size)}).`, `${what} will be cleared (${bytes(n.Size)}).`) : T('چیزی برای پاک کردن نیست.', 'There is nothing to clear.')}</p>
    <p class="hint">${T('فقط از مک تو پاک می‌شود و برگشت ندارد. نسخهٔ همکارت سر جایش می‌ماند. پیامی که هنوز نرفته هم می‌ماند.', 'It is cleared from your Mac only, and cannot be undone. Your colleague keeps their copy. What has not left yet stays.')}</p>
    ${row2(btn(T('پاک کن', 'Clear'), 'cwipego', 'del', n?.Messages ? '' : 'disabled') + cancel(), 16)}`, {w:480});
}

// oneOf is the search line where one thing is chosen out of very many. rest is what it says when there is nothing else to say.
function oneOf(g, id, hint, {bad = '', left, rest = ''}){
  const on = picked(g)[0], q = S.pickQ.trim(), n = hits(g).length;
  const says = bad || (q ? !n ? T('چیزی با این نام نیست.', 'There is nothing by that name.') : n > OFFER ? T(`${fa(n)} تا پیدا شد، بیشتر بنویس.`, `${n} found, type more.`) : '' : !on && n > OFFER ? left(OFFER, n) : '') || rest;
  return `<div class="tofield one">${on ? token(g.key, on) : ''}${field(id, on ? '' : hint, g.key, hint)}</div>
    ${on && !q ? '' : `<div class="chips tooffer">${offers(g, OFFER)}</div>`}<p class="hint" role="status" ${bad ? 'style="color:var(--bad)"' : ''}>${says}</p>`;
}
// channels are all that can be written in: those of the open page first, then those written in last.
function channels(){
  const last = {}, own = r => S.view === 'role' ? r === S.role : S.view === 'project' && projOf(r)?.ID === S.project;
  D.Messages.forEach(x => { if(!(last[x.ChannelID] > x.CreatedAt)) last[x.ChannelID] = x.CreatedAt; });
  const all = D.chans.map(c => { const me = sender({}, c); return {ID:c.ID, Name:chanName(c, me), at:projOf(me.RoleID)?.Name, own:c.Sides.some(s => own(s.RoleID)), Mail:[...c.Sides.map(s => projOf(s.RoleID)?.Name), c.Remote.Project].filter(Boolean).join(' ')}; });
  const seen = {};
  all.forEach(x => seen[x.Name] = (seen[x.Name] || 0) + 1);
  return all.map(x => seen[x.Name] > 1 ? {...x, Name:x.Name + SEP() + iso(x.at)} : x).sort((a, b) => b.own - a.own || (last[b.ID] || '').localeCompare(last[a.ID] || ''));
}
const someChannels = (n, all) => T(`${fa(n)} تا از ${fa(all)} کانال. برای بقیه بنویس.`, `${n} of ${all} channels. Type for the others.`);

function compose(m){
  const c = I.chan[m.chan];
  if(!D.chans.length) return box(t('composeTitle'), none(t('emptyChans')) + row2(btn(t('newChannel'), 'wiz', 'pri')));
  const from = c && sender(m, c), re = I.msg[m.replyTo];
  return box(re ? t('reply') : t('composeTitle'), `
    ${re ? `<p class="hint" style="margin-top:8px">${T('در جواب: ', 'In reply to: ')}${txt(re.Title)}</p>` : ''}
    <div class="sect">${c && (c.Remote.Person || from.Person) ? T('به', 'To') : T('به کدام کانال؟', 'To which channel?')}</div>${m.fixed && c ? `<div class="row2"><span class="where" style="font-size:var(--t2);padding:6px 12px">${esc(endName(c, from.RoleID))}</span>${re ? '' : btn(t('changeChan'), 'm|fixed|', 'quiet', 'style="padding:4px 10px"')}</div>`
      : oneOf({key:'chan', all:channels()}, 'c-chan', T('نام نقش، پروژه یا آدم', 'Name of a role, project or person'), {left:someChannels, bad:m.bad === 'chan' && T('اول کانال را انتخاب کن.', 'Choose the channel first.')})}
    ${c && c.Sides.length > 1 && !re ? `<div class="sect">${t('fromRole')}</div><div class="chips">${c.Sides.map(s => `<button class="chip ${s === from ? 'on' : ''}" aria-pressed="${s === from}" data-a="m|from|${s.RoleID}">${esc(roleName(s.RoleID))}</button>`).join('')}</div>` : ''}
    ${c ? `<p class="hint" style="margin-top:8px">${iso(esc(roleName(from.RoleID)))} ${ARROW()} ${esc(endName(c, from.RoleID))} · ${txt(chState(c))}</p>` : ''}
    <div class="sect">${t('msgType')}</div>${seg((!re ? ['notice', 'question', 'task'] : {question:['answer', 'status'], task:['result', 'status']}[re.Kind] || ['question', 'notice', ...c?.Remote.Person ? [] : ['task']]).map(k => [k, kind(k)]), m.kind, 'm|kind')}
    <div class="sect">${t('priority')}</div>${seg([['', t('normal')], ['1', t('urgent')]], m.urgent || '', 'm|urgent')}
    <div class="sect"><label for="c-sub">${t('subject')}</label></div><input id="c-sub" class="field" style="max-width:100%" dir="auto" value="${esc(re?.Title || '')}" placeholder="${T('یک خط، همین در فهرست طرف مقابل دیده می‌شود', 'One line, this is what they see in the list')}">
    <div class="sect"><label for="c-body">${t('bodyLbl')}</label></div><textarea id="c-body" class="field" style="max-width:100%" dir="auto"></textarea>
    ${attached(m, c?.FileCapMB || 50)}
    <p class="hint" style="margin-top:12px">${t('manualNote')}</p>${row2(btn(t('send'), 'send', 'pri') + cancel())}`, {cls:'wide'});
}

const attached = (m, most) => m.files.map((f, i) => `<div class="att"><span style="color:var(--mut)">${CLIP}</span><span class="n"><bdi>${esc(f.split('/').pop())}</bdi></span>${btn(t('remove'), 'unfile|' + i, 'quiet', 'style="padding:4px 10px"')}</div>`).join('') +
  row2(btn(CLIP + ' ' + t('attach'), 'pickfiles') + `<span class="hint">${T('تا ', 'Up to ')}${fa(most)} ${T('مگابایت', 'MB')}</span>`, 12);

// write is a message from the user themself: to a role of their own, or to one in a project where they have none.
const WRITES = {question:['ایجنت این نقش جواب می‌دهد و جواب به خودت می‌رسد.', 'The agent of this role answers, and the answer comes to you.'],
  task:['روی تختهٔ کارها هم کارت می‌شود و پایانش به خودت خبر داده می‌شود.', 'It becomes a card on the board too, and you are told when it is done.'], notice:['فقط خبر است و جواب نمی‌خواهد.', 'It is only news and wants no answer.']};
function write(m){
  const here = S.view === 'project' ? S.project : '', mine = ownRoles().map(r => ({RoleID:r.ID, Role:r.Name, project:r.ProjectID}));
  const all = [...mine, ...apart()].sort((a, b) => (b.project === here) - (a.project === here)), me = mine.find(x => x.RoleID === m.far), r = !me && I.remote[m.far]?.shares.length ? I.remote[m.far] : null;
  if(!all.length) return box(t('composeTitle'), none(T('این نقش دیگر با تو مشترک نیست.', 'This role is not shared with you any more.')));
  const who = r && iso(esc(I.peer[r.peer]?.Name || '?')), many = new Set(all.map(x => x.project)).size > 1, bad = m.bad === 'title';
  return box(t('composeTitle'), `
    <div class="sect">${T('به کدام نقش؟', 'To which role?')}</div>${oneOf({key:'far', all:all.map(x => ({ID:x.RoleID, Name:names(x.Role, many && I.proj[x.project].Name, I.peer[x.peer]?.Name)}))}, 'c-far', T('نام نقش، پروژه یا آدم', 'Name of a role, project or person'),
      {left:(n, all) => T(`${fa(n)} تا از ${fa(all)} نقش. برای بقیه بنویس.`, `${n} of ${all} roles. Type for the others.`), bad:m.bad === 'far' && T('اول نقش را انتخاب کن.', 'Choose the role first.')})}
    <div class="sect">${T('از طرف', 'From')}</div><div class="row2">${face(D.Me)}<span><b><bdi>${esc(D.Me.Name)}</bdi></b> ${T('(خودت)', '(you)')}</span><span class="tagm">${T('بدون نقش', 'no role')}</span></div>
    <div class="sect">${t('msgType')}</div>${seg(Object.keys(WRITES).map(k => [k, kind(k)]), m.kind, 'm|kind')}<p class="hint" style="margin-top:6px" role="status">${T(...WRITES[m.kind])}</p>
    <div class="sect">${t('priority')}</div>${seg([['', t('normal')], ['1', t('urgent')]], m.urgent || '', 'm|urgent')}
    <div class="sect"><label for="c-sub">${t('subject')}</label></div><input id="c-sub" class="field" style="max-width:100%" dir="auto" aria-invalid="${bad}" aria-describedby="w-bad" placeholder="${T('یک خط، همین در فهرست طرف مقابل دیده می‌شود', 'One line, this is what they see in the list')}">
    <p id="w-bad" class="badtxt" role="alert" style="font-size:var(--t2)">${bad ? T('اول عنوان را بنویس.', 'First write the subject.') : ''}</p>
    <div class="sect"><label for="c-body">${t('bodyLbl')}</label></div><textarea id="c-body" class="field" style="max-width:100%" dir="auto"></textarea>
    ${attached(m, r?.cap || 50)}
    <p class="hint" style="margin-top:12px">${me ? T('پیام بدون تأیید به ایجنت این نقش می‌رسد.', 'The agent of this role gets the message right away.') : !r ? '' : I.share[r.share]?.OldLines ? T(`نسخهٔ کندوی ${who} قدیمی است. پیام در صف می‌ماند تا به‌روزش کند.`, `The Kandoo of ${who} is too old. The message waits until they update it.`) : T(`پیام اول به تأیید ${who} می‌رسد، بعد به ایجنت این نقش.`, `${who} allows the message first, then the agent of this role gets it.`)}</p>${row2(btn(t('send'), 'sendself', 'pri') + cancel() + (me && chansOfRole(m.far).length ? btn(T('از طرف این نقش به نقشی دیگر', 'From this role to another one'), 'onchan', 'quiet') : ''))}`, {cls:'wide'});
}

/* ---------- storage ---------- */
const HINT = {r2:'https://<account>.r2.cloudflarestorage.com', s3:'https://s3.eu-central-1.amazonaws.com', b2:'https://s3.us-west-004.backblazeb2.com', minio:'https://minio.example.com', garage:'https://garage.example.com'};
const NEEDS = {r2:['کلید باید «Admin Read & Write» باشد، چون کندو برای هر کانال یک سطل و یک کلید محدود می‌سازد.', 'The key has to be “Admin Read & Write”, because Kandoo makes a bucket and a limited key for each channel.'],
  s3:['کلید یک کاربر IAM که بتواند در این سطل بخواند و بنویسد و کاربر محدود بسازد.', 'The key of an IAM user that may read and write this bucket and create limited users.'], b2:['کلید اصلی، یا کلیدی که بتواند کلید بسازد.', 'The master key, or a key that may create keys.'],
  minio:['کلیدی که بتواند حساب سرویس بسازد.', 'A key that may create service accounts.'], garage:['توکن مدیریت Garage. کندو برای هر کانال یک سطل و یک کلید می‌سازد.', 'The admin token of Garage. Kandoo makes a bucket and a key for each channel.']};
function storeForm(m){
  const s = I.store[m.id] || {}, k = m.kind;
  const f = (id, l, v, ph, type) => `<div class="lrow"><label class="l" for="${id}">${l}</label><input id="${id}" class="field ltr" style="max-width:320px" value="${esc(v || '')}" placeholder="${esc(ph || '')}" type="${type || 'text'}" autocomplete="off" spellcheck="false"></div>`;
  return box(m.id ? s.Name : t('newStore'), `<div class="sect">${t('storeKind')}</div>${seg(Object.entries(STORES).map(([v, l]) => [v, `<bdi>${l}</bdi>`]), k, 'm|kind')}<p class="hint" style="margin-top:8px">${txt(T(...NEEDS[k]))}</p>
    <div class="rows" style="margin-top:8px"><div class="lrow"><label class="l" for="s-name">${t('storeName')}</label><input id="s-name" class="field" style="max-width:320px" value="${esc(s.Name || '')}"></div>
      ${f('s-end', t('storeEp'), s.Endpoint, HINT[k])}${k === 'garage' ? f('s-admin', T('آدرس مدیریت', 'Admin address'), s.Admin, 'https://garage.example.com:3903') : ''}
      ${k === 'r2' || k === 'garage' ? '' : f('s-bucket', t('storeBucket'), s.Bucket)}${k === 'garage' ? '' : f('s-key', T('شناسهٔ کلید', 'Key ID'), s.KeyID)}
      ${f('s-secret', k === 'garage' ? T('توکن مدیریت', 'Admin token') : T('رمز کلید', 'Secret'), '', m.id ? '••••••••' : '', 'password')}
      ${tog(T('بعد از گرفتن هم آن‌جا بماند', 'Keep things there after they were picked up'), m.keep, 'm|keep|' + (m.keep ? '' : 1), T('خاموش که باشد، کندو هر پیام را بعد از گرفتن از فضا پاک می‌کند', 'When off, Kandoo deletes each message from the space once it has it'))}</div>
    <p class="hint" style="margin-top:8px">${T('رمز در Keychain مک می‌ماند.', 'The secret stays in the macOS Keychain.')}</p>${row2(btn(T('آزمایش و ذخیره', 'Test and save'), 'savestore', 'pri') + cancel())}`);
}
const stayNote = ms => { const x = staying(ms); return x ? `<p class="note">${x}</p>` : ''; };
export function spaceRows(m){
  const old = {all:0, d1:1, d7:7, d30:30}[m.age] * 864e5, q = (m.q || '').trim().toLowerCase();
  const ok = x => canWipe(x) && new Date() - new Date(x.CreatedAt) >= old;
  const rows = D.Projects.map(p => ({key:'p:' + p.ID, name:p.Name, kind:t('kindProject'), ms:D.Messages.filter(x => ok(x) && (projOf(x.ToRole)?.ID === p.ID || projOf(x.FromRole)?.ID === p.ID))}))
    .concat(D.Channels.map(c => ({key:'c:' + c.ID, name:chTitle(c), kind:t('kindChannel'), ms:D.Messages.filter(x => ok(x) && x.ChannelID === c.ID)})));
  return rows.map(r => ({...r, size:r.ms.reduce((n, x) => n + sizeOf(x) + inStore(x).reduce((a, k) => a + k.Size, 0), 0), files:r.ms.reduce((n, x) => n + x.Files.length, 0)}))
    .filter(r => r.ms.length && r.name.toLowerCase().includes(q)).sort((a, b) => b.size - a.size);
}
export const spacePicked = m => [...new Set(spaceRows({...m, q:''}).filter(r => m.sel[r.key]).flatMap(r => r.ms.map(x => x.ID)))];
function space(m){
  const rows = spaceRows(m), ids = spacePicked(m), files = ids.reduce((n, id) => n + I.msg[id].Files.length, 0);
  return box(t('manageTitle'), `<p class="quiet" style="margin-top:8px">${t('manageNote')}</p>
    <input id="sq" class="srch" style="margin-top:14px" placeholder="${t('searchHere')}" aria-label="${t('searchHere')}" value="${esc(m.q || '')}" data-live="mq">
    <div class="chips" style="margin-top:8px;align-items:center"><span class="hint">${t('purgeBy3')}</span>${['all', 'd1', 'd7', 'd30'].map(k => `<button class="chip ${m.age === k ? 'on' : ''}" aria-pressed="${m.age === k}" data-a="m|age|${k}">${t(k === 'all' ? 'olderAll' : k)}</button>`).join('')}</div>
    <div class="rows" style="margin-top:10px;max-height:330px;overflow:auto">${rows.map(r => pickRow(m.sel[r.key], 'spacesel|' + r.key, esc(r.name), r.kind + SEP() + count(r.ms.length, 'پیام', 'messages') + (r.files ? SEP() + count(r.files, 'پیوست', 'files') : ''), bytes(r.size))).join('') || none(t('purgeNone'))}</div>
    <div class="row2" style="margin-top:18px"><span class="hint" style="flex:1 1 200px">${ids.length ? files ? t('purgeCount', fa(ids.length), fa(files)) : T(`${fa(ids.length)} پیام پاک می‌شود`, `${ids.length} messages will be cleared`) + '. ' + T('برگشت ندارد.', 'This cannot be undone.') : ''}</span>${btn(t('purgeDo'), 'purge', 'del', ids.length ? '' : 'disabled')}${cancel()}</div>${stayNote(D.Messages)}<p class="hint" style="margin-top:10px">${t('purgeKeep')}</p>`, {cls:'wide'});
}

function look(m){
  const x = I.ws[m.id] || I.proj[m.id] || I.role[m.id];
  if(!x) return '';
  const one = (a, name) => `<button class="${(x.Avatar || '') === a ? 'on' : ''}" aria-pressed="${(x.Avatar || '') === a}" data-a="setlook|${a}" data-tip="${name}" aria-label="${name}">${mark({...x, Avatar:a}, 'big')}</button>`;
  const at = I.store[x.Photo?.split('/')[0]], own = x.Avatar?.startsWith('data:'), pick = D.Stores.some(s => s.ID === m.store) ? m.store : at?.ID || D.Stores[0]?.ID;
  const why = x.DeviceID ? T('عکس خودت را از همان دستگاهی بگذار که این روی آن است: ', 'Set a picture of your own on the device that has this: ') + esc(deviceName(x.DeviceID))
    : D.Stores.length ? T('عکس رمزشده در فضای ذخیره‌سازی خودت می‌ماند و یک نسخهٔ کوچک روی این مک.', 'The picture stays encrypted in your own storage space, with a small copy on this Mac.')
    : T('برای عکس خودت اول یک فضای ذخیره‌سازی اضافه کن. عکس آنجا می‌ماند.', 'For a picture of your own, first add a storage space. The picture stays there.');
  return box(t('avatar'), `<div class="row2" style="gap:16px;margin-top:14px">${m.large ? `<img class="photo" src="${esc(m.large)}" alt="${esc(x.Name)}">` : mark(x, 'huge')}
      <div><div style="font-weight:600" dir="auto">${esc(x.Name)}</div>${own && at ? `<div class="hint">${T('عکس تو، در ', 'Your picture, in ')}<bdi>${esc(at.Name || STORES[at.Kind])}</bdi></div>` : ''}${m.lost ? `<div class="hint" style="color:var(--bad)">${T('عکس اصلی از فضا خوانده نشد. نسخهٔ کوچک هست.', 'The original could not be read from the space. The small copy is here.')}</div>` : ''}</div></div>
    <div class="sect">${T('آماده', 'Ready made')}</div><div class="looks">${one('', T('خودکار', 'Automatic'))}${Object.keys(MARKS).map(k => one('mark:' + k, markName(k))).join('')}</div>
    <div class="sect">${T('عکس خودم', 'My own picture')}</div>
    <div class="row2">${D.Stores.length > 1 && !x.DeviceID ? `<select class="field" data-change="lookStore" aria-label="${t('storeSpaces')}">${D.Stores.map(s => `<option value="${s.ID}" ${s.ID === pick ? 'selected' : ''}>${esc(s.Name || STORES[s.Kind])}</option>`).join('')}</select>` : ''}
      ${btn(own ? T('عکس دیگر', 'Another picture') : T('انتخاب عکس', 'Choose a picture'), 'lookpick|' + (pick || ''), 'pri', D.Stores.length && !x.DeviceID ? '' : 'disabled')}
      ${D.Stores.length || x.DeviceID ? '' : btn(t('newStore'), 'editstore|', 'quiet')}</div>
    <p class="hint" style="margin-top:8px">${why}${I.role[m.id] ? ' ' + T('همکاری که این نقش را می‌بیند، آواتارش را هم می‌بیند.', 'A colleague who sees this role sees its avatar too.') : ''}</p>`);
}

export function paletteHits(){
  const q = (S.m.q || '').trim().toLowerCase(), hit = [];
  D.Projects.forEach(p => hit.push([t('project'), p.Name, 'project|' + p.ID]));
  D.roles.forEach(r => hit.push([t('role'), names(r.Name, projOf(r.ID)?.Name), 'role|' + r.ID]));
  D.Sessions.forEach(s => I.role[s.RoleID] && hit.push([t('session'), names(sessName(s), roleName(s.RoleID)), 'role|' + s.RoleID]));
  D.Workspaces.forEach(w => hit.push([t('spaces'), w.Name, 'ws|' + w.ID]));
  D.chans.forEach(c => hit.push([t('tabChans'), chTitle(c), 'gochan|' + c.ID]));
  pending().forEach(m => hit.push([t('approveShort'), m.Title, 'open|msg|' + m.ID]));
  D.Messages.filter(m => !needsMe(m)).slice(0, 200).forEach(m => hit.push([t('tabMsgs'), m.Title, 'gomsg|' + m.ID]));
  D.Jobs.filter(onBoard).forEach(j => hit.push([t('tasks'), j.Loose ? j.Title : (j.PeerID ? iso(j.Owner) + ' ' : '') + (j.Num ? fa(j.Num) : '') + ' · ' + j.Title, 'gojob|' + j.ID]));
  hit.push(['', t('newMsg'), 'compose'], ['', t('newTask'), 'newtask'], ['', t('newChannel'), 'wiz'], ['', t('newProject'), 'open|newproj'], ['', T('لینک دعوت دارم', 'I have an invite link'), 'open|invite'], ['', t('prefs'), 'go|prefs'], ['', t('snooze'), 'open|snooze']);
  return hit.filter(h => !q || (h[1] + ' ' + h[0]).toLowerCase().includes(q)).slice(0, 9);
}
const pw = (id, l) => `<div class="lrow"><label class="l" for="${id}">${l}</label><input id="${id}" type="password" class="field ltr" style="max-width:240px" autocomplete="new-password"></div>`;

// lostPhotos warns that a space takes the pictures of the user with it.
function lostPhotos(store){
  const all = [...D.Workspaces, ...D.Projects, ...D.roles].filter(x => x.Photo?.split('/')[0] === store), names = all.map(x => iso(esc(x.Name))).join(SEP());
  return all.length ? `<p class="note">${T(`${fa(all.length)} عکس از آواتارهایت در این فضاست و پاک می‌شود: ${names}. نسخهٔ کوچکشان روی مک می‌ماند و آواتارها همان‌طور دیده می‌شوند، ولی عکس بزرگ برنمی‌گردد.`,
    `${all.length === 1 ? '1 of your avatar pictures lies in this space and is' : all.length + ' of your avatar pictures lie in this space and are'} deleted: ${names}. The small copies stay on this Mac, so the avatars look the same, but the large pictures do not come back.`)}</p>` : '';
}
const gone = id => sharesOf(id).length ? T('اشتراک آن با ' + sharedWith(id).map(esc).join(SEP()) + ' تمام می‌شود و نسخهٔ او نزد خودش می‌ماند. ', 'It is no longer shared with ' + sharedWith(id).map(esc).join(SEP()) + ', who keeps their own copy. ') : '';

const DIALOGS = {
  newproj:m => { const spaces = D.Workspaces.filter(w => !w.DeviceID), out = m.ws ? D.Projects.filter(p => p.WorkspaceID !== m.ws && !p.DeviceID) : [];
    return box(t('newProject'), `<p class="quiet" style="margin-top:8px">${T('حالا فقط نامش را بگو. نقش‌ها را بعد از ساختن، داخل خود پروژه اضافه می‌کنی.', 'Only name it now. You add the roles inside the project afterwards.')}</p>
      <div class="rows" style="margin-top:14px">${lrow(t('nameLbl'), '', inp('np-name', '', {label:t('projName')}))}</div>
      ${spaces.length ? `<div class="sect">${T('فضای کاری', 'Workspace')}</div>${oneOf({key:'ws', all:spaces}, 'np-ws', T('نام فضای کاری', 'Name of a workspace'), {left:(n, all) => T(`${fa(n)} تا از ${fa(all)} فضای کاری. برای بقیه بنویس.`, `${n} of ${all} workspaces. Type for the others.`),
        rest:m.ws ? T('اگر برداری، پروژه بدون فضای کاری ساخته می‌شود.', 'Take it out, and the project is made without a workspace.') : T('اگر انتخاب نکنی، پروژه بدون فضای کاری ساخته می‌شود.', 'Without one, the project is made without a workspace.')})}` : ''}${row2(btn(t('make'), 'mkproj', 'pri') + cancel())}
      ${out.length ? `<div class="sect">${T('یا یکی از پروژه‌های موجود را به اینجا بیاور', 'Or bring in a project you have')}</div><div class="rows">${out.map(p => `<button class="lrow" data-a="move|${p.ID}|${m.ws}"><span class="l"><b>${esc(p.Name)}</b><span class="path" style="direction:inherit">${p.WorkspaceID ? T('الان در ', 'now in ') + esc(I.ws[p.WorkspaceID]?.Name) : t('noSpace')}</span></span><span class="v">${T('آوردن', 'Move here')}</span></button>`).join('')}</div>` : ''}`); },
  endshare:m => { const s = I.share[m.id]; return s ? ask(T('پایان اشتراک', 'Stop sharing'), T(`«${esc((I.ws[s.WorkspaceID] || I.proj[s.ProjectID])?.Name)}» دیگر با ${esc(I.peer[s.PeerID]?.Name)} مشترک نیست. هر دو نسخهٔ خودتان را نگه می‌دارید و کانال‌های بازتان باز می‌مانند.`, `“${esc((I.ws[s.WorkspaceID] || I.proj[s.ProjectID])?.Name)}” is no longer shared with ${esc(I.peer[s.PeerID]?.Name)}. Both of you keep your own copy, and open channels stay open.`), T('پایان اشتراک', 'Stop sharing'), 'endshare', {bad:true}) : ''; },
  pair:m => box(t('newChannel'), `<p class="quiet" style="margin-top:8px">${T('کدام نقش با کدام نقش حرف بزند؟', 'Which role should talk to which?')}</p>
    <div class="rows" style="margin-top:12px;max-height:380px;overflow:auto">${m.pairs.map(([a, b]) => `<button class="lrow" data-a="pair|${a}|${b}"><span class="l"><b>${esc(iso(roleName(a)) + ' ↔ ' + iso(roleName(b)))}</b><span class="path" style="direction:inherit">${esc(iso(projOf(a)?.Name) + ' ↔ ' + iso(projOf(b)?.Name))}</span></span><span class="v">${t('make')}</span></button>`).join('')}</div>`),
  // The ones of every reason that were seen last come first, a few at a time.
  behind:m => {
    const all = behind(m.id), n = all.reduce((n, g) => n + g.all.length, 0), seen = all.map(g => ({...g, all:g.all.filter(x => finds(m.q, x.name, x.more))})).filter(g => g.all.length);
    const row = (g, x) => lrow(`<span class="bwho">${face(I.peer[x.s.PeerID])}<b><bdi>${esc(x.name)}</bdi></b></span>`, '', g.id === 'ask' ? `<span class="v">${esc(x.more)}</span>${btn(T('جواب بده', 'Answer'), 'open|boardask|' + x.s.ID)}` : `<span class="v">${x.more}</span>`);
    return !n ? '' : box(T('وضعیت تختهٔ همکارها', 'The boards of your colleagues'), `${finder(n > SOME ? 2 : 1, m.q, 'mq', T('نام همکار', 'Name of a colleague'))}<div class="behinds">${seen.map(g => {
      const most = m.q?.trim() ? 50 : +m[g.id] || SOME, more = g.all.length - most;
      return `<div class="sect" data-key="ap-${g.id}">${g.title} · ${fa(g.all.length)}</div><p class="hint">${g.note}</p><div class="rows">${g.all.sort((a, b) => b.s.LastSeen.localeCompare(a.s.LastSeen)).slice(0, most).map(x => row(g, x)).join('')}</div>${more > 0 ? btn(T(`${fa(Math.min(more, 20))} نفر دیگر`, `${Math.min(more, 20)} more`), `m|${g.id}|${most + 20}`, 'quiet more') : ''}`;
    }).join('') || none(T('کسی با این نام نیست', 'Nobody by that name'))}</div><div class="row2" style="margin-top:18px">${btn(T('دیدم، دیگر نشان نده', 'Seen, do not show again'), 'boardseen|' + (m.id || ''), 'pri')}</div>
      <p class="hint" style="margin-top:10px">${T('دکمهٔ هشدار از بالای تخته می‌رود و فقط با خبر تازه برمی‌گردد.', 'The warning leaves the board and comes back only with something new.')}</p>`, {w:520});
  },
  boardask:m => { const s = I.share[m.id]; return s && !s.Board ? box(boardTitle(s), boardAsk(s), {w:480}) : ''; },
  task:m => taskForm(m, box, cancel), wiz:newChannel, share, sharein, remote, askin, invite, chanprefs:chanPrefs, compose, write, store:storeForm, space, look, hand, chatwipe:chatWipe,
  shot:m => { const f = D.Jobs.flatMap(filesOf).find(f => f.ID === m.id); return f && picSrc(m.id) ? box(f.Name, `<img class="large" src="${picSrc(m.id)}" alt="${esc(f.Name)}">${row2(btn(T('نشان دادن در Finder', 'Show in Finder'), 'file|' + m.id), 14)}`, {cls:'wide'}) : ''; },
  pic:m => { const f = C.all.find(x => x.File?.ID === m.id)?.File; return f && C.media[m.id] ? box(f.Name, `<img class="large" src="${C.media[m.id]}" alt="${esc(f.Name)}">${row2(btn(T('نشان دادن در Finder', 'Show in Finder'), 'cshow|' + m.id), 14)}`, {cls:'wide'}) : ''; },
  newws:() => box(t('newSpace'), `<p class="quiet" style="margin-top:8px">${T('حالا فقط نامش را بگو. پروژه‌ها را بعد از ساختن، داخل خودش اضافه می‌کنی.', 'Only name it now. You add the projects inside it afterwards.')}</p><div class="rows" style="margin-top:14px">${lrow(t('nameLbl'), '', inp('nw-name', '', {label:t('wsName')}))}</div>${row2(btn(t('make'), 'mkws', 'pri') + cancel())}`),
  addroles:m => box(t('addRole'), `<p class="quiet" style="margin-top:8px">${T('هر پوشه یک نقش در پروژهٔ ' + iso(esc(I.proj[m.project]?.Name)) + ' می‌شود و MCP و hook و اسکیل کندو در آن نصب می‌شود.', 'Each folder becomes a role in ' + iso(esc(I.proj[m.project]?.Name)) + ', and Kandoo installs its MCP, hook and skill there.')}</p>${folders(m)}${row2(btn(T('افزودن', 'Add'), 'addroles', 'pri', m.folders?.some(f => f.on) ? '' : 'disabled') + cancel())}`, {cls:'wide'}),
  movech:m => box(T('کانال‌های بین‌پروژه‌ای', 'Cross project channels'), `<p class="quiet" style="margin-top:8px">${T('این جابه‌جایی ' + fa(m.lost.length) + ' کانال را از قاعدهٔ بدون دعوت بیرون می‌برد، چون دو سرشان دیگر در یک فضای کاری نیستند. نگهشان دارم یا ببندم؟', 'This move takes ' + m.lost.length + ' channels out of the no invite rule, because their two ends no longer share a workspace. Keep them or close them?')}</p>
    <div class="rows" style="margin-top:12px">${m.lost.map(id => `<div class="lrow"><span class="l"><b>${esc(chTitle(I.chan[id]))}</b></span></div>`).join('')}</div>${row2(btn(T('نگهشان دار', 'Keep them'), 'moved|1', 'pri') + btn(T('ببند', 'Close them'), 'moved|', 'del') + cancel())}<p class="hint" style="margin-top:10px">${T('کانالی که نگه داشته شود با نشان «از قبل» می‌آید. بستن کانال، پیام‌های گذشته را پاک نمی‌کند.', 'A kept channel is marked grandfathered. Closing one does not delete past messages.')}</p>`, {w:560}),
  msg:m => I.msg[m.id] ? box(I.msg[m.id].Title, `<div class="row2" style="justify-content:flex-end;margin-bottom:-30px">${cross()}</div>${threadBody(threadOf(I.msg[m.id]), 'h2')}`, {bare:true}) : '',
  wipe:m => { const all = I.thread[m.id] || [], ms = all.filter(canWipe); return ask(t('purgeTitle'), t('purgeCount', fa(ms.length), fa(ms.reduce((n, x) => n + x.Files.length, 0))) + '. ' + t('purgeKeep') + ' ' + T('برگشت ندارد.', 'This cannot be undone.'), t('purgeDo'), 'wipe', {bad:true, more:stayNote(all)}); },
  nonstop:() => ask(T('بدون توقف برود سراغ کار بعدی؟', 'Go on to the next task without stopping?'), T(`${iso(esc(roleName(S.role)))} با کسی کانالی دارد که کارهایش تأیید تو را لازم ندارد. تا این کلید روشن است، کاری که او بفرستد بدون اینکه ببینی انجام می‌شود.`, `${iso(esc(roleName(S.role)))} has a channel with somebody whose tasks need no approval. While this is on, what they send is carried out before you see it.`), T('روشن کن', 'Turn it on'), 'nonstop|1|1'),
  stopline:m => { const n = stopping(m.ids).length; return n ? ask(T(`${fa(n)} کار متوقف شود؟`, n > 1 ? `Stop ${n} tasks?` : 'Stop this task?'), T('برمی‌گردند به «شروع نشده» و چیزی پاک نمی‌شود. کاری که ایجنت الان رویش است ادامه پیدا می‌کند.', 'They go back to “Not started” and nothing is deleted. What an agent works on now goes on.')
    + (stopping(m.ids).some(id => I.role[I.job[id].RoleID]?.Nonstop) ? ' ' + T('نقشی که بدون توقف کار می‌کرد، از این به بعد منتظر «شروع» تو می‌ماند.', 'A role that worked without stopping waits for your “Start” from now on.') : ''), T('توقف صف', 'Stop the line'), 'stoplined') : ''; },
  okall:() => ask(t('approveAll'), T(fa(pending().length) + ' پیام بدون باز کردن تأیید می‌شود و به ایجنت‌ها می‌رسد.', pending().length + ' messages are approved unread and go to the agents.'), t('approveAll'), 'okall'),
  close:m => { const c = I.chan[m.id]; return c ? ask(t('closeChan'), esc(chTitle(c)) + '<br>' + T('به طرف مقابل خبر داده می‌شود. پیام‌های گذشته در فهرست می‌مانند.', 'The other side is told. Past messages stay in the list.'), t('closeChan'), 'closechan', {bad:true, more:`<div class="rows" style="margin-top:10px">${tog(T('پیام‌هایی که هنوز به ایجنت نرسیده‌اند هم پاک شوند', 'Also delete messages no agent has seen yet'), m.drop, 'm|drop|' + (m.drop ? '' : 1))}</div>`}) : ''; },
  guests:m => box(T('دسترسی به این کندو از راه Tailscale', 'Access to this Kandoo through Tailscale'), `<p class="quiet" style="margin-top:8px">${T('این حساب‌ها دعوتت را قبول کرده‌اند و دستگاه کندو را در شبکه می‌بینند، حتی اگر کانالی نمانده باشد.', 'These accounts took your invite and see the Kandoo device in the network, even when no channel is left.')}</p>
    ${finder(m.list.length, m.q, 'mq', T('جستجو در نام یا حساب', 'Search by name or account'))}
    <div class="rows" style="margin-top:12px;max-height:380px;overflow:auto">${m.list.filter(g => finds(m.q, g.Name, g.Login)).map(g => lrow(`<b>${esc(g.Name)}</b>`, `<bdi>${esc(g.Login)}</bdi>` + SEP() + (g.Open ? T('کانال یا اشتراک باز دارد', 'has an open channel or share') : g.PeerID ? T('چیز بازی ندارد', 'nothing open') : T('کندو این حساب را نمی‌شناسد', 'Kandoo does not know this account')),
      g.Open ? '' : btn(T('برداشتن', 'Take away'), 'askrevoke|' + esc(g.Login), 'del'))).join('') || none(m.list.length ? t('noHit') : T('کسی دعوتی را قبول نکرده است.', 'Nobody took an invite.'))}</div>`),
  revoke:m => m.lost ? ask(T('دسترسی Tailscale هنوز هست', 'The Tailscale access is still there'), T(`توکن Tailscale دیگر کار نمی‌کند، پس کندو نمی‌تواند ببیند ${esc(m.Name)} هنوز این دستگاه را می‌بیند یا نه. یک توکن تازه بگذار، یا در صفحهٔ دستگاه‌ها از Share دعوت او را پس بگیر.`, `The Tailscale token no longer works, so Kandoo cannot see whether ${esc(m.Name)} still sees this device. Put in a new token, or take the invite back under Share on the machines page.`), t('machines'), 'openurl|https://login.tailscale.com/admin/machines')
    : ask(T(`دسترسی Tailscale ${esc(m.Name)} هم برداشته شود؟`, `Take the Tailscale access of ${esc(m.Name)} away too?`), `<bdi>${esc(m.Login)}</bdi><br>` + T('کانالی با او باز نیست، ولی هنوز دستگاه کندوی تو را در شبکه می‌بیند. اگر برداری، برای کانال بعدی باید دوباره دعوتش کنی.', 'No channel with them is open, but they still see your Kandoo device in the network. Without it, the next channel needs a new invite.'), T('برداشتن دسترسی', 'Take it away'), 'revoke',
      {bad:true, more:m.Away ? `<p class="note">${T('کندوی او الان وصل نیست. اگر خبر بسته شدن هنوز به او نرسیده باشد، بعد از برداشتن دسترسی دیگر نمی‌رسد.', 'Their Kandoo is not connected now. If the news of the end has not reached them yet, it never will once the access is gone.')}</p>` : ''}),
  block:m => ask(T('مسدود کردن ', 'Block ') + esc(I.peer[m.id]?.Name), T('هیچ پیام و دعوتی از این شخص قبول نمی‌شود تا از تنظیمات Tailscale رفعش کنی.', 'No message or invite of this person is accepted until you unblock them in the Tailscale settings.'), T('مسدود کن', 'Block'), 'block|' + m.id + '|1', {bad:true}),
  rmws:() => ask(t('remove'), gone(S.ws) + T('فضای کاری «' + esc(I.ws[S.ws]?.Name) + '» حذف می‌شود. پروژه‌هایش می‌مانند و کانال‌های بینشان استثنا می‌شوند.', 'The workspace “' + esc(I.ws[S.ws]?.Name) + '” goes. Its projects stay, and the channels between them become exceptions.'), t('rmDo'), 'rmws', {bad:true}),
  rmproj:() => ask(t('remove'), gone(S.project) + T('پروژهٔ «' + esc(I.proj[S.project]?.Name) + '» با ' + count(projRoles(S.project).length, 'نقش', '') + 'ش حذف می‌شود. کانال‌هایشان بسته می‌شوند و پیام‌هایی که هنوز تحویل نشده‌اند پاک می‌شوند.', 'The project “' + esc(I.proj[S.project]?.Name) + '” goes with its ' + projRoles(S.project).length + ' roles. Their channels close and messages not yet delivered are deleted.'), t('rmDo'), 'rmproj', {bad:true}),
  rmrole:m => ask(T('حذف صندوق ', 'Remove the mailbox of ') + esc(roleName(S.role)), m.left.Channels || m.left.Messages ? T(fa(m.left.Channels) + ' کانال باز بسته می‌شود و ' + fa(m.left.Messages) + ' پیام که هنوز تحویل نشده پاک می‌شود. به طرف‌های مقابل خبر داده می‌شود.', m.left.Channels + ' open channels close and ' + m.left.Messages + ' messages not yet delivered are deleted. The other sides are told.') : T('MCP و hook و اسکیل کندو از پوشه پاک می‌شوند.', 'Kandoo MCP, hook and skill leave the folder.'), t('rmDo'), 'rmrolego', {bad:true}),
  skill:m => box(T('نسخهٔ تازهٔ اسکیل', 'A newer skill'), `<p class="quiet" style="margin-top:8px">${T('ایجنت در سشن بعدی‌اش نسخهٔ تازه را می‌خواند.', 'The agent reads the new version in its next session.')}</p>${m.diffs.map(d => (m.diffs.length > 1 ? `<div class="sect">${d.roles.map(n => iso(esc(n))).join(T('، ', ', '))}</div>` : '') + diff(d.Old, d.New)).join('')}${row2(btn(m.ids.length > 1 ? T('نصب همه', 'Install all') : T('نصب کن', 'Install'), 'skillinstall', 'pri') + cancel())}`, {cls:'wide'}),
  screen:m => { const x = screenOf(m.id); return x ? box(T('سشن منتظر جواب توست', 'The session waits for your answer'), `<p class="hint" style="margin-top:8px">${esc(screenWhose(x))}</p>
    <p class="quiet" style="margin-top:8px">${T('این صفحهٔ همان پنجرهٔ Terminal است. با فلش‌ها گزینه را عوض کن و «تأیید» را بزن.', 'This is what stands in the Terminal window. Change the choice with the arrows, then press “Confirm”.')}</p>
    ${screenText(x)}<div class="row2 tkeys">${screenKeys(x)}${screenAside(x)}</div>`, {w:720}) : ''; },
  run:() => S.run ? box(runTitle(), `<div class="runbox">${runBody()}</div>${row2(runFoot('close'))}`, {w:520}) : '',
  treset:() => ask(t('testReset'), t('testResetNote'), t('testResetDo'), 'testreset', {bad:true}),
  logout:() => box(t('logoutTitle'), `<div class="rows" style="margin-top:14px"><button class="lrow" data-a="logout|"><span class="l"><b>${t('logoutOnly')}</b><span class="path" style="direction:inherit">${t('logoutOnlyNote')}</span></span></button>
    <button class="lrow" data-a="open|wipeall"><span class="l" style="color:var(--bad)"><b>${t('logoutWipe')}</b><span class="path" style="direction:inherit;color:var(--bad)">${t('logoutWipeNote')}</span></span></button></div>${row2(cancel(), 18)}`, {w:500}),
  wipeall:() => ask(t('logoutWipe'), T('همهٔ پیام‌ها، کانال‌ها، کلیدها و توکن‌های این مک پاک می‌شوند و کندو از پوشه‌ها بیرون می‌رود. برگشت ندارد. اگر شاید لازمشان داشته باشی، اول پشتیبان بگیر.', 'All messages, channels, keys and tokens on this Mac are erased, and Kandoo leaves the folders. This cannot be undone. Make a backup first if you may need them.'), T('همه را پاک کن', 'Erase everything'), 'logout|1', {bad:true}),
  adddev:m => box(t('addDevTitle'), `<p class="quiet" style="margin-top:8px">${T('کندو را روی دستگاه تازه باز کن، با همین حساب Tailscale وارد شو و این لینک را در «وصل کردن این مک» بگذار. این لینک را به کسی نده، همهٔ صندوقت را باز می‌کند.', 'Open Kandoo on the new device, sign in with the same Tailscale account and paste this link under “Join this Mac”. Give it to nobody, it opens your whole mailbox.')}</p>${m.link ? linkBox(m.link) : `<p class="wait" style="margin-top:14px">${T('یک لحظه', 'One moment')}</p>`}`, {cls:''}),
  join:m => box(T('وصل کردن این مک به کندوی دیگرم', 'Join this Mac to my other Kandoo'), `<p class="quiet" style="margin-top:8px">${T('در کندوی دستگاه دیگر از تنظیمات، دستگاه‌ها، «افزودن دستگاه» را بزن و لینکش را اینجا بگذار. فقط لینکی را بگذار که خودت ساخته‌ای.', 'In Kandoo on the other device choose “Add a device” under Devices in the settings, and paste its link here. Only use a link you made yourself.')}</p>
    <input id="j-link" class="field ltr" style="max-width:100%;margin-top:14px" value="${esc(m.link || '')}" placeholder="kandoo://device/..." aria-label="${T('لینک', 'Link')}" autocomplete="off">${D.Net.Running ? '' : `<p class="errbox" style="margin-top:10px">${T('اول باید به Tailscale وارد شوی.', 'You have to sign in to Tailscale first.')} ${D.Net.Login ? btn(T('ورود', 'Sign in'), 'login', 'quiet') : ''}</p>`}${row2(btn(T('وصل کن', 'Join'), 'join', 'pri', D.Net.Running ? '' : 'disabled') + cancel())}`),
  rmdev:m => ask(t('rmDevTitle', esc(I.dev[m.id]?.Name)), t('rmDevNote') + ' ' + T('نقش‌هایش حذف و کانال‌هایشان بسته می‌شوند.', 'Its roles go and their channels close.'), t('rmDo'), 'rmdev', {bad:true, more:D.Net.Token ? '' : `<div class="note">${T('برای بیرون انداختن دستگاه از شبکه، توکن Tailscale لازم است.', 'Kandoo needs a Tailscale token to throw the device out of the network.')}</div>${tokenForm()}`}),
  movestore:m => {
    const s = I.store[m.id], to = D.Stores.filter(x => x.ID !== m.id), {chans, photos, kept} = inSpace(m.id), at = to.find(x => x.ID === m.to), title = T(`انتقال از ${iso(esc(s?.Name))}`, `Move from ${iso(esc(s?.Name))}`);
    if(!to.length) return ask(title, T('اول فضای تازه‌ات را اضافه کن، بعد همین دکمه را بزن.', 'Add your new space first, then press this button again.'), t('addStore'), 'editstore');
    const people = [...new Set(chans.filter(c => at && at.Endpoint !== s.Endpoint && c.Open).map(c => c.PeerID))].map(id => I.peer[id]?.Name).filter(Boolean);
    return box(title, `<div class="sect">${T('به کدام فضا؟', 'To which space?')}</div><div class="rows picklist short">${to.map(x => pickRow(x.ID === m.to, 'm|to|' + x.ID, `<bdi>${esc(x.Name)}</bdi>`, `<bdi>${STORES[x.Kind]} · ${esc(x.Endpoint)}</bdi>`)).join('')}</div>
      <div class="sect">${T('چه چیزهایی می‌رود', 'What moves')}</div><p class="hint">${[chans.length && count(chans.length, 'کانال', 'channels') + T(' با پیام‌های منتظرش', ' with the messages that wait there'), kept.length && count(kept.length, 'پیام و فایل نگه‌داشته‌شده', 'kept messages and files') + ` (${bytes(kept.reduce((n, k) => n + k.Size, 0))})`, photos.length && count(photos.length, 'عکس آواتار', 'avatar pictures')].filter(Boolean).join(SEP()) || T('این فضا چیزی ندارد.', 'There is nothing in this space.')}</p>
      <p class="hint" style="margin-top:6px">${T('هر چیز اول در فضای تازه نوشته می‌شود و بعد از قبلی پاک می‌شود. اگر وسطش قطع شد، چیزی گم نمی‌شود و با زدن دوباره ادامه می‌دهد.', 'Everything is written to the new space first and only then deleted from the old one. If it stops halfway nothing is lost, and pressing again goes on.')}</p>
      ${people.length ? `<p class="note">${T(`قبول کردن فضای تازه با همکارهاست: ${few(people)}. کندو یک بار از هر کدام می‌پرسد. تا آن موقع پیام‌ها نزد خودشان می‌ماند و وقتی هر دو مک روشن باشند می‌رسد.`, `Your colleagues have to accept the new space: ${few(people)}. Kandoo asks each of them once. Until then messages stay with them and arrive while both Macs are on.`)}</p>` : ''}
      ${D.Devices.length ? `<p class="note">${T('این فقط برای همین مک است. اگر مک دیگرت هم از این فضا استفاده می‌کند، آنجا هم یک بار منتقلش کن.', 'This is for this Mac only. If your other Mac uses this space too, move it there as well.')}</p>` : ''}
      <div class="rows" style="margin-top:8px">${tog(T(`بعد از انتقال، ${iso(esc(s.Name))} از کندو برداشته شود`, `Take ${iso(esc(s.Name))} out of Kandoo afterwards`), m.drop, 'm|drop|' + (m.drop ? '' : 1), T('فقط اگر همه چیز رفته باشد', 'Only when everything has moved'))}</div>
      ${row2(btn(T('انتقال همه', 'Move everything'), 'movestore', 'pri', at ? '' : 'disabled') + cancel())}`, {w:520});
  },
  rmstore:m => ask(t('rmStoreTitle', esc(I.store[m.id]?.Name)), t('rmStoreBody'), t('rmDo'), 'rmstore', {bad:true, more:lostPhotos(m.id)}),
  storechan:m => { const free = D.chans.filter(c => c.PeerID && !c.DeviceID && c.StoreID !== m.id); return box(t('addChanToStore'), `<div class="rows" style="margin-top:12px">${free.map(c => `<button class="lrow" data-a="chanstore|${c.ID}|${m.id}"><span class="l" style="color:var(--accent-ink);font-weight:600">${esc(chTitle(c))}</span><span class="v">${I.store[c.StoreID] ? T('الان: ', 'now: ') + esc(I.store[c.StoreID].Name) : ''}</span></button>`).join('') || none(t('allChansSet'))}</div>`); },
  backup:() => box(t('backup'), `<p class="quiet" style="margin-top:8px">${T('با این رمز قفل می‌شود. اگر گمش کنی، فایل دیگر باز نمی‌شود.', 'It is locked with this password. Without it nobody can open the file, you included.')}</p><div class="rows" style="margin-top:10px">${pw('b-pw', T('رمز، دست‌کم ۸ حرف', 'Password, at least 8 characters'))}${pw('b-pw2', T('دوباره', 'Again'))}</div>${row2(btn(t('backupMake'), 'backup', 'pri') + cancel())}`, {w:480}),
  restore:() => box(t('restoreTitle'), `<p class="quiet" style="margin-top:8px">${t('restoreNote')}</p><div class="rows" style="margin-top:10px">${pw('b-pw', T('رمز فایل', 'Password of the file'))}</div>${row2(btn(t('restoreDo'), 'restore', 'pri') + cancel())}`, {w:480}),
  snooze:m => { const p = I.proj[S.project], held = snoozed(m.scope); return box(t('snooze'), `<p class="quiet" style="margin-top:8px">${T('پیام‌ها می‌آیند و در صف می‌مانند. نه نشانی، نه اعلانی، و تا برنگردانی چیزی به ایجنت نمی‌رسد.', 'Messages keep arriving and wait in the queue. No badge, no notification, nothing reaches an agent until you resume.')}</p>
    ${p ? `<div class="sect">${t('snoozeScope')}</div>${seg([['all', t('scopeAll')], ['project:' + p.ID, t('scopeProj', esc(p.Name))]], m.scope, 'm|scope')}` : ''}${held ? `<p class="hint" style="margin-top:10px;color:var(--accent-ink)">${t('snoozeOn', when(held))}</p>` : ''}
    ${row2(btn(t('snoozeHour'), 'snz|1|' + m.scope, 'pri') + btn(t('snoozeTomorrow'), 'snz|2|' + m.scope) + (held ? btn(t('snoozeOff'), 'unsnooze|' + m.scope) : '') + cancel())}<p class="hint" style="margin-top:12px">${T('برای نگه داشتن فقط یک کانال، از تنظیمات همان کانال.', 'To hold a single channel, use the settings of that channel.')}</p>`, {w:460}); },
  keys:() => { const k = (key, l) => `<div class="lrow"><span class="l">${l}</span><span class="v"><kbd dir="ltr" style="border:1px solid var(--line2);border-radius:3px;padding:1px 6px">${key}</kbd></span></div>`;
    return box(t('shortcuts'), `<div style="display:grid;grid-template-columns:repeat(auto-fit,minmax(250px,1fr));gap:0 28px;align-items:start;margin-top:14px"><div class="rows">${k('↑ ↓', t('keyNav'))}${k('↵', t('keyOk'))}${k('⌫', t('keyNo'))}${k('⌘1', t('pending'))}${k('⌘2', t('all'))}${k('⌘3', t('taskBoard'))}${k('⌘4', t('chats'))}${k('⌘K', t('keyPal'))}${k('⌘N', t('keyNew'))}${k('⌘,', t('prefs'))}${k('⇧⌘D', t('keySay'))}${k('⌘ +', t('keyIn'))}${k('⌘ −', t('keyOut'))}${k('⌘ 0', t('keyZero'))}${k('?', t('keyHelp'))}${k('Esc', t('keyEsc'))}</div><div><div class="sect" style="margin-top:0">${T('روی تختهٔ کارها', 'On the task board')}</div><div class="rows">${k('← ↑ ↓ →', T('رفتن بین کارت‌ها', 'Go between the cards'))}${k('↵', T('باز کردن کارت', 'Open the card'))}${k('S', T('شروع یا ادامهٔ کار', 'Start the task or go on'))}${k('P', T('توقف کار', 'Stop the task'))}${k('⇧P', T('توقف صف', 'Stop the line'))}${k('C', t('newTask'))}${k('⌥↑ ⌥↓', T('جابه‌جا کردن کارت', 'Move the card'))}</div><div class="sect">${T('در تماس', 'In a call')}</div><div class="rows">${k('⌘D', T('بستن و باز کردن میکروفون', 'Microphone on and off'))}${k('Space', T('حرف زدن با میکروفون بسته، تا وقتی نگه داری', 'Talk with a closed microphone, while you hold it'))}${k('⌘E', T('روشن و خاموش کردن دوربین', 'Camera on and off'))}${k('⌃⌘T', T('شروع و پایان اشتراک صفحه', 'Start and stop sharing the screen'))}${k('⌃⌘F', T('تمام‌صفحه', 'Full screen'))}${k('⇧M', T('پنجرهٔ جدا برای تماس، و برگشت', 'A window of its own for the call, and back'))}</div></div></div>`, {w:760}); },
  speech:m => box(speechTitle(), speechAsk(m), {w:460}),
  palette:() => box(t('keyPal'), `<div class="palq"><input id="pq" placeholder="${t('palettePh')}" aria-label="${t('palettePh')}" value="${esc(S.m.q || '')}" data-live="mq" autocomplete="off">${cross()}</div><div class="rows">${paletteHits().map(([k, n, a], i) => `<button class="lrow ${i === (S.m.at || 0) ? 'on' : ''}" data-a="${a}" style="margin:0;border-radius:0"><span class="l">${txt(n)}</span><span class="v">${k}</span></button>`).join('') || `<p class="quiet" style="padding:14px">${t('emptySearch')}</p>`}</div>`, {bare:true, top:true, cls:'pal', w:520}),
};
export const modal = () => S.modal ? DIALOGS[S.modal]?.(S.m) || '' : '';
