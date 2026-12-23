# Rules: a category condition and a card action

Goal: a rule can match on the transaction's category and can set its card. Example: `If category is Eletricity -> payee Eletricity Company, card xyz`. You pick Eletricity in the form or a Shortcut; the rule fills in the payee and the card.

Out of scope:
- **Other operators for the category:** only "is". No "is not" and no group match.
- **Make a rule:** it still fills in `payee is <name> -> category <category>`.
- **The API and the Shortcuts:** they don't send a card today, so the rule's card applies to everything they add. Nothing changes in them.

## Done when

1. The rule editor's condition field offers **Category**, with "is" and a category select grouped by budget and group, like the category action.
2. The editor's actions have **Set the card to**, a select of the open accounts' cards grouped by account.
3. A new transaction from the form, the Add page, the API, a CSV import or the interest job gets the card when a matching rule sets one, the transaction is in that card's account, and no card was picked. The card's balance moves with it.
4. A category condition sees the category you picked, or the one another rule set (see Order).
5. **Apply to existing** lists and makes card changes too, moving both cards' balances.
6. The rules list shows the new parts: `If category is Eletricity -> payee Eletricity Company, card xyz (Checking)`.
7. A rule can have the card as its only action.
8. `mise run lint`, `mise run check-generated` and `mise run coverage` pass.

## Decisions

| Topic | Decision | Why |
|---|---|---|
| What the category condition compares | The category id, "is" only. A rule matching a category of one budget only matches that budget's transactions | Categories are picked from a list, not typed |
| Order | Today's order (renames first, then the rest, in list order, first rule to set a field wins), repeated until a round changes nothing. Every rule sees the transaction as filled in so far. | So `notes contain "edp" -> category Eletricity` followed by `category is Eletricity -> payee Eletricity Company` works, although the rename runs first. Each field is set at most once, so it stops after at most four rounds. Existing rules give the same results as today. |
| Card action | Set only when no card was picked, and only on a transaction in the card's account | Same as the category: what you pick wins, and a card belongs to one account |
| Apply to existing | Replaces a card already set, like the category, and moves both balances in the same database transaction | Card balances are stored (decision 19) |
| CSV import | Rules set the card there too, with the balance moved | Rules run on every new transaction |
| Deleting a card a rule sets | Refused, naming the rules: "used by 1 rule; change or delete it in Rules first" | Same as a payee or category a rule uses |
| Deleting a category a rule matches on | Refused the same way (today only the category action counts) | A rule must not lose a condition and match more |
| `delete-account` | Also deletes the rules that set one of its cards; the preview counts them with the rules matching on the account | Same as rules matching on the account |

## Data

**Migration `00012_rules_category_card.sql`:** SQLite can't change a CHECK in place, so both tables are rebuilt (rows and ids kept):
- `rules` gains `set_card_id TEXT REFERENCES cards(id)`, and its CHECK becomes "at least one of payee, category or card".
- `rule_conditions` gains `category_id TEXT REFERENCES categories(id)`; `field` allows `'category'`; `(field = 'category') = (category_id IS NOT NULL)`; account and category use only `is`.
- Order, so the cascade from `rule_conditions` to `rules` deletes nothing: copy `rule_conditions` aside and drop it, rebuild `rules`, then recreate `rule_conditions` from the copy.

**Queries:** `ListRules` adds the card's id, name and account; `ListRuleConditions` the category's id and name; `CreateRule`, `UpdateRule` and `CreateRuleCondition` carry the new columns; `CountRulesForCategory` counts conditions too; new `CountRulesForCard`; `CountRulesOnAccount` and `DeleteRulesOnAccount` include rules setting one of the account's cards; `ListRuleCandidates` adds the card; `SetTransactionPayeeAndCategory` becomes `SetTransactionFromRule` with the card.

**Ledger:**
- `Condition` gains `CategoryID`, `CategoryName`; `Rule` gains `SetCardID`, `SetCardName`, `CardAccountID`, `CardAccountName`; `RuleInput` gains `SetCardID`.
- `applyRules(rules, payee, notes, account, category, card) (payee, category, card)`, called by `createTransaction` and the CSV import (which then moves the card).
- `RuleChange` gains `Card`, `NewCard`; `ApplyRule` moves the cards with `moveCard`.
- `DeleteCard` refuses a card a rule sets.

**Web:** the condition rows send a fifth list, `category`, in step with the other four; the editor reads `set_card`.

## Tests

- **`db`:** the new CHECKs; the migration keeps existing rules and their conditions.
- **`ledger`:**
  - a category condition on a picked category; on a category a rule set, with the rename rule listed first;
  - the card action: set when none was picked, kept when one was, ignored in another account, balance moved;
  - a card-only rule; existing rules give the same results;
  - Apply to existing with card changes and both balances;
  - CSV import with a card rule;
  - deleting a card or a category a rule uses is refused; `delete-account` deletes the rules setting its cards.
- **`web`:** the editor's Category field and card select, saving and the sentence, a 422 for a rule with no condition.
- **Browser check:** the editor on desktop and phone, and a new transaction from the form getting payee and card.

## Implementation order

1. Migration, queries, ledger (matching, order, card action, apply, deletes), with tests. About 1.5 h.
2. Editor, sentence and Apply list, with tests and the browser check. About 1 h.
3. Docs: `architecture.md`, decision 40, AGENTS.md status. About 15 min.
