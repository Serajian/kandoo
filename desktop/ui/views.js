// The pages of the window. Each returns HTML, and data-a names what a click does.
import {grip} from './widths.js';
import {D, I, S, T, t, fa, esc, txt, count, kind, zero, when, exact, bytes, SEP, iso, names, KINDS, AGENTS, GITS, STORES, LANG,
  roleName, projOf, projRoles, wsProjects, chansOf, chansOfRole, sessions, oldSkills, deviceName, chKind, sideOf, otherEnd, endName, chTitle, chState, chBad,
  sharesOf, sharedWith, isAside, few, remotesOf, apart, remoteName, theirRoles, between, linkedTo, peerName, incoming, link, asking, isIn, isOut, needsMe, endOf, whoWrote, route, person, byHand, statusText, statusClass, threads, threadOf, pending, decided, msgsOf, msgsOfRole, msgsOfWs, pendP, waitsIn, errP, anyErr,
  snoozed, sizeOf, inStore, canWipe, MAG, FLASK, CLIP, LAPTOP, CLOUD, TRASH, GEAR, HUSH, HELP, HEX, TALK, BOARD, homesOf, homeName, agentName, agentsOf, sessName, finds, ownRoles, inSpace} from './data.js';
import {helpOpen} from './help.js';
import {filterLine, lately} from './pick.js';
import {desk, first, isOpen} from './desk.js';
import {mark} from './marks.js';
import {arrange, hand, wire} from './map.js';
import {speechPart} from './speech.js';
import {checks, inside, mine, needs, jobOf, projTasks, who} from './tasks.js';
import {undecided, wants, offeredName} from './far.js';
import {way} from './way.js';
import {commandPart} from './run.js';
import {agentAt, agentBtn, agentHint, agentWord} from './wake.js';
import {phonePart} from './phones.js';
import {APART, CAM, MIC, SPEAKER, svg} from './call.js';

export const sw = (on, action, label, off) => `<button class="sw ${on ? 'on' : ''}" role="switch" aria-checked="${!!on}" aria-label="${esc(label)}" data-a="${action}" ${off ? 'disabled' : ''}><i></i></button>`;
export const seg = (options, cur, action) => `<div class="seg">${options.map(([v, l]) =>
  `<button class="${v === cur ? 'on' : ''}" aria-pressed="${v === cur}" data-a="${action}|${v}">${l}</button>`).join('')}</div>`;
export const lrow = (l, note, right, extra = '') => `<div class="lrow"><span class="l">${l}${note ? `<span class="path" style="direction:inherit">${note}</span>` : ''}${extra}</span>${right}</div>`;
export const tog = (l, on, action, note) => lrow(l, note, sw(on, action, l));
export const btn = (label, action, cls = '', attr = '') => `<button class="btn ${cls}" data-a="${action}" ${attr}>${label}</button>`;
const addRow = (label, action, note = '') => `<button class="lrow" data-a="${action}"><span class="l" style="color:var(--accent-ink);font-weight:600">${label}</span><span class="v">${note}</span></button>`;
const said = key => S.msg[key] ? `<span class="path" role="status" style="direction:inherit;color:var(--${S.msg[key].bad ? 'bad' : 'good-ink'})">${txt(S.msg[key].text)}</span>` : '';
const empty = (text, button = '') => `<p class="quiet" style="padding:14px 0">${text}</p>${button ? `<div class="row2">${button}</div>` : ''}`;
const inp = (id, value, o = {}) => `<input id="${id}" class="field ${o.ltr ? 'ltr' : ''} ${o.cls || ''}" value="${esc(value)}" type="${o.type || 'text'}" style="max-width:${o.w || '260px'}"
  placeholder="${esc(o.ph || '')}" aria-label="${esc(o.label || '')}" autocomplete="off" spellcheck="false" ${o.save ? `data-save="${o.save}"` : ''} ${o.enter ? `data-enter="${o.enter}"` : ''}>`;
export {inp};
// finder is the search field above a list, once there is something to search.
export const finder = (n, q, live, label, enter = '') => n > 1 ? `<input id="find-${live}" class="srch" style="margin-top:12px" placeholder="${label}" aria-label="${label}" value="${esc(q || '')}" data-live="${live}" ${enter && `data-enter="${enter}"`} autocomplete="off" spellcheck="false">` : '';
export const homeSelect = (id, a, cur, attr) => `<select id="${id}" class="field" ${attr} aria-label="${t('whichHome')}">${['', ...new Set([...homesOf(a).map(h => h.Dir), cur].filter(Boolean))].map(d => `<option value="${esc(d)}" ${d === cur ? 'selected' : ''}>${esc(homeName(a, d))}</option>`).join('')}</select>`;
const noHit = () => `<p class="quiet" style="padding:10px 0">${t('noHit')}</p>`;
const roles = n => count(n, 'نقش', n === 1 ? 'role' : 'roles'), chans = n => count(n, 'کانال', n === 1 ? 'channel' : 'channels');
// A zero says nothing, so it is not written.
const join = (...parts) => parts.filter(Boolean).join(SEP());
const rolesIn = id => { const n = projRoles(id).length + remotesOf(id).length; return n ? roles(n) : T('هنوز بی‌نقش', 'no roles yet'); };
const withWhom = id => { const who = sharedWith(id); return who.length ? SEP() + T('مشترک با ', 'shared with ') + few(who) : ''; };
// lookBtn is the avatar of something, and opens the dialog that changes it.
const lookBtn = (x, size = 'big') => `<button class="look" data-a="look|${x.ID}" data-tip="${t('changeLook')}" aria-label="${t('changeLook')}">${mark(x, size)}</button>`;
const shortPath = dir => dir.split('/').length > 4 ? '…/' + dir.split('/').slice(-2).join('/') : dir;
// ico is a button that is only a picture, with its name as a tip.
export const ico = (icon, label, action, on, attr = '') => `<button class="ico ${on ? 'on' : ''}" data-a="${action}" data-tip="${label}" aria-label="${label}" ${attr}>${icon}</button>`;
// PEN writes a new message, in the channel with this ID when there is one. It looks the same on every page.
const PEN = id => ico(svg('<path d="M9.4 4H5.2a1.8 1.8 0 0 0-1.8 1.8v9a1.8 1.8 0 0 0 1.8 1.8h9a1.8 1.8 0 0 0 1.8-1.8v-4.2"/><path d="M14.9 3.1A1.5 1.5 0 0 1 17 5.2l-6.6 6.6-2.8.7.7-2.8Z"/>', 18), t('newMsg'), id ? 'compose|' + id : 'compose', true);
const SHARE = svg('<circle cx="8" cy="6.6" r="3"/><path d="M2.8 16.4a5.2 5.2 0 0 1 10.4 0M15.4 7.4v5M12.9 9.9h5"/>', 18), PLUS = svg('<path d="M10 4.4v11.2M4.4 10h11.2"/>', 14);
// head is the top of a workspace or a project. What sits on another device of the user is shared there.
const spaceHead = (x, kind, sub, more = '', after = '') => `<div class="head"><div class="row2 htop"><h1 class="withmk">${lookBtn(x)}<span>${esc(x.Name)}</span></h1><span class="row2 icons">${more}${x.DeviceID ? '' : ico(SHARE, t('share'), `share|${kind}|${x.ID}`)}${after}</span></div><p class="sub">${sub}${kind === 'ws' ? '' : withWhom(x.ID)}</p></div>`;
const elsewhere = x => x?.DeviceID ? T('روی ', 'on ') + deviceName(x.DeviceID) : '';

const roleMark = (r, size = '') => mark(r, size, roleState(r));

/* ---------- sidebar ---------- */
// The open page is the only one with a ground. What a coloured dot means is said to those who do not see it.
const nav = (on, more = '') => `class="nav ${more} ${on ? 'on' : ''}" ${on ? 'aria-current="page"' : ''}`;
// The pages at the top have a key each, by their place: ⌘1 is the first. The sidebar shows them while ⌘ is held.
export const MAINS = ['pending', 'all', 'tasks', 'chats'];
const keys = page => `data-keys="⌘${MAINS.indexOf(page) + 1}" aria-keyshortcuts="Meta+${MAINS.indexOf(page) + 1}"`, keyOf = page => `<kbd dir="ltr" aria-hidden="true">⌘${MAINS.indexOf(page) + 1}</kbd>`;
const dotSays = state => state ? `<span class="vh">${{err:T('خطا', 'Problem'), live:T('ایجنت باز', 'Agent open'), wait:T('منتظر تو', 'Waits for you')}[state]}</span>` : '';
const roleState = r => r.InstallError ? 'err' : sessions(r.ID).length ? 'live' : '';
// Of a group with very many the sidebar shows a few: what waits for the user, then what was worked on last. The open one is always there.
export const FEW = 5;
function short(key, all, row, open, waits, of, more){
  if(all.length <= FEW) return all.map(row).join('');
  const first = lately(all, of).map(x => [x, !!waits(x.ID)]).sort((a, b) => b[1] - a[1]).map(([x]) => x), most = S.sideMore[key] || FEW;
  const shown = first.filter((x, i) => i < most || x.ID === open), rest = all.length - shown.length;
  return shown.map(row).join('') + (rest ? `<button class="nav sub others" data-a="sidemore|${key}"><span class="l">${more(rest)}</span></button>` : '');
}
// sideHits are the spaces, projects and roles with every word in their name or in that of where they are, the nearest name first.
function sideHits(){
  const words = S.sideq.trim().split(/\s+/), all = texts => words.every(w => finds(w, ...texts));
  const place = p => isAside(p.ID) ? T('کنار گذاشته‌شده', 'Set aside') : I.ws[p.WorkspaceID]?.Name || t('noSpace');
  return [...D.Workspaces.map(x => ['ws', x, T('فضای کاری', 'Workspace')]), ...D.Projects.map(x => ['project', x, place(x)]), ...D.roles.map(x => ['role', x, projOf(x.ID)?.Name || ''])]
    .filter(([, x, where]) => all([x.Name, where])).map(h => [all([h[1].Name]) ? 0 : 1, h]).sort(([a, x], [b, y]) => a - b || x[1].Name.length - y[1].Name.length).map(([, h]) => h);
}
const HITS = 12;
function sideFound(){
  const all = sideHits(), rest = all.length - HITS;
  return all.slice(0, HITS).map(([kind, x, where]) => `<button class="nav sub" data-a="${kind}|${x.ID}">${mark(x)}<span class="l" dir="auto">${esc(x.Name)}</span><span class="place" dir="auto">${esc(where)}</span></button>`).join('')
    + `<p class="hint" role="status" style="padding:6px 9px">${!all.length ? t('noHit') : rest > 0 ? T(`${fa(rest)} تای دیگر هم هست. دقیق‌تر بنویس.`, `${rest} more. Type more of the name.`) : ''}</p>`;
}
// arrow opens and closes a row of the sidebar without leaving the page. The keyboard does it with a second press on the row.
const arrow = id => `<span class="fold" data-a="fold|${id}" aria-hidden="true">${S.open[id] ? '▾' : T('◂', '▸')}</span>`;
export function sidebar(){
  // held counts the messages of a project that wait for the user, asked are the projects where anything does.
  const held = {}, wanting = new Set(D.Jobs.filter(needs).map(j => j.ProjectID)), asked = id => held[id] || wanting.has(id);
  pending().forEach(m => { const id = waitsIn(m); held[id] = (held[id] || 0) + 1; });
  // mated are the roles of colleagues in a project that have a channel to it, and chanAt says whether the page shows that of one of them.
  const mated = p => { const mates = remotesOf(p.ID); return theirRoles(p.ID).filter(cs => mates.some(r => r.RoleID === cs[0].Remote.RoleID)); };
  const chanAt = (p, cs) => S.view === 'project' && S.pTab === 'chan' && isOpen('set:' + p.ID) && cs.some(x => x.ID === S.chan);
  const projRow = p => {
    const on = (S.view === 'project' || S.view === 'role') && S.project === p.ID, n = held[p.ID] || 0, state = errP(p.ID) ? 'err' : projRoles(p.ID).some(r => sessions(r.ID).length) ? 'live' : '';
    const bell = r => r.CardNew || r.Skill ? '<span class="bell"></span>' + dotSays('wait') : '';
    const all = [...projRoles(p.ID).map(r => ({ID:r.ID, waits:r.CardNew || r.Skill, html:`
      <button ${nav(S.view === 'role' && S.role === r.ID, 'sub')} data-a="role|${r.ID}">${roleMark(r)}<span class="l" dir="auto">${esc(r.Name)}</span>${dotSays(roleState(r))}
        ${bell(r)}</button>`})), ...theirs(p)];
    const sole = all.length === 1 && projRoles(p.ID)[0]; // a project with one role is that role: one click, nothing to open
    return `<button ${nav(on && (sole || S.view === 'project') && !mated(p).some(cs => chanAt(p, cs)), on ? 'sub in' : 'sub')} draggable="${!p.DeviceID}" data-drag="${p.ID}" data-a="${sole ? 'role|' + sole.ID : 'project|' + p.ID}" data-tip="${esc(elsewhere(p))}" ${all.length > 1 || all.length && !sole ? `aria-expanded="${!!S.open[p.ID]}"` : ''}>
      ${mark(p, '', state)}<span class="l" dir="auto">${esc(p.Name)}</span>${dotSays(state)}${sole && sole.Name !== p.Name ? `<span class="place" dir="auto">${esc(sole.Name)}</span>` : ''}
      ${n ? `<span class="cnt">${fa(n)}</span>` : ''}${sole ? bell(sole) : all.length ? arrow(p.ID) : ''}</button>` + (all.length && !sole && S.open[p.ID] ? `<div class="tree" data-key="in ${p.ID}">${
      short(p.ID, all, x => x.html, S.view === 'role' ? S.role : all.find(x => x.on)?.ID, id => all.find(x => x.ID === id).waits, j => j.RoleID, n => T(`${fa(n)} نقش دیگر`, `${n} more ${n === 1 ? 'role' : 'roles'}`))}</div>` : '');
  };
  // Only who belongs to the project. A role of another project that has a channel with it is under its channels.
  const theirs = p => { const mates = remotesOf(p.ID), all = mated(p); return all.map(cs => {
    const c = cs[0], who = peerName(c);
    const own = cs.map(x => roleName(sideOf(x, p.ID).RoleID)).join(T('، ', ', ')), tip = T(`نقش ${who}، کانال با ${own}`, `A role of ${who}, channel with ${own}`);
    return {ID:cs[0].Remote.RoleID, on:chanAt(p, cs), waits:cs.some(chBad), html:`<button ${nav(chanAt(p, cs), 'sub')} data-a="gochan|${c.ID}" data-tip="${esc(tip)}"><span aria-hidden="true" style="display:flex">${theirFace(c.PeerID, c.Remote)}</span><span class="l" dir="auto">${esc(c.Remote.Role)}</span>
      ${cs.some(chBad) ? '<span class="pdot err"></span>' + dotSays('err') : ''}<span class="who"><bdi>${esc(who)}</bdi></span></button>`}; }).concat(mates.filter(r => !all.some(cs => cs[0].Remote.RoleID === r.RoleID)).map(r => { // and those without a channel to this project
    const who = esc(I.peer[r.peer]?.Name || '?');
    return {ID:r.RoleID, html:`<button class="nav sub far" data-a="remote|${r.RoleID}" data-tip="${T(`نقش ${who} در این پروژه`, `A role of ${who} in this project`)}"><span aria-hidden="true" style="display:flex">${theirFace(r.peer, r)}</span><span class="l" dir="auto">${esc(r.Role)}<small><bdi>${who}</bdi> · ${linked(r) ? T('کانال باز', 'open channel') : T('بدون کانال', 'no channel')}</small></span></button>`}; })); };
  const at = S.view === 'project' || S.view === 'role' ? I.proj[S.project] : null;
  const moreProjects = n => T(`${fa(n)} پروژهٔ دیگر`, `${n} more ${n === 1 ? 'project' : 'projects'}`);
  const wsWaits = id => wsProjects(id).reduce((sum, p) => sum + (held[p.ID] || 0), 0), wsWants = id => wsProjects(id).some(p => asked(p.ID));
  const wsBlock = w => {
    const ps = wsProjects(w.ID), n = wsWaits(w.ID);
    return `<button ${nav(S.view === 'ws' && S.ws === w.ID, 'ws')} data-a="ws|${w.ID}" data-drop="${w.ID}" aria-expanded="${!!S.open[w.ID]}">
        ${mark(w)}<span class="l" dir="auto">${esc(w.Name)}</span>${n ? `<span class="cnt">${fa(n)}</span>` : ''}${arrow(w.ID)}
      </button>${S.open[w.ID] ? `<div class="tree" data-key="in ${w.ID}">${short(w.ID, ps, projRow, at?.ID, asked, j => j.ProjectID, moreProjects)}</div>` : ''}`;
  };
  const np = pending().length + asks().length, nAll = Object.keys(I.thread).length, loose = D.projects.filter(p => !I.ws[p.WorkspaceID]), away = D.Projects.filter(p => isAside(p.ID)), until = snoozed('all'), unread = D.Chats.reduce((n, r) => n + r.Unread, 0);
  const hold = until ? t('snoozeOn', when(until)) : t('snooze');
  const crowd = Math.max(D.Projects.length, D.Workspaces.length) > FEW, near = crowd && S.sideq.trim() && sideHits()[0], hit = near ? near[0] + '|' + near[1].ID : '';
  return `<aside class="side">
    <button ${nav(S.view === 'pending')} ${keys('pending')} data-a="go|pending"><span class="bell ${np ? '' : 'off'}"></span><span class="l">${t('pending')}</span>${np ? `<span class="cnt">${fa(np)}</span>` : ''}${keyOf('pending')}</button>
    <button ${nav(S.view === 'all')} ${keys('all')} data-a="go|all"><span class="pdot ${anyErr() ? 'err' : ''}"></span><span class="l">${t('all')}</span>${anyErr() ? dotSays('err') : ''}${nAll ? `<span class="n">${fa(nAll)}</span>` : ''}${keyOf('all')}</button>
    <button ${nav(S.view === 'tasks')} ${keys('tasks')} data-a="go|tasks"><span class="navico">${BOARD}</span><span class="l">${t('taskBoard')}</span>${mine() ? `<span class="cnt">${fa(mine())}</span>` : ''}${keyOf('tasks')}</button>
    <button ${nav(S.view === 'chats')} ${keys('chats')} data-a="go|chats"><span class="navico">${TALK}</span><span class="l">${t('chats')}</span>${unread ? `<span class="cnt">${fa(unread)}</span>` : ''}${keyOf('chats')}</button>
    ${crowd ? finder(2, S.sideq, 'sideq', T('نام فضا، پروژه یا نقش', 'Workspace, project or role'), hit) : ''}
    ${crowd && S.sideq.trim() ? sideFound() : `<div class="gl top"><span>${t('spaces')}</span>${ico(PLUS, t('newSpace'), 'open|newws')}</div>
    ${short('ws', D.Workspaces, wsBlock, S.view === 'ws' ? S.ws : at?.WorkspaceID, wsWants, j => I.proj[j.ProjectID]?.WorkspaceID, n => T(`${fa(n)} فضای دیگر`, `${n} more ${n === 1 ? 'workspace' : 'workspaces'}`))}
    <div class="gl top" data-drop=""><span>${t('noSpace')}</span>${ico(PLUS, t('newProject'), 'open|newproj')}</div>
    ${loose.length ? short('loose', loose, projRow, at?.ID, asked, j => j.ProjectID, moreProjects) : D.Projects.length ? `<p class="hint" style="padding:0 9px">${t('dragHint')}</p>` : ''}
    ${away.length ? `<button class="gl aside" data-a="asideopen" aria-expanded="${!!S.open.aside}"><span>${T('کنار گذاشته‌شده', 'Set aside')} ${fa(away.length)}</span><span aria-hidden="true">${S.open.aside ? '▾' : T('◂', '▸')}</span></button>${S.open.aside ? away.slice(0, ROWS).map(projRow).join('') + (away.length > ROWS ? `<button class="gl" data-a="asideall"><span>${T(`همهٔ ${fa(away.length)} پروژه`, `All ${away.length} projects`)}</span></button>` : '') : ''}` : ''}`}
    <div class="foot">
      <button class="ico ${S.view === 'prefs' ? 'on' : ''}" data-a="go|prefs" ${S.view === 'prefs' ? 'aria-current="page"' : ''} data-tip="${t('prefs')}" aria-label="${t('prefs')}">${GEAR}</button>
      <button class="ico ${until ? 'on' : ''}" data-a="open|snooze" data-tip="${hold}" aria-label="${hold}">${HUSH}</button>
      <button class="ico ${helpOpen() ? 'on' : ''}" data-a="help" data-tip="${T('راهنما', 'Help')}" aria-label="${T('راهنما', 'Help')}" aria-expanded="${helpOpen()}">${HELP}</button>
      <button class="ico" data-a="open|palette" data-tip="${t('keyPal')}" data-keys="⌘K" aria-label="${t('keyPal')}">${MAG}</button>
      <button class="ver" data-a="prefs|gen" data-tip="${T('نسخهٔ کندو', 'Version of Kandoo')}">${T('نسخهٔ ', 'Version ')}<bdi>${esc(D.Version)}</bdi></button>
    </div>
  </aside>${grip('side')}`;
}

