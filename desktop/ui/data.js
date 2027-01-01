// What the interface knows: the last state from Go, the choices of the user in
// this window, and how to name and write things.
import {L} from './texts.js';

export let D = null, LANG = 'fa';
export const I = {}; // the state by id
export const POP = location.hash === '#popover';
// PART is what this window shows when it is one of its own, opened by desktop/shell.go: the page it came from and what stood there.
const [, view, at, w, tab] = /^#win\/(project|role)\/([\w-]+)\/(\w+:[\w-]+)(?:\/(\w+))?$/.exec(location.hash) || [];
export const PART = view && {view, at, w, tab};
// WHOLE is such a window with a whole page in it.
export const WHOLE = !!w?.startsWith('page:');
// Beside the main window there are the popover and those of their own. They ring for nobody and have no menu.
export const SIDE = POP || !!PART;

// NOFILTER lets every message through.
export const NOFILTER = () => ({fDir:'all', fSt:'all', fKind:'', fBy:'', fProj:[], fWho:[], fRoles:[], q:''});
export const S = {
  view:'all', ws:'', project:'', role:'', chan:'', sel:'', wsTab:'map', pTab:'role', desks:{}, look:'', prefTab:'gen', connTab:'ts', open:{},
  ...NOFILTER(), rq:'', fOpen:false, qOpen:false, past:0,
  access:[], asking:'', modal:null, m:{}, nodeMenu:null, cardEdit:false, editName:false, msg:{}, list:[], focus:null, peer:'', pq:'',
  no:'', cmdq:'', cmdOnly:'', cmdMax:0, asideq:'', asideOnly:'', asideMax:0, sideq:'', sideMore:{}, waking:{}, wakeq:'', wakeMax:0, replan:'', job:'', jobProj:[], jobRole:[], jobWho:[], jobMore:{}, pickOn:false, pickQ:'', lit:'', jobWord:'', jobPast:false, arch:null, old:null,
};

export const KINDS = {question:['سؤال','Question'], answer:['جواب','Answer'], task:['درخواست کار','Task'], result:['گزارش نتیجه','Result'],
  status:['وضعیت کار','Progress'], notice:['اطلاعیه','Notice'], cancel:['لغو','Cancelled']};
export const AGENTS = {claude:'Claude Code', codex:'Codex'};
export const STORES = {r2:'Cloudflare R2', s3:'Amazon S3', b2:'Backblaze B2', minio:'MinIO', garage:'Garage'};
export const GITS = {github:'GitHub', gitlab:'GitLab', hamgit:'Hamgit'};

// isAside is a project the user wants to hear nothing of. They are in no list, on no map and not on the board of all.
export const isAside = id => I.aside.has(id);

const by = (list, key = 'ID') => Object.fromEntries(list.map(x => [x[key], x]));

