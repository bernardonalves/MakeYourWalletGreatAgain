// Kept minimal on purpose: mwga is online-only. Nothing but the offline page and its
// stylesheet is cached, and no request is ever queued or replayed.
const CACHE = "mwga-v2";

self.addEventListener("install", (e) => {
  e.waitUntil(caches.open(CACHE).then((c) => c.addAll(["/static/offline.html", "/static/offline.css"])));
  self.skipWaiting();
});

self.addEventListener("activate", (e) => {
  e.waitUntil(
    caches.keys().then((keys) => Promise.all(keys.filter((k) => k !== CACHE).map((k) => caches.delete(k))))
  );
  self.clients.claim();
});

self.addEventListener("fetch", (e) => {
  // The offline page's stylesheet, from the cache: the server may be the thing that's down.
  if (new URL(e.request.url).pathname === "/static/offline.css") {
    e.respondWith(caches.match("/static/offline.css").then((r) => r || fetch(e.request)));
    return;
  }
  if (e.request.mode !== "navigate") return;
  e.respondWith(fetch(e.request).catch(() => caches.match("/static/offline.html")));
});
