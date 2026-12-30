// The words that come while somebody speaks: what is sure stays, what is open is replaced by the next answer.
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';

const w = (text, join) => ({text, join}), memory = {buffer:new ArrayBuffer(1 << 16)};
const answers = [
  [{type:'partial', open:[w('add')], tail:[w('tab')]}],
  [{type:'eou'}],
  [{type:'commit', words:[w('add'), w('a')]}, {type:'partial', open:[w('task')], tail:[w('.', true)]}],
  [{type:'commit', words:[w('task'), w('.', true)]}],
];
let freed = 0;
const exports = new Proxy({memory, _initialize(){}, tinyasr_session_free:() => freed++, tinyasr_session_push(){
  new Uint8Array(memory.buffer).set(new TextEncoder().encode(JSON.stringify(answers.shift()) + '\0'), 40000);
  return 40000;
}}, {get:(all, name) => all[name] ?? (() => 16)});
WebAssembly.instantiateStreaming = WebAssembly.instantiate = async () => ({instance:{exports}, module:{}});
globalThis.fetch = async () => new Response(new Blob([new Uint8Array(8)]).stream().pipeThrough(new CompressionStream('gzip')), {headers:{'Content-Type':'application/wasm'}});
const said = [];
globalThis.postMessage = m => said.push(m);
globalThis.onmessage = null;
(0, eval)(readFileSync(new URL('../ui/hear.js', import.meta.url), 'utf8'));

const nap = ms => new Promise(ok => setTimeout(ok, ms));
onmessage({data:{live:7, lang:'en', pack:'en-fa'}});
await nap(100);
for(let i = 0; i < 4; i++){ onmessage({data:{live:7, pcm:new Float32Array(16)}}); await nap(20); }
onmessage({data:{live:6, pcm:new Float32Array(16)}}); // of a recording that is over
onmessage({data:{live:0}});
await nap(20);
assert.deepEqual(said, ['add tab', 'add a task.', 'add a task.'].map(text => ({live:7, text})));
assert.equal(freed, 1);
