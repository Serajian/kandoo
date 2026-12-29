// The worker that turns speech into text, with the models of tinyasr
// (https://github.com/dkaraush/tinyasr, GPL-3.0) in WebAssembly. It gets
// {id, pcm, lang, pack} and answers {id, text} or {id, error}. Without pcm it only loads the model. No sound goes anywhere else.
const fetched = async name => { const r = await fetch('/speech/' + name); if(!r.ok) throw new Error(name + ': ' + r.status); return r; };
const unpacked = async name => new Uint8Array(await new Response((await fetched(name)).body.pipeThrough(new DecompressionStream('gzip'))).arrayBuffer());

let x;
const bytes = () => new Uint8Array(x.memory.buffer); // a new view each time: the memory grows
const put = b => { const p = x.tinyasr_alloc(b.length); bytes().set(b, p); return p; };
const str = p => { const m = bytes(); let end = p; while(m[end]) end++; return new TextDecoder().decode(m.slice(p, end)); };
const ERR = 512;
function must(make){
  const err = x.tinyasr_alloc(ERR), p = make(err), why = p ? '' : str(err);
  x.tinyasr_dealloc(err, ERR);
  if(!p) throw new Error(why || 'tinyasr');
  return p;
}

const started = (async () => { x = (await WebAssembly.instantiate(await (await fetched('engine/tinyasr.wasm')).arrayBuffer(), {env:{now:() => performance.now() / 1000}})).instance.exports; })();
started.catch(() => {}); // told to the one who asks
// shortcut: every model that was used stays, 50 MB each, until the worker ends after some idle minutes. Free the last one when people switch between many.
const models = {};
const load = pack => models[pack] ||= (async () => {
  const [net, vad] = await Promise.all([unpacked(pack + '.tzf.gz'), unpacked('silero_vad.onnx.gz'), started]);
  const n = put(net), v = put(vad);
  try { return must(err => x.tinyasr_load(n, net.length, v, vad.length, err, ERR)); }
  finally { x.tinyasr_dealloc(n, net.length); x.tinyasr_dealloc(v, vad.length); }
})();

function hear(model, pcm, lang){
  const name = new TextEncoder().encode(lang + '\0'), l = put(name);
  let text = '';
  const file = must(err => x.tinyasr_file_new(model, l, 0, err, ERR));
  x.tinyasr_dealloc(l, name.length);
  const take = () => { for(let p; p = x.tinyasr_file_next(file);) for(const w of JSON.parse(str(p))) text += (text && !w.join ? ' ' : '') + w.text; };
  try {
    for(let at = 0; at < pcm.length; at += 80000){
      const part = pcm.subarray(at, at + 80000), p = x.tinyasr_alloc(part.length * 4);
      new Float32Array(x.memory.buffer, p, part.length).set(part);
      x.tinyasr_file_push(file, p, part.length);
      x.tinyasr_dealloc(p, part.length * 4);
      take();
    }
    x.tinyasr_file_finish(file);
    take();
  } finally { x.tinyasr_file_free(file); }
  return text.trim();
}

onmessage = async ({data:{id, pcm, lang, pack}}) => {
  if(!pcm) return load(pack).catch(() => {});
  try { postMessage({id, text:hear(await load(pack), pcm, lang)}); }
  catch(e){ postMessage({id, error:String(e?.message || e)}); }
};