export function take(state){
  D = state; LANG = D.Lang === 'en' ? 'en' : 'fa';
  for(const k of ['Workspaces','Projects','Roles','Channels','Messages','Sessions','Events','Devices','Peers','Stores','Kept','Commands','Shares','Homes','Links','Chats','Jobs','Invites','OldPeers','Speech','Late','Screens']) D[k] ||= [];
  D.Snoozes ||= {}; D.Archived ||= {}; D.SignedOut ||= {};
  // Who writes without a role is the end of a channel all the same, under their own name.
  D.Channels.forEach(c => { c.Sides ||= []; c.Sides.forEach(s => s.AutoKinds ||= []); if(c.Remote?.Person) c.Remote.Role = T('بدون نقش', 'no role'); });
  D.Roles.forEach(r => { if(r.Person) r.Name = D.Me.Name || T('خودت', 'You'); });
  D.Messages.forEach(m => { m.Files ||= []; m.Reminders ||= []; });
  D.Roles.forEach(r => r.Agents ||= []);
  D.Invites.forEach(v => v.Part.projects ||= []);
  I.role = by(D.Roles);
  // A cleared thread is gone for the user; only the core still knows its ids.
  const kept = new Set(D.Messages.filter(m => !m.Wiped || needsMe(m)).map(m => m.ThreadID));
  D.Gone = D.Messages.filter(m => !kept.has(m.ThreadID));
  D.Messages = D.Messages.filter(m => kept.has(m.ThreadID));
  D.Messages.forEach(m => { m.Title ||= T('پیام پاک‌شده', 'Cleared message'); m.Files = m.Files.filter(f => f.Name); });
  I.ws = by(D.Workspaces); I.proj = by(D.Projects); I.chan = by(D.Channels); I.msg = by(D.Messages);
  I.peer = by(D.Peers); I.dev = by(D.Devices); I.store = by(D.Stores); I.kept = by(D.Kept); I.wait = by(D.Commands, 'About');
  I.thread = {};
  D.Messages.forEach(m => (I.thread[m.ThreadID] ||= []).push(m));
  Object.values(I.thread).forEach(ms => ms.sort((a, b) => a.CreatedAt < b.CreatedAt ? -1 : 1));
  D.Jobs.forEach(j => { if(j.Loose) j.Title ||= t('noName'); }); // the question of a session that is on no task has the name of the session
  I.job = by(D.Jobs); if(S.old) I.job[S.old.ID] ||= S.old; // the task of the archive that is open
  I.share = by(D.Shares); I.room = by(D.Chats, 'PeerID');
  // What colleagues have in the shared projects, and who asked for a channel.
  I.remote = {}; D.asks = [];
  D.Shares.forEach(s => {
    (s.Theirs.projects || []).forEach(p => (p.roles || []).forEach(r => I.remote[r.RoleID] = {...r, project:p.id, cap:p.cap, peer:s.PeerID, share:s.ID, shares:[...I.remote[r.RoleID]?.shares || [], s]}));
    D.asks.push(...(s.Asks || []).filter(a => a.Status === 'asked').map(a => ({...a, share:s.ID})));
  });
  // Who asks with a role that is not shared brings it along.
  D.asks.forEach(a => { if(!a.Here && a.Guest?.RoleID) I.remote[a.RemoteID] ||= {...a.Guest, peer:I.share[a.share].PeerID, shares:[]}; });
  D.asks = D.asks.filter(a => I.remote[a.RemoteID]);
  D.roles = D.Roles.filter(r => !r.Removed);
  let away; try { away = JSON.parse(D.Settings?.aside || '[]'); } catch {}
  I.aside = new Set(Array.isArray(away) ? away : []);
  D.projects = D.Projects.filter(p => !isAside(p.ID));
  D.chans = D.Channels.filter(c => c.Open && !c.Remote?.Person && !c.Sides.some(s => s.Person)); // the user made those
}

/* ---------- words ---------- */
export const T = (f, e) => LANG === 'en' ? e : f;
export const t = (k, a, b) => {
  let s = L[k] ? T(...L[k]) : k;
  if(a !== undefined) s = s.replace('%1', () => a);
  if(b !== undefined) s = s.replace('%2', () => b);
  return s;
};
export const fa = n => LANG === 'en' ? String(n) : Number(n).toLocaleString('fa-IR', {useGrouping:false});
// iso keeps the direction of a name from changing the order of the text around it.
export const iso = s => '\u2068' + s + '\u2069';
// names says a name once when a role is called like its project.
export const names = (...parts) => parts.filter(Boolean).filter((x, i, all) => x !== all[i - 1]).map(iso).join(' · ');
export const SEP = () => T('، ', ', ');
export const ARROW = () => T('←', '→');
export const esc = s => String(s ?? '').replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
// Latin words inside a Persian sentence keep their own direction.
export const txt = s => String(s ?? '').split(/([A-Za-z0-9./][\w./@:+-]*(?: [A-Za-z0-9./][\w./@:+-]*)*)/)
  .map((part, i) => i % 2 && /[A-Za-z]/.test(part) ? '<bdi>' + esc(part) + '</bdi>' : esc(part)).join('');