/* ---------- messages ---------- */
export function avatar(m, big){
  const c = I.chan[m.ChannelID], p = !I.role[m.FromRole] && c && I.peer[c.PeerID];
  if(I.role[m.FromRole]?.Person) return face(D.Me, big);
  if(I.role[m.FromRole]) return mark(I.role[m.FromRole], big ? 'big' : '');
  return face(p, big);
}
export const face = (p, big) => `<span class="av ${big ? 'big' : ''}">${p?.Avatar?.startsWith('data:image/') ? `<img src="${esc(p.Avatar)}" alt="">` : esc([...(p?.Name || '?')][0])}</span>`;
// theirFace is the avatar a colleague gave a role, or their own face until then.
export const theirFace = (peer, r) => r?.Avatar ? mark({ID:r.RoleID, Name:r.Role, Avatar:r.Avatar}) : face(I.peer[peer]);
const flag = '<span class="flag">', urgentFlag = () => flag + t('urgent') + '</span>';

function threadRow(th){
  const m = th.root, x = th.err || th.ask || th.last;
  const rem = th.all.reduce((n, y) => n + y.Reminders.length, 0), files = th.all.reduce((n, y) => n + y.Files.length, 0);
  return `<button class="row ${S.sel === th.id ? 'on' : ''}" data-a="sel|${th.id}">
    <span class="rtop">${avatar(m)}<span class="rwho"><bdi>${esc(whoWrote(m))}</bdi>${byHand(m)}</span>
      ${th.urgent ? urgentFlag() : ''}<span class="rwhen">${when(th.last.CreatedAt)}</span></span>
    <span class="rttl" dir="auto">${txt(m.Title)}</span>
    <span class="rroute">${kind(m.Kind)} · ${route(m)}</span>
    <span class="rstat ${statusClass(x)}">${x.Error ? '<i class="bell red"></i>' : needsMe(x) ? '<i class="bell"></i>' : x.Status === 'done' ? '<i class="tick">✓</i>' : ''}
      ${statusText(x)}${th.all.length > 1 ? SEP() + count(th.all.length, 'پیام', 'messages') : ''}${rem ? SEP() + count(rem, 'یادآوری', 'reminders') : ''}${files ? SEP() + count(files, 'پیوست', 'files') : ''}</span>
  </button>`;
}

export function decide(m, compact){
  const wait = I.wait[m.ID];
  if(wait) return `<p class="wait">${T('تصمیمت فرستاده می‌شود وقتی ', 'Your decision goes out once ')}<bdi>${esc(deviceName(wait.DeviceID))}</bdi>${T(' روشن شود', ' is on')}</p>`;
  if(jobOf(m)?.State === 'inbox') return btn(T('الان انجام بده', 'Do it now') + ' <kbd>↵</kbd>', 'ok|' + m.ID, 'pri') + btn(T('برای بعد', 'For later'), 'later|' + m.ID) + btn(t('reject') + ' <kbd>⌫</kbd>', 'no|' + m.ID);
  const yes = compact ? t('approveShort') : m.Status === 'held' ? T('بگذار برود', 'Let it go') : t('approve');
  return btn(yes + ' <kbd>↵</kbd>', 'ok|' + m.ID, 'pri') + btn(t('reject') + ' <kbd>⌫</kbd>', 'no|' + m.ID);
}
const reason = m => I.wait[m.ID] ? '' : `<input id="why-${m.ID}" class="field" style="margin-top:12px" placeholder="${t('reasonPh')}" aria-label="${t('reasonPh')}" data-enter="no|${m.ID}">`;
// whyNot asks for the reason on a card that has no room for it until then.
export const whyNot = m => `<div class="whynot" data-key="why ${m.ID}"><label class="hint" for="why-${m.ID}">${t('reasonPh')}</label><input id="why-${m.ID}" class="field" data-enter="no|${m.ID}" autocomplete="off">
  <div class="row2" style="margin-top:9px">${btn(T('رد کن', 'Reject it'), 'no|' + m.ID, 'del')}${btn(t('cancel'), 'nono', 'quiet')}</div></div>`;

export function fileList(m){
  if(!m.Files.length) return '';
  const gone = f => m.Wiped ? t('cleared') : I.role[m.ToRole]?.DeviceID || I.role[m.FromRole]?.DeviceID ? T('روی دستگاه دیگر', 'on another device') : T('در راه', 'on its way');
  return `<div class="sect">${t('attachments')}</div>` + m.Files.map(f => `<div class="att"><span style="color:var(--mut)">${CLIP}</span><span class="n"><bdi>${esc(f.Name)}</bdi></span>
    <span class="s">${bytes(f.Size)}</span>${f.Here && !m.Wiped && S.phone ? '' : f.Here && !m.Wiped ? btn(T('نشان دادن در Finder', 'Show in Finder'), 'file|' + f.ID, 'quiet', 'style="padding:4px 10px"') : `<span class="s">${gone(f)}</span>`}</div>`).join('');
}

// signedOut warns about the agents of a role on this device that nobody is signed in to.
const signedOut = (r, agents) => r?.DeviceID || !r ? '' : agents.map(a => [a, a === r.DefaultAgent ? r.Home : '']).filter(([a, h]) => D.SignedOut[(a + ' ' + h).trim()]).map(([a, h]) => `<p class="errbox" style="margin:14px 0">${T(`به ${agentName(a, h)} وارد نشده‌ای. تا وارد نشوی به پیام‌ها جواب نمی‌دهد.`, `You are not signed in to ${agentName(a, h)}. It cannot answer messages until you are.`)}<br>
  ${btn(T('ورود در ترمینال', 'Sign in, in Terminal'), 'signin|' + a + '|' + esc(h), '', 'style="margin-top:8px"')}</p>`).join('');

export function trail(m){
  const c = I.chan[m.ChannelID], to = I.role[m.ToRole], j = jobOf(m), out = [];
  if(to && ['approved', 'delivered'].includes(m.Status)) out.push(signedOut(to, [to.DefaultAgent]));
  if(m.Error) out.push(`<p class="errbox">${t('errRetry')}<br><bdi>${esc(m.Error)}</bdi></p>`);
  else if(m.Status === 'sent' && c && (!c.Online || c.Problem)) out.push(`<p class="hint">${esc(chState(c))}</p>`);
  if(m.Status === 'approved' && j && !j.Asked) out.push(`<p class="hint">${T('این کار روی تخته است و هنوز شروع نشده.', 'This task is on the board and has not started yet.')}</p><div class="row2" style="margin:10px 0">${btn(T('دیدن کار', 'Look at the task'), 'gojob|' + j.ID)}</div>`);
  else if(m.Status === 'approved' && to && !['', 'open'].includes(agentAt(to))) out.push(`<p class="hint">${agentHint(to)} ${agentAt(to) === 'waking' ? '' : to.OpenSession && agentAt(to) !== 'deaf'
    ? T('کندو خودش بازش می‌کند.', 'Kandoo opens it by itself.')
    : T('پیام تا آن موقع در صندوق می‌ماند.', 'Until then the message stays in the mailbox.')}</p><div class="row2" style="margin:10px 0">${agentBtn(to)}</div>`);
  if(m.Status === 'rejected' && m.Reason) out.push(`<p class="hint">${T('دلیل رد: ', 'Reason: ')}${txt(m.Reason)}</p>`);
  if(m.DecidedOn && m.DecidedOn !== D.DeviceName) out.push(`<p class="hint">${m.Status === 'rejected' ? T('رد شد از ', 'Rejected on ') : t('approvedOn', '')}<bdi>${esc(m.DecidedOn)}</bdi></p>`);
  if(m.Reminders.length) out.push(`<div class="sect">${t('reminders')}</div><p class="quiet">${m.Reminders.map(exact).join(' · ')}</p>`);
  return out.join('');
}
const cleared = m => m.Wiped ? `<p class="hint">${T('متن و پیوست‌های این پیام پاک شده است.', 'The body and files of this message were cleared.')}</p>` : '';

export function acts(m){
  const c = I.chan[m.ChannelID], open = c?.Open, out = [];
  if(needsMe(m)) out.push(decide(m));
  else {
    if(m.Status === 'rejected' && isIn(m)) out.push(btn(t('backPending'), 'reopen|' + m.ID, 'quiet'));
    if(isIn(m) && open && m.Kind !== 'cancel') out.push(btn(t('reply'), 'reply|' + m.ID));
    if(isOut(m) && open && m.Status === 'waiting' && ['question', 'task'].includes(m.Kind))
      out.push(btn(T('یادآوری کن', 'Send a reminder'), 'remind|' + m.ID, 'quiet'));
  }
  return out.length ? `<div class="row2" style="margin-top:16px">${out.join('')}</div>${needsMe(m) ? reason(m) : ''}` : '';
}

export function storeLine(ms){
  const kept = ms.flatMap(inStore), spaces = [...new Set(kept.map(k => I.store[k.StoreID]?.Name).filter(Boolean))];
  const owner = I.chan[ms[0].ChannelID]?.DeviceID, all = ms.every(m => m.Wiped);
  const c = I.chan[ms[0].ChannelID], me = c?.Sides.find(s => [ms[0].FromRole, ms[0].ToRole].includes(s.RoleID));
  const where = all ? t('cleared') : spaces.length ? t('whereR2', spaces.join(SEP())) : owner ? T('روی ', 'On ') + deviceName(owner) : t('whereLocal');
  return `<div class="storeline">${me ? `<button class="where" data-a="gochan|${c.ID}" data-tip="${T('کانالی که این پیام از آن آمده', 'The channel of this message')}">${WIRE} ${T('کانال', 'Channel')} <bdi>${esc(chanName(c, me))}</bdi></button>` : ''}<span class="where">${spaces.length ? CLOUD : LAPTOP} ${txt(where)}</span>
    ${ms.some(canWipe) ? btn(TRASH + ' ' + t('delHere'), 'open|wipe|' + ms[0].ThreadID, 'del', 'style="padding:5px 12px"') : ''}</div>`;
}

// conditions belong to what the user says yes to, like the text itself.
export const conditions = m => m.Checks?.length ? `<div class="sect">${T('شرط تمام شدن', 'Done when')}</div>${checks(m.Checks.map(Text => ({Text})))}` : '';
export function threadBody(th, title = 'h1'){
  const m = th.root, focus = th.err || th.ask || th.last;
  const steps = ['stepSent', 'stepGot', 'stepWait', 'stepHand', 'stepDone'];
  const at = {held:0, sent:0, waiting:2, approved:3, rejected:2, delivered:3, done:4}[focus.Status];
  return `<div class="head">
      <div class="row2" style="gap:11px">${avatar(m, true)}
        <div><div style="font-size:var(--t3);font-weight:600"><bdi>${esc(whoWrote(m))}</bdi>${byHand(m)}</div>
          <div class="hint">${kind(m.Kind)} · ${route(m)} · <time datetime="${m.CreatedAt}" data-tip="${exact(m.CreatedAt)}">${when(m.CreatedAt)}</time></div></div>
        ${th.urgent ? `<span style="margin-inline-start:auto">${urgentFlag()}</span>` : ''}${I.chan[m.ChannelID]?.Test ? `<span class="tagm">${t('testLabel')}</span>` : ''}</div>
      <${title} dir="auto" style="margin-top:14px">${txt(m.Title)}</${title}></div>
    ${cleared(m)}<p class="p" dir="auto">${esc(m.Body)}</p>${conditions(m)}${fileList(m)}${trail(m)}${acts(m)}
    ${th.all.slice(1).map(r => `<div class="reply ${isOut(r) ? 'me' : ''}">
      <div class="hint"><bdi>${esc(whoWrote(r))}</bdi>${byHand(r)} · ${kind(r.Kind)} · <span data-tip="${exact(r.CreatedAt)}">${when(r.CreatedAt)}</span> · <span class="${needsMe(r) ? 'cnt' : ''}">${statusText(r)}</span></div>
      ${r.Title && r.Title !== m.Title ? `<div dir="auto" style="font-weight:600;margin-top:5px">${txt(r.Title)}</div>` : ''}
      ${cleared(r)}<p class="quiet body" dir="auto" style="margin-top:5px">${esc(r.Body)}</p>${conditions(r)}${fileList(r)}${trail(r)}${acts(r)}</div>`).join('')}
    ${person(focus, focus.ToRole) ? '' : `<div class="steps">${steps.map((o, i) => `<span class="${i === at ? 'now' : ''}">${focus.Status === 'rejected' && i === 2 ? t('stRej') : t(o)}</span>`).join('')}</div>`}
    ${storeLine(th.all)}`;
}
const detail = th => `<section class="detail" data-key="${th?.id || 'none'}" aria-label="${T('جزئیات پیام', 'Message')}">${th ? threadBody(th) : `<div class="head"><h1>${t('noneHere')}</h1></div>`}</section>`;

