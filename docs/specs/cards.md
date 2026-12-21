# Cards

Goal: an account can have several payment cards, and its balance is split across them. Each card stores its own balance, which you can set by hand. A transaction paid with a card moves that card's current balance. When the cards don't add up to the account balance, the account page asks you to check that every transaction is registered.

Out of scope:
- The iPhone Shortcut and the JSON API don't set a card. Shortcut payments arrive with no card, so the cards no longer add up to the account balance until you pick the card on the transaction or edit the balances.
- The budget, the sidebar and the Actual importer are unchanged.

## Done when

1. You add two cards to an account and split its balance between them. The account page shows both balances and no notice.
2. Adding a transaction paid with card A lowers card A's balance and the account balance by the same amount. Still no notice.
3. Changing that transaction's amount or card moves the cards by the difference, starting from their current balances. Deleting it gives the amount back to the card.
4. Adding a transaction with no card shows the notice, until you edit the balances or set the transaction's card.
5. Card balances that don't add up to the account balance are saved as typed, and the cards section shows the notice.
6. `mise run lint`, `mise run check-generated` and `mise run coverage` pass.

## Decisions

| Topic | Decision | Why |
|---|---|---|
| Card balance | Stored on the card. Only two things change it: setting it by hand, and a write to a transaction that names the card. It is never recomputed from the card's transactions | The card holds what you say it holds. History doesn't override a balance you typed |
| Transactions moving a card | Every write applies a difference to the card's current balance. **Create** adds the amount. **Delete** takes it back. **Edit** takes back the old amount from the old card, then adds the new amount to the new card | The cards move exactly as much as the account balance does, so a matching split stays matching |
| Transactions without a card | Move the account balance only, so the cards drift. The cards section shows the notice | The card isn't known; guessing one would hide mistakes |
| Saving balances | All of an account's cards are saved together, as typed, whatever their total. When the total differs from the account balance, the cards section asks to check that every transaction is registered | The balances are what the user sees on the cards. A gap usually means a missing transaction, which the user has to find |
| Card and account | A card belongs to one account, set when it's added, never moved. A transaction's card must belong to the transaction's account | Keeps every card's balance inside one account's balance. To move a card, add it to the other account and delete the old one |
| Deleting a card | Only when its balance is 0. Its transactions keep their data and lose the card | Same rule as closing an account. The other cards' total doesn't change |
| Transfers | Each leg has its own card or none, like `cleared`. Editing one leg never changes the other leg's card. When the edit changes the amount, the other leg's card (if any) still moves by its leg's difference | Cards belong to one account; the legs are in two |
| Names | Required, unique per account regardless of case | Two cards with the same name in one account can't be told apart in a select |
| Closed accounts | Their cards are hidden and can't be added or edited | Nothing to pay with |

## Schema (migration `00004_cards.sql`)

```sql
-- +goose Up
CREATE TABLE cards (
  id         TEXT PRIMARY KEY,
  account_id TEXT NOT NULL REFERENCES accounts(id),
  name       TEXT NOT NULL COLLATE NOCASE,
  balance    INTEGER NOT NULL DEFAULT 0,
  UNIQUE (account_id, name)
);
ALTER TABLE transactions ADD COLUMN card_id TEXT REFERENCES cards(id) ON DELETE SET NULL;
CREATE INDEX transactions_card ON transactions(card_id) WHERE card_id IS NOT NULL;
```

Triggers, each in a goose `StatementBegin`/`StatementEnd` block like `00003`:
- `transactions_card_account_insert`: `BEFORE INSERT ON transactions`, raises `a transaction's card must belong to its account` when `NEW.card_id IS NOT NULL` and the card's `account_id IS NOT NEW.account_id`.
- `transactions_card_account_update`: the same, `BEFORE UPDATE OF card_id, account_id ON transactions`.
- `cards_account_fixed`: `BEFORE UPDATE OF account_id ON cards`, raises `a card cannot move to another account`.

The triggers guard which card a transaction may name. Balances move in the ledger, not in triggers.

`+goose Down` drops the triggers, the index, the column and the table.

Queries, in a new `internal/db/queries/cards.sql`:
- `ListAccountCards(account_id)`: the account's cards with their balances, ordered by name.
- `ListOpenCards`: the cards of open accounts, ordered by name, for form selects.
- `GetCard`, `CreateCard`, `RenameCard`, `DeleteCard`.
- `SetCardBalance(balance, id)`: sets the balance (manual edit).
- `AddToCardBalance(delta, id)`: `UPDATE cards SET balance = balance + ? WHERE id = ?` (transaction writes).

In `transactions.sql`, `ListRegister` also selects the card name (`LEFT JOIN cards`), and the insert and update queries take `card_id`.

## Ledger (`internal/ledger/cards.go`)

```go
type Card struct {
	ID        string
	AccountID string
	Name      string
	Balance   int64
}

func (l *Ledger) Cards(ctx context.Context, accountID string) ([]Card, error) // with balances
func (l *Ledger) Card(ctx context.Context, id string) (Card, error)           // its account, for the web handlers
func (l *Ledger) OpenCards(ctx context.Context) ([]Card, error)               // for selects
func (l *Ledger) CreateCard(ctx context.Context, accountID, name string) (string, error)
func (l *Ledger) RenameCard(ctx context.Context, id, name string) error
func (l *Ledger) DeleteCard(ctx context.Context, id string) error
func (l *Ledger) SetCardBalances(ctx context.Context, accountID string, balances map[string]int64) error
```

