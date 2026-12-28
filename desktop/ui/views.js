// The pages of the window. Each returns HTML, and data-a names what a click does.
import {D, I, S, T, t, fa, esc, txt, count, kind, zero, when, exact, bytes, SEP, iso, names, KINDS, AGENTS, GITS, STORES, LANG,
  roleName, projOf, projRoles, wsProjects, chansOf, chansOfRole, sessions, deviceName, chKind, sideOf, otherEnd, endName, chTitle, chState, chBad,
  sharesOf, sharedWith, remotesOf, remoteName, theirRoles, peerName, incoming, link, asking, isIn, isOut, needsMe, endOf, whoWrote, route, manualBy, statusText, statusClass, threads, threadOf, pending, msgsOf, msgsOfRole, msgsOfWs, pendP, errP, anyErr,
  snoozed, sizeOf, inStore, canWipe, MAG, FLASK, CLIP, LAPTOP, CLOUD, TRASH, GEAR, MOON, HEX, homesOf, homeName, agentName, agentsOf, finds} from './data.js';

export const sw = (on, action, label, off) => `<button class="sw ${on ? 'on' : ''}" role="switch" aria-checked="${!!on}" aria-label="${esc(label)}" data-a="${action}" ${off ? 'disabled' : ''}><i></i></button>`;
export const seg = (options, cur, action) => `<div class="seg">${options.map(([v, l]) =>
  `<button class="${v === cur ? 'on' : ''}" aria-pressed="${v === cur}" data-a="${action}|${v}">${l}</button>`).join('')}</div>`;
export const lrow = (l, note, right, extra = '') => `<div class="lrow"><span class="l">${l}${note ? `<span class="path" style="direction:inherit">${note}</span>` : ''}${extra}</span>${right}</div>`;
export const tog = (l, on, action, note) => lrow(l, note, sw(on, action, l));
export const btn = (label, action, cls = '', attr = '') => `<button class="btn ${cls}" data-a="${action}" ${attr}>${label}</button>`;
const addRow = (label, action, note = '') => `<button class="lrow" data-a="${action}"><span class="l" style="color:var(--tint);font-weight:600">${label}</span><span class="v">${note}</span></button>`;
const said = key => S.msg[key] ? `<span class="path" role="status" style="direction:inherit;color:var(--${S.msg[key].bad ? 'bad' : 'good'})">${txt(S.msg[key].text)}</span>` : '';
const empty = (text, button = '') => `<p class="quiet" style="padding:14px 0">${text}</p>${button ? `<div class="row2">${button}</div>` : ''}`;
const inp = (id, value, o = {}) => `<input id="${id}" class="field ${o.ltr ? 'ltr' : ''} ${o.cls || ''}" value="${esc(value)}" type="${o.type || 'text'}" style="max-width:${o.w || '260px'}"
  placeholder="${esc(o.ph || '')}" aria-label="${esc(o.label || '')}" autocomplete="off" spellcheck="false" ${o.save ? `data-save="${o.save}"` : ''}>`;
export {inp};
// finder is the search field above a list, once there is something to search.
export const finder = (n, q, live, label) => n > 1 ? `<input id="find-${live}" class="srch" style="margin-top:12px" placeholder="${label}" aria-label="${label}" value="${esc(q || '')}" data-live="${live}" autocomplete="off" spellcheck="false">` : '';
export const homeSelect = (id, a, cur, attr) => `<select id="${id}" class="field" ${attr} aria-label="${t('whichHome')}">${['', ...new Set([...homesOf(a).map(h => h.Dir), cur].filter(Boolean))].map(d => `<option value="${esc(d)}" ${d === cur ? 'selected' : ''}>${esc(homeName(a, d))}</option>`).join('')}</select>`;
const noHit = () => `<p class="quiet" style="padding:10px 0">${t('noHit')}</p>`;
const roles = n => count(n, 'نقش', n === 1 ? 'role' : 'roles'), chans = n => count(n, 'کانال', n === 1 ? 'channel' : 'channels');
const withWhom = id => { const who = sharedWith(id); return who.length ? SEP() + T('مشترک با ', 'shared with ') + who.map(n => iso(esc(n))).join(SEP()) : ''; };
// head is the top of a workspace or a project. What sits on another device of the user is shared there.
const spaceHead = (x, kind, sub) => `<div class="head"><div class="row2" style="justify-content:space-between"><h1>${esc(x.Name)}</h1>${x.DeviceID ? '' : btn(t('share'), `share|${kind}|${x.ID}`, 'quiet')}</div><p class="sub">${sub}${withWhom(x.ID)}</p></div>`;
const elsewhere = x => x?.DeviceID ? T('روی ', 'on ') + deviceName(x.DeviceID) : '';

/* ---------- sidebar ---------- */
export function sidebar(){
  const projRow = p => {
    const on = (S.view === 'project' || S.view === 'role') && S.project === p.ID, n = pendP(p.ID), live = projRoles(p.ID).some(r => sessions(r.ID).length);
    return `<button class="nav sub ${on ? 'on' : ''}" draggable="${!p.DeviceID}" data-drag="${p.ID}" data-a="project|${p.ID}" title="${esc(elsewhere(p))}">
      <span class="pdot ${errP(p.ID) ? 'err' : live ? 'live' : ''}"></span><span class="l">${esc(p.Name)}</span>
      ${n ? `<span class="cnt">${fa(n)}</span>` : ''}</button>` + (on ? `<div class="tree2">${projRoles(p.ID).map(r => `
      <button class="nav sub2 ${S.view === 'role' && S.role === r.ID ? 'on' : ''}" data-a="role|${r.ID}"><span class="l" dir="auto">${esc(r.Name)}</span>
        ${r.InstallError ? '<span class="pdot err"></span>' : r.CardNew || r.Skill ? '<span class="bell"></span>' : ''}</button>`).join('')}</div>${theirs(p)}` : '');
  };
  const theirs = p => { const all = theirRoles(p.ID); return all.length ? `<div class="tree2 far">${all.map(cs => {
    const c = cs[0], who = peerName(c), at = S.view === 'project' && S.pTab === 'chan' && cs.some(x => x.ID === S.chan);
    const own = cs.map(x => roleName(sideOf(x, p.ID).RoleID)).join(T('، ', ', ')), tip = T(`نقش ${who}، کانال با ${own}`, `A role of ${who}, channel with ${own}`);
    return `<button class="nav sub2 ${at ? 'on' : ''}" data-a="gochan|${c.ID}" title="${esc(tip)}"><span aria-hidden="true">${face(I.peer[c.PeerID])}</span><span class="l" dir="auto">${esc(c.Remote.Role)}</span>
      ${cs.some(chBad) ? '<span class="pdot err"></span>' : ''}<span class="who"><bdi>${esc(who)}</bdi></span></button>`; }).join('')}</div>` : ''; };
  const wsBlock = w => {
    const ps = wsProjects(w.ID), n = ps.reduce((sum, p) => sum + pendP(p.ID), 0);
    return `<button class="nav ws ${S.view === 'ws' && S.ws === w.ID ? 'on' : ''}" data-a="ws|${w.ID}" data-drop="${w.ID}" aria-expanded="${!!S.open[w.ID]}">
        <span class="sq"></span><span class="l">${esc(w.Name)}</span>${n ? `<span class="cnt">${fa(n)}</span>` : ''}
        <span style="font-size:9px;color:var(--mut)" aria-hidden="true">${S.open[w.ID] ? '▾' : T('◂', '▸')}</span>
      </button>${S.open[w.ID] ? `<div class="tree">${ps.map(projRow).join('')}</div>` : ''}`;
  };
  const np = pending().length + incoming().length, loose = D.Projects.filter(p => !I.ws[p.WorkspaceID]), until = snoozed('all');
  const hold = until ? t('snoozeOn', when(until)) : t('snooze');
  return `<aside class="side">
    <button class="nav ${S.view === 'pending' ? 'on' : ''}" data-a="go|pending"><span class="bell ${np ? '' : 'off'}"></span><span class="l">${t('pending')}</span>${np ? `<span class="cnt">${fa(np)}</span>` : ''}</button>
    <button class="nav ${S.view === 'all' ? 'on' : ''}" data-a="go|all"><span class="pdot ${anyErr() ? 'err' : ''}"></span><span class="l">${t('all')}</span><span class="n">${fa(Object.keys(I.thread).length)}</span></button>
    <div class="gl">${t('spaces')}</div>
    ${D.Workspaces.map(wsBlock).join('')}
    <button class="nav" data-a="open|newws" style="margin-top:6px"><span class="l" style="color:var(--tint)">${t('newSpace')}</span></button>
    <div class="gl" data-drop="">${t('noSpace')}</div>
    ${loose.length ? `<div class="tree">${loose.map(projRow).join('')}</div>` : D.Projects.length ? `<p class="hint" style="padding:0 9px">${t('dragHint')}</p>` : ''}
    <button class="nav" data-a="open|newproj" style="margin-top:6px"><span class="l" style="color:var(--tint)">${t('newProject')}</span></button>
    <div class="foot">
      <button class="ico ${S.view === 'prefs' ? 'on' : ''}" data-a="go|prefs" title="${t('prefs')}" aria-label="${t('prefs')}">${GEAR}</button>
      <button class="ico ${until ? 'on' : ''}" data-a="open|snooze" title="${hold}" aria-label="${hold}">${MOON}</button>
      <button class="ver" data-a="prefs|gen" title="${T('نسخهٔ کندو', 'Version of Kandoo')}">${T('نسخهٔ ', 'Version ')}<bdi>${esc(D.Version)}</bdi></button>
    </div>
  </aside>`;
}

