# Phase 1: core ledger and Actual importer

Goal: replace Actual's account registers. Import the full Actual history, show correct balances, and let you add, edit and delete transactions and transfers from an installed iPhone web app. Expose an HTTP API so Apple Shortcuts can add transactions.

Out of scope for Phase 1: budget (Phase 2), rules and reconciliation (Phase 3), reports and phone UX polish (Phase 4). Never planned: envelope budget, schedules, tags, goal templates, bank sync, file import, split transactions, offline writes.

## Done when

1. `mwga import-actual <export.zip>` on your real export prints `0 mismatches`, and the printed balances match Actual's sidebar.
2. From your phone you can add, edit and delete a transaction and a transfer.
3. Pressing Save twice on the new-transaction form creates one row.
4. On your iPhone, Safari's "Add to Home Screen" installs mwga; it opens full screen without Safari's bars and stays logged in after you close it.
5. An Apple Shortcut adds a transaction that then shows in the register.
6. `go test ./...` passes.

## Decisions

| Topic | Decision | Why |
|---|---|---|
| Language | Go 1.27 | Chosen 2026-12-06 |
| HTTP | `net/http` + chi | Mainstream Go stack; chi adds route groups and middleware |
| HTML | templ + htmx 4 (vendored) + Tailwind 4 (standalone CLI). Everything is edited in place: the server renders the changed section and htmx swaps it in | Server-rendered; no client state to get out of sync |
| Database | SQLite via `modernc.org/sqlite` (pure Go) | One file, one binary, no C compiler, runs on a Pi |
| Queries | sqlc | Typed Go from plain SQL |
| Migrations | goose, embedded, run on startup | No separate migrate step to forget |
| Writes | Online only | Every write hits the server; no sync, no merge conflicts |
| Money | `INTEGER` minor units (cents), Go `int64` | Same as Actual; no float rounding |
| Dates | `TEXT` `YYYY-MM-DD` | Sorts correctly, readable in the DB |
| IDs | `TEXT` UUID primary keys; imported rows keep Actual's ids; new rows use UUIDv7 | Import is a straight copy; UUIDv7 sorts by creation time |
| Duplicate protection | The new-transaction form carries its id in a hidden field, generated when the form is rendered. Insert uses that id; a resubmit hits the primary key and redirects to the existing row | Double taps and retries can't duplicate |
| Auth | Single user table, bcrypt passwords, server-side sessions | One household; no OpenID needed |
| Phone app | Installable PWA (manifest + minimal service worker), no offline data | Home-screen app on iPhone without bringing back sync |
| API | JSON under `/api/v1`, bearer tokens only (never the session cookie) | Apple Shortcuts and scripts; cookie-free routes can't be hit by CSRF |
| Serving | Your existing WireGuard + TLS setup terminates HTTPS; the app listens on plain HTTP at `MWGA_ADDR` (default `127.0.0.1:8080`) | iOS requires HTTPS for install, the service worker and `Secure` cookies |

## Setup (one time)

All tool versions are pinned in `mise.toml` (Go, sqlc, templ, Tailwind CLI); nothing else is installed system-wide. goose has no CLI here: migrations are embedded and run on startup.

```sh
brew install mise
echo 'eval "$(mise activate zsh)"' >> ~/.zshrc && exec zsh
mise trust && mise install
```

Tasks: `mise run generate`, `mise run css`, `mise run test`, `mise run run`.

## Layout

```
cmd/mwga/                    subcommands: serve, create-user, create-token, revoke-token, import-actual
internal/db/migrations/      goose SQL files (embedded)
internal/db/queries/         sqlc input
internal/db/gen/             sqlc output (generated, committed)
internal/ledger/             business rules: transfers, balances, category rules
internal/importer/actual/    Actual export importer + balance check
internal/auth/               users, sessions, API tokens
internal/web/                chi router, handlers
internal/web/views/          templ components
internal/web/api/            JSON API handlers + bearer token middleware
internal/web/static/         app.css (built), app.js, manifest.webmanifest, sw.js, offline.html, icons
internal/web/app.css         Tailwind input
sqlc.yaml, mise.toml
```

## Schema

