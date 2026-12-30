// The notification on a phone: it names who calls, and it always comes, because an iPhone takes the right away from a page that stays silent.
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import vm from 'node:vm';

const code = readFileSync('ui/phone/sw.js', 'utf8');
async function push(answer, lang){
  let shown, work;
  const on = {}, self = {addEventListener:(name, f) => on[name] = f, registration:{showNotification:async (title, more) => { shown = {title, ...more}; }}};
  vm.runInNewContext(code, {self, location:{origin:'https://mac'}, URL, AbortSignal, fetch:async path => answer(path), caches:{open:async () => ({match:async () => new Response(lang)})}});
  on.push({waitUntil:p => work = p});
  await work;
  return shown;
}
const says = word => path => { assert.equal(path, '/word'); return new Response(JSON.stringify(word)); };
const looks = async (answer, lang, title, body, silent) => { const x = await push(answer, lang); assert.deepEqual([x.title, x.body, !!x.silent], [title, body, silent]); };

await looks(says({Who:'Sara', Video:true, Rings:true}), 'fa', 'Sara زنگ می‌زند', 'تماس تصویری. بزن تا جواب بدهی', false);
await looks(says({Who:'Sara', Rings:true}), 'en', 'Sara is calling', 'Voice call. Tap to answer', false);
await looks(says({Who:'Sara', Video:true, Missed:true}), 'en', 'Missed call', 'Sara · Video call', true);
await looks(says({Who:'Sara'}), 'en', 'Sara', 'This call was taken care of on another device', true);
await looks(says({Who:''}), 'en', 'Kandoo', 'Something waits for you', false);
await looks(() => { throw Error('no Mac'); }, 'fa', 'کندو', 'چیزی منتظر توست', false);
await looks(() => new Response('no', {status:401}), 'en', 'Kandoo', 'Something waits for you', false);