export const count = (n, one, en) => fa(n) + ' ' + T(one, en);
export const kind = k => T(...(KINDS[k] || [k, k]));
export const zero = d => !d || d.startsWith('0001-');
const day = d => new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime();
const fmt = (d, o) => new Intl.DateTimeFormat(LANG === 'en' ? 'en-GB' : 'fa-IR', o).format(d);
export function when(iso){
  if(zero(iso)) return '';
  const d = new Date(iso), days = Math.round((day(new Date()) - day(d)) / 864e5), clock = fmt(d, {hour:'2-digit', minute:'2-digit'});
  if(days === 0) return clock;
  if(days === 1) return T('دیروز ', 'Yesterday ') + clock;
  if(days === -1) return T('فردا ', 'Tomorrow ') + clock;
  return fmt(d, {day:'numeric', month:'long', ...(d.getFullYear() === new Date().getFullYear() ? {} : {year:'numeric'})});
}
// months puts times, the last first, under the months of the calendar that is shown.
export function months(times){
  const f = new Intl.DateTimeFormat(LANG === 'en' ? 'en-GB' : 'fa-IR', {year:'numeric', month:'long'}), now = new Date(), year = d => fmt(d, {year:'numeric'}), out = [];
  for(const at of times){
    const id = f.format(at);
    if(out.at(-1)?.id !== id) out.push({id, n:0, name:id === f.format(now) ? T('این ماه', 'This month') : year(at) === year(now) ? fmt(at, {month:'long'}) : fmt(at, {month:'long'}) + ' ' + year(at)});
    out.at(-1).n++;
  }
  return out;
}
export const dayIn = iso => fmt(new Date(iso), {day:'numeric', month:'long'}); // under the name of its month
// clock shows the length of a recording.
export const clock = s => fa(Math.floor(s / 60)) + ':' + (n => n < 10 ? fa(0) + fa(n) : fa(n))(Math.floor(s % 60));
export const exact = iso => zero(iso) ? '' : fmt(new Date(iso), {dateStyle:'medium', timeStyle:'medium'});
export const bytes = n => n < 1024 * 1024 ? fa(Math.ceil(n / 1024)) + T(' کیلوبایت', ' KB') : fa((n / 1048576).toFixed(1)) + T(' مگابایت', ' MB');

/* ---------- who and what ---------- */
export const roleName = id => I.role[id]?.Name || '';
export const projOf = roleID => I.proj[I.role[roleID]?.ProjectID];
export const projRoles = id => D.roles.filter(r => r.ProjectID === id);
export const wsProjects = id => D.projects.filter(p => p.WorkspaceID === id);
export const chansOfRole = id => D.chans.filter(c => c.Sides.some(s => s.RoleID === id));
export const chansOf = id => D.chans.filter(c => c.Sides.some(s => I.role[s.RoleID]?.ProjectID === id));
// theirRoles are the roles of others that this project has a channel with, each as the list of its channels.
export const theirRoles = id => Object.values(chansOf(id).filter(c => c.PeerID).reduce((all, c) => {
  (all[c.PeerID + ' ' + (c.Remote.RoleID || c.Remote.Role)] ||= []).push(c);
  return all;
}, {}));
// ends are the projects a channel joins, also when a colleague has the role at the other end.
const ends = c => [...c.Sides.map(s => I.role[s.RoleID]?.ProjectID), I.remote[c.Remote.RoleID]?.project];
// between are the channels of two projects, linkedTo the projects whose roles one of them shows.
export const between = (a, b) => D.chans.filter(c => ends(c).includes(a) && ends(c).includes(b));
export const linkedTo = id => [...new Set([...D.Links.filter(l => l.A === id || l.B === id).map(l => l.A === id ? l.B : l.A),
  ...D.chans.map(ends).filter(e => e.includes(id)).flat()])].filter(x => x !== id && I.proj[x]);
