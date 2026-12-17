# Multiple budgets

Goal: one mwga instance holds several budgets, for example "Household" and "Side business". Each budget has its own on-budget accounts, category groups and categories, monthly amounts, rollovers and budgeting setting. The migration creates a **Default** budget and puts every on-budget account and every category in it, so nothing changes until a second budget is added. Off-budget accounts, payees and users stay shared by the whole instance.

## The owner's answers (2026-12-17)

1. **Who sees which budget:** every user sees every budget.
2. **Who manages budgets:** only the admin adds, renames, reorders, closes and reopens budgets. Budgets are closed, not deleted.
3. **Categories for a budget:** a **Copy categories** button copies groups and categories from another budget, picked with checkboxes: **All**, each group (ticking it ticks its categories) and each category.
4. **Moving an account to another budget:** out of scope. An account's budget is picked when it is created.
5. **Which budget a page shows:** remembered per browser (a cookie, like the theme), switched from a selector on the Budget, Statistics and Categories pages.

Out of scope:
- **Budget members and permissions** (see 1).
- **Moving accounts between budgets** (see 4).
- **Deleting budgets:** they are closed instead (see 2).
- **Copying amounts, rollovers or transactions** between budgets: Copy categories copies names and structure only. **Per-budget payees.**
- **Separate databases or files per budget:** it is one database.

## Done when

1. After the migration, a **Default** budget holds every on-budget account and every category group, with the budgeting setting it had. The Budget, Statistics and Combined view pages show exactly what they showed before.
2. On **Settings > Budgets** the admin adds a budget, renames one, reorders them, and closes or reopens one. Closing needs its accounts closed first and at least one other open budget.
3. **Copy categories** (Settings > Budgets, on each open budget) copies groups and categories from another budget: **All**, or ticked groups (ticking one ticks its categories) and categories. It works any time, not only on a new budget.
4. **New account:** "On budget" becomes a **Budget** select: each open budget, or **Off budget**.
5. **Budget, Statistics and Categories pages:** a budget selector appears when there are two or more open budgets. Each page shows only that budget's accounts, categories, amounts and rollovers.
6. **Sidebar and the phone's Accounts page:** one section per open budget (its name, total, accounts and a **Combined view** link for it), then Off budget.
7. **Transaction forms:** the Category list shows the account's budget's categories. Changing the account re-renders it (the existing `/transactions/fields`).
8. **API:** `GET /api/v1/categories?account=<name>` lists that account's budget's categories; without `account` it lists the Default budget's (existing Shortcuts keep working). `POST /api/v1/transactions` finds the category in the account's budget.
9. The database refuses a category from another budget, an on-budget account without a budget, and an off-budget account with one.
10. `mise run lint`, `mise run check-generated` and `mise run coverage` pass, and `import-actual` of a real export still prints `0 mismatches`.

## Decisions

| Topic | Decision | Why |
|---|---|---|
| What a budget holds | Its on-budget accounts and its category groups, and through them its categories, monthly amounts, rollovers and transactions. Its budgeting setting (tracking or spending only) moves from `settings` onto the budget. | Everything the Budget page reads belongs to exactly one budget |
| Shared | Off-budget accounts, payees, users, API tokens, cards (they belong to accounts). | None of them is part of a month's budget |
| Transfers within a budget | Unchanged: no category, and they don't count. | Same as two on-budget accounts today |
| Transfers between budgets | Each side is money in or out of its own budget, like a transfer to an off-budget account today. The form's Category sets the side being entered; the other side gets its category from its own register. Uncategorized, they show in that budget's "uncategorized" note. | Each budget's numbers stay complete without the other's categories |
| Uncategorized rule | "Not a transfer between two accounts of the same budget", in place of "between two on-budget accounts". | Follows from the line above |
| Budget names | Required, unique (any case). The Default budget is an ordinary budget: it can be renamed and closed. | The owner can call it "Household" |
| Closing | Like closing an account: refused while the budget has open accounts, or when it is the last open budget. A closed budget leaves the selector, the sidebar and the new-account list; its accounts, categories, amounts and history stay, and Settings > Budgets lists it under Closed, with **Reopen**. | The owner's choice: budgets are closed, not deleted |
| Copy categories | Source: any other budget, closed ones too. The list shows **All**, then each group with its categories under it. Ticking a group ticks its categories, unticking one category unticks its group, and All ticks everything (`app.js`); the server copies exactly the categories that arrive. A ticked category brings its group. A group or category whose name already exists in the target (any case) isn't duplicated: the categories join that group, and existing categories are skipped. Names, order, hidden flags and income groups are copied; amounts and rollovers are not. The result says what was added and what was skipped. | The owner's choice: pick any part of another budget's structure |
| Current budget | A `mwga_budget` cookie, set by the selector (`POST /preferences`, like theme). Missing or unknown means the first budget. The page title shows the budget's name when there are two or more. | Per browser, like the other display preferences; no URL changes |
| Combined view | Per budget: `/accounts/on-budget?budget=<id>`, linked from each budget's sidebar section. | The sidebar lists budgets side by side, so each link names its own |
| Statistics | Per current budget; who works as now. | Income and categories are a budget's |
| Importers | The Actual import fills the Default budget. The CSV import goes into the chosen account, so into its budget. | Same entry points as now |
| `delete-account` | Unchanged: closed off-budget accounts only. | Off-budget accounts have no budget |

