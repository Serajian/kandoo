// The plan of an agent, which waits for a yes. It is written in Markdown and shown with what plans use of it.
// shortcut: a table stays as it was written, a list inside a list is only set in; a real parser once plans need more
import {S, T, esc} from './data.js';
import {btn, inp} from './views.js';
import {bare} from './run.js';

export const isPlan = a => a?.Tool === 'ExitPlanMode';

const words = s => esc(s).split(/(`[^`]+`)/).map((x, i) => i % 2 ? `<code dir="ltr">${x.slice(1, -1)}</code>` : x.replace(/\*\*(?=\S)(.+?)\*\*/g, '<strong>$1</strong>')).join('');
const raw = lines => `<pre class="jcode" dir="ltr" tabindex="0">${esc(lines.join('\n'))}</pre>`;
export function drawn(text){
  const out = [], lines = bare(text.replace(/\r\n?/g, '\n')).split('\n');
  let list = null, para = [], m;
  const flush = () => {
    if(para.length) out.push(`<p>${words(para.join('\n'))}</p>`);
    if(list) out.push(`<ul role="list">${list.map(x => `<li style="--in:${x.deep}"><span>${esc(x.mark)}</span><span>${words(x.text)}</span></li>`).join('')}</ul>`);
    para = []; list = null;
  };
  for(let i = 0; i < lines.length; i++){
    const l = lines[i];
    if(m = /^\s*(`{3,}|~{3,})/.exec(l)){
      const from = i + 1;
      do i++; while(i < lines.length && !lines[i].trim().startsWith(m[1]));
      flush(); out.push(raw(lines.slice(from, i)));
    } else if(/^\s*\|/.test(l)){
      const from = i;
      while(/^\s*\|/.test(lines[i + 1] ?? '')) i++;
      flush(); out.push(raw(lines.slice(from, i + 1)));
    } else if(m = /^(#{1,6})\s+(.+)/.exec(l)){ flush(); const h = m[1].length < 2 ? 'h2' : 'h3'; out.push(`<${h}>${words(m[2])}</${h}>`); }
    else if(m = /^(\s*)([-*+]|\d+[.)])\s+(.*)/.exec(l)){
      if(para.length) flush();
      const box = /^\[([ xX])\]\s+(.*)/.exec(m[3]);
      (list ||= []).push({deep:Math.min(4, m[1].replace(/\t/g, '  ').length >> 1), mark:box ? box[1] === ' ' ? '☐' : '☑' : /\d/.test(m[2]) ? m[2] : '•', text:box ? box[2] : m[3]});
    } else if(!l.trim()){ if(para.length) flush(); }
    else if(/^\s*([-*_])(\s*\1){2,}\s*$/.test(l)) flush();
    else if(list && /^\s/.test(l)) list.at(-1).text += '\n' + l.trim();
    else { if(list) flush(); para.push(l.replace(/^\s*>\s?/, '').trim()); }
  }
  flush();
  return out.join('');
}
// The direction is that of most of its letters: a line often begins with the name of a file.
const way = s => (s.match(/[\u0600-\u06ff]/g) || []).length * 3 > (s.match(/[a-z]/gi) || []).length ? 'rtl' : 'ltr';
export const planText = a => `<div class="plan" dir="${way(a.Text)}">${drawn(a.Text)}</div>`;

// planWays are the three answers. With the third the user writes what should be different.
export const planWays = (j, a) => S.replan === a.ID
  ? `<div class="ways"><label class="flab" for="replan-${a.ID}">${T('چه چیزی عوض شود؟', 'What should be different?')}</label>${inp(`replan-${a.ID}`, '', {w:'none', label:T('چه چیزی عوض شود؟', 'What should be different?'), enter:`plansay|${j.ID}`})}<div class="row2">${btn(T('بفرست', 'Send'), `plansay|${j.ID}`, 'pri')}${btn(T('انصراف', 'Cancel'), 'replan|', 'quiet')}</div></div>`
  : `<div class="ways">${btn(T('تأیید؛ برای ویرایش فایل‌ها نپرس', 'Approve; do not ask before edits'), `planok|${j.ID}|1`, 'pri')}${btn(T('تأیید؛ هر ویرایش را بپرس', 'Approve; ask before each edit'), `planok|${j.ID}|`)}${btn(T('چیزی را عوض کن…', 'Change something…'), 'replan|' + a.ID, 'quiet')}</div>`;
