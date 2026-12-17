# Phase 3: rules and reconciliation

Goal: two things Actual does that mwga doesn't yet.
- **Rules** fill in new transactions: rename a messy payee ("CONTINENTE BATALHA 1234" becomes "Continente") and set a category ("notes contain gasolina" becomes Fuel), so the Shortcut and the form need fewer taps.
- **Reconciliation** checks an account against what the bank or the card apps show. When they match, every transaction is cleared and locked, so a balance you already checked can't drift.

How Actual does both, with links to its source: [research](../research/actual-budget-features.md), "Rules: ..." sections and "Reconciliation flow". Typical Actual rules look like `notes contains "gasolina" -> category Fuel` and `payee is <payee> -> category <category>`.

Out of scope:
- **Rule fields and actions beyond the list below:** amounts, dates, regex, "is not", notes and who actions, split actions, formulas. Each is a small addition later.
- **Stages and ranking:** Actual's pre/default/post stages and specificity scores. mwga uses list order (see Decisions).
- **Category learning:** Actual makes rules by itself after 3 of a payee's last 5 transactions share a category. mwga has **Make a rule** on a transaction instead.
- **Importing Actual's rules:** a household's few rules take a minute to make by hand.
- **Statement dates, partial reconciliation and history pages:** an account is checked as a whole, up to now, and shows its last reconciliation only.
- **Adjustment transactions:** when the numbers don't match, you find and fix the difference; mwga doesn't add one for it.

## Done when

