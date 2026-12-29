// Runs beside the page, where sound is made. It evens out the pieces that arrive and
// brings them to the rate of the page.
const ROOM = 1 << 16, READY = .04, LATE = .3; // samples; seconds to gather first; seconds after which it catches up
registerProcessor('pour', class extends AudioWorkletProcessor {
  constructor(){
    super();
    this.ring = new Float32Array(ROOM); this.end = 0; this.at = 0; this.rate = sampleRate; this.on = false;
    this.port.onmessage = ({data}) => {
      if(typeof data === 'number'){ this.rate = data; this.at = this.end; this.on = false; return; }
      for(const x of data) this.ring[this.end++ % ROOM] = x;
      if(this.end - this.at > this.rate * LATE) this.at = this.end - this.rate * READY;
    };
  }
  process(_, [[out]]){
    if(!this.on && this.end - this.at < this.rate * READY) return true;
    this.on = true;
    for(let i = 0; i < out.length; i++, this.at += this.rate / sampleRate){
      const k = Math.floor(this.at), part = this.at - k;
      if(k + 1 >= this.end){ this.on = false; break; }
      out[i] = this.ring[k % ROOM] * (1 - part) + this.ring[(k + 1) % ROOM] * part;
    }
    return true;
  }
});
