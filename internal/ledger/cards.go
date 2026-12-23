package ledger

import (
	"context"
	"database/sql"

	"mwga/internal/db/gen"
)

// Card holds part of its account's balance. The balance is stored: SetCardBalances
// sets it, MoveBetweenCards shifts it to another card, and every write to a
// transaction paid with the card moves it (moveCard).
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
	if n, err := l.q().CountRulesForCard(ctx, nullString(id)); err != nil {
		return err
	} else if n > 0 {
		return invalid("card", "%q is used by %s; change or delete them in Rules first", c.Name, rulesCount(n))
	}
	return l.q().DeleteCard(ctx, id)
}

// SetCardBalances sets the balance of every card of an account at once, to what the
// user sees on the cards. They are saved even when they don't add up to the account
// balance; the account page then asks to check for missing transactions.
func (l *Ledger) SetCardBalances(ctx context.Context, accountID string, balances map[string]int64) error {
	return l.inTx(ctx, func(q *gen.Queries) error {
		if _, err := openAccount(ctx, q, accountID); err != nil {
			return err
		}
		cards, err := q.ListAccountCards(ctx, accountID)
		if err != nil {
			return err
		}
		if len(cards) != len(balances) {
			return invalid("cards", "set a balance for every card of this account")
		}
		for _, c := range cards {
			if _, ok := balances[c.ID]; !ok {
				return invalid("cards", "set a balance for every card of this account")
			}
		}
		for _, c := range cards {
			if err := q.SetCardBalance(ctx, gen.SetCardBalanceParams{Balance: balances[c.ID], ID: c.ID}); err != nil {
				return err
			}
		}
		return nil
	})
}

// MoveBetweenCards takes amount off one card of an open account and puts it on
// another of the same account. The account balance and the cards' total don't change,
// so no transaction is recorded. A card may go below zero, as a payment can take it.
func (l *Ledger) MoveBetweenCards(ctx context.Context, accountID, fromID, toID string, amount int64) error {
	return l.inTx(ctx, func(q *gen.Queries) error {
		if _, err := openAccount(ctx, q, accountID); err != nil {
			return err
		}
		cards, err := q.ListAccountCards(ctx, accountID)
		if err != nil {
			return err
		}
		found := map[string]bool{}
		for _, c := range cards {
			found[c.ID] = true
		}
		if !found[fromID] || !found[toID] {
			return invalid("cards", "pick two cards of this account")
		}
		if fromID == toID {
			return invalid("cards", "pick two different cards")
		}
		if amount <= 0 {
			return invalid("amount", "enter an amount above zero")
		}
		return moveCard(ctx, q, nullString(fromID), amount, nullString(toID), amount)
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

// moveCard applies one write to card balances, starting from their current values:
// the old amount comes back off the old card, then the new amount goes onto the new
// card. Either card may be empty.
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