function eventRow(e){
  const r = I.role[e.RoleID];
  return `<button class="row ${S.sel === e.ID ? 'on' : ''}" data-a="sel|${e.ID}"><span class="rtop"><span class="pdot ${e.Code === 'repo.failed' ? 'err' : ''}"></span>
    <span class="rwho">${t({agents:'notifAgents', devices:'notifDevices', repo:'notifRepo', channels:'notifChannels'}[e.Topic] || e.Topic)}${r ? ' · ' + esc(r.Name) : ''}</span><span class="rwhen">${when(e.At)}</span></span>
    <span class="rttl" style="font-weight:500">${txt(e.Text)}</span></button>`;
}
function eventDetail(e){
  if(!e) return detail(null);
  const r = I.role[e.RoleID];
  return `<section class="detail" data-key="${e.ID}"><div class="head"><h1>${txt(e.Text)}</h1><p class="sub">${exact(e.At)}${r ? ' · ' + esc(names(projOf(r.ID)?.Name, r.Name)) : ''}</p></div>
    <div class="row2">${e.URL ? btn(T('باز کردن در مرورگر', 'Open in the browser'), 'url|' + e.ID, 'pri') : ''}${r && !r.Removed ? btn(T('صفحهٔ نقش', 'Open the role'), 'role|' + r.ID, 'quiet') : ''}</div></section>`;
}

// The filters offer what is there: the projects, people and roles of these messages. A role of a colleague may be of a project that is not shared.
const ends = m => [m.FromRole, m.ToRole];
const projAt = (m, id) => { const own = I.role[id]?.ProjectID || I.remote[id]?.project, name = own ? '' : endOf(m, id).project; return own || name && 'x' + encodeURIComponent(name); };
const byPerson = m => !!(m.Manual || person(m, m.FromRole));
function groups(ms){
  const projs = {}, who = {}, rs = {};
  ms.forEach(m => ends(m).forEach(id => {
    const e = endOf(m, id), at = projAt(m, id);
    if(at) projs[at] ||= I.proj[at]?.Name || e.project;
    if(e.who) who[I.chan[m.ChannelID].PeerID] ||= e.who;
    if(e.role) rs[id] ||= names(e.who, e.role);
  }));
  const all = o => Object.entries(o).map(([ID, Name]) => ({ID, Name}));
  return [{key:'fProj', name:T('پروژه', 'Projects'), one:['پروژه', 'project', 'projects'], all:all(projs)}, {key:'fWho', name:T('آدم', 'People'), one:['نفر', 'person', 'people'], all:all(who)}, {key:'fRoles', name:T('نقش', 'Roles'), one:['نقش', 'role', 'roles'], all:all(rs)}];
}
const chip = (k, val, label) => `<button class="chip ${S[k] === val ? 'on' : ''}" aria-pressed="${S[k] === val}" data-a="f|${k}|${val}">${label}</button>`;
const DIRS = () => [['all', t('dirAll')], ['in', t('dirIn')], ['out', t('dirOut')]];
function fdrop(ms, dirs){
  const sys = S.fDir === 'sys', line = (title, chips) => `<div class="gl" style="padding:10px 0 4px">${title}</div><div class="chips">${chips.map(([k, v, l]) => chip(k, v, l)).join('')}</div>`;
  const all = sys ? [{key:'fRoles', name:t('role'), one:['نقش', 'role', 'roles'], all:D.roles.map(({ID, Name}) => ({ID, Name}))}] : groups(ms);
  return !S.fOpen ? '' : `<div class="fdrop" data-key="fdrop">${filterLine(all, sys ? t('role') : T('پروژه، آدم یا نقش', 'Project, person or role'), 'fq')}${sys ? '' : `
    ${dirs ? line(T('جهت', 'Direction'), DIRS().map(([v, l]) => ['fDir', v, l])) : ''}
    ${line(T('فرستنده', 'Written by'), [['fBy', '', t('dirAll')], ['fBy', 'person', T('خود آدم', 'A person')], ['fBy', 'agent', T('ایجنت یک نقش', 'The agent of a role')]])}
    ${line(t('msgType'), [['fKind', '', t('dirAll')], ...Object.keys(KINDS).map(k => ['fKind', k, kind(k)])])}
    ${line(T('وضعیت', 'Status'), [['all', t('dirAll')], ['pending', t('stPendingS')], ['delivered', t('stSentS')], ['done', t('stDoneS')], ['rejected', t('stRej')], ['err', t('stErr')]].map(([v, l]) => ['fSt', v, l]))}`}</div>`;
}
const fbtn = () => { const n = filtered(); return `<button class="chip ${n || S.fOpen ? 'on' : ''}" data-a="fopen" aria-expanded="${S.fOpen}">${t('filterBtn')}${n ? ' ' + fa(n) : ''} ▾</button>`; };
const srch = () => `<input id="q" class="srch" placeholder="${t('search')}" aria-label="${t('search')}" value="${esc(S.q)}" data-live="q">`;
function filters(){
  return `<div class="filters">
    ${S.qOpen || S.q ? srch() : ''}
    ${seg([...DIRS(), ['sys', t('dirSys')]], S.fDir, 'f|fDir')}
    ${S.fDir === 'sys' ? `<p class="hint">${t('sysNote')}</p>` : ''}${fdrop(D.Messages)}
  </div>`;
}
// sift is the search and the filters above the messages of one project or role.
const sift = ms => ms.length > 1 ? `<div class="filters"><div class="row2" style="flex-wrap:nowrap">${srch()}${fbtn()}</div>${fdrop(ms, true)}</div>` : '';
// here says whether an end of a message belongs to the page the user is on.
const here = id => S.view === 'role' ? id === S.role : S.view === 'project' ? I.role[id]?.ProjectID === S.project : !!I.role[id];
function match(m){
  if(S.fDir === 'in' && !here(m.ToRole) || S.fDir === 'out' && !here(m.FromRole)) return false;
  if(S.fSt === 'pending' ? !needsMe(m) && m.Status !== 'waiting' : S.fSt === 'err' ? !m.Error : S.fSt !== 'all' && m.Status !== S.fSt) return false;
  if(S.fKind && m.Kind !== S.fKind || S.fBy && (S.fBy === 'person') !== byPerson(m)) return false;
  if(S.fProj.length && !ends(m).some(id => S.fProj.includes(projAt(m, id))) || S.fWho.length && !S.fWho.includes(I.chan[m.ChannelID]?.PeerID) || S.fRoles.length && !ends(m).some(id => S.fRoles.includes(id))) return false;
  const q = S.q.trim().toLowerCase(), f = endOf(m, m.FromRole), o = endOf(m, m.ToRole);
  return !q || [m.Title, m.Body, f.who, f.role, f.project, o.who, o.role, o.project].join(' ').toLowerCase().includes(q);
}
const filtered = () => !!S.fKind + !!S.fBy + (S.fSt !== 'all') + S.fProj.length + S.fWho.length + S.fRoles.length + (S.view !== 'all' && S.fDir !== 'all');
const nothing = () => empty(t('emptySearch'), btn(T('پاک کردن فیلترها', 'Clear the filters'), 'fclear'));

function listOf(ms, none){
  const list = threads(ms); S.list = list.map(th => th.id);
  const sel = list.find(th => th.id === S.sel) || list[0];
  if(sel) S.sel = sel.id;
  return [list.length ? list.map(threadRow).join('') : none, detail(sel)];
}
const noRoles = p => empty(txt(t('noRoles')), p.DeviceID ? '' : btn(t('addRole'), 'open|addroles|' + p.ID, 'pri'));
// lone is a project where only colleagues have roles. The user can write to them, and so can every own role.
const lone = p => remotesOf(p.ID).length ? `<p class="hint" style="margin-top:14px">${T('خودت در این پروژه نقشی نداری، ولی لازم هم نیست. روی یک نقش بزن تا خودت برایش پیام یا کار بفرستی، یا یکی از نقش‌هایت از پروژه‌ای دیگر با آن حرف بزند.', 'You have no role in this project, and you do not need one. Press a role to send it a message or a task yourself, or to let a role of yours from another project talk to it.')}</p>${remoteRows(p, true)}
  <div class="row2" style="margin-top:16px">${btn(t('addRole'), 'open|addroles|' + p.ID, 'quiet')}</div>` : noRoles(p);
const start = () => D.roles.length ? empty(t('emptyInbox'), btn(t('newChannel'), 'wiz', 'pri') + btn(T('لینک دعوت دارم', 'I have an invite link'), 'open|invite', 'quiet'))
  : D.Projects.length ? empty(T('هنوز نقشی نداری. پروژه را باز کن و نقش خودت را در آن بساز.', 'You have no role yet. Open the project and add yours.'), btn(t('openProject'), 'project|' + D.Projects[0].ID, 'pri'))
  : empty(T('هنوز پروژه‌ای نداری. اول یک پروژه بساز، بعد نقش‌هایت را در آن اضافه کن.', 'You have no project yet. Create one, then add your roles to it.'), btn(t('newProject'), 'open|newproj', 'pri'));

export function vAll(){
  const sys = S.fDir === 'sys', nAll = Object.keys(I.thread).length, nIn = new Set(D.Messages.flatMap(m => [m.FromRole, m.ToRole]).map(id => projOf(id)?.ID).filter(Boolean)).size;
  let rows, side;
  if(sys){
    const q = S.q.trim().toLowerCase(), es = D.Events.filter(e => (!S.fRoles.length || S.fRoles.includes(e.RoleID)) && (!q || (e.Text + ' ' + roleName(e.RoleID)).toLowerCase().includes(q)));
    S.list = es.map(e => e.ID);
    const sel = es.find(e => e.ID === S.sel) || es[0];
    if(sel) S.sel = sel.ID;
    rows = es.length ? es.map(eventRow).join('') : empty(t('emptySearch')); side = eventDetail(sel);
  } else [rows, side] = listOf(D.Messages.filter(match), D.Messages.length ? nothing() : emptied(D.Gone) || start());
  return `<section class="list"><div class="head"><div class="row2" style="justify-content:space-between"><h1>${t('all')}</h1>
        <span class="row2" style="gap:2px"><button class="chip ${S.qOpen || S.q ? 'on' : ''}" data-a="qopen" aria-label="${t('search')}">${MAG}</button>${fbtn()}${D.chans.length || apart().length || ownRoles().length ? PEN() : ''}</span></div>
      ${nAll ? `<p class="sub">${count(nAll, 'رشته پیام', nAll === 1 ? 'thread' : 'threads')} ${count(nIn, 'پروژه', nIn === 1 ? 'project' : 'projects').replace(/^/, T('در ', 'in '))}</p>` : ''}</div>
    ${filters()}<div class="rows" style="margin-top:8px">${rows}</div></section>${grip('list')}${side}`;
}

export function vPending(){
  const ms = pending(), waits = asks(), old = waits.find(a => a[2] === 'skill'), more = waits.filter(a => a !== old); S.list = ms.map(m => m.ID);
  if(!ms.some(m => m.ID === S.sel)) S.sel = ms[0]?.ID || '';
  const card = m => `<div class="lrow prow ${S.sel === m.ID ? 'on' : ''} ${S.no === m.ID ? 'asks' : ''}" data-key="${m.ID}">
      <button class="pbody" data-a="open|msg|${m.ID}"><span class="rtop">${avatar(m)}<span class="rwho"><bdi>${esc(whoWrote(m))}</bdi>${byHand(m)}</span>
          ${m.Urgent ? urgentFlag() : ''}<span class="rwhen">${when(m.CreatedAt)}</span></span>
        <span class="rttl" dir="auto">${txt(m.Title)}</span>
        <span class="rroute">${m.Status === 'held' ? T('می‌خواهد بفرستد · ', 'Wants to send · ') : ''}${kind(m.Kind)} · ${route(m)}${m.Reminders.length ? SEP() + count(m.Reminders.length, 'یادآوری', 'reminders') : ''}${m.Files.length ? SEP() + count(m.Files.length, 'پیوست', 'files') : ''}</span></button>
      ${S.no === m.ID ? whyNot(m) : `<div class="row2" style="flex-direction:column;align-items:stretch;width:150px;flex:0 0 150px">${decide(m, true)}</div>`}</div>`;
  return `<section class="pane"><div class="head"><h1>${t('pending')}</h1><p class="sub">${t('pendingSub')}</p></div>
    ${more.length ? `<div class="rows" style="margin-bottom:14px">${more.map(([l, n, a]) => `<button class="lrow" data-a="${a}"><span class="bell"></span><span class="l"><b>${l}</b><span class="path" style="direction:inherit">${txt(n)}</span></span><span class="v">${a.startsWith('open|screen|') ? T('جواب بده', 'Answer') : T('دیدن', 'Look')}</span></button>`).join('')}</div>` : ''}${ms.length ? `<div class="row2" style="margin-bottom:6px">${btn(t('approveAll'), 'open|okall')}</div>${ms.map(card).join('')}`
      : waits.length ? '' : empty(t('emptyPending'), btn(t('all'), 'go|all'))}${old ? skillRow(old) : ''}${past()}</section>`;
}
// past is what the user has decided before, dim under what waits.
function past(){
  const all = decided(), n = 20 + S.past;
  return !all.length ? '' : `<div class="sect">${T('سابقه', 'History')}</div><div class="rows past">${all.slice(0, n).map(m => `<button class="lrow" data-key="past ${m.ID}" data-a="open|msg|${m.ID}">${avatar(m)}
      <span class="l"><b><bdi>${txt(m.Title)}</bdi></b><span class="path" style="direction:inherit">${kind(m.Kind)} · ${route(m)} · ${when(m.CreatedAt)}</span></span>
      <span class="v">${m.Status === 'rejected' ? T('رد کردی', 'You rejected it') : T('تأیید کردی', 'You approved it')}</span></button>`).join('')}</div>${all.length > n ? btn(T(`${fa(Math.min(20, all.length - n))} مورد دیگر`, `${Math.min(20, all.length - n)} more`), 'morepast', 'quiet') : ''}`;
}
// What waits for a yes without being a message: what, whose, where. The badge of the Mac counts the same in notify.go.
export function asks(){
  const out = D.Screens.map(x => [T('سشن در ترمینال منتظر جواب توست', 'A session waits for your answer in the terminal'), names(roleName(x.RoleID), projOf(x.RoleID)?.Name || '?'), 'open|screen|' + x.ID]);
  incoming().forEach(a => out.push([T('می‌خواهد کانال بزند', 'Asks for a channel'), remoteName(I.remote[a.RemoteID]) + ' ↔ ' + iso(roleName(a.RoleID)), 'open|askin|' + a.ID]));
  D.Invites.filter(v => !v.Here && v.Status === 'asked').forEach(v => out.push([T('می‌خواهد با تو مشترک کند', 'Wants to share with you'), names(I.peer[v.PeerID]?.Name, offeredName(v)), 'open|sharein|' + v.ID]));
  D.Jobs.filter(j => !j.PeerID).forEach(j => {
    if(j.State === 'inbox' && !j.MessageID) out.push([T('یک کار تازه می‌خواهد', 'Wants something done'), names(who(j, j.AskedBy), j.Title), 'gojob|' + j.ID]);
    wants(j).forEach(w => out.push([w.Kind === 'note' ? T('روی کار تو یادداشت گذاشته', 'Left a note on your task') : w.Kind === 'edit' ? T('متن کار تو را عوض کرده', 'Changed the text of your task') : T('کارت را بررسی کرده', 'Checked your work'), names(who(j, w.Who), j.Title), 'gojob|' + j.ID]));
  });
  undecided().forEach(s => out.push([T('تختهٔ تو را ببیند؟', 'May see your board?'), names(I.peer[s.PeerID]?.Name, (I.ws[s.WorkspaceID] || I.proj[s.ProjectID])?.Name), 'open|boardask|' + s.ID]));
  D.roles.forEach(r => {
    if(r.CardNew) out.push([r.Card ? T('ایجنت کارت نقش را عوض کرده', 'The agent changed the role card') : T('ایجنت کارت نقش را نوشته', 'The agent wrote the role card'), r.Name, 'rolecard|' + r.ID]);
  });
  D.chans.forEach(c => {
    if(c.CapAskedMB && !c.CapAskedHere) out.push([T('سقف فایل ' + fa(c.CapAskedMB) + ' مگابایت می‌خواهد', 'Asks for a file cap of ' + c.CapAskedMB + ' MB'), chTitle(c), 'chanprefs|' + c.ID]);
    if(c.AccessNew) out.push([T('فضای ذخیره‌سازی‌اش را عوض کرده', 'Moved to another storage space'), chTitle(c), 'chanprefs|' + c.ID]);
  });
  const old = oldSkills(), some = old.slice(0, 4).map(r => iso(r.Name)).join(T('، ', ', '));
  if(old.length) out.push([old.length === 1 ? T('اسکیل کندو در یک نقش قدیمی است', 'The Kandoo skill of one role is old') : T(`اسکیل کندو در ${fa(old.length)} نقش قدیمی است`, `The Kandoo skill of ${old.length} roles is old`), some + (old.length > 4 ? T(` و ${fa(old.length - 4)} نقش دیگر`, ` and ${old.length - 4} more`) : ''), 'skill']);
  return out;
}
// skillRow is what asks says about old skills. It stands under the messages, because nobody waits for it.
const skillRow = ([l, n]) => `<div class="lrow" data-key="skills" style="margin-top:14px;padding-inline-end:20px"><span class="bell"></span><span class="l"><b>${l}</b><span class="path" style="direction:inherit">${txt(n)}</span></span>
    <span class="row2">${btn(T('دیدن', 'Look'), 'skill')}${btn(oldSkills().length === 1 ? T('نصب کن', 'Install') : T('نصب همه', 'Install all'), 'skillinstall', 'pri')}</span></div>`;

