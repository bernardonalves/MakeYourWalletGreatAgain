package ledger

import (
	"context"
	"database/sql"
	"errors"

	"mwga/internal/db/gen"
)

// Reconciling checks an account against what the bank and the card apps show; a
// match clears and locks every transaction. See docs/specs/phase-3.md.

func errLocked() error {
	return invalid("transaction", "this transaction is locked; unlock it first")
}

// otherLocked refuses a change that would reach the locked other leg of a transfer.
func otherLocked(ctx context.Context, q *gen.Queries, other gen.Transaction) error {
	a, err := q.GetAccount(ctx, other.AccountID)
	if err != nil {
		return err
	}
	return invalid("transaction", "the other side of this transfer, in %s, is locked; unlock it first", a.Name)
}

// ReconcileLine compares what was typed for one card, or for the account (CardID
// and Name ""), with what mwga has.
type ReconcileLine struct {
	CardID, Name string
	Typed, Mwga  int64
}

// ReconcileCheck is the result of Reconcile: the lines compared, the account
// balance and, with cards, what they add up to; on a match, how many transactions
// it locked.
type ReconcileCheck struct {
	Lines      []ReconcileLine
	Balance    int64
	CardsTotal int64
	Matched    bool
	Locked     int64
}

// Reconcile compares typed (card id -> amount, or "" -> the balance of an account
// without cards) with mwga. When every amount matches, and the cards add up to the
// account balance, every unlocked transaction of the account becomes cleared and
// locked, and the match is recorded. Otherwise nothing changes.
func (l *Ledger) Reconcile(ctx context.Context, accountID string, typed map[string]int64, by int64) (ReconcileCheck, error) {
	var c ReconcileCheck
	err := l.inTx(ctx, func(q *gen.Queries) error {
		a, err := openAccount(ctx, q, accountID)
		if err != nil {
			return err
		}
		cards, err := q.ListAccountCards(ctx, accountID)
		if err != nil {
			return err
		}
		c = ReconcileCheck{Balance: a.Balance, Matched: true}
		if len(cards) == 0 {
			v, ok := typed[""]
			if !ok {
				return invalid("balance", "enter the account's balance")
			}
			c.Lines = []ReconcileLine{{Typed: v, Mwga: a.Balance}}
		}
		for _, card := range cards {
			v, ok := typed[card.ID]
			if !ok {
				return invalid("balance", "enter the balance of %s", card.Name)
			}
			c.Lines = append(c.Lines, ReconcileLine{CardID: card.ID, Name: card.Name, Typed: v, Mwga: card.Balance})
			c.CardsTotal += card.Balance
		}
		for _, line := range c.Lines {
			if line.Typed != line.Mwga {
				c.Matched = false
			}
		}
		if len(cards) > 0 && c.CardsTotal != a.Balance {
			c.Matched = false
		}
		if !c.Matched {
			return nil
		}
		if c.Locked, err = q.LockAccountTransactions(ctx, accountID); err != nil {
			return err
		}
		return q.CreateReconciliation(ctx, gen.CreateReconciliationParams{
			ID: NewID(), AccountID: accountID, ReconciledOn: l.Today(), Balance: a.Balance, Locked: c.Locked, CreatedBy: nullUser(by),
		})
	})
	return c, err
}

// Reconciliation is an account's latest match; On is "" when it has none.
type Reconciliation struct {
	On              string
	Balance, Locked int64
}

func (l *Ledger) LastReconciliation(ctx context.Context, accountID string) (Reconciliation, error) {
	r, err := l.q().LastReconciliation(ctx, accountID)
	if errors.Is(err, sql.ErrNoRows) {
		return Reconciliation{}, nil
	}
	if err != nil {
		return Reconciliation{}, err
	}
	return Reconciliation{On: r.ReconciledOn, Balance: r.Balance, Locked: r.Locked}, nil
}

// Unlock lets a locked transaction change again; it stays cleared, and the other
// leg of a transfer stays as it is. The next match locks it again.
func (l *Ledger) Unlock(ctx context.Context, id string) error {
	if _, err := l.q().GetTransaction(ctx, id); err != nil {
		return notFound(err)
	}
	return l.q().UnlockTransaction(ctx, id)
}
