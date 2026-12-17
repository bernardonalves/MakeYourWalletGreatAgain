# Multiple budgets

Goal: one mwga instance holds several budgets, for example "Household" and "Side business". Each budget has its own on-budget accounts, category groups and categories, monthly amounts, rollovers and budgeting setting. The migration creates a **Default** budget and puts every on-budget account and every category in it, so nothing changes until a second budget is added. Off-budget accounts, payees and users stay shared by the whole instance.

## To confirm with the owner

My recommendation comes first in each; the rest of the spec assumes it.

1. **Who sees which budget:** **every user sees every budget** (as today, where every user sees everything). The alternative, budgets with members, is a later step on top of this.
2. **Who manages budgets** (add, rename, delete): **the admin only**, like People.
3. **A new budget's categories:** the admin picks **a copy of an existing budget's groups and categories** (no amounts), or **none**.
4. **Moving an account to another budget:** **out of scope.** An account's budget is picked when it is created. Moving it would leave its transactions with another budget's categories.
5. **Which budget a page shows:** **remembered per browser** (a cookie, like the theme), switched from a selector on the Budget, Statistics and Categories pages.

Out of scope:
- **Budget members and permissions** (see 1).
- **Moving accounts between budgets** (see 4).
- **Copying or merging budgets'** data later on, and **per-budget payees.**
- **Separate databases or files per budget:** it is one database.

## Done when

1. After the migration, a **Default** budget holds every on-budget account and every category group, with the budgeting setting it had. The Budget, Statistics and Combined view pages show exactly what they showed before.
2. On **Settings > Budgets** the admin adds a budget (name, and categories copied from another budget or none), renames one, reorders them, and deletes one that has no accounts.
3. **New account:** "On budget" becomes a **Budget** select: each budget, or **Off budget**.
4. **Budget, Statistics and Categories pages:** a budget selector appears when there are two or more budgets. Each page shows only that budget's accounts, categories, amounts and rollovers.
5. **Sidebar and the phone's Accounts page:** one section per budget (its name, total, accounts and a **Combined view** link for it), then Off budget.
6. **Transaction forms:** the Category list shows the account's budget's categories. Changing the account re-renders it (the existing `/transactions/fields`).
7. **API:** `GET /api/v1/categories?account=<name>` lists that account's budget's categories; without `account` it lists the Default budget's (existing Shortcuts keep working). `POST /api/v1/transactions` finds the category in the account's budget.
8. The database refuses a category from another budget, an on-budget account without a budget, and an off-budget account with one.
9. `mise run lint`, `mise run check-generated` and `mise run coverage` pass, and `import-actual` of a real export still prints `0 mismatches`.

## Decisions

| Topic | Decision | Why |
|---|---|---|
| What a budget holds | Its on-budget accounts and its category groups, and through them its categories, monthly amounts, rollovers and transactions. Its budgeting setting (tracking or spending only) moves from `settings` onto the budget. | Everything the Budget page reads belongs to exactly one budget |
| Shared | Off-budget accounts, payees, users, API tokens, cards (they belong to accounts). | None of them is part of a month's budget |
| Transfers within a budget | Unchanged: no category, and they don't count. | Same as two on-budget accounts today |
| Transfers between budgets | Each side is money in or out of its own budget, like a transfer to an off-budget account today. The form's Category sets the side being entered; the other side gets its category from its own register. Uncategorized, they show in that budget's "uncategorized" note. | Each budget's numbers stay complete without the other's categories |
| Uncategorized rule | "Not a transfer between two accounts of the same budget", in place of "between two on-budget accounts". | Follows from the line above |
| Budget names | Required, unique (any case). The Default budget is an ordinary budget: it can be renamed, not deleted while it holds accounts. | The owner can call it "Household" |
| Deleting | Only a budget with no accounts. Its groups, categories, amounts and rollovers go with it, after a confirm. | Nothing with transactions disappears |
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
  - `Budget{ID, Name string; Budgeting bool}`, `Budgets(ctx)`, `CreateBudget(ctx, name, copyFrom string)`, `RenameBudget`, `MoveBudget`, `DeleteBudget` (refused while it has accounts).
  - `Account.BudgetID`; `NewAccount.BudgetID` replaces `OnBudget` ("" is off budget).
  - `CategoryGroups(ctx, budgetID)`; `CreateCategoryGroup` takes the budget.
  - `validate` refuses a category outside the account's budget; `legCategories` compares budgets instead of the on-budget flag.
  - `OnBudgetRegister` takes the budget id.
- **`budget`:** every method takes the budget id (`Month(ctx, budgetID, month)` and so on); `Budgeting` and `SetBudgeting` read and write the budget's row. Queries filter by the budget's accounts and groups.
- **`stats`:** `Month(ctx, budgetID, month, who)`.
- **`auth`:** nothing.
- **Web:**
  - `currentBudget(r)` from the cookie; the selector component on the Budget, Statistics and Categories pages; the cookie in `/preferences`.
  - **Settings > Budgets** (`/budgets`, admin only).
  - **New account:** the Budget select.
  - **Sidebar and Accounts page:** a section per budget.
  - **Combined view:** `?budget=`.
- **API:** `?account=` on `/api/v1/categories`; `/api/v1/accounts` returns each account's `budget` name.
- **Shortcuts:** the mwga shortcuts ask for categories with `?account=<picked account>`.

## Tests

- **`db`:** the migration on a copy with accounts, groups, amounts, rollovers and the budgeting setting: all in Default, setting carried over, nothing lost; each trigger refuses its case.
- **`ledger`:** creating, renaming, reordering and deleting budgets (refused with accounts; copying categories); a category from another budget refused; transfers within and across budgets get the right categories.
- **`budget` and `stats`:** two budgets with their own accounts and categories each show only their own; a cross-budget transfer counts in both, an in-budget one in neither; the Default budget's month is identical before and after the migration.
- **`web`:** the selector and the cookie; Settings > Budgets for the admin only; the new account form; the sidebar sections; the transaction form's categories following the account; the combined view per budget.
- **`api`:** categories per account; the Default budget without `account`.
- **Real data:** `import-actual` still prints `0 mismatches`, and on a copy of the owner's database the Budget page for December 2026 is identical before and after the migration.
- **Browser check:** a second budget end to end, desktop and phone.

## Implementation order

1. Migration and triggers, with `db` tests; `sqlc` queries renamed.
2. `ledger`: budgets, accounts and categories per budget, transfers, with tests.
3. `budget` and `stats` per budget, with tests and the before-and-after check on real data.
4. Web: the selector, Settings > Budgets, new account, sidebar, forms, combined view, with tests and a browser check.
5. API and the shortcuts.
6. Docs: `architecture.md`, decision 30, the Shortcut guide, README.
