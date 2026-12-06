# Phase 2: tracking budget

Goal: replace Actual's tracking budget. For any month, show what you planned and what you actually received and spent, per category, with optional rollover. Import your Actual budget amounts and match Actual's numbers.

Out of scope: envelope budgeting, goal templates, budget notes, reports (Phase 4), splits.

## Done when

1. `mwga import-actual <export.zip>` on a fresh database prints `0 mismatches` for balances and `0 budget mismatches`.
2. For 3 months you pick, every visible category's budgeted, spent and balance on the mwga budget page match Actual's budget page, and so do the header totals.
3. On your phone you can set next month's budget in under a minute: "Copy last month", then adjust a few amounts.
4. `go test ./...` passes.

## How Actual's tracking budget works

Source: `packages/loot-core/src/server/budget/tracking.ts#L11-L143`, `base.ts#L104-L125`, `actions.ts#L222-L610` at commit `fe34284`.

- **Spent** for a category and month = `SUM(amount)` of transactions in that month with that category, in on-budget accounts only. Expenses are negative. Transfers between two on-budget accounts have no category, so they don't count.
- **Balance** (Actual calls it "leftover"):
  - expense category: `budgeted + spent + (rollover in previous month ? previous balance : 0)`
  - income category: `budgeted - received + (rollover in previous month ? previous balance : 0)`
  - With rollover on, any balance carries forward, positive or negative.
- **Totals** leave out hidden categories and hidden groups:
  - Expenses budgeted / spent: sums over expense groups.
  - Income budgeted / received: sums over income groups. Actual uses only its first income group; mwga uses all of them, which is the same if you have one.
  - Projected savings = income budgeted - expenses budgeted.
  - Saved = income received + expenses spent (spent is negative).
- **Rollover storage quirk:** Actual stores the rollover flag per month and writes it only for months that exist when you turn it on (about 12 months ahead). Months created later have no flag, so rollover silently stops there.

## Decisions

| Topic | Decision | Why |
|---|---|---|
| Budget amounts | One row per (month, category); a missing row means 0 | Same as Actual; easy to copy and average |
| Rollover | Stored as change points: "from month M on, rollover is on/off". Turning it on in month M applies to M and every later month | Fixes Actual's expiry quirk; one row per change instead of one per month |
| Computation | On every page load, from transactions + budgets + rollover change points. Nothing cached | Data is small (one household); no cache to go stale |
| Starting balances | New accounts' starting-balance transactions stay uncategorized, so they don't count as income. Imported ones keep Actual's category | Matches Actual on import; avoids inflating income for new accounts |
| Category delete | Also blocked when the category has any non-zero budget amount | Deleting would silently change past months' totals |

## Schema (migration `00002_budget.sql`)

```sql
CREATE TABLE budgets (
  month       TEXT NOT NULL,                 -- 'YYYY-MM'
  category_id TEXT NOT NULL REFERENCES categories(id),
  amount      INTEGER NOT NULL,              -- minor units, positive for expense and income
  PRIMARY KEY (month, category_id)
);

CREATE TABLE rollovers (
  category_id TEXT NOT NULL REFERENCES categories(id),
  from_month  TEXT NOT NULL,                 -- 'YYYY-MM'
  enabled     INTEGER NOT NULL,
  PRIMARY KEY (category_id, from_month)
);
```

Rollover in month M = `enabled` of the latest row with `from_month <= M`, or off if none. Setting it in month M upserts `(category, M)` and deletes that category's rows with `from_month > M`.

## Engine (`internal/budget`)

`Month(ctx, "2026-12") -> MonthView`:

1. Load groups and categories. Hidden ones are left out of the view and the totals.
2. Load per-category monthly sums up to and including the month (one grouped query over on-budget transactions), all budget rows up to the month, and all rollover rows.
3. For each category, walk months from its first month with a budget or a transaction up to the requested month, applying the balance formula above.
4. Sum groups and totals.

`MonthView` has: month; income budgeted / received; expenses budgeted / spent; projected savings; saved; groups with per-category budgeted, spent, balance, carried-in amount and rollover flag; and the count of uncategorized transactions that month (on-budget account, no category, not a starting balance, not a transfer between two on-budget accounts).

