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

// The Mac says only that something waits, so nobody on the way can read what.
self.addEventListener('push', e => e.waitUntil((async () => {
  const fa = await (await (await caches.open(KEPT)).match('/lang'))?.text() !== 'en';
  await self.registration.showNotification(fa ? 'کندو' : 'Kandoo', {body:fa ? 'چیزی منتظر توست' : 'Something waits for you', dir:fa ? 'rtl' : 'ltr', icon:'/phone/icon-192.png', tag:'kandoo', renotify:true});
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