const chanWith = (a, b) => chansOfRole(a).find(c => c.Sides.some(s => s.RoleID === b));
export const taken = (a, b) => !!chanWith(a, b);
// A workspace is shared with all its projects, or a project alone.
export const sharesOf = id => D.Shares.filter(s => s.ProjectID === id || s.WorkspaceID && s.WorkspaceID === (I.ws[id]?.ID || I.proj[id]?.WorkspaceID));
// lent is a project that a colleague shared with the user.
export const lent = id => sharesOf(id).some(s => !s.Own);
// invitedTo are the own invites to a project or workspace that nobody has answered.
export const invitedTo = id => D.Invites.filter(v => v.Here && (v.ProjectID === id || v.WorkspaceID && v.WorkspaceID === (I.ws[id]?.ID || I.proj[id]?.WorkspaceID)));
// few names the first two, whatever their number.
// inSpace is what lies in a space and can go to another one.
export const inSpace = id => ({chans:D.chans.filter(c => c.StoreID === id), photos:[...D.Workspaces, ...D.Projects, ...D.roles].filter(x => x.Photo?.split('/')[0] === id), kept:D.Kept.filter(k => k.StoreID === id)});
export const few = who => who.length > 3 ? who.slice(0, 2).map(n => iso(esc(n))).join(SEP()) + T(` و ${fa(who.length - 2)} نفر دیگر`, ` and ${who.length - 2} others`)
  : who.map(n => iso(esc(n))).join(who.length === 2 ? T(' و ', ' and ') : SEP());
