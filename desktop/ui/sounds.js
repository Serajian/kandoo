// What one hears at this page during a call. A Mac rings from Go, because its window may be closed. A phone rings here.
let ac = null, end;

// tone is even, like that of a telephone. note fades away.
function tone(hz, at, long, loud = .14){
  const g = voice(hz, at, long);
  g.setValueAtTime(0, at); g.linearRampToValueAtTime(loud, at + .03); g.setValueAtTime(loud, at + long - .05); g.linearRampToValueAtTime(0, at + long);
}
function note(hz, at, long, loud = .24){
  const g = voice(hz, at, long);
  g.setValueAtTime(0, at); g.linearRampToValueAtTime(loud, at + .006); g.exponentialRampToValueAtTime(.0001, at + long);
}
function voice(hz, at, long){
  const o = ac.createOscillator(), g = ac.createGain();
  o.frequency.value = hz; o.connect(g).connect(ac.destination); o.start(at); o.stop(at + long);
  return g.gain;
}
// Each says how long it takes. All of it is laid out at once, because timers sleep in a hidden window.
const SOUNDS = {
  ring:() => { for(let i = 0; i < 17; i++) [[784, 0], [1047, .16], [1319, .32], [1047, .48], [1568, .68], [1319, .94]].forEach(([hz, at]) => note(hz, i * 3 + at + .05, .65)); return 51; }, // like desktop/sounds/make.mjs
  ringing:() => { for(let i = 0; i < 12; i++) tone(425, i * 4 + .1, 1); return 48; },
  up:() => { note(659, .05, .3); note(988, .18, .5); return .8; },
  down:() => { note(784, .05, .25); note(523, .18, .5); return .8; },
  busy:() => { [0, .4, .8].forEach(x => tone(425, x + .05, .2, .16)); return 1.2; },
  nobody:() => { note(587, .05, .4); note(440, .27, .7); return 1.1; },
};
// play stops what is heard and begins another sound, or none. Nothing stays open after it, so the Mac may rest.
export function play(what){
  clearTimeout(end);
  ac?.close(); ac = null;
  if(!SOUNDS[what]) return;
  ac = new AudioContext();
  ac.resume().catch(() => {}); // it was closed before it began
  end = setTimeout(() => play(''), SOUNDS[what]() * 1000 + 300);
}
