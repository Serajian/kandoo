// Draws what a colleague can write with a button in every text, and fails when
// one of them comes out as a button. Run by TestUI_ShowsWhatOthersWriteAsText.
const none = new Proxy(function(){}, {get:(_, k) => k === Symbol.toPrimitive ? () => '' : k === Symbol.iterator ? [][Symbol.iterator].bind([]) : k === 'length' ? 0 : none, apply:() => none, construct:() => none, set:() => true});
for(const k of ['document', 'window', 'localStorage', 'matchMedia', 'MutationObserver', 'ResizeObserver', 'IntersectionObserver', 'requestAnimationFrame', 'addEventListener', 'location', 'CSS', 'Audio', 'AudioContext', 'HTMLElement', 'customElements'])
  Object.defineProperty(globalThis, k, {value:none, configurable:true, writable:true});
Object.assign(globalThis, {innerWidth:1400, innerHeight:900});

const ui = new URL('../ui/', import.meta.url);
const data = await import(new URL('data.js', ui)), {take, S} = data, {vTasks, taskForm, turns} = await import(new URL('tasks.js', ui)), {threadBody, vPending, vAll, accessPart, vProject, vRole, vWs, vPrefs, popover} = await import(new URL('views.js', ui)), {modal, onboarding} = await import(new URL('dialogs.js', ui)), {boardAsk} = await import(new URL('far.js', ui)), {nearer} = await import(new URL('call.js', ui)), {placed, byPlace} = await import(new URL('sort.js', ui));
const RAW = '<button data-a="joballow|1|1">', X = 'x"\'' + RAW + 'y</button>', at = '2026-12-29T10:00:00Z';
let bad = 0;
const want = (ok, what) => { if(!ok){ bad++; console.log(what); } };
// safe wants the text to be there, but only as text.
const safe = (name, out) => {
  want(!out.includes(RAW), name + ': a button of somebody else is in the page');
  want(out.includes('&lt;button'), name + ': the text is not in the page at all');
};

const line = more => ({ID:'0e', Who:'p', Kind:'note', State:'ready', Text:X, At:at, ...more});
const far = {ID:'0c', Num:1, ProjectID:'0a', RoleID:'0d', FromRole:'', PeerID:'p', Owner:X, Direct:true, Manual:true, AskedBy:'', Title:X, Body:X, State:'ready', Reason:'', Since:at, CreatedAt:at, StartedAt:at, DoneAt:at,
  Names:{'0d':X}, Checks:[{Text:X}], Steps:[{Text:X}], Log:[line(), line({ID:'0f', Kind:X, State:X, Who:X}), line({ID:'10', Who:'kandoo', Kind:'move', State:'constructor', Text:'#1: constructor'})]};
const own = {...far, PeerID:'', Owner:'', RoleID:'0b', AskedBy:'p', Body:'old', Checks:[{Text:'one ' + X}, {Text:'two'}], Urgent:true, Log:[line()]};
const msg = {ID:'0m', ThreadID:'0m', ChannelID:'0k', FromRole:'0d', ToRole:'0b', Kind:'task', Status:'waiting', Title:X, Body:X, Checks:['only ' + X], CreatedAt:at, UpdatedAt:at};
const show = (job, more = {}) => {
  take({Lang:'en', Me:{ID:'m', Name:'M'}, Net:{}, Settings:{}, Projects:[{ID:'0a', Name:'P'}], Roles:[{ID:'0b', ProjectID:'0a', Name:'api', Folder:'/w/api', Agents:['claude']}], Peers:[{ID:'p', Name:X}],
    Channels:[{ID:'0k', PeerID:'p', Open:true, Remote:X, RemoteRole:X, Sides:[{RoleID:'0b'}]}], Jobs:[job], Messages:[], ...more});
  S.job = job.ID; S.jobPast = true;
  return vTasks();
};

for(const [state, reason] of [['ready', ''], ['waiting', X], ['waiting', 'constructor'], ['review', ''], [X, '']]) safe(`far card, ${state.slice(0, 9)}`, show({...far, State:state, Reason:reason, ForUser:state === 'waiting'}));
for(const Ended of ['refused', 'dropped', 'closed', X]){
  const out = show({...far, State:'dropped', Ended, Reason:X});
  safe('ended card', out);
  want(out.includes('data-a="jobsee|0c"'), 'ended card: nothing to put it away with');
}
const wish = {ID:'0w', Kind:'edit', Who:'p', Status:'waits', At:at};
safe('note of a colleague', show({...own, Wishes:[{...wish, Kind:'note', Text:X}]}));
const less = show({...own, Wishes:[{...wish, Title:X, Body:'', Checks:['two'], Urgent:false}]});
safe('edit of a colleague', less);
for(const gone of ['The description is taken away', 'These conditions are taken away', 'It is not urgent any more']) want(less.includes(gone), 'edit: does not say: ' + gone);
want(!/taken away|not urgent/.test(show({...own, Wishes:[{...wish, Title:'t', Body:'new', Checks:own.Checks.map(c => c.Text).concat('three'), Urgent:true}]})), 'edit: says that something is taken away when nothing is');

// The plan of an agent is drawn, and nothing in it becomes a part of the page.
const {drawn} = await import(new URL('plan.js', ui)), ask = {ID:'0q', Tool:'ExitPlanMode', Text:`# ${X}\n${X}\n- \`${X}\`\n\n| ${X} |\n\n\`\`\`\n${X}\n\`\`\``};
const plan = show({...own, State:'waiting', ForUser:true, Ask:ask, Log:[]});
safe('plan', plan);
for(const way of ['planok|0c|1', 'planok|0c|', 'replan|0q']) want(plan.includes(`data-a="${way}"`), 'plan: no button ' + way);
want((plan.match(/&lt;button/g) || []).length >= 5, 'plan: a part of it is missing');
for(const [text, html] of [
  ['# A\n\n## B', '<h2>A</h2><h3>B</h3>'],
  ['one\ntwo\n\n**three**', '<p>one\ntwo</p><p><strong>three</strong></p>'],
  ['1. a\n   more\n\n2. b\n   - [x] c', '<ul role="list"><li style="--in:0"><span>1.</span><span>a\nmore</span></li><li style="--in:0"><span>2.</span><span>b</span></li><li style="--in:1"><span>☑</span><span>c</span></li></ul>'],
  ['a\n---\n```sh\n# x', '<p>a</p><pre class="jcode" dir="ltr" tabindex="0"># x</pre>'],
  ['a\u202eb', '<p>a\\u202eb</p>'],
]) want(drawn(text) === html, `plan: ${JSON.stringify(text)} gives ${drawn(text)}`);

// Of very many projects and people the board offers a few, and holds what is chosen in one line.
const lots = {Projects:Array.from({length:1000}, (_, i) => ({ID:'0' + i, Name:'proj ' + i})), Peers:Array.from({length:100}, (_, i) => ({ID:'p' + i, Name:X + i})),
  Jobs:[...Array.from({length:120}, (_, i) => ({...own, ID:'j' + i, ProjectID:'0' + i % 4, Log:[]})), ...Array.from({length:100}, (_, i) => ({...far, ID:'f' + i, PeerID:'p' + i, ProjectID:'07', Log:[]}))]};
