// What the microphone hears, 320 ms at a time, for the words that are written while somebody speaks.
registerProcessor('pcm', class extends AudioWorkletProcessor {
  part = new Float32Array(5120);
  full = 0;
  process([[sound]]){
    if(sound){
      this.part.set(sound, this.full); this.full += sound.length; // always 128 at once, so it fits exactly
      if(this.full === this.part.length){ this.port.postMessage(this.part, [this.part.buffer]); this.part = new Float32Array(5120); this.full = 0; }
    }
    return true;
  }
});
