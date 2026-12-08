# Cards

Goal: an account can have several payment cards, and its balance is split across them. You can see how much is on each card. The cards always add up to the account balance, or the page shows by how much they're off.

Out of scope:
- The iPhone Shortcut and the JSON API don't set a card. Shortcut payments arrive with no card, so they put that account's cards off by the payment amount until you pick the card on the transaction or edit the amounts.
- The budget, the sidebar and the Actual importer are unchanged.

## Done when

1. You add two cards to an account and split its balance between them. The account page shows both amounts and no warning.
2. Adding a transaction paid with card A lowers card A and the account balance by the same amount. Still no warning.
3. Adding a transaction with no card shows the cards as off by that amount, until you edit the amounts or set the transaction's card.
4. Saving card amounts that don't add up to the account balance is refused, and the error says how much is left to assign.
5. `mise run lint`, `mise run check-generated` and `mise run coverage` pass.

## Decisions

| Topic | Decision | Why |
|---|---|---|
| Card amount | `adjustment + SUM(amount of the card's transactions)`. Editing the amount to X sets `adjustment = X - SUM(...)` | The amount moves with every transaction that names the card and can still be set by hand. One column, nothing derived is stored |
| Transactions without a card | Move the account balance only, so the cards drift. The account page shows the gap | The card isn't known; guessing one would hide mistakes |
| Saving amounts | All of an account's cards are saved together, and only when they add up to the account balance | This is the moment the user makes them match |
| Card and account | A card belongs to one account, set when it's added, never moved. A transaction's card must belong to the transaction's account | Keeps every card's amount inside one account's balance. To move a card, add it to the other account and delete the old one |
| Deleting a card | Only when its amount is 0. Its transactions keep their data and lose the card | Same rule as closing an account. The other cards still add up |
| Transfers | Each leg has its own card or none, like `cleared`. Editing one leg never changes the other leg's card | Cards belong to one account; the legs are in two |
| Names | Required, unique per account regardless of case | Two cards with the same name in one account can't be told apart in a select |
| Closed accounts | Their cards are hidden and can't be added or edited | Nothing to pay with |

## Schema (migration `00004_cards.sql`)

```sql
-- +goose Up
CREATE TABLE cards (
  id         TEXT PRIMARY KEY,
  account_id TEXT NOT NULL REFERENCES accounts(id),
  name       TEXT NOT NULL COLLATE NOCASE,
  adjustment INTEGER NOT NULL DEFAULT 0,
  UNIQUE (account_id, name)
);
ALTER TABLE transactions ADD COLUMN card_id TEXT REFERENCES cards(id) ON DELETE SET NULL;
CREATE INDEX transactions_card ON transactions(card_id) WHERE card_id IS NOT NULL;
```

Triggers, each in a goose `StatementBegin`/`StatementEnd` block like `00003`:
- `transactions_card_account_insert`: `BEFORE INSERT ON transactions`, raises `a transaction's card must belong to its account` when `NEW.card_id IS NOT NULL` and the card's `account_id IS NOT NEW.account_id`.
- `transactions_card_account_update`: the same, `BEFORE UPDATE OF card_id, account_id ON transactions`.
- `cards_account_fixed`: `BEFORE UPDATE OF account_id ON cards`, raises `a card cannot move to another account`.

`+goose Down` drops the triggers, the index, the column and the table.

Queries, in a new `internal/db/queries/cards.sql`:
- `ListAccountCards(account_id)`: id, name, and `amount = adjustment + IFNULL(SUM(t.amount), 0)` (`LEFT JOIN transactions t ON t.card_id = c.id`), ordered by name.
- `ListOpenCards`: id, account_id and name of the cards of open accounts, ordered by name, for form selects.
- `GetCard`, `CreateCard`, `RenameCard`, `DeleteCard`.
- `SetCardAmount(amount, id)`: `UPDATE cards SET adjustment = ? - (SELECT IFNULL(SUM(amount), 0) FROM transactions WHERE card_id = cards.id) WHERE id = ?`.

In `transactions.sql`, `ListRegister` also selects the card name (`LEFT JOIN cards`), and the insert and update queries take `card_id`.

## Ledger (`internal/ledger/cards.go`)

