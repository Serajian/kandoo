// Makes ring.m4a, what a Mac plays when somebody calls: node desktop/sounds/make.mjs
import {execFileSync} from 'node:child_process';
import {rmSync, writeFileSync} from 'node:fs';
import {fileURLToPath} from 'node:url';

const RATE = 44100, out = new Float32Array(RATE * 1.7), here = name => fileURLToPath(new URL(name, import.meta.url));
// A stroke on wood: a short tone, and a much shorter one two octaves above it.
function stroke(hz, at, long, loud){
  for(let i = 0; i < RATE * long; i++){
    const t = i / RATE, n = Math.round(at * RATE) + i;
    if(n < out.length) out[n] += loud * Math.min(1, t / .006) * Math.exp(-7.5 * t / long) * Math.sin(2 * Math.PI * hz * t);
  }
}
for(const [hz, at] of [[784, 0], [1047, .16], [1319, .32], [1047, .48], [1568, .68], [1319, .94]]){ stroke(hz, at, .65, .55); stroke(hz * 4, at, .22, .16); }

const wav = Buffer.alloc(44 + out.length * 2);
wav.write('RIFF', 0); wav.writeUInt32LE(36 + out.length * 2, 4); wav.write('WAVEfmt ', 8); wav.writeUInt32LE(16, 16); wav.writeUInt16LE(1, 20); wav.writeUInt16LE(1, 22);
wav.writeUInt32LE(RATE, 24); wav.writeUInt32LE(RATE * 2, 28); wav.writeUInt16LE(2, 32); wav.writeUInt16LE(16, 34); wav.write('data', 36); wav.writeUInt32LE(out.length * 2, 40);
out.forEach((x, i) => wav.writeInt16LE(Math.round(Math.max(-1, Math.min(1, x)) * 32767), 44 + i * 2));
console.log('peak', Math.max(...out.map(Math.abs)).toFixed(2));
writeFileSync(here('ring.wav'), wav);
execFileSync('/usr/bin/afconvert', [here('ring.wav'), here('ring.m4a'), '-f', 'm4af', '-d', 'aac', '-b', '96000']);
rmSync(here('ring.wav'));
