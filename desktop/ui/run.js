// Commands of Claude Code that no agent may start, only the user: Kandoo opens a new session with one when the user
// presses its button. The Mac holds the list of those it may start, and checks everything again.
import {D, I, S, T, t, fa, esc, txt, when, finds, iso, sessName, roleName, AGENTS} from './data.js';
import {btn, finder, seg, sw} from './views.js';

// bare shows the characters nobody sees, some of which turn the order of a text around: what is allowed has to be what is read.
export const bare = s => s.replace(/[\u0000-\u0008\u000b-\u001f\u007f-\u009f\u061c\u200b\u200e\u200f\u202a-\u202e\u2028\u2029\u2060-\u2069\ufeff]/g, c => '\\u' + c.charCodeAt(0).toString(16).padStart(4, '0'));
export const code = s => `<pre class="jcode" dir="ltr" tabindex="0" aria-label="${T('همهٔ آنچه اجرا می‌شود', 'All that will run')}">${esc(bare(s))}</pre>`;

// allowed are the commands the user has turned on, each with whether it asks a second time.
let of, list = {};
export function allowed(){
  if(of !== D.Settings.commands){ of = D.Settings.commands; try { list = JSON.parse(of || '{}'); } catch { list = {}; } }
  return list;
}
const names = s => { const words = s.trim().split(/\s+/), n = words.findIndex(w => w[0] !== '/'); return n < 0 ? words : words.slice(0, n); };
const isOn = s => names(s).length > 0 && names(s).every(n => Object.hasOwn(allowed(), n));
export const canRun = r => !!r && !r.DeviceID && (r.DefaultAgent === 'claude' || !!r.Agents?.includes('claude')) && Object.keys(allowed()).length > 0;
// commandOf is what an answer to the agent of a task starts, or "" when it is a plain answer.
export const commandOf = (j, o) => o?.Command && canRun(I.role[j.RoleID]) && isOn(o.Command) ? o.Command : '';

/* ---------- one press ---------- */
const about = () => [roleName(S.run.role), I.proj[I.role[S.run.role]?.ProjectID]?.Name, I.job[S.run.job]?.Title].filter(Boolean).map(x => `<bdi>${txt(x)}</bdi>`).join(' · ');
export const runTitle = () => S.run.state === 'busy' ? T('اجرا نشد', 'It did not run') : T('مطمئنی؟', 'Are you sure?');
export const runBody = () => {
  const {state, session:s, command, role} = S.run, r = I.role[role];
  if(state === 'busy') return `<p class="hint">${about()}</p><h3>${s ? T('سشن دیگری در این پوشه مشغول است', 'Another session is busy in this folder') : T('یک سشن تازه همین الان دارد باز می‌شود', 'A new session is opening right now')}</h3>
    ${s ? `<div class="runwho"><span class="hint">${AGENTS[s.Agent] || esc(s.Agent)} · ${T('آخرین فعالیت: ', 'last active: ')}${when(s.LastActive)}</span><b dir="auto">${esc(sessName(s))}</b></div>` : ''}
    <p>${s ? T('دو سشن هم‌زمان در یک پوشه کار هم را خراب می‌کنند. وقتی تمام شد، دوباره بزن.', 'Two sessions at once in one folder spoil each other’s work. Press again when it is done.') : T('یک دقیقه صبر کن. اگر باز نشد، شاید Claude Code روی مک دربارهٔ این پوشه سؤالی دارد.', 'Give it a minute. If it does not open, Claude Code may be asking something about this folder on the Mac.')}</p>
    <p class="flab">${T('دستور تو', 'Your command')}</p>${code(command)}`;
  return `<p class="hint">${about()}</p><h3>${T('این دستور تأیید دوم می‌خواهد', 'This command wants a second yes')}</h3>
    <p>${T('نتیجه‌اش ممکن است از مک تو بیرون برود، مثل ادغام، تگ یا انتشار.', 'What it does may leave your Mac, like a merge, a tag or a release.')}</p>
    <p class="flab">${T('همین اجرا می‌شود', 'This is what runs')}</p>${code(command)}<p class="hint">${T('پوشه: ', 'Folder: ')}<bdi dir="ltr">${esc(r?.Folder)}</bdi></p>`;
};
export const runFoot = leave => btn(S.run.state === 'busy' ? T('دوباره امتحان کن', 'Try again') : T('بله، اجرا کن', 'Yes, run it'), S.run.state === 'busy' ? 'runagain' : 'runsure', 'pri') + btn(T('برگرد', 'Go back'), leave);

