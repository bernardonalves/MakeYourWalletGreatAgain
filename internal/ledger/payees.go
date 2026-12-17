package ledger

import (
	"context"

	"mwga/internal/db/gen"
)

type Payee struct {
	ID               string
	Name             string
	TransactionCount int64
}

func (l *Ledger) Payees(ctx context.Context) ([]Payee, error) {
	rows, err := l.q().ListPayeesWithCounts(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Payee, len(rows))
	for i, r := range rows {
		out[i] = Payee{ID: r.ID, Name: r.Name, TransactionCount: r.TransactionCount}
	}
	return out, nil
}

func (l *Ledger) Payee(ctx context.Context, id string) (Payee, error) {
	p, err := l.q().GetPayee(ctx, id)
	if err != nil {
		return Payee{}, notFound(err)
	}
	n, err := l.q().CountTransactionsForPayee(ctx, nullString(id))
	if err != nil {
		return Payee{}, err
	}
	return Payee{ID: p.ID, Name: p.Name, TransactionCount: n}, nil
}

func (l *Ledger) RenamePayee(ctx context.Context, id, name string) error {
	name, err := cleanName("name", name)
	if err != nil {
		return err
	}
	if _, err := l.Payee(ctx, id); err != nil {
		return err
	}
	err = l.q().RenamePayee(ctx, gen.RenamePayeeParams{Name: name, ID: id})
	if isUniqueViolation(err) {
		return invalid("name", "a payee named %q already exists; merge instead", name)
	}
	return err
}

// MergePayee moves every transaction from one payee to another, then deletes the first.
func (l *Ledger) MergePayee(ctx context.Context, fromID, toID string) error {
	if fromID == toID {
		return invalid("target", "pick a different payee")
	}
	return l.inTx(ctx, func(q *gen.Queries) error {
		for _, id := range []string{fromID, toID} {
			if _, err := q.GetPayee(ctx, id); err != nil {
				return notFound(err)
			}
		}
		err := q.ReassignPayee(ctx, gen.ReassignPayeeParams{ToID: nullString(toID), FromID: nullString(fromID)})
		if err != nil {
			return err
		}
		// Rules renaming to the merged payee rename to the one kept.
		if err := q.RepointRulePayee(ctx, gen.RepointRulePayeeParams{ToID: nullString(toID), FromID: nullString(fromID)}); err != nil {
			return err
		}
		return q.DeletePayee(ctx, fromID)
	})
}

func (l *Ledger) DeletePayee(ctx context.Context, id string) error {
	p, err := l.Payee(ctx, id)
	if err != nil {
		return err
	}
	if p.TransactionCount > 0 {
		return invalid("payee", "%q is used by %d transactions; merge it instead", p.Name, p.TransactionCount)
	}
	n, err := l.q().CountRulesForPayee(ctx, nullString(id))
	if err != nil {
		return err
	}
	if n > 0 {
		return invalid("payee", "%q is used by %s; change or delete them in Rules first", p.Name, rulesCount(n))
	}
	return l.q().DeletePayee(ctx, id)
}