/* ---------- workspace ---------- */
const line = (d, c, extra = '') => {
  const k = chKind(c), col = chBad(c) ? 'var(--bad)' : k === 'xp' ? 'var(--tint)' : 'var(--line2)', dash = c.PeerID && !c.Online ? 'stroke-dasharray="6 5"' : '';
  // A channel that leaves the project is a double line, so that one look tells.
  return `<path d="${d}" fill="none" stroke="${col}" stroke-width="${k === 'xp' ? 6 : 2}" ${dash} ${extra}/>` + (k === 'xp' ? `<path d="${d}" fill="none" stroke="var(--panel)" stroke-width="2.4"/>` : '');
};
const legend = (nodes, tip, own) => `${nodes > 1 ? `<p class="hint" style="margin-top:10px">${tip}</p>` : ''}<div class="legend">${own}<span style="color:var(--bad)"><i class="ln"></i>${t('stErr')}</span></div>`;
// mapTop is the line above a map. Its button is there once the user has moved a card.
const mapTop = (m, id) => `<div class="maptop">${m.moved ? btn(T('چینش خودکار', 'Arrange by itself'), 'mapauto|' + id, 'quiet') : ''}</div>`;
// joinTag says what happens when the card in the hand is let go over another one.
const joinTag = m => { const p = m.held?.can && m.at[m.held.over]; return p ? `<div class="tag mid join" style="top:${p.y < 20 ? p.y + 60 : p.y - 13}px;left:${p.x + 98}px">${T('وصل شوند', 'Connect them')}</div>` : ''; };
const mapBox = (m, high, name, lines, rest) => `<div class="map"><div class="mapin ${m.held ? 'moving' : ''}" style="--high:${high}px"><svg width="720" height="${high}" style="position:absolute;inset:0" role="img" aria-label="${esc(name)}">${lines}</svg>${rest}${joinTag(m)}</div></div>`;
const nodeBody = (pic, name, sub) => `${pic}<span class="nb"><span class="t" dir="auto">${name}</span>${sub ? `<span class="s">${sub}</span>` : ''}</span>`;

// wsMap shows the projects alone. Their roles meet on the page of a project.
export function wsMap(w){
  const ps = wsProjects(w.ID), used = [];
  if(!ps.length) return empty(t('emptyWs'), btn(t('addProject'), 'open|newproj', 'pri'));
  const m = arrange(w.ID, Object.fromEntries(ps.map((p, i) => [p.ID, {x:i % 2 ? 40 : 484, y:20 + Math.floor(i / 2) * 104}]))), {at} = m;
  let lines = '', tags = '', menu = '', H = m.high;
  ps.forEach(p => linkedTo(p.ID).filter(o => at[o] && p.ID < o).forEach(o => {
    const cs = between(p.ID, o), id = p.ID + '+' + o, bad = cs.some(chBad), c = wire(at[p.ID], at[o], false, Object.values(at)), [x, y] = c.spot(used);
    lines += `<path d="${c.d}" fill="none" stroke="var(--${bad ? 'bad' : cs.length ? 'tint' : 'line2'})" stroke-width="2"/>`;
    tags += `<button class="tag mid ${cs.length ? 'on' : ''}" style="top:${y - 11}px;left:${x}px" data-a="node|${id}" aria-haspopup="menu" aria-expanded="${S.nodeMenu === id}" aria-label="${esc(iso(p.Name) + ' ↔ ' + iso(I.proj[o].Name))}">${cs.length ? chans(cs.length) : T('وصل', 'Linked')}</button>`;
    if(S.nodeMenu !== id) return;
    H = Math.max(H, y + 240 + 34 * Math.min(cs.length, 5));
    menu = `<div class="nmenu" data-key="${id}" style="top:${y + 16}px;left:${Math.min(Math.max(x - 116, 0), 488)}px"><div class="mh">${esc(iso(p.Name) + ' ↔ ' + iso(I.proj[o].Name))}</div>
      <div class="chs">${cs.map(c => `<button class="mi" data-a="compose|${c.ID}" data-tip="${esc(chTitle(c))}"><span class="l">${esc(iso(roleName(c.Sides[0].RoleID)) + ' ↔ ' + iso(otherEnd(c, c.Sides[0].RoleID).role))}</span><span class="v">${t('newMsg')}</span></button>`).join('') || `<p class="mh">${T('هنوز هیچ نقشی از این دو به هم وصل نیست.', 'No roles of these two are connected yet.')}</p>`}</div>
      <button class="mi" data-a="wiz||${p.ID}|${o}"><span class="l">${t('newChannel')}</span></button>
      ${[p, I.proj[o]].map(q => `<button class="mi" data-a="projchans|${q.ID}"><span class="l">${T('کانال‌های ', 'Channels of ') + esc(iso(q.Name))}</span></button>`).join('')}
      <button class="mi" data-a="unlink|${p.ID}|${o}" style="border-top:1px solid var(--line);margin-top:4px;padding-top:9px"><span class="l" style="color:var(--bad)">${T('جدا کردن', 'Part them')}</span></button></div>`;
  }));
  const nodes = ps.map(p => { const n = pendP(p.ID), a = at[p.ID];
    return `<button class="node mine ${errP(p.ID) ? 'bad' : n ? 'wait' : ''}" style="top:${a.y}px;left:${a.x}px" data-join="${p.ID}"${hand(m, p.ID)} data-a="projchans|${p.ID}">${nodeBody(mark(p), esc(p.Name), join(n && count(n, 'منتظر', 'waiting'), rolesIn(p.ID) + withWhom(p.ID)))}</button>`; }).join('');
  return mapTop(m, w.ID) + mapBox(m, H, w.Name, lines, nodes + tags + menu) +
    legend(ps.length, T('پروژه‌ها را با ماوس بکش و هر جا خواستی بچین. اگر یکی را روی دیگری رها کنی به هم وصل می‌شوند، و بعد در هر کدام می‌توانی نقش‌هایشان را به هم کانال کنی.', 'Drag the projects with the mouse to where you want them. Drop one onto another to link the two. Then you can open channels between their roles in either of them.'),
      `<span style="color:var(--accent-ink)"><i class="ln"></i>${T('کانال دارند', 'Have channels')}</span><span><i class="ln"></i>${T('وصل، هنوز بی‌کانال', 'Linked, no channel yet')}</span>`);
}

// wsList stands under the map: the projects to open, and small below them who has a part in this.
function wsList(w, ps){
  if(!ps.length) return '';
  const people = {}, all = new Set(sharesOf(w.ID).map(s => s.PeerID));
  for(const s of [...sharesOf(w.ID), ...ps.flatMap(p => sharesOf(p.ID))]) (people[s.PeerID] ||= new Set()).add(I.proj[s.ProjectID]?.Name || '');
  return `<div class="sect">${t('wsProjects')}</div><div class="rows">${ps.map(p => { const n = pendP(p.ID), cs = chansOf(p.ID).length, some = projRoles(p.ID).length + remotesOf(p.ID).length; return `<button class="lrow" data-key="wp-${p.ID}" data-a="project|${p.ID}">${mark(p, 'mid')}<span class="l"><b>${esc(p.Name)}</b><span class="hint" style="display:block">${some ? rolesIn(p.ID) + (cs ? SEP() + chans(cs) : '') : T('هنوز نقشی ندارد', 'No role yet')}</span></span>${n ? `<span class="cnt">${count(n, 'منتظر', 'waiting')}</span>` : ''}</button>`; }).join('')}
      ${addRow('+ ' + t('addProject'), 'open|newproj')}</div>
    ${Object.keys(people).length ? `<div class="sect">${T('مشترک با', 'Shared with')}</div><div class="with">${Object.entries(people).map(([id, on]) => `<button class="who" data-a="share|ws|${w.ID}" data-tip="${esc(all.has(id) ? T('همهٔ این فضا', 'All of this workspace') : [...on].map(iso).join(SEP()))}">${face(I.peer[id])}<bdi>${esc(I.peer[id]?.Name || '?')}</bdi></button>`).join('')}</div>` : ''}`;
}
const onlyDelivers = () => `<p class="note">${txt(t('notKandoo'))}</p>`;
const mb = T => T('مگابایت', 'MB');

export function vWs(){
  const w = I.ws[S.ws];
  if(!w) return vAll();
  const ps = wsProjects(w.ID), sub = join(w.Note && iso(esc(w.Note)), ps.length && count(ps.length, 'پروژه', ps.length === 1 ? 'project' : 'projects'), esc(elsewhere(w)));
  const tabs = `<div class="tabs">${[['map', 'wsMap'], ['in', 'wsIn']].map(([k, l]) => `<button class="${S.wsTab === k ? 'on' : ''}" aria-pressed="${S.wsTab === k}" data-a="set|wsTab|${k}">${t(l)}</button>`).join('')}</div>`;
  const set = S.wsTab === 'prefs', head = spaceHead(w, 'ws', sub, '', ico(GEAR, t('wsPrefs'), 'set|wsTab|' + (set ? 'map' : 'prefs'), set, `aria-pressed="${set}"`)) + tabs;
  if(S.wsTab === 'in'){
    const [rows, side] = listOf(msgsOfWs(w.ID), ps.length ? start() : empty(t('emptyWs'), btn(t('addProject'), 'open|newproj', 'pri')));
    return `<section class="list">${head}<div class="rows" style="margin-top:8px">${rows}</div></section>${grip('list')}${side}`;
  }
  const kept = D.chans.filter(c => c.Legacy && c.Sides.some(s => projOf(s.RoleID)?.WorkspaceID === w.ID));
  const inner = S.wsTab === 'map' ? wsMap(w) + wsList(w, ps) : `
    <div class="sect">${T('نام', 'Name')}</div>
    <div class="rows">${lrow(T('نام', 'Name'), '', inp('ws-name', w.Name, {save:'ws|Name', label:T('نام', 'Name')}))}${lrow(T('یک خط توضیح', 'One line'), '', inp('ws-note', w.Note, {save:'ws|Note', label:T('یک خط توضیح', 'One line')}))}</div>
    <div class="sect">${t('inherit')}</div>
    <div class="rows">${lrow(t('incoming'), '', seg([[true, t('withOk')], [false, t('direct')]], w.AskIn, 'wsset|AskIn'))}
      ${lrow(t('fileCap'), '', inp('ws-cap', fa(w.FileCapMB), {save:'ws|FileCapMB', cls:'num', label:t('fileCap')}) + `<span class="v">${mb(T)}</span>`)}
      ${tog(t('wsNotif'), w.Notify, 'wsset|Notify|' + !w.Notify)}</div>
    ${w.AskIn ? '' : onlyDelivers()}<p class="hint" style="margin-top:10px">${t('overrideNote')}</p>
    <div class="sect">${t('connRule')}</div>
    <div class="rows">${lrow(t('ruleIn'), t('ruleInNote'), `<span class="v">${t('free')}</span>`)}${lrow(t('ruleOut'), t('ruleOutNote'), `<span class="v">${t('needInvite')}</span>`)}
      ${tog(t('inviteOther'), w.InviteOther, 'wsset|InviteOther|' + !w.InviteOther)}</div>
    <div class="sect">${t('wsProjects')}</div>
    <div class="rows">${ps.map(p => lrow(`<b>${esc(p.Name)}</b>`, join(rolesIn(p.ID), chansOf(p.ID).length && chans(chansOf(p.ID).length)), btn(t('open'), 'project|' + p.ID, 'quiet') + btn(t('takeOut'), 'move|' + p.ID + '|', 'quiet'))).join('') || `<p class="quiet">${t('emptyWs')}</p>`}
      ${addRow(t('addProject'), 'open|newproj', t('addProjectNote'))}</div>
    <div class="sect">${t('exceptions')}</div><p class="hint">${t('exceptionsNote')}</p>
    <div class="rows" style="margin-top:6px">${kept.map(c => lrow(`<b>${esc(chTitle(c))}</b>`, t('legacy'), btn(t('closeChan'), 'open|close|' + c.ID, 'quiet'))).join('') || `<p class="quiet" style="padding:10px 0">${t('noExceptions')}</p>`}</div>
    <div class="sect">${t('remove')}</div>
    <div class="rows">${lrow(T('حذف این فضای کاری', 'Remove this workspace'), T('پروژه‌ها و کانال‌هایش می‌مانند و به «بدون فضای کاری» می‌روند.', 'Its projects and channels stay, without a workspace.'), btn(t('remove'), 'open|rmws', 'del'))}</div>`;
  return `<section class="pane">${head}${inner}</section>`;
}