```sql
CREATE TABLE users (
  id            INTEGER PRIMARY KEY,
  username      TEXT NOT NULL UNIQUE,
  password_hash TEXT NOT NULL,
  created_at    TEXT NOT NULL
);

CREATE TABLE sessions (
  token_hash BLOB PRIMARY KEY,          -- sha256 of the cookie token
  user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  expires_at TEXT NOT NULL
);

CREATE TABLE api_tokens (
  id           INTEGER PRIMARY KEY,
  name         TEXT NOT NULL UNIQUE,      -- e.g. "iphone-shortcuts"
  token_hash   BLOB NOT NULL UNIQUE,      -- sha256 of the token
  created_at   TEXT NOT NULL,
  last_used_at TEXT
);

CREATE TABLE accounts (
  id         TEXT PRIMARY KEY,
  name       TEXT NOT NULL UNIQUE COLLATE NOCASE,
  on_budget  INTEGER NOT NULL DEFAULT 1,
  closed     INTEGER NOT NULL DEFAULT 0,
  sort_order REAL NOT NULL
);

CREATE TABLE category_groups (
  id         TEXT PRIMARY KEY,
  name       TEXT NOT NULL UNIQUE COLLATE NOCASE,
  is_income  INTEGER NOT NULL DEFAULT 0,
  hidden     INTEGER NOT NULL DEFAULT 0,
  sort_order REAL NOT NULL
);

CREATE TABLE categories (
  id         TEXT PRIMARY KEY,
  group_id   TEXT NOT NULL REFERENCES category_groups(id),
  name       TEXT NOT NULL COLLATE NOCASE,
  hidden     INTEGER NOT NULL DEFAULT 0,
  sort_order REAL NOT NULL,
  UNIQUE (group_id, name)               -- per group, as in Actual (db/index.ts#L467-L476)
);

CREATE TABLE payees (
  id   TEXT PRIMARY KEY,
  name TEXT NOT NULL UNIQUE COLLATE NOCASE
);

CREATE TABLE transactions (
  id                  TEXT PRIMARY KEY,
  account_id          TEXT NOT NULL REFERENCES accounts(id),
  date                TEXT NOT NULL,
  amount              INTEGER NOT NULL,
  payee_id            TEXT REFERENCES payees(id),
  category_id         TEXT REFERENCES categories(id),
  notes               TEXT NOT NULL DEFAULT '',
  transfer_id         TEXT UNIQUE REFERENCES transactions(id) DEFERRABLE INITIALLY DEFERRED,
  cleared             INTEGER NOT NULL DEFAULT 1,
  reconciled          INTEGER NOT NULL DEFAULT 0,
  is_starting_balance INTEGER NOT NULL DEFAULT 0,
  sort_order          REAL NOT NULL,
  CHECK (transfer_id IS NULL OR payee_id IS NULL)
);
CREATE INDEX transactions_account_date  ON transactions(account_id, date DESC, sort_order DESC);
CREATE INDEX transactions_category_date ON transactions(category_id, date);
```

Connection settings: WAL, `foreign_keys = ON`, `busy_timeout = 5000`, `BEGIN IMMEDIATE` for write transactions.

## Business rules (`internal/ledger`)