## Budget actions

Same rules as Actual's tracking budget (`actions.ts`):

| Action | Scope | Rule |
|---|---|---|
| Copy last month | Month, visible categories | `budget(M) = budget(M-1)` |
| Set to 3 / 6 / 12-month average | Month, visible categories | Average of monthly spent over the N months before M (if M-1 is the current month or later, the N months before the current month). Stops early at the category's first month with a budget or transaction. Rounded like JavaScript's `Math.round`. Expense averages are negated so budgets are positive |
| Set to zero | Month, all categories | `budget(M) = 0` |
| Copy to end of year | One category | `budget(M+1 .. December) = budget(M)` |
| Fill from last month or an average | One category | As above, one category |

Bulk actions apply immediately (POST, then redirect back), like Actual.

## Pages

| Route | What |
|---|---|
| `GET /budget` | Redirect to the current month |
| `GET /budget/{month}` | Month view: previous/next month links; summary card (income received of budgeted, expenses spent of budgeted, saved, projected savings); a notice with the uncategorized count if > 0; "Budget actions" (collapsible); then each group with its categories. Each category row has the name, the budget amount as an input, "Spent X" with the balance, and a progress bar. Income rows show "Received X" |
| `POST /budget/{month}/categories/{id}` with `op=save` | Sent when an amount input loses focus or on Enter. Answers only with out-of-band updates for that row's stats, its group total and the summary, so the input keeps focus |
| `POST /budget/{month}/actions/{action}` | `copy-last-month`, `avg-3`, `avg-6`, `avg-12`, `zero`; re-renders the month |
| `GET /budget/{month}/categories/{id}?open=true` | Opens the category's details in place: "Last month", "3/6/12-month average", "Copy to end of year", rollover toggle, carried-in amount, and the month's transactions (each editable in place) |
| `POST /budget/{month}/categories/{id}` with a fill or rollover `op` | Re-renders the month with the details kept open |

Nav gets a "Budget" link. On a 390 px screen the nav must still fit (drop the "mwga" brand text, or let the nav scroll sideways).

## Importer additions

1. Read `reflect_budgets` (`month` YYYYMM, `category`, `amount`, `carryover`) for imported categories only; other rows are skipped (Actual ignores them too). `month` 202612 -> `2026-12`. Only non-zero amounts are stored.
2. Convert rollover flags to change points per category: walk from the category's first `reflect_budgets` month to one month past its last one. In Actual a month without a row has rollover off. Write a change point wherever the flag differs from the month before.
3. Report rollovers that stop only because Actual has no row for later months: "Rollover for Groceries stops after 2027-11 (Actual saved it only up to then). Turn it on again in mwga from that month if it should continue." mwga keeps Actual's behavior so the numbers match.
4. Budget check: recompute Actual's budgeted, spent and balance straight from Actual's tables, using Actual's own rules (a missing row means rollover off). Compare with the mwga engine for every imported category and every month from the earliest budget or transaction month to the current month + 12. Print `N budget mismatches` and the first 10. Exit 1 if N > 0.

The importer still requires an empty database. If you already imported for Phase 1, delete `mwga.db` and import again. This assumes you haven't entered real data in mwga yet.

## Tests

- `internal/budget`: balance chain with rollover on, off, and switched mid-year; negative carry; income formula; hidden categories and groups left out of totals; uncategorized count; each bulk action, including averages that stop at first activity, the current-month rule, and rounding of `.5`.
- `internal/importer/actual`: budgets and rollover change points from a fixture including an implicit rollover stop; zero budget mismatches; the stop is reported.
- `internal/ledger`: deleting a category with a budget amount fails.
- `internal/web`: month page, edit form save, bulk action, category page and rollover toggle render and redirect correctly.

## Implementation order

1. Migration + sqlc queries.
2. Engine + tests.
3. Budget actions + tests.
4. Importer additions + budget check + tests.
5. Pages + nav.
6. Run the import on your export; compare 3 months with Actual.