const newID = () => [...crypto.getRandomValues(new Uint8Array(16))].map(x => x.toString(16).padStart(2, '0')).join('');
// running gives what the buttons do. show brings the page of S.run, leave takes it away.
export function running({call, toast, show, leave}){
  async function press(sure){
    const run = S.run, r = await call('command.run', {ID:run.id, RoleID:run.role, JobID:run.job, Command:run.command, Sure:sure});
    if(S.run !== run || !r.ok) return; // the same press again opens nothing twice, so a lost answer does no harm
    if(r.value.State !== 'open'){ Object.assign(run, {state:r.value.State, session:r.value.Session, sure}); return show(); }
    S.run = null;
    toast(T('در یک سشن تازه روی مک باز شد', 'It opened in a new session on the Mac'));
    leave();
  }
  return {
    run:(role, job, command) => {
      const old = S.run;
      if(!old || old.role !== role || old.job !== job || old.command !== command) S.run = {id:newID(), role, job, command};
      return press(false);
    },
    runsure:() => press(true), runagain:() => press(!!S.run.sure),
  };
}

/* ---------- the list in the settings of the Mac ---------- */
const FEW = 8; // commands at a time
// follow gets the commands anew each time the list comes in sight.
let asked = false;
export function followCommands(call, render, seen){
  if(!seen){ asked = false; return; }
  if(asked) return;
  asked = true;
  call('command.list', {}).then(r => { S.cmds = r.ok ? r.value : []; render(); });
}
export function commandPart(){
  const on = allowed(), all = [...(S.cmds || []), ...(S.cmds ? Object.keys(on).filter(n => !S.cmds.some(c => c.Name === n)).map(Name => ({Name, From:'', gone:true})) : [])];
  const n = Object.keys(on).length, only = n && S.cmdOnly, most = Number(S.cmdMax) || FEW;
  const hits = all.filter(c => (!only || Object.hasOwn(on, c.Name)) && finds(S.cmdq, c.Name, c.Note || '', c.From)), rest = hits.length - most;
  const col = l => `<span class="cmdcol hint" aria-hidden="true">${l}</span>`, group = (c, i, list) => i && list[i - 1].From === c.From ? '' : `<div class="lrow cmdhead"><span class="l"><b>${c.From ? iso(esc(c.From)) : T('دستورهای خودت', 'Your own')}</b></span>${i ? '' : col(T('اجرا از گوشی', 'From the phone')) + col(T('تأیید دوم', 'Second yes'))}</div>`;
  const row = c => {
    const yes = Object.hasOwn(on, c.Name), a = esc(c.Name);
    return `<div class="lrow" data-key="cmd ${a}"><span class="l"><bdi class="cmdname" dir="ltr">${a}</bdi><span class="path cmdnote" dir="auto">${c.gone ? T('روی این مک پیدا نشد', 'not found on this Mac') : esc(c.Note)}</span></span>
      <span class="cmdcol">${sw(yes, 'cmdon|' + a, T('اجرا از گوشی: ', 'From the phone: ') + c.Name)}</span><span class="cmdcol">${yes ? sw(on[c.Name] || c.Serious, 'cmdtwice|' + a, T('تأیید دوم: ', 'Second yes: ') + c.Name, c.Serious) : ''}</span></div>`;
  };
  return `<div class="sect">${T('دستورهایی که از گوشی اجرا می‌شوند', 'Commands that run from the phone')}</div>
    <p class="hint">${T('فقط دستورهای روشن، و فقط وقتی خودت دکمه را بزنی. برای همهٔ پروژه‌ها یکی است. هر دستوری که روشن کنی اول تأیید دوم هم دارد؛ برای دستورهای بی‌خطر خاموشش کن.', 'Only those that are on, and only when you press the button yourself. The list is the same for all projects. A command you turn on also asks a second time at first; turn that off for the harmless ones.')}</p>
    ${!S.cmds ? `<p class="wait" style="margin-top:12px">${T('در حال پیدا کردن دستورها', 'Looking for the commands')}</p>` : !all.length ? `<p class="quiet" style="padding:10px 0">${T('دستوری پیدا نشد که فقط خودت بتوانی اجرایش کنی. اسکیل‌هایی اینجا می‌آیند که disable-model-invocation دارند.', 'No command was found that only you can start. The skills that have disable-model-invocation come here.')}</p>` : `
    ${n ? `<div style="margin-top:12px">${seg([['', t('dirAll')], ['1', T('روشن‌ها ', 'On ') + fa(n)]], only ? '1' : '', 'set|cmdOnly')}</div>` : ''}
    ${finder(all.length > FEW ? 2 : 1, S.cmdq, 'cmdq', T('نام دستور یا پلاگین', 'Name of a command or plugin'))}
    <div class="rows" style="margin-top:10px">${hits.slice(0, most).map((c, i, l) => group(c, i, l) + row(c)).join('') || `<p class="quiet" style="padding:10px 0">${t('noHit')}</p>`}</div>
    ${rest > 0 ? `<div class="row2" style="margin-top:10px">${btn(T('بیشتر', 'More'), 'set|cmdMax|' + (most + 25), 'quiet')}<span class="hint">${T(`${fa(rest)} دستور دیگر هم هست`, `${rest} more commands`)}</span></div>` : ''}`}`;
}
export const choosing = call => {
  // The next switch may be pressed before the state is read again, so what is chosen counts at once.
  const save = async change => {
    const on = {...allowed()}, old = D.Settings.commands, Value = (change(on), JSON.stringify(on));
    D.Settings.commands = Value;
    if(!(await call('setting', {Key:'commands', Value})).ok && D.Settings.commands === Value) D.Settings.commands = old;
  };
  return {cmdon:n => save(on => { if(Object.hasOwn(on, n)) delete on[n]; else on[n] = true; }), cmdtwice:n => save(on => { on[n] = !on[n]; })};
};