const cards = out => [...out.matchAll(/data-a="job\|(\w+)"/g)].map(m => m[1]);
show(own, lots); Object.assign(S, {job:'', pickOn:'bq', pickQ:''});
let line1 = vTasks();
safe('offers', line1);
want((line1.match(/data-a="pickadd\|/g) || []).length === 10, 'offers: want five projects and five people');
want(cards(line1).length === 50 && line1.includes('jobmore|ready'), 'board: want 50 cards of a column and a way to the rest, got ' + cards(line1).length);
Object.assign(S, {jobProj:['01', '02'], jobWho:['me'], pickOn:false});
line1 = vTasks();
want(cards(line1).length === 50 && cards(line1).every(id => id[0] === 'j' && [1, 2].includes(id.slice(1) % 4)), 'filter: want only own tasks of the two projects');
want((line1.match(/class="tok"/g) || []).length === 3 && line1.includes('>+1<'), 'filter: want two that are chosen and the number of the others');
// What was chosen is there again after Kandoo was closed, and a broken setting chooses nothing.
const {keptBoard, picking} = await import(new URL('pick.js', ui)), closed = board => { show(own, {...lots, Settings:{board}}); S.job = ''; return JSON.stringify(keptBoard()); };
for(const board of [undefined, '{', 'null', '{"jobProj":"01"}']) want(closed(board) === '{"jobProj":[],"jobWho":[]}', `kept filter: ${board} gives ${closed(board)}`);
want(closed('{"jobProj":["01"],"jobWho":["me"]}') === '{"jobProj":["01"],"jobWho":["me"]}', 'kept filter: it is lost');
const sent = [], pick = picking({call:(name, x) => sent.push(x), render:() => {}});
Object.assign(S, {view:'project', jobProj:['01'], jobWho:[]}); pick.DO.pickadd('jobWho', 'me');
want(!sent.length, 'kept filter: that of one project is kept too');
Object.assign(S, {view:'tasks', jobWho:[]}); pick.DO.pickadd('jobProj', '02');
want(sent[0]?.Key === 'board' && sent[0].Value === '{"jobProj":["01","02"],"jobWho":[]}' && keptBoard().jobProj.length === 2, 'kept filter: what was chosen is not kept');
show(own, lots); S.job = ''; S.jobWho = ['me'];
S.jobProj = ['gone'];
want(cards(vTasks()).length === 50, 'filter: a project that is gone hides everything');
Object.assign(S, {jobProj:[], jobWho:[], job:'j119'});
want(cards(vTasks()).includes('j119'), 'board: the open card is not among those that are shown');
S.job = '';

// The files of a task: a picture, one that is on its way, and what an edit does to them.
const pic = {ID:'0p', Name:X + '.png', Size:9, Here:true}, late = {ID:'0q', Name:'late ' + X, Size:9, Here:false};
let files = show({...far, Files:[pic, late]});
safe('files of a card', files);
want(files.includes('data-shot="0p"') && files.includes('on its way') && !files.includes('file|0q'), 'files: want a picture, and one on its way without a button');
files = show({...own, Files:[pic], Wishes:[{...wish, Files:[late]}]});
want(files.includes('These attachments are taken away') && files.includes('late '), 'edit: does not say what becomes of the files');
const form = taskForm({id:'0c', role:'0b', text:'a', files:['0p', '/tmp/a.txt'], had:[pic]}, (_, body) => body, () => '');
safe('form of a task', form);
want(form.includes('unfile|0') && form.includes('unfile|1') && form.includes('a.txt') && !form.includes('/tmp/a.txt<'), 'form: want both files, each with a way to take it away');

// The pictures of a question are with it, and each answer has its own.
const asked = show({...own, State:'waiting', ForUser:true, Ask:{ID:'0k', Questions:[{Text:'Which?', Pictures:[pic], Options:[{Label:'One', Picture:{...pic, ID:'0s'}}, {Label:'Two'}]}]}});
safe('pictures of a question', asked);
want(/Which<\/bdi>\?<\/p><div class="shots"><button class="shot"[^>]*data-shot="0p"/.test(asked) && /One<\/bdi><\/b><\/button><div class="shots"><button class="shot"[^>]*data-shot="0s"/.test(asked), 'question: a picture is not where it belongs');

want(!asked.includes('id="jans-0k-0"') && asked.includes('jobown|0'), 'question: the field stands beside the answers before anybody asks for it');
S.jobPick.own[0] = true;
want(show({...own, State:'waiting', ForUser:true, Ask:{ID:'0k', Questions:[{Text:'Which?', Options:[{Label:'One'}]}]}}).includes('id="jans-0k-0"'), 'question: the field for another answer does not open');
want(show({...own, State:'waiting', ForUser:true, Ask:{ID:'0l', Questions:[{Text:'Its name?'}]}}).includes('id="jans-0l-0"'), 'question: nothing to choose and no field');

// What is new in a version that is out comes from the internet; what the running one brought opens with a press.
const was = {Update:data.D.Update, Changes:data.D.Changes}, ver = Version => ({Version, Fa:[X], En:[X]});
Object.assign(S, {view:'prefs', prefTab:'gen'}); Object.assign(data.D, {Update:{Version:'9.0.2', Changes:[ver('9.0.2'), ver(X)]}, Changes:ver('9.0.0')});
let news = vPrefs();
safe('what is new', news);
want(news.split('<li>').length === 3 && !news.includes('set|news'), 'updates: want what both newer versions brought, and only that');
data.D.Update = {Version:''};
want(vPrefs().includes('set|news|1') && !vPrefs().includes('class="news"'), 'updates: what this version brought is not behind its button');
S.news = '1'; want(vPrefs().includes('New in <bdi>9.0.0'), 'updates: the button does not open what this version brought');
Object.assign(S, {news:'', view:'tasks'}); Object.assign(data.D, was);

// A new task chooses no project, and a role only where there is just one.
const blank = (more, ids, m) => {
  show(own, {Projects:[{ID:'0a', Name:'P'}, {ID:'1a', Name:'Q'}], Roles:ids.map(ID => ({ID, ProjectID:'0a', Name:'r' + ID, Agents:[]})), ...more});
  return taskForm({role:undefined, text:'', files:[], ...m}, (_, body) => body, () => '');
};
const picked = out => out.match(/aria-pressed="true" data-a="m\|role\|(\w*)"/)?.[1];
let empty = blank({}, ['0b'], {proj:'', bad:'proj'});
want(empty.includes('Choose the project</option>') && !empty.includes('m|role|') && empty.includes('Say which project'), 'new task: a project is chosen from the start');
want(picked(blank({}, ['0b'], {proj:'0a'})) === '0b', 'new task: the only role is not chosen');
// "In line" is only for what starts by itself.
for(const [Nonstop, wanted, other] of [[false, 'Leave it for later', 'Put it in line'], [true, 'Put it in line', 'Leave it for later']]){
  show(own, {Roles:[{ID:'0b', ProjectID:'0a', Name:'api', Agents:['claude'], Nonstop}]});
  const f = taskForm({proj:'0a', role:'0b', text:'', files:[]}, (_, body) => body, () => '');
  want(f.includes(wanted) && !f.includes(other), `new task, nonstop ${Nonstop}: want the button "${wanted}"`);
}
empty = blank({}, ['0b', '1b'], {proj:'0a', bad:'who'});
want(picked(empty) === undefined && empty.includes('Say who does it'), 'new task: one of several roles is chosen');
want(picked(blank({}, ['0b', '1b'], {proj:'0a', role:'1b'})) === '1b', 'new task: the role it was opened from is not chosen');
want(picked(blank({}, [], {proj:'0a'})) === '', 'new task: a project without roles asks for one');
want(picked(blank({}, ['1b'], {id:'0c', proj:'0a', role:'0b'})) === undefined, 'edit: another role looks chosen');

// A card that is ready says whether its turn is coming.
const says = (more, role = {}, Sessions = []) => {
  const out = show({...own, Num:4, Log:[], ...more}, {Roles:[{ID:'0b', ProjectID:'0a', Name:'api', Agents:['claude'], ...role}], Sessions});
  return out.match(/class="jflag (?:next|idle)">.*?<\/span>/)?.[0].replace(/<svg.*?<\/svg>|<[^>]*>|^class[^>]*>/g, '');
};
for(const [got, wanted] of [[says({}), 'Not started'], [says({RoleID:''}), 'Not started'], [says({Asked:true}), 'Next in line · No session'], [says({Asked:true}, {}, [{ID:'s', RoleID:'0b'}]), 'Next in line'],
  [says({}, {Nonstop:true}, [{ID:'s', RoleID:'0b'}]), 'Next in line'], [says({...far, Asked:true}), 'Next in line'], [says({State:'doing', Asked:true}), undefined]])
  want(got === wanted, `ready card: got ${got}, want ${wanted}`);

show(own, {Messages:[msg]});
const thread = threadBody({id:'0m', root:msg, last:msg, ask:msg, all:[msg]});
safe('message', thread);
want(thread.includes('only x'), 'message: its conditions are not shown');
safe('what waits', vPending());
safe('question about the board', boardAsk({ID:'0s', PeerID:'p', ProjectID:'0a'}));
S.no = '0m';
want(vPending().includes('id="why-0m"'), 'what waits: no place for the reason of a no');

// A person without a role writes to one of a colleague, and reads what comes back.
const lined = {Projects:[{ID:'0a', Name:'P'}], Roles:[{ID:'0y', ProjectID:'0a', Name:'', Removed:true, Person:true}], Channels:[{ID:'0l', PeerID:'p', Open:true, Remote:{RoleID:'0d', Role:X, Project:'P'}, Sides:[{RoleID:'0y', Person:true}]}],
  Shares:[{ID:'0s', PeerID:'p', ProjectID:'0a', TheirBoard:'on', Theirs:{projects:[{id:'0a', name:'P', cap:7, roles:[{RoleID:'0d', Role:X, Project:'P', Card:X}]}]}}]};
show(own, lined);
want(!data.D.chans.length, 'line: it is listed as a channel');
const dialog = (name, m) => { S.modal = name; S.m = m; return modal(); };
let page = dialog('remote', {id:'0d'});
safe('role of a colleague', page);
want(page.includes('data-a="write|0d"') && page.includes('newtask|0a|0d'), 'role of a colleague: no way to write to it without a role');
page = dialog('write', {far:'0d', kind:'question', urgent:'', files:[], bad:'title'});
safe('message without a role', page);
want(page.includes('First write the subject') && page.includes('Up to 7 MB') && !page.includes('m|kind|answer'), 'message without a role: want the missing subject, the limit of the project and no answer to nothing');
want(dialog('write', {far:'', kind:'question', urgent:'', files:[]}).includes('pickadd|far|0d'), 'message without a role: does not offer the roles');

// The user writes to each of their own roles, also where no channel is. One of another Mac of theirs has to have one.
const to = far => dialog('write', {far, kind:'question', urgent:'', files:[]}), roleOn = more => { show(own, {Channels:[], ...more}); Object.assign(S, {view:'role', role:'0b', project:'0a', modal:null}); return vRole(); };
want(roleOn().split('data-a="compose"').length === 3, 'own role: no way to write to it without a channel');
want(to('').includes('pickadd|far|0b') && to('0b').includes('right away') && !to('0b').includes('data-a="onchan"'), 'own role: it cannot be chosen, or it seems to have a channel');
S.view = 'project'; want(vProject().includes('data-a="compose"'), 'own role: no way to write to it from its project');
S.view = 'all'; want(vAll().includes('data-a="compose"'), 'own role: no way to write to it from all messages');
want(!roleOn({Roles:[{ID:'0b', ProjectID:'0a', Name:'api', Folder:'/w', Agents:['claude'], DeviceID:'mini'}]}).includes('data-a="compose"') && !to('').includes('pickadd|far|0b'), 'role of another Mac: offers what does not work');
show(own); want(to('0b').includes('data-a="onchan"'), 'own role: its channels are out of reach');
S.modal = null;

// A new message asks for its channel: a few are picks, none is chosen before.
const many = {Workspaces:Array.from({length:9}, (_, i) => ({ID:'s' + i, Name:X + i})), Channels:Array.from({length:30}, (_, i) => ({ID:'k' + i, PeerID:'p', Open:true, Remote:{Role:'far ' + i + X, Project:'shop'}, Sides:[{RoleID:'0b'}]}))};
const picks = (out, key) => out.split(`data-a="pickadd|${key}|`).length - 1;
show(own, many); Object.assign(S, {view:'all', pickQ:''});
page = dialog('compose', {chan:'', from:'', kind:'notice', urgent:'', files:[]}); safe('new message', page);
want(picks(page, 'chan') === 4 && page.includes('4 of 30') && !page.includes('pickrm|'), 'new message: want four offers of 30 and none chosen, got ' + picks(page, 'chan'));
S.pickQ = 'shop 17'; want(picks(modal(), 'chan') === 1 && modal().includes('pickadd|chan|k17'), 'new message: two words do not find a channel by its project and role');
S.pickQ = ''; page = dialog('compose', {chan:'k3', from:'', kind:'notice', urgent:'', files:[]});
want(page.includes('pickrm|chan|k3') && !picks(page, 'chan'), 'new message: the chosen channel is not held alone');
want(dialog('compose', {chan:'', bad:'chan', kind:'notice', urgent:'', files:[]}).includes('Choose the channel first'), 'new message: does not say that the channel is missing');
page = dialog('newproj', {ws:'s8'}); safe('new project', page);
want(page.includes('pickrm|ws|s8') && picks(dialog('newproj', {ws:''}), 'ws') === 4, 'new project: want the workspace of the page chosen, or four offers');
S.modal = null;
show(own, {...lined, Roles:[...lined.Roles, {ID:'0b', ProjectID:'0a', Name:'api', Agents:[]}]});
want(!dialog('remote', {id:'0d'}).includes('write|0d'), 'role of a colleague: a user with a role here writes over a channel');
const back = {...msg, ChannelID:'0l', ToRole:'0y', Kind:'answer', Status:'done', Checks:[]};
show(own, {...lined, Messages:[back]});
page = threadBody({id:'0m', root:back, last:back, all:[back]});
safe('answer to a person', page);
want(page.includes('reply|0m') && page.includes('\u2068M\u2069'), 'answer to a person: want their name and a way to go on');
const first = {...msg, ChannelID:'0l', Manual:true, Kind:'question'};
show(own, {Channels:[{ID:'0l', PeerID:'p', Open:true, Remote:{RoleID:'0d', Role:'', Project:'', Person:true}, Sides:[{RoleID:'0b'}]}], Messages:[first]});
page = threadBody({id:'0m', root:first, last:first, ask:first, all:[first]});
want(page.includes('\u2068no role\u2069') && !page.includes('Written by'), 'message of a person: want it to say that they have no role, and the name once');
show(own);

// Whom to share with is found by name, never listed. What a colleague offers is only text.
const crowd = {Peers:Array.from({length:100}, (_, i) => ({ID:'p' + i, Name:i + X, Email:'u' + i + '@example.org'})), OldPeers:['p7'], Net:{Running:true}};
const near = to => { S.pickQ = ''; return dialog('share', {id:'0a', to}); };
show(own, crowd);
let sh = near(['p1', 'p2']);
safe('share', sh);
want((sh.match(/data-a="pickadd\|to/g) || []).length === 4 && sh.includes('to 2 people') && !sh.includes('disabled'), 'share: want four people offered and a way to invite two');
want(/data-a="offershare"[^>]*disabled|disabled[^>]*data-a="offershare"/.test(near(['p7'])), 'share: an old Kandoo gets an invite it does not know');
const inv = (i, more) => ({ID:'i' + i, PeerID:'p' + i, Here:true, ProjectID:'0a', Status:'asked', Part:{projects:[]}, ...more});
show(own, {...crowd, Invites:Array.from({length:50}, (_, i) => inv(i))});
sh = near([]);
want(sh.includes('48 others') && !sh.includes('data-a="pickadd|to|p1"'), 'share: want those who are invited in one line, and not offered again');
const offered = inv(1, {Here:false, Part:{projects:[{id:'0a', name:X}]}});
show(own, {...crowd, Invites:[offered]});
safe('invite of a colleague', dialog('sharein', {id:'i1'}));
want(!vPending().includes(RAW), 'invite that waits: a button of somebody else is in the page');
want(vPending().includes('open|sharein|i1'), 'invite: no way to answer it');
show(own, {...crowd, Invites:[inv(1, {Here:false, ProjectID:'', WorkspaceID:'0s', Part:{name:X, projects:null}})]});
safe('invite to an empty workspace', dialog('sharein', {id:'i1'}));

// Moving a space says what goes and who will be asked, in one line however many they are.
const stores = [{ID:'s1', Kind:'minio', Name:X, Endpoint:'https://a'}, {ID:'s2', Kind:'garage', Name:X, Endpoint:'https://b'}, {ID:'s3', Kind:'minio', Name:'same', Endpoint:'https://a'}];
const over100 = {...crowd, Stores:stores, Kept:[{StoreID:'s1', ID:'k', ChannelID:'c0', Size:5}, {StoreID:'s2', ID:'l', ChannelID:'z', Size:5}], Channels:crowd.Peers.map((p, i) => ({ID:'c' + i, PeerID:p.ID, Open:true, StoreID:'s1', Sides:[{RoleID:'0b'}]}))};
show(own, over100);
const elsewhere = dialog('movestore', {id:'s1', to:'s2', drop:1});
safe('move of a space', elsewhere);
want(elsewhere.includes(crowd.Peers.length + ' channels') && elsewhere.includes('1 kept') && elsewhere.includes('and ' + (crowd.Peers.length - 2) + ' others'), 'move: does not say what goes, or names everybody');
want(!dialog('movestore', {id:'s1', to:'s3'}).includes('accept the new space'), 'move: asks colleagues although the server stays the same');
want(/data-a="movestore"[^>]*disabled|disabled[^>]*data-a="movestore"/.test(dialog('movestore', {id:'s1', to:''})), 'move: can start without a space to go to');
show(own, {...over100, Stores:stores.slice(0, 1)});
want(dialog('movestore', {id:'s1', to:''}).includes('data-a="editstore"'), 'move: no way to add a space when there is only one');
show(own);

// A closer look keeps the point under the fingers where it is, and never shows a gap at an edge.
let z = nearer({s:1, x:0, y:0}, 2, .25, .5);
want(z.s === 2 && z.x === -.25 && z.y === -.5, 'zoom: the point moved: ' + JSON.stringify(z));
z = nearer(z, 1, 0, 0, 3, -3);
want(z.x === 0 && z.y === -1, 'zoom: a gap at the edge: ' + JSON.stringify(z));
z = nearer(nearer(z, 100, .9, .1), .001, .5, .5);
want(z.s === 1 && !z.x && !z.y, 'zoom: not whole again: ' + JSON.stringify(z));

// A card gets its place. In line, an urgent task still comes before what stood behind it.
const js = ['a', 'b', 'c', 'd'].map(ID => ({ID, Rank:0})), order = (...x) => placed(js, ...x).join('');
want(order('ready', 'c', 'b') === 'ac', 'place: up: ' + order('ready', 'c', 'b'));
want(order('ready', 'a', 'd') === 'bca', 'place: down: ' + order('ready', 'a', 'd'));
want(order('ready', 'a', '') === 'bcda', 'place: to the end: ' + order('ready', 'a', ''));
want(order('done', 'c', 'b') === 'acbd', 'place: done: ' + order('done', 'c', 'b'));
const sorted = state => [{ID:'new', Rank:0}, {ID:'2', Rank:2}, {ID:'1', Rank:1}].sort(byPlace(state)).map(j => j.ID).join(' ');
want(sorted('ready') === '1 2 new' && sorted('done') === 'new 1 2', 'place: the newest: ' + sorted('ready') + ', ' + sorted('done'));

// Ready: the line above, every role in its own order, and what is not started below. The number on a card is its turn at the role.
const queue = (jobs, one = {}) => {
  const Jobs = jobs.map(([ID, RoleID, Rank, Asked]) => ({...own, ID, RoleID, Rank, Asked, Title:ID, Urgent:false, Log:[]}));
  const page = show(Jobs[0], {Roles:['0b', '1b'].map(ID => ({ID, ProjectID:'0a', Name:'r' + ID, Agents:['claude'], Nonstop:ID === '0b' && !!one.nonstop})), Sessions:['0b', '1b'].map(RoleID => ({ID:'s' + RoleID, RoleID})), Jobs});
  const says = Object.fromEntries([...page.matchAll(/data-key="(\w+)" data-job="ready".*?class="jflag (?:next|idle)">(?:<svg.*?<\/svg>)?(?:<span>)?([^<]*)/gs)].map(x => [x[1], x[2]]));
  return turns(data.D.Jobs).map(j => j.ID + ':' + says[j.ID]).join(', ');
};
for(const [got, wanted] of [
  [queue([['a', '0b', 0, false], ['b', '0b', 0, true], ['c', '1b', 0, true], ['d', '0b', 0, true]]), 'b:Next in line, c:Next in line, d:No. 2 in line, a:Not started'],
  [queue([['a', '0b', 2, true], ['b', '0b', 1, true], ['c', '0b', 0, true]]), 'b:Next in line, a:No. 2 in line, c:No. 3 in line'],
  [queue([['a', '0b', 1, false], ['b', '1b', 2, true], ['c', '0b', 3, false]], {nonstop:true}), 'a:Next in line, b:Next in line, c:No. 2 in line'], // another role may stand between
  [queue([['a', '0b', 1, false], ['b', '0b', 0, false], ['c', '0b', 0, true]], {nonstop:true}), 'c:Next in line, a:No. 2 in line, b:No. 3 in line'], // started: it goes first
]) want(got === wanted, `ready column: got ${got}, want ${wanted}`);

// S and P do what the buttons of a task do, and nothing to a task of a colleague.
const {starts, stops} = await import(new URL('tasks.js', ui)), keys = (j, nonstop) => { queue([['x', '0b', 0, false]], {nonstop}); const x = {...own, RoleID:'0b', Waits:[], ...j}; return (starts(x) ? 's' : '') + '/' + stops(x); };
for(const [got, wanted] of [
  [keys({State:'ready', Asked:false}), 's/'], [keys({State:'ready', Asked:true}), '/ready'], [keys({State:'ready', Asked:true}, true), '/waiting'], [keys({State:'ready', Asked:false}, true), 's/waiting'],
  [keys({State:'doing', Session:'s0b'}), '/waiting'], [keys({State:'doing', Session:'gone'}), 's/waiting'], [keys({State:'waiting'}), 's/'], [keys({State:'waiting', Waits:[{Job:'y', Over:''}]}), '/'],
  [keys({State:'ready', RoleID:''}), '/'], [keys({State:'review'}), '/'], [keys({State:'done'}), '/'], [keys({State:'inbox', MessageID:'m'}), '/'], [keys({State:'ready', Asked:true, PeerID:'p'}), '/'],
  [keys({State:'ready', Asked:false, DeviceID:'d'}), 's/'], [keys({State:'ready', Asked:true, DeviceID:'d'}), '/ready'], // another Mac of the user does what this one asks
]) want(got === wanted, `keys of a task: got ${got}, want ${wanted}`);

// A card says its number, that of a colleague the one on their board. One that has none yet says nothing.
const numbered = more => show({...own, Log:[], ...more}).match(/class="jn"><bdi[^>]*>([^<]*)/)?.[1];
want(numbered({Num:12}) === '#12' && numbered({...far, Num:7}) === '#7' && numbered({...far, Num:0}) === undefined, 'card: not its number');

// The cards of a map stay where the user left them, never one on another.
const {arrange, near:room, under, wire} = await import(new URL('map.js', ui)), lie = x => JSON.stringify(x);
const grid = [0, 1, 2, 3, 4, 5].map(i => ({x:i % 2 ? 40 : 484, y:20 + Math.floor(i / 2) * 104})), clash = (a, b) => Math.abs(a.x - b.x) < 206 && Math.abs(a.y - b.y) < 64;
for(let x = -50; x < 760; x += 37) for(let y = -30; y < 420; y += 23){
  const p = room({x, y}, grid);
  want(!grid.some(o => clash(p, o)) && p.x >= 0 && p.x <= 524 && p.y >= 0, `map: dropped at ${x} ${y}, lies at ${lie(p)}`);
}
want(lie(room({x:263, y:148}, grid)) === '{"x":260,"y":150}', 'map: a free place is not kept');
want(room({x:40, y:60}, [{x:40, y:20}]).x === 40, 'map: not the nearest free place');
// The pen above the messages is there only when there is somebody to write to.
const proj = more => { show(own, more); Object.assign(S, {view:'project', project:'0a', desks:{}}); return vProject(); }, PEN = 'class="ico on" data-a="compose"';
want(proj({}).includes(PEN), 'project: no pen above the messages');
want(proj(lined).includes(PEN), 'project: no pen for somebody without a role');
want(!proj({Channels:[], Roles:[]}).includes(PEN), 'project: a pen, but nobody to write to');

// Windows stand side by side. A message takes the place of the one that is read, and only what is asked for goes.
const {put:opens, drop, windows, partName} = await import(new URL('desk.js', ui)), open = () => windows().map(x => x.w).join(' ');
show(own, {Messages:['w1', 'w2', 'w3', 'w4'].map(ID => ({...msg, ID, ThreadID:ID}))});
Object.assign(S, {view:'project', project:'0a', pTab:'role', desks:{}});
page = vProject();
want(windows().length === 1 && S.sel === S.list[0], 'desk: want the newest message open at first');
opens('msg:w1'); want(open() === 'msg:w1', `desk: a message does not take the place of another: ${open()}`);
opens('msg:w2', {beside:true}); opens('set:0a'); opens('jobs:0a'); opens('msg:w1'); opens('msg:w3');
want(open() === 'msg:w3 msg:w2 set:0a jobs:0a', `desk: got ${open()}`);
for(const tab of ['role', 'chan', 'prefs']){ S.pTab = tab; page = vProject(); safe('desk ' + tab, page); want((page.match(/data-key="win /g) || []).length === 4, `desk ${tab}: want four windows`); }
for(const x of [...windows()]) drop(x.n);
want(vProject().includes('nowin') && !open(), 'desk: what was closed comes back by itself');
opens('msg:w1'); show(own, {Messages:[]}); want(!vProject().includes('data-key="win '), 'desk: a window of a message that is gone');
Object.assign(S, {view:'role', role:'0b'});
Object.assign(data.I.role['0b'], {Name:X, Description:X});
page = vRole(); want(open() === 'card:0b', 'desk: a role without messages does not show who it is'); safe('role', page);
opens('rset:0b'); safe('role settings', vRole());
Object.assign(S, {desks:{}, sel:''});

// A window of its own reads from its address what the desk gave to Go.
for(const part of ['project/0a/msg:w1', 'project/0a/set:0a/chan', 'role/0b/card:0b', 'role/0b/page:0b', 'project/0a/job:0c', 'prefs/0a/msg:w1', 'project/0a/msg:w1/a/b']){
  globalThis.location = {hash:'#win/' + part};
  const {PART, SIDE, POP} = await import(new URL('data.js?' + part, ui)), good = !/^prefs|\/a\/b$/.test(part);
  want(!!PART === good && SIDE === good && !POP && (!good || partName(PART) === part), 'a window of its own: ' + part);
}
globalThis.location = none;

// The menu of a right click shows names as text, and everything in it is something Kandoo can do.
const {MENU, tidy, ctxMenu} = await import(new URL('menu.js', ui)), {readFileSync, readdirSync} = await import('node:fs');
const code = readdirSync(ui).filter(f => f.endsWith('.js')).map(f => readFileSync(new URL(f, ui), 'utf8')).join('\n');
const menuOf = (kind, id) => { const [name, ...groups] = MENU[kind](id); S.nodeMenu = 'ctx'; S.ctx = {n:1, x:0, y:0, name, groups:tidy(groups)}; const out = ctxMenu(); S.nodeMenu = null; return out; };
show(own, {Projects:[{ID:'0a', Name:X, WorkspaceID:'0s'}], Workspaces:[{ID:'0s', Name:X}], Roles:[{ID:'0b', ProjectID:'0a', Name:X, Folder:'/w/api', Agents:['claude']}], Messages:[msg]});
Object.assign(S, {view:'all', sel:'', list:['0m']});
for(const [kind, id, wanted] of [['msg', '0m', 'apart|msg:0m'], ['project', '0a', 'apart|page:0a'], ['role', '0b', 'apart|page:0b'], ['ws', '0s', 'setup|0s'], ['job', '0c', 'apart|job:0c'], ['chan', '0k', 'gochan|0k'], ['person', 'p', 'chat|p'], ['page', '', 'compose']]){
  page = menuOf(kind, id);
  if(kind !== 'page') safe('menu, ' + kind, page);
  want(page.includes(`data-a="${wanted}"`), `menu, ${kind}: no ${wanted}`);
  for(const [, name] of page.matchAll(/ data-a="(\w+)/g)) want(new RegExp(`[{,\\s]${name}(:|\\()`).test(code), `menu, ${kind}: nothing does ${name}`);
}
want(!/data-a="(ok|no)\|/.test(menuOf('msg', '0m')), 'menu: a message can be approved without being read');
want(!menuOf('msg', '0m').includes('beside|'), 'menu: beside the others, where no others are');
Object.assign(S, {view:'project', project:'0a', desks:{}});
want(menuOf('msg', '0m').includes('beside|0m') && !menuOf('project', '0a').includes('"project|0a"'), 'menu: want beside on a project, and no way to where the user already is');

// The map of a project has its own roles and those they are connected to. The others are in the dialog of a new channel.
const {projMap, sidebar} = await import(new URL('views.js', ui)), shared = {Projects:[{ID:'0a', Name:'P'}, {ID:'0z', Name:'Z'}], Links:[{A:'0a', B:'0z'}], Roles:[{ID:'0b', ProjectID:'0a', Name:'api', Folder:'/w/api', Agents:['claude']}, {ID:'0y', ProjectID:'0z', Name:'lonely', Folder:'/w/z', Agents:['claude']}]};
show(own, shared); page = projMap(data.I.proj['0a']);
safe('map', page); want(page.includes('data-node="0b"') && !page.includes('lonely'), 'map of a project: want only what is connected');
show(own, {...shared, Channels:[{ID:'0q', PeerID:'', Remote:{}, Open:true, Sides:[{RoleID:'0b'}, {RoleID:'0y'}]}]});
want(projMap(data.I.proj['0a']).includes('lonely'), 'map of a project: a connected role is missing');

// Under a project in the sidebar is who belongs to it, whoever that is. A channel does not bring in a role of another project.
const end = (ID, RoleID, Role) => ({ID, PeerID:'p', Open:true, Remote:{RoleID, Role}, Sides:[{RoleID:'0b'}]}), mate = (RoleID, Role) => ({RoleID, Role});
show(own, {Shares:[{ID:'0h', PeerID:'p', ProjectID:'0a', Theirs:{projects:[{id:'0a', roles:[mate('m1', 'mate'), mate('m2', 'quiet')]}]}}], Channels:[end('c1', 'm1', 'mate'), end('c2', 'x1', 'stranger')]});
Object.assign(S, {view:'project', project:'0a', open:{'0a':true}}); page = sidebar();
want(page.includes('role|0b') && page.includes('gochan|c1') && page.includes('remote|m2') && !page.includes('stranger'), 'sidebar: want the roles of the project and no others');
const grounds = () => [...sidebar().matchAll(/class="nav[^"]* on" aria-current="page"[^>]*?data-a="([^"]+)"/g)].map(m => m[1]).join(' ');
want(grounds() === 'project|0a', 'sidebar: want the ground under the project, got ' + grounds());
opens('set:0a'); Object.assign(S, {pTab:'chan', chan:'c1'}); want(grounds() === 'gochan|c1', 'sidebar: want it under the channel alone, got ' + grounds());
Object.assign(S, {view:'role', role:'0b', pTab:'role', chan:'', desks:{}}); want(grounds() === 'role|0b', 'sidebar: want it under the role alone, got ' + grounds());

// Under the map of a workspace are its projects and the people who share it or a part of it.
show(own, {Workspaces:[{ID:'0s', Name:'W'}], Projects:[{ID:'0a', Name:X, WorkspaceID:'0s'}], Shares:[{ID:'0h', PeerID:'p', ProjectID:'0a', Theirs:{}}]});
Object.assign(S, {view:'ws', ws:'0s', wsTab:'map'});
page = vWs(); safe('workspace', page);
want(page.includes('data-a="project|0a"') && page.includes('Shared with'), 'workspace: want its projects and who shares them');

// What was decided stands under what waits, and the filters let through what they say.
const put1 = (ID, more) => ({...msg, ID, ThreadID:ID, Checks:[], ...more});
const talk = [put1('t1', {Status:'approved', DecidedOn:'mac'}), put1('t2', {Status:'rejected', DecidedOn:'mac', Manual:true, Kind:'question'}), put1('t3'), put1('t4', {Status:'approved', DecidedOn:'mac', FromRole:'0b', ToRole:'0d'})];
show(own, {Messages:talk});
S.view = 'pending';
page = vPending();
safe('history', page);
want(page.includes('past t1') && page.includes('past t2') && page.includes('You rejected it') && !page.includes('past t3') && !page.includes('past t4'), 'history: want what the user decided, and nothing else');
const sees = more => { Object.assign(S, {view:'all', fOpen:true, ...data.NOFILTER(), ...more}); const out = vAll(); return [...out.matchAll(/data-a="sel\|(\w+)"/g)].map(m => m[1]).sort().join(' '); };
for(const [more, wanted] of [[{}, 't1 t2 t3 t4'], [{fBy:'person'}, 't2'], [{fBy:'agent', fDir:'in'}, 't1 t3'], [{fKind:'question'}, 't2'], [{fProj:['0a']}, 't1 t2 t3 t4'], [{fProj:['zz']}, ''], [{fWho:['p']}, 't1 t2 t3 t4'], [{fWho:['q']}, ''], [{fRoles:['0d'], fSt:'rejected'}, 't2']])
  want(sees(more) === wanted, `filter ${JSON.stringify(more)}: got ${sees(more)}, want ${wanted}`);
S.pickOn = 'fq';
safe('filters', vAll());
Object.assign(S, {pickOn:false, fOpen:false, ...data.NOFILTER()});

// A page that Kandoo emptied by itself says so, and only that one.
for(const [auto, wiped, wanted] of [['1', true, true], ['0', true, false], ['1', false, false]]){
  show(own, {Settings:{auto_delete:auto}, Messages:wiped ? [put1('t1', {Status:'done', Wiped:true})] : []});
  for(const [name, at, view] of [['project', {view:'project', project:'0a'}, vProject], ['role', {view:'role', role:'0b', project:'0a'}, vRole], ['all', {view:'all'}, vAll]]){
    Object.assign(S, at);
    const out = view();
    want(out.includes('were cleared') === wanted && out.includes('data-a="prefs|conn|store"') === wanted, `empty ${name}, clearing ${auto}, cleared ${wiped}: want ${wanted}`);
  }
}

// Only what was never asked can be asked; after a no the Mac has to be told in its own settings.
S.access = [{Kind:'microphone', State:'given'}, {Kind:'camera', State:'unasked'}, {Kind:'sound', State:'denied'}, {Kind:X, State:X}];
const part = accessPart();
want(part.includes('data-a="accessask"') && part.includes('data-a="accessask|camera"') && part.includes('data-a="accessopen|sound"'), 'what the Mac allows: a button is missing');
want(!part.includes('|microphone"') && !part.includes('accessask|sound') && !part.includes(RAW), 'what the Mac allows: a button too many');
S.access = [{Kind:'camera', State:'given'}];
want(!accessPart().includes('data-a='), 'what the Mac allows: there is something to press when all is allowed');
S.access = [];
want(accessPart() === '', 'what the Mac allows: shown although nothing is known');

// What waits is counted once for the list and the menu bar, and a zero is not written.
show(own, {Messages:[msg], Roles:[{ID:'0b', ProjectID:'0a', Name:'api', Agents:[], Skill:'new', CardNew:'c'}], Chats:[], Workspaces:[{ID:'0w', Name:'W'}], Projects:[{ID:'0a', Name:'P', WorkspaceID:'0w'}, {ID:'0z', Name:'Z', WorkspaceID:'0w'}]});
const n = (await import(new URL('views.js', ui))).sidebar().match(/go\|pending".*?class="cnt">(\d+)/)?.[1];
want(n > 2 && popover().includes(`>${n} waiting<`) && popover().includes('data-a="window|pending"'), 'what waits: the menu bar counts otherwise than the list, which has ' + n);
Object.assign(S, {view:'all', fDir:''});
want(vAll().includes('1 thread in 1 project<'), 'all messages: want the number of its rows, and the projects they are in');
for(const wsTab of ['map', 'prefs']){ Object.assign(S, {view:'ws', ws:'0w', wsTab}); want(!/[ >]0 (roles|channels|projects)/.test(vWs()), 'workspace: a zero is written, ' + wsTab); }
// The old skills of many roles are one row, under the messages.
show(own, {Messages:[msg], Roles:Array.from({length:6}, (_, i) => ({ID:'0' + 'bcdefg'[i], ProjectID:'0a', Name:X + i, Agents:[], Skill:true}))}); S.view = 'pending';
page = vPending(); safe('old skills', page);
want(page.includes('of 6 roles is old') && page.includes('and 2 more') && page.split('"skillinstall"').length === 2 && page.indexOf('"skillinstall"') > page.indexOf('open|msg|0m'), 'old skills: want one row for six roles, under the messages');
want(popover().includes('>2 waiting<'), 'old skills: want them counted once');
safe('what is new in the skill', dialog('skill', {ids:['0b', '0c'], diffs:[{Old:X, New:'n', roles:[X]}, {Old:'o', New:'n', roles:['b']}]}));
S.modal = null;
show(own); want(!popover().includes('>0 waiting'), 'menu bar: a zero is written');

// What was set aside is in no list, on no map and not on the board of all, but what waits for the user is.
const store = {Shares:[{ID:'0h', PeerID:'p', ProjectID:'0z', TheirBoard:'on', Theirs:{}}], Workspaces:[{ID:'0w', Name:'W'}], Projects:[{ID:'0a', Name:'Mine', WorkspaceID:'0w'}, {ID:'0z', Name:'Stock', WorkspaceID:'0w'}], Messages:[],
  Jobs:[{ID:'j1', ProjectID:'0z', PeerID:'p', Owner:'P', State:'doing', Title:'theirs', Live:true}, {ID:'j2', ProjectID:'0z', State:'waiting', ForUser:true, Title:'asks me'}, {ID:'j3', ProjectID:'0a', State:'ready', Title:'mine'}]};
const {sidebar:side} = await import(new URL('views.js', ui)), {vTasks:all} = await import(new URL('tasks.js', ui));
for(const [Settings, on] of [[{}, true], [{aside:'["0z"]'}, false], [{aside:'{'}, true]]){
  show(own, {...store, Settings}); Object.assign(S, {view:'ws', ws:'0w', wsTab:'map', open:{'0w':true}, job:''});
  want(vWs().includes('Stock') === on && side().includes('Stock') === on && side().includes('asideopen') === !on, 'set aside: map or sidebar, ' + Settings.aside);
  want(all().includes('theirs') === on && all().includes('asks me') && all().includes('mine'), 'set aside: board, ' + Settings.aside);
  Object.assign(S, {view:'project', project:'0z'});
  want(vProject().includes('data-a="aside|0z"') && vProject().includes('theirs') === false, 'set aside: no switch on its page');
}
Object.assign(S, {view:'project', project:'0a'}); want(vProject().includes('data-a="aside|0a"'), 'set aside: no switch on a project of the user');
// Of very many projects the settings show a few, and any one is found by its name.
const {vPrefs:prefs} = await import(new URL('views.js', ui)), rows = () => prefs().split('data-a="aside|').length - 1;
show(own, {Workspaces:[{ID:'0w', Name:'Shop'}], Projects:Array.from({length:300}, (_, i) => ({ID:'0' + i, Name:'proj-' + i + '.', WorkspaceID:i === 7 ? '0w' : ''})), Settings:{aside:JSON.stringify(Array.from({length:40}, (_, i) => '0' + i))}});
Object.assign(S, {view:'prefs', prefTab:'jobs', open:{aside:true}});
want(rows() === 8 && prefs().includes('292 more projects') && side().split('data-a="project|').length - 1 <= 268 && side().includes('data-a="asideall"'), 'many projects: want a few, and how many more, have ' + rows());
S.asideq = 'proj-250.'; want(rows() === 1 && prefs().includes('data-a="aside|0250"'), 'many projects: not found by its name');
S.asideq = 'shop'; want(rows() === 1, 'many projects: not found by its workspace');
S.asideq = ''; S.asideOnly = '1'; want(rows() === 8 && prefs().includes('32 more projects'), 'many projects: want only what was set aside');
Object.assign(S, {asideOnly:'', asideMax:'33'}); want(rows() === 33, 'many projects: “More” brings no more');
S.asideMax = 0;
// The sidebar shows a few of every group: what waits for the user, what was worked on last, and the open one.
const shop = Array.from({length:40}, (_, i) => ({ID:'0' + i, Name:'proj-' + i + '.', WorkspaceID:i < 20 ? '0w' : ''})), spaces = [{ID:'0w', Name:'Shop'}, ...Array.from({length:9}, (_, i) => ({ID:'0s' + i, Name:'space-' + i}))];
const crowded = {Workspaces:spaces, Projects:shop, Roles:[{ID:'0r', ProjectID:'033', Name:'courier', Agents:[]}], Settings:{}, Messages:[], Jobs:[
  {ID:'j1', ProjectID:'015', State:'done', Since:'2026-02-02', Title:'late'}, {ID:'j2', ProjectID:'012', State:'waiting', ForUser:true, Since:'2026-01-01', Title:'asks'}]};
const listed = () => [...side().matchAll(/data-a="project\|([^"]+)"/g)].map(m => m[1]).join(' ');
show(own, crowded); Object.assign(S, {view:'all', open:{'0w':true}, sideMore:{}, sideq:''});
want(listed() === '012 015 00 01 02 020 021 022 023 024', 'sidebar: want five of each group, those that wait first, have ' + listed());
want(side().includes('15 more projects') && side().includes('5 more workspaces'), 'sidebar: does not say how many more');
Object.assign(S, {view:'project', project:'019'}); want(listed().includes(' 019 ') && side().includes('14 more projects'), 'sidebar: the open project is hidden');
Object.assign(S, {view:'all', sideMore:{'0w':25}}); want(listed().split(' ').length === 25 && !side().includes('data-a="sidemore|0w"'), 'sidebar: more brings no more');
S.sideq = 'proj-3'; want(listed().startsWith('03 ') && listed().split(' ').length === 11 && !side().includes('sidemore'), 'sidebar: want the nearest name first, have ' + listed());
S.sideq = 'proj-3 shop'; want(listed() === '03', 'sidebar: want it by name and workspace, have ' + listed());
S.sideq = 'courier'; want(side().includes('data-enter="role|0r"') && side().includes('proj-33.'), 'sidebar: a role is not found with its project');
S.sideq = 'nothing'; want(side().includes('Nothing matches this search.'), 'sidebar: silent when nothing is found');
S.sideq = ''; show(own, {...crowded, Workspaces:spaces.slice(0, 5), Projects:shop.slice(16, 21)});
want(!side().includes('find-sideq') && !side().includes('sidemore') && listed() === '016 017 018 019 020', 'sidebar: a few projects look different than before');
S.sideMore = {};
// A project with one role is one row that leads to it. The others stay open or closed as the user left them, with a few of their roles.
const roled = {Projects:[{ID:'01', Name:'solo'}, {ID:'02', Name:'duo'}, {ID:'03', Name:'crowd'}, {ID:'04', Name:'bare'}], Roles:[{ID:'1r', ProjectID:'01', Name:X, Agents:[]}, ...['a', 'b'].map(x => ({ID:'2' + x, ProjectID:'02', Name:x, Agents:[]})), ...Array.from({length:60}, (_, i) => ({ID:'3r' + i, ProjectID:'03', Name:'r' + i, Agents:[]}))], Settings:{}, Jobs:[], Channels:[]};
const rolesAt = () => [...side().matchAll(/data-a="role\|([^"]+)"/g)].map(m => m[1]).join(' ');
show(own, roled); Object.assign(S, {view:'all', open:{}}); safe('sidebar, one role', side());
want(listed() === '02 03 04' && rolesAt() === '1r', 'sidebar: want one row for a project with one role, have ' + listed() + ' / ' + rolesAt());
want(side().includes('data-a="fold|02"') && !side().includes('data-a="fold|01"') && !side().includes('data-a="fold|04"'), 'sidebar: an arrow where nothing is to open, or none where there is');
Object.assign(S, {view:'role', role:'3r59', project:'03', open:{'02':true, '03':true}});
want(rolesAt() === '1r 2a 2b 3r0 3r1 3r2 3r3 3r4 3r59' && side().includes('54 more roles'), 'sidebar: want both open, with a few roles and the one that is read, have ' + rolesAt());
S.open = {'02':true}; want(rolesAt() === '1r 2a 2b', 'sidebar: the project of the open role cannot be closed');
want(vRole().includes('data-a="project|03"'), 'role: no way to the page of its project');
Object.assign(S, {view:'all', open:{}});
// Logos are asked for a few at a time, and not for what was set aside.
const bare = n => Array.from({length:n}, (_, i) => ({ID:'0r' + i, ProjectID:i ? '0a' : '0z', Name:X, Agents:[], Logoless:true}));
for(const [n, shut, word] of [[31, '', '30 roles have no logo yet'], [3, '', '2 roles have no logo yet'], [1, '', ''], [31, '1', '']]){
  show(own, {...store, Roles:bare(n), Settings:{aside:'["0z"]', logos_shut:shut}}); S.view = 'tasks';
  const board = all(); want(!board.includes(RAW), 'logos: a button of somebody else is in the page');
  want(board.includes('data-a="logoask"') === !!word && board.includes(word) && board.includes('Ask the first 10') === (n === 31 && !shut), 'logos: wrong for ' + n + ' roles, shut ' + shut);
}
S.open = {}; show(own);

// Of a hundred colleagues whose Mac is off the board says only how many there are. The dialog names a few, and more on request.
const afar = (n, more) => ({Peers:Array.from({length:n}, (_, i) => ({ID:'p' + i, Name:'n' + i + X})), Shares:Array.from({length:n}, (_, i) => ({ID:'0h' + i, PeerID:'p' + i, ProjectID:'0a', Board:'on', TheirBoard:'on', Online:false, LastSeen:at, Theirs:{}, ...more}))});
for(const [what, more, n, warns] of [['off', {}, 100, true], ['old', {TheirBoard:'', Online:true}, 100, true], ['ask', {Board:'', Online:true}, 100, true], ['fine', {Online:true}, 100, false]]){
  show(own, afar(n, more)); S.view = 'tasks';
  const board = vTasks(), rows = m => dialog('behind', {id:'', ...m}).split('class="bwho"').length - 1;
  want(board.includes('data-a="open|behind|"') === warns && board.includes('>100</span>') === warns, 'behind: the button is wrong, ' + what);
  want(!/n\d+x&quot;[^"]* is off/.test(board) && !board.includes('May n0'), 'behind: the board has a line for each, ' + what);
  if(!warns){ want(!dialog('behind', {id:''}), 'behind: a dialog about nothing'); continue; }
  safe('behind, ' + what, dialog('behind', {id:''}));
  want(rows() === 6 && rows({[what]:'26'}) === 26 && rows({q:'n42'}) === 1, 'behind: not a few at a time, ' + what + ': ' + [rows(), rows({[what]:'26'}), rows({q:'n42'})]);
}
// What the user has seen is not told again, but the next one is.
const {seenNow} = await import(new URL('far.js', ui)), known = (n, seen, more) => { show(own, {...afar(n, more), Settings:{boards_seen:seen}}); S.view = 'tasks'; return vTasks().match(/data-a="open\|behind\|".*?<span>(\d+)<\/span>/)?.[1]; };
known(3, ''); const seen3 = seenNow('');
want(known(3, seen3) === undefined && !dialog('behind', {id:''}), 'seen: it is told again');
want(known(4, seen3) === '1' && dialog('behind', {id:''}).split('class="bwho"').length === 2, 'seen: the new one is not told alone');
want(JSON.parse(seenNow('')).length === 4, 'seen: what was seen before is lost');
want(known(3, seen3, {TheirBoard:'', Online:true}) === '3', 'seen: another reason is not told');
known(1, seen3); want(JSON.parse(seenNow('')).length === 1, 'seen: people who are gone are kept');
S.modal = null; show(own);

// The first run tells what was skipped from what was done.
S.ob = {step:5, folders:null, agent:'claude'};
show(own, {Projects:[], Roles:[], Jobs:[], Net:{Running:true}});
want((onboarding().match(/>Later</g) || []).length === 2, 'first run: a project and roles that were skipped count as done');
S.ob = null;

const usual = {a:{x:484, y:20}, b:{x:40, y:20}, c:{x:484, y:124}}, settings = maps => take({Lang:'en', Me:{}, Net:{}, Settings:{maps}, Projects:[], Roles:[], Peers:[], Channels:[], Jobs:[], Messages:[]});
settings('');
want(lie(arrange('w', usual).at) === lie(usual) && !arrange('w', usual).moved, 'map: untouched, but not as usual');
settings('{"w":{"a":[480,100],"gone":[0,0]}}');
const put = arrange('w', usual);
want(put.moved && lie(put.at.a) === '{"x":480,"y":100}' && lie(put.at.b) === lie(usual.b), 'map: not where the user left it: ' + lie(put.at));
want(!put.at.gone && !clash(put.at.a, put.at.c) && put.at.c.y > 124, 'map: a later card lies on another: ' + lie(put.at));
settings('{');
want(!arrange('w', usual).moved, 'map: a broken setting');
{
  const far = {x:-1, y:-1}, two = [{id:'a', x:0, y:0}, {id:'b', x:0, y:80}], yes = () => true;
  want(under({x:60, y:10}, far, two, yes) === 'a', 'map: a card that covers another, with the pointer beside it, is not joined to it');
  want(under({x:0, y:50}, far, two, yes) === 'b', 'map: of two covered cards the less covered one is taken');
  want(under({x:60, y:10}, far, two, () => false) === '', 'map: a card is held to one it cannot be joined to');
  want(under({x:60, y:10}, {x:5, y:85}, two, () => false) === 'b', 'map: the card under the pointer does not come first');
  want(under({x:400, y:400}, far, two, yes) === '', 'map: a card in a free place is joined to another');
}
want(wire(usual.a, usual.b).d === wire(usual.b, usual.a).d && wire(usual.a, usual.b).d.startsWith('M236 47'), 'map: line: ' + wire(usual.a, usual.b).d);
// Work in line for a role whose agent is not awake: the board says so above the columns and offers what helps.
{
  const asleep = {ID:'0b', ProjectID:'0a', Name:X, Agents:['claude'], InClaude:true}, inLine = {...own, State:'ready', RoleID:'0b', Asked:true, PeerID:''};
  const above = (role, more) => { show(inLine, {Projects:[{ID:'0a', Name:X}], Roles:[{...asleep, ...role}], Sessions:[], ...more}); return wakeStrip() + acts(inLine) + lined(inLine); };
  const {wakeStrip, SOON} = await import(new URL('wake.js', ui)), {acts, lined} = await import(new URL('tasks.js', ui));
  const has = (out, action, word, what) => { safe('asleep, ' + what, out); want(out.includes(word) && (action !== null ? out.split(`data-a="openrole|0b${action}"`).length === 3 : !out.includes('openrole')), 'asleep, ' + what + ': ' + out); };
  S.waking = {};
  has(above(), '', 'Agent asleep', 'a session in the Claude app');
  S.waking = {'0b':Date.now()}; has(above(), null, 'Waking up', 'it was woken a moment ago');
  S.waking = {'0b':Date.now() - SOON - 1}; has(above(), '|1', 'did not wake up', 'it did not wake up');
  has(above({InClaude:false}), '', 'Open in Terminal', 'no session anywhere');
  has(above({Deaf:true}, {Sessions:[{ID:'s', RoleID:'0b'}]}), '|1', 'does not listen', 'a session that hears nothing');
  want(!S.waking['0b'], 'asleep: a role with a session is still waking');
  want(!above({}, {Sessions:[{ID:'s', RoleID:'0b'}]}).includes('wakes'), 'asleep: an agent that is awake is listed');
  show(inLine, {Projects:[{ID:'0a', Name:X}], Sessions:[], Roles:Array.from({length:200}, (_, i) => ({...asleep, ID:'r' + i, Name:'r' + i})), Jobs:Array.from({length:200}, (_, i) => ({...inLine, ID:'j' + i, RoleID:'r' + i}))});
  want(wakeStrip().split('class="krow"').length === 4 && wakeStrip().includes('197 more roles') && wakeStrip().includes('data-live="wakeq"'), 'asleep: 200 roles are not cut to three with a search');
}
// The phone draws the same things on pages of its own, and has no button for what only the Mac can do.
const {page:phonePage, at:spot, look, over, waiting} = await import(new URL('phone/pages.js', ui));
S.phone = true; S.ob = null;
const phone = (page_, id, job, more) => { show(job, more); Object.assign(spot, {page:page_, id}); S.job = id; S.jobPast = true; return phonePage(); };
const asks1 = {...own, State:'waiting', ForUser:true, Files:[{ID:'0q', Name:X, Size:1, Here:true}], Ask:{ID:'0s', Questions:[{Text:X, Options:[{Label:X, Note:X}]}]}}, ready1 = {...own, State:'review', ForUser:true, AskedBy:'', Log:[line({Kind:'report'})]};
for(const [name, out] of [['question', phone('ask', '0c', asks1)], ['permission', phone('ask', '0c', {...asks1, Ask:{ID:'0s', Tool:X, Text:X, Folder:X}})], ['check', phone('check', '0c', ready1)], ['task', phone('job', '0c', asks1)], ['task of a colleague', phone('job', '0c', far)],
  ['message', phone('msg', '0m', own, {Messages:[{...msg, Files:[{ID:'0q', Name:X, Size:1, Here:true}]}]})], ['first page', phone('home', '', asks1, {Messages:[msg]})], ['board', phone('board', '', {...far, State:'doing'})], ['projects', phone('pick', '', own, {Projects:[{ID:'0a', Name:X}]})]]){
  safe('phone, ' + name, out);
  want(!/data-a="(file|open\|task|openrole|gochan)\|/.test(out), 'phone, ' + name + ': a button that only the Mac can follow');
}
S.m = {proj:'0a', files:[]}; safe('phone, new task', phone('form', '', own, {Projects:[{ID:'0a', Name:X}]}));
const unstarted = {Late:[{ID:'0l', RoleID:'0b', JobID:'0c', Command:'/flow:task ' + X}]};
safe('phone, a session that did not start', phone('late', '0l', own, unstarted)); phone('home', '', own, unstarted);
want(waiting().length === 1, 'phone: a session that did not start is not on the first page');
want(phone('late', '0l', own, {Late:[]}) === '' && over(), 'phone: the page of a session that started stays');
phone('home', '', ready1, {Messages:[msg]}); want(waiting().length === 2, 'phone: want the message and the check, got ' + waiting().length);
want(phone('ask', '0c', own) === '' && over(), 'phone: the page of a question that was answered stays');
look.proj = 'gone'; want(phone('board', '', own).includes('All projects'), 'phone: the board of a project that is gone');
const {C} = await import(new URL('chat.js', ui));
const talked = more => ({ID:'0t', PeerID:'0e', Body:X, Status:'arrived', CreatedAt:new Date().toISOString(), ...more});
const talks = {Chats:[{PeerID:'0e', Open:true, Calls:true, Unread:1, Last:talked()}]};
Object.assign(C, {peer:'0e', all:[talked(), talked({ID:'0u', ReplyTo:'0t', Mine:true}), talked({ID:'0v', File:{ID:'0f', Name:X, Size:1, Here:true}}), talked({ID:'0x', Body:'', Heard:X, Voice:3, File:{ID:'0g', Name:'v', Size:1, Here:true}})],
  topics:[{ID:'0y', Name:X, First:'0t', Last:'0u', Count:2, Open:false}], files:{'0e':[{name:X}]}, reply:{'0e':'0t'}});
S.peer = '0e';
safe('phone, chats', phone('chats', '', own, talks));
const words = phone('chat', '0e', own, talks);
safe('phone, chat', words);
want(words.includes('href="/chat/0f"') && !/data-a="(cshow|chand|ctopic|chear)/.test(words), 'phone, chat: want a file to save, and nothing that only the Mac can do');
want(words.includes('data-a="callgo|"'), 'phone, chat: want a button that calls');
const pictured = {...talks, Peers:[{ID:'0e', Name:X, Avatar:'data:image/png;base64,"' + X}], Projects:[{ID:'0a', Name:X}], Channels:[{ID:'0k', PeerID:'0e', Open:true, Sides:[]}]};
for(const [name, out] of [['chats', phone('chats', '', own, pictured)], ['chat', phone('chat', '0e', own, pictured)]]){
  safe('phone, picture, ' + name, out);
  want(out.includes('<img src="data:image/png'), 'phone, ' + name + ': the picture of the colleague is missing');
}
// Messages between the user and a role: what is new to this phone, and what a message is made of.
globalThis.localStorage ||= {getItem:k => localStorage[k] ?? null, setItem(k, v){ this[k] = v; }};
const {list, titled, next, took, hear, unheard} = await import(new URL('phone/roles.js', ui));
const said = {...msg, ID:'0k', FromRole:'0b', ToRole:'0z', ChannelID:'0h', Kind:'question', Status:'delivered', Title:X, Body:X, CreatedAt:new Date().toISOString(), Files:[{ID:'0q', Name:X, Size:1, Here:true}]};
const withRoles = more => ({...talks, Projects:[{ID:'0a', Name:X}], Roles:[{ID:'0b', ProjectID:'0a', Name:X}, {ID:'0z', ProjectID:'0a', Name:X, Person:true, Removed:true}], Channels:[{ID:'0h', Open:true, Sides:[]}], Messages:[said], ...more});
list.who = 'roles';
show(own, withRoles({Messages:[]})); took(); show(own, withRoles());
want(unheard() === 1 && next('0b').Kind === 'answer' && next('0b').ReplyTo === '0k', 'phone, role: an open question of the agent is new, and the next message answers it');
safe('phone, roles', phone('chats', '', own, withRoles()));
const mated = phone('mate', '0b', own, withRoles());
safe('phone, role', mated); want(mated.includes('data-a="openrole|0b"') && mated.includes('/message/0q'), 'phone, role: want a button that opens the closed agent, and the file to save');
hear('0b'); want(unheard() === 0, 'phone, role: what was shown is still new');
want(titled('a\nb', []).Body === 'b' && titled('', [{name:'f'}]).Title === 'f' && titled('word '.repeat(60), []).Title.length < 90 && titled('word '.repeat(60), []).Body.length > 200, 'phone, role: the title of a message');
S.phone = false;
process.exit(bad ? 1 : 0);