1. **Balance:** `SUM(amount)` per account. Cleared balance adds `cleared = 1`. Totals for on-budget, off-budget and all open accounts. Computed on read; nothing stored.
2. **Transfers:** a transfer is two rows whose `transfer_id` points at each other, `payee_id` NULL, amounts negated. Created, updated and deleted together in one DB transaction. Editing one leg copies date, amount (negated) and notes to the other; `cleared` stays per leg. Shown in the register as "Transfer: <other account>".
3. **Category rules** (from Actual's `transfer.ts`): category is forced NULL on off-budget accounts, and on both legs of a transfer between two on-budget or two off-budget accounts. An on-budget to off-budget transfer keeps a category on the on-budget leg. The database enforces the off-budget part with triggers (migration `00003`), and the form hides the Category field for off-budget accounts.
4. **Order:** `date DESC, is_starting_balance, sort_order DESC, id`, same as Actual. New rows get `sort_order` = unix milliseconds.
5. **Amount input:** accept `12.50`, `12,50`, `-12.5`, `1.234,56`. The last `.` or `,` followed by 1-2 digits is the decimal separator; other separators are dropped.
6. **New account:** name, on/off budget, starting balance. A non-zero starting balance creates one transaction with `is_starting_balance = 1`, payee "Starting Balance".

## Pages

| Route | What |
|---|---|
| `GET/POST /login`, `POST /logout` | Username + password; 30-day session cookie (`HttpOnly`, `Secure`, `SameSite=Lax`) |
| `GET /` | Redirect to the first open account |
| `GET /accounts/{id}` | Register: account settings (rename, close, reopen) and the add form as collapsible sections, transactions below, 100 per page, balances in the header |
| `POST /transactions` | Add; re-renders the register with an empty form that keeps the date |
| `GET /transactions/{id}/edit?from=...` | Swaps the row for an inline editor. `from` names the section to re-render after Save, Cancel or Delete: `register:<account>:<page>` or `budget:<month>:<category>` |
| `POST /transactions/{id}`, `POST /transactions/{id}/delete`, `GET /refresh?from=...` | Save, delete, cancel; the server re-renders the `from` section and retargets the swap there (`HX-Retarget`) |
| `GET/POST /accounts/new`, `POST /accounts/{id}`, `/close`, `/reopen` | Create (full page); rename, close, reopen re-render the register |
| `GET /categories` + POSTs | Names save when the field loses focus; hide, move to another group and delete sit under "More"; arrows reorder. Every change re-renders the list. Delete only when unused; otherwise hide |
| `GET /payees` + POSTs | Rename in place; merge by typing the target payee's name; delete when unused |

Navigation is a sidebar: Budget; Settings (Categories, Payees); the open accounts with their balances (kept current with out-of-band updates after transaction changes); and the user with "Log out" at the bottom. On wide screens it is always visible. Phones get a bottom tab bar instead: Accounts (`/accounts`), Budget, Add (`/transactions/new`: pick the account, enter a transaction; after saving it confirms "Added X to Y" and keeps the account and date for the next one) and Settings (`/settings`: categories, payees, the light/dark and hide-amounts toggles, and log out). Changing the account in a form re-renders its fields (`GET /transactions/fields`), so the Category field follows the account's budget status.

The payee field offers existing payees plus "Transfer: <account>" for each other open account. The amount field uses `inputmode="decimal"` (number keypad with a decimal key) with an Expense/Income toggle, because that keypad has no minus key, and the date field `type="date"` (native iOS picker). All authenticated routes sit behind the session middleware and Go's `http.CrossOriginProtection` (CSRF).

## PWA (iPhone)

- `manifest.webmanifest`: `name` "mwga", `short_name`, `start_url: "/"`, `display: "standalone"`, `background_color`, `theme_color`, icons 192 and 512 px.
- In every page `<head>`: the manifest link, `<link rel="apple-touch-icon" href="/static/icon-180.png">`, `<meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover">`. The layout pads with `env(safe-area-inset-*)` so nothing sits under the notch or home bar.
- `sw.js`, kept minimal on purpose:
  - Precache only `offline.html` (it has inline styles, so it needs nothing else).
  - Every other request goes to the network. Pages and API responses are never cached, and writes are never queued.
  - If a page load fails, show `offline.html` ("No connection to mwga. Retry.").
  - Cache name includes a version; bump it when static files change.
- Login: the session cookie is set by the server (`HttpOnly`). iOS's 7-day limit applies to storage written by scripts, not to these cookies. An installed web app has its own cookie store, separate from Safari, so you log in once inside it.
- Icons: placeholder solid-color PNGs (180, 192, 512) until you have a real one.
- HTTPS: terminated by your existing WireGuard + TLS proxy. The proxy must forward the original `Host` header, which Go's CSRF check compares with `Origin` when a browser doesn't send `Sec-Fetch-Site`. For local development on `http://localhost`, `MWGA_DEV=1` drops the `Secure` cookie flag.

## HTTP API

Auth: `Authorization: Bearer <token>`. Create a token with `mwga create-token <name>`, which prints it once (`mwga_` + 32 random bytes, base64url), and revoke it with `mwga revoke-token <name>`. Only the sha256 hash is stored, and `last_used_at` is updated on each use. API routes accept only bearer tokens and ignore the session cookie.

| Method and path | What |
|---|---|
| `POST /api/v1/transactions` | Create one transaction |
| `GET /api/v1/accounts` | Open accounts: `[{id, name, on_budget, balance}]`; all API amounts are JSON numbers with two decimals, e.g. `-12.50` |
| `GET /api/v1/categories` | `[{id, name, group, hidden}]`, for pick lists in Shortcuts; `?visible=true` leaves out hidden categories and those in hidden groups |
| `GET /api/v1/payees` | `[{id, name}]` |

`POST /api/v1/transactions` request:

```json
{
  "account": "Checking",
  "amount": -12.50,
  "payee": "Coffee Shop",
  "category": "Restaurants",
  "date": "2026-12-06",
  "notes": "",
  "cleared": true,
  "id": "0193a1b2-..."
}
```

- Required: `account` (id or name, case-insensitive) and `amount` (JSON number or string, parsed with business rule 5; negative = money out).
- Optional:
  - `payee`: name; created if it doesn't exist.
  - `category`: id or name. A name that matches more than one category returns 422 with the matching ids.
  - `date`: defaults to today in the server's time zone.
  - `notes`: free text.
  - `cleared`: defaults to true.
  - `id`: UUID, for retries.
- Same ledger rules as the web form: off-budget accounts get no category. Transfers are not available through the API in Phase 1. Once Phase 3 rules exist, they run on API-created transactions too.
- Responses:
  - 201: the created transaction `{id, account, date, amount, payee, category, notes, cleared}`.
  - 200: same body when `id` already exists, so retrying is safe.
  - 401: missing or invalid token.
  - 400: malformed JSON.
  - 422: `{"error": "...", "field": "..."}`.

Apple Shortcuts recipe: "Get Contents of URL", method POST, header `Authorization: Bearer <token>`, request body JSON with the fields above, then "Show Result". curl equivalent:

```sh
curl -X POST https://<host>/api/v1/transactions \
  -H "Authorization: Bearer $MWGA_TOKEN" -H "Content-Type: application/json" \
  -d '{"account":"Checking","amount":-12.50,"payee":"Coffee Shop","category":"Restaurants"}'
```

## Importer (`mwga import-actual <export.zip>`)

1. Refuse to run unless the mwga database has no accounts.
2. Extract `db.sqlite` from the zip (at the root or in one subfolder) to a temp dir; open it read-only.
3. Abort if any alive split exists (`isParent = 1 AND tombstone = 0`), printing the count. You don't use splits; this catches old ones.
4. Copy alive rows (`tombstone = 0`):
   - `accounts`: `offbudget` -> `on_budget = NOT offbudget`; keep `closed`, `sort_order`.
   - `category_groups`, `categories` (`cat_group` -> `group_id`).
   - `payees` where `transfer_acct IS NULL`. Case-insensitive duplicate names are merged into the first, and each merge is printed.
   - Abort if two alive accounts, two alive groups, or two alive categories in the same group share a name (case-insensitive), printing them so you can fix them in Actual first. Actual checks names only on the device that creates them, so sync can leave duplicates.
5. Copy transactions using Actual's own view logic (`v_transactions_internal` / `_alive` / `v_transactions` in `packages/loot-core/src/server/aql/schema/index.ts#L388-L434`):
   ```sql
   SELECT t.id, t.acct, t.date, IFNULL(t.amount, 0), pm.targetId, cm.transferId, t.notes,
          t.transferred_id, t.cleared, t.reconciled, t.starting_balance_flag, t.sort_order
   FROM transactions t
   LEFT JOIN payee_mapping pm ON pm.id = t.description
   LEFT JOIN category_mapping cm ON cm.id = t.category
   JOIN accounts a ON a.id = t.acct AND a.tombstone = 0
   WHERE t.date IS NOT NULL AND IFNULL(t.tombstone, 0) = 0 AND t.isChild = 0
   ```
   - `date` 20261205 -> `2026-12-05`; `notes` NULL -> `''`; payee or category pointing at a dead row -> NULL.
   - If the payee is a transfer payee (`payees.transfer_acct` set) and `transferred_id` points at an imported row: `payee_id = NULL`, keep `transfer_id`. Otherwise drop `transferred_id` and print the row id.
6. Everything in one write transaction; any error rolls back the whole import.
7. Balance check: for every account, compare `SUM(amount)` and cleared `SUM(amount)` between Actual's rows (step 5 filter) and mwga. Print a table (account, Actual balance, mwga balance) and `N mismatches`. Exit 1 if N > 0.

Entity notes, rules (Phase 3) and `reflect_budgets` (Phase 2) are not imported yet.

## Tests

- `internal/ledger`: transfer create/update/delete keeps both legs consistent; category rules; amount parsing table test.
- `internal/importer/actual`: a fixture `db.sqlite` built in the test with a tombstoned row, a merged payee, a deleted-and-mapped category, a transfer pair and an off-budget account; assert row counts, mappings and a zero-mismatch check.
- `internal/web`: posting the same new-transaction form twice creates one row.
- `internal/web/api`: 401 without or with a revoked token; 201 then 200 for the same `id`; 422 for an unknown account and for an ambiguous category name; a session cookie alone gets 401.

## Implementation order

1. `go mod init`, sqlc config, first migration.
2. DB open + migrations on startup; `create-user`; login/logout + session middleware.
3. Ledger rules + tests.
4. Importer + balance check + tests. Run it on your export.
5. Pages: accounts, register with add/edit/delete and transfers, categories, payees, all edited in place.
6. PWA: manifest, icons, service worker, offline page, safe-area layout.
7. API: tokens (`create-token`, `revoke-token`), bearer middleware, endpoints + tests.
8. Put it behind your WireGuard + TLS proxy, install on your iPhone, build the Shortcut.