/* ---------- choosing one on the phone ---------- */
const SHORT = 6, MOST = 100;
// S.cmd is what the user chooses on the page: for a role, or for a task of a role.
export const startCmd = id => { const j = I.job[id]; return S.cmd = {role:j ? j.RoleID : id, job:j ? id : '', words:j ? j.Title.replace(/\s+/g, ' ').replace(/[\u0000-\u001f\u007f-\u009f\u061c\u200b\u200e\u200f\u202a-\u202e\u2028\u2029\u2060-\u2069\ufeff]/g, '') : '', q:'', pick:'', all:false, list:null}; };
export const cmdText = () => (S.cmd.pick + ' ' + S.cmd.words).trim();
export function cmdPage(mag){
  const m = S.cmd, r = I.role[m.role], hits = (m.list || []).filter(c => finds(m.q, c.Name, c.Note || '')), n = m.all || m.q.trim() ? MOST : SHORT, rest = hits.length - n;
  return `<p class="pm"><bdi>${esc(r.Name)}</bdi> · <bdi>${esc(I.proj[r.ProjectID]?.Name)}</bdi></p>
    ${(m.list || []).length > SHORT ? `<label class="psrch">${mag}<input id="cmd-q" class="field" type="search" data-input="cmdq" value="${esc(m.q)}" placeholder="${T('جستجوی دستور', 'Search commands')}" aria-label="${T('جستجوی دستور', 'Search commands')}" autocomplete="off"></label>` : ''}
    ${!m.list ? `<p class="wait">${T('در حال پیدا کردن دستورها', 'Looking for the commands')}</p>` : `<div role="group" aria-label="${T('دستورها', 'Commands')}">${hits.slice(0, n).map(c => `<button class="jopt" aria-pressed="${m.pick === c.Name}" data-key="c ${esc(c.Name)}" data-a="cmdpick|${esc(c.Name)}"><bdi class="cmdname" dir="ltr">${esc(c.Name)}</bdi>${c.Note ? `<span class="pm cmdnote" dir="auto">${esc(c.Note)}</span>` : ''}</button>`).join('') || `<p class="none">${m.q ? t('noHit') : T('هیچ‌کدام از دستورهای روشن برای این نقش پیدا نشد', 'None of the commands that are on was found for this role')}</p>`}</div>
    ${rest <= 0 ? '' : n === MOST ? `<p class="pm">${T(`${fa(rest)} دستور دیگر هم هست. جستجو کن.`, `There are ${rest} more. Search for them.`)}</p>` : btn(T(`${fa(rest)} دستور دیگر`, `${rest} more commands`), 'cmdall', 'quiet')}`}`;
}
export const cmdFoot = () => S.cmd.pick ? `<div class="cmdall"><label class="flab" for="cmd-words">${T('ادامهٔ دستور', 'The rest of the command')}</label><input id="cmd-words" class="field" dir="auto" data-input="cmdwords" value="${esc(S.cmd.words)}" autocomplete="off"><p class="hint">${T('همین در یک سشن تازه روی مک اجرا می‌شود:', 'This runs in a new session on the Mac:')}</p>${code(cmdText())}</div>${btn(T('اجرا کن', 'Run it'), 'cmdgo', 'pri')}` : '';
