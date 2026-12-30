// Writing by voice on the phone. The languages of the Mac come over once and stay here, so no sound leaves the phone.
import {D, LANG, T, t, bytes, esc, fa} from '../data.js';
import {packName} from '../speech.js';
import {btn} from '../views.js';

const KEPT = 'speech', VAD = '/speech/silero_vad.onnx.gz', path = p => `/speech/${p.ID}.tzf.gz`; // sw.js answers from it
const sizes = new Map(); // what is here, and how large it is
// sized is there once the phone has looked at what it has.
export const sized = (async () => {
  const kept = await caches.open(KEPT);
  for(const r of await kept.keys()) sizes.set(new URL(r.url).pathname, Number((await kept.match(r)).headers.get('Content-Length')));
})().catch(() => {});

let later = false; // the user goes on with the languages that are here
const lacks = p => sizes.get(path(p)) !== p.Size || !sizes.has(VAD);
const onMac = () => (D.Speech || []).filter(p => p.Mac), missing = () => onMac().filter(lacks);
// mark turns what the Mac has into what this phone has. While something is missing nothing counts, so that the next tap brings it.
export function mark(all){
  for(const p of all || []) p.Mac ??= p.Here;
  const whole = !(all || []).some(p => p.Mac && lacks(p));
  for(const p of all || []) p.Here = p.Mac && !lacks(p) && (whole || later);
}

export function bringing({render, toast}){
  const box = document.body.appendChild(Object.assign(document.createElement('dialog'), {id:'sheet'}));
  box.setAttribute('aria-labelledby', 'sheet-h');
  let going = null, got = 0, total = 0, failed = false;

  function draw(){
    const packs = missing(), part = total ? Math.floor(got / total * 100) : 0;
    const names = new Intl.ListFormat(LANG).format(packs.map(packName)), size = bytes(total || packs.reduce((n, p) => n + p.Size, 0));
    const words = !onMac().length ? `<p>${T('هنوز زبانی روی مک نصب نیست. در تنظیمات کندو روی مک، تب «زبان‌های گفتار»، زبانت را نصب کن و دوباره بیا.', 'No language is installed on the Mac yet. Install yours in the settings of Kandoo on the Mac, under “Speech”, and come back.')}</p>`
      : `<p>${T(`یک بار زبان ${names} از مک خودت به گوشی می‌آید (${size}). صدایت روی همین گوشی متن می‌شود و جایی نمی‌رود.`, `${names} comes over from your Mac once (${size}). Your voice becomes text on this phone and goes nowhere.`)}</p>`;
    const state = failed ? `<p class="badtxt" role="alert">${T('زبان نیامد. اتصال به مک را ببین و دوباره بزن.', 'The language did not arrive. Check the connection to the Mac and try again.')}</p>`
      : going ? `<span class="dl"><span class="prog ${got ? '' : 'any'}" role="progressbar" aria-label="${esc(names)}" aria-valuemin="0" aria-valuemax="100" ${got ? `aria-valuenow="${part}"` : ''}><i style="width:${got ? part : 30}%"></i></span>
        <span class="pm">${got ? `${fa(part)}${T('٪', '%')} · ${fa((got / 1048576).toFixed(1))} ${T('از', 'of')} ${bytes(total)}` : T('در حال وصل شدن', 'Connecting')}</span></span>` : '';
    box.innerHTML = `<h2 id="sheet-h">${T('نوشتن با صدا روی این گوشی', 'Writing by voice on this phone')}</h2>${words}${state}
      <div class="${failed ? 'two' : ''}">${failed ? btn(T('دوباره', 'Try again'), 'bring', 'pri wide') : ''}${btn(onMac().length ? t('cancel') : T('باشه', 'OK'), 'unbring', 'wide')}</div>`;
  }
  async function bring(){
    const stop = going = new AbortController(), files = [...new Set([...missing().map(path), ...(sizes.has(VAD) ? [] : [VAD])])];
    got = total = 0; failed = false; draw();
    try {
      const kept = await caches.open(KEPT);
      for(const f of files) await kept.delete(f); // another version of it may be there
      const all = await Promise.all(files.map(f => fetch(f, {signal:stop.signal})));
      if(all.some(r => !r.ok)) throw Error(all.map(r => r.status));
      const size = r => Number(r.headers.get('Content-Length'));
      total = all.reduce((n, r) => n + size(r), 0);
      await Promise.all(all.map(async (r, i) => {
        const from = r.body.getReader(), parts = [];
        for(let x; !(x = await from.read()).done;){ parts.push(x.value); got += x.value.length; if(going === stop) draw(); }
        await kept.put(files[i], new Response(new Blob(parts), {headers:{'Content-Length':size(r)}}));
        sizes.set(files[i], size(r));
      }));
      navigator.storage?.persist?.().catch(() => {}); // so that the phone does not clear it when it is short of room
    } catch(e){
      if(going !== stop) return; // the user has left
      console.error('speech', e);
      going = null; failed = true; draw();
      return;
    }
    if(going !== stop) return;
    going = null; mark(D.Speech); box.close(); render();
    toast(T('آماده است. دوباره بزن', 'It is ready. Press it again'));
  }
  // Also the back button of the phone closes it.
  box.addEventListener('close', () => { if(going){ going.abort(); going = null; } if(missing().length){ later = true; mark(D.Speech); render(); } });
  return {
    ask(){ if(box.open) return; failed = false; if(onMac().length) bring(); else draw(); box.showModal(); },
    DO:{bring, unbring:() => box.close()},
  };
}
