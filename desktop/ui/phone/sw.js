// Keeps the pages on the phone, so that Kandoo opens and says what is wrong when
// the Mac does not answer. What belongs to the user is never kept.
const KEPT = 'kandoo', isPage = path => path === '/' || /^\/((phone|vendor)\/[\w.-]+|[\w-]+\.(js|css))$/.test(path);
let away = 0; // until then nobody waits for the Mac again

self.addEventListener('install', e => e.waitUntil(caches.open(KEPT).then(c => c.add('/')).then(() => self.skipWaiting())));
self.addEventListener('activate', e => e.waitUntil(self.clients.claim()));
self.addEventListener('fetch', e => {
  const url = new URL(e.request.url);
  if(e.request.method === 'GET' && url.origin === location.origin && isPage(url.pathname)) e.respondWith(page(url.pathname));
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
