# The offline page: Retry reloads, and its styles apply

Goal: when a page fails because mwga can't be reached, the offline page that the service worker shows is styled, and its Retry loads the page that failed again, query included. The Android app opens a payment prompt as an Add page URL (`/transactions/new?amount=...&payee=...&id=...`, decision 51); if mwga is down when the prompt is tapped, Retry must bring that filled-in form back, since the prompt is gone once tapped.

Found on an Android emulator with mwga at `http://localhost` (2026-12-25), where the service worker runs. Over `http://10.0.2.2` or another plain-http address that isn't localhost, browsers don't run service workers at all, so the bug only shows on https and localhost.

Out of scope:
- **Caching anything else,** or queueing a write: mwga stays online-only (decision 1).
- **A failed form post:** Retry loads its address again as a GET, so an Add page that failed to save comes back empty, as Home does today. htmx posts (Add, most forms) don't navigate, so they never reach the offline page.
- **The Android app's own "Couldn't reach mwga" screen:** it shows only when no service worker answers, and lives in the app.

## Done when

1. With mwga stopped, loading `/transactions/new?amount=34.62&payee=TRADER+JOE+S&date=2026-12-25&cleared=0&id=<uuid>` in a browser that had loaded mwga before shows the offline page styled: centred text on mwga's light background (dark with a dark system theme), Retry as a navy button.
2. With mwga started again, tapping Retry opens that same Add page with its amount, payee, date and id filled in.
3. A browser that installed the old service worker gets the new page: the new `sw.js` replaces it and caches the new files.
4. `mise run lint`, `mise run check-generated` and `mise run coverage` pass.

## Decisions

| Topic | Decision | Why |
|---|---|---|
| Retry | `<a href="">Retry</a>`, not `href="/"` | The service worker answers under the failed page's address (`location.href` is the Add page URL while the offline page shows), so an empty link loads that address again, query included |
| Styles | Moved from the inline `<style>` to `static/offline.css`, linked as `/static/offline.css` | The `Content-Security-Policy` header (`default-src 'self'`) blocks inline styles, so the page shows unstyled in every browser today. A stylesheet on the same origin passes |
| Serving the stylesheet offline | The service worker caches it with the page, and answers requests for it from its cache | The offline page can't fetch it from a server that's down. The worker only answers navigations today |
| Not a CSP hash | No `'sha256-...'` for the inline style in the header | It ties the header for every page to one file's bytes |
| Cache name | `mwga-v1` becomes `mwga-v2` | A browser updates an installed worker only when `sw.js` changes, and only the new worker's `install` caches the new page. `activate` already deletes other caches |

## Code

- **`internal/web/static/offline.html`:** the `<style>` block goes, replaced by `<link rel="stylesheet" href="/static/offline.css">`; Retry becomes `<a href="">Retry</a>`. Text unchanged.
- **`internal/web/static/offline.css`** (new): the rules from the old `<style>` block, unchanged, the dark `@media` rule included.
- **`internal/web/static/static.go`:** `offline.css` in the `//go:embed` list.
- **`internal/web/static/sw.js`:**

  ```js
  // Kept minimal on purpose: mwga is online-only. Nothing but the offline page and its
  // stylesheet is cached, and no request is ever queued or replayed.
  const CACHE = "mwga-v2";

  self.addEventListener("install", (e) => {
    e.waitUntil(caches.open(CACHE).then((c) => c.addAll(["/static/offline.html", "/static/offline.css"])));
    self.skipWaiting();
  });

  // "activate" unchanged.

  self.addEventListener("fetch", (e) => {
    // The offline page's stylesheet, from the cache: the server may be the thing that's down.
    if (new URL(e.request.url).pathname === "/static/offline.css") {
      e.respondWith(caches.match("/static/offline.css").then((r) => r || fetch(e.request)));
      return;
    }
    if (e.request.mode !== "navigate") return;
    e.respondWith(fetch(e.request).catch(() => caches.match("/static/offline.html")));
  });
  ```

`/static/*` already serves any embedded file without `?v=`, as the worker fetches `/static/offline.html` today.

## Tests

- **`internal/web/web_test.go`:**
  - `GET /static/offline.css` answers 200 with a `text/css` content type;
  - `GET /static/offline.html` holds `href="/static/offline.css"` and `href=""`, and no `<style`;
  - `GET /sw.js` holds `/static/offline.css` and `mwga-v2`.
- **By hand,** Done when 1 to 3, in Chrome or Safari at `http://localhost:8080` (`MWGA_DEV=1 mise run run`): load a page, stop the server, load the Add page URL above, start the server, tap Retry.

## Implementation order

1. `offline.css`, `offline.html`, `static.go`, `sw.js`, with the tests.
2. Docs: `architecture.md` ("Static files": the service worker caches the offline page and its stylesheet), a decision entry with the next number in `docs/decisions.md`, and this spec in `AGENTS.md`'s status line.