/* ---------- project ---------- */
// projMap has the own roles on one side. On the other are the roles they may
// talk to: those of colleagues and of the linked projects.
export function projMap(p){
  const mine = projRoles(p.ID), cs = chansOf(p.ID), first = {}, ends = {}, used = [], groups = {};
  mine.forEach((r, i) => first[r.ID] = {x:450, y:30 + i * 84});
  const put = (key, title, id, role) => { const g = groups[key] ||= {title, roles:{}}; return g.roles[id] ||= {...role, chans:[]}; };
  const who = id => T('نقش‌های ', 'Roles of ') + esc(iso(I.peer[id]?.Name || '?'));
  // A role in another project is shown under that project, also when a colleague has it.
  const other = id => `<span class="badge">${T('پروژهٔ دیگر', 'Other project')}: ${esc(iso(I.proj[id].Name))}</span>`;
  const away = project => I.proj[project] && project !== p.ID, group = (peer, project) => away(project) ? [project, other(project)] : [peer, who(peer)];
  cs.filter(c => c.PeerID).forEach(c => put(...group(c.PeerID, I.remote[c.Remote.RoleID]?.project), c.Remote.RoleID || c.ID, {peer:c.PeerID, name:c.Remote.Role, sub:away(I.remote[c.Remote.RoleID]?.project) ? peerName(c) : c.Remote.Project, look:c.Remote}).chans.push(c));
  [p.ID, ...linkedTo(p.ID)].flatMap(remotesOf).forEach(r => put(...group(r.peer, r.project), r.RoleID, {peer:r.peer, name:r.Role, look:r}).remote = r);
  linkedTo(p.ID).forEach(o => projRoles(o).forEach(r => put(o, other(o), r.ID, {role:r, name:r.Name}).chans = cs.filter(c => c.Sides.some(s => s.RoleID === r.ID))));
  // Only those that are connected, or ask to be. The others are in the dialog of a new channel.
  for(const key in groups){
    const g = groups[key].roles;
    for(const id in g) if(!g[id].chans.length && !(g[id].remote && asksUs(g[id].remote, p.ID))) delete g[id];
    if(!Object.keys(g).length) delete groups[key];
  }
  let lines = '', tags = '', left = '', caps = `<div class="mapcap" style="top:0;left:450px">${t('ownRoles')}</div>`, down = 0;
  for(const g of Object.values(groups)){
    caps += `<div class="mapcap" style="top:${down}px">${g.title}</div>`; down += 30;
    for(const id in g.roles){ first[id] = {x:0, y:down}; down += 66; }
    down += 10;
  }
  const m = arrange(p.ID, first), {at} = m;
  for(const g of Object.values(groups)){
    for(const [id, r] of Object.entries(g.roles)){
      const go = r.chans.length ? 'chan|' + r.chans[0].ID : r.remote ? 'remote|' + id : 'connect|' + id;
      const sub = r.chans.length ? esc(r.sub || '') : r.remote ? (away(r.remote.project) ? iso(esc(I.peer[r.peer]?.Name || '?')) + ' · ' : '') + remoteState(r.remote, p.ID) : T('هنوز کانالی ندارد', 'No channel yet');
      // Away from the title of its group a card says itself whose it is.
      const whose = !m.moved ? '' : r.remote && away(r.remote.project) || r.role ? esc(iso(I.proj[r.remote?.project || r.role.ProjectID].Name)) : esc(iso(I.peer[r.peer]?.Name || '?')), text = [whose, sub].filter(Boolean).join(' · ');
      left += `<button class="node ${r.chans.some(chBad) ? 'bad' : ''} ${!r.chans.length ? 'far' : r.role ? 'other' : ''}" style="top:${at[id].y}px;left:${at[id].x}px" ${r.role || r.remote ? `data-join="${id}"` : ''}${hand(m, id)} data-a="${go}" data-tip="${esc(r.chans.map(chState).join('\n')) || (whose && text.replace(/<[^>]*>/g, ''))}">${nodeBody(r.role ? mark(r.role) : theirFace(r.peer, r.look), esc(r.name), text)}</button>`;
      r.chans.forEach(c => ends[c.ID] = at[id]);
    }
  }
  cs.forEach(c => {
    const k = chKind(c), me = sideOf(c, p.ID), to = at[me.RoleID], from = k === 'int' ? at[otherEnd(c, me.RoleID).id] : ends[c.ID];
    if(!from || !to) return;
    const v = wire(from, to, true, Object.values(at)), [tx, ty] = v.spot(used);
    lines += line(v.d, c, S.chan === c.ID ? 'style="filter:brightness(.8)"' : '');
    tags += `<button class="tag mid ${k === 'xp' ? 'on' : ''}" style="top:${ty - 11}px;left:${tx}px" data-a="chan|${c.ID}" aria-label="${esc(chTitle(c, p.ID))}">${me.AskIn ? t('withOk') : t('direct')}</button>`;
  });
  const right = mine.map(r => { const live = sessions(r.ID).length;
    return `<button class="node mine ${r.InstallError ? 'bad' : live ? 'live' : ''}" style="top:${at[r.ID].y}px;left:${at[r.ID].x}px" data-join="${r.ID}"${hand(m, r.ID)} data-a="role|${r.ID}">${nodeBody(mark(r), esc(r.Name), r.InstallError ? T('نصب نشد', 'Not installed') : agentWord(r))}</button>`; }).join('');
  return mapTop(m, p.ID) + mapBox(m, m.high, p.Name, lines, (m.moved ? '' : caps) + left + right + tags) +
    legend(Object.keys(first).length, T('نقش‌ها را با ماوس بکش و هر جا خواستی بچین. اگر یکی را روی دیگری رها کنی، بینشان کانال ساخته می‌شود.', 'Drag the roles with the mouse to where you want them. Drop one onto another to make a channel between the two.'),
      `<span style="color:var(--accent-ink)"><i class="ln x"></i>${T('به پروژهٔ دیگرِ خودت', 'To another project of yours')}</span><span><i class="ln"></i>${T('وصل', 'Connected')}</span><span><i class="ln d"></i>${T('آفلاین', 'Offline')}</span>`);
}
const linked = r => asking(r.RoleID).some(x => link(x.ID, r.RoleID).chan);
const asksUs = (r, projectID) => asking(r.RoleID).some(x => x.ProjectID === projectID && link(x.ID, r.RoleID).ask && !link(x.ID, r.RoleID).ask.Here);
// remoteState says in a word where the user, or one project, stands with a role of a colleague.
function remoteState(r, projectID){
  const at = asking(r.RoleID).filter(x => !projectID || x.ProjectID === projectID).map(x => link(x.ID, r.RoleID));
  return at.some(l => l.ask && !l.ask.Here) ? `<span style="color:var(--accent-ink)">${T('از تو کانال خواسته', 'Asks you for a channel')}</span>` : at.some(l => l.chan) ? t('chanOpen') : at.some(l => l.ask) ? t('askWait') : t('askChan');
}
const remoteHit = r => finds(S.rq, r.Role, r.Card, I.peer[r.peer]?.Name);
const remoteRows = (p, whole) => sharesOf(p.ID).map(s => {
  const all = remotesOf(p.ID).filter(r => r.share === s.ID), rs = whole ? all : all.filter(remoteHit), who = esc(I.peer[s.PeerID]?.Name || '?');
  return all.length && !rs.length ? '' : `<div class="sect">${T('نقش‌های ' + who, 'Roles of ' + who)}</div><div class="rows">${rs.map(r => `<button class="lrow" data-a="remote|${r.RoleID}"><span class="pdot ${s.Online ? 'live' : ''}"></span>
      <span class="l"><b>${esc(r.Role)}</b><span class="path" dir="auto" style="direction:inherit">${txt(r.Card.split('\n')[0]) || T('کارتی ندارد', 'No card')}</span></span><span class="v">${remoteState(r)}</span>${whole ? `<span class="btn">${T('پیام', 'Message')}</span>` : ''}</button>`).join('')
    || `<p class="quiet" style="padding:10px 0">${T('هنوز نقشی در این پروژه ندارد. وقتی اضافه کند همین‌جا می‌آید.', 'No role in this project yet. It shows up here once they add one.')}</p>`}</div>`;
}).join('');
// chanName says in a line what a channel connects: the own role, the one at the other end, and whose that is.
export function chanName(c, me){
  const o = otherEnd(c, me.RoleID), whose = c.PeerID ? o.who : o.project !== projOf(me.RoleID)?.Name ? o.project : '';
  return iso(roleName(me.RoleID)) + ' ↔ ' + iso(o.role) + (whose ? ` (${iso(whose)})` : '');
}
// chanCard is one channel of a project. The chosen one shows the rest about it, and what to do with it.
function chanCard(c, p){
  const me = sideOf(c, p.ID), k = chKind(c), on = S.chan === c.ID, store = I.store[c.StoreID], n = D.Messages.filter(m => m.ChannelID === c.ID).length, other = I.role[otherEnd(c, me.RoleID).id];
  const sum = [k === 'int' ? t('insideProj') : k === 'xp' ? T('پروژهٔ دیگر: ', 'Other project: ') + iso(otherEnd(c, me.RoleID).project) : T('پروژهٔ او: ', 'Their project: ') + iso(c.Remote.Project),
    t('incoming') + ': ' + (me.AskIn ? t('withOk') : t('direct')), t('outgoing') + ': ' + (me.AskOut ? t('withOk') : t('auto')), store ? t('whereR2', store.Name) : t('whereLocal')];
  const marks = [c.Legacy ? t('legacy') : '', c.Test ? t('testLabel') : ''].filter(Boolean).join(' · ') + (snoozed('channel:' + c.ID) ? ` <span role="img" aria-label="${t('snooze')}" data-tip="${t('snooze')}">${HUSH}</span>` : '');
  return `<div class="ccard ${on ? 'on' : ''}" data-key="cc ${c.ID}"><button class="cctop" data-a="chan|${c.ID}" aria-expanded="${on}"><span class="ends">${mark(I.role[me.RoleID])}${other ? mark(other) : theirFace(c.PeerID, c.Remote)}</span>
      <span class="l"><b>${esc(chanName(c, me))}</b><span class="hint">${n ? count(n, 'پیام', n === 1 ? 'message' : 'messages') : T('بی‌پیام', 'No messages')} · ${me.AskIn ? t('withOk') : t('direct')} · <span ${chBad(c) ? 'style="color:var(--bad)"' : ''}>${txt(chState(c))}</span></span></span>
      <span class="hint">${marks}</span><i class="pdot ${chBad(c) ? 'err' : c.Online || !c.PeerID ? 'live' : ''}"></i></button>
    ${on ? `<div class="ccin" data-key="in"><p class="hint">${sum.map(txt).join('<br>')}</p><div class="row2">${PEN(c.ID)}${btn(t('chanPrefs'), 'chanprefs|' + c.ID)}${btn(t('closeChan'), 'open|close|' + c.ID)}</div></div>` : ''}</div>`;
}

// rowsOf is the list beside the windows. A row opens in place of the message that is read, its small button beside it.
function rowsOf(ms, none){
  const list = threads(ms); S.list = list.map(th => th.id);
  return list.map(th => `<div class="rbox ${isOpen('msg:' + th.id) ? 'up' : ''}" data-key="row ${th.id}">${threadRow(th)}${ico(svg(BESIDE, 15), T('باز کردن کنار بقیه', 'Open beside the others'), 'beside|' + th.id)}</div>`).join('') || none;
}
const WIRE = svg('<circle cx="4.6" cy="10" r="2.2"/><circle cx="15.4" cy="10" r="2.2"/><path d="M6.8 10h6.4"/>', 13);
const BESIDE = '<rect x="3" y="4" width="14" height="12" rx="1.8"/><path d="M10 4v12"/>', WINDOW = '<rect x="2.8" y="4" width="14.4" height="12" rx="1.8"/><path d="M2.8 7.4h14.4M5.2 5.7h.1M7.2 5.7h.1"/>';
// winBtn opens a window of this page, or closes it.
const winBtn = (icon, label, kind) => { const on = isOpen(kind + ':' + (S.view === 'role' ? S.role : S.project)); return ico(icon, label, 'win|' + kind, on, `aria-pressed="${on}"`); };
// More to open is under one button, so that what comes later has its place too.
const winMenu = () => { const on = S.nodeMenu === 'wins'; return `<span class="wmenu" data-key="wins">${ico(svg(WINDOW, 18), T('باز کردن پنجره', 'Open a window'), 'node|wins', on, `aria-haspopup="menu" aria-expanded="${on}"`)}${on ? `<div class="nmenu" data-key="winmenu"><button class="mi" data-a="win|jobs"><span class="navico">${BOARD}</span><span class="l">${t('tasks')}</span></button></div>` : ''}</span>`; };
const openSome = () => T('از فهرست، پیامی را باز کن.', 'Open a message from the list.');

// emptied stands where Kandoo cleared all there was by itself.
const emptied = gone => D.Settings.auto_delete === '1' && gone.length ? empty(T('پیام‌های اینجا پاک شده‌اند، چون پاک شدن خودکار روشن است.', 'The messages here were cleared, because clearing by itself is on.'), btn(T('تنظیم پاک شدن', 'Setting for clearing'), 'prefs|conn|store')) : '';

// asideRow lets the user set a project aside, and take it back.
const asideRow = p => `<div class="rows" style="margin-top:8px">${tog(T('در جریان این پروژه باشم', 'Keep me posted on this project'), !isAside(p.ID), 'aside|' + p.ID,
  T('خاموش باشد، در فهرست پروژه‌ها، نقشه، تخته و اعلان‌ها نمی‌آید. چیزی که منتظر خودت باشد باز هم به تو می‌رسد.', 'When it is off, the project is not in the lists, on the map, on the board or in notifications. What waits for you still reaches you.') + (sharesOf(p.ID).length ? T(' اشتراک سر جایش می‌ماند.', ' It stays shared.') : ''))}</div>`;

export function vProject(){
  const p = I.proj[S.project];
  if(!p) return vAll();
  const w = I.ws[p.WorkspaceID], cs = chansOf(p.ID), rs = projRoles(p.ID), ms = msgsOf(p.ID), talks = cs.length || apart(p.ID).length || ownRoles(p.ID).length;
  first(ms.length ? 'msg:' + threads(ms)[0].id : rs.length ? '' : 'set:' + p.ID);
  const beside = desk(openSome()); // before the rows, which mark the message that is read there
  const head = spaceHead(p, 'project', join(w ? iso(esc(w.Name)) : t('noSpace'), rolesIn(p.ID), cs.length && chans(cs.length), esc(elsewhere(p))), talks ? PEN() : '', winBtn(GEAR, t('tabPrefs'), 'set') + winMenu());
  const none = ms.length ? nothing() : emptied(msgsOf(p.ID, D.Gone)) || (talks ? empty(T('هنوز پیامی نیست.', 'No messages yet.'), btn(t('newMsg'), 'compose', 'pri')) : rs.length ? empty(t('emptyInbox'), btn(t('newChannel'), 'wiz', 'pri')) : noRoles(p));
  return `<section class="list">${head}${asideRow(p)}${sift(ms)}<div class="rows" style="margin-top:8px">${rowsOf(ms.filter(match), none)}</div></section>${grip('list')}${beside}`;
}
// projSet is all there is to set in a project: its roles, its channels and the rest.
function projSet(p){
  const w = I.ws[p.WorkspaceID], cs = chansOf(p.ID), rs = projRoles(p.ID);
  const near = w ? wsProjects(w.ID).filter(q => q.ID !== p.ID && q.DeviceID === p.DeviceID) : [];
  let inner;
  const far = remotesOf(p.ID), hits = rs.filter(r => finds(S.rq, r.Name, r.Folder, ...r.Agents.map(a => AGENTS[a]), r.Home && homeName(r.DefaultAgent, r.Home), ...sessions(r.ID).flatMap(s => [s.Name, s.Topic])));
  if(S.pTab === 'role') inner = `${finder(rs.length + far.length, S.rq, 'rq', t('searchRoles'))}<div class="rows" style="margin-top:12px">
      ${hits.map(r => `<div class="lrow rrow" data-key="r-${r.ID}">${lookBtn(r, 'mid')}<button class="rgo" data-a="role|${r.ID}">
        <span class="l"><b>${esc(r.Name)}</b><span class="path" data-tip="${esc(r.Folder)}">${esc(shortPath(r.Folder))}</span>${r.InstallError ? `<span class="path" style="direction:inherit;color:var(--bad)">${t('errInstall')}</span>` : ''}</span>
        <span class="v">${agentsOf(r)}</span></button></div>`).join('')}
      ${rs.length + far.length && !hits.length && !far.some(x => remoteHit(x)) ? noHit() : ''}
      ${rs.length ? addRow(t('addRole'), 'open|addroles|' + p.ID, `<bdi>Claude Code</bdi>${SEP()}<bdi>Codex</bdi>`) : noRoles(p)}</div>${remoteRows(p)}`;
  else if(S.pTab === 'chan' && !rs.length) inner = lone(p);
  else if(S.pTab === 'chan') inner = `<div class="row2" style="margin-top:14px;justify-content:space-between"><span class="hint">${T('نقش‌هایت و آن‌هایی که به این‌ها وصل‌اند', 'Your roles, and those connected to them')}</span>${btn(T('لینک دعوت دارم', 'I have an invite link'), 'open|invite', 'quiet')}</div>
      ${cs.length || rs.length > 1 ? projMap(p) : ''}${cs.length ? `<div class="ccards">${cs.map(x => chanCard(x, p)).join('')}</div>` : empty(t('emptyChans'))}
      <div class="rows">${addRow('+ ' + T('کانال با یک نفر دیگر', 'Channel with somebody else'), 'wiz', T('هر نقش یا همکاری که می‌شناسی', 'Any role or colleague you know'))}</div>`;
  else inner = `
    <div class="sect">${T('نام', 'Name')}</div><div class="rows">${lrow(T('نام پروژه', 'Project name'), '', inp('p-name', p.Name, {save:'proj|Name', label:T('نام پروژه', 'Project name')}))}</div>
    <div class="sect">${T('پیش‌فرض کانال‌های تازهٔ این پروژه', 'Defaults for new channels of this project')}</div>
    <div class="rows">${lrow(t('incoming'), w ? T('ارث از ', 'Inherits from ') + esc(w.Name) + ': ' + (w.AskIn ? t('withOk') : t('direct')) : '', seg([[null, T('ارث', 'Inherit')], [true, t('withOk')], [false, t('direct')]], p.AskIn, 'projset|AskIn'))}
      ${lrow(t('outgoing'), '', seg([[null, T('پیش‌فرض', 'Default')], [true, t('withOk')], [false, t('auto')]], p.AskOut, 'projset|AskOut'))}
      ${lrow(t('fileCap'), T('خالی یعنی مثل فضای کاری', 'Empty means as in the workspace'), inp('p-cap', p.FileCapMB == null ? '' : fa(p.FileCapMB), {save:'proj|FileCapMB', cls:'num', ph:w ? fa(w.FileCapMB) : '', label:t('fileCap')}) + `<span class="v">${mb(T)}</span>`)}</div>
    ${p.AskIn === false ? onlyDelivers() : ''}
    <div class="sect">${T('جابه‌جایی', 'Move')}</div>
    <div class="rows">${lrow(T('فضای کاری', 'Workspace'), '', `<select id="p-ws" class="field" aria-label="${T('فضای کاری', 'Workspace')}" data-change="moveTo"><option value="">${t('noSpace')}</option>${D.Workspaces.filter(x => x.DeviceID === p.DeviceID).map(x => `<option value="${x.ID}" ${x.ID === p.WorkspaceID ? 'selected' : ''}>${esc(x.Name)}</option>`).join('')}</select>`)}</div>
    ${near.length ? `<div class="sect">${T('پروژه‌های وصل', 'Linked projects')}</div><p class="hint">${T('وقتی کانال تازه می‌سازی، نقش‌های پروژه‌های وصل هم در فهرست هستند.', 'The roles of linked projects are on the list when you make a new channel.')}</p>
    <div class="rows" style="margin-top:6px">${near.map(q => { const on = linkedTo(p.ID).includes(q.ID), n = between(p.ID, q.ID).length; return tog(esc(q.Name), on, `${on ? 'unlink' : 'link'}|${p.ID}|${q.ID}`, n ? chans(n) : ''); }).join('')}</div>` : ''}
    <div class="sect">${t('remove')}</div>
    <div class="rows">${lrow(T('حذف این پروژه', 'Remove this project'), T('نقش‌ها و کانال‌هایش هم حذف می‌شوند و MCP و hook و اسکیل کندو از پوشه‌ها پاک می‌شود. خود پوشه‌ها دست نمی‌خورند.', 'Its roles and channels go too, and Kandoo MCP, hook and skill leave the folders. The folders themselves stay.'), btn(t('remove'), 'open|rmproj', 'del'))}</div>`;
  return `<div class="pane" data-key="${S.pTab}"><div class="tabs">${[['role', 'tabRoles'], ['chan', 'tabChans'], ['prefs', 'tabPrefs']].map(([k, l]) => `<button class="${S.pTab === k ? 'on' : ''}" aria-pressed="${S.pTab === k}" data-a="set|pTab|${k}">${t(l)}</button>`).join('')}</div>${inner}</div>`;
}

