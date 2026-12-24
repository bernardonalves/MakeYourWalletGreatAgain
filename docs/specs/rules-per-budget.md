# Rules: per budget, a category condition, a card action, copy and move

Goal:
- **Each rule belongs to one list:** a budget, or **Off budget**. It runs only on new transactions in that list's accounts, and its editor offers only that list's categories, accounts and cards.
- **A rule can match on the category and set the card.** Example: `If category is Electricity -> payee Electricity Company, card xyz (Checking)`. You pick Electricity in the form or a Shortcut; the rule fills in the payee and the card.
- **A rule can be copied or moved** to another budget or to Off budget.

Out of scope:
- **Other operators for the category:** only "is". No "is not" and no group match.
- **Copying or moving several rules at once:** one rule at a time.
- **Rules that run in every budget:** a rename you want everywhere is one rule per list (Copy makes that one click).
- **The API and the Shortcuts:** they don't send a card, so the rule's card applies to everything they add. Nothing changes in them.

## Done when

1. **Rules page:** a switch with each open budget and **Off budget** (plain links, `?list=<budget id>` or `?list=off`, starting on the current budget). Each list has its own rules and order.
2. **Editor:**
   - Conditions: Payee, Notes, Account (that list's accounts) and, in a budget, **Category is** (that budget's categories by group).
   - Actions: rename the payee; in a budget, set the category; **set the card** (the cards of that list's accounts, by account). The card can be the only action.
3. **Running:** a new transaction from the form, the Add page, the API, a CSV import or the interest job runs the rules of its account's list. A rule's card is set when the transaction is in the card's account and no card was picked; the card's balance moves with it.
4. **Category condition:** sees the category you picked, or the one another rule set (see Order).
5. **Copy and Move** on a rule's page, to any other list (see Copy and move).
6. **Apply to existing:** only that list's transactions; it lists and makes card changes too, moving both cards' balances.
7. **Make a rule** on a transaction opens the editor in the transaction's list.
8. The rules list reads `If category is Electricity -> payee Electricity Company, card xyz (Checking)`.
9. `mise run lint`, `mise run check-generated` and `mise run coverage` pass.

## Decisions

| Topic | Decision | Why |
|---|---|---|
| Lists | `rules.budget_id`: a budget, or empty for Off budget. Triggers keep a rule's categories in its budget and its accounts and cards in its list's accounts. | No rule silently skipping a transaction because its category is in another budget; shorter selects |
| Off budget | Its own list, without the category condition and action (off-budget transactions have no category) | The owner's choice: keeps what rules do on off-budget accounts today |
| Category condition | The category id, "is" only | Categories are picked from a list, not typed |
| Order | Today's order (renames first, then the rest, in list order, first rule to set a field wins), repeated until a round changes nothing. Every rule sees the transaction as filled in so far. | So `notes contain "edp" -> category Electricity` followed by `category is Electricity -> payee Electricity Company` works, although the rename runs first. Each field is set at most once, so it stops after at most four rounds; existing rules give the same results as today |
| Card action | Set only when no card was picked, and only on a transaction in the card's account | What you pick wins; a card belongs to one account, and a list can have several accounts |
| Apply to existing | Replaces a card already set, like the category, and moves both balances in the same database transaction | Card balances are stored (decision 19) |
| CSV import | Rules set the card there too, with the balance moved | Rules run on every new transaction |
| Deleting | A card a rule sets, or a category a rule matches on, can't be deleted: "used by 1 rule; change or delete it in Rules first". `delete-account` also deletes the rules setting one of its cards | Same as a payee or category a rule uses today |

## Copy and move

- **Where:** on a saved rule's page, **Copy or move to** with a select of the other lists and two buttons, **Copy** and **Move**.
- **What carries over:**
  - payee and notes conditions, and the payee rename: always;
  - categories (condition or action): to the target budget's category with the same name, ignoring case; when the target has two, the one whose group has the same name too;
  - accounts and cards: never, since each belongs to one list;
  - to Off budget: no categories.
- **What can't carry over:**
  - **a condition:** refused, naming it ("Side has no category Electricity"), because the copy would match other transactions;
  - **an action:** dropped, and the notice says which kind ("Copied to Side, without its card."); refused when no action would be left.
- **Copy** adds a new rule at the end of the target's list. **Move** keeps the rule (same id) and puts it at the end of the target's list. Both open the rule's page in its new list, so you can add what was dropped, such as a card of that list.

## Existing rules

The migration puts each rule in the list where it acts today, so nothing changes for the transactions it fills in:
1. **An "all" rule with an account condition:** that account's list, since it only ever matched there.
2. **Otherwise, a rule that sets a category:** that category's budget.
3. **Otherwise:** the first open budget (Default, unless it was closed or moved down).

Parts that could never act in the chosen list are dropped: a category action in another budget, or an "any" rule's account condition on another list's account. A rule left with no condition or no action is deleted, and so is an "all" rule with account conditions in two lists, which never matched. A payee rename that ran in every budget now runs only in that first budget; copy it to the others.

## Data

**Migration `00012_rules_per_budget.sql`:** SQLite can't change a CHECK in place, so both tables are rebuilt, keeping rows and ids.
- `rules` gains `budget_id TEXT REFERENCES budgets(id)` (empty for Off budget) and `set_card_id TEXT REFERENCES cards(id)`; its CHECK becomes "at least one of payee, category or card".
- `rule_conditions` gains `category_id TEXT REFERENCES categories(id)`; `field` allows `'category'`; `(field = 'category') = (category_id IS NOT NULL)`; account and category use only `is`.
- **Triggers:** a rule's category is in its budget and its card's account is in its list; a condition's account and category are in its rule's list; a rule's list can't change while it has conditions that don't fit (the ledger rewrites a moved rule's conditions first).
- **Order,** so the cascade from `rule_conditions` to `rules` deletes nothing: copy `rule_conditions` aside and drop it, rebuild `rules`, recreate `rule_conditions` from the copy, then add the triggers.

