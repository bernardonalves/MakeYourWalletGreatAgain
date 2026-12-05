# Actual Budget feature catalog

- Researched 2026-12-05 against `actualbudget/actual` master at commit `fe34284882eb7a5e6255df87e246ddc3fbac8598` (packages version 26.12.0).
- Sources: Actual's own docs (`packages/docs`, published at https://actualbudget.org/docs) and its source code. Every section links to files pinned to that commit. Where docs and code disagreed, the code was trusted and the discrepancy is noted.
- "Inferred from code" means read from the code, not observed at runtime.
- **Effort:** S = under a day, M = a few days, L = a week or more, for one developer rebuilding it server-first.
- **Runs in:** where the logic lives today. "client" means it runs on every device (loot-core in a browser worker, Electron, or the Node API) and would move to the server in a rebuild.

## Key findings for a server-first rebuild

1. Actual's sync-server has no budget, report, rule or schedule logic. It relays CRDT messages, stores budget files, handles auth and API keys, and proxies bank APIs. Every feature in this catalog runs on each device.
2. Duplicated or missing transactions come from client-side writers with no server-side uniqueness: bank sync, schedule auto-posting, transfer counterparts, rule-driven splits, same-name payees and categories. Reset sync, file re-upload and browser storage eviction add more ways to lose data. Full list with code links: "Why duplicates/deletions can happen" in the sync section.
3. The fix in a rebuild: run bank sync and schedule posting only on the server (cron), run each import inside one DB transaction, and add `UNIQUE(account_id, imported_id)`. The dedupe algorithm itself is worth porting as-is: exact `imported_id` match in the same account, else same amount within +/-7 days, preferring the same payee.
4. Not needed server-first: CRDT sync, end-to-end encryption (incompatible with computing budgets on the server; use TLS and disk encryption), the Electron app, the spreadsheet engine (replace with SQL queries), ActualQL (use SQL), plugins and the CORS proxy.
5. Migration path: Actual's export is a zip containing `db.sqlite` + `metadata.json`. Read that SQLite file once and map the tables. Schema summaries are in "Budget-related schema summary", "Transaction data model" and "Data model (local SQLite)".

## Suggested triage (a starting point, not a decision)

**Core: enough to replace Actual day to day**
- Accounts: on/off-budget, starting balance, close, reconciliation
- Transactions: manual entry, splits, transfers, notes, search and filters
- Categories, category groups, payees (auto-create, merge)
- Envelope budget: To Budget, carryover, overspending, move money, hold for next month, bulk actions
- File import (OFX/QFX/CSV) with dedupe; one-time import from an Actual export
- Rules (conditions, set actions, stages) and category learning
- Schedules, with auto-posting on the server
- Reports: net worth, cash flow, spending

**Later**
- Bank sync: one provider for your region first. GoCardless is closed to new sign-ups.
- Goal templates, tags, saved filters, bulk edit, merge duplicates
- Custom reports, summary and calendar cards, dashboard layout
- Tracking budget type (only if you use it), undo, API keys, multi-user, multi-currency

**Skip**
- CRDT sync, E2E encryption, Electron app, plugins, CORS proxy
- Experimental reports: Sankey, Monte Carlo, balance forecast, formula card
- ActualQL, community scripts, YNAB importers

## Feature index

### Budgeting core