1. **Settings > Rules** lists the household's rules and lets anyone add, edit, reorder and delete them.
2. A new transaction from the form, the Add page, the API (the Shortcuts) or a CSV import gets its payee renamed and its category set by matching rules, in the same database transaction that saves it.
3. A rule's page shows the existing transactions it would change and can apply it to them.
4. A transaction's editor has **Make a rule**, which opens a new rule filled in from it.
5. The Shortcuts offer **Let rules decide** at the top of the category list.
6. An account's page has **Reconcile**: enter each card's balance (or the account's, without cards). When they all match mwga, every transaction of the account becomes cleared and locked. When they don't, nothing changes and the differences are shown.
7. A locked transaction shows a lock before its date; tapping it unlocks it. Until then it can't be edited, its cleared check doesn't change and it can't be deleted. The database refuses it too.
8. `mise run lint`, `mise run check-generated` and `mise run coverage` pass, and an `import-actual` of a real export still prints `0 mismatches`.

## Rules

### What a rule is

A rule has conditions, a match mode and actions.
- **Conditions** compare text ignoring case:

  | Field | Operators | Compared with |
  |---|---|---|
  | Payee | is, contains, starts with | the payee name as typed or sent, before any rename |
  | Notes | is, contains, starts with | the notes |
  | Account | is | one account |

- **Match:** all conditions (the default) or any of them. A rule needs at least one condition and one action.
- **Actions:**
  - **Rename payee to** an existing payee, or a new name, which creates the payee when the rule is saved;
  - **Set category** to a category of any budget. It only applies to transactions in that budget's accounts.

Rules are shown as sentences: `If payee contains "continente" -> payee Continente, category Groceries`.

### When rules run

- **On every new transaction:** the web form, the Add page, the API and CSV imports. Not on edits, transfers, starting balances or `import-actual`, whose data Actual already ran its rules on.
- **Order:** rules that rename the payee run first, then the rest, each in list order. Later rules see the renamed payee. For each field, the first rule that sets it wins. (Built: a rule whose category belongs to another budget sets nothing on that transaction, so a later matching rule still can.)
- **What they change:**
  - **The payee:** always renamed when a rename rule matches, since renaming is the point.
  - **The category:** set only when none was picked, and only on an on-budget account in the category's budget. A category you pick always wins.
- **Results:** the saved row shows what the rules did; the API's 201 response carries the final payee and category.

### Rules page

- **Settings > Rules** (`/rules`) for every user, like Categories and Payees.
  - **The list:** each rule as its sentence, with up and down buttons, **Edit** and **Delete**.
- **Rule editor** (`/rules/new`, `/rules/{id}`):
  - **Conditions:** one row per condition (field, operator, value or account). **Add condition** re-renders the form with one more row: no client state.
  - **Actions:** the payee with the payee picker, the category select grouped by budget.
  - **Validation:** errors come back as 422 with the form.
- **Apply to existing** (on a saved rule's page): "Changes N transactions", the first 10 listed, and **Apply**.
  - **Skipped:** locked transactions, transfers and starting balances.
  - **Payees and categories** change as the rule says. Unlike on new transactions, a category already set is replaced, which the list shows before you apply.
- **Make a rule** (transaction editor): `/rules/new?payee=<name>&category=<id>`, prefilled as `payee is <name> -> category <category>`.

### Rule decisions

| Topic | Decision | Why |
|---|---|---|
| Where rules run | In `ledger`, inside `CreateTransaction` and the CSV import, in the same database transaction | One place for every entry point; nothing runs on a client |
| Order | Renames first, then list order; the first rule to set a field wins | Predictable without stages or scores, and an ordered list reads like mail filters |
| Category already picked | Kept | The person entering it knows better than a rule |
| Category of another budget | The action is skipped | A transaction's category must be in its account's budget (migration `00007`) |
| Who manages rules | Everyone | Same as categories and payees |
| Payee merge | Rules renaming to the merged payee now rename to the one kept | A merge must not break rules |
| Deleting a payee, a category or an account a rule uses | Payee and category: refused, naming the rules. Account (`delete-account`): the rules matching on it are deleted with it, and the preview lists them | Same as categories used by transactions; a rule losing its only condition would match everything |

## Reconciliation

### Flow

1. **Reconcile** is a fourth tile on the account page's toolbar.
2. It opens a form asking for what the bank or the card apps show, each field empty so you type it rather than confirm mwga's number:
   - **an account with cards:** one amount per card;
   - **an account without cards:** the account balance.
3. **Check** (`POST /accounts/{id}/reconcile`), in one database transaction:
   - with cards: every amount equals that card's balance in mwga, and the cards add up to the account balance;
   - without cards: the amount equals the account balance, cleared or not.
4. **A match:** every unlocked transaction of the account becomes cleared and locked. The account header shows "Reconciled 17 Dec 2026 at 1,234.56".
5. **No match:** nothing changes. The form comes back (422) with, for each card or the account, what you typed, what mwga has and the difference. Every card can match while the account still doesn't, when transactions have no card (the cards' amber dot today); then it shows both totals and says a transaction has no card. (Built this way rather than counting transactions without a card: older ones without a card, from before cards, would make the count misleading.)

### Locked transactions

- **The lock** sits before the date, in both layouts. Tapping it asks "Unlock this transaction? You can edit it again; the next Reconcile locks it again." and unlocks it (`POST /transactions/{id}/unlock`); it stays cleared.
- **Until it is unlocked:**
  - tapping the row shows "This transaction is locked" with **Unlock and edit** instead of the editor (built: it tells you why, and saves a tap);
  - its cleared check shows but doesn't change;
  - it can't be deleted.
- **Refused in the ledger:** editing, clearing or deleting a locked transaction ("this transaction is locked; unlock it first", 422). Triggers refuse changing its amount, account, date or cleared flag, or deleting it.
- **Transfers:** each leg locks and unlocks on its own. An edit of an unlocked leg that would change a locked other leg (amount, date) is refused, naming the other account.
- **Housekeeping still works** on locked transactions: merging or renaming payees, renaming categories, deleting a card (the transaction loses the card). Rules' **Apply to existing** skips them. `delete-account` deletes them, and its preview says how many.

### Reconciliation decisions

| Topic | Decision | Why |
|---|---|---|
| What you enter | Each card's balance, or the account's without cards | That is what the card apps and the bank show |
| Empty fields | You type every amount | Prefilled with mwga's numbers, Reconcile would become one tap that checks nothing |
| Compared with | The whole balance, cleared or not, and each card's stored balance | After a match everything is cleared, so nothing is left pending |
| All or nothing | One account at a time; one card off locks nothing | A partial lock would leave part of the balance unchecked |
| Locked means | Nothing changes until unlocked | One rule is easier to trust than a list of fields |
| Enforcement | In the ledger and in triggers | Actual only warns; a lock that can be edited through isn't a lock |
| History | A `reconciliations` row per match: date, balance, how many were locked, who | Shows the last one now; a history page can come later |
| Accounts | Any open account, on or off budget | Statements exist for both |

## Schema (migrations `00008` and `00009`)

Reconciliation was built first, so `reconciliations` and the triggers are migration `00008`, and the rules tables will be `00009`.

```sql
CREATE TABLE rules (
  id              TEXT PRIMARY KEY,
  match_any       INTEGER NOT NULL DEFAULT 0,
  set_payee_id    TEXT REFERENCES payees(id),
  set_category_id TEXT REFERENCES categories(id),
  sort_order      REAL NOT NULL,
  CHECK (set_payee_id IS NOT NULL OR set_category_id IS NOT NULL)
);
CREATE TABLE rule_conditions (
  id         TEXT PRIMARY KEY,
  rule_id    TEXT NOT NULL REFERENCES rules(id) ON DELETE CASCADE,
  field      TEXT NOT NULL CHECK (field IN ('payee', 'notes', 'account')),
  op         TEXT NOT NULL CHECK (op IN ('is', 'contains', 'starts_with')),
  value      TEXT NOT NULL DEFAULT '',
  account_id TEXT REFERENCES accounts(id),
  sort_order REAL NOT NULL,
  CHECK ((field = 'account') = (account_id IS NOT NULL)),
  CHECK (field <> 'account' OR op = 'is')
);
CREATE TABLE reconciliations (
  id            TEXT PRIMARY KEY,
  account_id    TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
  reconciled_on TEXT NOT NULL,  -- YYYY-MM-DD, the server's today
  balance       INTEGER NOT NULL,
  locked        INTEGER NOT NULL,
  created_by    INTEGER REFERENCES users(id)
);
```

Triggers:
- `transactions_reconciled_update`: refuses changing `amount`, `account_id`, `date` or `cleared` while `OLD.reconciled = 1 AND NEW.reconciled = 1`. Locking and unlocking (`reconciled` changing) are allowed.
- `transactions_reconciled_delete`: refuses deleting a row with `reconciled = 1`. `ledger.DeleteAccount` unlocks the account's rows first, in its own database transaction.

## Code

- **`ledger/rules.go`:**
  - CRUD: `Rule`, `Condition`, `Rules`, `Rule`, `CreateRule`, `UpdateRule`, `DeleteRule`, `MoveRule`.
  - **Running:** `applyRules(ctx, q, &in, account)`, called by `CreateTransaction` and the CSV import's inserts.
  - **Existing transactions:** `RuleChanges(ctx, id)` for the preview, `ApplyRule(ctx, id)`.
- **`ledger/reconcile.go`:** `Reconcile(ctx, accountID, amounts map[string]int64, by int64)` (card id to amount, or `""` for the account), returning the differences on no match; `Unlock(ctx, transactionID)`; `LastReconciliation(ctx, accountID)`.
  - **The lock check** goes in `UpdateTransaction` (both legs), `SetCleared` and `DeleteTransaction`.
  - **Others that change:** `MergePayee` repoints rules; `DeletePayee` and `DeleteCategory` refuse a payee or category a rule uses; `DeleteAccount` deletes the rules on its account and unlocks its rows.
- **Web:**
  - rules: `GET /rules`, `GET /rules/new`, `GET /rules/{id}`, `POST /rules`, `POST /rules/{id}`, `/{id}/move`, `/{id}/delete`, `/{id}/apply`;
  - reconciling: `GET /accounts/{id}/reconcile` (the form), `POST /accounts/{id}/reconcile`, `POST /transactions/{id}/unlock`;
  - a Rules link in Settings, the Reconcile tile, the lock before the date, Make a rule in the editor.
- **API:** no new endpoints. `POST /transactions` runs rules because `CreateTransaction` does.
- **Shortcuts:** both `.cherri` files put "Let rules decide" first in the category list; picking it sends no category.

## Tests

- **`ledger` (rules):**
  - each operator and field, all and any;
  - renames running first, and first wins per field;
  - a picked category kept;
  - another budget's category and off-budget accounts skipped;
  - transfers and starting balances untouched;
  - CSV import rows;
  - the preview and Apply (locked rows skipped);
  - a merge repointing a rule;
  - deleting a used payee or category refused.
- **`ledger` (reconciling):**
  - a match without cards, and with cards: everything cleared and locked, a `reconciliations` row;
  - no match: one card off, cards matching but transactions without a card, the account off; nothing changed, the differences returned;
  - a locked transaction's edit, cleared change and delete refused in the ledger, and amount, account, date, cleared and delete refused by the triggers through raw SQL;
  - unlock; a transfer whose other leg is locked;
  - `delete-account` with locked rows and with rules on the account.
- **`web`:** the rules pages (list, editor with Add condition, 422, apply), Make a rule, the reconcile form (match and the differences on no match), a locked row without the editor, the lock's unlock.
- **`api`:** a POST with no category gets the rule's category, and the 201 body shows it.
- **`db`:** migration `00008` up and down.
- **In the browser:** a rename and a category rule from the form and the Add page, and a reconcile with cards and one without, on desktop and phone.

## Implementation order

| Step | What | Time |
|---|---|---|
| 1 | Migration `00008`, the ledger's rules (CRUD, running, preview, apply) with tests | 2 to 3 h |
| 2 | Rules page, editor, Make a rule, Apply to existing | 2 to 3 h |
| 3 | The Shortcuts' "Let rules decide" | 30 min |
| 4 | Ledger: locking, triggers, `Reconcile`, `Unlock`, with tests | 1.5 h |
| 5 | Reconcile form, the lock before the date, the header line | 1.5 h |
| 6 | Docs: `architecture.md`, decision 32, the Shortcut guide, README, `AGENTS.md` status | 30 min |

Rules (1-3) and reconciliation (4-5) don't depend on each other, so each can be pushed alone.

## Open questions (the recommendation is what this spec assumes)

1. **Actions:** rename payee and set category only. Later candidates: set who (a card is always one person's), append notes.
2. **A picked category:** kept, so rules only fill an empty category on new transactions.
3. **Shortcuts:** add "Let rules decide" at the top of the category list.
4. **No match:** you find and fix the difference; there is no "lock anyway with an adjustment".
5. **Build order:** rules first (daily use through the Shortcuts), then reconciliation.
