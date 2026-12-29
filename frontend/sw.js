const CACHE = "hs-shell-v280";
const SHELL = [
  "/css/site.css",
  "/js/app.js?v=4",
  "/js/lib/chat-tray.js",
  // "/js/pages/actividades-editor.js",
  "/js/lib/api.js",
  "/js/lib/page-loader.js",
  "/js/lib/auth.js",
  "/js/lib/dev-log.js",
  "/js/lib/error-modal.js",
  "/js/lib/routes.js",
  "/js/lib/antibot.js",
  "/js/lib/homework-store.js",
  "/js/lib/v2-store.js",
  "/js/lib/v2-sheet.js",
  "/js/pages/v2-clases.js",
  "/js/pages/v2-creador.js",
  "/js/pages/v2-marketplace.js",
  "/js/pages/logic-noder.js",
  "/js/lib/eoschool-homework-sheet.js",
  "/js/lib/eoschool-curriculum-treats.js",
  "/js/lib/eoschool-curriculum-api.js",
  "/js/lib/jokes-riddles-1000.json.js",
  // "/app/clases/index.html",
  // "/app/actividades/editor/index.html",
  "/app/v2/clases/index.html",
  "/app/v2/creador/index.html",
  "/app/v2/marketplace/index.html",
  "/app/logic-noder/index.html",
];

// Nested /app/portafolio/ and /app/trabajosemestral/ paths are not files.
// Nginx only falls back for /app/trabajosemestral/; this worker serves both indexes.
function sheetIndex(url) {
  const rules = [
    ["/app/portafolio/", "/app/portafolio/index.html"],
    ["/app/trabajosemestral/", "/app/trabajosemestral/index.html"],
  ];
  for (const [prefix, index] of rules) {
    if (!url.pathname.startsWith(prefix)) continue;
    const rest = url.pathname.slice(prefix.length);
    if (rest === "" || rest === "index.html") return "";
    return index;
  }
  return "";
}

function shellPath(url) {
  const path = url.pathname;
  if (path.startsWith("/api/")) return false;
  if (sheetIndex(url)) return true;
  if (path.startsWith("/js/") || path.startsWith("/css/")) return true;
  // if (path === "/app/clases" || path.startsWith("/app/clases/")) return true;
  // if (path.startsWith("/app/actividades/editor")) return true;
  if (path.startsWith("/app/v2/")) return true;
  if (path.startsWith("/app/logic-noder")) return true;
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
  const index = sheetIndex(url);
  if (index) return caches.match(index);
  // if (url.pathname.startsWith("/app/clases")) return caches.match("/app/clases/index.html");
  // if (url.pathname.startsWith("/app/actividades/editor")) return caches.match("/app/actividades/editor/index.html");
  if (url.pathname.startsWith("/app/v2/clases")) return caches.match("/app/v2/clases/index.html");
  if (url.pathname.startsWith("/app/v2/creador")) return caches.match("/app/v2/creador/index.html");
  if (url.pathname.startsWith("/app/v2/marketplace")) return caches.match("/app/v2/marketplace/index.html");
  return null;
}

self.addEventListener("fetch", (event) => {
  const url = new URL(event.request.url);
  if (url.origin !== self.location.origin || event.request.method !== "GET" || !shellPath(url)) return;
  const index = sheetIndex(url);
  const target = index
    ? new Request(new URL(index, self.location.origin).href, { credentials: "same-origin" })
    : event.request;
  event.respondWith((async () => {
    try {
      const fresh = await fetch(target, { cache: "no-store" });
      if (fresh.ok) {
        const cache = await caches.open(CACHE);
        cache.put(target, fresh.clone());
      }
      return fresh;
    } catch {
      const cached = await fromCache(target, url);
      if (cached) return cached;
      return new Response("", { status: 503, statusText: "offline" });
    }
  })());
});
