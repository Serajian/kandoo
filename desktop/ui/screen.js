// The terminal of a session that waits for a key. The window and the phone show
// the same text and send the same four keys, never words.
import {D, S, T, esc, names, roleName, projOf} from './data.js';
import {btn} from './views.js';

// screenOf is the terminal as it stands. While a key is on its way the last text stays in sight.
export const screenOf = id => D.Screens.find(x => x.ID === id) || (S.pressing?.ID === id ? S.pressing : null);
export const screenWhose = x => names(roleName(x.RoleID), projOf(x.RoleID)?.Name || '?');
// The question is at the end of a long text, so that is where it opens (style.css).
// A line that is only drawn is as wide as the window on the Mac, so a narrow page cuts it.
export const screenText = (x, narrow) => `<pre class="term" dir="ltr" tabindex="0" aria-label="${T('صفحهٔ ترمینال', 'The terminal')}"><code>${(narrow ? x.Text.replace(/([─━═▔▁╌])\1{15,}/g, s => s.slice(0, 16)) : x.Text).replace(/\n(\s*\n){3,}/g, '\n\n\n')
  .split('\n').map(l => /^[\s│┃|]*[❯›>]\s/.test(l) ? `<mark>${esc(l)}</mark>` : esc(l)).join('\n')}</code></pre>`;
const KEYS = {enter:() => [T('تأیید', 'Confirm') + ' ↵'], up:() => ['↑', T('یکی بالاتر', 'One up')], down:() => ['↓', T('یکی پایین‌تر', 'One down')], esc:() => ['Esc']};
export const screenKeys = (x, order = ['enter', 'up', 'down', 'esc']) => order.map(k => [k, ...KEYS[k]()]).map(([k, l, name]) => btn(l, `screenkey|${x.ID}|${x.Seen}|${k}`, k === 'enter' ? 'pri' : '', (name ? `aria-label="${name}" ` : '') + (S.pressing ? 'disabled' : ''))).join('');
export const screenAside = x => btn(T('کنار بگذار', 'Put it aside'), `screenaside|${x.ID}|${x.Seen}`, 'quiet', S.pressing ? 'disabled' : '');

// screens gives what the buttons do. gone is for when nothing more is asked there.
export const screens = ({call, toast, render, gone}) => ({
  screenkey:async (id, seen, key) => {
    if(S.pressing) return;
    S.pressing = screenOf(id);
    render();
    const r = await call('screen.press', {ID:id, Seen:seen, Key:key}, true);
    if(r.ok) D.Screens = [...(r.value ? [r.value] : []), ...D.Screens.filter(x => x.ID !== id)];
    else toast(r.code === 'not_found' ? T('این صفحه عوض شده. اول دوباره ببینش', 'This has changed. Look at it again first') : r.text, true);
    S.pressing = null;
    render();
    if(!screenOf(id)) gone();
  },
  screenaside:async (id, seen) => { if((await call('screen.aside', {ID:id, Seen:seen})).ok) gone(); },
});
