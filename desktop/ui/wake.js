// What stands between a role and its work: an agent that sleeps in the Claude app, one that hears nothing, or none at all.
import {D, I, S, T, t, fa, esc, finds, isAside, projOf, sessions} from './data.js';
import {btn, finder} from './views.js';
import {mark} from './marks.js';
import {lead} from './sort.js';
import {lately} from './pick.js';

export const SOON = 30000; // what an agent may need to wake up

// agentAt is one of open, deaf, waking, stuck, asleep and none. It is empty for a role of another Mac.
export function agentAt(r){
  if(!r || r.DeviceID) return '';
  if(sessions(r.ID).length){ delete S.waking[r.ID]; return r.Deaf ? 'deaf' : 'open'; }
  if(!r.InClaude) return 'none';
  const at = S.waking[r.ID];
  return !at ? 'asleep' : Date.now() - at < SOON ? 'waking' : 'stuck';
}
const WORD = {__proto__:null, open:['ایجنت باز', 'Agent open'], deaf:['باز است، ولی گوش نمی‌دهد', 'Open, but does not listen'], waking:['در حال بیدار شدن…', 'Waking up…'],
  stuck:['بیدار نشد', 'Did not wake up'], asleep:['ایجنت خوابیده', 'Agent asleep'], none:['سشنی باز نیست', 'No session']};
export const agentWord = r => T(...WORD[agentAt(r) || (sessions(r.ID).length ? 'open' : 'none')]);

const write = () => T('در سشنش بنویس «تخته را ببین».', 'Write “look at the board” in its session.');
// agentHint says what that means for the work, and what the user can do.
export function agentHint(r){
  switch(agentAt(r)){
    case 'deaf': return T('سشنش باز است، ولی خبرهای کندو را نمی‌شنود. ', 'Its session is open, but does not hear from Kandoo. ') + write();
    case 'waking': return T('سشنش در برنامهٔ Claude باز شد و ایجنت دارد بیدار می‌شود.', 'Its session is open in the Claude app, and the agent is waking up.');
    case 'stuck': return T('سشنش باز شد، ولی ایجنت بیدار نشد. شاید برنامهٔ Claude جا ندارد. ', 'Its session was opened, but the agent did not wake up. The Claude app may have no room. ') + write();
    case 'asleep': return T('ایجنتش در برنامهٔ Claude خوابیده. تا بیدار نشود چیزی به آن نمی‌رسد.', 'Its agent sleeps in the Claude app. Nothing reaches it before it wakes up.');
    case 'none': return T('سشنی در این پوشه باز نیست.', 'No session is open in this folder.');
  }
  return '';
}
// agentBtn is what helps. Going to a session is for the one who sits at the Mac.
export function agentBtn(r, cls = ''){
  const at = agentAt(r), press = (l, more = '') => btn(l, `openrole|${r.ID}${more}`, cls);
  if(at === 'asleep') return press(S.phone ? T('بیدار کردن روی مک', 'Wake it on the Mac') : T('بیدار کن', 'Wake it up'));
  if(at === 'none') return press(S.phone ? T('باز کردن ایجنت روی مک', 'Open the agent on the Mac') : T('باز کردن در ترمینال', 'Open in Terminal'));
  if(at === 'stuck' && S.phone) return press(T('دوباره بیدار کن', 'Wake it again'));
  return (at === 'stuck' || at === 'deaf' && r.InClaude) && !S.phone ? press(T('رفتن به سشن', 'Go to the session'), '|1') : '';
}

/* ---------- above the board ---------- */
const FIRST = 3, MORE = 20;
// wakeStrip lists the roles that have work in line and no agent that takes it, those of one project or of all.
export function wakeStrip(p){
  const work = {};
  D.Jobs.forEach(j => { if(j.State === 'ready' && !j.PeerID && !j.Ended && lead(j) < 2) work[j.RoleID] = (work[j.RoleID] || 0) + 1; });
  const all = lately(D.roles.filter(r => work[r.ID] && (p ? r.ProjectID === p : !isAside(r.ProjectID)) && !['', 'open'].includes(agentAt(r))), j => j.RoleID);
  if(!all.length) return '';
  const hits = all.length > FIRST ? all.filter(r => finds(S.wakeq, r.Name, projOf(r.ID)?.Name)) : all, max = S.wakeMax || FIRST, rest = hits.length - max;
  return `<div class="box bask wakes" data-key="wakes"><div class="wtop"><b>${all.length === 1 ? T('یک نقش کار در صف دارد، ولی ایجنتش بیدار نیست', 'One role has work in line, but its agent is not awake') : T(`${fa(all.length)} نقش کار در صف دارند، ولی ایجنتشان بیدار نیست`, `${all.length} roles have work in line, but their agents are not awake`)}</b>${all.length > FIRST ? finder(all.length, S.wakeq, 'wakeq', T('نقش یا پروژه', 'Role or project')) : ''}</div>
    ${hits.slice(0, max).map(r => { const at = agentAt(r); return `<div class="krow" data-key="wake ${r.ID}">${mark(r)}<span class="l"><b><bdi>${esc(r.Name)}</bdi></b><span class="hint" role="status"><bdi>${esc(projOf(r.ID)?.Name)}</bdi> · ${T(`${fa(work[r.ID])} کار`, work[r.ID] === 1 ? '1 task' : `${work[r.ID]} tasks`)} · ${at === 'stuck' || at === 'deaf' ? agentHint(r) : agentWord(r)}</span></span>${agentBtn(r)}</div>`; }).join('') || `<p class="quiet">${t('noHit')}</p>`}
    ${rest > 0 ? btn(T(`${fa(rest)} نقش دیگر`, `${rest} more roles`), 'wakemore', 'quiet more') : ''}</div>`;
}

export function waking({call, render}){
  // wake opens the agent of a role. Front brings the Claude app before Kandoo, for a user who wants to write there.
  async function wake(id, front){
    const r = await call('role.open', {ID:id, Front:!!front});
    if(r.ok && r.value === 'claude' && !front){ S.waking[id] = Date.now(); render(); setTimeout(render, SOON + 100); }
    return r;
  }
  return {wake, DO:{openrole:wake, wakemore:() => { S.wakeMax = (S.wakeMax || FIRST) + MORE; render(); }}};
}
