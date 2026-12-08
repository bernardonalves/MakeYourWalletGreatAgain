package ledger

import (
	"context"
	"database/sql"

	"mwga/internal/db/gen"
)

// Card holds part of its account's balance. The balance is stored: SetCardBalances
// sets it, and every write to a transaction paid with the card moves it (moveCard).
type Card struct {
	ID        string
	AccountID string
	Name      string
	Balance   int64
}

func toCards(rows []gen.Card) []Card {
	out := make([]Card, len(rows))
	for i, c := range rows {
		out[i] = Card{ID: c.ID, AccountID: c.AccountID, Name: c.Name, Balance: c.Balance}
	}
	return out
}

// Cards lists an account's cards by name.
func (l *Ledger) Cards(ctx context.Context, accountID string) ([]Card, error) {
	rows, err := l.q().ListAccountCards(ctx, accountID)
	return toCards(rows), err
}

// Card returns one card with its balance.
func (l *Ledger) Card(ctx context.Context, id string) (Card, error) {
	c, err := l.q().GetCard(ctx, id)
	if err != nil {
		return Card{}, notFound(err)
	}
	return toCards([]gen.Card{c})[0], nil
}

// OpenCards lists the cards of every open account, for transaction forms.
func (l *Ledger) OpenCards(ctx context.Context) ([]Card, error) {
	rows, err := l.q().ListOpenCards(ctx)
	return toCards(rows), err
}

// CreateCard adds a card with a zero balance to an open account.
func (l *Ledger) CreateCard(ctx context.Context, accountID, name string) (string, error) {
	name, err := cleanName("name", name)
	if err != nil {
		return "", err
	}
	if _, err := openAccount(ctx, l.q(), accountID); err != nil {
		return "", err
	}
	id := NewID()
	err = l.q().CreateCard(ctx, gen.CreateCardParams{ID: id, AccountID: accountID, Name: name})
	if isUniqueViolation(err) {
		return "", invalid("name", "a card named %q already exists in this account", name)
	}
	return id, err
}

func (l *Ledger) RenameCard(ctx context.Context, id, name string) error {
	name, err := cleanName("name", name)
	if err != nil {
		return err
	}
	if _, err := l.openCard(ctx, id); err != nil {
		return err
	}
	err = l.q().RenameCard(ctx, gen.RenameCardParams{Name: name, ID: id})
	if isUniqueViolation(err) {
		return invalid("name", "a card named %q already exists in this account", name)
	}
	return err
}

// DeleteCard removes a card that holds nothing; its transactions keep their data
// and lose the card.
func (l *Ledger) DeleteCard(ctx context.Context, id string) error {
	c, err := l.openCard(ctx, id)
	if err != nil {
		return err
	}
	if c.Balance != 0 {
		return invalid("card", "move the remaining %s to another card first", FormatAmount(c.Balance))
	}
	return l.q().DeleteCard(ctx, id)
}

// SetCardBalances sets the balance of every card of an account at once. They must
// add up to the account balance.
func (l *Ledger) SetCardBalances(ctx context.Context, accountID string, balances map[string]int64) error {
	return l.inTx(ctx, func(q *gen.Queries) error {
		a, err := openAccount(ctx, q, accountID)
		if err != nil {
			return err
		}
		cards, err := q.ListAccountCards(ctx, accountID)
		if err != nil {
			return err
		}
		if len(cards) != len(balances) {
			return invalid("cards", "set a balance for every card of this account")
		}
		var sum int64
		for _, c := range cards {
			b, ok := balances[c.ID]
			if !ok {
				return invalid("cards", "set a balance for every card of this account")
			}
			sum += b
		}
		if sum != a.Balance {
			return invalid("cards", "the cards add up to %s, but the account balance is %s: %s left to assign",
				FormatAmount(sum), FormatAmount(a.Balance), FormatAmount(a.Balance-sum))
		}
		for _, c := range cards {
			if err := q.SetCardBalance(ctx, gen.SetCardBalanceParams{Balance: balances[c.ID], ID: c.ID}); err != nil {
				return err
			}
		}
		return nil
	})
}

func (l *Ledger) openCard(ctx context.Context, id string) (gen.Card, error) {
	c, err := l.q().GetCard(ctx, id)
	if err != nil {
		return c, notFound(err)
	}
	_, err = openAccount(ctx, l.q(), c.AccountID)
	return c, err
}

func openAccount(ctx context.Context, q *gen.Queries, id string) (Account, error) {
	a, err := loadAccount(ctx, q, id)
	if err != nil {
		return a, err
	}
	if a.Closed {
		return a, invalid("account", "account %q is closed", a.Name)
	}
	return a, nil
}

// moveCard applies one transaction write to card balances, starting from their
// current values: the old amount comes back off the old card, then the new amount
// goes onto the new card. Either card may be empty.
func moveCard(ctx context.Context, q *gen.Queries, oldCard sql.NullString, oldAmount int64, newCard sql.NullString, newAmount int64) error {
	if oldCard.Valid {
		if err := q.AddToCardBalance(ctx, gen.AddToCardBalanceParams{Delta: -oldAmount, ID: oldCard.String}); err != nil {
			return err
		}
	}
	if !newCard.Valid {
		return nil
	}
	return q.AddToCardBalance(ctx, gen.AddToCardBalanceParams{Delta: newAmount, ID: newCard.String})
}