export const sharedWith = id => [...new Set(sharesOf(id).map(s => I.peer[s.PeerID]?.Name || '?'))];
export const remotesOf = id => Object.values(I.remote).filter(r => r.project === id && sharesOf(id).some(s => s.PeerID === r.peer));
// apart are the roles of colleagues in projects where the user has none.
// ownRoles are those of this Mac. The user can write to each, with or without a channel.
export const ownRoles = id => D.roles.filter(r => !r.DeviceID && (!id || r.ProjectID === id));
export const apart = id => Object.values(I.remote).filter(r => r.shares.length && I.proj[r.project] && (!id || r.project === id) && !projRoles(r.project).length);
export const remoteName = r => names(I.peer[r.peer]?.Name || '?', r.Role);
export const incoming = () => D.asks.filter(a => !a.Here);
// link says how an own role and one of a colleague stand: a channel, an open request or nothing.
export const link = (roleID, remoteID) => ({chan:chansOfRole(roleID).find(c => c.Remote.RoleID === remoteID), ask:D.asks.find(a => a.RoleID === roleID && a.RemoteID === remoteID)});
// asking are the own roles that may ask a remote one for a channel: all of them, whatever their project.
// near are those that its owner sees anyway.
export const asking = remoteID => I.remote[remoteID]?.shares.length ? D.roles.filter(r => !r.DeviceID) : [];
export const near = (r, remoteID) => sharesOf(r.ProjectID).some(s => I.remote[remoteID]?.shares.includes(s));
// reach are the roles that an own one has or may get a channel with, each in its place: a project here, or that of a colleague who shares nothing.
export function reach(roleID){
  const r = I.role[roleID], ws = projOf(roleID)?.WorkspaceID;
  if(!r) return [];
  const own = D.roles.filter(x => x.ID !== r.ID && x.DeviceID === r.DeviceID).map(x => {
    const to = projOf(x.ID)?.WorkspaceID, near = x.ProjectID === r.ProjectID || !!to && to === ws;
    return {id:x.ID, name:x.Name, place:x.ProjectID, project:projOf(x.ID)?.Name, role:x, chan:chanWith(r.ID, x.ID), invited:!near, ok:near || I.ws[to]?.InviteOther};
  }).filter(x => x.ok || x.chan);
  const theirs = Object.values(I.remote).filter(x => I.proj[x.project] && asking(x.RoleID).includes(r))
    .map(x => ({id:x.RoleID, name:x.Role, place:x.project, project:I.proj[x.project].Name, peer:x.peer, look:x, ...link(r.ID, x.RoleID)}));
  const there = chansOfRole(r.ID).filter(c => c.PeerID && !theirs.some(x => x.chan === c))
    .map(c => ({id:c.ID, name:c.Remote.Role, place:encodeURIComponent(c.PeerID + ' ' + c.Remote.Project), project:c.Remote.Project, peer:c.PeerID, look:c.Remote, chan:c}));
  return [...own, ...theirs, ...there];
}
// joins are the pairs that may still be joined when one node of a map is
// dropped on the other: two projects, or roles that get a channel.
export function joins(from, to){
  if(I.proj[from] && I.proj[to]) return from !== to && I.proj[from].DeviceID === I.proj[to].DeviceID && !linkedTo(from).includes(to) ? [[from, to]] : [];
  if(I.remote[from]) [from, to] = [to, from];
  if(I.remote[to]){ const l = link(from, to); return asking(to).some(r => r.ID === from && near(r, to)) && !l.chan && !l.ask ? [[from, to]] : []; }
  const roles = id => I.role[id] ? [I.role[id]] : projRoles(id);
  return from === to ? [] : roles(from).flatMap(a => roles(to).filter(b => a.DeviceID === b.DeviceID && !taken(a.ID, b.ID)).map(b => [a.ID, b.ID]));
}
// Several Claudes on one Mac: each has a config folder, '' is the usual one.
export const homesOf = a => D.Homes.filter(h => h.Agent === a);
export const homeName = (a, dir) => dir ? homesOf(a).find(h => h.Dir === dir)?.Name || dir.split('/').pop() : T('اصلی', 'main');
export const agentName = (a, dir) => `<bdi>${AGENTS[a]}</bdi>` + (dir || homesOf(a).length ? ` · <bdi>${esc(homeName(a, dir))}</bdi>` : '');
export const sessName = s => s.Name || s.Topic || t('noName');
export const agentsOf = r => r.Agents.map(a => a === r.DefaultAgent && r.Home ? agentName(a, r.Home) : `<bdi>${AGENTS[a]}</bdi>`).join(SEP());
export const finds = (q, ...texts) => texts.join(' ').toLowerCase().includes((q || '').trim().toLowerCase());
// oldSkills are the roles whose Kandoo skill is not the newest. Together they are one thing that waits.
export const oldSkills = () => D.roles.filter(r => r.Skill);
export const sessions = roleID => D.Sessions.filter(s => s.RoleID === roleID);
export const deviceName = id => id ? I.dev[id]?.Name || T('دستگاه دیگر', 'another device') : D.DeviceName;
// ext: with another person, int: inside one project, xp: between two own projects
export const chKind = c => c.PeerID ? 'ext' : new Set(c.Sides.map(s => I.role[s.RoleID]?.ProjectID)).size > 1 ? 'xp' : 'int';
export const peerName = c => I.peer[c.PeerID]?.Name || '?';
export const sideOf = (c, projectID) => c.Sides.find(s => I.role[s.RoleID]?.ProjectID === projectID) || c.Sides[0];
// sender is the own role a message by hand goes out from: the chosen one, or the one of the open page.
export const sender = (m, c) => c.Sides.find(s => s.RoleID === m.from) || S.view === 'role' && c.Sides.find(s => s.RoleID === S.role) || sideOf(c, ['project', 'role'].includes(S.view) && S.project);
export function otherEnd(c, roleID){
  if(c.PeerID) return {who:peerName(c), role:c.Remote.Role, project:c.Remote.Project};
  const o = c.Sides.find(s => s.RoleID !== roleID) || c.Sides[0];
  return {who:'', role:roleName(o?.RoleID), project:projOf(o?.RoleID)?.Name || '', id:o?.RoleID};
}
export const endName = (c, roleID) => { const o = otherEnd(c, roleID); return names(o.who, o.project, o.role); };
export const chTitle = (c, projectID) => { const me = sideOf(c, projectID); return me ? endName(c, me.RoleID) + ' ↔ ' + iso(roleName(me.RoleID)) : ''; };
export const chError = c => c.Error === 'store.peer' ? T('فضای ذخیره‌سازی طرف مقابل جواب نمی‌دهد. پیام‌ها می‌مانند تا مستقیم برسند', 'Their storage space does not answer. Messages wait until they can go directly')
  : c.Error;