/* ---------- role ---------- */
function repoPart(r){
  const x = r.Repo;
  if(!x) return '';
  const trouble = {token:T('سرویس این توکن را قبول نمی‌کند', 'The service does not accept the token'), access:t('testBad'), rate:T('سرویس فعلاً درخواست بیشتر نمی‌گیرد، کندو کمی بعد دوباره می‌پرسد', 'The service wants fewer requests, Kandoo asks again later'),
    network:T('سرویس جواب نمی‌دهد، کندو دوباره می‌پرسد', 'The service does not answer, Kandoo keeps asking'), invalid:T('آدرس ریپو درست نیست', 'The repository address is not right')}[x.Trouble];
  return `<div class="sect">${t('repo')}</div><p class="hint">${t('repoNote')}</p>
    <div class="rows"><div class="lrow" style="display:block"><label for="r-url">${t('repoUrl')}${x.Service ? ` · <bdi>${GITS[x.Service]}</bdi>` : ''}</label>
        <div class="row2" style="margin-top:8px"><input id="r-url" class="field ltr" value="${esc(x.URL)}" data-save="repo|URL" placeholder="https://github.com/..." spellcheck="false">${btn(T('از پوشه', 'From the folder'), 'repofind', 'quiet')}</div>
        <span class="path" style="direction:inherit">${t('repoUrlNote')}</span></div>
      ${tog(t('repoOn'), x.On, 'repo|On|' + !x.On)}
      ${x.On ? tog(t('repoPoll'), x.Poll, 'repo|Poll|' + !x.Poll, t('repoPollNote')) + lrow(t('repoEvery'), '', seg([5, 10, 30, 60].map(v => [v, fa(v)]), x.Every, 'repo|Every') + `<span class="v">${t('seconds')}</span>`)
        + tog(t('ownToken'), x.Own, 'repo|Own|' + !x.Own, t('ownTokenNote')) : ''}</div>
    ${x.On && x.Own ? `<div class="row2" style="margin-top:10px"><input id="r-tok" type="password" class="field ltr" autocomplete="off" placeholder="${x.OwnToken ? '••••••••' : ''}" aria-label="${t('repoToken')}">${btn(t('save'), 'repotoken')}${x.OwnToken ? btn(t('remove'), 'repotoken|x', 'quiet') : ''}</div><p class="hint" style="margin-top:6px">${t('repoTokenNote')}</p>`
      : x.On && x.Service ? `<p class="hint" style="margin-top:8px">${D.Git[x.Service] ? t('usingAccount', GITS[x.Service]) : t('noAccount')} ${D.Git[x.Service] ? '' : btn(t('gitAccounts'), 'prefs|conn|git', 'quiet', 'style="padding:2px 8px"')}</p>` : ''}
    ${trouble ? `<p class="errbox" style="margin-top:10px">${trouble}</p>` : x.On && !zero(x.Last) ? `<p class="hint" style="margin-top:8px">${T('آخرین پرسش: ', 'Last asked: ')}${when(x.Last)}</p>` : ''}
    ${x.URL ? `<div class="row2" style="margin-top:14px">${btn(t('repoTest'), 'repotest')}${said('repo')}</div>` : ''}`;
}
export const diff = (old, now) => `<div class="diff"><div><div class="hint">${T('نسخهٔ فعلی', 'Now')}</div>${esc(old) || '—'}</div><div><div class="hint">${T('نسخهٔ تازه', 'New')}</div>${esc(now)}</div></div>`;

// roleCard is who a role is: what others read of it, and the work it has.
function roleCard(r){
  const ai = !r.DeviceID && r.Agents.includes('claude'), done = D.Events.filter(e => e.RoleID === r.ID && e.Code === 'session.done').slice(0, 5);
  return `<div class="detail" data-key="card ${r.ID}">
      <div class="prof">${lookBtn(r, 'huge')}<h1><bdi>${esc(r.Name)}</bdi></h1><p class="sub"><bdi>${esc(projOf(r.ID)?.Name)}</bdi> · ${agentsOf(r)} · ${agentWord(r)}</p></div>
      ${r.InstallError ? `<p class="errbox">${t('errInstall')}<br><bdi>${esc(r.InstallError)}</bdi><br>${btn(t('tryAgain'), 'reinstall', 'quiet', 'style="margin-top:8px"')}</p>` : ''}
      ${signedOut(r, r.Agents)}
      ${r.Skill ? `<div class="note">${T('نسخهٔ تازهٔ اسکیل کندو آماده است. اول تغییرش را ببین، بعد نصب کن.', 'A newer Kandoo skill is ready. Look at what changed, then install it.')} ${btn(T('دیدن تغییر', 'See the change'), 'skill|' + r.ID)}</div>` : ''}
      ${r.CardNew ? `<div class="box"><b>${r.Card ? T('ایجنت کارت را عوض کرده و منتظر توست', 'The agent changed the card and waits for you') : T('ایجنت کارت را نوشته و منتظر توست', 'The agent wrote the card and waits for you')}</b>${r.Card ? diff(r.Card, r.CardNew) : `<p class="p" dir="auto" style="font-size:var(--t3);margin-top:10px">${esc(r.CardNew)}</p>`}
          <div class="row2" style="margin-top:12px">${btn(t('approveShort'), 'cardok', 'pri')}${btn(t('reject'), 'cardno', 'quiet')}</div>
          <div class="rows" style="margin-top:12px">${tog(T('از این به بعد ایجنت کارت را بدون پرسیدن عوض کند', 'From now on the agent may change the card without asking'), r.CardDirect, 'roleset|CardDirect|' + !r.CardDirect)}</div></div>` : ''}
      <div class="sect" style="padding-top:18px">${t('roleCard')}</div><p class="hint" style="margin-bottom:8px">${t('cardNote')}</p>
      ${S.cardEdit ? `<textarea id="card" class="field" style="max-width:100%" dir="auto" aria-label="${t('roleCard')}">${esc(r.Card)}</textarea><div class="row2" style="margin-top:10px">${btn(t('save'), 'savecard', 'pri')}${btn(t('cancel'), 'set|cardEdit|', 'quiet')}</div>`
        : `${r.Card ? `<div class="about" tabindex="0" role="region" aria-label="${t('roleCard')}"><p class="p" dir="auto">${esc(r.Card)}</p></div>` : r.Writing ? `<p class="wait" role="status">${T('Claude کارت را می‌نویسد', 'Claude is writing the card')}</p>`
            : r.CardNew ? '' : `<p class="p quiet">${ai ? T('هنوز کارتی ندارد. بگو Claude بنویسد، یا خودت بنویس.', 'No card yet. Let Claude write it, or write it yourself.') : T('هنوز کارتی ندارد. ایجنت بار اول خودش می‌نویسد، یا خودت بنویس.', 'No card yet. The agent writes one the first time, or write it yourself.')}</p>
              ${ai && r.CardError ? `<p class="errbox" role="status">${T('Claude نتوانست کارت را بنویسد', 'Claude could not write the card')}<br><bdi>${esc(r.CardError)}</bdi></p>` : ''}`}
           <div class="row2" style="margin-top:14px">${ai && !r.Card && !r.CardNew && !r.Writing ? btn(r.CardError ? t('tryAgain') : T('Claude بنویسد', 'Let Claude write it'), 'cardwrite', '', `data-tip="${t('cardWriteNote')}"`) : ''}${btn(t('edit'), 'set|cardEdit|1')}</div>`}
      ${way(r)}
      ${done.length ? `<div class="sect">${T('کارهایی که تازه تمام شده', 'Finished lately')}</div><div class="rows">${done.map(e => `<div class="lrow"><span class="l">${txt(e.Text)}</span><span class="v">${when(e.At)}</span></div>`).join('')}</div>` : ''}
    </div>`;
}
function roleSet(r){
  const far = !!r.DeviceID, ses = sessions(r.ID), n = chansOfRole(r.ID).length;
  const agents = `<span class="row2">${Object.keys(AGENTS).map(a => `<button class="chip ${r.Agents.includes(a) ? 'on' : ''}" aria-pressed="${r.Agents.includes(a)}" data-a="roleagent|${a}" ${far ? 'disabled' : ''}><bdi>${AGENTS[a]}</bdi></button>`).join('')}</span>`;
  return `<div class="pane" data-key="set ${r.ID}">
      <div class="sect">${T('پوشه و ایجنت', 'Folder and agent')}</div>
      <div class="rows">${lrow(T('نام نقش', 'Role name'), '', inp('r-name', r.Name, {save:'role|Name', label:T('نام نقش', 'Role name')}))}
        ${lrow(t('folder'), '', `<span class="v"><bdi>${esc(r.Folder)}</bdi></span>`)}${lrow(t('agents'), '', agents)}</div>
      ${r.Agents.includes('codex') ? `<p class="hint" style="margin-top:8px">${txt(T('بار اول که Codex را در این پوشه باز می‌کنی، خودش می‌پرسد به پوشه و hookهای کندو اعتماد دارد یا نه. تا قبول نکنی پیام‌ها به Codex نمی‌رسند.', 'The first time you open Codex in this folder it asks whether to trust the folder and the hooks of Kandoo. Until you accept, messages do not reach Codex.'))}</p>` : ''}
      <div class="sect">${t('sessions')}</div>
      ${ses.length ? `<p class="hint">${t('defSessionNote')}</p>` : ''}
      ${finder(ses.length, S.rq, 'rq', t('searchSessions'))}
      <div class="rows">${ses.length ? ses.filter(s => finds(S.rq, s.Name, s.Topic, AGENTS[s.Agent], homeName(s.Agent, s.Home))).map(s => { const def = s.ID === r.DefaultSession; return `<div class="lrow" data-key="s-${s.ID}"><span class="pdot live"></span><span class="l"><b>${txt(sessName(s))}</b><span class="path" style="direction:inherit">${agentName(s.Agent, s.Home)} · ${s.Busy ? T('مشغول کار', 'working') : T('بیکار', 'idle')}${s.Name && s.Topic ? ' · ' + txt(s.Topic) : ''}</span></span><button class="btn ${def ? '' : 'quiet'}" style="padding:3px 10px;font-size:var(--t1)" aria-pressed="${def}" data-a="roleset|DefaultSession|${def ? '' : s.ID}">${def ? '✓ ' + t('defSession') : t('makeDef')}</button><span class="v">${when(s.LastActive)}</span></div>`; }).join('') || noHit()
        : `<p class="quiet">${far ? T('سشنی باز نیست.', 'No session is open.') : agentHint(r)} ${T('پیام‌ها تا آن موقع در صندوق می‌مانند.', 'Until then messages stay in the mailbox.')}</p><div class="row2" style="margin:10px 0">${agentBtn(r)}</div>`}
        ${tog(T('اگر سشنی باز نبود، خودش باز کند', 'Open a session when none is open'), r.OpenSession, 'roleset|OpenSession|' + !r.OpenSession, T('وقتی پیام یا کاری برایش هست: سشنش در برنامهٔ Claude، و اگر نداشت یک پنجرهٔ ترمینال', 'Once there is a message or a task for it: its session in the Claude app, or a Terminal window when it has none'))}
        ${r.Agents.length > 1 ? lrow(t('defAgent'), T('ایجنتی که آن پنجره با آن باز می‌شود', 'The agent that window starts'), seg(r.Agents.map(a => [a, `<bdi>${AGENTS[a]}</bdi>`]), r.DefaultAgent, 'roleset|DefaultAgent')) : ''}
        ${!far && (homesOf(r.DefaultAgent).length || r.Home) ? lrow(t('whichHome'), t('whichHomeNote'), homeSelect('r-home', r.DefaultAgent, r.Home, 'data-change="roleHome"')) : ''}</div>
      <div class="sect">${t('roleCard')} ${T('و کانال‌ها', 'and channels')}</div>
      <div class="rows">${tog(T('ایجنت کارت را بدون پرسیدن عوض کند', 'The agent may change the card without asking'), r.CardDirect, 'roleset|CardDirect|' + !r.CardDirect)}${lrow(t('tabChans'), n ? chans(n) : t('emptyChans'), (n ? btn(T('دیدن', 'Look'), 'projchans|' + r.ProjectID, 'quiet') : '') + btn(t('newChannel'), 'wiz|' + r.ID))}</div>
      <div class="sect">${t('notifs')}</div>
      <div class="rows">${tog(t('doneFromMsg'), r.DoneMessage, 'roleset|DoneMessage|' + !r.DoneMessage)}${tog(t('doneDirect'), r.DoneDirect, 'roleset|DoneDirect|' + !r.DoneDirect)}</div>
      ${repoPart(r)}
      <p class="hint" style="margin-top:22px">${txt(t('notKandoo'))}</p>
      <div class="sect">${t('remove')}</div>
      <div class="rows">${lrow(T('حذف صندوق این نقش', 'Remove the mailbox of this role'), T('پوشه دست نمی‌خورد. فقط کندو از آن بیرون می‌رود.', 'The folder stays as it is, only Kandoo leaves it.'), btn(t('remove'), 'rmrole', 'del'))}</div>
    </div>`;
}
const PERSON = '<rect x="2.8" y="4" width="14.4" height="12" rx="1.8"/><circle cx="7.4" cy="8.9" r="1.7"/><path d="M4.9 13.4a2.6 2.6 0 0 1 5 0M12 8.4h2.8M12 11.6h2.8"/>';
export function vRole(){
  const r = I.role[S.role];
  if(!r || r.Removed) return vAll();
  const p = I.proj[r.ProjectID], ms = msgsOfRole(r.ID), cs = chansOfRole(r.ID);
  first(ms.length ? 'msg:' + threads(ms)[0].id : 'card:' + r.ID);
  const beside = desk(openSome()); // before the rows, which mark the message that is read there
  const none = ms.length ? nothing() : emptied(msgsOfRole(r.ID, D.Gone)) || (cs.length ? empty(T('هنوز پیامی نیست.', 'No messages yet.'), btn(t('newMsg'), 'compose', 'pri')) : empty(t('emptyInbox'), r.DeviceID ? btn(t('newChannel'), 'wiz|' + r.ID, 'pri') : btn(t('newMsg'), 'compose', 'pri') + btn(t('newChannel'), 'wiz|' + r.ID)));
  return `<section class="list"><div class="head"><div class="row2 htop"><h1 class="withmk">${lookBtn(r)}<span>${esc(r.Name)}</span></h1><span class="row2 icons">${cs.length || !r.DeviceID ? PEN() : ''}${winBtn(svg(PERSON, 18), T('پروفایل', 'Profile'), 'card')}${winBtn(GEAR, t('tabPrefs'), 'rset')}</span></div><p class="sub"><button class="up" data-a="project|${p?.ID}" data-tip="${T('صفحهٔ پروژه', 'Page of the project')}"><bdi>${esc(p?.Name)}</bdi></button> · ${agentsOf(r)}${r.DeviceID ? SEP() + esc(elsewhere(r)) : ''}</p></div>
      ${sift(ms)}<div class="rows" style="margin-top:4px">${rowsOf(ms.filter(match), none)}</div></section>${grip('list')}${beside}`;
}
// CONTENT is what a window can show: its title and its page.
export const CONTENT = {
  msg:id => { const th = threadOf(I.thread[id][0]); return {title:th.root.Title, body:`<div class="detail" data-key="${id}">${threadBody(th)}</div>`}; },
  set:id => ({title:t('tabPrefs') + ' · ' + I.proj[id].Name, body:projSet(I.proj[id])}),
  jobs:id => ({title:t('tasks') + ' · ' + I.proj[id].Name, body:projTasks(I.proj[id])}),
  card:id => ({title:T('پروفایل', 'Profile') + ' · ' + I.role[id].Name, body:roleCard(I.role[id])}),
  job:id => ({title:I.job[id].Title, body:`<div class="din" data-key="in ${id}"><div class="dh"><h2 dir="auto">${txt(I.job[id].Title)}</h2></div>${inside(I.job[id])}</div>`}),
  page:id => ({title:(I.proj[id] || I.role[id]).Name}), // all of a project or role, only in a window of its own
  rset:id => ({title:t('tabPrefs') + ' · ' + I.role[id].Name, body:roleSet(I.role[id])}),
};