/* ---------- messages ---------- */
export function avatar(m, big){
  const c = I.chan[m.ChannelID], p = !I.role[m.FromRole] && c && I.peer[c.PeerID];
  if(I.role[m.FromRole]) return `<span class="av me ${big ? 'big' : ''}">${HEX}</span>`;
  return face(p, big);
}
export const face = (p, big) => `<span class="av ${big ? 'big' : ''}">${p?.Avatar?.startsWith('data:image/') ? `<img src="${esc(p.Avatar)}" alt="">` : esc([...(p?.Name || '?')][0])}</span>`;
const flag = '<span class="flag">', urgentFlag = () => flag + t('urgent') + '</span>';

function threadRow(th){
  const m = th.root, x = th.err || th.ask || th.last, fresh = S.known && !S.known.has(th.last.ID);
  const rem = th.all.reduce((n, y) => n + y.Reminders.length, 0), files = th.all.reduce((n, y) => n + y.Files.length, 0);
  return `<button class="row ${S.sel === th.id ? 'on' : ''} ${fresh ? 'new' : ''}" data-a="sel|${th.id}">
    <span class="rtop">${avatar(m)}<span class="rwho"><bdi>${esc(whoWrote(m))}</bdi>${m.Manual ? ' · ' + manualBy(m) : ''}</span>
      ${th.urgent ? urgentFlag() : ''}<span class="rwhen">${when(th.last.CreatedAt)}</span></span>
    <span class="rttl">${txt(m.Title)}</span>
    <span class="rroute">${kind(m.Kind)} · ${route(m)}</span>
    <span class="rstat ${statusClass(x)}">${x.Error ? '<i class="bell red"></i>' : needsMe(x) ? '<i class="bell"></i>' : x.Status === 'done' ? '<i class="tick">✓</i>' : ''}
      ${statusText(x)}${th.all.length > 1 ? SEP() + count(th.all.length, 'پیام', 'messages') : ''}${rem ? SEP() + count(rem, 'یادآوری', 'reminders') : ''}${files ? SEP() + count(files, 'پیوست', 'files') : ''}</span>
  </button>`;
}

export function decide(m, compact){
  const wait = I.wait[m.ID];
  if(wait) return `<p class="wait">${T('تصمیمت فرستاده می‌شود وقتی ', 'Your decision goes out once ')}<bdi>${esc(deviceName(wait.DeviceID))}</bdi>${T(' روشن شود', ' is on')}</p>`;
  const yes = compact ? t('approveShort') : m.Status === 'held' ? T('بگذار برود', 'Let it go') : t('approve');
  return btn(yes + ' <kbd>↵</kbd>', 'ok|' + m.ID, 'pri') + btn(t('reject') + ' <kbd>⌫</kbd>', 'no|' + m.ID, 'quiet');
}
const reason = m => I.wait[m.ID] ? '' : `<input id="why-${m.ID}" class="field" style="margin-top:12px" placeholder="${t('reasonPh')}" aria-label="${t('reasonPh')}">`;

function fileList(m){
  if(!m.Files.length) return '';
  const gone = f => m.Wiped ? t('cleared') : I.role[m.ToRole]?.DeviceID || I.role[m.FromRole]?.DeviceID ? T('روی دستگاه دیگر', 'on another device') : T('در راه', 'on its way');
  return `<div class="sect">${t('attachments')}</div>` + m.Files.map(f => `<div class="att"><span style="color:var(--mut)">${CLIP}</span><span class="n"><bdi>${esc(f.Name)}</bdi></span>
    <span class="s">${bytes(f.Size)}</span>${f.Here && !m.Wiped ? btn(T('نشان دادن در Finder', 'Show in Finder'), 'file|' + f.ID, 'quiet', 'style="padding:4px 10px"') : `<span class="s">${gone(f)}</span>`}</div>`).join('');
}

// signedOut warns about the agents of a role on this device that nobody is signed in to.
const signedOut = (r, agents) => r?.DeviceID || !r ? '' : agents.map(a => [a, a === r.DefaultAgent ? r.Home : '']).filter(([a, h]) => D.SignedOut[(a + ' ' + h).trim()]).map(([a, h]) => `<p class="errbox" style="margin:14px 0">${T(`به ${agentName(a, h)} وارد نشده‌ای. تا وارد نشوی به پیام‌ها جواب نمی‌دهد.`, `You are not signed in to ${agentName(a, h)}. It cannot answer messages until you are.`)}<br>
  ${btn(T('ورود در ترمینال', 'Sign in, in Terminal'), 'signin|' + a + '|' + esc(h), '', 'style="margin-top:8px"')}</p>`).join('');
const openAgent = r => r.DeviceID ? '' : btn(T('باز کردن ایجنت', 'Open the agent'), 'openrole|' + r.ID);

export function trail(m){
  const c = I.chan[m.ChannelID], to = I.role[m.ToRole], out = [];
  if(to && ['approved', 'delivered'].includes(m.Status)) out.push(signedOut(to, [to.DefaultAgent]));
  if(m.Error) out.push(`<p class="errbox">${t('errRetry')}<br><bdi>${esc(m.Error)}</bdi></p>`);
  else if(m.Status === 'sent' && c && !c.Online) out.push(`<p class="hint">${esc(chState(c))}</p>`);
  if(m.Status === 'approved' && to && !sessions(m.ToRole).length) out.push(`<p class="hint">${to.OpenSession
    ? T('سشنی باز نیست. کندو یک پنجرهٔ ترمینال برایش باز می‌کند.', 'No session is open. Kandoo opens a Terminal window for it.')
    : T('سشنی در این پوشه باز نیست. پیام در صندوق می‌ماند تا ایجنت را باز کنی.', 'No session is open in this folder. The message stays in the mailbox until you open the agent.')}</p>${to.OpenSession ? '' : `<div class="row2" style="margin:10px 0">${openAgent(to)}</div>`}`);
  if(m.Status === 'rejected' && m.Reason) out.push(`<p class="hint">${T('دلیل رد: ', 'Reason: ')}${txt(m.Reason)}</p>`);
  if(m.DecidedOn && m.DecidedOn !== D.DeviceName) out.push(`<p class="hint">${m.Status === 'rejected' ? T('رد شد از ', 'Rejected on ') : t('approvedOn', '')}<bdi>${esc(m.DecidedOn)}</bdi></p>`);
  if(m.Reminders.length) out.push(`<div class="sect">${t('reminders')}</div><p class="quiet">${m.Reminders.map(exact).join(' · ')}</p>`);
  return out.join('');
}
const cleared = m => m.Wiped ? `<p class="hint">${T('متن و پیوست‌های این پیام پاک شده است.', 'The body and files of this message were cleared.')}</p>` : '';

function acts(m){
  const c = I.chan[m.ChannelID], open = c?.Open, out = [];
  if(needsMe(m)) out.push(decide(m));
  else {
    if(m.Status === 'rejected' && isIn(m)) out.push(btn(t('backPending'), 'reopen|' + m.ID, 'quiet'));
    if(isIn(m) && open && m.Kind !== 'cancel') out.push(btn(t('reply'), 'reply|' + m.ID));
    if(isOut(m) && open && ['waiting', 'approved', 'delivered'].includes(m.Status) && ['question', 'task'].includes(m.Kind))
      out.push(btn(T('یادآوری کن', 'Send a reminder'), 'remind|' + m.ID, 'quiet'));
  }
  return out.length ? `<div class="row2" style="margin-top:16px">${out.join('')}</div>${needsMe(m) ? reason(m) : ''}` : '';
}

export function storeLine(ms){
  const kept = ms.flatMap(inStore), spaces = [...new Set(kept.map(k => I.store[k.StoreID]?.Name).filter(Boolean))];
  const owner = I.chan[ms[0].ChannelID]?.DeviceID, all = ms.every(m => m.Wiped);
  const where = all ? t('cleared') : spaces.length ? t('whereR2', spaces.join(SEP())) : owner ? T('روی ', 'On ') + deviceName(owner) : t('whereLocal');
  return `<div class="storeline"><span class="where">${spaces.length ? CLOUD : LAPTOP} ${txt(where)}</span>
    ${ms.some(canWipe) ? btn(TRASH + ' ' + t('delHere'), 'open|wipe|' + ms[0].ThreadID, 'del', 'style="padding:5px 12px"') : ''}</div>`;
}