Validation errors, as `ValidationError`:
- **`CreateCard`:** the account must exist and be open. Name required and trimmed. A duplicate gives `a card named "X" already exists in this account`. New cards start at 0.
- **`RenameCard`:** the same name rules.
- **`DeleteCard`:** refused unless the balance is 0, with `move the remaining X to another card first`.
- **`SetCardBalances`:** runs in one transaction. `balances` must hold exactly the account's cards. Any total is saved.

In `transactions.go`:
- **New field:** `TxInput`, `Transaction` and `RegisterRow` get `CardID` (and `RegisterRow` gets `CardName`).
- **Validation:** `validate` rejects a card that doesn't belong to `in.AccountID`, with `pick a card of this account`.
- **Moving balances:** one helper, `moveCard(ctx, q, oldCard, oldAmount, newCard, newAmount)`. It takes `oldAmount` back from `oldCard`, then adds `newAmount` to `newCard`; an empty card is skipped. It runs inside the same database transaction as the write, for every leg the write touches:
  - `CreateTransaction`: no old card. The new transfer counterpart has no card, so only the leg being saved moves.
  - `UpdateTransaction`: the leg being edited, plus the transfer counterpart when its amount changes (its card stays the same).
  - `DeleteTransaction`: both legs, with no new card.
- **Transfers:** `insertCounterpart` sets no card. Updating a transfer leaves the other leg's card as it was.

## Pages

Account page (`views.RegisterBody`), for open accounts only:
- **Cards section** below the header, shown when the account has at least one card:
  - each card's name and balance (`class="money"`);
  - when the cards' total differs from the account balance, a notice: `The cards add up to X, but this account should hold Y. Check that all of this account's transactions are registered.`;
  - an **Edit balances** button swaps the section in place for a form with one balance input per card, filled with the current balances, and the account balance shown above them;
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

Transaction writes on the account page already re-render all of `#register`, so the cards section updates with them.

Routes (session-authenticated, behind CSRF protection like the rest):

| Route | Does |
|---|---|
| `GET /accounts/{id}/cards` | The cards section (Cancel) |
| `GET /accounts/{id}/cards/edit` | The balances form |
| `POST /accounts/{id}/cards/balances` | `SetCardBalances` |
| `GET /accounts/{id}/cards/move` | The move form (added later, see Move money) |
| `POST /accounts/{id}/cards/move` | `MoveBetweenCards` |
| `POST /accounts/{id}/cards` | `CreateCard`, then re-renders `#register` with the settings open |
| `POST /cards/{id}` | `RenameCard`, same re-render |
| `POST /cards/{id}/delete` | `DeleteCard`, same re-render |

### Move money (added 2026-12-21)

Moving money from one card to another used to mean working out and typing both balances.

- **Button:** **Move money**, next to **Edit balances**, when the account has two or more cards.
- **Form:** swaps the section in place. The cards' balances stay listed above it, then **From**, **To** and **Amount**. From and To start empty, so a preselected card can't send money the wrong way. The options have no balances, since privacy mode can't blur them there.
- **`MoveBetweenCards(ctx, accountID, fromID, toID, amount)`:** both cards change in one database transaction. Refused: the same card twice, a card of another account, an amount of zero or less, a closed account. A card may go below zero, as a payment can already take it.
- **Not recorded:** no transaction and no history. The account balance and the cards' total don't change.

## Tests

- **`ledger`:**
  - creating, editing and deleting a card transaction moves the card's current balance;
  - after a manual balance edit, later transactions move from the typed balance, and older transactions never recompute it;
  - moving a transaction to another card takes the amount from one card and gives it to the other;
  - moving a transaction to another account takes it back from the old card;
  - a transfer edit moves the counterpart's card by its leg's difference, and deleting a transfer gives both legs back to their cards;
  - setting balances saves any total, and needs a balance for every card;
  - a card from another account is refused;
  - deleting a card is refused while it holds money and allowed at 0, after which its transactions have no card;
  - duplicate names are refused regardless of case, while the same name in two accounts is allowed.
- **`db`:** the triggers refuse a mismatched card on insert and update, and refuse moving a card.
- **`web`:**
  - the cards section shows the notice only when the total differs;
  - the balances form returns 422 when an amount doesn't parse;
  - the card select appears only for accounts with cards;
  - a row shows its card name.

## Implementation order

1. Migration `00004_cards.sql`, the queries, `mise run generate`, and the `db` trigger tests.
2. `ledger`: cards, the `CardID` on transactions, `moveCard` on every write path, tests.
3. Web: routes, the cards section and the balances form, the card management in settings, the card select and the row label, tests.
4. Docs:
   - `architecture.md`: the data model, a domain rule for card balances, and "Card" in the glossary;
   - `decisions.md`: entry 19, stored card balances moved by card transactions.
