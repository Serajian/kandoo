// Draws the film of splash.js frame by frame into desktop/ui/phone/film.mp4. A phone plays that: making the scene itself
// takes it seconds, and the film has to be there at once. Run it again when build() in splash.js changes.
// Needs Google Chrome and ffmpeg. Usage: node packaging/phone-film.mjs
import {createServer} from 'node:http';
import {spawn, execFileSync} from 'node:child_process';
import {mkdtempSync, readFileSync, rmSync, writeFileSync} from 'node:fs';
import {tmpdir} from 'node:os';
import {join} from 'node:path';

const ui = new URL('../desktop/ui/', import.meta.url).pathname, dir = mkdtempSync(join(tmpdir(), 'film-')), FPS = 60;
const page = `<!doctype html><body style="margin:0"><div id="s" style="width:480px;height:1040px"><canvas style="display:block;width:100%;height:100%"></canvas></div><script type="module">
  import {build, DUR} from '/splash.js';
  import * as THREE from '/vendor/three.js';
  const s = document.getElementById('s'), cv = s.querySelector('canvas'), film = build(THREE, cv, s), last = DUR * ${FPS};
  await film.ready();
  for(let n = 0; n <= last; n++){
    film.show(n / last);
    const b = await new Promise(r => cv.toBlob(r)); // asked for before the picture is gone from the canvas
    await fetch('/frame/' + String(n).padStart(4, '0'), {method:'POST', body:b});
  }
  fetch('/done', {method:'POST'});
</script>`;
let chrome;
const server = createServer(async (q, r) => {
  if(q.method === 'POST'){
    const parts = []; for await (const x of q) parts.push(x);
    r.end();
    if(q.url.startsWith('/frame/')) return writeFileSync(join(dir, q.url.slice(7) + '.png'), Buffer.concat(parts));
    chrome.kill(); server.close();
    execFileSync('ffmpeg', ['-v', 'error', '-y', '-framerate', String(FPS), '-i', join(dir, '%04d.png'), '-c:v', 'libx264', '-preset', 'veryslow', '-crf', '20', '-tune', 'film', '-pix_fmt', 'yuv420p',
      '-vf', 'scale=out_color_matrix=bt709:out_range=tv', '-colorspace', 'bt709', '-color_primaries', 'bt709', '-color_trc', 'bt709', '-movflags', '+faststart', join(ui, 'phone/film.mp4')], {stdio:'inherit'});
    return rmSync(dir, {recursive:true, force:true, maxRetries:5});
  }
  if(q.url === '/') return r.setHeader('Content-Type', 'text/html'), r.end(page);
  try { const b = readFileSync(join(ui, new URL(q.url, 'http://x').pathname)); r.setHeader('Content-Type', 'text/javascript'); r.end(b); } catch { r.statusCode = 404; r.end(); }
}).listen(0, '127.0.0.1', () => {
  chrome = spawn('/Applications/Google Chrome.app/Contents/MacOS/Google Chrome', ['--headless=new', '--force-device-scale-factor=1.5', '--window-size=600,1200', '--no-first-run', '--user-data-dir=' + join(dir, 'chrome'), 'http://127.0.0.1:' + server.address().port], {stdio:'ignore'});
});