**Ledger:**
- `Rule` gains `BudgetID`, `SetCardID`, `SetCardName`, `CardAccountID`, `CardAccountName`; `Condition` gains `CategoryID`, `CategoryName`; `RuleInput` gains `BudgetID`, `SetCardID`.
- `Rules(ctx, list)`; `applyRules(rules, payee, notes, account, category, card) (payee, category, card)` with the rules of the account's list, called by `createTransaction` and the CSV import (which then moves the card).
- `CopyRuleTo(ctx, id, list) (newID, dropped, error)` and `MoveRuleTo(ctx, id, list) (dropped, error)` (`MoveRule` already moves a rule up or down), each one database transaction. `dropped` names the actions left behind.
- `RuleChange` gains `Card`, `NewCard`; `ApplyRule` moves the cards with `moveCard`.
- `DeleteCard` refuses a card a rule sets; `DeleteCategory` counts category conditions too.

**Web:** `?list=` on `/rules` and `/rules/new`; the condition rows send a fifth list, `category`, in step with the other four; the editor reads `set_card`; `POST /rules/{id}/copy` and `/rules/{id}/move-to` with `list`.

## Tests

- **`db`:** the new CHECKs and triggers; the migration's placement of existing rules (each of the three cases, a dropped part, a deleted rule).
- **`ledger`:**
  - rules run only in their list; Off budget's rules on off-budget accounts;
  - a category condition on a picked category, and on one a rule set, with the rename rule listed first;
  - the card action: set when none was picked, kept when one was, ignored in another account, balance moved; a card-only rule;
  - Apply to existing with card changes and both balances; CSV import with a card rule;
  - copy and move: categories matched by name (and group), a condition that can't carry refused, an action dropped and named, nothing left refused, Off budget without categories;
  - deleting a card or a category a rule uses is refused; `delete-account` deletes the rules setting its cards.
- **`web`:** the list switch, the editor per list (no category fields in Off budget), saving and the sentence, copy and move with their notices, Make a rule's list, a 422 for a rule with no condition.
- **Browser check:** the Rules page and editor on desktop and phone, and a new transaction from the form getting payee and card.

## Implementation order

1. Migration with the placement of existing rules, queries, ledger (lists, matching, order, card action, apply, deletes), with tests. About 2 h.
2. Copy and move in the ledger, with tests. About 45 min.
3. Rules page switch, editor, sentence, Apply list, copy and move, Make a rule, with tests and the browser check. About 1.5 h.
4. Docs: `architecture.md`, decision 40, AGENTS.md status. About 15 min.