export function threadBody(th, title = 'h1'){
  const m = th.root, focus = th.err || th.ask || th.last;
  const steps = ['stepSent', 'stepGot', 'stepWait', 'stepHand', 'stepDone'];
  const at = {held:0, sent:0, waiting:2, approved:3, rejected:2, delivered:3, done:4}[focus.Status];
  return `<div class="head">
      <div class="row2" style="gap:11px">${avatar(m, true)}
        <div><div style="font-size:var(--t3);font-weight:600"><bdi>${esc(whoWrote(m))}</bdi>${m.Manual ? ' · ' + manualBy(m) : ''}</div>
          <div class="hint">${kind(m.Kind)} · ${route(m)} · <time datetime="${m.CreatedAt}" title="${exact(m.CreatedAt)}">${when(m.CreatedAt)}</time></div></div>
        ${th.urgent ? `<span style="margin-inline-start:auto">${urgentFlag()}</span>` : ''}${I.chan[m.ChannelID]?.Test ? `<span class="tagm">${t('testLabel')}</span>` : ''}</div>
      <${title} style="margin-top:14px">${txt(m.Title)}</${title}></div>
    ${cleared(m)}<p class="p" dir="auto">${esc(m.Body)}</p>${fileList(m)}${trail(m)}${acts(m)}
    ${th.all.slice(1).map(r => `<div class="reply ${isOut(r) ? 'me' : ''}">
      <div class="hint"><bdi>${esc(whoWrote(r))}</bdi>${r.Manual ? ' · ' + manualBy(r) : ''} · ${kind(r.Kind)} · <span title="${exact(r.CreatedAt)}">${when(r.CreatedAt)}</span> · <span class="${needsMe(r) ? 'cnt' : ''}">${statusText(r)}</span></div>
      ${r.Title && r.Title !== m.Title ? `<div style="font-weight:600;margin-top:5px">${txt(r.Title)}</div>` : ''}
      ${cleared(r)}<p class="quiet body" dir="auto" style="margin-top:5px">${esc(r.Body)}</p>${fileList(r)}${trail(r)}${acts(r)}</div>`).join('')}
    <div class="steps">${steps.map((o, i) => `<span class="${i === at ? 'now' : ''}">${focus.Status === 'rejected' && i === 2 ? t('stRej') : t(o)}</span>`).join('')}</div>
    ${storeLine(th.all)}`;
}
const detail = th => `<section class="detail anim" aria-label="${T('جزئیات پیام', 'Message')}">${th ? threadBody(th) : `<div class="head"><h1>${t('noneHere')}</h1></div>`}</section>`;

function eventRow(e){
  const r = I.role[e.RoleID];
  return `<button class="row ${S.sel === e.ID ? 'on' : ''}" data-a="sel|${e.ID}"><span class="rtop"><span class="pdot ${e.Code === 'repo.failed' ? 'err' : ''}"></span>
    <span class="rwho">${t({agents:'notifAgents', devices:'notifDevices', repo:'notifRepo', channels:'notifChannels'}[e.Topic] || e.Topic)}${r ? ' · ' + esc(r.Name) : ''}</span><span class="rwhen">${when(e.At)}</span></span>
    <span class="rttl" style="font-weight:500">${txt(e.Text)}</span></button>`;
}
function eventDetail(e){
  if(!e) return detail(null);
  const r = I.role[e.RoleID];
  return `<section class="detail anim"><div class="head"><h1>${txt(e.Text)}</h1><p class="sub">${exact(e.At)}${r ? ' · ' + esc(names(projOf(r.ID)?.Name, r.Name)) : ''}</p></div>
    <div class="row2">${e.URL ? btn(T('باز کردن در مرورگر', 'Open in the browser'), 'url|' + e.ID, 'pri') : ''}${r && !r.Removed ? btn(T('صفحهٔ نقش', 'Open the role'), 'role|' + r.ID, 'quiet') : ''}</div></section>`;
}

function filters(){
  const chip = (k, cur, val, label) => `<button class="chip ${cur === val ? 'on' : ''}" aria-pressed="${cur === val}" data-a="f|${k}|${val}">${label}</button>`;
  return `<div class="filters">
    ${S.qOpen || S.q ? `<input id="q" class="srch" placeholder="${t('search')}" aria-label="${t('search')}" value="${esc(S.q)}" data-live="q">` : ''}
    <div class="row2" style="justify-content:space-between">${seg([['all', t('dirAll')], ['in', t('dirIn')], ['out', t('dirOut')], ['sys', t('dirSys')]], S.fDir, 'f|fDir')}
      ${btn(t('newMsg'), 'compose', 'quiet', 'style="padding:5px 10px"')}</div>
    ${S.fDir === 'sys' ? `<p class="hint">${t('sysNote')}</p>` : ''}
    ${S.fOpen ? `<div class="fdrop">
      <div class="gl" style="padding:0 0 4px">${t('stAll')}</div>
      <div class="chips">${chip('fSt', S.fSt, 'all', t('dirAll'))}${chip('fSt', S.fSt, 'pending', t('stPendingS'))}${chip('fSt', S.fSt, 'delivered', t('stSentS'))}${chip('fSt', S.fSt, 'done', t('stDoneS'))}${chip('fSt', S.fSt, 'rejected', t('stRej'))}${chip('fSt', S.fSt, 'err', t('stErr'))}</div>
      <div class="gl" style="padding:10px 0 4px">${t('msgType')}</div>
      <div class="chips">${chip('fKind', S.fKind, '', t('anyType'))}${Object.keys(KINDS).map(k => chip('fKind', S.fKind, k, kind(k))).join('')}</div>
      <div class="gl" style="padding:10px 0 4px">${t('role')}</div>
      <div class="chips">${chip('fRole', S.fRole, '', t('anyRole'))}${D.roles.map(r => chip('fRole', S.fRole, r.ID, esc(r.Name))).join('')}</div></div>` : ''}
  </div>`;
}
function match(m){
  if(S.fDir === 'in' && !isIn(m) || S.fDir === 'out' && !isOut(m)) return false;
  if(S.fSt === 'pending' ? !needsMe(m) && m.Status !== 'waiting' : S.fSt === 'err' ? !m.Error : S.fSt !== 'all' && m.Status !== S.fSt) return false;
  if(S.fKind && m.Kind !== S.fKind || S.fRole && m.FromRole !== S.fRole && m.ToRole !== S.fRole) return false;
  const q = S.q.trim().toLowerCase(), f = endOf(m, m.FromRole), o = endOf(m, m.ToRole);
  return !q || [m.Title, m.Body, f.who, f.role, f.project, o.who, o.role, o.project].join(' ').toLowerCase().includes(q);
}
const filtered = () => (S.fKind ? 1 : 0) + (S.fRole ? 1 : 0) + (S.fSt !== 'all' ? 1 : 0);

function listOf(ms, none){
  const list = threads(ms); S.list = list.map(th => th.id);
  const sel = list.find(th => th.id === S.sel) || list[0];
  if(sel) S.sel = sel.id;
  return [list.length ? list.map(threadRow).join('') : none, detail(sel)];
}
const noRoles = p => empty(txt(t('noRoles')), p.DeviceID ? '' : btn(t('addRole'), 'open|addroles|' + p.ID, 'pri'));
const start = () => D.roles.length ? empty(t('emptyInbox'), btn(t('newChannel'), 'wiz', 'pri'))
  : D.Projects.length ? empty(T('هنوز نقشی نداری. پروژه را باز کن و نقش خودت را در آن بساز.', 'You have no role yet. Open the project and add yours.'), btn(t('openProject'), 'project|' + D.Projects[0].ID, 'pri'))
  : empty(T('هنوز پروژه‌ای نداری. اول یک پروژه بساز، بعد نقش‌هایت را در آن اضافه کن.', 'You have no project yet. Create one, then add your roles to it.'), btn(t('newProject'), 'open|newproj', 'pri'));

export function vAll(){
  const sys = S.fDir === 'sys', nf = filtered();
  let rows, side;
  if(sys){
    const q = S.q.trim().toLowerCase(), es = D.Events.filter(e => (!S.fRole || e.RoleID === S.fRole) && (!q || (e.Text + ' ' + roleName(e.RoleID)).toLowerCase().includes(q)));
    S.list = es.map(e => e.ID);
    const sel = es.find(e => e.ID === S.sel) || es[0];
    if(sel) S.sel = sel.ID;
    rows = es.length ? es.map(eventRow).join('') : empty(t('emptySearch')); side = eventDetail(sel);
  } else [rows, side] = listOf(D.Messages.filter(match), D.Messages.length ? empty(t('emptySearch'), btn(T('پاک کردن فیلترها', 'Clear the filters'), 'fclear')) : start());
  return `<section class="list anim"><div class="head"><div class="row2" style="justify-content:space-between"><h1>${t('all')}</h1>
        <span class="row2" style="gap:2px"><button class="chip ${S.qOpen || S.q ? 'on' : ''}" data-a="qopen" aria-label="${t('search')}">${MAG}</button>
          <button class="chip ${nf || S.fOpen ? 'on' : ''}" data-a="fopen" aria-expanded="${S.fOpen}">${t('filterBtn')}${nf ? ' ' + fa(nf) : ''} ▾</button></span></div>
      <p class="sub">${t('allSub', fa(D.Messages.length), fa(D.Projects.length))}</p></div>
    ${filters()}<div class="rows" style="margin-top:8px">${rows}</div></section>${side}`;
}