/* ---------- settings ---------- */
const on = k => D.Settings[k] !== '0';
const setTog = (label, key, note) => tog(label, on(key), `setting|${key}|${on(key) ? 0 : 1}`, note);

const ACCESS = {__proto__:null,
  notifications:[() => '<path d="M5.4 13.4V9a4.6 4.6 0 0 1 9.2 0v4.4l1.4 1.6H4ZM8.4 17.2h3.2"/>', 'اعلان‌ها', 'Notifications', 'خبر پیام تازه و پایان کارها', 'News of messages and finished work'],
  microphone:[() => MIC, 'میکروفون', 'Microphone', 'تماس، پیام صوتی و نوشتن با گفتار', 'Calls, voice messages and writing by voice'],
  camera:[() => CAM, 'دوربین', 'Camera', 'فقط در تماس تصویری', 'Only in a video call'],
  sound:[() => SPEAKER, 'صدای مک', 'Sound of the Mac', 'صدای صفحه‌ای که در تماس نشان می‌دهی', 'Goes along with a screen you share in a call'],
};
// accessPart shows what the Mac lets Kandoo do. The Mac asks once for each; after a no only its own settings help.
export function accessPart(){
  const all = (S.access || []).filter(a => ACCESS[a.Kind]);
  if(!all.length) return '';
  const row = ({Kind:k, State:s}) => {
    const [icon, f, e, noteF, noteE] = ACCESS[k], asking = S.asking === k;
    const word = asking ? T('منتظر جواب تو به مک', 'The Mac waits for your answer') : {given:T('داده شده', 'Allowed'), denied:T('رد شده', 'Refused')}[s] || T('هنوز پرسیده نشده', 'Not asked yet');
    return `<div class="lrow">${svg(icon(), 18)}<span class="l">${T(f, e)}<span class="path" style="direction:inherit">${T(noteF, noteE)}</span></span>
      <span class="v" role="status" style="${asking ? '' : s === 'given' ? 'color:var(--good-ink)' : s === 'denied' ? 'color:var(--bad)' : ''}">${word}</span>${asking || s === 'given' ? '' : s === 'denied' ? btn(T('تنظیمات مک', 'System Settings'), 'accessopen|' + k, 'quiet') : S.asking ? '' : btn(T('اجازه بده', 'Allow'), 'accessask|' + k, 'quiet')}</div>`;
  };
  const open = all.filter(a => a.State === 'unasked');
  return `<div class="sect" style="display:flex;align-items:center;justify-content:space-between">${T('دسترسی‌های مک', 'What the Mac allows')}${open.length && !S.asking ? btn(T('گرفتن همه', 'Allow all'), 'accessask', 'pri') : ''}</div>
    <div class="rows">${all.map(row).join('')}</div>
    <p class="hint" style="margin-top:8px">${T('مک هر کدام را یک بار می‌پرسد و جوابت در نسخه‌های بعدی می‌ماند.', 'The Mac asks once for each, and later versions keep your answer.')}</p>`;
}

// changesIn lists what versions brought. The text of a newer one comes from the internet, so it stays text.
const changesIn = vs => `<div class="news" id="news">${vs.map(v => `<b>${T('تازه‌های ', 'New in ')}<bdi>${esc(v.Version)}</bdi></b><ul>${(T(v.Fa, v.En) || []).map(x => `<li>${txt(x)}</li>`).join('')}</ul>`).join('')}</div>`;

function prefsGen(){
  const u = D.Update, set = D.Settings;
  const d = S.dl, part = d?.size ? Math.min(100, Math.floor(d.got / d.size * 100)) : 0;
  const upd = d ? `<span class="dl" data-calm><span class="prog ${d.size ? '' : 'any'}" role="progressbar" aria-label="${T('دانلود نسخهٔ تازه', 'Downloading the new version')}" aria-valuemin="0" aria-valuemax="100" ${d.size ? `aria-valuenow="${part}"` : ''}><i style="width:${d.size ? part : 30}%"></i></span>
      <span class="path" style="direction:inherit">${!d.size ? T('در حال وصل شدن', 'Connecting') : d.got >= d.size ? T('دانلود شد. در حال آماده کردن', 'Downloaded. Getting it ready') : `${fa(part)}${T('٪', '%')} · ${bytes(d.got)} ${T('از', 'of')} ${bytes(d.size)}`}</span></span>`
    : u.Error ? `<span class="path" style="direction:inherit;color:var(--bad)">${u.Code === 'download' ? t('updBroke') : T('نشد: ', 'Did not work: ') + `<bdi>${esc(u.Error)}</bdi>`}</span>`
    : u.Version ? `<span class="path" style="direction:inherit;color:var(--accent-ink)">${T('نسخهٔ ', 'Version ')}<bdi>${esc(u.Version)}</bdi>${u.Ready ? T(' آماده است. وقتی پنجره بسته باشد خودش جایگزین می‌شود، یا همین حالا اجرای دوباره را بزن', ' is ready. It takes over while the window is closed, or restart now') : T(' آمده است. با اینترنت کند، دانلودش چند دقیقه طول می‌کشد', ' is out. On a slow line the download takes some minutes')}</span>` : said('update');
  return `<div class="sect">${t('profile')}</div>
    <div class="rows"><div class="lrow">${face(D.Me, true)}${S.editName
      ? `<span class="l">${inp('pname', D.Me.Name, {w:'220px', label:t('nameLbl')})}</span>${btn(t('save'), 'savename', 'pri')}${btn(t('cancel'), 'set|editName|', 'quiet')}`
      : `<span class="l"><b>${esc(D.Me.Name || T('بی‌نام', 'No name'))}</b><span class="path" style="direction:inherit">${D.Me.Email ? `<bdi>${esc(D.Me.Email)}</bdi> · ` : ''}${T('عکس از حساب Tailscale', 'Picture from your Tailscale account')}</span></span>${btn(t('edit'), 'set|editName|1', 'quiet')}`}</div></div>
    <div class="sect">${t('appearance')}</div>
    <div class="rows">${lrow(t('theme'), '', seg([['', t('thSystem')], ['light', t('thLight')], ['dark', t('thDark')]], set.theme || '', 'setting|theme'))}
      ${lrow(t('language'), '', seg([['', t('thSystem')], ['fa', 'فارسی'], ['en', 'English']], set.language || '', 'setting|language'))}</div>
    <div class="sect">${T('شروع و آپدیت', 'Start and updates')}</div>
    <div class="rows">${setTog(T('باز شدن کندو با روشن شدن مک', 'Open Kandoo when the Mac starts'), 'open_at_login', T('بی‌صدا در منوبار', 'Quietly, in the menu bar'))}
      ${setTog(t('autoUpd'), 'auto_update')}
      ${lrow(t('checkUpd'), T('نسخهٔ ', 'Version ') + `<bdi>${esc(D.Version)}</bdi>` + (D.Changes && !u.Changes?.length ? ` · <button class="wordbtn" data-a="set|news|${S.news ? '' : 1}" aria-expanded="${!!S.news}">${T('تازه‌های این نسخه', 'What is new in it')}</button>` : ''), d ? '' : u.Version && !u.Ready ? btn(T('نصب کن', 'Install'), 'updinstall', 'pri') : u.Ready ? btn(T('اجرای دوباره', 'Restart'), 'updrestart', 'pri') : btn(t('checkNow'), 'updcheck', 'quiet'), upd)}${u.Changes?.length ? changesIn(u.Changes) : S.news && D.Changes ? changesIn([D.Changes]) : ''}</div>
    ${accessPart()}
    <div class="sect">${t('shortcuts')}</div><div class="rows"><button class="lrow" data-a="open|keys"><span class="l">${t('shortcuts')}</span><span class="v"><kbd>?</kbd></span></button></div>
    <div class="sect">${t('logout')}</div><div class="row2">${btn(t('logout'), 'open|logout', 'del')}</div>`;
}
const prefsDev = () => `<div class="sect">${t('devices')}</div>
    <div class="rows"><div class="lrow"><span class="pdot live"></span><span class="l">${inp('d-name', D.DeviceName, {save:'device|name', label:T('نام این دستگاه', 'Name of this device')})}</span><span class="v">${t('thisDevice')}</span></div>
      ${D.Devices.map(d => `<div class="lrow"><span class="pdot ${d.Online ? 'live' : ''}"></span><span class="l"><b><bdi>${esc(d.Name)}</bdi></b><span class="path" style="direction:inherit">${d.Online ? T('روشن', 'On') : T('خاموش، آخرین بار ', 'Off, last seen ') + when(d.LastSeen)}${d.Version ? ` · <bdi>${esc(d.Version)}</bdi>` : ''}</span></span>${btn(t('remove'), 'open|rmdev|' + d.ID, 'quiet')}</div>`).join('')}
      ${addRow(t('addDevice'), 'adddev', '<bdi>QR</bdi>')}
      ${D.Devices.length || D.Peers.length ? '' : addRow(T('وصل کردن این مک به کندوی دیگرم', 'Join this Mac to my other Kandoo'), 'open|join')}</div>
    <p class="hint" style="margin-top:8px">${T('هر دستگاهی که با پروفایل تو وارد شده، همین صندوق را می‌بیند. تصمیمی که برای دستگاه خاموش بگیری، با روشن شدنش اجرا می‌شود.', 'Every device with your profile sees the same mailbox. A decision for a device that is off takes effect once it is on.')}</p>`;

function netPart(){
  const n = D.Net, soon = !zero(n.Expiry) && new Date(n.Expiry) - new Date() < 14 * 864e5;
  const people = D.Peers.filter(p => [...D.chans, ...D.Shares].some(c => c.PeerID === p.ID)), blocked = D.Peers.filter(p => p.Blocked);
  return `<div class="rows" style="margin-top:12px">
      <div class="lrow"><span class="pdot ${n.Running ? 'live' : n.Error ? 'err' : ''}"></span><span class="l"><b><bdi>${esc(n.Name || 'Tailscale')}</bdi></b>
        <span class="path" style="direction:inherit">${n.Running ? t('tsOn') : n.Login ? T('باید وارد شوی', 'You have to sign in') : n.Approval ? T('مدیر شبکه باید این دستگاه را تأیید کند', 'The admin of the network has to approve this device') : n.Error ? esc(n.Error) : T('در حال وصل شدن', 'Connecting')}</span></span>
        ${n.Login ? btn(T('ورود', 'Sign in'), 'login', 'pri') : `<span class="v">${esc(names(D.DeviceName, n.Node.split('@')[1]))}</span>`}</div>
      ${soon ? lrow(T('ورود به‌زودی تمام می‌شود', 'The sign in ends soon'), exact(n.Expiry) + '<br>' + T('بعد از آن کانال‌ها قطع می‌شوند تا دوباره وارد شوی. با Disable key expiry در منوی این دستگاه دیگر تمام نمی‌شود.', 'After that the channels are cut off until you sign in again. Disable key expiry in the menu of this device stops it from ending.'), btn(t('machines'), 'openurl|https://login.tailscale.com/admin/machines', 'quiet')) : ''}
      ${lrow(t('tsShared'), people.length ? people.map(p => esc(p.Name)).join(SEP()) : t('tsSharedNote'), `<span class="v">${count(people.length, 'نفر', people.length === 1 ? 'person' : 'people')}</span>${n.Token && n.Running ? btn(T('چه کسی دسترسی دارد؟', 'Who has access?'), 'guests', 'quiet') : ''}`)}
      ${blocked.map(p => lrow(`<b>${esc(p.Name)}</b>`, T('مسدود', 'Blocked'), btn(T('رفع مسدودی', 'Unblock'), 'block|' + p.ID + '|', 'quiet'))).join('')}</div>
    <p class="hint" style="margin-top:10px">${t('tsRule')}</p>
    <div class="sect">${T('توکن برای دعوت کردن', 'Token for invites')}</div><p class="hint">${T('برای ساختن لینک دعوت و حذف دستگاه لازم است. در صفحهٔ Tailscale بخش Access tokens یکی بساز و اینجا بگذار. حداکثر ۹۰ روز کار می‌کند و در Keychain می‌ماند.', 'Needed to make invite links and to remove a device. Make one on the Tailscale page under Access tokens. It works for up to 90 days and stays in the Keychain.')}</p>
    ${tokenForm()}${!n.Token || zero(n.TokenEnd) ? '' : `<p class="${new Date(n.TokenEnd) - new Date() < 14 * 864e5 ? 'errbox' : 'hint'}" style="margin-top:8px">${new Date(n.TokenEnd) < new Date()
      ? T('این توکن تمام شده. یکی تازه بساز و همین‌جا بگذار. کانال‌های باز کار می‌کنند.', 'This token has ended. Make a new one and put it here. Open channels keep working.')
      : T('این توکن تا این تاریخ کار می‌کند: ', 'This token works until ') + exact(n.TokenEnd)}</p>`}`;
}
export const tokenForm = () => `<div class="row2" style="margin-top:10px"><input id="ts-tok" type="password" class="field ltr" style="max-width:280px" autocomplete="off" placeholder="${D.Net.Token ? '••••••••' : 'tskey-api-...'}" aria-label="${T('توکن Tailscale', 'Tailscale token')}">
      ${btn(T('آزمایش و ذخیره', 'Test and save'), 'tstoken')}${D.Net.Token ? btn(t('remove'), 'tstoken|x', 'quiet') : ''}${btn(T('صفحهٔ توکن‌ها', 'Token page'), 'openurl|https://login.tailscale.com/admin/settings/keys', 'quiet')}</div>${said('ts')}`;

const gitPart = () => `<p class="hint" style="margin-top:14px">${t('gitAccountsNote')}</p>
    <div class="rows" style="margin-top:6px">${Object.keys(GITS).map(k => `<div class="lrow"><span class="l"><b><bdi>${GITS[k]}</bdi></b>${said('git-' + k) || (D.Git[k] ? `<span class="path" style="direction:inherit">${T('توکن دارد', 'Has a token')}</span>` : '')}</span>
        <input id="g-${k}" type="password" class="field ltr" style="max-width:190px" autocomplete="off" placeholder="${D.Git[k] ? '••••••••' : ''}" aria-label="${GITS[k]}">${btn(t('save'), 'gittoken|' + k)}${D.Git[k] ? btn(t('gitTest'), 'gittest|' + k, 'quiet') + btn(t('remove'), 'gittoken|' + k + '|x', 'quiet') : ''}</div>`).join('')}</div>
    <p class="hint" style="margin-top:8px">${T('توکن فقط خواندن ریپو و پایپلاین لازم دارد. ', 'The token only has to read the repository and its pipelines. ')}${t('repoTokenNote')}</p>`;

// While it moves, each channel and picture leaves the old space for good, so what is left there says how far it is.
function moveRow(s){
  const go = S.moving?.from === s.ID && S.moving, {chans, photos} = inSpace(s.ID), name = T('انتقال به فضای دیگر', 'Move to another space');
  if(!go) return lrow(name, T('همه چیز این فضا را یک‌جا به فضای دیگرت می‌برد', 'Takes all that is in this space to another one of yours'), btn(T('انتقال…', 'Move…'), 'open|movestore|' + s.ID, '', S.moving ? 'disabled' : ''));
  const done = Math.max(0, go.all - chans.length - photos.length);
  return lrow(T(`در حال انتقال به ${iso(esc(I.store[go.to]?.Name))}`, `Moving to ${iso(esc(I.store[go.to]?.Name))}`), T(`${fa(done)} از ${fa(go.all)} · کندو را نبند`, `${done} of ${go.all} · keep Kandoo open`),
    `<progress class="moved" max="${go.all || 1}" value="${done}" aria-label="${name}"></progress>`);
}