| Feature | Status | Runs in | Effort |
|---|---|---|---|
| On/off-budget accounts | stable | client | S |
| Account creation + starting balance | stable | client | S |
| Close / reopen / delete account | stable | client | S |
| Account ordering + account groups | backend stable, UI behind `newSidebarUI` | client | S |
| Balances: cleared / uncleared / reconciled | stable | client | S |
| Reconciliation flow | stable | client | M |
| Credit cards | stable, docs-only workflow | n/a | S |
| Joint accounts | stable, docs-only workflow | n/a | S |
| Spreadsheet / sheet engine | stable | client | M (replace, don't port) |
| Budget month range | stable | client | S |
| Envelope vs tracking types + switching | stable | client | M |
| Envelope To Budget / available funds | stable | client | M |
| Envelope carryover / overspending | stable | client | S |
| Hold for next month | stable | client | S |
| Income auto hold | stable | client | S |
| Moving money / cover / fund goal | stable | client | S |
| Bulk actions (copy last month, averages, zero, copy to year end) | stable | client | S |
| Tracking budget mechanics | stable | client | S |
| Income categories | stable | client | S |
| Categories / groups CRUD, hide, order | stable | client | M |
| Delete or merge category with transfer | stable | client | S |
| Notes (month, category, group, account) | stable | client | S |
| Goal template syntax + storage | experimental (`goalTemplatesEnabled`) | client | M |
| Goal template engine (priorities, limits, remainder) | experimental (`goalTemplatesEnabled`) | client | L |
| Schedule template forecast | experimental (`goalTemplatesEnabled`) | client | L |
| Goal indicators / `#goal` | experimental (`goalTemplatesEnabled`) | both | S |
| Budget automations UI | experimental (`goalTemplatesUIEnabled`) | both | L |
| End-of-month cleanup | experimental (`goalTemplatesEnabled`), envelope only | client | M |
| Multi-currency | experimental (`currency`), display only | client | S display / L real |
| Returns and reimbursements | stable, docs-only workflow | n/a | S |
| Rule templating / formula mode | `actionTemplating` deprecated, `formulaMode` experimental | client | M |
| Mobile calculator / arithmetic input | experimental (`mobileCalculator`) | client | S |

### Transactions and automation

| Feature | Status | Runs in | Effort |
|---|---|---|---|
| Transaction data model | stable | client | M |
| Manual entry | stable | client | M |
| Split transactions | stable | client | M |
| Transfers | stable | client | M |
| Notes and `#tags` | stable | client | S |
| Bulk edit, duplicate, delete | stable | client | S |
| Merge duplicates | stable | client | S |
| Search, filters, saved filters | stable | client | M |
| Running balance, sorting | stable | client | S |
| Payee auto-creation, favorites | stable | client | S |
| Payee merge, rename rules | stable | client | S |
| Payee locations | stable (mobile only) | client | S |
| Rule conditions | stable | client | M |
| Rule actions (incl. split, delete) | stable | client | M |
| Rule formulas / handlebars templates | experimental `formulaMode` / `actionTemplating` (deprecated) | client | M |
| Rule stages, ranking, triggers | stable | client | S |
| Category learning | stable | client | S |
| Schedule model and recurrence | stable | client | M |
| Schedule matching, status, previews | stable | client | M |
| Schedule auto-posting | stable | client | M |
| Schedule discovery and shortcuts | stable | client | S/M |
| File import parsing | stable | client | M |
| Import dedupe algorithm | stable | client | M |
| Bank sync architecture and linking | stable | both | L |
| Bank sync triggers (manual, interval) | stable | client | S |
| Bank sync options, pending | stable | client | S |
| GoCardless | deprecated (closed to new sign-ups) | both | L |
| SimpleFIN | stable | both | M |
| Pluggy.ai | stable | both | M |
| Enable Banking | stable | both | L |
| Akahu | stable | both | M |
| Migration: YNAB4 / nYNAB / Actual export | stable | client | M / M / S |

### Reports, API and UX

| Feature | Status | Runs in | Effort |
|---|---|---|---|
| Report data pipeline (shared) | stable | client | M |
| Reports dashboard (multiple dashboards, grid, import/export) | stable | client | M |
| Net worth | stable | client | M |
| Cash flow | stable | client | S |
| Spending analysis | stable | client | M |
| Custom reports | stable | client | L |
| Summary card | stable | client | S |
| Calendar card | stable | client | S |
| Text (markdown) widget | stable | client | S |
| Crossover point | stable | client | M |
| Age of Money | stable | client | S |
| Formula card | experimental (`formulaMode`) | client | L |
| Sankey | experimental (`sankeyReport`) | client | L |
| Balance forecast | experimental (`balanceForecastReport`) | client | L |
| Budget analysis | experimental (`budgetAnalysisReport`) | client | M |
| Monte Carlo | experimental (`monteCarloReport`) | client | L |
| `@actual-app/api` | stable (browser build experimental) | client (embeds the engine) | M |
| ActualQL | stable | client | L (better not to clone) |
| CLI (`@actual-app/cli`) | stable | client (embeds the API) | M |
| API keys | stable | sync-server | S |
| Community scripts / console helpers | community | client | S |
| Settings scopes + experimental toggles | stable | client | S |
| Formatting (number, date, first day of week) | stable | client | S |
| Currency | experimental (`currency`) | client | S |
| Language | stable | client | M |
| Themes / custom themes | stable | client | S-M |
| Sidebar settings | stable | client | S |
| Redesigned sidebar | experimental (`newSidebarUI`) | client | M |
| Budget type switch | stable | client | S |
| Security / data / troubleshooting settings | stable | client | S |
| Notifications (news feed) | stable | client | S |
| Keyboard shortcuts + command palette | stable | client | M |
| Undo/redo | stable | client | M |
| Privacy mode | stable | client | S |
| Mobile UI | stable | client | L |
| Plugins | hidden, not user-facing | client | S (skip) |

### Sync, data model and platform

| Topic | Status | Runs in | Effort (server-first) |
|---|---|---|---|
| CRDT sync | stable | both | unnecessary |
| Budget files (multi-budget, local/remote) | stable | both | S-M |
| End-to-end encryption | stable | client crypto, server stores key metadata | unnecessary (L if kept) |
| Auth: password / header / OpenID | stable | sync-server | S / S / M |
| Multi-user roles and per-budget access | stable (UI only with OpenID login) | sync-server | M |
| Budget-scoped API keys | stable (new in 26.12.0) | sync-server | S |
| Server secrets store (bank-sync credentials) | stable | sync-server | S |
| CORS proxy for plugins | off by default | sync-server | unnecessary |
| Backups / restore / export | stable (automatic backups only in Electron) | client | S |
| Deployment / config (Docker, npm, env) | stable | sync-server | S |
| Web / PWA client | stable | client | M |
| Electron desktop | stable | client | unnecessary |
| Native mobile app (Capacitor) | beta (TestFlight / Play testing) | client | L |

---

## Budgeting core

Scope note: every piece of budgeting logic below lives in `packages/loot-core/src/server/**`, which is NOT the sync-server. In the web app it runs inside a browser (Shared)Web Worker over a local SQLite file; on desktop it runs in Electron; the `@actual-app/api` package runs it in Node. `packages/sync-server` has zero budget code (no reads of `zero_budgets`, `goal_def`, `budgetType`); it only relays encrypted CRDT messages and bank-sync calls. So "client (loot-core)" below means "runs on each device" and is a candidate to move server-side. All amounts are integers in minor units (x100, see `amountToInteger` default `decimalPlaces = 2`), stored in SQLite and synced column-by-column via CRDT.

### Accounts: on-budget vs off-budget

- **Status:** stable
- **What:** Each account is either on-budget (feeds the budget, transactions take categories) or off-budget (tracking only: investments, mortgage, assets).
- **How it works:**
  - `accounts.offbudget INTEGER DEFAULT 0` (plus `closed`, `sort_order`, `tombstone`, `last_reconciled`, `account_group_id`). No account "type" column (added then dropped in migrations 1686139660866/1688841238000).
  - Budget spend cells only sum transactions whose account has `offbudget = 0` (`sum-amount` SQL in `base.ts`). Categorized rows in off-budget accounts are ignored by the budget.
  - Transfer categorization rule (`transfer.ts clearCategory`): if both sides have the same `offbudget` value the category is forced to NULL on both legs; on-budget -> off-budget transfers keep a category (they are budget spending/income).
  - "Uncategorized" warning = on-budget, `category IS NULL`, and payee is not a transfer to another on-budget account (`queries/index.ts uncategorizedTransactions`).
  - The UI cannot flip on/off-budget after creation (`account-update` only accepts `name`, `last_reconciled`, `account_group_id`). The external API `api/account-update` can change `offbudget`; `base.ts handleAccountChange` then recomputes every affected `sum-amount` cell.
- **Runs in:** client (loot-core) - `server/accounts/app.ts`, `server/transactions/transfer.ts`, `server/budget/base.ts`.
- **Rebuild effort:** S - one boolean plus a filter in the spend query and the transfer-category rule.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/accounts/index.md, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/accounts/app.ts#L95-L111, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/transactions/transfer.ts#L23-L45, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/budget/base.ts#L173-L220

### Account creation and starting balance

- **Status:** stable
- **What:** Create a local account with a name, on/off-budget flag and an opening balance.
- **How it works:**
  - `createAccount` inserts the account, then a transfer payee (`payees.transfer_acct = account.id`, empty name) used for transfers into this account.
  - Non-zero balance -> one transaction dated today, `cleared = 1`, `starting_balance_flag = 1`, payee "Starting Balance" (created/reused), category = income category named "starting balances" (case-insensitive), else the first income category; category NULL for off-budget accounts.
  - Consequence: an on-budget opening balance is budget income and lands in "To Budget"; a negative credit-card opening balance reduces To Budget (docs for carrying debt recommend recategorizing it to an expense "debt" category with rollover).
  - New budget files are seeded from `default-db.sqlite`: groups "Usual Expenses" (Food, Bills, Bills (Flexible), ...), "Investments and Savings" (Savings), "Income" (Income, Starting Balances).
- **Runs in:** client (loot-core) - `server/accounts/app.ts`, `server/accounts/payees.ts`.
- **Rebuild effort:** S - insert account + payee + one flagged transaction.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/accounts/app.ts#L557-L594, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/accounts/payees.ts#L18-L36

### Closing, reopening and deleting accounts

- **Status:** stable
- **What:** Close an account (optionally moving its balance elsewhere), reopen it later, or force-delete it.
- **How it works:**
  - Close always first unlinks bank sync (not undoable, it calls the provider), then inside `withUndo`:
    - 0 transactions -> account is tombstoned (deleted), not closed.
    - `forced` -> every transaction is tombstoned, transfer counterparts get `payee = NULL, transfer_id = NULL`, account and its transfer payee deleted. Code comment admits a concurrent device can add rows that escape the delete.
    - Otherwise: balance must be 0 or `transferAccountId` required (and must differ from itself); sets `closed = 1`; if balance != 0 adds a transfer of `-balance` dated today, notes "Closing account", optional `categoryId` (needed when moving on-budget money off-budget).
  - Reopen: `closed = 0`. Closed accounts still count in budget spend (no `closed` filter in `sum-amount`) but are excluded from on/off-budget sidebar totals.
- **Runs in:** client (loot-core) - `server/accounts/app.ts`.
- **Rebuild effort:** S - three branches; server-side makes the forced delete atomic.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/accounts/index.md#closing-or-deleting-an-account, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/accounts/app.ts#L596-L710

### Account ordering and account groups

- **Status:** backend stable; UI experimental (`newSidebarUI`)
- **What:** Drag to reorder accounts; group accounts under named headings ("Checking", "Retirement") with per-group balances.
- **How it works:**
  - Table `account_groups(id, name, sort_order REAL, tombstone)` and `accounts.account_group_id` (migration 1787013118115). Group names unique case-insensitively.
  - Ordering everywhere (accounts, groups, categories) uses float `sort_order` with `SORT_INCREMENT = 16384`; insert between neighbours = midpoint; if the gap <= 2, following items are re-spaced (`shoveSortOrders`). Accounts are ordered within their partition (on-budget / off-budget / closed).
  - Deleting a group nulls `account_group_id` on members then tombstones the group; code notes a concurrent CRDT write can resurrect a dangling ref, so readers treat unknown groups as ungrouped.
  - Groups are display-only: a group spanning on- and off-budget accounts shows in both sections; balance = `sum(amount)` filtered by group, offbudget, not closed.
- **Runs in:** client (loot-core) - `server/account-groups/app.ts`, `server/db/index.ts`, `server/db/sort.ts`; balances in `desktop-client/src/spreadsheet/bindings.ts`.
- **Rebuild effort:** S - CRUD plus an ordering column.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/experimental/redesigned-sidebar.md, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/account-groups/app.ts, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/db/index.ts#L775-L891, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/db/sort.ts

### Account balances: cleared, uncleared, reconciled

- **Status:** stable
- **What:** Each account shows a balance, split into cleared and uncleared totals; sidebar shows on-budget, off-budget, closed and all-account totals.
- **How it works:**
  - Columns `transactions.cleared INTEGER DEFAULT 1`, `pending`, `reconciled INTEGER DEFAULT 0` (migrations 1582384163573, 1697046240000).
  - Balances are not stored; they are AQL "query cells": `balance = SUM(amount) WHERE account = X` with `splits: 'none'` (parent rows only), `balanceCleared` adds `cleared = true`, `balanceUncleared` adds `cleared = false`. Sidebar totals filter `account.offbudget` and `account.closed`.
  - These query cells live in the same spreadsheet engine as the budget and are re-run whenever a CRDT message touches a table they depend on (`triggerDatabaseChanges`).
- **Runs in:** client - query definitions in `desktop-client/src/spreadsheet/bindings.ts`, executed by loot-core `server/spreadsheet/spreadsheet.ts`.
- **Rebuild effort:** S - three SUM queries (index on account, cleared).
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/spreadsheet/bindings.ts#L23-L104, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/spreadsheet/spreadsheet.ts#L514-L534

### Reconciliation flow

- **Status:** stable
- **What:** Enter the bank statement balance, tick transactions cleared until the difference is 0, then lock them; optionally create an adjustment transaction.
- **How it works:**
  - Default target = current cleared balance (or "Use last synced total" from bank sync `balance_current`). Difference = `target - SUM(cleared)`.
  - "Lock transactions" (`finishReconciliation`): only if difference == 0, every `cleared = 1 AND reconciled = 0` row of the account is set `reconciled = 1` via `transactions-batch-update`; then `accounts.last_reconciled = Date.now()` (string, ms).
  - Unlock = set `reconciled = 0` on one row (stays cleared). Editing a locked row only shows a confirm dialog; nothing server-side blocks edits of reconciled rows.
  - "Create reconciliation transaction": builds a temp transaction (amount = diff, today, cleared, notes "Reconciliation balance adjustment", no category), runs it through `rules-run`, then inserts. On an on-budget account it is uncategorized unless a rule categorizes it.
- **Runs in:** client (desktop-client) - `desktop-client/src/accounts/reconciliation.ts` and `components/accounts/Account.tsx`; persistence via loot-core batch update.
- **Rebuild effort:** M - simple math, but needs a UI mode and server-side lock enforcement Actual lacks.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/accounts/reconciliation.md, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/accounts/reconciliation.ts#L19-L125, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/accounts/Account.tsx#L1155-L1226

### Credit card handling

- **Status:** stable (documented workflow, no dedicated code)
- **What:** Credit cards are ordinary on-budget accounts with negative balances; two documented strategies: "paying in full" and "carrying debt".
- **How it works:**
  - No credit-card account type and no YNAB-style auto "payment" category. Purchases are categorized to normal expense categories (spend comes out of that envelope immediately). Payments are on-budget -> on-budget transfers, forced uncategorized, so they do not touch the budget.
  - Carrying debt: create an expense category per card (e.g. "Citi Card Debt") with "Rollover overspending" on, categorize the card's opening balance to it (negative balance carries month to month instead of hitting To Budget), budget the minimum payment there each month.
  - Docs warn: keep cards on-budget; off-budget cannot be switched back (see on/off-budget entry for the actual code constraint).
- **Runs in:** n/a (pure user workflow on top of envelope engine).
- **Rebuild effort:** S - nothing to build beyond rollover; a YNAB-style payment category would be M.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/budgeting/credit-cards/index.md, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/budgeting/credit-cards/carrying-debt.md, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/budgeting/credit-cards/paying-in-full.md

### Joint accounts

- **Status:** stable (documented workflow, no dedicated code)
- **What:** Strategies for couples: one shared budget file used by both, or tracking a joint account inside a personal budget.
- **How it works:** Shared file = multi-user sync of one budget (sync lane). Personal file: joint account on-budget, a "Shared expenses" category group; partner deposits either categorized to an income category ("Partner contribution") or split directly into the shared expense categories (treated like returns). Manual invariant: shared-group balance should equal joint account balance; no enforcement in code.
- **Runs in:** n/a.
- **Rebuild effort:** S - nothing beyond multi-user access to one budget.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/budgeting/joint-accounts.md

### Budget engine: spreadsheet / sheet cells

- **Status:** stable
- **What:** Internal reactive "spreadsheet" that computes every budget number (per category per month) and account totals, pushes changes to the UI, and caches results.
- **How it works:**
  - One sheet per month named `budgetYYYYMM`; cells addressed `budget202601!leftover-<catId>`. Static cells hold inputs (`budget-*`, `carryover-*`, `goal-*`, `long-goal-*`, `buffered`); dynamic cells have `dependencies` + a synchronous `run()`; query cells wrap an AQL query.
  - Dependency graph with topological sort; writes inside `startTransaction/endTransaction` are batched, dirty cells recomputed in topo order, a `change` event lists recomputed names (UI subscribes via `get-cell` RPC).
  - Inputs come from DB rows: on load `loadUserBudgets` copies `zero_budgets`/`reflect_budgets` and `zero_budget_months` into static cells. Every applied CRDT message (local or remote) calls `triggerBudgetChanges(old, new)`: transaction changes on date/acct/amount/category/tombstone/isParent recompute `sum-amount-<cat>` for the affected month(s); category/group create/delete/move rewire dependencies; budget row changes set static cells.
  - Computed values are persisted to `kvcache(key, value)` with a random token in `kvcache_key` in both DB and cache DB to detect a dirty cache; desktop stores the cache in a separate `cache.sqlite`. Cold build seeds all `sum-amount` cells with one grouped query (`GROUP BY category, date/100`).
  - Rebuild note: this whole layer exists because each device must compute locally. Server-side it can be replaced by SQL aggregation per (month, category) plus an in-process month-by-month fold for carryover.
- **Runs in:** client (loot-core) - `server/sheet.ts`, `server/spreadsheet/spreadsheet.ts`, `server/spreadsheet/graph-data-structure.ts`, `server/budget/base.ts`, `server/sync/index.ts`.
- **Rebuild effort:** M - do not port the engine; replace with SQL + a carryover fold and cache invalidation on writes.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/sheet.ts#L111-L271, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/spreadsheet/spreadsheet.ts#L118-L230, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/budget/base.ts#L102-L349, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/sync/index.ts#L561-L580

### Budget month range

- **Status:** stable
- **What:** Which months exist in the budget view.
- **How it works:** Months run from 3 months before the earliest transaction (or current month) to `max(current + 12, latestMonthWithNonZeroBudget + 3)`, hard-capped at current + 60. The set only grows while open (`meta.createdMonths`). Months are strict calendar months (no custom month start day). Spend for month M = transactions with `date` in that calendar month.
- **Runs in:** client (loot-core) - `server/budget/base.ts getBudgetRange/createAllBudgets`.
- **Rebuild effort:** S - compute on read; no need to materialize months.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/budget/base.ts#L15-L79, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/budget/base.ts#L468-L503

### Budget types: envelope vs tracking (switching)

- **Status:** stable
- **What:** Per-file choice between envelope (default, zero-based, rollover) and tracking (traditional plan vs actual, no automatic rollover).
- **How it works:**
  - Synced pref row `preferences(id='budgetType')` = `envelope` | `tracking` (migration 1745425408000 renamed legacy `rollover`/`report`).
  - Amounts are stored separately per type: envelope in `zero_budgets`, tracking in `reflect_budgets` (same columns: `id`, `month INTEGER YYYYMM`, `category`, `amount`, `carryover`, `goal`, `long_goal`). `zero_budget_months(id 'YYYY-MM', buffered)` is envelope only. Switching type keeps both datasets; switching back restores the old numbers.
  - Switch (`setType`): deletes every `budget*` cell, clears `kvcache`, reloads inputs from the other table, rebuilds all months. Triggered when the pref arrives via sync, so a remote device switching type rebuilds the local sheet.
- **Runs in:** client (loot-core) - `server/budget/base.ts setType`, `server/budget/actions.ts getBudgetTable`.
- **Rebuild effort:** M - two calculators sharing storage shape; drop tracking to save time.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/getting-started/tracking-budget.md, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/budget/base.ts#L505-L534, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/migrations/1632571489012_remove_cache.js

### Envelope: To Budget / Available funds

- **Status:** stable
- **What:** The month header: Available funds, Overspent in previous month, Budgeted, For next month, To Budget.
- **How it works:** (cells per month M, P = previous month; envelope `createSummary`)
  - `total-income` = sum of `sum-amount` of categories in THE income group (only `groups.filter(is_income)[0]` is used).
  - `from-last-month` = `P.to-budget + P.buffered-selected`.
  - `available-funds` = `total-income + from-last-month`.
  - `last-month-overspent` = sum over expense categories of `min(0, P.leftover)` where `P.carryover` is false (negative, so it subtracts).
  - `total-budgeted` = `-(sum of budget-* over all expense groups)` including hidden categories and hidden groups.
  - `buffered-selected` = manual `buffered` if non-zero else `buffered-auto` (auto hold, see below).
  - `to-budget` = `available-funds + last-month-overspent + total-budgeted - buffered-selected`.
  - Consequences for a rebuild: To Budget is derived from categorized income, not from account balances, so uncategorized on-budget transactions or uncategorized on->off-budget transfers silently desync the two. Budgeting in a future month never lowers the current month's To Budget (it only flows forward), so the current month can look positive while a later month is negative.
  - Also exposed: `total-spent`, `total-leftover` (sum of category balances).
- **Runs in:** client (loot-core) - `server/budget/envelope.ts createSummary`.
- **Rebuild effort:** M - formula is short, but must be computed as a forward fold over months with correct edge cases and tests.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/budgeting/index.md#how-money-rolls-over, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/budget/envelope.ts#L98-L226

### Envelope: category balance, carryover and overspending

- **Status:** stable
- **What:** Each expense category shows Budgeted, Spent, Balance; positive balance rolls into next month, overspending is either taken from next month's To Budget (default, red) or kept in the category ("Rollover overspending").
- **How it works:**
  - `sum-amount-<cat>` = `SUM(amount)` of alive, non-parent transactions in the month whose (mapped) category = cat and account `offbudget = 0`. Spending is negative, refunds positive.
  - `leftover = budget + sum-amount + (P.carryover ? P.leftover : P.leftover-pos)`, `leftover-pos = max(0, leftover)`. So positive balance always carries; negative carries only if the previous month's `carryover` flag is set, otherwise it is zeroed in the category and charged to next month's `last-month-overspent`.
  - Flag storage: `zero_budgets.carryover` per (month, category). "Rollover overspending" calls `budget/set-carryover` which writes the flag for every month from the chosen month to the last currently created month. No code propagates it to months created later, so the flag silently stops once the budget horizon extends past that point (docs say "for all future months").
  - Group rows = sums of member cells; hidden categories still count.
- **Runs in:** client (loot-core) - `server/budget/envelope.ts`, `server/budget/base.ts`, `server/budget/actions.ts setCategoryCarryover`.
- **Rebuild effort:** S - two formulas plus a per-(month,category) flag; consider storing rollover as a category property instead.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/budgeting/index.md#overspending, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/budget/envelope.ts#L33-L74, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/budget/actions.ts#L829-L846

### Hold for next month (buffer)

- **Status:** stable
- **What:** Remove money from this month's To Budget and make it appear in next month's ("month ahead" strategy); reset it to release it.
- **How it works:**
  - `zero_budget_months.buffered` per month. `holdForNextMonth(month, amount)` only acts if `to-budget > 0`; new buffered = `buffered + clamp(amount, -buffered, max(toBudget, 0))` (never negative, never more than available). Holding again adds to the existing hold.
  - Effect: subtracts from M's `to-budget`, added back in M+1 via `from-last-month`. Multi-month holds = holding again in M+1.
  - "Reset next month's buffer" sets `buffered = 0`. "Hold" from the menu also clears income auto-hold flags for that month.
- **Runs in:** client (loot-core) - `server/budget/actions.ts`.
- **Rebuild effort:** S - one column and a clamp.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/budgeting/index.md#income, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/budget/actions.ts#L34-L45, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/budget/actions.ts#L611-L641

### Automatic holding of funds (income auto hold)

- **Status:** stable
- **What:** Mark an income category so all of its income is automatically held for next month.
- **How it works:**
  - Reuses `zero_budgets.carryover` on INCOME categories. `buffered-auto` = sum of `sum-amount` of income categories whose carryover flag is set in that month. Manual `buffered` overrides auto when non-zero.
  - Enable writes the flag from the current month through the last created month (docs say "the following 12 months"; actual span is the created horizon, min +12, max +60; later months default off). "Disable current auto hold" = `budget/reset-income-carryover` clearing the flag for all income categories in that month only.
- **Runs in:** client (loot-core) - `server/budget/envelope.ts` (`buffered-auto`, `buffered-selected`), `server/budget/actions.ts resetIncomeCarryover`; menu logic in `desktop-client/.../envelope/budgetsummary/ToBudgetMenu.tsx`.
- **Rebuild effort:** S - a per-income-category flag feeding the hold amount.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/budgeting/index.md#automatic-holding-of-funds, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/budget/envelope.ts#L161-L191, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/budget/envelope/budgetsummary/ToBudgetMenu.tsx#L36-L110

### Moving money: transfers, cover overspending, cover overbudgeted

- **Status:** stable
- **What:** Move budget between categories or to/from To Budget; fix overspent categories or a negative To Budget.
- **How it works:** all operate only on `budget-*` amounts of the month (no transactions are created):
  - `transfer-category(from, to, amount)`: `from.budget -= amount`; if `to != 'to-budget'`, `to.budget += amount`. No clamp to the source balance.
  - `transfer-available(category, amount)`: clamps `amount` to `[0, to-budget]`, adds to the category.
  - `cover-overspending(to, from, amount?)`: default amount = full negative `to.leftover`; covered = `min(|need|, from.leftover or to-budget)`; no-op if nothing to cover or source <= 0; moves budget from source to target.
  - `cover-overbudgeted(category, amount?)`: when To Budget < 0, reduce a category's budget by `min(|to-budget or amount|, category.leftover)`.
  - Every transfer/cover appends a line to the month note `notes.id = 'budget-YYYY-MM'`: `- Reassigned <amount> from <A> -> <B> on <Month dd>` (literal arrow char in code). Server-side audit log candidate.
  - "Fund goal from To Budget" (needs `goalTemplatesEnabled`): client computes `min(goal - budgeted, to-budget)` when monthly goal unmet and not a long goal, then calls `transfer-available`.
- **Runs in:** client (loot-core) - `server/budget/actions.ts`; fund-goal amount in `desktop-client/.../envelope/BalanceMenu.tsx`.
- **Rebuild effort:** S - a handful of budget-row updates in one DB transaction.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/budgeting/index.md#moving-money-around, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/budget/actions.ts#L643-L903, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/budget/envelope/BalanceMenu.tsx#L35-L56

### Budget actions (bulk fill)

- **Status:** stable
- **What:** Month menu: copy last month, set budgets to zero, set to 3/6/12-month average; per-category and per-group variants; copy until year end.
- **How it works:**
  - Copy last month: copies previous month's `amount` for every non-hidden category in a non-hidden group; skips income categories in envelope (tracking copies income budgets too). Single-category variant copies from the previous month's sheet cell.
  - Set zero: sets 0 for every non-deleted category (hidden included; income skipped in envelope).
  - N-month average: average of `sum-amount` over up to N months ending at `min(month - 1, currentMonth - 1)` (only completed months); months before the category's first activity (first budget row or transaction) are excluded; `Math.round(sum / count)`; negated for expense categories (so net refunds give a negative budget). Hidden categories/groups skipped.
  - Copy until year end: copies this month's amount to every created month after it up to December of the same year (desktop: tracking category menu, group menu, mobile).
  - All are wrapped in `mutator(undoable(...))` and batched into one CRDT batch.
- **Runs in:** client (loot-core) - `server/budget/actions.ts`.
- **Rebuild effort:** S - straightforward SQL updates.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/budgeting/index.md#creating-new-budgets-for-the-next-month, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/budget/actions.ts#L222-L609, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/budget/actions.ts#L804-L827

### Tracking budget mechanics

- **Status:** stable
- **What:** Budget both income and expenses per month; header shows actual vs budgeted income/expenses and Projected Savings / Saved.
- **How it works:**
  - Expense `leftover = budget + sum-amount + (P.carryover ? P.leftover : 0)`; income `leftover = budget - sum-amount + (P.carryover ? P.leftover : 0)`. With the flag set ANY leftover carries (positive or negative), not just overspending as the menu label says.
  - `total-budgeted` = sum of expense budgets (positive, unlike envelope), `total-budget-income`, `total-saved` (projected) = budgeted income - budgeted expenses, `real-saved` = actual income + actual spending.
  - Hidden categories and hidden groups are excluded from group and month totals (envelope includes them).
  - No To Budget, no hold, no cleanup. Templates use `total-saved` as the available pool; schedule templates are always "full" (no saving ahead).
- **Runs in:** client (loot-core) - `server/budget/tracking.ts`.
- **Rebuild effort:** S - simpler than envelope once the storage exists.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/getting-started/tracking-budget.md, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/budget/tracking.ts#L11-L143

### Income categories

- **Status:** stable
- **What:** Categories in the single Income group; their transactions are budget income.
- **How it works:** `categories.is_income` / `category_groups.is_income`. Envelope: no budget cells, only `sum-amount`, feed `total-income`; carryover flag repurposed as auto hold. Tracking: budgeted like expenses (sign flipped). "Only one income group" is a UI convention: no server guard, but the engine only reads the first income group, so an extra one created via API is ignored. The income group has no Hide menu item (`SidebarGroup.tsx`), and migration 1712784523000 force-unhid any hidden income group. Transfers between income and expense categories on delete are rejected.
- **Runs in:** client (loot-core) - `server/budget/envelope.ts`, `server/budget/tracking.ts`, `server/budget/app.ts`.
- **Rebuild effort:** S - a flag on category/group.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/budgeting/categories.md, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/budget/envelope.ts#L98-L127

### Categories and category groups (create, rename, hide, order)

- **Status:** stable
- **What:** CRUD for categories and groups, hide/unhide, drag reorder, sort group A-Z/Z-A, collapse groups.
- **How it works:**
  - Tables `categories(id, name, is_income, cat_group, sort_order REAL, hidden, tombstone, goal_def, template_settings, cleanup_def)` and `category_groups(id, name, is_income, sort_order, hidden, tombstone)`.
  - Names: category unique per group (case-insensitive), group unique globally; enforced in app code only (CRDT can still produce duplicates).
  - New category goes to the top of its group (re-spaces siblings); `category_mapping(id, transferId=id)` row inserted alongside. Moves use `shoveSortOrders`; "Sort A to Z" calls `moveCategory` for every member.
  - Hidden: envelope still counts hidden categories in totals; templates, copy-last-month and averages skip hidden categories and hidden groups; tracking excludes them from totals. Collapse state is a device-local pref (`budget.collapsed`).
- **Runs in:** client (loot-core) - `server/budget/app.ts`, `server/db/index.ts`, `server/budget/sort-categories.ts`.
- **Rebuild effort:** M - simple CRUD but ordering/drag UI and hide semantics take time.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/budgeting/categories.md, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/db/index.ts#L371-L545, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/budget/sort-categories.ts

### Deleting categories/groups with transfer (merge)

- **Status:** stable
- **What:** Delete a category and move its history and budget into another (also used to merge duplicates).
- **How it works:**
  - Transfer is required (`must-category-transfer`) if any non-deleted transaction maps to it OR any month has a non-zero budget (docs say "positive balance OR transactions").
  - Transactions are NOT rewritten. `category_mapping` is updated: the deleted id and every id already forwarding to it now point at the target; all reads go through `v_transactions_internal` which resolves `category = category_mapping.transferId`. The category row is tombstoned.
  - Expense categories: for every created month, target budget += deleted budget (`doTransfer`). Income categories: no budget transfer (code TODO for tracking). Income <-> expense transfer rejected.
  - Group delete: same per member category, all into one target category.
- **Runs in:** client (loot-core) - `server/budget/app.ts deleteCategory/deleteCategoryGroup`, `server/db/index.ts deleteCategory`, `server/aql/schema/index.ts`.
- **Rebuild effort:** S - server-side you can simply `UPDATE transactions SET category = target`; the mapping table exists only to keep CRDT history valid.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/budgeting/categories.md#merging-categories, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/budget/app.ts#L412-L555, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/db/index.ts#L547-L571, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/aql/schema/index.ts#L388-L415

### Notes (month, category, group, account)

- **Status:** stable
- **What:** Markdown notes on a budget month, a category, a category group and an account.
- **How it works:** single table `notes(id, note)` keyed by convention: `budget-YYYY-MM` (month), category id, group id, `account-<id>`. Category notes double as the storage for `#template`/`#goal`/`#cleanup` lines. Month notes receive auto-appended money-movement lines. Save via `notes-save` (upsert).
- **Runs in:** client (loot-core) - `server/notes/app.ts`; ids built in desktop-client (`NotesButton id=...`).
- **Rebuild effort:** S - one table.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/budgeting/categories.md#category-notes, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/notes/app.ts, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/budget/envelope/budgetsummary/BudgetSummary.tsx#L149-L155

### Goal templates: syntax and storage

- **Status:** experimental (`goalTemplatesEnabled`)
- **What:** Lines in category notes (`#template ...`, `#goal ...`) describe how much to budget; applied with one click.
- **How it works:**
  - PEG grammar (`goal-template.pegjs`). Priority suffix `#template-N` (default 0). Amounts: optional currency symbol, `-?\d+(\.\d{1,2})?`, no thousands separators, no comma decimals.
  - Forms (parsed type): `#template 50` (simple); `#template 50 up to 300` / `#template up to 150` (simple with limit; refill); limit variants `up to X hold`, `up to X per day`, `up to X per week starting YYYY-MM-DD`; `#template 10000 by 2025-12 [repeat every month|N months|year|N years]` (by); `... by 2025-12 spend from 2025-11 [repeat ...]` (spend); `#template 10 repeat every day|N days|week|N weeks|N months|year|N years starting YYYY-MM-DD [up to ...]` (periodic); `#template 10% of [previous] all income|available funds|<Income category name>` (percentage); `#template schedule [full] <Name> [increase|decrease N|N%]` (schedule); `#template average N months [adj]` (average); `#template average N weeks on <weekday> [adj]` (weeklyAverage); `#template copy from N months ago [up to ...]` (copy); `#template remainder [weight] [up to ...]` (remainder, no priority); `#goal 500` (long-term goal).
  - Non-directive lines directly above a template become its `description`. Parse errors become `{type:'error'}` and are reported by "Check templates" (also checks schedule names exist).
  - On every apply, `storeNoteTemplates` re-parses notes of categories whose `template_settings.source != 'ui'` and writes JSON to `categories.goal_def`; categories without template lines get `goal_def = NULL`.
- **Runs in:** client (loot-core) - `server/budget/goal-template.pegjs`, `server/budget/template-notes.ts`, `server/budget/statements.ts`.
- **Rebuild effort:** M - small grammar but many variants; a structured form (JSON) is simpler than notes parsing.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/experimental/goal-templates.md, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/budget/goal-template.pegjs, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/budget/template-notes.ts#L17-L120, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/types/models/templates.ts

### Goal templates: application engine (priorities, limits, remainder)

- **Status:** experimental (`goalTemplatesEnabled`)
- **What:** "Apply budget template" (only categories with 0 budgeted), "Overwrite with budget template" (all), per-category and per-group overwrite.
- **How it works:**
  - Candidates: non-hidden categories in non-hidden groups with `goal_def`; income categories only in tracking. Pool `avail` = `to-budget` (envelope) or `total-saved` (tracking), plus the category's current budget when overwriting (it is being replaced), plus any limit excess.
  - `fromLastMonth` = previous month's leftover, zeroed if negative without rollover, for income categories, and for tracking categories without rollover.
  - Priorities run ascending; inside a priority, templates run in DB order. Priority 0 is never clamped (can push To Budget negative); priority > 0 is clamped to remaining `avail` (not for income categories). `available funds` percentage uses the pool at the start of that priority.
  - Limit (`up to`): max one per category (error otherwise). Monthly = amount; daily = amount x days in month; weekly = amount x number of `start + 7k` dates inside the month. If `fromLastMonth >= limit`: with `hold` nothing is budgeted, else budget = `-(excess)` (removes money). Otherwise each priority's total is capped so `budgeted + fromLastMonth <= limit`.
  - Remainder pass after all priorities: `perWeight = avail / sumWeights`, each gets `round(weight x perWeight)` capped by its limit; repeats while money remains and some remainder is unfilled; last cent goes to the last one.
  - `hideFraction` pref rounds each priority result to whole units.
  - Per-type math: simple = amount (or `limit - fromLastMonth` when only `up to`); periodic = amount x occurrences of start + k x period inside the month; by = all `by` lines solved together over the nearest target month N: `max(0, round((sum needed - fromLastMonth) / (N + 1)))`, repeats roll the target forward, past non-repeating targets are ignored with a warning; spend = `max(0, round((target - alreadyBudgetedSinceFrom) / (monthsLeft + 1)))`; percentage = `round(income x pct/100)` from `total-income`, a named income category, or the pool, optionally previous month; average = mean of completed months (see Budget actions) with `x (1 + pct/100)` or `+ fixed`; weekly average = weekly mean over N complete weeks ending the day before the month (or yesterday for future months) x count of that weekday in the month; copy = budget from N months ago.
  - Output: writes `amount`, `goal` (full requested amount, or the `#goal` amount) and `long_goal` (1 if `#goal`) into the budget row for that month; orphaned goals are cleared. Errors abort with a sticky notification; nothing is written.
- **Runs in:** client (loot-core) - `server/budget/goal-template.ts`, `server/budget/category-template-context.ts`, `server/budget/actions.ts`, `server/budget/weekly-average.ts`.
- **Rebuild effort:** L - many interacting rules (priority clamps, limits, remainder redistribution, rounding) that need a test suite.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/experimental/goal-templates.md#template-priorities, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/budget/goal-template.ts#L19-L402, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/budget/category-template-context.ts#L54-L405, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/budget/category-template-context.ts#L570-L1003

### Goal templates: schedule template forecast

- **Status:** experimental (`goalTemplatesEnabled`)
- **What:** `#template schedule <Name>` budgets enough each month to have each linked scheduled bill funded on its due date; `full` budgets the whole amount only in the due month; `[increase|decrease X|X%]` adjusts the amount.
- **How it works:**
  - Schedule looked up by `scheduleId` (UI) or exact trimmed name (notes); amount taken from the schedule rule (post-rule amount), adjusted by percent or fixed. All schedule and by lines in a category must share one priority (error otherwise).
  - Full-flag (and every schedule in tracking budgets): contribution = amount if an occurrence falls in this month, else 0.
  - Smooth schedules: builds a 60-month `monthlyOutflow` array from future occurrences (minus occurrences already settled by linked payments, counting actual spend so far for the current month), a steady monthly rate (per-occurrence amount x occurrences per year / 12), then `solveForecast` picks the smallest contribution that keeps the projected balance (starting from carried-over balance) non-negative over the window: either use up surplus (`max(0, rate - surplus)`) or a catch-up contribution until a month whose bills reach the steady rate. Result is split back across schedules for UI display.
- **Runs in:** client (loot-core) - `server/budget/schedule-template.ts`.
- **Rebuild effort:** L - depends on the schedules engine and payment linking; a naive "amount / months until due" is S.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/experimental/goal-templates.md#schedule-type, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/budget/schedule-template.ts#L640-L888

### Goal indicators and long-term goals (#goal)

- **Status:** experimental (`goalTemplatesEnabled`)
- **What:** Balance text colored by goal status with a progress ring; `#goal X` switches the indicator to "balance reaches X".
- **How it works:** after templates run, `goal` and `long_goal` are stored per (month, category). Display: negative balance -> red; no goal -> normal; monthly goal -> compare `budgeted` vs `goal` (yellow if short, green if met); `long_goal = 1` -> compare `balance` vs goal. Progress = `floor(have / goal x 100)`, max 99 until met. `#goal` alone budgets nothing (keeps current budget); only one `#goal` per category.
- **Runs in:** both - goal values computed in loot-core `category-template-context.ts runGoal`; coloring in `desktop-client/src/components/budget/util.ts`.
- **Rebuild effort:** S - two nullable columns plus a comparison.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/experimental/goal-templates.md#goal-directive, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/budget/util.ts#L98-L173

### Budget automations UI

- **Status:** experimental (`goalTemplatesUIEnabled`, sub-flag of `goalTemplatesEnabled`)
- **What:** Form-based editor (pie-chart icon per category) for the same templates: Fixed amount, Save by date, Cover schedule, From history, % of income, Refill to cap, Whatever is left, Balance cap, Long-term goal, End-of-month cleanup; shows projected amount live.
- **How it works:**
  - Saves structured `Template[]` JSON straight to `categories.goal_def` with `template_settings = {"source":"ui"}` (migration 1754611200000); notes are then ignored for that category. "Un-migrate" renders back to note text (`budget/render-note-templates`). Extra UI-only types: `refill`, `limit` (balance cap).
  - Projection = `budget/dry-run-category-template` (same engine, priority clamp skipped). Saving also writes the month's `goal`/`long_goal` without budgeting.
- **Runs in:** both - UI in `desktop-client/src/components/budget/goals/*`, logic in loot-core `server/budget/goal-template.ts storeTemplates/dryRunCategoryTemplate`.
- **Rebuild effort:** L - many forms; skip notes parsing entirely and make this the only input.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/experimental/budget-automation.md, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/budget/goal-template.ts#L40-L91, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/budget/goal-template.ts#L404-L474

### End-of-month cleanup

- **Status:** experimental (`goalTemplatesEnabled`; envelope only)
- **What:** One click: sweep leftovers from "source" categories, cover overspending, distribute the rest to "sink" categories by weight, globally or within named pools.
- **How it works:**
  - Syntax: `#cleanup source`, `#cleanup sink [weight]`, `#cleanup <pool> source`, `#cleanup <pool> sink [weight]`, `#cleanup <pool>` (member that only gets overspending covered). Stored as JSON in `categories.cleanup_def` (`{role: source|sink|overspend, groupId, weight}`); pools in `cleanup_groups(id, name, tombstone)` (migration 1778510362740), orphans tombstoned.
  - Order: (1) each named pool: if it has sinks or overspend members, each non-negative source's budget is reduced by its balance into the pool; overspend members with no rollover are covered (fully or partially); remainder split to pool sinks by `round(weight/total x pool)`; any unassigned pool money ends up in To Budget. (2) global sources: `budget -= balance` (negative balances skipped with a warning; also sets `goal`). (3) every non-income category with negative balance and no rollover is covered from To Budget (partial if short). (4) global sinks get `round(weight/total x toBudget)`, last one clamped to what is left.
  - Only rounding differences are handled for the last global sink; pool sinks have no rounding fix.
- **Runs in:** client (loot-core) - `server/budget/cleanup-template.ts`, `server/budget/cleanup-template-notes.ts`, `server/budget/cleanup-groups.ts`.
- **Rebuild effort:** M - linear algorithm over budget rows.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/experimental/monthly-cleanup.md, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/experimental/budget-automation.md#month-end-cleanup, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/budget/cleanup-template.ts#L19-L377, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/budget/cleanup-template.pegjs

### Multi-currency

- **Status:** experimental (`currency`, display only); true multi-currency not implemented
- **What:** Docs: Actual is currency-agnostic; a workaround converts foreign-currency entries with rule action templates. Flag: pick one display currency.
- **How it works:**
  - `currency` flag shows a Currency setting that writes synced prefs `defaultCurrencyCode`, `numberFormat`, `hideFraction` (true for 0-decimal currencies), `currencySymbolPosition`, `currencySpaceBetweenAmountAndSymbol`. Purely formatting in `useFormat`; storage stays integer x100 for every currency. Disabling the flag clears `defaultCurrencyCode`.
  - No per-account currency, no FX rates table. Workaround: two "post" rules per foreign account using handlebars `{{ fixed (mul amount FX_RATE) 0 }}` and a note recording the original amount; applied manually from the Rules page. Docs suggest naming accounts `(AUD)` or adding `#currency:AUD` to the account note for future migration.
- **Runs in:** client - `desktop-client/src/components/settings/Currency.tsx`, `desktop-client/src/hooks/useFormat.ts`, `loot-core/src/shared/currencies.ts`.
- **Rebuild effort:** S for display currency; L for real multi-currency (account currency, FX rates, conversion in budget sums).
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/budgeting/multi-currency.md, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/settings/Currency.tsx, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/settings/index.tsx#L355-L372

### Returns and reimbursements

- **Status:** stable (documented workflow, no dedicated code)
- **What:** Returns go back into the original expense category; reimbursements either pre-fund a category or let it go negative with rollover until repaid.
- **How it works:** A positive-amount transaction categorized to an expense category increases that category's `sum-amount` and balance (not income, not To Budget). Reimbursable spending: enable "Rollover overspending" on the category so the negative balance carries until the reimbursement deposit (categorized to the same category) refills it.
- **Runs in:** n/a (falls out of the envelope formulas).
- **Rebuild effort:** S - nothing extra if expense sums are signed.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/budgeting/returns-and-reimbursements.md

### Rule action templating and formula mode (budget-adjacent flags)

- **Status:** `actionTemplating` deprecated (experimental); `formulaMode` experimental
- **What:** Handlebars templates (or Excel-style formulas) in rule actions to compute notes/amount/date/payee; used by the multi-currency workaround.
- **How it works:** Template variables include `amount` (integer x100), `balance` (account balance before the transaction), `notes`, `payee_name`, `date`, etc. UI marks `actionTemplating` deprecated in favor of "Rule formulas" under `formulaMode`. Rules execution itself belongs to the rules lane.
- **Runs in:** client (loot-core) - rules engine; flags read in `desktop-client/src/components/rules/RuleEditor.tsx`.
- **Rebuild effort:** M - skip unless rules are rebuilt; prefer native FX over templating.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/experimental/rule-templating.md, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/experimental/formulas.md, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/settings/Experimental.tsx#L160-L218

### Mobile calculator and arithmetic amount entry

- **Status:** experimental (`mobileCalculator`); desktop arithmetic stable
- **What:** Amount fields accept arithmetic (e.g. `100+25`); the flag adds a calculator keypad on mobile for budget, cover, transfer, hold, reconcile and transaction amounts.
- **How it works:** Expression evaluated client-side (`loot-core/src/shared/arithmetic.ts`, called from `useFormat`, `CoverMenu`, `CalculatorAmountInput`) to an integer amount before the RPC call; no server involvement.
- **Runs in:** client (desktop-client + shared util).
- **Rebuild effort:** S - small expression parser.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/types/prefs.ts#L1-L14, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/hooks/useFeatureFlag.ts, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/shared/arithmetic.ts

### Budget-related schema summary (for a rebuild)

- **Status:** stable
- **What:** Minimal tables the features above need.
- **How it works:** `accounts(offbudget, closed, sort_order, last_reconciled, account_group_id)`; `account_groups`; `transactions(acct, category, amount, date YYYYMMDD int, cleared, reconciled, starting_balance_flag, isParent, isChild, parent_id, transferred_id, tombstone)`; `categories(name, is_income, cat_group, sort_order, hidden, goal_def JSON, template_settings JSON, cleanup_def JSON)`; `category_groups(name, is_income, sort_order, hidden)`; `category_mapping(id, transferId)`; `zero_budgets` / `reflect_budgets(id 'YYYYMM-catId', month int, category, amount, carryover, goal, long_goal)`; `zero_budget_months(id 'YYYY-MM', buffered)`; `notes(id, note)`; `cleanup_groups`; `preferences(id, value)` for `budgetType` and flags; `kvcache`/`kvcache_key` (derived cache, drop in a server design). Deterministic budget row ids make concurrent edits of one cell merge per column under CRDT; server-side, a UNIQUE(month, category) constraint gives the same guarantee.
- **Runs in:** client (loot-core) - `migrations/*`, `src/server/sql/init.sql`.
- **Rebuild effort:** S - schema only.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/sql/init.sql, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/migrations/1632571489012_remove_cache.js, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/contributing/project-details/database.md

## Transactions and automation

Scope: transactions, payees, rules, schedules, file import, bank sync, migration importers. Pinned to commit `fe34284882eb7a5e6255df87e246ddc3fbac8598`.

Where code runs: everything under `packages/loot-core/src/server/**` is the "backend" of the app, but it runs on the user's device: in a browser Web Worker for the web/PWA build (`new Worker(backendWorkerUrl)` in [start.ts#L110](https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/platform/client/browser-preload/start.ts#L110)) and in Node for Electron. Below, "client (loot-core)" means that device-local backend; "client (UI)" means React code in `desktop-client`. The sync-server (`packages/sync-server`) only proxies bank APIs and stores secrets; it never sees or writes transactions. Every client-side write becomes CRDT messages that other devices replay later, so any "check then insert" below is only as good as the last successful sync.

### Transaction data model

- **Status:** stable
- **What:** One row per transaction (or per split part) with date, account, payee, category, amount, notes, cleared/reconciled flags and import metadata.
- **How it works:**
  - Physical table `transactions` uses legacy column names; the AQL schema maps them: `acct`->`account`, `description`->`payee`, `financial_id`->`imported_id`, `imported_description`->`imported_payee`, `transferred_id`->`transfer_id`, `isParent`/`isChild`->`is_parent`/`is_child`.
  - Other columns: `parent_id`, `category`, `amount` (integer minor units, e.g. cents), `notes`, `date` (stored as integer YYYYMMDD, exposed as `YYYY-MM-DD`), `starting_balance_flag`, `sort_order` (float, default `Date.now()`), `cleared` (default true), `reconciled` (default false), `tombstone` (soft delete), `schedule` (FK to schedules), `raw_synced_data` (JSON of the bank payload), `error` (JSON, holds `SplitTransactionError {difference}` on split parents).
  - `payee` and `category` are read through `payee_mapping` / `category_mapping` indirection tables (`v_transactions_internal` joins them), which is how merges and deletes are applied without rewriting transaction rows.
  - Parents always expose `category = NULL`; children are only visible if `parent_id` is set.
  - Default order (`v_transactions`): `date DESC, starting_balance_flag, sort_order DESC, id`.
  - All writes funnel through `batchUpdateTransactions`: forces `category = null` for parents and off-budget accounts, inserts/updates/soft-deletes (delete expands to children), then runs transfer post-processing, optional category learning, and orphaned-payee detection.
  - No unique constraint on `financial_id` (inferred from code: base DDL and migrations define none); duplicate prevention is purely procedural.
- **Runs in:** client (loot-core) - `server/transactions/index.ts`, `server/aql/schema/index.ts`.
- **Rebuild effort:** M - table is simple, but splits, transfers and side effects on every write need care.
- **Sources:**
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/aql/schema/index.ts#L35-L57
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/aql/schema/index.ts#L377-L434
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/transactions/index.ts#L40-L217

### Manual transaction entry

- **Status:** stable
- **What:** Inline spreadsheet-like register on desktop and a form editor on mobile; rules pre-fill fields while typing a new transaction.
- **How it works:**
  - New rows carry a temporary id; on every field edit of a temp row the UI calls `rules-run` and merges the result back with `applyRulesToTransaction`, which only fills fields that are empty and never re-fills a field the user explicitly cleared (notes prepend/append results are accepted if they still contain the user's text).
  - Rules do NOT run when editing an existing (saved) transaction; that requires the explicit "Apply rules" bulk action.
  - On save the UI calls `transactions-batch-update` with `learnCategories` taken from the synced pref `learn-categories` (default `'true'`).
  - Changing a date sets a new `sort_order = Date.now()`; drag-reorder (`transaction-move`) recomputes `sort_order` only among same-account, same-date rows (or siblings of a split).
  - A future-dated new row offers "Schedule" (Ctrl/Cmd+Shift+Enter) which creates a one-time auto-posting schedule instead of a transaction (see schedules).
- **Runs in:** client (UI) `desktop-client/.../TransactionsTable.tsx`, `TransactionList.tsx`; rules via client (loot-core).
- **Rebuild effort:** M - fast keyboard-driven register UX is the expensive part, not the data.
- **Sources:**
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/transactions/TransactionsTable.tsx#L3770-L3815
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/transactions/table/utils.ts#L137-L170
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/transactions/TransactionList.tsx#L186-L300

### Split transactions

- **Status:** stable
- **What:** One bank transaction divided into child rows with their own category/payee/notes/amount.
- **How it works:**
  - Parent row `is_parent=1` (category forced null, payee cleared on split); children `is_child=1`, `parent_id=parent.id`, inheriting account, date, cleared, reconciled, starting_balance_flag from the parent (`makeChild`).
  - Sum mismatch is not blocked: `recalculateSplit` stores `error = {type:'SplitTransactionError', version:1, difference}` on the parent and the UI shows it.
  - Deleting the last-but-one child turns the parent back into a normal transaction; deleting the parent deletes children.
  - "Distribute" splits the remainder evenly across empty children, or proportionally if all have amounts; leftover cents go one-by-one (docs).
  - "Unsplit" (`makeAsNonChildTransactions`) promotes children to standalone rows and shrinks or deletes the parent.
  - Split logic lives in `shared/transactions.ts` and is executed in the UI to build a diff, which is then persisted; so two devices editing the same split concurrently can leave a parent whose `error` reflects an inconsistent child set (inferred from code).
- **Runs in:** client (UI + shared module) `loot-core/src/shared/transactions.ts`; persistence in client (loot-core).
- **Rebuild effort:** M - parent/child invariants, transfer-per-child and rule-driven splits interact.
- **Sources:**
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/shared/transactions.ts#L21-L111
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/shared/transactions.ts#L334-L391
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/transactions/split-transactions.md

### Transfers between accounts

- **Status:** stable
- **What:** Picking an account as payee creates a linked mirror transaction in the other account.
- **How it works:**
  - Every account has a "transfer payee" row (`payees.transfer_acct = account.id`, created with the account); choosing it as payee makes a transfer.
  - On insert (`transfer.onInsert`): creates the counterpart `{account: other, amount: -amount, payee: transfer payee of source, date, notes, schedule, cleared: false, transfer_id: source.id}`, runs rules on it (only `notes`, `cleared`, `schedule` are kept), then sets `transfer_id` on the source.
  - Category: cleared on both legs if both accounts are on-budget or both off-budget; kept on the on-budget leg for on/off-budget transfers.
  - On update: payee, notes, amount (negated) and schedule are pushed to the other leg; date is pushed only if the user ticked "Sync both transfer dates" (synced pref `sync-transfer-date`); cleared/reconciled are independent.
  - Changing payee away from a transfer payee deletes the counterpart; if the counterpart is a split child it is converted to a normal child (payee null) instead.
  - Split parents never get a counterpart; each child with a transfer payee gets its own.
  - "Make transfer" bulk action links two existing transactions if they are in different accounts, not already transfers, and amounts sum to zero; it writes both legs with `runTransfers: false`.
  - Concurrency: counterpart creation is a client-side side effect of the write; two devices that both set the transfer payee on the same transaction before syncing would each create a counterpart (inferred from code: no guard beyond `!transaction.transfer_id` read locally).
- **Runs in:** client (loot-core) `server/transactions/transfer.ts`; make-transfer in client (UI) `useTransactionBatchActions.ts`.
- **Rebuild effort:** M - straightforward but must be transactional (both legs atomically).
- **Sources:**
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/transactions/transfer.ts#L24-L172
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/hooks/useTransactionBatchActions.ts#L520-L580
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/transactions/transfers.md

### Notes and #tags

- **Status:** stable
- **What:** Free-text notes; `#word` inside notes acts as a tag with optional color/description, filterable.
- **How it works:**
  - Tag = `#` followed by non-whitespace, non-`#` chars (`/(?<!#)#([^#\s]+)/`); `##` escapes; case-sensitive.
  - Tags are not normalized into a join table: they live only in `notes` text. Table `tags(id, tag UNIQUE, color, description, hidden, tombstone)` stores metadata only; "Discover tags" scans notes to populate it.
  - Rename rewrites every note via regex `(?<!#)#old(?=[\s#]|$)`; deleting a tag leaves notes untouched.
  - Filters `hasTags` (all) / `hasAnyTag` compile to regex `(^|[^#])#tag([\s#]|$)`.
  - Bank-synced notes have `#` escaped to `##` so bank text never creates tags.
- **Runs in:** client (loot-core) `server/tags/app.ts`, `shared/tags.ts`.
- **Rebuild effort:** S - regex parsing plus a small metadata table.
- **Sources:**
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/shared/tags.ts#L1-L60
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/tags/app.ts#L115-L152
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/transactions/tags.md

### Bulk edit, duplicate, delete

- **Status:** stable
- **What:** Select many rows and change one field, duplicate, delete, link/unlink schedule, run rules, unsplit, merge, make transfer.
- **How it works:**
  - Selection menu actions: account, amount, category, cleared, date, notes, payee, delete, duplicate, link-schedule, unlink-schedule, make-as-split-transaction, unsplit-transactions, merge-transactions, set-transfer, run-rules, create-rule, post-transaction(-today), skip, complete.
  - Edit builds the diff in the UI using the split helpers and sends one `transactions-batch-update`. Notes support prepend, append, replace and find-and-replace (optional regex); docs only show replace.
  - `cleared` toggles: if any selected is uncleared, all become cleared; reconciled rows are skipped. Changing account resets `reconciled=false`.
  - Duplicate copies all fields (including `imported_id`, inferred from code: `realizeTempTransactions` only replaces ids) with new ids, `cleared=false`, `reconciled=false`.
  - Docs warn bulk edit is unreliable with splits.
- **Runs in:** client (UI) `hooks/useTransactionBatchActions.ts`; persistence client (loot-core).
- **Rebuild effort:** S - a batch PATCH endpoint plus UI.
- **Sources:**
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/hooks/useTransactionBatchActions.ts#L82-L318
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/shared/transactions.ts#L393-L412
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/transactions/bulk-editing.md

### Merge duplicate transactions

- **Status:** stable
- **What:** Combine exactly two same-account, same-amount transactions into one (shortcut G).
- **How it works:**
  - Validation: both exist, same account, identical amount, and if both are transfers they must point to the same account.
  - Keep/drop: keep the one with `imported_id`; else the one with `imported_payee`; else the earlier date.
  - Kept row gets drop's payee/category/notes/schedule where its own is empty; `cleared`/`reconciled` are OR-ed; if only drop is split, its children are re-parented.
  - Transfers: both legs' links are cleared, counterparts merged recursively, then relinked; category cleared if the remaining transfer is to an on-budget account.
  - Docs vs code: docs say "imported through bank sync" wins, code uses `imported_id` presence, which OFX/QFX/CAMT file imports also set.
- **Runs in:** client (loot-core) `server/transactions/merge.ts`.
- **Rebuild effort:** S - deterministic field coalescing.
- **Sources:**
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/transactions/merge.ts#L13-L222
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/shared/merge.ts#L10-L33
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/transactions/merging.md

### Search, filters and saved filters

- **Status:** stable
- **What:** Quick search box plus stackable condition filters (same operators as rules) that can be saved by name.
- **How it works:**
  - Search: `LIKE %q%` over payee name, transfer account name, notes, category name, account name; OR date equal to the text parsed with the user's date format; OR `abs(amount)` equal to the parsed amount (text with letters is never an amount, except a leading/trailing currency symbol); a whole number also matches `abs(amount) div 100`, so "35" finds 35.xx.
  - Filters reuse the rule `Condition` model; `conditionsToAQL` compiles them to AQL (`$and`/`$or`). Special cases: `category is empty` excludes transfers and split parents; recurring date conditions expand to bounded occurrence sets.
  - Extra filter-only fields: `transfer`, `parent`, `saved` (reference to a saved filter).
  - Saved filters table `transaction_filters(id, name, conditions_op, conditions JSON, tombstone)`; create/update reject duplicate names and duplicate condition sets.
  - Filtered total and selected total are shown in the header; filtered results can be exported to CSV (`transactions-export-query`).
  - Docs caveat: split transactions behave poorly in filtered totals.
- **Runs in:** client (UI) `queries/index.ts`; client (loot-core) `transaction-rules.ts#conditionsToAQL`, `server/filters/app.ts`.
- **Rebuild effort:** M - a condition-to-SQL compiler is needed and shared with rules.
- **Sources:**
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/queries/index.ts#L84-L130
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/transactions/transaction-rules.ts#L493-L816
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/filters/app.ts#L43-L180
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/transactions/filters.md

### Running balance and sorting

- **Status:** stable
- **What:** Optional per-row running balance column; column sorting in the register.
- **How it works:**
  - Balance is computed on demand with a window aggregate (`$sumOver` of `amount` over the current query, `splits: 'none'`), then inverted when sorted oldest-first.
  - Only available with no search text, no filters, and sort = default or date; otherwise hidden.
  - Not stored anywhere. Column visibility per account is a synced pref (`transaction-table-columns-<id>`; older `show-balances-<id>` is deprecated).
  - Default order: date desc, starting balance first within a date, then `sort_order` desc.
- **Runs in:** client (UI) `components/accounts/Account.tsx` issuing an AQL query to client (loot-core).
- **Rebuild effort:** S - one SQL window function.
- **Sources:**
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/accounts/Account.tsx#L762-L802
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/types/prefs.ts#L20-L60

### Payees: auto-creation, favorites, common payees

- **Status:** stable
- **What:** Payees are created implicitly from typed or imported names; favorites and frequently used payees float to the top of autocomplete.
- **How it works:**
  - Table `payees(id, name, transfer_acct, favorite, learn_categories, tombstone, category[legacy])` plus `payee_mapping(id, targetId)`; `insertPayee` writes both (mapping to itself).
  - Lookup by name is case-insensitive (`UNICODE_LOWER(name) = lower(?)`, first match wins). No uniqueness constraint, so concurrent creation on two devices yields two payees with the same name (inferred from code).
  - Import path batches new payees in a per-import map keyed by lowercased name and only inserts those actually used.
  - Rules that set `payee_name` create the payee on the fly (`resolvePayeeNameForRules`).
  - "Common payees" = top 10 payees by transaction count in the last 12 weeks.
  - Transfer payees display the account name (`COALESCE(accounts.name, payees.name)`) and are hidden when the account is deleted.
  - Docs vs code: payees.md describes a payee "default category"; there is no such field in the AQL schema; it is implemented as a `payee is X -> set category` rule.
- **Runs in:** client (loot-core) `server/payees/app.ts`, `server/db/index.ts`.
- **Rebuild effort:** S - plain table; add a unique index on normalized name server-side.
- **Sources:**
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/db/index.ts#L585-L595
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/db/index.ts#L667-L737
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/accounts/sync.ts#L412-L430
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/transactions/payees.md

### Payee merging and rename-rule learning

- **Status:** stable
- **What:** Merge several payees into one; when a payee edit leaves the old payee unused, offer to merge it and create a rename rule.
- **How it works:**
  - `mergePayees(target, ids)`: skips transfer payees, repoints every `payee_mapping` row targeting a merged id to `target`, then tombstones the merged payees. Transaction rows are not rewritten.
  - Rules referencing merged ids are patched in memory via `migrateIds` whenever mapping tables sync (keeps the raw id for undo).
  - After any transaction update that changes payee, `batchUpdateTransactions` computes orphaned payees (non-transfer, no live transactions, not referenced by any rule condition) among the previous payees and emits `orphaned-payees`; the UI opens "Merge unused payees".
  - Accepting calls `payees-merge` then `rule-add-payee-rename(fromNames, to)`: finds an existing `pre`-stage rule `imported_payee oneOf [...] -> set payee = to` and appends the names, otherwise creates one.
  - Per-payee and global "category learning" toggles: `payees.learn_categories` and synced pref `learn-categories`.
- **Runs in:** client (loot-core) `server/db/index.ts`, `transaction-rules.ts`; prompt in client (UI) `MergeUnusedPayeesModal.tsx`.
- **Rebuild effort:** S - with server-side SQL you can simply UPDATE transactions; the mapping table is a CRDT workaround.
- **Sources:**
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/db/index.ts#L627-L665
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/transactions/transaction-rules.ts#L958-L992
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/modals/MergeUnusedPayeesModal.tsx#L59-L96
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/budgeting/rules/index.md

### Payee locations

- **Status:** stable (mobile transaction screen only)
- **What:** Save GPS coordinates for a payee and suggest nearby payees when entering a transaction.
- **How it works:**
  - Table `payee_locations(id, payee_id, latitude, longitude, created_at, tombstone)`; multiple per payee.
  - Nearby query: Haversine distance in SQL (`6371 km * acos(...)`), keeps the closest location per payee (`ROW_NUMBER`), filters by `maxDistance` (default 500 m), returns top 10 ordered by distance.
  - "Save" only appears when no saved location for that payee is within 500 m; "Forget" tombstones a location.
  - Location is captured by the browser Geolocation API (HTTPS required); nYNAB import also brings payee locations.
- **Runs in:** client (loot-core) `server/payees/app.ts`; capture in client (UI) mobile.
- **Rebuild effort:** S - one table and one distance query.
- **Sources:**
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/payees/app.ts#L147-L356
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/migrations/1768872504000_add_payee_locations.sql
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/transactions/payee-locations.md

### Rules: conditions and operators

- **Status:** stable
- **What:** If-this-then-that rules matched against a transaction; conditions combined with all (`and`) or any (`or`).
- **How it works:**
  - Table `rules(id, stage, conditions_op, conditions JSON, actions JSON, tombstone)`; loaded into memory and indexed by `imported_payee` first char and by `payee` id for candidate lookup.
  - Fields and types: `imported_payee`, `payee_name`, `notes` (string); `payee`, `account`, `category`, `category_group`, `account_group` (id); `date`; `amount` (+ `amount-inflow`/`amount-outflow` variants); `cleared`, `reconciled` (boolean); filter-only `transfer`, `parent`, `saved`.
  - Ops: string `is, isNot, contains, doesNotContain, matches, oneOf, notOneOf, hasTags, hasAnyTag`; id same minus tags plus `onBudget, offBudget` (account only); number/date `is, isapprox, isbetween, gt, gte, lt, lte`; boolean `is`.
  - Strings compare case-insensitively (both sides lowercased; `matches` regex is applied to lowercased text). Empty string equals null.
  - `amount isapprox X`: within `round(|X| * 0.075)` (7.5%). Date `isapprox`: +/- 2 days; date `is` accepts `YYYY-MM-DD`, `YYYY-MM` or `YYYY`, or a recurrence config (exact occurrence). `isbetween` is inclusive on both ends.
  - Outflow variant negates and rejects positive amounts; inflow rejects negatives.
  - A rule with zero conditions never matches.
  - Docs vs code: rules/index.md lists fewer fields (no `category_group`, `account_group`, `reconciled`) and fewer operators (no `isapprox`, `gt/lt`, `hasTags`).
- **Runs in:** client (loot-core) `server/rules/condition.ts`, `shared/rules.ts`.
- **Rebuild effort:** M - the evaluator is small, but parity with the SQL compiler for filters doubles it.
- **Sources:**
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/rules/condition.ts#L30-L476
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/shared/rules.ts#L6-L112
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/budgeting/rules/index.md

### Rules: actions (set, notes, link schedule, delete, split)

- **Status:** stable
- **What:** What a matching rule does to the transaction.
- **How it works:**
  - Ops: `set` (any field incl. `payee_name` which creates/looks up a payee by name), `prepend-notes`, `append-notes`, `link-schedule` (sets `schedule`), `delete-transaction` (sets `tombstone=1`; on import the row is simply not inserted), `set-split-amount`.
  - Splits: actions carry `options.splitIndex`; index 0 = parent ("apply to all"), 1..n = child splits. Execution: convert to split, apply per-split actions, then amounts in order: `fixed-amount` -> `fixed-percent` (of remainder after fixed amounts, `Math.round`) -> `remainder` (remaining divided evenly; rounding leftover added to the last remainder split) -> optional `formula`. Split actions are skipped if the transaction is already a child.
  - Child splits get synthetic read-only vars `parent_amount`, `parent_notes`, `parent_imported_payee`, `parent_payee`, `parent_account` for formulas.
  - Actions on `account` must be non-empty. Result is diffed against input; only changed fields are applied.
  - "Apply actions" in the rule editor runs `applyActions` on selected existing transactions and persists via `batchUpdateTransactions` (this is also the documented power-user bulk editor).
  - Docs vs code: docs list set/prepend/append only; `delete-transaction` and split actions are undocumented on that page.
- **Runs in:** client (loot-core) `server/rules/action.ts`, `server/rules/rule.ts`, `transaction-rules.ts#applyActions`.
- **Rebuild effort:** M - split distribution math and payee-by-name creation are the fiddly parts.
- **Sources:**
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/rules/action.ts#L27-L262
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/rules/rule.ts#L26-L124
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/transactions/transaction-rules.ts#L817-L890

### Rule formulas and handlebars templates

- **Status:** experimental (`formulaMode`); handlebars templating experimental (`actionTemplating`) and deprecated
- **What:** Compute a `set` value or split amount from an Excel-style formula, or (legacy) a handlebars template.
- **How it works:**
  - Formula: string starting with `=`, evaluated in a throwaway HyperFormula sheet; every transaction field becomes a named expression; `amount`, `balance`, `parent_amount` are converted from integers to decimal amounts; extra vars `today`, `account_name`, `category_name`. Custom function `BALANCE_OF(account)` is prefetched. Results are coerced by target type; errors are collected in `_ruleErrors` and shown as a sticky notification, not thrown.
  - `balance` (running balance before this transaction) is only queried if an action references it.
  - Handlebars: `Handlebars.compile(template, {noEscape:true})` with helpers (math, regex/replace, date add/sub/format); invalid dates become `9999-12-31`, NaN numbers become 0.
- **Runs in:** client (loot-core) `server/rules/action.ts`, `handlebars-helpers.ts`, `balanceOfFormula.ts`.
- **Rebuild effort:** M - embedding a formula engine; skip templates entirely (deprecated).
- **Sources:**
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/rules/action.ts#L99-L401
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/experimental/rule-templating.md
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/experimental/formulas.md

### Rules: stages, ranking and when they run

- **Status:** stable
- **What:** Deterministic order of rule execution and the entry points that trigger it.
- **How it works:**
  - Order: stage `pre`, then default (null), then `post`; within a stage ascending specificity score, ties by id. Score = sum per condition (`is/isNot` 10, `oneOf/notOneOf` 9, `isapprox/isbetween` 5, `gt/gte/lt/lte` 1, everything else 0), doubled if all conditions are `is/isNot/isapprox/oneOf/notOneOf`. Later rules win conflicts.
  - Each rule runs at most once, chained: later rules see earlier changes (payee name resolved and `category_group`/`account_group` refreshed after each rule).
  - Schedule-linked rules: if the transaction already has `schedule` set, that schedule's rule runs unconditionally and other schedules' rules are skipped; rules of completed schedules are always skipped.
  - Triggers: file import and bank sync (`matchTransactions` runs rules on each incoming row before dedupe); `addTransactions` (API add, YNAB importers, schedule posting); transfer counterpart creation; manual entry of new rows (UI `rules-run`); "Apply rules" bulk action; "Apply actions" in rule editor. Not run on edits of saved transactions.
  - Docs vs code: docs say rules run "in the order that you see them"; code ranks them as above.
- **Runs in:** client (loot-core) `transaction-rules.ts#runRules`, `rules/rule-utils.ts#rankRules`.
- **Rebuild effort:** S - once conditions/actions exist.
- **Sources:**
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/rules/rule-utils.ts#L18-L110
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/transactions/transaction-rules.ts#L333-L491

### Automatic category learning

- **Status:** stable
- **What:** After you categorize a payee's transactions consistently, a `payee is X -> set category` rule is created or updated.
- **How it works:**
  - Runs only when the caller passes `learnCategories: true` (UI saves when pref `learn-categories` is on; YNAB importers; API opt-in). Bank sync and file import do not learn.
  - For each touched payee: load transactions from (oldest edited date - 180 days) to (today + 180 days), non-parent, open accounts, payees with `learn_categories = 1`; take the 5 most recent for the payee; act only if one of them is the edited transaction.
  - Winner = most frequent category among those 5, required count >= 3.
  - If default-stage rules `payee is X -> set category` exist, all are updated (code comment: multiple may exist "because 2 clients made them independently"); else, unless a `payee oneOf [...]` rule already sets that category, a new default-stage rule is inserted.
  - Docs say "a couple times"; code threshold is 3 of the last 5.
- **Runs in:** client (loot-core) `transaction-rules.ts#updateCategoryRules`.
- **Rebuild effort:** S - one query and an upsert; make it idempotent server-side.
- **Sources:**
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/transactions/transaction-rules.ts#L994-L1109
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/budgeting/rules/index.md

### Schedules: data model and recurrence

- **Status:** stable
- **What:** Recurring or one-time expected transactions defined by payee, account, amount and date pattern.
- **How it works:**
  - A schedule is a row in `schedules(id, name, rule, completed, posts_transaction, custom_upcoming_length, sort_order, tombstone)` plus a backing rule whose conditions hold payee/account/amount/date and whose single action is `link-schedule`. Schedule and rule are created together; a rule linked to a schedule cannot be deleted on its own.
  - `schedules_json_paths` caches the JSON index of each condition so the `v_schedules` view can expose `_payee`, `_account`, `_amount`, `_amountOp`, `_date`.
  - `next_date` lives in `schedules_next_date(local_next_date, local_next_date_ts, base_next_date, base_next_date_ts)`; the view returns local when the two timestamps match, else base (a CRDT trick so a local advance is overridden by a later reset).
  - Recurrence (`RecurConfig`): `frequency` daily/weekly/monthly/yearly, `interval`, `start`, `endMode` never/after_n_occurrences/on_date, monthly `patterns` (day N, `-1` = last day, or weekday + ordinal like 2nd Wednesday), `skipWeekend` with `weekendSolveMode` `before` (previous Friday) or `after` (next Monday). There is no "skip occurrence" weekend mode. Evaluated with the `@rschedule` library at 12:00.
  - Amount op: `is`, `isapprox` (7.5%), `isbetween`; posted amount for a range is the rounded average. UI always writes the date condition as `isapprox`.
  - Names must be unique among live schedules.
- **Runs in:** client (loot-core) `server/schedules/app.ts`, `shared/schedules.ts`.
- **Rebuild effort:** M - recurrence math plus next-date bookkeeping; a server can use a plain `next_date` column.
- **Sources:**
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/schedules/app.ts#L229-L401
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/shared/schedules.ts#L201-L354
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/aql/schema/index.ts#L345-L376
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/types/models/schedule.ts#L10-L43
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/schedules.md

### Schedules: matching, status and upcoming previews

- **Status:** stable
- **What:** Links real transactions to a schedule, marks occurrences paid/missed, and shows virtual upcoming rows in registers.
- **How it works:**
  - Matching is just the schedule's rule: when rules run (import, bank sync, manual entry, posting) and payee/account/amount/date conditions match, `link-schedule` sets `transactions.schedule`. Date `isapprox` on a recurrence = an occurrence within +/- 2 days. "Find matching transactions" in the editor runs the same conditions as a query.
  - Status (`getStatus`): completed; else `paid` if a linked transaction exists dated >= lower bound (exact `next_date` for `is` dates or auto-posting schedules, else `next_date - 2 days`); else `due` (today), `upcoming` (within upcoming length), `missed` (past), `scheduled`.
  - Upcoming length: synced pref `upcomingScheduledTransactionLength` (default 7 days; presets 1 day/1 week/2 weeks/1 month/end of month/custom `N-unit`), overridable per schedule (`custom_upcoming_length`).
  - Previews: `computeSchedulePreviewTransactions` builds rows with id `preview/<scheduleId>/<date>` for each occurrence up to the upcoming horizon; UI runs `rules-run` on them so category/notes show. Not persisted.
  - "Post transaction" inserts now (date = scheduled date or today), "Skip next date" advances `next_date` (`getNextDateAfter`, up to 7 attempts).
  - Docs vs code: docs say a transaction "must be dated within 2 days"; that is the rule match window; the paid check for auto-posting schedules uses the exact date.
- **Runs in:** client (loot-core) `shared/schedules.ts`, `server/schedules/app.ts`; previews client (UI) `hooks/usePreviewTransactions.ts`.
- **Rebuild effort:** M - status machine plus previews.
- **Sources:**
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/shared/schedules.ts#L52-L193
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/shared/schedules.ts#L371-L580
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/schedules/app.ts#L512-L540

### Schedules: automatic posting ("Automatically add transaction")

- **Status:** stable
- **What:** For schedules with `posts_transaction = 1`, the app inserts the transaction on its due date without user action.
- **How it works:**
  - Trigger: the `sync` event (end of any budget sync with result success/error/unauthorized). If the device-local metadata pref `lastScheduleRun` is not today, `advanceSchedulesService(syncSuccess)` runs. No timer, no server job: nothing posts until some device opens the budget.
  - For each non-completed schedule on an open account: compute status; if auto-posting and status is `due`/`missed` (or `paid` for recurring), loop: post via `postTransactionForSchedule` (builds `{payee, account, amount, date: next_date, schedule, cleared: false}` and calls `addTransactions`, which runs rules incl. split actions and creates transfer counterparts), then advance `next_date`; stops at `due` (today). Missed past occurrences are back-filled one by one.
  - Non-auto schedules that are `paid` just advance; one-time schedules in the past become completed.
  - If the sync failed (`syncSuccess=false`) it posts nothing and emits `schedules-offline`; `lastScheduleRun` is only saved after a successful run. Creating/editing an auto-posting schedule clears `lastScheduleRun` so it can run again today.
  - Duplicate guards: (1) only posts after a successful sync, so transactions posted by other devices that reached the server are visible; (2) re-checks `hasTransactionForSchedule` (linked transaction on `next_date`) before each post. Gap: `lastScheduleRun` is per device (metadata.json, not synced), so two devices that both sync successfully before either uploads its posted rows will each insert one; the later sync does not dedupe them (inferred from code). Manual "Post transaction" has no guard at all.
  - Bank sync later fuzzy-matches the posted row (no `imported_id`, same amount within 7 days) and merges into it, but only if the amount is exactly equal (inferred from `matchTransactions`).
- **Runs in:** client (loot-core) `server/schedules/app.ts`.
- **Rebuild effort:** M - move to a server cron with a unique `(schedule_id, occurrence_date)` key to make it idempotent.
- **Sources:**
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/schedules/app.ts#L596-L850
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/schedules/app.ts#L885-L931

### Schedules: discovery and creation shortcuts

- **Status:** stable
- **What:** "Find schedules" suggests recurring patterns from history; schedules can be created from a selected transaction or a future-dated new transaction.
- **How it works:**
  - Discovery per open account, anchored at the latest transaction date: tries weekly, every 2 weeks, monthly day X, monthly last day, monthly 1st/3rd weekday, monthly 2nd/4th weekday; for each candidate start, takes 3 occurrences and looks for non-transfer, unlinked transactions within +/- 2 days with the same payee and amount within 7.5%. Rank = sum of `1/(dayDiff+1)`; best pattern per payee wins; emits `is` or `isapprox` for date/amount depending on exactness.
  - From transaction: "Link schedule -> Create new" prefills the editor.
  - From future transaction: creates a one-time schedule with `is` conditions on date/amount/payee/account (+ set actions for category/notes/splits) and `posts_transaction: true`; on mobile, converting an existing transaction deletes the original.
- **Runs in:** client (loot-core) `server/schedules/find-schedules.ts`; client (UI) `util/schedule-actions.ts`.
- **Rebuild effort:** S (shortcuts) / M (discovery heuristic).
- **Sources:**
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/schedules/find-schedules.ts#L16-L391
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/util/schedule-actions.ts#L30-L140

### File import: formats and parsing

- **Status:** stable
- **What:** Import OFX/QFX, QIF, CSV/TSV, XLSX and CAMT (.xml) bank exports into one account with a preview.
- **How it works:**
  - Format chosen by extension: `.qif`, `.csv`/`.tsv`, `.xlsx` (converted to CSV, respects skip lines), `.ofx`/`.qfx`, `.xml` (CAMT.053; also parses 052/054 entries, imports all statuses).
  - OFX: `imported_id = FITID`, payee from NAME, notes from MEMO; options swap payee/memo, fallback to memo when payee missing; amounts tolerate `(30.00)` negatives.
  - CAMT: `imported_id = AcctSvcrRef`, date = ValDt else BookgDt, notes fallback to NtryRef.
  - QIF and CSV carry no `imported_id`, so dedupe is purely fuzzy.
  - CSV options: delimiter, header row, encoding (auto-detect), skip N start/end lines, field mapping (date, amount, payee, notes, category by name, inflow, outflow, in/out flag column + "out" value), date format (`yyyy mm dd`, `yy mm dd`, `mm dd yyyy`, `mm dd yy`, `dd mm yyyy`, `dd mm yy`; month names accepted), flip amount, split inflow/outflow columns, multiplier, start-date filter. All remembered per account as synced prefs (`csv-mappings-<acct>`, `parse-date-<acct>-csv`, etc.).
  - "Merge with existing transactions" on: goes through reconciliation (next feature) with "Reimport deleted transactions" default on; off: plain `addTransactions` with no dedupe.
  - Preview lets the user untick rows (`skipTransaction`, still used for matching) or force-add matched rows (`forceAddTransaction`). Payee names are title-cased by default (`payeeNameNormalization`).
  - Unlike bank sync, file import does not sync the budget first (inferred from `useImportTransactionsMutation`).
  - Docs vs code: importing.md omits `.xlsx` and `.tsv`.
- **Runs in:** client (loot-core) `server/transactions/import/*.ts`; mapping/amount logic client (UI) `ImportTransactionsModal/utils.ts`.
- **Rebuild effort:** M - CSV mapping UI and OFX/CAMT quirks; parsers can be libraries.
- **Sources:**
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/transactions/import/parse-file.ts#L99-L373
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/transactions/import/xmlcamt2json.ts#L140-L210
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/modals/ImportTransactionsModal/utils.ts#L13-L279
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/modals/ImportTransactionsModal/ImportTransactionsModal.tsx#L651-L735
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/transactions/importing.md

### Import dedupe / reconciliation algorithm

- **Status:** stable
- **What:** Shared matcher used by file import (merge mode), API `importTransactions` and every bank sync to avoid duplicates and to merge bank data into manually entered rows.
- **How it works:**
  1. Normalize: require date; integer amounts; trim/title-case payee name; `imported_payee = payee name`; resolve payee id by case-insensitive name or queue a new one. Bank sync rows additionally map fields via `custom-sync-mappings-<acct>`, set `cleared = booked`, drop pending rows if import-pending is off, escape `#` in notes, keep `raw_synced_data`.
  2. Run rules on each incoming row (so payee/category/schedule/delete are applied before matching).
  3. Exact pass: if `imported_id` present, `SELECT ... WHERE imported_id = ? AND account = ?` against `v_transactions` (alive only) when reimport-deleted is on, or against `v_transactions_internal` (incl. tombstoned) when off, so deleted imports stay deleted.
  4. Otherwise load fuzzy candidates: same account, exact same amount, `date` within [d-7, d+7] days. With `strictIdChecking` (file import default) a candidate is only allowed if it has no `imported_id` or the incoming row has none. Bank-synced accounts always use non-strict mode (`useStrictIdChecking = !account_sync_source`) because providers change ids. Candidates sorted by date distance, ties prefer rows without `imported_id`.
  5. Pass 2 (per incoming row, file order): first unclaimed candidate with the same payee id. Pass 3: first unclaimed candidate regardless of payee. Children of a parent already exact-matched are excluded. Each existing row can be claimed once.
  6. Commit: matched + reconciled existing -> ignored. Matched -> update `imported_id`, `imported_payee`, and fill payee/category/notes only if empty, `cleared = existing OR incoming`, keep existing `raw_synced_data`; date overwritten only if `sync-update-dates-<acct>` is on; cleared/date cascade to split children. Unmatched -> insert (with splits if rules produced them), new payees inserted only if used, `sort_order` decreasing to keep file order. Rows tombstoned by a `delete-transaction` rule are dropped.
  7. Persist via `batchUpdateTransactions` (runs transfers, no category learning).
  - Docs vs code: importing.md says "with a similar payee"; code accepts any same-amount row within 7 days in pass 3, payee only breaks ties.
  - Concurrency: all queries hit the device-local DB. Bank sync calls `sync()` first (code comment: otherwise "two clients will each add new transactions from the bank and create duplicate ones"), but there is no lock: two devices syncing the same account within one sync round-trip both insert, and nothing dedupes after CRDT merge (inferred from code: no unique key on `financial_id`, no post-merge pass). File import does not even pre-sync.
- **Runs in:** client (loot-core) `server/accounts/sync.ts`.
- **Rebuild effort:** M - port as-is to the server inside a DB transaction with a unique `(account, imported_id)` index.
- **Sources:**
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/accounts/sync.ts#L452-L608
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/accounts/sync.ts#L647-L814
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/accounts/sync.ts#L821-L1060
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/accounts/app.ts#L1702-L1755
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/accounts/mutations.ts#L805-L849

### Bank sync: architecture, linking and sync flow

- **Status:** stable
- **What:** Link an Actual account to a bank account through a third-party aggregator and pull transactions and balances.
- **How it works:**
  - Sync-server role: stores provider credentials in its own `secrets(name, value)` table (not end-to-end encrypted), calls the provider, and returns a normalized payload `{transactions: {all, booked, pending}, balances, startingBalance}`. Stateless otherwise: no storage of transactions, no matching, no cron (inferred from code: no timers in `packages/sync-server/src`).
  - Client role: everything else. Linking writes `accounts.account_id`, `accounts.bank` (row in `banks(id, bank_id, name)` found or created by provider id + institution name), `account_sync_source` (`goCardless|simpleFin|pluggyai|akahu|enableBanking`); can link a new account (also creates its transfer payee) or upgrade an existing one.
  - Sync start date = max(today - 89 days, oldest transaction date in the account), so each sync re-downloads up to 90 days and relies on reconciliation.
  - First sync of an empty account inserts a "Starting Balance" transaction = current bank balance minus the sum of downloaded transactions (provider-specific), dated at the oldest downloaded transaction (or custom date/balance from the link dialog).
  - Each sync then runs the reconciliation algorithm, updates `accounts.balance_current`, `last_sync` (ms timestamp, synced across devices) and `bank_sync_status`; errors are persisted per account.
  - Client flow (`useSyncAndDownloadMutation`): budget sync -> bank sync accounts sequentially (SimpleFIN accounts in one batch call) -> budget sync again if anything changed.
  - Server API keys (`app-api-keys.ts`, scoped to file ids, permission `bank-sync-global`) let headless clients call the bank endpoints.
- **Runs in:** both - providers in sync-server `src/app-*`; linking, normalization, matching, persistence in client (loot-core) `server/accounts/{app,sync,link}.ts`.
- **Rebuild effort:** L - per-provider auth flows, rate limits and data quirks; matching is the easy part.
- **Sources:**
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/accounts/sync.ts#L90-L103
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/accounts/sync.ts#L1130-L1331
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/accounts/app.ts#L172-L240
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/accounts/app.ts#L1501-L1573
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/sync-server/src/services/secrets-service.ts#L12-L28
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/advanced/bank-sync.md

### Bank sync triggers: manual and automatic interval

- **Status:** stable
- **What:** Manual "Bank Sync" button (all accounts or one; pull-to-refresh on mobile) and an optional automatic interval.
- **How it works:**
  - Automatic: synced pref `bank-sync-interval` in minutes (presets 12 h, 1 day, 1 week; custom >= 15 min; 0 = off). A React hook checks every 60 s while the app is open: due if server online, at least one linked open account, this device's local `bankSync.lastAutomaticRun` older than the interval, and the oldest `last_sync` among linked accounts older than the interval. Before syncing it runs a budget sync and re-checks against fresh `last_sync` values so another device's recent sync is not repeated. Syncs all linked accounts.
  - Only runs while some client is open; closed app = no sync. Background/server cron does not exist.
  - Concurrency guard is `last_sync` (synced) plus a re-check after budget sync; two devices waking within the same window can still both sync (inferred from code: no server-side lock), which then relies on reconciliation that is itself not cross-device safe.
  - Docs vs code: gocardless.md FAQ still says automatic sync is not possible; bank-sync.md documents the automatic interval.
- **Runs in:** client (UI) `hooks/useAutomaticBankSync.ts`, `accounts/mutations.ts`.
- **Rebuild effort:** S - a server cron replaces it and removes the race.
- **Sources:**
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/hooks/useAutomaticBankSync.ts#L13-L184
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/accounts/mutations.ts#L600-L730
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/advanced/bank-sync/gocardless.md

### Bank sync per-account options and pending transactions

- **Status:** stable
- **What:** Per-account switches for pending import, notes, date updates, field mapping and balance-only sync.
- **How it works:**
  - Synced prefs per account: `sync-import-pending-<acct>` (default true), `sync-import-notes-<acct>` (default true), `sync-update-dates-<acct>` (default false), `sync-reimport-deleted-<acct>` (default true), `sync-import-transactions-<acct>` (default true; false = only update balance, e.g. investment accounts), `custom-sync-mappings-<acct>` (which provider field feeds date/payee/notes, separately for payments and deposits; defaults date/payeeName/notes).
  - Pending rows are imported with `cleared = false`; when the booked version arrives, the non-strict fuzzy match (same amount, +/- 7 days) attaches it to the pending row and sets `cleared`, `imported_id`. If the amount changed (tips, FX) a second row is created (inferred from code).
  - Pending rows that disappear upstream are never removed (inferred from code: no deletion path in `sync.ts`).
  - Booked rows without `transactionId` but with `internalTransactionId` get `imported_id = <accountId>-<internalTransactionId>`.
  - Rules can branch on `cleared` to treat pending vs booked differently (docs).
- **Runs in:** client (loot-core) `server/accounts/sync.ts#normalizeBankSyncTransactions`.
- **Rebuild effort:** S - config flags on the account.
- **Sources:**
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/accounts/sync.ts#L526-L608
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/util/custom-sync-mapping.ts#L31-L48
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/types/prefs.ts#L40-L70

### Bank provider: GoCardless Bank Account Data

- **Status:** deprecated (provider closed to new sign-ups since July 2025; existing users keep working)
- **What:** EU/UK open banking via GoCardless (ex-Nordigen).
- **How it works:** Secret ID/key stored globally on server. Linking: server `/create-web-token` returns a requisition link; client opens it and polls `/get-accounts` with no overall timeout until linked. `/transactions` takes requisitionId, accountId, startDate; returns booked + pending and balances; 49 bank-specific normalizers in `app-gocardless/banks/*` fix payee/date/starting-balance quirks. Provider limits: ~90 days history, 4 syncs/day per bank (docs).
- **Runs in:** sync-server `src/app-gocardless/`; client (loot-core) `accounts/app.ts#linkGoCardlessAccount`, `pollGoCardlessWebToken`.
- **Rebuild effort:** L - many per-bank quirks; low value given closure to new users.
- **Sources:**
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/sync-server/src/app-gocardless/app-gocardless.ts#L91-L330
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/advanced/bank-sync/gocardless.md

### Bank provider: SimpleFIN Bridge

- **Status:** stable
- **What:** US/Canada banks via SimpleFIN Bridge (paid, about $15/year).
- **How it works:** One-time setup token exchanged for an access key stored on server, globally or per budget file (`X-Actual-File-Id`; per-file overrides global). `/transactions` accepts arrays of accounts and start dates (batch sync in one request, 5 min timeout); pending = `pending` flag or `posted == 0` (dated `transacted_at`), booked dated `posted`; `transactionId = id`; payee = SimpleFIN payee, notes = description. Data refreshes about once a day upstream.
- **Runs in:** sync-server `src/app-simplefin/app-simplefin.ts`; client (loot-core) `sync.ts#simpleFinBatchSync`.
- **Rebuild effort:** M - simple REST API, the most rebuild-friendly provider.
- **Sources:**
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/sync-server/src/app-simplefin/app-simplefin.ts#L97-L400
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/advanced/bank-sync/simplefin.md

### Bank provider: Pluggy.ai

- **Status:** stable in code (docs call it experimental; no matching feature flag exists in `FeatureFlag`)
- **What:** Brazilian banks via Pluggy / Meu Pluggy.
- **How it works:** Client ID, secret and comma-separated Item IDs stored on server (per-file credentials supported). Uses `pluggy-sdk`; `booked = status !== 'PENDING'`; `transactionId = id`. Starting balance derived from current balance minus downloaded amounts.
- **Runs in:** sync-server `src/app-pluggyai/`; client (loot-core) `accounts/app.ts#linkPluggyAiAccount`.
- **Rebuild effort:** M - SDK-based, single region.
- **Sources:**
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/sync-server/src/app-pluggyai/app-pluggyai.ts#L39-L320
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/advanced/bank-sync/pluggyai.md

### Bank provider: Enable Banking

- **Status:** stable
- **What:** European PSD2 banks via Enable Banking (successor path to GoCardless).
- **How it works:** One application id + private key per server (global, shared by all budgets). Auth: `/start-auth` (bank, country, consent validity) -> bank redirect -> server `/auth_callback` (HTTPS required) -> client polls `/poll-auth`. Consent lasts at most 90 days, then "Reauthorize". Server forwards the user's IP as `Psu-Ip-Address` (needs `trustedProxies` behind a proxy) to avoid bank rate limits. Statuses BOOK/PDNG etc.; `bookedOnly` when pending import is off. May return no balance, in which case no starting balance row is created.
- **Runs in:** sync-server `src/app-enablebanking/`; client (loot-core) `accounts/app.ts#enableBanking*`.
- **Rebuild effort:** L - OAuth-like redirect flow, JWT signing, consent renewal.
- **Sources:**
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/sync-server/src/app-enablebanking/app-enablebanking.ts#L50-L700
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/advanced/bank-sync/enable-banking.md

### Bank provider: Akahu

- **Status:** stable
- **What:** New Zealand banks via an Akahu personal app.
- **How it works:** App ID token + user access token stored globally on server. `/accounts`, `/transactions` (booked plus `listPendingTransactions`). Starting balance derived like SimpleFIN.
- **Runs in:** sync-server `src/app-akahu/app-akahu.ts`; client (loot-core) `accounts/app.ts#linkAkahuAccount`.
- **Rebuild effort:** M - personal-token API, no redirect flow.
- **Sources:**
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/sync-server/src/app-akahu/app-akahu.ts#L62-L260
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/advanced/bank-sync/akahu.md

### Migration: YNAB4

- **Status:** stable
- **What:** Create a new budget from a zipped YNAB4 `.ynab4` folder.
- **How it works:** Unzips, reads `Budget.ymeta`, picks the device folder with the highest summed knowledge version, parses `Budget.yfull`. Imports accounts, category groups/categories (hidden ones renamed), payees, transactions (cleared/reconciled mapped, splits, transfers resolved by pre-generated ids, Immediate/Deferred income -> Income category), and budget amounts per month. Transactions go through `api/transactions-add` with `learnCategories: true` (so category rules are auto-created) and `runTransfers: false`. Known issue: split payees (fix with "Repair split transactions").
  - Docs vs code: ynab4.md says existing budgets are listed automatically; code and UI require uploading a zip.
- **Runs in:** client (loot-core) `server/importers/ynab4.ts`.
- **Rebuild effort:** M - one-off parser; can run server-side on upload.
- **Sources:**
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/importers/ynab4.ts#L141-L545
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/modals/manager/ImportYNAB4Modal.tsx#L20-L100
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/migration/ynab4.md

### Migration: nYNAB (YNAB API JSON)

- **Status:** stable
- **What:** Create a budget from a YNAB API "get plan" JSON export.
- **How it works:** Steps: accounts, categories (skips Internal Master Category and Credit Card Payments), payees, payee locations, flags -> tags (color mapped, name conflicts resolved), transactions (`imported_id = import_id`, flag tag appended to notes, transfer subtransactions paired by account/date/amount/memo, `learnCategories: true`), scheduled transactions -> schedules (frequency map incl. everyOtherWeek, every4Weeks, twiceAMonth, twiceAYear; always `posts_transaction: false`, amount `is`), monthly budgets (milliunits / 10). Docs cover manual cleanup for credit card debt and "Hold for next month".
  - Docs vs code: migration/index.md says only YNAB4 is officially supported, but an nYNAB importer and docs page exist.
- **Runs in:** client (loot-core) `server/importers/ynab5.ts`.
- **Rebuild effort:** M - large mapping surface, but no runtime coupling.
- **Sources:**
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/importers/ynab5.ts#L110-L1258
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/migration/nynab.md
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/migration/index.md

### Migration: import Actual export

- **Status:** stable
- **What:** Restore a budget from Actual's own export zip (or a zipped legacy desktop budget folder).
- **How it works:** Closes the current budget, writes the zip (`db.sqlite` + `metadata.json`) as a new local budget via `cloudStorage.importBuffer`, clears the `kvcache` tables, loads it, forces spreadsheet computation and tries to upload it to the sync server as a new cloud file. No merging with existing data.
- **Runs in:** client (loot-core) `server/importers/actual.ts`.
- **Rebuild effort:** S (if the new app reads the SQLite file once as a one-time migration) - the schema mapping in this document is the main work.
- **Sources:**
  - https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/importers/actual.ts

## Reports, API and UX

Pinned to commit fe34284882eb7a5e6255df87e246ddc3fbac8598 (packages version 26.12.0). Key architectural fact for this whole section: the sync-server contains zero report, query, dashboard or preference logic. Every report is computed in the browser: desktop-client builds ActualQL queries, sends them over the worker bridge (`send('query')`) to loot-core, which compiles them to SQL and runs them against the full local SQLite copy of the budget. Dashboards, saved reports and synced prefs are ordinary CRDT-synced tables, so they inherit the same multi-device sync behavior as transactions.

### Report data pipeline (shared by all reports)

- **Status:** stable
- **What:** The common machinery every report and widget uses: filter conditions, live/static time frames, and query execution.
- **How it works:** Each report has a `createXSpreadsheet()` function in desktop-client that (1) converts rule-style filter conditions to AQL via `send('make-filters-from-conditions')` (handled by `rules.conditionsToAQL` in loot-core), (2) issues one or more `q('transactions')...` queries via `aqlQuery` -> `send('query')`, (3) post-processes rows in JS (interval bucketing, running balances, legends, sorting). Results are cached only in React state (`useReport`), recomputed on mount or param change. Time frames are stored as `{start, end, mode}` with modes `sliding-window | static | full | lastMonth | lastYear | yearToDate | priorYearToDate | currentQuarter | previousQuarter`; live ranges are resolved at render time (`getLiveRange.ts`). Conditions with `customName` are skipped when building filters. Amounts are integer cents throughout.
- **Runs in:** client. desktop-client `components/reports/spreadsheets/*`; loot-core `server/main.ts` handlers `query` and `make-filters-from-conditions`, executed by `server/aql`.
- **Rebuild effort:** M - server-side equivalents are plain SQL GROUP BY queries; the work is replicating filter-condition semantics and interval bucketing.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/main.ts#L63-L76 , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/queries/aqlQuery.ts , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/reports/useReport.ts , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/types/models/dashboard.ts#L11-L25

### Reports dashboard (pages, widgets, layout, import/export)

- **Status:** stable
- **What:** A customizable grid of report cards; users can have multiple named dashboards, add/remove/resize/drag widgets, copy widgets between dashboards, reset to default, and import/export a dashboard as JSON.
- **How it works:** Two CRDT tables: `dashboard_pages` (`id, name, sort_order, tombstone`) and `dashboard` (one row per widget: `id, dashboard_page_id, type, x, y, width, height, meta JSON, tombstone`). Layout uses `react-grid-layout` with 12 columns and `rowHeight: 100` on desktop; on narrow screens widgets are re-flowed into a 1-column stack sorted by (y, x) and drag/resize is disabled. Edit mode only on desktop. New widgets default to 4x2 (sankey 4x3); server places them after the last widget (wraps when `x + width > 12`). Each layout change sends `dashboard-update` with all widget positions; server only writes rows whose values changed (`isMatch`). Delete of the last remaining page is refused. `dashboard-move` renumbers all pages' `sort_order` to make devices converge. Reset deletes the page's widgets and inserts `DEFAULT_DASHBOARD_STATE` (summary cards, net worth, cash flow, 3 spending cards, calendar, markdown). Export is `{version: 1, widgets: [...]}` where custom-report widgets inline the full saved report; import validates types/integer coords, REPLACES all widgets on the target page, and inserts or overwrites (un-tombstoning) referenced custom reports by id. All mutations are `mutator(undoable(...))`, so Ctrl+Z works and a toast offers undo after import/reset. 14 widget types: `net-worth-card, cash-flow-card, spending-card, crossover-card, budget-analysis-card, markdown-card, summary-card, calendar-card, formula-card, custom-report, sankey-card, balance-forecast-card, age-of-money-card, monte-carlo-card`. Widget config lives entirely in `meta`; opening a card shows the full report, and "Save widget" writes changed settings back to `meta`.
- **Runs in:** both client parts. UI in desktop-client `components/reports/Overview.tsx`, `DashboardSelector.tsx`, `ReportCard.tsx`; persistence in loot-core `server/dashboard/app.ts`. Nothing on sync-server.
- **Rebuild effort:** M - grid layout library plus CRUD for pages/widgets and a JSON import/export; widget types are the real cost.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/reports/index.md , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/dashboard/app.ts#L33-L52 , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/dashboard/app.ts#L277-L441 , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/reports/Overview.tsx#L180-L340 , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/reports/Overview.tsx#L803-L830 , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/shared/dashboard.ts

### Net worth graph

- **Status:** stable
- **What:** Balance of all accounts (on- and off-budget) over time, as a single trend line or stacked per account.
- **How it works:** For each account: one `calculate({$sum: '$amount'})` query for the starting balance before the range, plus one grouped query of sums per interval (`$month`, `$year`, or raw `date` for Daily/Weekly; weekly re-bucketed in JS using `firstDayOfWeekIdx`). Starts one interval before the selected range for the first point, skipped if the earliest transaction is inside the range. Daily/Weekly end clamps to today. Paired internal transfers whose two legs post on different dates are realigned (`alignInternalTransferDates`) so net worth does not blip; missing counterpart legs are fetched with an extra query. Options in widget meta: `conditions`, `timeFrame`, `interval` (Daily/Weekly/Monthly/Yearly), `mode` (trend/stacked). Also per-account "net worth chart" toggles exist as synced prefs (`show-account-{id}-net-worth-chart`).
- **Runs in:** client - desktop-client `reports/spreadsheets/net-worth-spreadsheet.ts`.
- **Rebuild effort:** M - running balances per account per interval are easy in SQL; transfer-date alignment and stacked mode add edge cases.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/reports/spreadsheets/net-worth-spreadsheet.ts#L44-L262 , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/reports/index.md#net-worth-graph

### Cash flow graph

- **Status:** stable
- **What:** Income vs expenses per period for on-budget accounts, with transfers shown separately and an optional running balance line.
- **How it works:** Filters `account.offbudget = false`. Starting balance = sum of all on-budget transactions before range start. Two grouped queries (amount > 0 and amount < 0) grouped by day, or by `$month` when the range exceeds 93 days ("concise" mode), each also grouped by `payee.transfer_acct` so transfer flows are split from real income/expense. End clamps to today. Dashboard card variant uses two plain `calculate` sums and excludes transfers entirely (`payee.transfer_acct: null`). Meta: `conditions`, `timeFrame`, `showBalance`.
- **Runs in:** client - desktop-client `reports/spreadsheets/cash-flow-spreadsheet.tsx`.
- **Rebuild effort:** S - two GROUP BY queries and a running sum.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/reports/spreadsheets/cash-flow-spreadsheet.tsx , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/reports/reports/CashFlow.tsx#L100-L112

### Spending analysis

- **Status:** stable
- **What:** Cumulative day-by-day spending in a month compared to another month, to the month's budget, or to an average of past months.
- **How it works:** Queries via shared `makeQuery` at Daily granularity for the compare month and the compare-to month (assets and debts separately), excluding income categories and off-budget accounts in JS. Modes (`meta.mode`): `single-month` (compare vs compareTo), `budget` (reads `zero_budgets` or `reflect_budgets` for the month depending on budget type, spreads budget evenly per day), `average` (averages over `last-n-months` 3/6/12, `year-to-date`, or `all-time` using `get-earliest-transaction`). `isLive` keeps compare = current month. Result is a cumulative line per day of month.
- **Runs in:** client - desktop-client `reports/spreadsheets/spending-spreadsheet.ts`.
- **Rebuild effort:** M - cumulative daily series plus three comparison modes and budget-table lookup.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/reports/spreadsheets/spending-spreadsheet.ts#L77-L240 , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/types/models/dashboard.ts#L65-L90

### Custom reports

- **Status:** stable
- **What:** Pivot-style report builder: pick a measure, split dimension, interval, date range, filters and chart type; save named reports and place them on dashboards.
- **How it works:** Persisted in the CRDT table `custom_reports` (name unique among non-tombstoned rows; sorted alphabetically). Fields: `mode` (total/time), `groupBy` (Category, Group, Category+Group, Payee, Account, Tag, Interval), `balanceType` (Payment, Deposit, Net, Net Payment, Net Deposit, Budgeted), `interval` (Daily/Weekly/Monthly/Quarterly/Yearly), `graphType` (TableGraph, BarGraph, StackedBarGraph, LineGraph, AreaGraph, DonutGraph, BarLineGraph), `sortBy` (asc/desc/name/budget), `dateRange` presets (This/Last week, This/Last month, Current/Previous quarter, Last 30 days, Last 3/6/12 months, Year to date, Last year, Prior year to date, All time) with live vs static flag, toggles `showEmpty, showOffBudget, showHiddenCategories, showUncategorized, trimIntervals, showTrendLines, includeCurrentInterval`, `tagScope` (all or selected tag ids), plus filter `conditions`. Validation: Budgeted cannot be split by Tag. Query (`makeQuery.ts`): two transaction queries (amount > 0 / < 0) grouped by interval transform (`$day`, `$month` for Monthly+Quarterly, `$year`) x account x payee x category x transfer account (plus `notes` when grouping by Tag), then JS pivots into intervals and groups, computes totals/legend, filters hidden/empty rows, sorts. Budgeted uses `envelope-budget-month`/`tracking-budget-month` per month. Defaults: Last 6 months, total mode, Category, Payment, BarGraph. Extras: PNG snapshot download (`snapdom.toPng`), legend/summary/label toggles stored as local prefs. On mobile the report renders without sidebar/topbar (view only).
- **Runs in:** client - desktop-client `reports/reports/CustomReport.tsx`, `spreadsheets/custom-spreadsheet.ts`, `makeQuery.ts`; persistence in loot-core `server/reports/app.ts`.
- **Rebuild effort:** L - many dimension x measure x chart combinations, per-chart disabled-option matrix (`disabledList.ts`), save/revert flow.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/reports/custom-reports.md , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/reports/ReportOptions.ts , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/reports/spreadsheets/makeQuery.ts , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/reports/spreadsheets/custom-spreadsheet.ts , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/reports/app.ts#L13-L100

### Summary card

- **Status:** stable
- **What:** A single big number for filtered transactions over a time frame: total, per-month average, per-year average, per-transaction average, or percentage of another filtered total.
- **How it works:** One query: transactions in date range + filters, `select(date, $sum amount, $count)`, grouped by date for monthly/yearly averages. `avgPerMonth` divides by number of months in range, `avgPerYear` by years, `avgPerTransact` by count. `percentage` runs a second query with its own `divisorConditions` (optionally all-time range) and divides. Stored as `meta.content` JSON string with `type` and `fontSize`. No implicit exclusion of transfers or off-budget: only what the user's filters say.
- **Runs in:** client - desktop-client `reports/spreadsheets/summary-spreadsheet.ts`.
- **Rebuild effort:** S - one or two aggregate queries.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/reports/spreadsheets/summary-spreadsheet.ts , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/types/models/dashboard.ts#L432-L460

### Calendar card

- **Status:** stable
- **What:** Month-grid calendars showing daily income and expense totals; clicking a day lists that day's transactions.
- **How it works:** Two queries grouped by `date` (amount < 0 and amount > 0) over whole months covering the time frame, with user filters only (transfers and off-budget not excluded by default). JS splits into one calendar per month with per-month totals. Day click filters an embedded transaction list (desktop and mobile variants).
- **Runs in:** client - desktop-client `reports/spreadsheets/calendar-spreadsheet.ts`, `reports/reports/Calendar.tsx`.
- **Rebuild effort:** S - one grouped query and a calendar component.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/reports/spreadsheets/calendar-spreadsheet.ts , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/reports/index.md#calendar-card

### Text widget (markdown card)

- **Status:** stable
- **What:** Free-form Markdown box for headings and notes on a dashboard.
- **How it works:** `meta.content` Markdown and `text_align`. Rendered with `react-markdown` + `remark-gfm` + `remark-breaks` + `rehype-external-links`. No data access.
- **Runs in:** client - desktop-client `reports/reports/MarkdownCard.tsx`.
- **Rebuild effort:** S - a Markdown renderer and a textarea.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/reports/reports/MarkdownCard.tsx , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/reports/index.md#text-widget

### Crossover point (FI projection)

- **Status:** stable (no flag in code; documented as built-in)
- **What:** Projects when passive income from selected investment accounts (balance x safe withdrawal rate) will exceed projected expenses.
- **How it works:** Inputs in meta: `expenseCategoryIds`, `incomeAccountIds`, `safeWithdrawalRate` (default 0.04), `estimatedReturn` (else historical growth of the selected accounts, which includes contributions), `expectedContribution` (monthly), `projectionType` (`hampel` = Hampel filter on monthly expenses using median +/- 1.4826 x MAD x threshold then median, `median`, `mean`), `expenseAdjustmentFactor`. Queries monthly expense sums per category and account balances via AQL, then projects forward month by month until crossover. Docs omit `expectedContribution` and `expenseAdjustmentFactor`.
- **Runs in:** client - desktop-client `reports/spreadsheets/crossover-spreadsheet.ts`.
- **Rebuild effort:** M - straightforward math, but several projection options and a long-horizon chart.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/reports/index.md#crossover-point , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/reports/spreadsheets/crossover-spreadsheet.ts#L25-L110

### Age of Money

- **Status:** stable (promoted in 26.8.x per release notes; missing from the reports docs page)
- **What:** YNAB-style "age of money": how many days old the money you spend is.
- **How it works:** On-budget transactions only. Inflows (any positive amount, including refunds and transfers in from off-budget or from filtered-out on-budget accounts) become FIFO "buckets" sorted by date; each outflow consumes from the oldest bucket; age = expense date minus bucket date. Reported value is the average of the last 10 expense ages up to each period (daily/weekly/monthly granularity); trend = last vs previous point; flags `insufficientData` when inflows cannot cover outflows. Supports filters and time frame.
- **Runs in:** client - desktop-client `reports/spreadsheets/age-of-money-spreadsheet.ts`.
- **Rebuild effort:** S - FIFO over two sorted lists; transfer inclusion rules are the only subtle part.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/reports/spreadsheets/age-of-money-spreadsheet.ts#L40-L140 , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/releases.md

### Formula card (Excel formula mode)

- **Status:** experimental (`formulaMode`)
- **What:** A dashboard card showing the result of an Excel-style formula over named transaction queries, account balances and budget values; same flag enables formulas in rule actions.
- **How it works:** Formulas start with `=` and are evaluated with HyperFormula in the browser. The card stores `meta.formula`, optional `colorFormula`, font sizing, and `meta.queries` = named `{conditions, conditionsOp, timeFrame}` definitions. Before evaluation the hook prefetches every referenced query: `QUERY("name")` = `calculate({$sum: '$amount'})` converted to decimal, `QUERY_COUNT` = `$count`, `BALANCE_OF("Account")` = account sum, `BUDGET_QUERY(dimension, categories, startMonth, endMonth)` iterates `envelope-budget-month` per month (dimensions budgeted, spent, balance_start, balance_end, goal), plus `QUERY_EXTRACT_CATEGORIES/TIMEFRAME_START/TIMEFRAME_END`, `INTEGER_TO_AMOUNT` and the standard Excel library. Formatting functions read number-format/currency prefs via `formula-load-user-preferences`.
- **Runs in:** client - desktop-client `hooks/useFormulaExecution.ts`, `reports/reports/Formula*.tsx`; custom functions in loot-core `shared/formulas/customFunctions.ts`; prefs in loot-core `server/formulas`.
- **Rebuild effort:** L - embedding a spreadsheet engine plus a query-definition UI and editor with autocomplete.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/experimental/formulas.md , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/hooks/useFormulaExecution.ts#L270-L460 , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/formulas/customFunctionsPreferences.ts

### Sankey report

- **Status:** experimental (`sankeyReport`)
- **What:** Flow diagram of money: Spent view (income payees -> accounts -> category groups -> categories) or Budgeted view (to-budget -> groups -> categories).
- **How it works:** Large client-side builder (about 2,200 lines). Spent mode aggregates transactions via AQL grouped by payee/account/category; Budgeted mode reads `api/budget-month` per month. Options: `topNcategories` (excess merged into "Other" nodes, also auto-reduced to fit height), `categorySort` (per-group, global, budget-order), `showPercentages`, `groupAccounts`, `showTransfers`, `layerFrom`/`layerTo` to crop layers. Negative flows cannot be drawn, so totals can differ from the budget page.
- **Runs in:** client - desktop-client `reports/spreadsheets/sankey-spreadsheet.ts`, `graphs/SankeyGraph.tsx`.
- **Rebuild effort:** L - node/link construction with many edge cases (negative balances, Other buckets, transfers).
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/experimental/sankey-report.md , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/reports/spreadsheets/sankey-spreadsheet.ts

### Balance forecast report

- **Status:** experimental (`balanceForecastReport`)
- **What:** Projects future account balances from posted history plus expanded scheduled transactions, or (tracking budgets) from monthly budgeted income/expense.
- **How it works:** The only report with server-style logic inside loot-core: `generateForecast` resolves accounts (account-group conditions expanded), computes starting balance from posted transactions, expands active schedules into future occurrences up to the end date, runs schedule rules against simulated transactions, generates both legs for transfer schedules, optionally includes accountless schedules under a synthetic "unassigned" account, then walks day by day producing `dataPoints` (balance, contributing transactions) and `lowestBalance`. `source: 'tracking-budget'` (tracking files only) projects monthly from budgeted amounts, ignoring filters. UI supports multiple named series, daily/monthly granularity, `monthsFromToday` rolling duration.
- **Runs in:** client - loot-core `server/forecast/*` (in the browser worker); UI in desktop-client `reports/reports/BalanceForecast.tsx`.
- **Rebuild effort:** L - depends on a correct schedule-recurrence and rule engine; projection itself is M.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/experimental/balance-forecast-report.md , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/forecast/app.ts#L59-L190 , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/types/models/forecast.ts

### Budget analysis report

- **Status:** experimental (`budgetAnalysisReport`)
- **What:** Budgeted, spent, overspending adjustment and cumulative balance over months for selected categories, as line or bar chart, with CSV export.
- **How it works:** Calls `envelope-budget-month` for each month in range (plus the prior month for opening balance) and sums the per-category budgeted/spent/leftover cells for categories matching the filter; when a category has rollover-overspending off, negative balances are zeroed and accumulated into the "Overspending Adjustment" series. Only uses the envelope month endpoint (no tracking-budget variant). Options: Line/Bar, showBalance, balanceOnly, showHiddenCategories, interval.
- **Runs in:** client - desktop-client `reports/spreadsheets/budget-analysis-spreadsheet.ts`, `budget-analysis-export.ts`.
- **Rebuild effort:** M - needs the budget engine's per-month cell values; aggregation is simple.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/experimental/budget-analysis-report.md , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/reports/spreadsheets/budget-analysis-spreadsheet.ts#L180-L360

### Monte Carlo analysis

- **Status:** experimental (`monteCarloReport`)
- **What:** Retirement drawdown simulator: success rate of a spending plan across thousands of simulated market paths.
- **How it works:** Pure in-browser simulation (`monteCarloSimulation.ts`, about 3,250 lines), seeded RNG (default seed 1234), 1,000-10,000 runs (default 5,000). Config in widget meta: pots (balance or live balance of a linked account, allocation preset or custom mix, return/volatility, fees, access age, tax, investment phases/glide paths), return model (normal, historical bootstrap, block bootstrap, historical sequence using US data from 1928), withdrawal strategy (proportional, sequential, best-performer, target-mix), withdrawal rules (guardrails, ratcheting, floor-ceiling, boundaries), spending phases, contributions, income streams, lump sums, inflation, flat or banded tax, ages. Only budget data used is account balances.
- **Runs in:** client - desktop-client `reports/reports/monte-carlo/*`.
- **Rebuild effort:** L - a full financial-planning engine; largely independent of budgeting.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/experimental/monte-carlo-analysis.md , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/reports/reports/monte-carlo/monteCarloSimulation.ts#L360-L385 , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/types/models/dashboard.ts#L130-L395

### @actual-app/api (Node and browser package)

- **Status:** stable (browser build marked experimental in docs)
- **What:** The only official programmatic interface: an npm library, not an HTTP API. Used for importers, exporters and automation.
- **How it works:** `init()` boots the entire loot-core engine in-process (Node) or in an inlined Web Worker with sqlite-wasm (browser; data in OPFS or IndexedDB). `downloadBudget(syncId, {password})`: if no local copy in `dataDir`, fetches the full budget file from the sync-server and opens it; if present, loads it and runs a CRDT sync. Every write method (e.g. `addTransactions`, `importTransactions`, `updateCategory`) goes through the same mutator/CRDT message path as the UI and is pushed to the server by `sync()` or `shutdown()` (which syncs then closes). So every API script is one more CRDT replica. Method groups: budgets (`getBudgetMonth(s)`, `setBudgetAmount`, `setBudgetCarryover`, holds, templates), transactions (`add`, `import` with reconciliation and rules, `get`, `update`, `delete`, `merge`), accounts and account groups, categories and groups, payees (incl. merge), tags, rules, schedules, notes, preferences, dashboards and widgets, `aqlQuery`/`runQuery` (deprecated), `runImport`, `importBudget`/`exportBudget` (zip), `runBankSync`, `batchBudgetUpdates`, `getIDByName`, `getServerVersion`, `utils.amountToInteger/integerToAmount`. `init()` also returns `internal.send` exposing every loot-core handler. Auth: server password, or `sessionToken` (session token or budget-scoped API key). Errors carry `code` (`network-failure`, `invalid-password`, `token-expired`, `budget-not-found`, `missing-key`, `decrypt-failure`, etc.).
- **Runs in:** client (embedded loot-core in the caller's process) - `packages/api/index.ts`, `methods.ts`, `index.browser.ts`, loot-core `server/api.ts`; sync-server only serves file download and CRDT sync.
- **Rebuild effort:** M - in a server-first app this becomes a REST/JSON API over the server DB; breadth (~80 methods) is the cost, not complexity.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/api/index.md , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/api/reference.md , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/api/index.ts , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/api/methods.ts , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/api/index.browser.ts , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/api.ts#L249-L354

### ActualQL (AQL query language)

- **Status:** stable (docs self-described as "mostly undocumented")
- **What:** A JSON/JS query builder over the budget's tables, used internally by every report and exposed via the API and CLI.
- **How it works:** `q(table).filter({...}).select([...]).groupBy(...).orderBy(...).limit/offset().calculate(...).options({splits})`. Compiler turns it into SQLite SQL against views. Dotted paths auto-join (`category.name`, `payee.transfer_acct.offbudget`). Filter ops in code: `$eq, $ne, $lt, $lte, $gt, $gte, $oneof, $like, $notlike, $regexp, $notregexp`, combinators `$and/$or`, `$transform` on a field. Functions: aggregates `$sum, $count`, plus `$sumOver, $substr, $lower, $neg, $abs, $idiv, $id, $day, $month, $year, $condition, $nocase, $literal`. `splits` option: `inline` (default, children only), `grouped` (parents with `subtransactions`), `all`. Tables: transactions, payees, accounts, account_groups, categories, category_groups, schedules, rules, notes, preferences, transaction_filters, custom_reports, reflect_budgets, zero_budgets, dashboard_pages, dashboard, payee_locations, and more.
- **Runs in:** client - loot-core `server/aql/compiler.ts`, `server/aql/schema/index.ts`; query builder in `shared/query`.
- **Rebuild effort:** L to replicate; recommend not cloning it and exposing plain filtered REST endpoints or SQL views instead.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/api/actual-ql/index.md , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/api/actual-ql/functions.md , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/api/actual-ql/examples.md , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/aql/compiler.ts#L544-L750 , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/aql/schema/index.ts#L35-L230

### CLI (@actual-app/cli)

- **Status:** stable
- **What:** `actual <resource> <verb>` command-line tool for listing and modifying accounts, budgets, categories, transactions, payees, tags, rules, schedules, running AQL queries, and triggering bank sync. Distinct from the server CLI `actual-server` (hosting).
- **How it works:** Thin wrapper over `@actual-app/api` (Node 22+). Config from env (`ACTUAL_SERVER_URL`, `ACTUAL_SYNC_ID`, `ACTUAL_PASSWORD`, `ACTUAL_SESSION_TOKEN`, `ACTUAL_ENCRYPTION_PASSWORD`, `*_FILE` variants), flags, or cosmiconfig (`.actualrc`, `~/.config/actual/config`). Every invocation: `api.init`, then a local cache decision (`decideSyncAction`): download if no cache or server/syncId changed; sync if mutating, `--refresh`, encrypted, or older than `ACTUAL_CACHE_TTL` (default 60 s); else load the cached local copy. Shared/exclusive file lock on the budget dir (`ACTUAL_LOCK_TIMEOUT` 10 s, `ACTUAL_NO_LOCK`). Mutating commands push via `api.sync()` afterwards. Output `json` (raw cents), `table`, `csv` (decimal). `query run` takes `--table --select --filter/--where --order-by --limit --offset --count --last N` or a JSON file/stdin.
- **Runs in:** client (CLI process embeds loot-core) - `packages/cli/src/*`.
- **Rebuild effort:** M - straightforward once a REST API exists.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/api/cli.md , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/cli/src/connection.ts , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/cli/src/cache.ts#L88-L107 , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/install/cli-tool.md

### API keys (budget-scoped)

- **Status:** stable
- **What:** Named keys created in Settings -> Security -> API keys, used instead of the server password by the API/CLI.
- **How it works:** `POST /api-keys` (needs a normal session) with `name` (<= 100 chars), `fileIds` (one or more budgets the user can access) and optional permission `bank-sync-global`. Key format `actual_` + 32 random bytes base64url; only the SHA-256 hash is stored (`api_keys`, `api_key_budgets`, `api_key_permissions` in the account DB). Shown once. `GET` lists, `DELETE /:id` revokes. Accepted only on endpoints that call `validateBudgetSession`: `/sync` (full CRDT read/write to listed files), `/account` validation, and bank-sync routes (budget-specific unless `bank-sync-global`). No expiry, no read-only scope. Encrypted budgets still need the encryption password client-side.
- **Runs in:** sync-server - `app-api-keys.ts`, `util/validate-budget-session.ts`; UI in desktop-client `settings/ApiKeys.tsx`.
- **Rebuild effort:** S - hashed token table plus middleware.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/sync-server/src/app-api-keys.ts , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/sync-server/src/util/validate-budget-session.ts , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/api/index.md#api-keys

### Community scripts and escape hatches

- **Status:** stable (community, unsupported)
- **What:** Docs ship one SQL recipe (link historical transfers after migration) and a list of community projects (importers, userscripts, HTTP wrappers).
- **How it works:** The recipe is run directly against an extracted `db.sqlite` backup (match opposite amounts on different accounts within 3 days, set `transferred_id`), then re-imported. In the browser, `window.$send`, `window.$query`, `window.$q` are exposed for console scripting.
- **Runs in:** client / offline SQLite file - docs only; `desktop-client/src/index.tsx` globals.
- **Rebuild effort:** S - not a feature to rebuild; a server-first app gets this for free via SQL/REST.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/advanced/scripts/modify-transfers.md , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/community-repos.md , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/index.tsx#L87-L89

### Preference scopes and experimental feature toggles

- **Status:** stable mechanism; individual flags experimental
- **What:** Settings -> Experimental lists opt-in features; all other settings fall into four storage scopes.
- **How it works:** Scopes: (1) SyncedPrefs, rows in the budget's `preferences` table, written by `preferences/save` (undoable, CRDT-synced to every device of that budget): budgetType, dateFormat, numberFormat, hideFraction, firstDayOfWeekIdx, isPrivacyEnabled, currency prefs, sidebar menu/start page, per-account and import prefs, and every `flags.*`; (2) MetadataPrefs in `metadata.json` (budget name, ids, encrypt key id); (3) GlobalPrefs per device (`global-store.json` / browser storage): language, theme, custom themes and CSS, update/news toggles; (4) LocalPrefs in localStorage (collapsed groups, report legend toggles, sidebar width); plus ServerPrefs on the sync-server (`flags.plugins`). Feature flags default to false (`useFeatureFlag`). Current flags: `goalTemplatesEnabled` (+`goalTemplatesUIEnabled`), `actionTemplating` (marked deprecated in UI), `formulaMode`, `currency`, `mobileCalculator`, `newSidebarUI`, `sankeyReport`, `balanceForecastReport`, `budgetAnalysisReport`, `monteCarloReport`, `nativeAppFeatures` (native app only). Because flags are synced prefs, enabling one on any device enables it for the budget everywhere.
- **Runs in:** client - loot-core `server/preferences/app.ts`, `types/prefs.ts`; desktop-client `settings/Experimental.tsx`, `hooks/useFeatureFlag.ts`.
- **Rebuild effort:** S - a key/value prefs table per user and per budget.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/types/prefs.ts , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/preferences/app.ts , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/settings/Experimental.tsx#L160-L268 , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/hooks/useFeatureFlag.ts , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/experimental/index.md

### Formatting (number format, decimals, date format, first day of week)

- **Status:** stable
- **What:** Display-only formatting for amounts and dates.
- **How it works:** Synced prefs. `numberFormat`: `comma-dot` (1,000.33, default), `dot-comma` (1.000,33), `space-comma` (narrow no-break space thousands), `apostrophe-dot` (1'000.33), `comma-dot-in` (Indian 1,00,000.33). `hideFraction` true/false. `dateFormat`: MM/dd/yyyy (default), dd/MM/yyyy, yyyy-MM-dd, MM.dd.yyyy, dd.MM.yyyy, dd-MM-yyyy. `firstDayOfWeekIdx` '0'..'6' (default Sunday), used by weekly report intervals and date pickers. Storage is always integer cents regardless.
- **Runs in:** client - desktop-client `settings/Format.tsx`; formatter in loot-core `shared/util.ts`.
- **Rebuild effort:** S - `Intl.NumberFormat`/date-fns options.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/settings/Format.tsx#L21-L80 , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/shared/util.ts#L279-L293 , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/settings/index.md#formatting

### Currency setting

- **Status:** experimental (`currency`)
- **What:** Pick a display currency for the budget (symbol, position, spacing).
- **How it works:** One currency per budget, display only: no per-account currency, no FX conversion. ~57 currencies in `shared/currencies.ts` with symbol, decimals, default number format and symbol-first flag. Choosing one also overwrites `numberFormat`, `hideFraction` (0-decimal currencies like JPY), `currencySymbolPosition`, `currencySpaceBetweenAmountAndSymbol`; these remain editable afterwards. Section hidden unless the flag is on.
- **Runs in:** client - desktop-client `settings/Currency.tsx`; loot-core `shared/currencies.ts`.
- **Rebuild effort:** S - a lookup table and format options.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/settings/Currency.tsx#L80-L140 , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/shared/currencies.ts

### Language (i18n)

- **Status:** stable
- **What:** UI language selector; community translations via Weblate.
- **How it works:** i18next + react-i18next with lazy-loaded JSON bundles from `/locale/*.json` (Vite `import.meta.glob`). Locale files come from a separate translations repo cloned at build time; incomplete languages are deleted by `bin/remove-untranslated-languages`. Falls back from region to base language to `en`. Stored as GlobalPref `language` (per device).
- **Runs in:** client - desktop-client `i18n.ts`, `languages.ts`, `settings/LanguageSettings.tsx`.
- **Rebuild effort:** M - cheap to wire, expensive to extract and maintain strings app-wide.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/i18n.ts , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/languages.ts , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/settings/index.md#language

### Themes and custom themes

- **Status:** stable (a leftover `customThemes` flag exists in types but nothing reads it)
- **What:** Built-in Light, Dark, Midnight, Auto (follows OS, with a chosen dark variant); install community themes from a catalog; paste custom CSS overrides.
- **How it works:** Themes are sets of `--color-*` CSS custom properties. GlobalPrefs (per device): `theme`, `preferredDarkTheme`, `installedCustomLightTheme`, `installedCustomDarkTheme` (separate custom themes for light/dark in Auto), `customCssOverride` (applied on top of any theme). Catalog JSON fetched from `raw.githubusercontent.com/actualbudget/actual/<branch>/.../customThemeCatalog.json`; each theme's `actual.css` fetched from its GitHub repo. Validation allows exactly one `:root { --x: value; }` block, no other selectors or at-rules, `var(--name)` without fallbacks. Derived tokens: setting `--color-accent` or status colors computes contrast/hover/subtle variants unless overridden. Variable reference page lists every token per built-in theme.
- **Runs in:** client - desktop-client `style/theme.tsx`, `style/customThemes.ts`, `hooks/useThemeCatalog.ts`, `settings/Themes.tsx`, `settings/ThemeInstaller.tsx`.
- **Rebuild effort:** S for light/dark/auto via CSS variables; M with catalog, validation and derived accent colors.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/custom-themes.md , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/custom-themes-variables.md , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/style/theme.tsx#L20-L50 , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/hooks/useThemeCatalog.ts

### Sidebar settings (menu items and start page)

- **Status:** stable
- **What:** Choose which pages appear in the sidebar (default Budget, Reports, Schedules), drag to reorder, and pick the start page; hidden pages move into the Settings nav.
- **How it works:** Synced prefs `sidebar-menu-items` and `sidebar-start-page` (so per budget, all devices). `StartPageRedirect` routes `/` to the chosen page. Not shown on narrow screens and not applied to the mobile layout.
- **Runs in:** client - desktop-client `settings/SidebarSettings.tsx`, `hooks/useSidebarMenu.ts`.
- **Rebuild effort:** S - a list pref and a redirect.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/settings/index.md#sidebar , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/settings/index.tsx#L294-L330

### Redesigned sidebar

- **Status:** experimental (`newSidebarUI`)
- **What:** New left navigation with account groups, drag-and-drop ordering, account search, collapsible sections, per-account bank-sync status and section totals.
- **How it works:** Account groups are a CRDT table (`account_groups`, also exposed in the API); a group appears only if it has accounts and can span on/off-budget sections. Collapsed state is per device. Turning the flag off keeps groups. Extra sidebar-redesign CSS layer is applied to the theme.
- **Runs in:** client - desktop-client sidebar components; loot-core `server/account-groups`.
- **Rebuild effort:** M - grouping model plus drag-and-drop tree UI.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/experimental/redesigned-sidebar.md , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/style/theme.tsx#L9

### Budget type switch

- **Status:** stable
- **What:** Toggle a budget between envelope and tracking budgeting.
- **How it works:** Sets synced pref `budgetType` to the other value, then `send('reset-budget-cache')` to rebuild the spreadsheet cells; data tables `zero_budgets` (envelope) and `reflect_budgets` (tracking) both persist, so switching back keeps prior amounts. Budgeting semantics are covered in the budgeting section.
- **Runs in:** client - desktop-client `settings/BudgetTypeSettings.tsx`; loot-core budget engine.
- **Rebuild effort:** S for the switch itself (cost lies in supporting two budget engines).
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/settings/BudgetTypeSettings.tsx#L16-L30 , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/settings/index.md#budgeting-method

### Security, data and troubleshooting settings

- **Status:** stable
- **What:** Encryption toggle, export, backups (desktop app), budget/sync IDs, reset budget cache, reset sync, repair split transactions, browser storage engine, app lock (native app).
- **How it works:** Encryption opens the `create-encryption-key` modal (E2E encryption of sync data). Export calls `export-budget` -> zip of `db.sqlite` (kvcache tables cleared) + `metadata.json`, the same format used for the sync-server file upload. Backups only in Electron. Reset cache -> `reset-budget-cache`. Reset sync re-uploads the local file as a new sync baseline. Repair -> `tools/fix-split-transactions`. Storage engine (web only) shows/changes OPFS vs in-memory+IndexedDB vs legacy absurd-sql. App lock only on the native mobile app behind `nativeAppFeatures`. Security group only renders with a server URL or app lock; API keys only with a server and an open budget. Details of encryption and sync reset belong to the sync section; most of these exist only because data lives on the client.
- **Runs in:** client - desktop-client `settings/{Encryption,Export,Backups,Reset,RepairTransactions,StorageBackendToggle,AppLockSettings}.tsx`; loot-core handlers.
- **Rebuild effort:** S - server-first needs only export (DB dump/CSV) and possibly backups; cache/sync/storage tools disappear.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/settings/index.tsx#L300-L345 , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/settings/index.md#advanced-settings

### Notifications (update notice and in-app news)

- **Status:** stable
- **What:** Optional "new version available" notice, a bell with unread count, a Notifications page with release and blog cards, and a one-time post-update toast.
- **How it works:** Feed fetched client-side from `raw.githubusercontent.com/actualbudget/actual/master/packages/desktop-client/src/data/news.json` (override `REACT_APP_NEWS_FEED_URL`). Read state = GlobalPref `lastSeenNewsDate` (per device). `showNewsFeed` off hides everything and stops fetching; `notifyWhenUpdateIsAvailable` controls the version notice. Separate from transient in-app toasts (`addNotification` in Redux) used for errors and undo prompts.
- **Runs in:** client - desktop-client `news/fetchNewsFeed.ts`, `hooks/useNewsFeed.ts`, `components/news/NotificationsPage.tsx`.
- **Rebuild effort:** S - optional; a static JSON feed.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/notifications.md , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/news/fetchNewsFeed.ts#L10-L40

### Keyboard shortcuts and command palette

- **Status:** stable
- **What:** Global, budget-page and account-page shortcuts, a searchable shortcut help modal (`?` -> Help -> Keyboard shortcuts), and a Ctrl/Cmd+K command palette.
- **How it works:** Bindings are scattered: raw `keydown` listeners (`index.tsx`: Ctrl/Cmd+O close budget, Ctrl/Cmd+Z undo, +Shift redo, ignored when an input is focused; `GlobalKeys.ts`: Meta+1/2/3 budget/reports/accounts and Cmd+, settings, desktop (Electron) app only, returns early in browsers; `CommandBar.tsx`: Ctrl/Cmd+K) plus ~31 `react-hotkeys-hook` usages with scopes (Shift+Ctrl/Cmd+P privacy, `?` help). The modal is a static catalog in `KeyboardShortcutModal.tsx`: budget page (Enter/Shift+Enter move, 0 current month, left/right arrows prev/next month, Shift+T overwrite with templates when goal templates are on), account page (B bank sync, I import, T add, F find), selection (A, Space, J/K, arrows), editing (Enter, Tab, Shift variants, Ctrl+Enter add and close, Ctrl+Shift+Enter turn into schedule), bulk actions on selection (E date, P payee, N notes, C category, M amount, L cleared, A account, S schedule, F filter, D delete, U duplicate, G merge, R make transfer from two selected). Command palette searches navigation targets, accounts (with balances), dashboards, saved custom reports, and help actions.
- **Runs in:** client - desktop-client `index.tsx`, `components/GlobalKeys.ts`, `components/CommandBar.tsx`, `components/modals/KeyboardShortcutModal.tsx`.
- **Rebuild effort:** M - each shortcut is small but they are spread across the transaction table and budget grid.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/modals/KeyboardShortcutModal.tsx#L160-L440 , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/index.tsx#L126-L150 , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/CommandBar.tsx#L140-L250 , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/GlobalKeys.ts , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/getting-started/tips-tricks.md

### Undo / redo

- **Status:** stable
- **What:** Ctrl/Cmd+Z and Ctrl/Cmd+Shift+Z undo/redo most data changes, and the UI navigates back to where the change happened.
- **How it works:** In-memory, per-session history inside loot-core: every applied batch of CRDT messages is appended with the pre-change row snapshots (`oldData`) when inside an `undoable()` handler. History is a list of markers (one per user action) and message batches, capped at 20 actions, truncated on new action after undo, cleared on budget close; not persisted and not shared across devices or tabs. Undo builds inverse messages: restore old column values, or for rows that did not exist set `tombstone = 1`; budget cells reset to 0/null; notes to null. Redo replays originals and resurrects (tombstone = 0) created rows. Inverse messages get fresh HLC timestamps and are sent as normal CRDT messages, so an undo is itself a new synced write (it can overwrite a newer edit from another device). Client throttles calls (100 ms) and uses `undoTag` to restore the originating page/modal.
- **Runs in:** client - loot-core `server/undo.ts`, hooked from `server/sync/index.ts`; desktop-client `undo/index.ts`, `global-events.ts`.
- **Rebuild effort:** M - server-first options: per-user command log with inverse operations, or an audit table with revert.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/undo.ts#L14-L274 , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/sync/index.ts#L555-L560 , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/undo/index.ts

### Privacy mode (hide amounts)

- **Status:** stable
- **What:** Eye icon in the title bar or Shift+Ctrl/Cmd+P scrambles amounts on screen for screenshots and screen sharing; hovering reveals a value.
- **How it works:** Synced pref `isPrivacyEnabled` (so it toggles on every device using the budget after sync). `PrivacyFilter` wraps amount components: when active, renders the real content at opacity 0 and an overlay copy in the "Redacted Script" font with non-alphanumerics replaced by `*`; CSS hover swaps them. Purely visual; exports and API untouched. Components can opt out via `activationFilters`.
- **Runs in:** client - desktop-client `components/PrivacyFilter.tsx`, `components/Titlebar.tsx`.
- **Rebuild effort:** S - a CSS blur/redaction class toggled by a pref (make it per-device).
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/PrivacyFilter.tsx#L40-L150 , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/Titlebar.tsx#L74-L90 , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/getting-started/tips-tricks.md#scramble-hide

### Mobile UI

- **Status:** stable (mobile calculator experimental `mobileCalculator`; native app features `nativeAppFeatures`)
- **What:** Same web app with a responsive narrow layout and bottom tab bar (Budget, Transaction, Accounts, Reports, Schedules, Settings); also packaged as Capacitor iOS/Android apps (`packages/mobile-client`).
- **How it works:** Routes use `NarrowAlternate` to swap in `components/mobile/*` pages at narrow width: budget (per-category sheets for budget/transfer/notes, month menu, to-budget actions), accounts and account transaction lists (on/off budget, all), transaction edit form, category transactions, uncategorized list, schedules, payees, rules, tags, bank sync accounts and edit, pull-to-refresh to sync. Reports: dashboards are viewable as a single column with dashboard switcher, but no edit mode, no add widget, no drag/resize; custom reports render without the option sidebar/topbar (view only); Sankey docs warn of limited mobile support. Sidebar settings are hidden on mobile. Calculator keypad for amount entry behind a flag. All mobile pages use the same local loot-core engine and CRDT sync as desktop.
- **Runs in:** client - desktop-client `components/mobile/*`, `components/FinancesApp.tsx`, `components/responsive`; native shell in `packages/mobile-client`.
- **Rebuild effort:** L - a second set of screens for every core workflow.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/FinancesApp.tsx#L278-L606 , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/mobile/MobileNavTabs.tsx#L120-L160 , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/reports/Overview.tsx#L505-L560 , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/mobile-client/package.json

### Plugins (plugins-service)

- **Status:** experimental, not user-facing (`flags.plugins` server pref, toggle disabled)
- **What:** Groundwork for client-side plugins; the toggle reads "Client-Side plugins (soon)".
- **How it works:** `plugins-service` is a Workbox service worker that precaches assets and serves in-memory plugin files under `/plugin-data/<slug>/<file>` from files posted to it. The settings toggle only renders when `localStorage.devEnableServerPrefs === 'true'`, needs a server, and is disabled. GlobalPrefs keep `plugins` and `pluginThemes` placeholders. No plugin API is exposed to users.
- **Runs in:** client - `packages/plugins-service/src/plugin-service-worker.ts`; server pref via sync-server.
- **Rebuild effort:** S - nothing to rebuild; skip.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/plugins-service/src/plugin-service-worker.ts , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/settings/Experimental.tsx#L254-L268

### Docs vs code discrepancies (this section)

- **Status:** n/a
- **What:** Places where the docs and code at this commit disagree; code was trusted above.
- **How it works:** (1) `reports/index.md` omits Age of Money, a stable unflagged widget. (2) `custom-reports.md` documents 3 types and 5 splits; code has 6 balance types (adds Net Payment, Net Deposit, Budgeted), 7 group-bys (adds Category+Group, Tag, Interval), 7 graph types (adds StackedBar, BarLine), sort, trend lines, trim intervals, tag scope. (3) ActualQL docs list `$regex`; the compiler implements `$regexp`/`$notregexp` only, and docs omit `$substr, $lower, $neg, $abs, $idiv, $nocase, $sumOver, $condition, $literal, $day`. (4) ActualQL docs teach `runQuery`, which `methods.ts` marks deprecated for `aqlQuery`. (5) CLI docs say to aggregate by month locally, but AQL groupBy supports `{ $month: '$date' }` (reports rely on it). (6) `customThemes` flag is still declared and defaulted but has no toggle or reader. (7) `getDashboardWidgetItems.ts` is dead code (only its test imports it) with a `crossoverReportEnabled` switch; the real menu is inlined in `Overview.tsx`. (8) Several docs still say "Settings -> Show advanced settings -> Experimental features" while the UI now has separate Advanced and Experimental nav sections.
- **Runs in:** n/a
- **Rebuild effort:** n/a
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/api/actual-ql/index.md , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/aql/compiler.ts#L733-L748 , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/api/methods.ts#L138-L148 , https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/reports/getDashboardWidgetItems.ts

## Sync, data model and platform

Scope note: everything below is from commit fe34284 (master, 2026-12-05, package version 26.12.0). Labels used in the duplicates section: "documented" = stated in the user docs, in UI text, or in an explicit code comment; "inferred from code" = derived by reading the cited code paths, not runtime-verified. Link base for all sources: `https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/`.

### Architecture: where code runs

- Local-first: every device holds the full budget as a SQLite file and runs the whole "backend" (`packages/loot-core/src/server`) locally. The sync-server never executes budget logic; it stores opaque CRDT messages plus a periodic file snapshot (FAQ: the server has "an archival backup of some point-in-time as well as messages").
- Web app: loot-core runs in a dedicated Web Worker. On desktop browsers a SharedWorker coordinator gives each open budget one "leader" tab whose Worker owns the DB; other tabs on that budget are followers whose requests are routed to the leader. On iOS, Android, Playwright and the OpenID callback page the app forces a direct Worker per tab (`forceDirectWorker`).
- Web SQLite engines (one choice per origin, stored in localStorage `actual:storage-backend`, overridable once via `?storage=`):
  - `opfs` (default in this commit): official sqlite-wasm on an OPFS SyncAccessHandle pool (`actual/pools/`). Needs Chrome/Edge 108, Firefox 111, Safari 16.4, secure context.
  - `memory-idb`: sqlite-wasm in memory, whole file saved to IndexedDB lazily (about once a second, plus flush on `visibilitychange` hidden / `pagehide`). Automatic fallback where OPFS sync handles are missing (older browsers, Safari private mode).
  - `legacy`: sql.js over absurd-sql (IndexedDB blocks); needs SharedArrayBuffer, so COOP/COEP headers. Kept "for one release".
  - Web Locks per budget (`actual-budget:<dir>`): sqlite-wasm stores take it exclusively (10 s wait, then `BudgetInUseError` = "already open in another tab"); the legacy engine takes it shared.
  - Small files (`metadata.json`) and key/value `asyncStorage` (`user-token`, `encrypt-keys`, `server-url`, `lastBudget`, `readOnly`) live in the IndexedDB database `actual`.
  - Startup calls `navigator.storage.persist()`; if refused the browser may evict all local data.
- Electron: loot-core runs in an Electron `utilityProcess` (`server.js`) using better-sqlite3; it talks to the main process over `process.parentPort` messages that main relays to the renderer via `webContents.send`. `asyncStorage` is `global-store.json` in the data dir. Electron can also start the bundled sync-server as a second utilityProcess on `127.0.0.1:5007` ("local server").
- `@actual-app/api` / CLI run loot-core in-process in Node and behave as one more CRDT client (covered by another part).
- Mobile: `packages/mobile-client` is a Capacitor 8 shell (`appId org.actualbudget`) around the same web build (`webDir: www`); native mode always uses the direct-worker path.
- Sync-server: Express app mounting `/sync`, `/account`, `/admin`, `/openid`, `/api-keys`, `/secret`, bank-sync routers, optional `/cors-proxy`; serves the web build with COOP `same-origin`, COEP `require-corp` and a CSP; global rate limit 500 req/min outside development.
- Docs vs code: architecture.md says Electron's backend is a "Node.js child process" talking "over WebSockets"; code uses `utilityProcess` + `parentPort` messaging. browser-storage.md and master code make OPFS the default, while 26.12.0 release notes call it experimental (master is after that release).
- Sources: https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/contributing/project-details/architecture.md, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/troubleshooting/browser-storage.md, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/faq.md#L70, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/releases.md#L17, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/platform/client/browser-preload/start.ts#L57-L80, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/browser-preload.js#L66-L96, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/platform/client/browser-preload/storage-backend.ts#L8-L14, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/platform/server/sqlite/types.ts#L22-L26, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/platform/server/sqlite/storage/locks.ts#L1-L14, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-electron/index.ts#L334-L338, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-electron/index.ts#L393-L470, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/platform/server/connection/index.electron.ts#L10-L30, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/sync-server/src/app.ts#L36-L80

### CRDT primitives (packages/crdt)

- A sync message is one cell write: `(timestamp, dataset, row, column, value)`. `dataset` = SQLite table name, `row` = the row's `id`, `column` = column name, `value` = tagged string `0:` (null), `N:<number>`, `S:<string>`. Inserting a row with N fields = N messages; delete = one message `tombstone = 1`. Special datasets: `prefs` (only `budgetName` is sent from `savePrefs`), legacy `spreadsheet_cells` (ignored).
- Timestamp = Hybrid Unique Logical Clock string `<ISO millis>-<4 hex counter>-<16 hex node id>`, e.g. `2015-04-24T22:23:42.123Z-1000-0123456789ABCDEF`; sorts lexically. Node id = last 16 hex chars of a uuidv4 (`makeClientId`).
  - `send()`: `l = max(clock.l, now)`; counter +1 if `l` unchanged else 0; throws `ClockDriftError` if `l - now > 5 min`, `OverflowError` if counter > 0xFFFF.
  - `recv(msg)`: throws `ClockDriftError` if `msg.millis - now > 5 min`; otherwise merges (max of local, physical, remote; counter rules per HLC paper).
  - The duplicate-node check in `recv` is commented out.
- Clock state = `{timestamp, merkle}` JSON in `messages_clock` (row id 1).
- Merkle: ternary trie keyed by the base-3 digits of "minutes since epoch"; each node stores the XOR of `murmurhash3(timestamp string)` of all messages below it. `prune(n=2)` keeps only the 2 newest children per level (lossy). `diff()` descends to the first differing child and returns that minute (ms) as the point to resync from.
- Wire format (protobuf `sync.proto`): `SyncRequest {messages: MessageEnvelope[], fileId, groupId, keyId, since}`; `MessageEnvelope {timestamp, isEncrypted, content}` where content is a serialized `Message {dataset,row,column,value}` or `EncryptedData {iv, authTag, data}`; `SyncResponse {messages, merkle (JSON string)}`.
- Sources: https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/crdt/src/crdt/timestamp.ts#L83-L292, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/crdt/src/crdt/merkle.ts#L36-L164, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/crdt/src/proto/sync.proto, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/sync/serialization.ts#L22-L55

### Sync protocol: client and server exchange

- Local write path: `db.insert/update/delete_` build one message per cell with `Timestamp.send()` -> `sendMessages` (or `batchMessages` to group a mutator) -> `applyMessages`, which in ONE SQLite transaction (`BEGIN IMMEDIATE`): filters via `compareMessages`, applies each cell (`UPDATE` if the row exists or was added in this batch, else `INSERT (id, column)`), appends to `messages_crdt`, inserts into the merkle, prunes, saves the clock. Then spreadsheet/budget recompute, sync listeners, `sync` event, and `scheduleFullSync` (1 s debounce).
- Sync triggers: 1 s after any local change; app focus/visibility (`app-focused` handler, `useOnVisible`); app load (`FinancesApp` init); manual sync button; before/after bank sync. No push channel and no periodic timer, so other devices only see changes on their next trigger (inferred from code: no other sync interval found).
- `fullSync` (client):
  - `since = lastSyncedTimestamp` (metadata pref) or "now - 5 min" if unset.
  - Sends `SELECT ... FROM messages_crdt WHERE timestamp > since` (includes messages received from other devices; the server dedups).
  - Splits into batches of about 4 MB (server default limit is 20 MB); POST `/sync/sync`, `Content-Type: application/actual-sync`, header `X-ACTUAL-TOKEN`. Later batches ask only for messages newer than the clock snapshot.
  - Aborts silently if `groupId` changed during the request (a reset happened).
  - Applies all received messages in one transaction, calling `Timestamp.recv` once on the batch maximum.
  - Compares server merkle with local: if different, recurses with `since = diff time`; throws `out-of-sync` after 10 passes with the same diff time or 100 passes total. When equal, stores `lastSyncedTimestamp = local clock`.
- Server `/sync/sync` (`app-sync.ts` + `sync-simple.ts`):
  - Auth: session token or budget-scoped API key; file must exist, not be deleted, and the user must be owner, admin or have `user_access`.
  - `validateSyncedFile`: `syncVersion < 2` -> `file-old-version`; `groupId` null -> `file-needs-upload`; uploaded key id != registered key -> `file-key-mismatch`; request `groupId` != file's -> `file-has-reset`; request `keyId` != file's -> `file-has-new-key`.
  - Per-group DB `user-files/group-<groupId>.sqlite`: `messages_binary(timestamp TEXT PRIMARY KEY, is_encrypted, content)` and `messages_merkles(id, merkle)`.
  - Reads `WHERE timestamp > since ORDER BY timestamp` BEFORE inserting the request's messages, then in a transaction `INSERT OR IGNORE` each envelope; for new rows validates the timestamp and rejects the whole batch (400 `clock-drift`) if any is more than 5 min in the future; updates and prunes the merkle.
  - Never decodes `content`, so the same path serves encrypted files. The message log is never compacted except by a sync reset (group DB unlinked).
- Sources: https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/db/index.ts#L219-L282, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/sync/index.ts#L406-L689, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/sync/index.ts#L774-L842, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/sync/index.ts#L974-L1164, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/sync/encoder.ts#L32-L140, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/sync-server/src/app-sync.ts#L162-L230, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/sync-server/src/sync-simple.ts#L18-L141, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/sync-server/src/sql/messages.sql, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/sync-server/src/app-sync/validation.ts#L7-L96, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/App.tsx#L192-L195, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/main.ts#L122-L127

### Conflict resolution and version skew

- Last-writer-wins per cell, ordered by the HLC timestamp string. `compareMessages` loads logged timestamps per `(dataset,row,column)`: an identical timestamp is skipped; a message older than a logged one is flagged `old` (stored in `messages_crdt` and merkle, not applied); everything else is applied in timestamp order.
- No row-level or semantic merge. IDs are client-generated uuidv4; no cross-device uniqueness (names, imported ids) is enforced anywhere in the sync layer.
- Rows are assembled cell by cell. Views hide incomplete rows: `v_transactions_internal` requires `date` and `acct` non-null and `parent_id` for children; `v_transactions` also drops rows whose parent is tombstoned.
- Sync listeners can emit new messages on receipt (e.g. `migrateParentIds` writes `parent_id` for legacy child ids), so receiving devices also generate writes.
- Version skew: inbound messages that target an unknown table/column, or carry an unknown value tag, are acknowledged into `messages_crdt`/merkle but parked in `messages_pending` (newest per cell). They are replayed after migrations on the next load. Rows that keep failing are dropped ("this device now diverges for those cells") and the UI shows "Some changes could not be applied". Migrations after id 1780606215001 must be additive-only.
- Docs: sync.md says simultaneous editing "should work unless the edits conflict. To be safe, avoid simultaneous usage".
- Sources: https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/sync/index.ts#L92-L178, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/sync/index.ts#L298-L368, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/sync/replay.ts#L52-L194, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/sync/migrate.ts#L7-L35, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/aql/schema/index.ts#L388-L430, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/migrations/README.md, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/getting-started/sync.md#L100-L102

### Sync lifecycle: file ids, snapshots, reset, revert, repair

- Identifiers: local budget id = directory name (`<name>-<7 uuid chars>`); `cloudFileId` = server `files.id` (uuidv4 made by the client at first upload); `groupId` = server-generated uuid naming the current message-log generation. Every syncing device must share it. All of these live in `metadata.json` together with `budgetName`, `encryptKeyId`, `lastSyncedTimestamp`, `lastUploaded`, `resetClock`, `lastScheduleRun`, `userId`.
- Snapshot upload (`cloudStorage.upload`):
  - Zips `db.sqlite` (with `kvcache*` emptied, `messages_crdt` kept) + `metadata.json` (with `resetClock = true`), AES-encrypted if a key is set.
  - POST `/sync/upload-user-file` with headers `X-ACTUAL-FILE-ID`, `X-ACTUAL-NAME`, `X-ACTUAL-FORMAT: 2`, optional `X-ACTUAL-GROUP-ID`, `X-ACTUAL-ENCRYPT-META`. The server atomically writes `user-files/file-<id>.blob`.
  - First upload creates the `files` row (owner = caller) and a new group. No group header while the server group is null (after a reset) also gets a new group. A wrong group/key is rejected with `file-has-reset` / `file-has-new-key`.
  - `possiblyUpload` re-uploads on budget load at most every 7 days, from any device, fire-and-forget.
- Download: GET `/download-user-file` and `/get-user-file-info` in parallel, decrypt, `importBuffer` writes `db.sqlite` + `metadata.json` (server `groupId`/`cloudFileId`). On load `resetClock` assigns a new node id. Then `initialFullSync` pulls messages newer than the snapshot's `lastSyncedTimestamp` and walks the merkle diff for the rest.
- Reset sync (Settings > Advanced, encryption key change, error prompts):
  - `checkKey`, then POST `/reset-user-file` (server sets `groupId = NULL`, unlinks the group DB), optionally `/user-create-key`.
  - Locally deletes `messages_crdt`, `messages_clock`, `messages_pending` and tombstoned rows of 7 tables (transactions, accounts, payees, categories, category_groups, schedules, rules), then VACUUM. Nulls `groupId`/`lastSyncedTimestamp`/`lastUploaded`, then uploads, which creates a new group.
- Other devices then get `file-has-reset`. "Revert" = `closeAndDownloadBudget`, which replaces the local DB with the server snapshot ("Any unsynced data will be lost"). "Upload this file" = run reset sync from that device instead.
- Repair (offered on `out-of-sync`): rebuild the merkle from `messages_crdt`, save it, sync again. If it is still out of sync the UI asks for a reset.
- Other error-to-UI mappings (`sync-events.ts`): `file-not-found` -> "This file is not a cloud file" + Register (= upload); `file-needs-upload` -> Upload (= reset); `file-key-mismatch`, `encrypt-failure`/`decrypt-failure` -> create/fix key; `clock-drift` -> "Time sync issue"; `token-expired` -> sign out; 401 -> app set read-only.
- Deleting a cloud file only sets `files.deleted = 1` (blob and group DB stay on disk). It also revokes API keys that no longer have access and deletes the file's per-budget secrets.
- Sources: https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/cloud-storage.ts#L104-L518, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/sync/reset.ts#L13-L111, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/sync/repair.ts#L6-L39, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/budgetfiles/app.ts#L794-L808, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/sync-server/src/app-sync.ts#L290-L617, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/sync-events.ts#L187-L465, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/getting-started/sync.md#L50-L98

### Why duplicates/deletions can happen

1. Concurrent bank sync on two clients creates duplicate transactions. Bank sync runs client-side. Matching (`imported_id` + account, then fuzzy) only queries the local DB, and new rows get a client uuidv4. Mitigation: sync before and after the bank import. Automatic bank sync (every interval, per device) syncs and re-checks `last_sync` first. Two devices inside the same window still both insert.

    **Documented** (code comment: "Otherwise, two clients will each add new transactions from the bank and create duplicate ones").

    Sources: https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/accounts/mutations.ts#L813-L829, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/hooks/useAutomaticBankSync.ts#L120-L160, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/accounts/sync.ts#L905-L925
2. Scheduled transactions auto-posted by more than one device. `advanceSchedulesService` runs on every device after a successful sync, once per day per device (`lastScheduleRun` is local metadata). Its "already has a transaction" check is local, so two devices syncing at about the same time can each post the same occurrence.

    **Inferred from code.**

    Sources: https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/schedules/app.ts#L687-L780, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/schedules/app.ts#L889-L907
3. Same-name entities created on two devices before they sync both survive. Payees created by import/bank sync (`{ id: uuidv4(), name }`), categories/groups (duplicate-name check is a local `UPPER(name)` query), tags.

    **Inferred from code.**

    Sources: https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/accounts/sync.ts#L423, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/db/index.ts#L371-L512
4. Transfer counterparts: setting a transfer payee inserts the counterpart transaction with a fresh uuid on the editing device. Concurrent edits on two devices create two counterparts; LWW keeps one `transferred_id`, and the other is left as an extra row in the target account.

    **Inferred from code.**

    Source: https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/transactions/transfer.ts#L47-L93
5. Migrations that seed rows with raw SQL + uuidv4 run separately on each device's copy and never become CRDT messages: default dashboard widgets (1722804019000) and the "Main" dashboard page (1765518577215). Devices that migrated their own copy hold different default rows. Remote edits to an unknown id INSERT a partial row.

    **Inferred from code.**

    Sources: https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/migrations/1722804019000_create_dashboard_table.js, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/migrations/1765518577215_multiple_dashboards.js
6. Reset sync / "upload this file" from another device. It wipes the server log and makes that device's file the truth; other devices must revert, losing their unsynced changes. With two resets, the last one wins.

    **Documented** (sync.md: "all un-synced changes from other devices will be reverted").

    Sources: https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/getting-started/sync.md#L52-L68, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/sync/reset.ts#L52-L64
7. Revert/re-download replaces the local file: `importBuffer` deletes `db.sqlite` + `metadata.json` and writes the snapshot. Unsynced local messages are gone.

    **Documented** (UI: "Any unsynced data will be lost").

    Sources: https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/cloud-storage.ts#L276-L295, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/sync-events.ts#L343-L378
8. Browser storage eviction or loss: the budget must be re-downloaded and unsynced changes are lost. A budget never uploaded is lost entirely. Private windows wipe on close. `persist()` is requested but can be refused. The new store raises `StorageLostError` when the bytes vanished.

    **Documented** (browser-storage.md; code comment in browser-preload.js).

    Sources: https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/troubleshooting/browser-storage.md#L17-L39, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/browser-preload.js#L79-L96
9. `memory-idb` lazy persistence: the DB is written to IndexedDB about once a second and flushed when the tab is hidden. A tab killed in between loses the latest local writes; if they were not yet synced (sync is also debounced 1 s), they are gone.

    **Documented** (the interval), loss **inferred from code**.

    Sources: https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/troubleshooting/browser-storage.md#L17, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/global-events.ts#L278-L289
10. Clock skew:
    - If the device clock is more than 5 min behind its HLC, `Timestamp.send` throws and local edits fail.
    - Incoming timestamps more than 5 min ahead make `recv` throw.
    - The server rejects any batch containing a timestamp more than 5 min in the future, so a fast device's edits stay local until its clock is fixed. A reset or revert done meanwhile discards them.
    - Within the 5 min window, a fast clock wins LWW over edits made later in real time.

    **Documented** (UI "Time sync issue"; server comment "later messages break sync on other devices"); consequences **inferred from code**.

    Sources: https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/crdt/src/crdt/timestamp.ts#L195-L292, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/sync-server/src/sync-simple.ts#L17-L18, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/sync-server/src/sync-simple.ts#L71-L79
11. Delete vs edit, and undo across devices:
    - A tombstone is just a cell, so edits made on another device to a row deleted elsewhere apply to a hidden row and vanish.
    - Undo/redo re-send old values with fresh timestamps. That overrides newer remote edits and can resurrect (`tombstone = 0`) or delete (undo of an insert) rows another device changed.

    **Inferred from code.**

    Sources: https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/db/index.ts#L272-L282, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/undo.ts#L95-L275
12. Two writers sharing one node id or one DB:
    - The server key is `messages_binary.timestamp` with `INSERT OR IGNORE`, so a different message with an identical timestamp is silently dropped.
    - Separate in-memory clocks/merkles over one DB also stop the merkles converging, which leads to `out-of-sync` and the Repair/Reset prompt.
    - Triggers: copying a budget folder or `db.sqlite` without `resetClock`; two Workers opening the same budget on the legacy engine (shared Web Lock; per-tab direct Workers on iOS/Android) that each load the same `messages_clock` row.

    **Inferred from code.**

    Sources: https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/sync-server/src/sync-simple.ts#L59-L93, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/crdt/src/crdt/timestamp.ts#L247-L250, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/platform/server/sqlite/storage/locks.ts#L3-L8
13. Messages from a newer app version deferred, then dropped: a reset discards `messages_pending`, and replay drops rows that fail deterministically. Devices end up with different values for those cells.

    **Documented** (code comments + "Some changes could not be applied" notification).

    Sources: https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/sync/reset.ts#L33-L45, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/sync/replay.ts#L146-L165
14. Restoring backups does not make the restored copy authoritative:
    - Electron "Load backup": the backup zip has `messages_crdt`/`messages_clock` stripped but keeps the backup-time `metadata.json` (`groupId`, `lastSyncedTimestamp`). `loadBackup` nulls `groupId`, tries an upload (rejected by the server because the group header is missing), then overwrites `metadata.json` with the backup's copy. It never calls reset sync, so the next sync re-applies server messages over the backup.
    - "Import file" of an export: creates a new local id and a new cloud file, so two server copies diverge.

    Electron case **inferred from code** (sync.md says a backup restore needs a sync reset). Import case **documented** (restore.md).

    Sources: https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/budgetfiles/backups.ts#L106-L256, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/importers/actual.ts, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/backup-restore/restore.md#L32-L36
15. Partial syncs: uploads are split into 4 MB batches and messages are per cell, so other devices can receive a row with only some columns. Views hide it until the rest arrives. Nothing is lost: the sender resends everything after `lastSyncedTimestamp` until a full pass succeeds. Visible as transactions temporarily missing.

    **Inferred from code.**

    Sources: https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/sync/index.ts#L774-L807, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/aql/schema/index.ts#L388-L415

### Data model (local SQLite)

- Built from `default-db.sqlite` + 61 migrations in `packages/loot-core/migrations` (SQL and JS), applied on load with `__migrations__` bookkeeping. Synced tables use a single TEXT `id` primary key (uuidv4) and soft delete via `tombstone INTEGER 0/1`. Hard deletes of synced rows happen only in reset sync (7 tables, tombstoned rows) and the API import path (`api.ts` clears default expense categories). Dates are `YYYYMMDD` integers; amounts are integer minor units.
- Core tables (key columns):
  - `accounts`: name, offbudget, closed, sort_order, account_group_id, bank sync fields (account_id, bank, account_sync_source, balance_*, last_sync, bank_sync_status), last_reconciled.
  - `account_groups`: name, sort_order.
  - `banks`: bank_id, name.
  - `transactions`: acct, date, amount, description (= payee id), category, notes, isParent/isChild/parent_id (splits), transferred_id, schedule, financial_id (imported id), imported_description, cleared, reconciled, starting_balance_flag, sort_order, error.
  - `categories`: name, cat_group, is_income, hidden, sort_order, goal_def, cleanup_def, template_settings. `category_groups`: name, is_income, hidden, sort_order. `cleanup_groups`.
  - `category_mapping (id -> transferId)` and `payee_mapping (id -> targetId)`: synced indirection tables, so deleting a category with transfer, or merging payees, rewrites mappings instead of every transaction.
  - `payees`: name, transfer_acct (transfer payee per account), favorite, learn_categories. `payee_locations`: payee_id, latitude, longitude, created_at.
  - `rules`: stage, conditions (JSON), conditions_op, actions (JSON). `schedules`: name, rule, active, completed, posts_transaction, custom_upcoming_length, sort_order. `schedules_next_date` and `schedules_json_paths` are derived helper tables.
  - Budget data: `zero_budgets` / `zero_budget_months` (envelope) and `reflect_budgets` (tracking), keyed month + category with amount, carryover, goal, long_goal. `created_budgets` (months).
  - `notes (id = entity id, note)`, `preferences (id, value)` (synced prefs), `tags (tag, color, description, hidden)`, `transaction_filters`, `custom_reports`, `dashboard_pages`, `dashboard` (widget type, x, y, w, h, meta).
  - Sync tables: `messages_crdt (timestamp, dataset, row, column, value)` with index `(dataset,row,column,timestamp)`, `messages_clock`, `messages_pending`. Caches: `kvcache`, `kvcache_key` (spreadsheet cache, stripped before upload).
- Views (rebuilt on every start, not synced): `v_transactions_internal` (renames columns, resolves payee/category through mappings, filters incomplete rows), `v_transactions_internal_alive` (drops tombstoned rows and children of dead parents), `v_transactions` (validates payee/category/account refs, default order), `v_payees` (hides transfer payees of deleted accounts), `v_categories`, `v_schedules` (next_date and rule-derived payee/account/amount/date).
- Sources: https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/db/types/index.ts, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/aql/schema/index.ts#L316-L430, https://github.com/actualbudget/actual/tree/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/migrations, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/contributing/project-details/database.md

### CRDT sync (as a feature)

- **Status:** stable
- **What:** Offline-capable multi-device sync through per-cell LWW messages relayed by the sync-server.
- **How it works:** See the four sections above: HLC timestamps, merkle diff, `messages_crdt` on clients, `messages_binary` per group on the server, a 7-day snapshot blob, and group reset.
- **Runs in:** both. Client: `loot-core/src/server/sync/*`, `cloud-storage.ts`. Server: `sync-server/src/app-sync.ts`, `sync-simple.ts`.
- **Rebuild effort:** unnecessary for a server-first app. Writes become authoritative server requests with server-assigned or validated ids and DB uniqueness constraints (e.g. on imported id per account), which removes mechanisms 1-15 above. Offline editing, if wanted, is the only part that needs a client queue.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/getting-started/sync.md, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/sync/index.ts

### Budget files (multiple budgets, local and remote)

- **Status:** stable
- **What:** Any number of independent budgets per device/server; create, open, close, rename, duplicate, delete (locally and/or on server), download remote, register local as cloud file.
- **How it works:**
  - Each budget = directory `<documentDir>/<id>/` with `db.sqlite` + `metadata.json` (+ `backups/` on Electron). Create copies the bundled template DB, writes default prefs, loads, then uploads unless offline (errors ignored). Duplicate copies the dir, strips cloud ids, and can upload as a new cloud file.
  - The file list merges local dirs (`get-budgets`) with server `GET /sync/list-user-files` (owner + shared files, incl. `usersWithAccess`, `encryptKeyId`, `deleted`).
  - Rename = `budgetName` pref (also synced as a `prefs` message) + immediate `POST /sync/update-user-filename` (`preferences/app.ts saveMetadataPrefs`); later uploads also resend the name in `X-ACTUAL-NAME`.
  - Delete removes the local dir and/or calls `POST /sync/delete-user-file` (owner/admin only, soft delete). Where OPFS is unreachable, deletion needs an explicit "abandon" flag.
  - Export format = zip with `db.sqlite` + `metadata.json`, CRDT history included. Import accepts that zip, finding the pair at the root or in one subfolder.
- **Runs in:** both. Client: `loot-core/src/server/budgetfiles/app.ts`, `cloud-storage.ts`. Server: `sync-server/src/app-sync.ts` (files table in `account.sqlite`, blobs in `user-files/`).
- **Rebuild effort:** S-M. A `budget_id` on every row (or one SQLite per budget) plus list/create/delete endpoints; snapshot upload/download disappears.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/budgetfiles/app.ts#L119-L652, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/cloud-storage.ts#L145-L296, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/sync-server/src/app-sync.ts#L490-L617, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/getting-started/manage-files.md

### End-to-end encryption

- **Status:** stable
- **What:** Optional per-file password; the server stores only ciphertext of sync messages and file snapshots.
- **How it works:**
  - `key-make`: random 32-byte salt (base64), key id uuidv4, PBKDF2-SHA512 with 220,000 iterations (legacy keys 10,000; max 10,000,000) -> AES-256-GCM key via WebCrypto (node crypto on Electron).
  - A test message is encrypted and stored with `kdf` settings via `POST /sync/user-create-key` (`encrypt_salt`, `encrypt_keyid`, `encrypt_test` on the `files` row). Making or changing a key always runs reset sync, so the server never mixes keys.
  - Every message `content` is AES-GCM encrypted (12-byte random IV, 16-byte tag, `EncryptedData` protobuf). The upload zip is encrypted whole and its `encryptMeta {keyId, algorithm, iv, authTag}` goes in `X-ACTUAL-ENCRYPT-META`. Timestamps, file names, group ids and the merkle stay plaintext.
  - Other devices: `key-test` fetches salt/test via `POST /sync/user-get-key`, derives the key, verifies by decrypting the test. The raw derived key (base64) is then stored per cloud file in local `asyncStorage` `encrypt-keys`. Local data is never encrypted.
  - Cannot be disabled except by export/import. A weaker legacy KDF is flagged via `key-needs-upgrade`. Bank-sync secrets on the server are not covered (docs note).
- **Runs in:** client for crypto (`loot-core/src/server/encryption/*`, `sync/encoder.ts`, `cloud-storage.ts`); server stores key metadata (`app-sync.ts` `/user-get-key`, `/user-create-key`).
- **Rebuild effort:** effectively unnecessary or incompatible: a server-first app must read data to compute budgets and reports. Use disk/DB encryption and TLS instead. True E2E would be L.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/encryption/app.ts#L36-L160, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/encryption/kdf.ts#L8-L21, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/encryption/encryption-internals.ts#L17-L94, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/getting-started/sync.md#L17-L48

### Authentication (password, HTTP header, OpenID/OAuth2)

- **Status:** stable
- **What:** Server login producing a session token sent as `X-ACTUAL-TOKEN` (or `token` in the JSON body).
- **How it works:**
  - First run `POST /account/bootstrap` sets the single server password (bcrypt in `auth.extra_data`; legacy hashes rehashed on login).
  - `POST /account/login` -> uuid token in `sessions(token, expires_at, user_id, auth_method)`. Password login maps to the single user with empty `user_name` (created as ADMIN on first login).
  - Header method (`loginMethod: "header"`): the reverse proxy sends `x-actual-password: <server password>`. It is accepted only if the TCP peer is in `trustedAuthProxies` (falls back to `trustedProxies`); not real SSO identity.
  - OpenID/OAuth2 (`openid-client`): PKCE + state stored in `pending_openid_requests`, callback `/openid/callback`. Users are matched by username; with `userCreationMode: login` they are auto-created. First OpenID user becomes admin/owner. `enforceOpenId` disables other methods; `allowedLoginMethods` defaults to password, header, openid. Can be enabled/disabled from the UI (`/openid/enable`, `/openid/disable`) or CLI scripts.
  - Expiry `token_expiration`: `never` (default), `openid-provider`, or a number. Expired tokens return `token-expired`, which signs the client out.
  - Auth endpoints are rate-limited. `scripts/reset-password.ts` resets the password.
- **Runs in:** sync-server (`app-account.js`, `accounts/password.js`, `accounts/openid.ts`, `app-openid.ts`, `util/validate-user.ts`, `account-db.js`); client stores the token in `asyncStorage`.
- **Rebuild effort:** password S; header auth S (better as a real trusted user header); OpenID M (discovery, PKCE, user mapping).
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/sync-server/src/app-account.js#L50-L240, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/sync-server/src/accounts/password.js#L82-L161, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/sync-server/src/accounts/openid.ts#L158-L335, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/sync-server/src/util/validate-user.ts#L10-L68, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/advanced/http-header-auth.md, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/config/oauth-auth.md

### Multi-user roles and per-budget access

- **Status:** stable (UI only active when login method is `openid`)
- **What:** Users with roles BASIC/ADMIN; budgets have an owner and a list of users with access; ownership transfer.
- **How it works:**
  - `users(id, user_name, display_name, role, enabled, owner)`, `user_access(user_id, file_id)`, `files.owner`.
  - Sync/download/upload/rename require owner, admin, or a `user_access` row. Reset, delete and key creation require owner or admin.
  - Admin endpoints under `/admin`: `GET/POST/DELETE /users`, `GET/POST/DELETE /access`, `GET /access/users`, `POST /access/transfer-ownership`, `GET /owner-created`. Granting access needs file permission or admin.
  - `POST /account/server-prefs` (admin) writes `server_prefs`.
  - E2E-encrypted shared files still need the file password per device.
- **Runs in:** sync-server (`app-admin.ts`, `services/user-service.ts`, `app-sync.ts` `requireFileAccess`); client gate `useMultiuserEnabled` = `multiuserEnabled && loginMethod === 'openid'`.
- **Rebuild effort:** M. Users, roles, a budget membership table and checks on every endpoint.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/sync-server/src/app-admin.ts, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/sync-server/src/app-sync.ts#L143-L160, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/config/multi-user.md, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/src/components/ServerContext.tsx#L58-L62

### Budget-scoped API keys

- **Status:** stable (new in 26.12.0)
- **What:** Revocable keys tied to a user and one or more budget files, for scripts/API.
- **How it works:**
  - `POST /api-keys {name, fileIds, permissions?}` (session required; user must access every file) returns `actual_<43 base64url chars>` once. Only the SHA-256 hash is stored, in `api_keys`, `api_key_budgets`, `api_key_permissions` (`bank-sync-global` only).
  - `GET /api-keys` lists; `DELETE /api-keys/:id` revokes.
  - Keys are accepted only on `GET /sync/list-user-files`, `/sync/get-user-file-info`, `/sync/download-user-file`, `POST /sync/sync`, `POST /sync/user-get-key`, `GET /account/validate`, and bank-sync routes. Responses are filtered to the key's files.
  - Keys of disabled users stop working. Deleting a file revokes keys left without budgets.
- **Runs in:** sync-server (`app-api-keys.ts`, `util/validate-budget-session.ts`, `app-sync.ts` middleware).
- **Rebuild effort:** S. Hashed tokens + a scope table + one middleware.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/sync-server/src/app-api-keys.ts#L25-L117, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/sync-server/src/util/validate-budget-session.ts#L12-L51, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/sync-server/src/app-sync.ts#L48-L65

### Server secrets storage (bank-sync credentials)

- **Status:** stable
- **What:** Server-side store for bank-sync provider credentials, global or per budget file.
- **How it works:**
  - Table `secrets(name, value)` in `account.sqlite`, plaintext. Key = `<name>` (global) or `<name>:<fileId>` (per file), names from a fixed `SecretName` enum.
  - Endpoints: `POST /secret`, `DELETE /secret/:name`, `GET /secret/:name`; per-file scope via `X-Actual-File-Id`. Global secrets are admin-only; per-file secrets need owner/admin.
  - Not covered by E2E (documented).
- **Runs in:** sync-server (`app-secrets.ts`, `services/secrets-service.ts`).
- **Rebuild effort:** S (encrypt at rest with a server key if desired).
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/sync-server/src/app-secrets.ts#L19-L140, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/sync-server/src/services/secrets-service.ts#L12-L124, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/getting-started/sync.md#L25-L27

### CORS proxy (plugin fetching)

- **Status:** experimental (off by default, `corsProxy.enabled` / `ACTUAL_CORS_PROXY_ENABLED`)
- **What:** Server-side fetch proxy used to download plugins from GitHub.
- **How it works:** Mounted at `/cors-proxy` only when enabled; session required; rate-limited. Only URLs from repos listed in `actualbudget/plugin-store/plugins.json` (cached allowlist) on github.com / api.github.com / raw.githubusercontent.com; private/local IPs blocked (`util/ssrf.ts`).
- **Runs in:** sync-server (`app-cors-proxy.ts`).
- **Rebuild effort:** unnecessary unless a plugin system is rebuilt.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/sync-server/src/app-cors-proxy.ts, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/sync-server/src/app.ts#L75-L77

### Backups, restore, export/import

- **Status:** stable (automatic backups: Electron only)
- **What:** Manual export/import of a whole budget; automatic rolling local backups in the desktop app.
- **How it works:**
  - Export (Settings > Export data) = `exportBuffer`: zip of `db.sqlite` (kvcache emptied) + `metadata.json`, with warnings if it exceeds import limits or memory.
  - Import (file list > Import file > Actual) unzips into a NEW local id and uploads as a NEW cloud file; it never replaces an existing budget unless a local id is explicitly given.
  - Electron backup service: every 15 min while a budget is open, `backups/yyyy-MM-dd_HH-mm-ss.zip` with `messages_crdt`/`messages_clock` stripped. Keeps 3 for today, 1 per previous day, max 10.
  - "Load backup" saves the current DB as `db.latest.sqlite` for "Revert to original version".
  - Sync reset shrinks files by dropping CRDT history.
- **Runs in:** client (`loot-core/src/server/budgetfiles/backups.ts`, `cloud-storage.ts`, `importers/actual.ts`); no server-side backup feature.
- **Rebuild effort:** S. Server-side scheduled SQLite backup (`VACUUM INTO`) + a download/upload endpoint. No CRDT stripping needed.
- **Docs vs code:** FAQ says export + re-import "removes all the historical changes"; code keeps `messages_crdt` on export/import (only reset sync and Electron backups strip it). Docs say auto backups cover "the previous 10 days"; code keeps 10 backups total including up to 3 from today.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/budgetfiles/backups.ts#L81-L271, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/cloud-storage.ts#L145-L210, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/loot-core/src/server/importers/actual.ts, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/backup-restore/backup.md, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/backup-restore/restore.md#L64-L79, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/faq.md#L49-L53

### Deployment and configuration

- **Status:** stable
- **What:** Self-hosted Node server (`@actual-app/sync-server`, bin `actual-server`) that serves the web app and sync API.
- **How it works:**
  - Install paths: Docker images `actualbudget/actual-server` / `ghcr.io/actualbudget/actual` (alpine and ubuntu variants, user `actual` uid 1001, `/data` volume, port 5006, tini; tags `latest`, `nightly`); docker-compose; Fly.io; PikaPods and other hosts; `npm i -g @actual-app/sync-server` (Node 22+); build from source (yarn, systemd example).
  - Config: convict schema with precedence env > `config.json` (`ACTUAL_CONFIG_PATH`, else `<projectRoot>/config.json`, else `<dataDir>/config.json`); `*_FILE` variants for OpenID client secret and GitHub token.
  - Keys: `dataDir`, `serverFiles` (default `<dataDir>/server-files`, holds `account.sqlite`), `userFiles` (default `<dataDir>/user-files`, holds `file-<id>.blob` + `group-<id>.sqlite`), `port` 5006, `hostname` `::`, `webRoot`, `loginMethod`, `allowedLoginMethods`, `trustedProxies`, `trustedAuthProxies`, `https.key/cert` (PEM or contents), `upload.fileSizeSyncLimitMB` 20, `upload.syncEncryptedFileSizeLimitMB` 50, `upload.fileSizeLimitMB` 20, `openId.*`, `token_expiration`, `enforceOpenId`, `userCreationMode`, `corsProxy.enabled`, `simplefinAllowedNetworks`.
  - `account.sqlite` tables: `auth`, `sessions`, `files`, `users`, `user_access`, `secrets`, `pending_openid_requests`, `server_prefs`, `api_keys`, `api_key_budgets`, `api_key_permissions` (server migrations in `packages/sync-server/migrations`).
  - HTTPS: built-in via `https.key/cert` or a reverse proxy. Secure context is required for OPFS, the PWA and WebCrypto; the legacy engine also needs COOP/COEP (sent by the server).
  - Health: `/health`, `/metrics`, `/info`, `/mode`.
- **Runs in:** sync-server (`load-config.js`, `app.ts`, `migrations.ts`, `docker/*.Dockerfile`).
- **Rebuild effort:** S. Single container + env config; reuse the env-var naming if desired.
- **Docs vs code:** oauth-auth.md documents a numeric `ACTUAL_TOKEN_EXPIRATION` "in seconds"; code adds it as seconds for OpenID logins but multiplies by 60 (minutes) for password/header logins.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/sync-server/src/load-config.js#L81-L360, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/sync-server/src/app.ts#L157-L241, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/sync-server/docker/alpine.Dockerfile, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/sync-server/src/accounts/password.js#L147-L155, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/sync-server/src/accounts/openid.ts#L327-L333, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/config/index.md, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/install/docker.md, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/install/cli-tool.md

### Clients: web/PWA, desktop, mobile, offline behavior

- **Status:** web/PWA stable; Electron desktop stable; native mobile (Capacitor) beta: TestFlight / Play testing per 26.12.0 notes, `nativeAppFeatures` flag for app lock.
- **What:** One React app (`desktop-client`) shipped as a web app/PWA, an Electron app (Windows/macOS/Linux, Mac App Store build), and Capacitor iOS/Android shells.
- **How it works:**
  - Web: served by the sync-server. `vite-plugin-pwa` precaches assets (`registerType: prompt`, navigate fallback `/index.html`), so the app opens offline and edits go to the local DB. Sync errors surface as "network" and messages stay in `messages_crdt` until the next successful sync.
  - Without a configured server the app runs local-only (sync disabled; export is the only backup).
  - Electron: local backend process, optional embedded server on 127.0.0.1:5007, automatic backups, can point to an external server.
  - Mobile: Capacitor wrapper of the web build (Filesystem, Geolocation, Haptics, Share plugins), direct Worker per tab.
- **Runs in:** client (`packages/desktop-client`, `packages/desktop-electron`, `packages/mobile-client`, `loot-core/src/platform/*`).
- **Rebuild effort:** web/PWA M (UI is the bulk; with server-first, offline becomes read-only or a small outbox). Electron unnecessary (a server-first app is just a URL). Native mobile L; a responsive PWA covers most of it.
- **Docs vs code:** vision.md says a native mobile app "is not planned"; releases.md and `packages/mobile-client` show iOS/Android betas.
- **Sources:** https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/install/index.md#L18-L44, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/install/desktop-app.md, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/mobile-client/capacitor.config.ts, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/mobile-client/package.json, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/releases.md#L18, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/docs/docs/vision.md#L48, https://github.com/actualbudget/actual/blob/fe34284882eb7a5e6255df87e246ddc3fbac8598/packages/desktop-client/vite.config.mts#L383-L420