```go
type Card struct {
	ID        string
	AccountID string
	Name      string
	Amount    int64
}

func (l *Ledger) Cards(ctx context.Context, accountID string) ([]Card, error) // with amounts
func (l *Ledger) OpenCards(ctx context.Context) ([]Card, error)               // no amounts, for selects
func (l *Ledger) CreateCard(ctx context.Context, accountID, name string) (string, error)
func (l *Ledger) RenameCard(ctx context.Context, id, name string) error
func (l *Ledger) DeleteCard(ctx context.Context, id string) error
func (l *Ledger) SetCardAmounts(ctx context.Context, accountID string, amounts map[string]int64) error
```

Validation errors, as `ValidationError`:
- **`CreateCard`:** the account must exist and be open. Name required and trimmed. A duplicate gives `a card named "X" already exists in this account`. New cards start at 0.
- **`RenameCard`:** the same name rules.
- **`DeleteCard`:** refused unless the amount is 0, with `move the remaining X to another card first`.
- **`SetCardAmounts`:** runs in one transaction. `amounts` must hold exactly the account's cards. If they don't add up to the account balance, it fails with `the cards add up to X, but the account balance is Y: Z left to assign`.

In `transactions.go`:
- **New field:** `TxInput`, `Transaction` and `RegisterRow` get `CardID` (and `RegisterRow` gets `CardName`).
- **Validation:** `validate` rejects a card that doesn't belong to `in.AccountID`, with `pick a card of this account`.
- **Transfers:** `insertCounterpart` sets no card. Updating a transfer leaves the other leg's card as it was.

## Pages

Account page (`views.RegisterBody`), for open accounts only:
- **Cards section** below the header, shown when the account has at least one card:
  - each card's name and amount (`class="money"`);
  - when the cards' sum differs from the balance, a warning: `Cards are off by Z` (Z = balance - sum);
  - an **Edit amounts** button swaps the section in place for a form with one amount input per card, filled with the current amounts, and the account balance shown above them;
  - **Save** re-renders the section, or re-renders the form with the error and a 422. **Cancel** re-renders the section.
- **Account settings**, under Rename and Close:
  - a **Cards** list, one row per card with a rename input, **Rename**, and **Delete** (`hx-confirm`);
  - an **Add card** form (name only).
  - Errors use the existing `AccountError` banner and keep the panel open.

Transaction forms (`views.TxFields`: the register's add form, the inline editor and `/transactions/new`):
- **Card select:** "No card" plus the cards of the selected account, between Payee and Category. Shown only when that account has cards.
- **Changing the account** already re-renders the fields (`GET /transactions/fields`), so the select follows. A card from the previous account falls back to "No card".
- **Data:** `FormOptions` gets `Cards []ledger.Card` from `OpenCards`; `TxForm` gets `CardID`.

Transaction rows (`views.TxRow`): when a transaction has a card, its second line ends with ` - <card name>`, for on- and off-budget rows alike.

Routes (session-authenticated, behind CSRF protection like the rest):

| Route | Does |
|---|---|
| `GET /accounts/{id}/cards` | The cards section (Cancel) |
| `GET /accounts/{id}/cards/edit` | The amounts form |
| `POST /accounts/{id}/cards/amounts` | `SetCardAmounts` |
| `POST /accounts/{id}/cards` | `CreateCard`, then re-renders `#register` with the settings open |
| `POST /cards/{id}` | `RenameCard`, same re-render |
| `POST /cards/{id}/delete` | `DeleteCard`, same re-render |

## Tests

- **`ledger`:**
  - a card's amount follows create, update, delete and card changes on its transactions;
  - setting amounts sets each adjustment, and a sum different from the balance is refused with the amount left;
  - a card from another account is refused;
  - deleting a card is refused while it holds money, and allowed at 0, after which its transactions have no card;
  - transfer legs keep their own cards;
  - duplicate names are refused regardless of case, while the same name in two accounts is allowed.
- **`db`:** the triggers refuse a mismatched card on insert and update, and refuse moving a card.
- **`web`:**
  - the cards section shows the off-by warning only when the sum differs;
  - the amounts form returns 422 with the error;
  - the card select appears only for accounts with cards;
  - a row shows its card name.

## Implementation order

1. Migration `00004_cards.sql`, the queries, `mise run generate`, and the `db` trigger tests.
2. `ledger`: cards, the `CardID` on transactions, tests.
3. Web: routes, the cards section and the amounts form, the card management in settings, the card select and the row label, tests.
4. Docs:
   - `architecture.md`: the data model, a domain rule for card amounts, and "Card" in the glossary;
   - `decisions.md`: entry 19, card amounts as adjustment plus transactions.