export function vPending(){
  const ms = pending(); S.list = ms.map(m => m.ID);
  if(!ms.some(m => m.ID === S.sel)) S.sel = ms[0]?.ID || '';
  const card = m => `<div class="lrow prow ${S.sel === m.ID ? 'on' : ''} ${S.known && !S.known.has(m.ID) ? 'new' : ''}">
      <button class="pbody" data-a="open|msg|${m.ID}"><span class="rtop">${avatar(m)}<span class="rwho"><bdi>${esc(whoWrote(m))}</bdi>${m.Manual ? ' · ' + manualBy(m) : ''}</span>
          ${m.Urgent ? urgentFlag() : ''}<span class="rwhen">${when(m.CreatedAt)}</span></span>
        <span class="rttl">${txt(m.Title)}</span>
        <span class="rroute">${m.Status === 'held' ? T('می‌خواهد بفرستد · ', 'Wants to send · ') : ''}${kind(m.Kind)} · ${route(m)}${m.Reminders.length ? SEP() + count(m.Reminders.length, 'یادآوری', 'reminders') : ''}${m.Files.length ? SEP() + count(m.Files.length, 'پیوست', 'files') : ''}</span></button>
      <div class="row2" style="flex-direction:column;align-items:stretch;width:150px;flex:0 0 150px">${decide(m, true)}</div></div>`;
  return `<section class="pane anim"><div class="head"><h1>${t('pending')}</h1><p class="sub">${t('pendingSub')}</p></div>
    ${asks()}${ms.length ? `<div class="row2" style="margin-bottom:6px">${btn(t('approveAll'), 'open|okall')}</div>${ms.map(card).join('')}`
      : asks() ? '' : empty(t('emptyPending'), btn(t('all'), 'go|all'))}</section>`;
}
// What waits for a yes without being a message.
function asks(){
  const out = incoming().map(a => [T('می‌خواهد کانال بزند', 'Asks for a channel'), remoteName(I.remote[a.RemoteID]) + ' ↔ ' + iso(roleName(a.RoleID)), 'open|askin|' + a.ID]);
  D.roles.forEach(r => {
    if(r.CardNew) out.push([r.Card ? T('ایجنت کارت نقش را عوض کرده', 'The agent changed the role card') : T('ایجنت کارت نقش را نوشته', 'The agent wrote the role card'), r.Name, 'role|' + r.ID]);
    if(r.Skill) out.push([T('نسخهٔ تازهٔ اسکیل کندو آماده است', 'A newer Kandoo skill is ready'), r.Name, 'role|' + r.ID]);
  });
  D.chans.forEach(c => {
    if(c.CapAskedMB && !c.CapAskedHere) out.push([T('سقف فایل ' + fa(c.CapAskedMB) + ' مگابایت می‌خواهد', 'Asks for a file cap of ' + c.CapAskedMB + ' MB'), chTitle(c), 'chanprefs|' + c.ID]);
    if(c.AccessNew) out.push([T('فضای ذخیره‌سازی‌اش را عوض کرده', 'Moved to another storage space'), chTitle(c), 'chanprefs|' + c.ID]);
  });
  return out.length ? `<div class="rows" style="margin-bottom:14px">${out.map(([l, n, a]) => `<button class="lrow" data-a="${a}"><span class="bell"></span><span class="l"><b>${l}</b><span class="path" style="direction:inherit">${txt(n)}</span></span><span class="v">${T('دیدن', 'Look')}</span></button>`).join('')}</div>` : '';
}

/* ---------- workspace ---------- */
const line = (d, c, extra = '') => {
  const k = chKind(c), col = chBad(c) ? 'var(--bad)' : k === 'xp' ? 'var(--tint)' : 'var(--line2)', dash = c.PeerID && !c.Online ? 'stroke-dasharray="6 5"' : '';
  // A channel that leaves the project is a double line, so that one look tells.
  return `<path d="${d}" fill="none" stroke="${col}" stroke-width="${k === 'xp' ? 6 : 2}" ${dash} ${extra}/>` + (k === 'xp' ? `<path d="${d}" fill="none" stroke="var(--panel)" stroke-width="2.4"/>` : '');
};
const legend = nodes => `${nodes > 1 ? `<p class="hint" style="margin-top:10px">${T('برای ساختن کانال، یکی را با ماوس بکش و روی دیگری رها کن.', 'To make a channel, drag one onto the other with the mouse.')}</p>` : ''}<div class="legend"><span style="color:var(--accent-ink)"><i class="ln x"></i>${T('به پروژهٔ دیگرِ خودت', 'To another project of yours')}</span>
    <span><i class="ln"></i>${T('وصل', 'Connected')}</span><span><i class="ln d"></i>${T('آفلاین', 'Offline')}</span><span style="color:var(--bad)"><i class="ln"></i>${t('stErr')}</span></div>`;

function wsMap(w){
  const ps = wsProjects(w.ID);
  if(!ps.length) return empty(t('emptyWs'), btn(t('addProject'), 'open|newproj', 'pri'));
  const y = {}; let H = 24;
  const ext = p => chansOf(p.ID).filter(c => c.PeerID);
  ps.forEach(p => { y[p.ID] = H; H += Math.max(104, ext(p).length * 34 + 24); });
  let lines = '', nodes = '', menus = '', tags = '';
  const seen = new Set();
  ps.forEach(p => {
    ext(p).forEach((c, i) => {
      const a = y[p.ID] + 14 + i * 34, b = y[p.ID] + 26;
      lines += line(`M226 ${a} C 285 ${a}, 270 ${b}, 324 ${b}`, c);
      nodes += `<button class="node ${chBad(c) ? 'bad' : ''}" style="top:${a - 14}px;left:30px;padding:5px 10px" data-a="node|${c.ID}" title="${esc(chState(c))}"><span class="t">${esc(endName(c))}</span></button>`;
      if(S.nodeMenu === c.ID) menus += `<div class="nmenu" style="top:${a + 18}px;left:30px"><div class="mh">${esc(endName(c))}</div>
        <button class="mi" data-a="compose|${c.ID}"><span class="l">${t('newMsg')}</span></button><button class="mi" data-a="chanprefs|${c.ID}"><span class="l">${t('chanPrefs')}</span></button></div>`;
    });
    chansOf(p.ID).filter(c => chKind(c) === 'xp').forEach(c => {
      const o = projOf(otherEnd(c, sideOf(c, p.ID).RoleID).id)?.ID, k = [p.ID, o].sort().join();
      if(y[o] === undefined || seen.has(k)) return;
      seen.add(k);
      const a = y[p.ID] + 26, b = y[o] + 26;
      lines += line(`M520 ${a} C 586 ${a}, 586 ${b}, 520 ${b}`, c);
      const all = chansOf(p.ID).filter(x => projRoles(o).some(r => x.Sides.some(s => s.RoleID === r.ID)));
      tags += `<button class="tag on" style="top:${(a + b) / 2 - 10}px;left:548px" data-a="${all.length > 1 ? 'gochan' : 'chanprefs'}|${c.ID}">${T('بین‌پروژه‌ای', 'cross project')}${all.length > 1 ? ' · ' + fa(all.length) : ''}</button>`;
    });
    const n = pendP(p.ID);
    nodes += `<button class="node mine ${errP(p.ID) ? 'bad' : n ? 'wait' : 'live'}" style="top:${y[p.ID]}px;left:324px" data-join="${p.ID}" data-a="node|${p.ID}" aria-haspopup="menu"><span class="t">${esc(p.Name)}</span>
      <span class="s">${roles(projRoles(p.ID).length)}${remotesOf(p.ID).length ? SEP() + count(remotesOf(p.ID).length, 'نقش همکار', 'of theirs') : ''}${SEP()}${chans(chansOf(p.ID).length)}${n ? SEP() + count(n, 'منتظر', 'waiting') : ''}</span></button>`;
    if(S.nodeMenu === p.ID) menus += `<div class="nmenu" style="top:${y[p.ID] + 56}px;left:324px"><div class="mh">${esc(p.Name)}</div>
      ${projRoles(p.ID).map(r => { const c = chansOfRole(r.ID).find(x => !x.PeerID); return `<button class="mi" data-a="${c ? 'compose|' + c.ID : 'wiz|' + r.ID}"><span class="l">${esc(r.Name)}</span><span class="v">${c ? t('newMsg') : t('makeChannel')}</span></button>`; }).join('')}
      <button class="mi" data-a="project|${p.ID}" style="border-top:1px solid var(--line);margin-top:4px;padding-top:9px"><span class="l" style="color:var(--sub)">${t('openProject')}</span></button></div>`;
  });
  H = Math.max(H, 260);
  return `<div class="map"><div class="mapin" style="height:${H}px"><svg width="720" height="${H}" style="position:absolute;inset:0" role="img" aria-label="${esc(w.Name)}">${lines}</svg>${nodes}${tags}${menus}</div></div>${legend(ps.length)}`;
}

const onlyDelivers = () => `<p class="note">${txt(t('notKandoo'))}</p>`;
const mb = T => T('مگابایت', 'MB');

