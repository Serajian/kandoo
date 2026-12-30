// Keeps the pages on the phone, so that Kandoo opens and says what is wrong when
// the Mac does not answer. What belongs to the user is never kept.
const KEPT = 'kandoo', isPage = path => path === '/' || /^\/((phone|vendor|speech\/engine)\/[\w.-]+|[\w-]+\.(js|css))$/.test(path);
let away = 0; // until then nobody waits for the Mac again

self.addEventListener('install', e => e.waitUntil(caches.open(KEPT).then(c => c.add('/')).then(() => self.skipWaiting())));
self.addEventListener('activate', e => e.waitUntil(self.clients.claim()));
self.addEventListener('fetch', e => {
  const url = new URL(e.request.url);
  if(e.request.method === 'GET' && url.origin === location.origin && isPage(url.pathname)) e.respondWith(page(url.pathname));
  // The languages of speech are kept by voice.js.
  else if(e.request.method === 'GET' && url.origin === location.origin && url.pathname.startsWith('/speech/')) e.respondWith(caches.match(url.pathname, {cacheName:'speech'}).then(r => r || fetch(e.request)));
});
async function page(path){
  const kept = await caches.open(KEPT), old = await kept.match(path);
  if(old && Date.now() < away) return old;
  try {
    const r = await fetch(path, {cache:'no-cache', signal:AbortSignal.timeout(old ? 4000 : 30000)});
    if(r.ok) await kept.put(path, r.clone());
    return r;
  } catch(err){
    away = Date.now() + 10000;
    if(old) return old;
    throw err;
  }
}

// What comes over the service says only that something waits, so nobody on the way can read what.
// Who calls the phone asks the Mac itself. Without an answer it stays with those words.
async function word(){
  try { const r = await fetch('/word', {cache:'no-store', signal:AbortSignal.timeout(3000)}); return r.ok ? await r.json() : {}; } catch { return {}; }
}
self.addEventListener('push', e => e.waitUntil((async () => {
  const fa = await (await (await caches.open(KEPT)).match('/lang'))?.text() !== 'en', w = await word(), say = (f, en) => fa ? f : en;
  const kind = w.Video ? say('تماس تصویری', 'Video call') : say('تماس صوتی', 'Voice call');
  const [title, body] = !w.Who ? [say('کندو', 'Kandoo'), say('چیزی منتظر توست', 'Something waits for you')]
    : w.Rings ? [say(`${w.Who} زنگ می‌زند`, `${w.Who} is calling`), kind + say('. بزن تا جواب بدهی', '. Tap to answer')]
    : w.Missed ? [say('تماس بی‌پاسخ', 'Missed call'), `${w.Who} · ${kind}`]
    : [w.Who, say('این تماس روی دستگاه دیگری جواب گرفت', 'This call was taken care of on another device')];
  const calm = !!w.Who && !w.Rings; // the end of a call takes the place of its ring without a sound
  await self.registration.showNotification(title, {body, dir:fa ? 'rtl' : 'ltr', icon:'/phone/icon-192.png', tag:'kandoo', ...(calm ? {silent:true} : {renotify:true}), ...(w.Rings && {requireInteraction:true, vibrate:[600, 400, 600]})});
})()));
self.addEventListener('notificationclick', e => {
  e.notification.close();
  e.waitUntil((async () => {
    const [open] = await self.clients.matchAll({type:'window', includeUncontrolled:true});
    if(!open) return self.clients.openWindow('/');
    open.postMessage('home');
    await open.focus();
  })());
});