export const chProblem = c => c.Problem === 'update.here' ? T('نسخهٔ کندوی تو قدیمی است. تا به‌روزش نکنی پیام‌ها در صف می‌مانند', 'Your Kandoo is too old. Messages wait until you update it')
  : c.Problem === 'update.there' ? T('نسخهٔ کندوی طرف مقابل قدیمی است. تا به‌روزش نکند پیام‌ها در صف می‌مانند', 'Their Kandoo is too old. Messages wait until they update it') : '';
export const chBad = c => !!(c.Error || c.Problem);
export const chState = c => c.Problem ? chProblem(c) : c.Error ? chError(c) : !c.PeerID ? T('روی همین کندو', 'Inside this Kandoo') : c.Online ? T('وصل است', 'Connected')
  : c.AccessKind ? T('خاموش است، پیام‌ها در فضای ذخیره‌سازی او منتظر می‌مانند', 'Offline, messages wait in their storage space')
  : zero(c.LastSeen) ? T('طرف مقابل خاموش است', 'They are offline') : T('طرف مقابل خاموش است، آخرین بار ', 'They are offline, last seen ') + when(c.LastSeen);

export const isIn = m => !!I.role[m.ToRole], isOut = m => !!I.role[m.FromRole];
export const needsMe = m => m.Status === 'waiting' && isIn(m) || m.Status === 'held' && isOut(m);
export function endOf(m, roleID){
  const c = I.chan[m.ChannelID], r = I.role[roleID];
  if(r) return {who:'', role:r.Name, project:I.proj[r.ProjectID]?.Name || ''};
  return c ? {who:peerName(c), role:c.Remote.Role, project:c.Remote.Project} : {who:'?', role:'', project:''};
}
export const whoWrote = m => { const e = endOf(m, m.FromRole); return e.who || e.role; };
export const route = m => { const f = endOf(m, m.FromRole), o = endOf(m, m.ToRole);
  return esc(names(f.project || f.who, f.role)) + ' ' + ARROW() + ' ' + esc(names(o.who, o.project, o.role)); };
// person says whether one end of a message is somebody without a role.
export const person = (m, end) => !!(I.role[end] || I.chan[m.ChannelID]?.Remote)?.Person;
// byHand says that a person wrote it and no agent, unless the name says so already.
export const byHand = m => !m.Manual || person(m, m.FromRole) ? '' : ' · ' + (I.role[m.FromRole] ? t('manual', iso(esc(D.Me.Name))) : T('دستی', 'by hand'));
export const statusText = m => {
  if(m.Error) return t('errRetry');
  switch(m.Status){
    case 'held': return isOut(m) ? T('منتظر اجازهٔ تو برای رفتن', 'Waits for your yes to leave') : T('منتظر', 'Waiting');
    case 'sent': return T('در راه', 'On its way');
    case 'waiting': return isIn(m) ? t('stPending') : T('منتظر تأیید او', 'Waiting on them');
    case 'approved': return T('تأیید شد، منتظر ایجنت', 'Approved, waits for an agent');
    case 'delivered': return I.role[m.ToRole]?.Person ? T('منتظر جواب تو', 'Waits for your answer') : t('stSent');
    case 'done': return t('stDone');
    case 'rejected': return t('stRej');
  }
  return m.Status;
};
export const statusClass = m => m.Error ? 'err' : needsMe(m) ? 'pending' : m.Status === 'done' ? 'done' : '';