export function vWs(){
  const w = I.ws[S.ws];
  if(!w) return vAll();
  const ps = wsProjects(w.ID), sub = (w.Note ? iso(esc(w.Note)) + SEP() : '') + count(ps.length, 'پروژه', ps.length === 1 ? 'project' : 'projects') + (w.DeviceID ? SEP() + esc(elsewhere(w)) : '');
  const tabs = `<div class="tabs">${[['map', 'wsMap'], ['in', 'wsIn'], ['prefs', 'wsPrefs']].map(([k, l]) => `<button class="${S.wsTab === k ? 'on' : ''}" data-a="set|wsTab|${k}">${t(l)}</button>`).join('')}</div>`;
  const head = spaceHead(w, 'ws', sub) + tabs;
  if(S.wsTab === 'in'){
    const [rows, side] = listOf(msgsOfWs(w.ID), ps.length ? start() : empty(t('emptyWs'), btn(t('addProject'), 'open|newproj', 'pri')));
    return `<section class="list anim">${head}<div class="rows" style="margin-top:8px">${rows}</div></section>${side}`;
  }
  const kept = D.chans.filter(c => c.Legacy && c.Sides.some(s => projOf(s.RoleID)?.WorkspaceID === w.ID));
  const inner = S.wsTab === 'map' ? wsMap(w) : `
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
    <div class="rows">${ps.map(p => lrow(`<b>${esc(p.Name)}</b>`, roles(projRoles(p.ID).length) + SEP() + chans(chansOf(p.ID).length), btn(t('open'), 'project|' + p.ID, 'quiet') + btn(t('takeOut'), 'move|' + p.ID + '|', 'quiet'))).join('') || `<p class="quiet">${t('emptyWs')}</p>`}
      ${addRow(t('addProject'), 'open|newproj', t('addProjectNote'))}</div>
    <div class="sect">${t('exceptions')}</div><p class="hint">${t('exceptionsNote')}</p>
    <div class="rows" style="margin-top:6px">${kept.map(c => lrow(`<b>${esc(chTitle(c))}</b>`, t('legacy'), btn(t('closeChan'), 'open|close|' + c.ID, 'quiet'))).join('') || `<p class="quiet" style="padding:10px 0">${t('noExceptions')}</p>`}</div>
    <div class="sect">${t('remove')}</div>
    <div class="rows">${lrow(T('حذف این فضای کاری', 'Remove this workspace'), T('پروژه‌ها و کانال‌هایش می‌مانند و به «بدون فضای کاری» می‌روند.', 'Its projects and channels stay, without a workspace.'), btn(t('remove'), 'open|rmws', 'del'))}</div>`;
  return `<section class="pane anim">${head}${inner}</section>`;
}

/* ---------- project ---------- */
function projMap(p){
  const mine = projRoles(p.ID), cs = chansOf(p.ID), y = {}, ly = {};
  mine.forEach((r, i) => y[r.ID] = 26 + i * 98);
  const left = cs.filter(c => chKind(c) !== 'int'), far = remotesOf(p.ID).filter(r => !cs.some(c => c.Remote.RoleID === r.RoleID));
  left.forEach((c, i) => ly[c.ID] = 20 + i * 98);
  const H = Math.max(mine.length * 98 + 30, (left.length + far.length) * 98 + 30, 170);
  let lines = '', tags = '';
  cs.forEach(c => {
    const k = chKind(c), me = sideOf(c, p.ID), to = y[me.RoleID] + 22, from = k === 'int' ? y[otherEnd(c, me.RoleID).id] + 22 : ly[c.ID] + 26;
    if(Number.isNaN(from) || Number.isNaN(to)) return;
    lines += line(k === 'int' ? `M646 ${from} C 700 ${from}, 700 ${to}, 646 ${to}` : `M196 ${from} C 300 ${from}, 340 ${to}, 450 ${to}`, c, S.chan === c.ID ? 'style="filter:brightness(.8)"' : '');
    tags += `<button class="tag ${k === 'xp' ? 'on' : ''}" style="top:${(from + to) / 2 - 10}px;left:${k === 'int' ? 640 : 285}px" data-a="chan|${c.ID}">${me.AskIn ? t('withOk') : t('direct')}</button>`;
  });
  const leftNodes = left.map(c => { const o = otherEnd(c, sideOf(c, p.ID).RoleID), xp = chKind(c) === 'xp';
    return `<button class="node ${chBad(c) ? 'bad' : ''} ${xp ? 'other' : ''}" style="top:${ly[c.ID]}px;left:0" data-a="chan|${c.ID}" title="${esc(chState(c))}">
      ${xp ? `<span class="badge">${T('پروژهٔ دیگر', 'Other project')}: ${iso(esc(o.project))}</span>` : ''}<span class="t">${esc(xp ? o.role : names(o.who, o.role))}</span>
      <span class="s">${xp ? (c.Legacy ? t('legacy') : t('sameSpace')) : esc(o.project) + SEP() + t('outside')}</span></button>`; }).join('')
    + far.map((r, i) => `<button class="node far" style="top:${20 + (left.length + i) * 98}px;left:0" data-join="${r.RoleID}" data-a="remote|${r.RoleID}"><span class="t">${esc(remoteName(r))}</span><span class="s">${remoteState(r)}</span></button>`).join('');
  const right = mine.map(r => { const live = sessions(r.ID).length;
    return `<button class="node mine ${r.InstallError ? 'bad' : live ? 'live' : ''}" style="top:${y[r.ID]}px;left:450px" data-join="${r.ID}" data-a="role|${r.ID}"><span class="t">${esc(r.Name)}</span>
      <span class="s">${r.InstallError ? T('نصب نشد', 'Not installed') : live ? T('ایجنت باز', 'Agent open') : T('سشنی باز نیست', 'No session')}</span></button>`; }).join('');
  return `<div class="map"><div class="mapin" style="height:${H}px"><svg width="720" height="${H}" style="position:absolute;inset:0" role="img" aria-label="${esc(p.Name)}">${lines}</svg>${leftNodes}${right}${tags}</div></div>${legend(mine.length + far.length)}`;
}
// remoteState says in a word where the user stands with a role of a colleague.
export function remoteState(r){
  const at = asking(r.RoleID).map(x => link(x.ID, r.RoleID));
  return at.some(l => l.ask && !l.ask.Here) ? `<span style="color:var(--accent-ink)">${T('از تو کانال خواسته', 'Asks you for a channel')}</span>` : at.some(l => l.chan) ? t('chanOpen') : at.some(l => l.ask) ? t('askWait') : t('askChan');
}
const remoteHit = r => finds(S.rq, r.Role, r.Card, I.peer[r.peer]?.Name);
const remoteRows = p => sharesOf(p.ID).map(s => {
  const all = remotesOf(p.ID).filter(r => r.share === s.ID), rs = all.filter(remoteHit), who = esc(I.peer[s.PeerID]?.Name || '?');
  return all.length && !rs.length ? '' : `<div class="sect">${T('نقش‌های ' + who, 'Roles of ' + who)}</div><div class="rows">${rs.map(r => `<button class="lrow" data-a="remote|${r.RoleID}"><span class="pdot ${s.Online ? 'live' : ''}"></span>
      <span class="l"><b>${esc(r.Role)}</b><span class="path" dir="auto" style="direction:inherit">${txt(r.Card.split('\n')[0]) || T('کارتی ندارد', 'No card')}</span></span><span class="v">${remoteState(r)}</span></button>`).join('')
    || `<p class="quiet" style="padding:10px 0">${T('هنوز نقشی در این پروژه ندارد. وقتی اضافه کند همین‌جا می‌آید.', 'No role in this project yet. It shows up here once they add one.')}</p>`}</div>`;
}).join('');
function chanRow(c, p){
  const me = sideOf(c, p.ID), k = chKind(c), store = I.store[c.StoreID];
  const sum = [k === 'int' ? t('insideProj') : k === 'xp' ? T('پروژهٔ دیگر: ', 'Other project: ') + otherEnd(c, me.RoleID).project : t('outside'),
    t('incoming') + ': ' + (me.AskIn ? t('withOk') : t('direct')), t('outgoing') + ': ' + (me.AskOut ? t('withOk') : t('auto')), store ? t('whereR2', store.Name) : t('whereLocal')].join(' · ');
  return `<button class="lrow ${S.chan === c.ID ? 'on' : ''}" data-a="chan|${c.ID}"><span class="pdot ${chBad(c) ? 'err' : c.Online ? 'live' : ''}"></span>
    <span class="l"><b>${esc(chTitle(c, p.ID))}</b><span class="path" style="direction:inherit">${txt(sum)}</span>
      <span class="path" style="direction:inherit;${chBad(c) ? 'color:var(--bad)' : ''}">${txt(chState(c))}</span></span>
    <span class="v">${[c.Legacy ? t('legacy') : '', c.Test ? t('testLabel') : '', snoozed('channel:' + c.ID) ? '☾' : ''].filter(Boolean).join(' · ')}</span></button>`;
}