function storePart(){
  const here = D.Messages.filter(m => !m.Wiped && !I.chan[m.ChannelID]?.DeviceID), size = here.reduce((n, m) => n + sizeOf(m), 0), files = here.reduce((n, m) => n + m.Files.length, 0), nothingYet = T('هنوز چیزی ندارد', 'Nothing yet');
  return `<p class="hint" style="margin-top:14px">${t('storeNote')}</p>
    <div class="rows" style="margin-top:6px">${lrow(t('whereLocal'), join(here.length && count(here.length, 'پیام', 'messages'), files && count(files, 'پیوست', 'files')) || nothingYet, size ? `<span class="v">${bytes(size)}</span>` : '')}
      ${lrow(T('در فضای ذخیره‌سازی', 'In a storage space'), D.Kept.length ? count(D.Kept.length, 'مورد', 'items') : nothingYet, D.Kept.length ? `<span class="v">${bytes(D.Kept.reduce((n, k) => n + k.Size, 0))}</span>` : '')}
      ${lrow(t('manageSpace'), t('purgeNote'), btn(t('manageSpace'), 'open|space'))}
      ${tog(t('autoDel'), D.Settings.auto_delete === '1', 'setting|auto_delete|' + (D.Settings.auto_delete === '1' ? 0 : 1), t('autoDelNote'))}</div>${said('purge')}
    ${D.Stores.map(s => { const cs = D.chans.filter(c => c.StoreID === s.ID); return `<div class="sect">${esc(s.Name)}</div>
      ${s.Error ? `<p class="errbox">${T('این فضا خطا می‌دهد: ', 'This space has a problem: ')}<bdi>${esc(s.Error)}</bdi></p>` : ''}
      <div class="rows">${lrow(`<bdi>${STORES[s.Kind]}</bdi>`, `<bdi>${esc(s.Endpoint)}${s.Bucket ? ' · ' + esc(s.Bucket) : ''}</bdi>`, btn(t('edit'), 'editstore|' + s.ID, 'quiet'))}
        ${lrow(t('usedBy'), cs.length ? '' : t('noChan'), btn(t('addChanToStore'), 'open|storechan|' + s.ID, 'quiet'))}
        ${cs.map(c => lrow(`<b>${esc(chTitle(c))}</b>`, '', btn(T('برداشتن', 'Take off'), 'chanstore|' + c.ID + '|', 'quiet'))).join('')}
        ${moveRow(s)}
        ${lrow(t('rmStore'), t('rmStoreNote'), btn(t('remove'), 'open|rmstore|' + s.ID, 'del', S.moving ? 'disabled' : ''))}</div>`; }).join('')}
    <div class="rows" style="margin-top:12px">${addRow(t('addStore'), 'editstore', `<bdi>${t('addStoreNote')}</bdi>`)}</div>`;
}

function chatPart(){
  const all = D.Chats.filter(r => r.Count), sum = k => all.reduce((n, r) => n + r[k], 0);
  const holds = (n, files, size) => [n && count(n, 'پیام', n === 1 ? 'message' : 'messages'), files && T(fa(files) + ' عکس، فایل و صدا', fa(files) + ' pictures, files and recordings'), size && bytes(size)].filter(Boolean).join(' · ');
  return `<div class="rows" style="margin-top:12px">${setTog(T('اعلان پیام تازه', 'Notify about new messages'), 'chat_notify', T('نام فرستنده در اعلان مک می‌آید، نه متن پیام', 'The notification has the name of the sender, never the text'))}
      ${setTog(T('نشان «دیده شد»', 'Show “Seen”'), 'chat_seen', T('همکارت می‌بیند که پیامش را خوانده‌ای', 'Your colleague sees that you have read their message'))}</div>
    <div class="sect">${T('پاک کردن گفتگوها', 'Clear chats')}</div><p class="hint">${T('پیام‌ها می‌مانند تا خودت پاکشان کنی. فقط از همین مک پاک می‌شوند.', 'Messages stay until you clear them. They are cleared from this Mac only.')}</p>
    <div class="rows" style="margin-top:6px">${all.map(r => `<div class="lrow">${face(I.peer[r.PeerID], true)}<span class="l"><b><bdi>${esc(I.peer[r.PeerID]?.Name)}</bdi></b><span class="path" style="direction:inherit">${holds(r.Count, r.Files, r.Size)}</span></span>${btn(T('پاک کردن…', 'Clear…'), 'cwipe|' + r.PeerID, '', `aria-label="${T('پاک کردن گفتگو با ', 'Clear the chat with ')}${esc(I.peer[r.PeerID]?.Name)}"`)}</div>`).join('') || `<p class="quiet" style="padding:10px 0">${T('هنوز گفتگویی نیست.', 'There are no chats yet.')}</p>`}
      ${all.length ? lrow(T('همهٔ گفتگوها', 'All chats'), holds(sum('Count'), sum('Files'), sum('Size')), btn(T('پاک کردن همه…', 'Clear all…'), 'cwipe|', 'del')) : ''}</div>${said('chat')}`;
}

function logPart(){
  const x = S.logs, when = l => new Date(l.At).toLocaleString(LANG === 'en' ? 'en-GB' : 'fa-IR', {month:'numeric', day:'numeric', hour:'2-digit', minute:'2-digit', second:'2-digit'});
  return `<p class="hint" style="margin-top:14px">${T('کارهایی که کندو کرده و خطاهایش. ۷ روز و حداکثر ۱۰ مگابایت می‌ماند. متن پیام‌ها، توکن‌ها و کلیدها در آن نیست.', 'What Kandoo did, and its errors. Kept for 7 days and up to 10 MB. No message texts, tokens or keys are in it.')}</p>
    <div class="row2" style="margin-top:12px">${seg([['', t('dirAll')], ['1', T('فقط خطاها', 'Only errors')]], S.logBad || '', 'logs')}
      <span class="row2" style="margin-inline-start:auto">${btn(T('تازه کردن', 'Refresh'), 'logs|' + (S.logBad || ''), 'quiet')}${btn(T('کپی', 'Copy'), 'logcopy', '', x?.length ? '' : 'disabled')}${btn(T('ذخیرهٔ فایل', 'Save as a file'), 'logsave', '', x?.length ? '' : 'disabled')}</span></div>${said('logs')}
    ${!x ? '' : x.length ? `<div class="log" dir="ltr" tabindex="0" role="log" aria-label="${t('tabLogs')}">${x.map(l => `<div class="${l.Level === 'ERROR' ? 'bad' : l.Level === 'WARN' ? 'warn' : ''}"><time>${when(l)}</time> <b>${esc(l.Level)}</b> <bdi>${esc(l.Text)}</bdi></div>`).join('')}</div>`
      : `<p class="quiet" style="padding:14px 0">${S.logBad ? T('هیچ خطایی ثبت نشده.', 'No errors are recorded.') : T('هنوز چیزی ثبت نشده.', 'Nothing is recorded yet.')}</p>`}`;
}

// What another page points at shines once.
const jobPart = () => `<div class="rows ${S.lit === 'job_check' ? 'lit' : ''}" style="margin-top:12px">${tog(T('تأیید پایان کارها با خودم', 'I check finished tasks myself'), D.Settings.job_check === '1', 'setting|job_check|' + (D.Settings.job_check === '1' ? 0 : 1),
    T('کار تمام‌شده در «بررسی» می‌ماند تا خودت آن را به «انجام شد» ببری. کاری که همکارت خواسته با خود اوست.', 'A finished task stays in “Review” until you bring it to “Done”. What a colleague asked for is theirs to check.'))}</div>`;

// followPart is where any project is set aside, and found again among very many.
const ROWS = 8; // projects at a time
function followPart(){
  const away = D.Projects.filter(p => isAside(p.ID)).length, only = away && S.asideOnly, most = Number(S.asideMax) || ROWS;
  const hits = lately(D.Projects.filter(p => (!only || isAside(p.ID)) && finds(S.asideq, p.Name, I.ws[p.WorkspaceID]?.Name || '')), j => j.ProjectID), rest = hits.length - most;
  if(!D.Projects.length) return '';
  return `<div class="sect">${T('در جریان کدام پروژه‌ها باشم؟', 'Which projects do I follow?')}</div>
    <p class="hint">${T('پروژه‌ای که خاموش باشد، در فهرست پروژه‌ها، نقشه، تخته و اعلان‌ها نمی‌آید. چیزی که منتظر خودت باشد باز هم به تو می‌رسد.', 'A project that is off is not in the lists, on the map, on the board or in notifications. What waits for you still reaches you.')}</p>
    ${away ? `<div style="margin-top:12px">${seg([['', t('dirAll')], ['1', T('کنار گذاشته‌شده ', 'Set aside ') + fa(away)]], only ? '1' : '', 'set|asideOnly')}</div>` : ''}
    ${finder(D.Projects.length > ROWS ? 2 : 1, S.asideq, 'asideq', T('نام پروژه یا فضای کاری', 'Name of a project or workspace'))}
    <div class="rows" style="margin-top:10px">${hits.slice(0, most).map(p => `${tog(iso(esc(p.Name)), !isAside(p.ID), 'aside|' + p.ID, (I.ws[p.WorkspaceID] ? iso(esc(I.ws[p.WorkspaceID].Name)) : t('noSpace')) + withWhom(p.ID))}`).join('') || noHit()}</div>
    ${rest > 0 ? `<div class="row2" style="margin-top:10px">${btn(T('بیشتر', 'More'), 'set|asideMax|' + (most + 25), 'quiet')}<span class="hint">${T(`${fa(rest)} پروژهٔ دیگر هم هست`, `${rest} more projects`)}</span></div>` : ''}`;
}

export function vPrefs(){
  const tb = (k, x) => `<button class="${S.prefTab === k ? 'on' : ''}" aria-pressed="${S.prefTab === k}" data-a="set|prefTab|${k}">${t(x)}</button>`;
  let inner;
  if(S.prefTab === 'gen') inner = prefsGen();
  else if(S.prefTab === 'dev') inner = prefsDev();
  else if(S.prefTab === 'phone') inner = phonePart();
  else if(S.prefTab === 'conn') inner = `<div class="tabs" style="margin-top:12px">${[['ts', 'connTs'], ['git', 'gitAccounts'], ['store', 'storeSpaces']].map(([k, x]) => `<button class="${S.connTab === k ? 'on' : ''}" aria-pressed="${S.connTab === k}" data-a="set|connTab|${k}">${t(x)}</button>`).join('')}</div>`
    + (S.connTab === 'ts' ? netPart() : S.connTab === 'git' ? gitPart() : storePart());
  else if(S.prefTab === 'chat') inner = chatPart();
  else if(S.prefTab === 'jobs') inner = jobPart() + commandPart() + followPart();
  else if(S.prefTab === 'speech') inner = speechPart();
  else if(S.prefTab === 'notif') inner = `<div class="sect">${t('notifs')}</div>
    <div class="rows">${setTog(t('mbBadge'), 'badge')}${setTog(t('osNotif'), 'notify_mac')}</div>
    <div class="sect">${t('notifKinds')}</div>
    <div class="rows">${tog(t('notifAgents'), D.Settings.notify_agents === '1', 'setting|notify_agents|' + (D.Settings.notify_agents === '1' ? 0 : 1), T('هر بار که ایجنتی در پوشه‌ای باز یا بسته شود', 'Each time an agent opens or closes in a folder'))}${setTog(t('notifDevices'), 'notify_devices')}${setTog(t('notifRepo'), 'notify_repo')}${setTog(t('notifChannels'), 'notify_channels')}</div>
    <p class="hint" style="margin-top:8px">${T('همهٔ این‌ها با زمان دقیق ثبت می‌شوند، چه اعلانشان روشن باشد چه خاموش. از فیلتر «سیستمی» در همهٔ پیام‌ها دیده می‌شوند.', 'Every one of these is recorded with an exact time, whether its notification is on or off. Open them with the System filter in all messages.')}</p>
    <div class="row2" style="margin-top:12px">${btn(t('dirSys'), 'sysview')}</div>`;
  else if(S.prefTab === 'logs') inner = logPart();
  else inner = `<div class="sect">${t('testing')}</div>
    <div class="rows">${tog(t('testMode'), D.Test, 'test|' + (D.Test ? '' : 1), t('testModeNote'))}${lrow(t('testReset'), t('testResetNote'), btn(t('testReset'), 'open|treset', D.Test ? '' : 'quiet'), said('test'))}</div>
    <div class="sect">${t('backup')}</div>
    <div class="rows">${lrow(t('backup'), T('پیام‌ها، کانال‌ها و کلیدها. پیوست‌ها داخلش نیستند.', 'Messages, channels and keys. Attachments are not in it.'), btn(t('backupMake'), 'open|backup', 'quiet') + btn(t('backupRestore'), 'open|restore', 'quiet'), said('backup'))}
      ${lrow(t('techReport'), t('techNote'), btn(t('make'), 'report', 'quiet'), said('report'))}</div>`;
  return `<section class="pane"><div class="head"><h1>${t('prefs')}</h1><p class="sub">${T('چیزهایی که به همهٔ فضاهای کاری مربوط‌اند', 'Everything that applies across workspaces')}</p></div>
    <div class="tabs">${tb('gen', 'tabGen')}${tb('dev', 'tabDevices')}${tb('phone', 'tabPhone')}${tb('conn', 'tabConn')}${tb('chat', 'tabChat')}${tb('jobs', 'tabJobs')}${tb('speech', 'tabSpeech')}${tb('notif', 'tabNotifs')}<button class="${S.prefTab === 'logs' ? 'on' : ''}" aria-pressed="${S.prefTab === 'logs'}" data-a="logs|">${t('tabLogs')}</button>${tb('adv', 'tabAdv')}</div>${inner}</section>`;
}

/* ---------- menu bar popover ---------- */
export function popover(){
  const ms = pending(), more = asks().length, all = ms.length + more, until = snoozed('all'), late = threads(D.Messages).filter(th => !th.ask).slice(0, 3);
  return `<div class="mb"><div class="h" style="color:var(--accent)">${HEX}<b style="flex:1;font-size:var(--t3);color:var(--ink)">${t('brand')}</b>${all ? `<span class="hint">${fa(all)} ${T('منتظر تأیید', 'waiting')}</span>` : ''}</div>
    ${D.Test ? testBar() : ''}
    <div class="c" data-key="${S.mbAll ? 'all' : 'pending'}"><div class="chips" style="padding:8px 0 4px"><button class="chip ${S.mbAll ? '' : 'on'}" aria-pressed="${!S.mbAll}" data-a="set|mbAll|">${t('pending')}</button><button class="chip ${S.mbAll ? 'on' : ''}" aria-pressed="${!!S.mbAll}" data-a="set|mbAll|1">${t('all')}</button>
        <button class="chip" data-a="${until ? 'unsnooze|all' : 'snooze1'}" style="margin-inline-start:auto">${until ? t('snoozeOff') : t('snooze') + ' · ' + t('snoozeHour')}</button></div>
      ${until ? `<p class="hint" style="color:var(--accent-ink);padding-bottom:6px">${t('snoozeOn', when(until))}</p>` : ''}
      ${D.Problem || anyErr() ? `<p class="errbox" style="margin:6px 0">${D.Problem ? T('ایجنت‌ها به کندو وصل نمی‌شوند', 'Agents cannot reach Kandoo') : T('جایی مشکلی هست. پنجرهٔ کندو نشانش می‌دهد.', 'Something has a problem. The Kandoo window shows where.')}</p>` : ''}
      ${S.mbAll ? threads(D.Messages).slice(0, 20).map(th => `<div class="lrow" style="padding:9px 0"><span class="l" style="font-size:var(--t2)"><bdi>${txt(th.root.Title)}</bdi><span class="path" style="direction:inherit">${route(th.root)}</span></span><span class="v" style="font-size:var(--t1)">${statusText(th.ask || th.last)}</span></div>`).join('') || empty(t('emptyInbox'))
      : (ms.map(m => `<div class="lrow ${S.sel === m.ID ? 'on' : ''}" data-key="${m.ID}" style="display:block;padding:12px 0">
        <div class="rtop">${avatar(m)}<span class="rwho"><bdi>${esc(whoWrote(m))}</bdi></span>${m.Urgent ? urgentFlag() : ''}<span class="rwhen">${when(m.CreatedAt)}</span></div>
        <div class="rttl" dir="auto">${txt(m.Title)}</div><div class="rroute">${m.Status === 'held' ? T('می‌خواهد بفرستد · ', 'Wants to send · ') : ''}${route(m)}</div>${S.no === m.ID ? whyNot(m) : `<div class="row2" style="margin-top:9px">${decide(m, true)}</div>`}</div>`).join('') || (more ? '' : `<p class="quiet" style="padding:14px 0">${t('emptyPending')}</p>`))
        + (more ? `<button class="lrow" data-a="window|pending"><span class="bell"></span><span class="l" style="font-size:var(--t2)">${ms.length ? T(`${fa(more)} مورد دیگر`, `${more} more`) : count(more, 'مورد', more === 1 ? 'item' : 'items')}</span><span class="v">${T('دیدن در کندو', 'Look in Kandoo')}</span></button>` : '')
        + (late.length ? `<div class="sect" style="padding:14px 0 2px">${T('تازه رسیده', 'Just arrived')}</div>${late.map(th => `<div class="lrow" style="padding:8px 0"><span class="l" style="font-size:var(--t2)"><bdi>${txt(th.root.Title)}</bdi></span><span class="v" style="font-size:var(--t1)">${statusText(th.last)}</span></div>`).join('')}` : '')}
    </div>
    <div class="f">${btn(T('باز کردن پنجرهٔ کندو', 'Open the Kandoo window'), 'window', 'quiet', 'style="flex:1"')}${btn(GEAR, 'window|prefs', 'quiet', `aria-label="${t('prefs')}"`)}${btn(T('بستن کندو', 'Quit'), 'quit', 'quiet')}</div></div>`;
}
export const testBar = () => `<div class="testbar">${FLASK}<span>${t('testBar')}</span>${btn(t('testExit'), 'test|', 'quiet x', 'style="padding:3px 10px;color:inherit"')}</div>`;
