// The sound of this Mac on its way into a call. Go hears it, and the page makes a track of it.
const QUIET = 8e3; // so long without any sound may mean that the user did not allow it

// macSound gives {track, stop}. quiet is called when nothing was heard for a while, lost when it broke off.
// shortcut: one channel. Two need a word in both descriptions of the call, when somebody misses them.
export async function macSound({quiet, lost}){
  const off = new AbortController(), ac = new AudioContext(), out = new MediaStreamAudioDestinationNode(ac, {channelCount:1});
  const track = out.stream.getAudioTracks()[0];
  let heard = false, short = 0, timer = 0;
  const stop = () => { off.abort(); clearTimeout(timer); track.stop(); ac.close(); };
  const open = async () => {
    const r = await fetch('/sound/mac', {signal:off.signal, cache:'no-store'});
    if(!r.ok) throw new Error('the sound of the Mac: ' + r.status);
    return r;
  };
  try {
    await ac.audioWorklet.addModule('/pour.js');
    const node = new AudioWorkletNode(ac, 'pour', {numberOfInputs:0, outputChannelCount:[1]});
    node.connect(out);
    await ac.resume();
    let r = await open();
    const flow = async () => {
      node.port.postMessage(+r.headers.get('Sound-Rate'));
      let rest = new Uint8Array();
      for(const from = r.body.getReader();;){
        const {value, done} = await from.read();
        if(done) return;
        const all = new Uint8Array(rest.length + value.length), whole = all.length - all.length % 4;
        all.set(rest); all.set(value, rest.length); rest = all.slice(whole);
        const samples = new Float32Array(all.buffer.slice(0, whole));
        heard ||= samples.some(x => x !== 0);
        node.port.postMessage(samples, [samples.buffer]);
      }
    };
    (async () => {
      while(!off.signal.aborted){
        const began = Date.now();
        await flow(); // it ends when headphones come or go
        if(Date.now() - began < 1000 && ++short > 3) throw new Error('the sound of the Mac ends again and again');
        await new Promise(r => setTimeout(r, 300));
        if(!off.signal.aborted) r = await open();
      }
    })().catch(e => { if(!off.signal.aborted) lost(e); });
    timer = setTimeout(() => heard || quiet(), QUIET);
    return {track, stop};
  } catch(e){ stop(); throw e; }
}