export function vProject(){
  const p = I.proj[S.project];
  if(!p) return vAll();
  const w = I.ws[p.WorkspaceID], cs = chansOf(p.ID), rs = projRoles(p.ID);
  const tabs = `<div class="tabs">${[['msg', 'tabMsgs'], ['role', 'tabRoles'], ['chan', 'tabChans'], ['prefs', 'tabPrefs']].map(([k, l]) => `<button class="${S.pTab === k ? 'on' : ''}" data-a="set|pTab|${k}">${t(l)}</button>`).join('')}</div>`;
  const head = spaceHead(p, 'project', (w ? iso(esc(w.Name)) : t('noSpace')) + SEP() + roles(rs.length) + SEP() + chans(cs.length) + (p.DeviceID ? SEP() + esc(elsewhere(p)) : '')) + tabs;
  if(S.pTab === 'msg'){
    const [rows, side] = listOf(msgsOf(p.ID), !rs.length ? noRoles(p) : empty(t('emptyInbox'), cs.length ? btn(t('newMsg'), 'compose|' + cs[0].ID, 'pri') : btn(t('newChannel'), 'wiz', 'pri')));
    return `<section class="list anim">${head}<div class="rows" style="margin-top:8px">${rows}</div></section>${side}`;
  }
  let inner;
  const far = remotesOf(p.ID), hits = rs.filter(r => finds(S.rq, r.Name, r.Folder, ...r.Agents.map(a => AGENTS[a]), r.Home && homeName(r.DefaultAgent, r.Home), ...sessions(r.ID).map(s => s.Topic)));
  if(S.pTab === 'role') inner = `${finder(rs.length + far.length, S.rq, 'rq', t('searchRoles'))}<div class="rows" style="margin-top:12px">
      ${hits.map(r => `<button class="lrow" data-a="role|${r.ID}"><span class="pdot ${r.InstallError ? 'err' : sessions(r.ID).length ? 'live' : ''}"></span>
        <span class="l"><b>${esc(r.Name)}</b><span class="path">${esc(r.Folder)}</span>${r.InstallError ? `<span class="path" style="direction:inherit;color:var(--bad)">${t('errInstall')}</span>` : ''}</span>
        <span class="v">${agentsOf(r)}</span></button>`).join('')}
      ${rs.length + far.length && !hits.length && !far.some(x => remoteHit(x)) ? noHit() : ''}
      ${rs.length ? addRow(t('addRole'), 'open|addroles|' + p.ID, `<bdi>Claude Code</bdi>${SEP()}<bdi>Codex</bdi>`) : noRoles(p)}</div>${remoteRows(p)}`;
  else if(S.pTab === 'chan' && !rs.length) inner = noRoles(p);
  else if(S.pTab === 'chan'){
    const c = cs.find(x => x.ID === S.chan);
    inner = `<div class="row2" style="margin-top:14px;justify-content:space-between"><span class="hint">${T('کانال‌های این پروژه و اینکه هر کدام به کدام نقش وصل‌اند', 'Channels of this project and the role each one reaches')}</span>${btn(t('newChannel'), 'wiz', 'pri')}</div>
      ${cs.length || rs.length > 1 || remotesOf(p.ID).length ? projMap(p) : ''}${cs.length ? `<div class="rows" style="margin-top:18px">${cs.map(x => chanRow(x, p)).join('')}</div>` +
        (c ? `<div class="row2" style="margin-top:14px">${btn(t('newMsg'), 'compose|' + c.ID, 'pri')}${btn(t('chanPrefs'), 'chanprefs|' + c.ID)}${btn(t('closeChan'), 'open|close|' + c.ID, 'quiet')}</div>` : '')
        : empty(t('emptyChans'))}`;
  } else inner = `
    <div class="sect">${T('نام', 'Name')}</div><div class="rows">${lrow(T('نام پروژه', 'Project name'), '', inp('p-name', p.Name, {save:'proj|Name', label:T('نام پروژه', 'Project name')}))}</div>
    <div class="sect">${T('پیش‌فرض کانال‌های تازهٔ این پروژه', 'Defaults for new channels of this project')}</div>
    <div class="rows">${lrow(t('incoming'), w ? T('ارث از ', 'Inherits from ') + esc(w.Name) + ': ' + (w.AskIn ? t('withOk') : t('direct')) : '', seg([[null, T('ارث', 'Inherit')], [true, t('withOk')], [false, t('direct')]], p.AskIn, 'projset|AskIn'))}
      ${lrow(t('outgoing'), '', seg([[null, T('پیش‌فرض', 'Default')], [true, t('withOk')], [false, t('auto')]], p.AskOut, 'projset|AskOut'))}
      ${lrow(t('fileCap'), T('خالی یعنی مثل فضای کاری', 'Empty means as in the workspace'), inp('p-cap', p.FileCapMB == null ? '' : fa(p.FileCapMB), {save:'proj|FileCapMB', cls:'num', ph:w ? fa(w.FileCapMB) : '', label:t('fileCap')}) + `<span class="v">${mb(T)}</span>`)}</div>
    ${p.AskIn === false ? onlyDelivers() : ''}
    <div class="sect">${T('جابه‌جایی', 'Move')}</div>
    <div class="rows">${lrow(T('فضای کاری', 'Workspace'), '', `<select id="p-ws" class="field" aria-label="${T('فضای کاری', 'Workspace')}" data-change="moveTo"><option value="">${t('noSpace')}</option>${D.Workspaces.filter(x => x.DeviceID === p.DeviceID).map(x => `<option value="${x.ID}" ${x.ID === p.WorkspaceID ? 'selected' : ''}>${esc(x.Name)}</option>`).join('')}</select>`)}</div>
    <div class="sect">${t('remove')}</div>
    <div class="rows">${lrow(T('حذف این پروژه', 'Remove this project'), T('نقش‌ها و کانال‌هایش هم حذف می‌شوند و MCP و hook و اسکیل کندو از پوشه‌ها پاک می‌شود. خود پوشه‌ها دست نمی‌خورند.', 'Its roles and channels go too, and Kandoo MCP, hook and skill leave the folders. The folders themselves stay.'), btn(t('remove'), 'open|rmproj', 'del'))}</div>`;
  return `<section class="pane anim">${head}${inner}</section>`;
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

export function vRole(){
  const r = I.role[S.role];
  if(!r || r.Removed) return vAll();
  const far = !!r.DeviceID, ai = !far && r.Agents.includes('claude'), ses = sessions(r.ID), p = I.proj[r.ProjectID];
  const [rows, ] = listOf(msgsOfRole(r.ID), empty(t('emptyInbox'), btn(t('newChannel'), 'wiz|' + r.ID, 'pri')));
  const done = D.Events.filter(e => e.RoleID === r.ID && e.Code === 'session.done').slice(0, 5);
  const agents = `<span class="row2">${Object.keys(AGENTS).map(a => `<button class="chip ${r.Agents.includes(a) ? 'on' : ''}" aria-pressed="${r.Agents.includes(a)}" data-a="roleagent|${a}" ${far ? 'disabled' : ''}><bdi>${AGENTS[a]}</bdi></button>`).join('')}</span>`;
  const right = S.roleMsg && I.thread[S.sel] ? `<section class="detail anim"><div style="padding-top:16px">${btn(T('صفحهٔ نقش', 'Role page') + ' ' + T('←', '→'), 'roleback', 'quiet')}</div>${threadBody(threadOf(I.thread[S.sel][0]))}</section>` : `<section class="detail anim">
      <div class="head" style="padding-bottom:8px"><h1 style="font-size:20px">${t('roleCard')}</h1><p class="sub">${t('cardNote')}</p></div>
      ${r.InstallError ? `<p class="errbox">${t('errInstall')}<br><bdi>${esc(r.InstallError)}</bdi><br>${btn(t('tryAgain'), 'reinstall', 'quiet', 'style="margin-top:8px"')}</p>` : ''}
      ${signedOut(r, r.Agents)}
      ${r.Skill ? `<div class="note">${T('نسخهٔ تازهٔ اسکیل کندو آماده است. اول تغییرش را ببین، بعد نصب کن.', 'A newer Kandoo skill is ready. Look at what changed, then install it.')} ${btn(T('دیدن تغییر', 'See the change'), 'skill')}</div>` : ''}
      ${r.CardNew ? `<div class="box"><b>${r.Card ? T('ایجنت کارت را عوض کرده و منتظر توست', 'The agent changed the card and waits for you') : T('ایجنت کارت را نوشته و منتظر توست', 'The agent wrote the card and waits for you')}</b>${r.Card ? diff(r.Card, r.CardNew) : `<p class="p" dir="auto" style="font-size:var(--t3);margin-top:10px">${esc(r.CardNew)}</p>`}
          <div class="row2" style="margin-top:12px">${btn(t('approveShort'), 'cardok', 'pri')}${btn(t('reject'), 'cardno', 'quiet')}</div></div>` : ''}
      ${S.cardEdit ? `<textarea id="card" class="field" style="max-width:100%" dir="auto" aria-label="${t('roleCard')}">${esc(r.Card)}</textarea><div class="row2" style="margin-top:10px">${btn(t('save'), 'savecard', 'pri')}${btn(t('cancel'), 'set|cardEdit|', 'quiet')}</div>`
        : `${r.Card ? `<p class="p" dir="auto" style="font-size:var(--t3)">${esc(r.Card)}</p>` : r.Writing ? `<p class="wait" role="status">${T('Claude کارت را می‌نویسد', 'Claude is writing the card')}</p>`
            : r.CardNew ? '' : `<p class="p quiet">${ai ? T('هنوز کارتی ندارد. بگو Claude بنویسد، یا خودت بنویس.', 'No card yet. Let Claude write it, or write it yourself.') : T('هنوز کارتی ندارد. ایجنت بار اول خودش می‌نویسد، یا خودت بنویس.', 'No card yet. The agent writes one the first time, or write it yourself.')}</p>
              ${ai && r.CardError ? `<p class="errbox" role="status">${T('Claude نتوانست کارت را بنویسد', 'Claude could not write the card')}<br><bdi>${esc(r.CardError)}</bdi></p>` : ''}`}
           <div class="row2" style="margin-top:14px">${ai && !r.Card && !r.CardNew && !r.Writing ? btn(r.CardError ? t('tryAgain') : T('Claude بنویسد', 'Let Claude write it'), 'cardwrite', '', `title="${t('cardWriteNote')}"`) : ''}${btn(t('edit'), 'set|cardEdit|1')}</div>`}
      <div class="rows" style="margin-top:10px">${tog(T('ایجنت کارت را بدون پرسیدن عوض کند', 'The agent may change the card without asking'), r.CardDirect, 'roleset|CardDirect|' + !r.CardDirect)}</div>
      <div class="sect">${t('sessions')}</div>
      ${finder(ses.length, S.rq, 'rq', t('searchSessions'))}
      <div class="rows">${ses.length ? ses.filter(s => finds(S.rq, s.Topic, AGENTS[s.Agent], homeName(s.Agent, s.Home))).map(s => `<div class="lrow"><span class="pdot live"></span><span class="l"><b>${txt(s.Topic || AGENTS[s.Agent])}</b><span class="path" style="direction:inherit">${agentName(s.Agent, s.Home)} · ${s.Busy ? T('مشغول کار', 'working') : T('بیکار', 'idle')}</span></span><span class="v">${when(s.LastActive)}</span></div>`).join('') || noHit()
        : `<p class="quiet">${T('هیچ سشنی باز نیست. پیام‌ها در صندوق می‌مانند تا ایجنت را در این پوشه باز کنی.', 'No session is open. Messages stay in the mailbox until you open the agent in this folder.')}</p><div class="row2" style="margin:10px 0">${openAgent(r)}</div>`}
        ${tog(T('اگر سشنی باز نبود، خودش باز کند', 'Open a session when none is open'), r.OpenSession, 'roleset|OpenSession|' + !r.OpenSession, T('در یک پنجرهٔ ترمینال، وقتی پیامی تأیید شد', 'In a Terminal window, once a message was approved'))}
        ${r.Agents.length > 1 ? lrow(t('defAgent'), T('ایجنتی که آن پنجره با آن باز می‌شود', 'The agent that window starts'), seg(r.Agents.map(a => [a, `<bdi>${AGENTS[a]}</bdi>`]), r.DefaultAgent, 'roleset|DefaultAgent')) : ''}
        ${!far && (homesOf(r.DefaultAgent).length || r.Home) ? lrow(t('whichHome'), t('whichHomeNote'), homeSelect('r-home', r.DefaultAgent, r.Home, 'data-change="roleHome"')) : ''}</div>
      ${done.length ? `<div class="sect">${T('کارهایی که تازه تمام شده', 'Finished lately')}</div><div class="rows">${done.map(e => `<div class="lrow"><span class="l">${txt(e.Text)}</span><span class="v">${when(e.At)}</span></div>`).join('')}</div>` : ''}
      <div class="sect">${T('پوشه و ایجنت', 'Folder and agent')}</div>
      <div class="rows">${lrow(T('نام نقش', 'Role name'), '', inp('r-name', r.Name, {save:'role|Name', label:T('نام نقش', 'Role name')}))}
        ${lrow(t('folder'), '', `<span class="v"><bdi>${esc(r.Folder)}</bdi></span>`)}${lrow(t('agents'), '', agents)}</div>
      ${r.Agents.includes('codex') ? `<p class="hint" style="margin-top:8px">${txt(T('بار اول که Codex را در این پوشه باز می‌کنی، خودش می‌پرسد به پوشه و hookهای کندو اعتماد دارد یا نه. تا قبول نکنی پیام‌ها به Codex نمی‌رسند.', 'The first time you open Codex in this folder it asks whether to trust the folder and the hooks of Kandoo. Until you accept, messages do not reach Codex.'))}</p>` : ''}
      <div class="sect">${t('notifs')}</div>
      <div class="rows">${tog(t('doneFromMsg'), r.DoneMessage, 'roleset|DoneMessage|' + !r.DoneMessage)}${tog(t('doneDirect'), r.DoneDirect, 'roleset|DoneDirect|' + !r.DoneDirect)}</div>
      ${repoPart(r)}
      <p class="hint" style="margin-top:22px">${txt(t('notKandoo'))}</p>
      <div class="sect">${t('remove')}</div>
      <div class="rows">${lrow(T('حذف صندوق این نقش', 'Remove the mailbox of this role'), T('پوشه دست نمی‌خورد. فقط کندو از آن بیرون می‌رود.', 'The folder stays as it is, only Kandoo leaves it.'), btn(t('remove'), 'rmrole', 'del'))}</div>
    </section>`;
  return `<section class="list anim"><div class="head"><h1>${esc(r.Name)}</h1><p class="sub"><bdi>${esc(p?.Name)}</bdi> · ${agentsOf(r)}${far ? SEP() + esc(elsewhere(r)) : ''}</p></div>
      <div class="rows" style="margin-top:4px">${rows}</div></section>${right}`;
}

/* ---------- settings ---------- */
const on = k => D.Settings[k] !== '0';
const setTog = (label, key, note) => tog(label, on(key), `setting|${key}|${on(key) ? 0 : 1}`, note);

function prefsGen(){
  const u = D.Update, set = D.Settings;
  const upd = u.Error ? `<span class="path" style="direction:inherit;color:var(--bad)">${u.Code === 'download' ? t('updBroke') : T('نشد: ', 'Did not work: ') + `<bdi>${esc(u.Error)}</bdi>`}</span>`
    : u.Version ? `<span class="path" style="direction:inherit;color:var(--accent-ink)">${T('نسخهٔ ', 'Version ')}<bdi>${esc(u.Version)}</bdi>${u.Ready ? T(' آماده است. وقتی پنجره بسته باشد خودش جایگزین می‌شود، یا همین حالا اجرای دوباره را بزن', ' is ready. It takes over while the window is closed, or restart now') : T(' آمده است. با اینترنت کند، دانلودش چند دقیقه طول می‌کشد', ' is out. On a slow line the download takes some minutes')}</span>` : said('update');
  return `<div class="sect">${t('profile')}</div>
    <div class="rows"><div class="lrow">${face(D.Me, true)}${S.editName
      ? `<span class="l">${inp('pname', D.Me.Name, {w:'220px', label:t('nameLbl')})}</span>${btn(t('save'), 'savename', 'pri')}${btn(t('cancel'), 'set|editName|', 'quiet')}`
      : `<span class="l"><b>${esc(D.Me.Name || T('بی‌نام', 'No name'))}</b><span class="path" style="direction:inherit">${D.Me.Email ? `<bdi>${esc(D.Me.Email)}</bdi> · ` : ''}${T('عکس از حساب Tailscale', 'Picture from your Tailscale account')}</span></span>${btn(t('edit'), 'set|editName|1', 'quiet')}`}</div></div>
    <div class="sect">${t('appearance')}</div>
    <div class="rows">${lrow(t('theme'), '', seg([['', t('thSystem')], ['light', t('thLight')], ['dark', t('thDark')]], set.theme || '', 'setting|theme'))}
      ${lrow(t('language'), '', seg([['', t('thSystem')], ['fa', 'فارسی'], ['en', 'English']], set.language || '', 'setting|language'))}</div>
    <div class="sect">${T('شروع و به‌روزرسانی', 'Start and updates')}</div>
    <div class="rows">${setTog(T('باز شدن کندو با روشن شدن مک', 'Open Kandoo when the Mac starts'), 'open_at_login', T('بی‌صدا در منوبار', 'Quietly, in the menu bar'))}
      ${setTog(t('autoUpd'), 'auto_update')}
      ${lrow(t('checkUpd'), T('نسخهٔ ', 'Version ') + `<bdi>${esc(D.Version)}</bdi>`, u.Version && !u.Ready ? btn(T('نصب کن', 'Install'), 'updinstall', 'pri') : u.Ready ? btn(T('اجرای دوباره', 'Restart'), 'updrestart', 'pri') : btn(t('checkNow'), 'updcheck', 'quiet'), upd)}</div>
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

function storePart(){
  const here = D.Messages.filter(m => !m.Wiped && !I.chan[m.ChannelID]?.DeviceID), size = here.reduce((n, m) => n + sizeOf(m), 0), files = here.reduce((n, m) => n + m.Files.length, 0);
  return `<p class="hint" style="margin-top:14px">${t('storeNote')}</p>
    <div class="rows" style="margin-top:6px">${lrow(t('whereLocal'), count(here.length, 'پیام', 'messages') + SEP() + count(files, 'پیوست', 'files'), `<span class="v">${bytes(size)}</span>`)}
      ${lrow(T('در فضای ذخیره‌سازی', 'In a storage space'), count(D.Kept.length, 'مورد', 'items'), `<span class="v">${bytes(D.Kept.reduce((n, k) => n + k.Size, 0))}</span>`)}
      ${lrow(t('manageSpace'), t('purgeNote'), btn(t('manageSpace'), 'open|space'))}
      ${tog(t('autoDel'), D.Settings.auto_delete === '1', 'setting|auto_delete|' + (D.Settings.auto_delete === '1' ? 0 : 1), t('autoDelNote'))}</div>${said('purge')}
    ${D.Stores.map(s => { const cs = D.chans.filter(c => c.StoreID === s.ID); return `<div class="sect">${esc(s.Name)}</div>
      ${s.Error ? `<p class="errbox">${T('این فضا خطا می‌دهد: ', 'This space has a problem: ')}<bdi>${esc(s.Error)}</bdi></p>` : ''}
      <div class="rows">${lrow(`<bdi>${STORES[s.Kind]}</bdi>`, `<bdi>${esc(s.Endpoint)}${s.Bucket ? ' · ' + esc(s.Bucket) : ''}</bdi>`, btn(t('edit'), 'editstore|' + s.ID, 'quiet'))}
        ${lrow(t('usedBy'), cs.length ? '' : t('noChan'), btn(t('addChanToStore'), 'open|storechan|' + s.ID, 'quiet'))}
        ${cs.map(c => lrow(`<b>${esc(chTitle(c))}</b>`, '', btn(T('برداشتن', 'Take off'), 'chanstore|' + c.ID + '|', 'quiet'))).join('')}
        ${lrow(t('rmStore'), t('rmStoreNote'), btn(t('remove'), 'open|rmstore|' + s.ID, 'del'))}</div>`; }).join('')}
    <div class="rows" style="margin-top:12px">${addRow(t('addStore'), 'editstore', `<bdi>${t('addStoreNote')}</bdi>`)}</div>`;
}

function logPart(){
  const x = S.logs, when = l => new Date(l.At).toLocaleString(LANG === 'en' ? 'en-GB' : 'fa-IR', {month:'numeric', day:'numeric', hour:'2-digit', minute:'2-digit', second:'2-digit'});
  return `<p class="hint" style="margin-top:14px">${T('کارهایی که کندو کرده و خطاهایش. ۷ روز و حداکثر ۱۰ مگابایت می‌ماند. متن پیام‌ها، توکن‌ها و کلیدها در آن نیست.', 'What Kandoo did, and its errors. Kept for 7 days and up to 10 MB. No message texts, tokens or keys are in it.')}</p>
    <div class="row2" style="margin-top:12px">${seg([['', t('dirAll')], ['1', T('فقط خطاها', 'Only errors')]], S.logBad || '', 'logs')}
      <span class="row2" style="margin-inline-start:auto">${btn(T('تازه کردن', 'Refresh'), 'logs|' + (S.logBad || ''), 'quiet')}${btn(T('کپی', 'Copy'), 'logcopy', '', x?.length ? '' : 'disabled')}${btn(T('ذخیرهٔ فایل', 'Save as a file'), 'logsave', '', x?.length ? '' : 'disabled')}</span></div>${said('logs')}
    ${!x ? '' : x.length ? `<div class="log" dir="ltr" tabindex="0" role="log" aria-label="${t('tabLogs')}">${x.map(l => `<div class="${l.Level === 'ERROR' ? 'bad' : l.Level === 'WARN' ? 'warn' : ''}"><time>${when(l)}</time> <b>${esc(l.Level)}</b> <bdi>${esc(l.Text)}</bdi></div>`).join('')}</div>`
      : `<p class="quiet" style="padding:14px 0">${S.logBad ? T('هیچ خطایی ثبت نشده.', 'No errors are recorded.') : T('هنوز چیزی ثبت نشده.', 'Nothing is recorded yet.')}</p>`}`;
}

export function vPrefs(){
  const tb = (k, x) => `<button class="${S.prefTab === k ? 'on' : ''}" data-a="set|prefTab|${k}">${t(x)}</button>`;
  let inner;
  if(S.prefTab === 'gen') inner = prefsGen();
  else if(S.prefTab === 'dev') inner = prefsDev();
  else if(S.prefTab === 'conn') inner = `<div class="tabs" style="margin-top:12px">${[['ts', 'connTs'], ['git', 'gitAccounts'], ['store', 'storeSpaces']].map(([k, x]) => `<button class="${S.connTab === k ? 'on' : ''}" data-a="set|connTab|${k}">${t(x)}</button>`).join('')}</div>`
    + (S.connTab === 'ts' ? netPart() : S.connTab === 'git' ? gitPart() : storePart());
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
  return `<section class="pane anim"><div class="head"><h1>${t('prefs')}</h1><p class="sub">${T('چیزهایی که به همهٔ فضاهای کاری مربوط‌اند', 'Everything that applies across workspaces')}</p></div>
    <div class="tabs">${tb('gen', 'tabGen')}${tb('dev', 'tabDevices')}${tb('conn', 'tabConn')}${tb('notif', 'tabNotifs')}<button class="${S.prefTab === 'logs' ? 'on' : ''}" data-a="logs|">${t('tabLogs')}</button>${tb('adv', 'tabAdv')}</div>${inner}</section>`;
}

/* ---------- menu bar popover ---------- */
export function popover(){
  const ms = pending(), until = snoozed('all'), late = threads(D.Messages).filter(th => !th.ask).slice(0, 3);
  return `<div class="mb"><div class="h" style="color:var(--accent)">${HEX}<b style="flex:1;font-size:var(--t3);color:var(--ink)">${t('brand')}</b><span class="hint">${fa(ms.length)} ${T('منتظر تأیید', 'waiting')}</span></div>
    ${D.Test ? testBar() : ''}
    <div class="c"><div class="chips" style="padding:8px 0 4px"><button class="chip ${S.mbAll ? '' : 'on'}" data-a="set|mbAll|">${t('pending')}</button><button class="chip ${S.mbAll ? 'on' : ''}" data-a="set|mbAll|1">${t('all')}</button>
        <button class="chip" data-a="${until ? 'unsnooze|all' : 'snooze1'}" style="margin-inline-start:auto">${until ? t('snoozeOff') : t('snooze') + ' · ' + t('snoozeHour')}</button></div>
      ${until ? `<p class="hint" style="color:var(--accent-ink);padding-bottom:6px">${t('snoozeOn', when(until))}</p>` : ''}
      ${D.Problem || anyErr() ? `<p class="errbox" style="margin:6px 0">${D.Problem ? T('ایجنت‌ها به کندو وصل نمی‌شوند', 'Agents cannot reach Kandoo') : T('جایی مشکلی هست. پنجرهٔ کندو نشانش می‌دهد.', 'Something has a problem. The Kandoo window shows where.')}</p>` : ''}
      ${S.mbAll ? threads(D.Messages).slice(0, 20).map(th => `<div class="lrow" style="padding:9px 0"><span class="l" style="font-size:var(--t2)">${txt(th.root.Title)}<span class="path" style="direction:inherit">${route(th.root)}</span></span><span class="v" style="font-size:var(--t1)">${statusText(th.ask || th.last)}</span></div>`).join('') || empty(t('emptyInbox'))
      : (ms.map(m => `<div class="lrow ${S.sel === m.ID ? 'on' : ''}" style="display:block;padding:12px 0">
        <div class="rtop">${avatar(m)}<span class="rwho"><bdi>${esc(whoWrote(m))}</bdi></span>${m.Urgent ? urgentFlag() : ''}<span class="rwhen">${when(m.CreatedAt)}</span></div>
        <div class="rttl">${txt(m.Title)}</div><div class="rroute">${m.Status === 'held' ? T('می‌خواهد بفرستد · ', 'Wants to send · ') : ''}${route(m)}</div><div class="row2" style="margin-top:9px">${decide(m, true)}</div></div>`).join('') || `<p class="quiet" style="padding:14px 0">${t('emptyPending')}</p>`)
        + (late.length ? `<div class="sect" style="padding:14px 0 2px">${T('تازه رسیده', 'Just arrived')}</div>${late.map(th => `<div class="lrow" style="padding:8px 0"><span class="l" style="font-size:var(--t2)">${txt(th.root.Title)}</span><span class="v" style="font-size:var(--t1)">${statusText(th.last)}</span></div>`).join('')}` : '')}
    </div>
    <div class="f">${btn(T('باز کردن پنجرهٔ کندو', 'Open the Kandoo window'), 'window', 'quiet', 'style="flex:1"')}${btn(GEAR, 'window|prefs', 'quiet', `aria-label="${t('prefs')}"`)}${btn(T('بستن کندو', 'Quit'), 'quit', 'quiet')}</div></div>`;
}
export const testBar = () => `<div class="testbar">${FLASK}<span>${t('testBar')}</span>${btn(t('testExit'), 'test|', 'quiet x', 'style="padding:3px 10px;color:inherit"')}</div>`;
