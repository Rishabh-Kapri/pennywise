// Opens the app from the copy of index.html kept at the last visit, so nothing
// waits for the server to say it hasn't changed. The server is still asked each
// time: a newer page replaces the copy, and the tab is told (`src/app/early.ts`
// reloads it if it hasn't been used yet). Only the page itself is kept here;
// its files are named by their content and cached by the browser.
//
// To retire this, ship a version that deletes the cache and unregisters itself.
// Removing the file would leave it running in browsers that have it.

const CACHE = 'pennywise-page';
const PAGE = '/index.html';

const askServer = () => fetch(PAGE, { cache: 'no-cache' });

self.addEventListener('install', (event) => {
  self.skipWaiting();
  event.waitUntil(
    Promise.all([caches.open(CACHE), askServer()]).then(([cache, page]) => (page.ok ? cache.put(PAGE, page) : undefined)),
  );
});

async function update(cache, saved, clientId) {
  const page = await askServer();
  if (!page.ok) return;
  const [now, before] = await Promise.all([page.clone().text(), saved.text()]);
  if (now === before) return;
  await cache.put(PAGE, page);
  const client = await self.clients.get(clientId);
  client?.postMessage('new-build');
}

self.addEventListener('fetch', (event) => {
  // Addresses in the app have no extension; a logo opened in its own tab does.
  if (event.request.mode !== 'navigate' || /\.\w+$/.test(new URL(event.request.url).pathname)) return;
  event.respondWith(
    (async () => {
      const cache = await caches.open(CACHE);
      const saved = await cache.match(PAGE);
      if (!saved) return fetch(event.request);
      event.waitUntil(update(cache, saved.clone(), event.resultingClientId).catch(() => undefined));
      return saved;
    })(),
  );
});
