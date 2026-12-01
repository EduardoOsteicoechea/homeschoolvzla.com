const CACHE = "hs-shell-v1";
const SHELL = [
  "/css/site.css",
  "/js/app.js",
  "/js/pages/actividades-editor.js",
  "/js/lib/api.js",
  "/js/lib/auth.js",
  "/js/lib/dev-log.js",
  "/js/lib/error-modal.js",
  "/js/lib/routes.js",
  "/js/lib/antibot.js",
  "/js/lib/homework-store.js",
  "/js/lib/eoschool-homework-sheet.js",
  "/js/lib/eoschool-curriculum-treats.js",
  "/js/lib/eoschool-curriculum-api.js",
  "/js/lib/jokes-riddles-1000.json.js",
  "/app/clases/index.html",
  "/app/actividades/editor/index.html",
];

function shellPath(url) {
  const path = url.pathname;
  if (path.startsWith("/api/")) return false;
  if (path.startsWith("/js/") || path.startsWith("/css/")) return true;
  if (path === "/app/clases" || path.startsWith("/app/clases/")) return true;
  if (path.startsWith("/app/actividades/editor")) return true;
  return false;
}

async function warm(cache) {
  await Promise.all(SHELL.map(async (url) => {
    try {
      const response = await fetch(url);
      if (response.ok) await cache.put(url, response);
    } catch {
      /* the next online visit fills this file */
    }
  }));
}

self.addEventListener("install", (event) => {
  event.waitUntil(caches.open(CACHE).then(warm).then(() => self.skipWaiting()));
});

self.addEventListener("activate", (event) => {
  event.waitUntil(caches.keys().then((keys) => Promise.all(
    keys.filter((key) => key !== CACHE).map((key) => caches.delete(key)),
  )).then(() => self.clients.claim()));
});

async function fromCache(request, url) {
  const cached = await caches.match(request);
  if (cached) return cached;
  if (request.mode !== "navigate") return null;
  if (url.pathname.startsWith("/app/clases")) return caches.match("/app/clases/index.html");
  if (url.pathname.startsWith("/app/actividades/editor")) return caches.match("/app/actividades/editor/index.html");
  return null;
}

self.addEventListener("fetch", (event) => {
  const url = new URL(event.request.url);
  if (url.origin !== self.location.origin || event.request.method !== "GET" || !shellPath(url)) return;
  event.respondWith((async () => {
    try {
      const fresh = await fetch(event.request);
      if (fresh.ok) {
        const cache = await caches.open(CACHE);
        cache.put(event.request, fresh.clone());
      }
      return fresh;
    } catch {
      const cached = await fromCache(event.request, url);
      if (cached) return cached;
      return new Response("", { status: 503, statusText: "offline" });
    }
  })());
});