export const threadOf = m => {
  const all = I.thread[m.ThreadID] || [m];
  return {id:m.ThreadID, all, root:all[0], last:all.at(-1), ask:all.find(needsMe), err:all.find(x => x.Error && x.Status !== 'rejected'),
    urgent:all.some(x => x.Urgent && x.Status !== 'done' && x.Status !== 'rejected')};
};
export function threads(ms){
  const seen = new Set(), out = [];
  ms.forEach(m => { if(!seen.has(m.ThreadID)){ seen.add(m.ThreadID); out.push(threadOf(m)); } });
  return out.sort((a, b) => b.urgent - a.urgent || (a.last.CreatedAt < b.last.CreatedAt ? 1 : -1));
}
// decided are the messages the user has said yes or no to, the latest first.
export const decided = () => D.Messages.filter(m => m.DecidedOn && !m.Wiped && !needsMe(m) && (isIn(m) || m.Status === 'rejected' && m.DecidedOn === D.DeviceName))
  .sort((a, b) => a.UpdatedAt < b.UpdatedAt ? 1 : -1);
export const pending = () => D.Messages.filter(needsMe).sort((a, b) => b.Urgent - a.Urgent || (a.CreatedAt < b.CreatedAt ? 1 : -1));
export const msgsOfRole = (id, all = D.Messages) => all.filter(m => m.FromRole === id || m.ToRole === id);
export const msgsOf = (id, all = D.Messages) => all.filter(m => projOf(m.ToRole)?.ID === id || projOf(m.FromRole)?.ID === id);
export const msgsOfWs = id => D.Messages.filter(m => projOf(m.ToRole)?.WorkspaceID === id || projOf(m.FromRole)?.WorkspaceID === id);
// a message that waits counts where the one who has to decide sits
export const waitsIn = m => projOf(m.Status === 'held' ? m.FromRole : m.ToRole)?.ID;
export const pendP = id => D.Messages.filter(m => needsMe(m) && waitsIn(m) === id).length;
export const errP = id => msgsOf(id).some(m => m.Error && m.Status !== 'rejected') || chansOf(id).some(chBad) || projRoles(id).some(r => r.InstallError);
export const anyErr = () => D.Messages.some(m => m.Error && m.Status !== 'rejected') || D.chans.some(chBad) || D.roles.some(r => r.InstallError);
export const snoozed = scope => D.Snoozes[scope] && new Date(D.Snoozes[scope]) > new Date() ? D.Snoozes[scope] : null;

/* ---------- sizes ---------- */
export const sizeOf = m => m.Wiped ? 0 : new Blob([m.Body]).size + m.Files.reduce((n, f) => n + f.Size, 0);
export const inStore = m => [m.ID, ...m.Files.map(f => f.ID)].map(id => I.kept[id]).filter(Boolean);
export const canWipe = m => !m.Wiped && m.Status !== 'sent' && !needsMe(m);
// staying says which messages cannot be cleared yet, and why.
export function staying(ms){
  const mine = ms.filter(m => !m.Wiped && needsMe(m)).length, away = ms.filter(m => !m.Wiped && m.Status === 'sent').length;
  return [mine && T(`${fa(mine)} پیام منتظر تأیید توست و تا تصمیم نگیری می‌ماند.`, `${mine === 1 ? '1 message waits' : mine + ' messages wait'} for your approval and stay${mine === 1 ? 's' : ''} until you decide.`),
    away && T(`${fa(away)} پیام هنوز به همکارت نرسیده و تا نرسد می‌ماند.`, `${away === 1 ? '1 message has' : away + ' messages have'} not reached your colleague and stay${away === 1 ? 's' : ''} until then.`)].filter(Boolean).join(' ');
}

