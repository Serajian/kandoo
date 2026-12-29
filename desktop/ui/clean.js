// The strong cleaning of the user's voice: a small network takes out what is no voice. It works on this Mac.
const RATE = 48000, PROOF = 4e3; // the model takes this rate; so long it may take to begin

// cleanVoice gives {track, stop} for a microphone. lost is called when it broke off.
export async function cleanVoice(mic, lost){
  const ac = new AudioContext({sampleRate:RATE}), out = new MediaStreamAudioDestinationNode(ac, {channelCount:1}), track = out.stream.getAudioTracks()[0];
  let over = false;
  const stop = () => { if(over) return; over = true; track.stop(); ac.close(); };
  try {
    const wasmBinary = await (await fetch('/vendor/gtcrn.wasm')).arrayBuffer();
    await ac.audioWorklet.addModule('/vendor/gtcrn.js');
    ac.resume().catch(() => {}); // when it does not wake, no tone comes through below
    const node = new AudioWorkletNode(ac, '@sapphi-red/web-noise-suppressor/gtcrn', {outputChannelCount:[1], channelCount:1, channelCountMode:'explicit', processorOptions:{maxChannels:1, wasmBinary}});
    // It is silent until the model is there, and for ever if that fails. So a tone has to come through before the voice does.
    const tone = new OscillatorNode(ac), look = new AnalyserNode(ac), seen = new Float32Array(look.fftSize);
    tone.connect(node).connect(look); tone.start();
    for(const end = Date.now() + PROOF; !seen.some(x => x !== 0);){
      if(Date.now() > end) throw new Error('the model does not begin');
      await new Promise(r => setTimeout(r, 50));
      look.getFloatTimeDomainData(seen);
    }
    tone.stop(); tone.disconnect(); look.disconnect();
    const from = ac.createMediaStreamSource(new MediaStream([mic]));
    from.connect(node).connect(out);
    const broke = e => { if(!over){ stop(); lost(e); } };
    node.onprocessorerror = () => broke(new Error('the model stopped'));
    ac.onstatechange = () => over || ac.state === 'running' || ac.resume().catch(broke); // the Mac slept, or another program took the sound
    return {track, stop, nodes:[ac, from, node, out]}; // WebKit clears away what nobody holds
  } catch(e){ stop(); throw e; }
}