## Schema (migration `00007_budgets.sql`)

The current `budgets` table (amounts per month and category) is renamed `budget_amounts`, so `budgets` can name the new list.

```sql
-- +goose Up
ALTER TABLE budgets RENAME TO budget_amounts;
CREATE TABLE budgets (
  id         TEXT PRIMARY KEY,
  name       TEXT NOT NULL UNIQUE COLLATE NOCASE,
  budgeting  INTEGER NOT NULL DEFAULT 1, -- 0: track spending only
  closed     INTEGER NOT NULL DEFAULT 0,
  sort_order REAL NOT NULL
);
INSERT INTO budgets (id, name, budgeting, sort_order)
VALUES ('default', 'Default', IFNULL((SELECT value <> 'off' FROM settings WHERE key = 'budgeting'), 1), 1);
DELETE FROM settings WHERE key = 'budgeting';
ALTER TABLE accounts ADD COLUMN budget_id TEXT REFERENCES budgets(id);
UPDATE accounts SET budget_id = 'default' WHERE on_budget = 1;
ALTER TABLE category_groups ADD COLUMN budget_id TEXT NOT NULL DEFAULT 'default' REFERENCES budgets(id);
```

The `budgeting` value is what `budget.Budgeting` reads today: anything but `off` is on, and no row is on.

Triggers, the way `00003` and `00004` back their rules:
- `accounts`: `on_budget = 1` exactly when `budget_id IS NOT NULL`, on insert and update.
- `transactions`: a category's group must be in the account's budget, on insert and on update of `category_id` or `account_id`.
- `category_groups`: `budget_id` can't change once set (like `cards_account_fixed`).

`+goose Down` drops the new table, columns and triggers, puts the budgeting setting back from the Default budget, and renames `budget_amounts` back. It is for development databases: with more than one budget it loses which accounts and categories belonged where.

## Code

- **`ledger`:**
  - `Budget{ID, Name string; Budgeting, Closed bool}`, `Budgets(ctx)`, `CreateBudget(ctx, name)`, `RenameBudget`, `MoveBudget`, `CloseBudget` (refused with open accounts or when it is the last open one), `ReopenBudget`.
  - `CopyCategories(ctx, from, to string, categoryIDs []string) (CopyResult, error)`: copies those categories and their groups in one database transaction, merging by name.
  - `Account.BudgetID`; `NewAccount.BudgetID` replaces `OnBudget` ("" is off budget).
  - `CategoryGroups(ctx, budgetID)`; `CreateCategoryGroup` takes the budget.
  - `validate` refuses a category outside the account's budget; `legCategories` compares budgets instead of the on-budget flag.
  - `OnBudgetRegister` takes the budget id. (Built as `BudgetRegister`.)
- **`budget`:** every method takes the budget id (`Month(ctx, budgetID, month)` and so on); `Budgeting` and `SetBudgeting` read and write the budget's row. Queries filter by the budget's accounts and groups.
- **`stats`:** `Month(ctx, budgetID, month, who)`.
- **`auth`:** nothing.
- **Web:**
  - `currentBudget(r)` from the cookie; the selector component on the Budget, Statistics and Categories pages; the cookie in `/preferences`.
  - **Settings > Budgets** (`/budgets`, admin only): the list, add, rename, reorder, close and reopen, and **Copy categories** with its checkbox tree. (Built as its own page, `/budgets/{id}/copy?from=`, rather than a dialog: the tree depends on the budget copied from, which a page switches with plain links.)
  - **New account:** the Budget select.
  - **Sidebar and Accounts page:** a section per budget.
  - **Combined view:** `?budget=`.
- **API:** `?account=` on `/api/v1/categories`; `/api/v1/accounts` returns each account's `budget` name.
- **Shortcuts:** the mwga shortcuts ask for categories with `?account=<picked account>`.

## Tests

- **`db`:** the migration on a copy with accounts, groups, amounts, rollovers and the budgeting setting: all in Default, setting carried over, nothing lost; each trigger refuses its case.
- **`ledger`:** creating, renaming and reordering budgets; closing (refused with open accounts and for the last open budget) and reopening; Copy categories (all, some groups, single categories, merging into existing names, nothing duplicated, amounts left behind); a category from another budget refused; transfers within and across budgets get the right categories.
- **`budget` and `stats`:** two budgets with their own accounts and categories each show only their own; a cross-budget transfer counts in both, an in-budget one in neither; the Default budget's month is identical before and after the migration.
- **`web`:** the selector and the cookie; Settings > Budgets for the admin only (403 otherwise), closing and reopening, Copy categories; the new account form; the sidebar sections; the transaction form's categories following the account; the combined view per budget.
- **`api`:** categories per account; the Default budget without `account`.
- **Real data:** `import-actual` still prints `0 mismatches`, and on a copy of the owner's database the Budget page for December 2026 is identical before and after the migration.
- **Browser check:** a second budget end to end, desktop and phone.

## Implementation order

1. Migration and triggers, with `db` tests; `sqlc` queries renamed.
2. `ledger`: budgets, accounts and categories per budget, transfers, with tests.
3. `budget` and `stats` per budget, with tests and the before-and-after check on real data.
4. Web: the selector, Settings > Budgets with closing and Copy categories, new account, sidebar, forms, combined view, with tests and a browser check.
5. API and the shortcuts.
6. Docs: `architecture.md`, decision 30, the Shortcut guide, README.