/* ---------- icons ---------- */
export const MAG = '<svg viewBox="0 0 16 16" width="12" height="12" aria-hidden="true"><circle cx="7" cy="7" r="4.6" fill="none" stroke="currentColor" stroke-width="1.6"/><path d="M10.5 10.5 14 14" stroke="currentColor" stroke-width="1.6" fill="none" stroke-linecap="round"/></svg>';
export const FLASK = '<svg viewBox="0 0 20 20" width="12" height="12" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.5"><path d="M8 2.6h4M8.8 2.6v5L4.9 15a1.4 1.4 0 0 0 1.2 2.1h7.8a1.4 1.4 0 0 0 1.2-2.1l-3.9-7.4v-5"/></svg>';
export const CLIP = '<svg viewBox="0 0 20 20" width="12" height="12" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"><path d="M14.5 9.3 9.6 14.2a3.1 3.1 0 0 1-4.4-4.4l5.6-5.6a2.1 2.1 0 1 1 3 3l-5.6 5.6a1.1 1.1 0 0 1-1.5-1.5l4.9-4.9"/></svg>';
export const LAPTOP = '<svg viewBox="0 0 20 20" width="12" height="12" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.5"><rect x="3.5" y="4.5" width="13" height="8.5" rx="1.2"/><path d="M1.8 16h16.4"/></svg>';
export const CLOUD = '<svg viewBox="0 0 20 20" width="12" height="12" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.5"><path d="M5.6 14.5a3.4 3.4 0 0 1 .5-6.8 4.5 4.5 0 0 1 8.6 1.3 2.8 2.8 0 0 1-.6 5.5Z"/></svg>';
export const TRASH = '<svg viewBox="0 0 20 20" width="12" height="12" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.5"><path d="M3.8 5.6h12.4M8 5.6V4.2h4v1.4M5.4 5.6l.7 10.2h7.8l.7-10.2M8.6 8.4v4.6M11.4 8.4v4.6"/></svg>';
const gearPath = (function(){
  var teeth = 8, ri = 5.5, ro = 8.3, pts = [], i, a, w1 = Math.PI / teeth * 0.56, w2 = Math.PI / teeth * 0.40;
  for(i = 0; i < teeth; i++){ a = i * 2 * Math.PI / teeth;
    pts.push([ri, a - w1], [ro, a - w2], [ro, a + w2], [ri, a + w1]); }
  return pts.map(function(q, j){
    return (j ? 'L' : 'M') + (10 + q[0] * Math.cos(q[1])).toFixed(2) + ' ' + (10 + q[0] * Math.sin(q[1])).toFixed(2);
  }).join('') + 'Z';
})();
export const GEAR = '<svg viewBox="0 0 20 20" width="15" height="15" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.35" stroke-linejoin="round"><path d="' + gearPath + '"/><circle cx="10" cy="10" r="2.5"/></svg>';
export const HELP = '<svg viewBox="0 0 20 20" width="16" height="16" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><circle cx="10" cy="10" r="7.2"/><path d="M7.9 7.9a2.1 2.1 0 1 1 3.1 1.9c-.7.4-1 .8-1 1.6M10 13.9v.1"/></svg>';
export const HUSH = '<svg viewBox="0 0 20 20" width="15" height="15" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M5.6 8.2a4.4 4.4 0 0 1 8.8 0c0 3.4 1.4 4.6 1.4 4.6H4.2s1.4-1.2 1.4-4.6ZM8.6 15.6a1.6 1.6 0 0 0 2.8 0M3.4 3.4l13.2 13.2"/></svg>';
export const TALK = '<svg viewBox="0 0 20 20" width="14" height="14" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linejoin="round"><path d="M4.6 3.8h10.8a1.8 1.8 0 0 1 1.8 1.8v6.6a1.8 1.8 0 0 1-1.8 1.8H9.6L6 17v-3H4.6a1.8 1.8 0 0 1-1.8-1.8V5.6a1.8 1.8 0 0 1 1.8-1.8Z"/></svg>';
export const BOARD = '<svg viewBox="0 0 20 20" width="14" height="14" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linejoin="round"><rect x="2.8" y="3.6" width="3.8" height="12.8" rx="1.1"/><rect x="8.1" y="3.6" width="3.8" height="8.4" rx="1.1"/><rect x="13.4" y="3.6" width="3.8" height="10.6" rx="1.1"/></svg>';
export const HEX = '<svg viewBox="0 0 20 20" width="12" height="12" aria-hidden="true"><path d="M10 1.4 17.4 5.7 17.4 14.3 10 18.6 2.6 14.3 2.6 5.7Z" fill="none" stroke="currentColor" stroke-width="1.8"/></svg>';
