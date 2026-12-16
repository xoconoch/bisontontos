/* Service Worker de Bisontontos. El build inyecta la versión y la lista de precache. */
const VERSION = '__BT_SW_VERSION__';
const PRECACHE = __BT_SW_PRECACHE__;
const SHELL_CACHE = `bt-shell-${VERSION}`;
const API_CACHE = `bt-api-${VERSION}`;
const CONTENT_CACHE = `bt-content-${VERSION}`;
const MAX_API_ENTRIES = 80;
const MAX_CONTENT_ENTRIES = 80;

const PUBLIC_API_PREFIXES = [
  '/api/config',
  '/api/stats',
  '/api/recent-reviews',
  '/api/professors',
  '/api/aulas'
];

self.addEventListener('install', (event) => {
  event.waitUntil(
    caches.open(SHELL_CACHE).then((cache) =>
      Promise.all(
        PRECACHE.map((url) =>
          fetch(new Request(url, { cache: 'reload' })).then((res) => {
            if (res.ok) return cache.put(url, res);
          })
        )
      )
    )
  );
});

self.addEventListener('activate', (event) => {
  event.waitUntil(
    caches.keys()
      .then((keys) => Promise.all(
        keys
          .filter((key) => key.startsWith('bt-') && key !== SHELL_CACHE && key !== API_CACHE && key !== CONTENT_CACHE)
          .map((key) => caches.delete(key))
      ))
      .then(() => self.clients.claim())
  );
});

self.addEventListener('message', (event) => {
  if (event.data && event.data.type === 'SKIP_WAITING') self.skipWaiting();
});

function isCacheableApi(pathname) {
  if (pathname.startsWith('/api/admin')) return false;
  return PUBLIC_API_PREFIXES.some((prefix) => pathname === prefix || pathname.startsWith(prefix + '/') || pathname.startsWith(prefix + '?'));
}

async function trimCache(cache, maxEntries) {
  const keys = await cache.keys();
  if (keys.length <= maxEntries) return;
  const excess = keys.length - maxEntries;
  for (let i = 0; i < excess; i++) await cache.delete(keys[i]);
}

async function networkFirstWithCache(request, cacheName, maxEntries) {
  const cache = await caches.open(cacheName);
  try {
    // Los datos de ejercicios no llevan hash en la URL: revalidamos con el servidor
    // para no quedarnos con una versión vieja en la caché HTTP del navegador.
    const response =
      cacheName === CONTENT_CACHE
        ? await fetch(request, { cache: 'no-cache' })
        : await fetch(request);
    if (response && response.ok) {
      cache.put(request, response.clone()).then(() => trimCache(cache, maxEntries)).catch(() => {});
    }
    return response;
  } catch {
    const cached = await cache.match(request, { ignoreSearch: false });
    if (cached) {
      const headers = new Headers(cached.headers);
      headers.set('X-BT-From-Cache', '1');
      return new Response(cached.body, {
        status: cached.status,
        statusText: cached.statusText,
        headers
      });
    }
    return new Response(JSON.stringify({ error: 'Sin conexión' }), {
      status: 503,
      headers: { 'Content-Type': 'application/json; charset=utf-8' }
    });
  }
}

function networkFirst(request) {
  return networkFirstWithCache(request, API_CACHE, MAX_API_ENTRIES);
}

function networkFirstContent(request) {
  return networkFirstWithCache(request, CONTENT_CACHE, MAX_CONTENT_ENTRIES);
}

async function cacheFirst(request) {
  const cache = await caches.open(SHELL_CACHE);
  const cached = await cache.match(request);
  if (cached) return cached;
  const response = await fetch(request);
  if (response && response.ok) cache.put(request, response.clone()).catch(() => {});
  return response;
}

async function navigationHandler(request) {
  const cache = await caches.open(SHELL_CACHE);
  try {
    const response = await fetch(request);
    if (response && response.ok) cache.put('/', response.clone()).catch(() => {});
    return response;
  } catch {
    const shell = await cache.match('/');
    if (shell) return shell;
    return new Response('Sin conexión', {
      status: 503,
      headers: { 'Content-Type': 'text/plain; charset=utf-8' }
    });
  }
}

self.addEventListener('fetch', (event) => {
  const request = event.request;
  if (request.method !== 'GET') return;

  const url = new URL(request.url);
  if (url.origin !== self.location.origin) return;

  if (url.pathname.startsWith('/api/')) {
    if (isCacheableApi(url.pathname)) event.respondWith(networkFirst(request));
    return;
  }

  if (url.pathname.startsWith('/ejercicios/data/')) {
    event.respondWith(networkFirstContent(request));
    return;
  }

  if (request.mode === 'navigate') {
    event.respondWith(navigationHandler(request));
    return;
  }

  if (
    url.pathname.startsWith('/_app/') ||
    url.pathname.startsWith('/fonts/') ||
    url.pathname.startsWith('/katex/') ||
    PRECACHE.includes(url.pathname)
  ) {
    event.respondWith(cacheFirst(request));
  }
});
