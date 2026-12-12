package ledger

import (
	"context"
	"errors"

	"mwga/internal/db/gen"
)

type Account struct {
	ID             string
	Name           string
	OnBudget       bool
	Closed         bool
	Balance        int64
	ClearedBalance int64
}

func (l *Ledger) Accounts(ctx context.Context) ([]Account, error) {
	rows, err := l.q().ListAccountsWithBalances(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Account, len(rows))
	for i, r := range rows {
		out[i] = Account{
			ID: r.ID, Name: r.Name, OnBudget: r.OnBudget == 1, Closed: r.Closed == 1,
			Balance: r.Balance, ClearedBalance: r.ClearedBalance,
		}
	}
	return out, nil
}

func (l *Ledger) Account(ctx context.Context, id string) (Account, error) {
	return loadAccount(ctx, l.q(), id)
}

// ResolveAccount finds an account by id, then by name (case-insensitive).
func (l *Ledger) ResolveAccount(ctx context.Context, ref string) (Account, error) {
	a, err := loadAccount(ctx, l.q(), ref)
	if !errors.Is(err, ErrNotFound) {
		return a, err
	}
	row, err := l.q().GetAccountByName(ctx, ref)
	if err != nil {
		return Account{}, notFound(err)
	}
	return loadAccount(ctx, l.q(), row.ID)
}

func loadAccount(ctx context.Context, q *gen.Queries, id string) (Account, error) {
	a, err := q.GetAccount(ctx, id)
	if err != nil {
		return Account{}, notFound(err)
	}
	b, err := q.GetAccountBalance(ctx, id)
	if err != nil {
		return Account{}, err
	}
	return Account{
		ID: a.ID, Name: a.Name, OnBudget: a.OnBudget == 1, Closed: a.Closed == 1,
		Balance: b.Balance, ClearedBalance: b.ClearedBalance,
	}, nil
}

type NewAccount struct {
	Name            string
	OnBudget        bool
	StartingBalance int64
	CreatedBy       int64 // the user, recorded on the starting balance transaction
}

// CreateAccount adds an account. A non-zero starting balance becomes a
// "Starting Balance" transaction dated today.
func (l *Ledger) CreateAccount(ctx context.Context, in NewAccount) (string, error) {
	name, err := cleanName("name", in.Name)
	if err != nil {
		return "", err
	}
	id := NewID()
	err = l.inTx(ctx, func(q *gen.Queries) error {
		if err := insertAccount(ctx, q, id, name, in.OnBudget); err != nil || in.StartingBalance == 0 {
			return err
		}
		payeeID, err := findOrCreatePayee(ctx, q, "Starting Balance")
		if err != nil {
			return err
		}
		return q.InsertTransaction(ctx, gen.InsertTransactionParams{
			ID: NewID(), AccountID: id, Date: l.Today(), Amount: in.StartingBalance,
			PayeeID: nullString(payeeID), Cleared: 1, IsStartingBalance: 1, SortOrder: l.sortOrder(),
			CreatedBy: nullUser(in.CreatedBy),
		})
	})
	return id, err
}

func insertAccount(ctx context.Context, q *gen.Queries, id, name string, onBudget bool) error {
	order, err := q.NextAccountSortOrder(ctx)
	if err != nil {
		return err
	}
	err = q.CreateAccount(ctx, gen.CreateAccountParams{ID: id, Name: name, OnBudget: boolInt(onBudget), SortOrder: order})
	if isUniqueViolation(err) {
		return invalid("name", "an account named %q already exists", name)
	}
	return err
}

func (l *Ledger) RenameAccount(ctx context.Context, id, name string) error {
	name, err := cleanName("name", name)
	if err != nil {
		return err
	}
	if _, err := l.Account(ctx, id); err != nil {
		return err
	}
	err = l.q().RenameAccount(ctx, gen.RenameAccountParams{Name: name, ID: id})
	if isUniqueViolation(err) {
		return invalid("name", "an account named %q already exists", name)
	}
	return err
}

// CloseAccount requires a zero balance, so closed accounts never hide money.
func (l *Ledger) CloseAccount(ctx context.Context, id string) error {
	a, err := l.Account(ctx, id)
	if err != nil {
		return err
	}
	if a.Balance != 0 {
		return invalid("balance", "move the remaining %s out before closing", FormatAmount(a.Balance))
	}
	return l.q().SetAccountClosed(ctx, gen.SetAccountClosedParams{Closed: 1, ID: id})
}

func (l *Ledger) ReopenAccount(ctx context.Context, id string) error {
	if _, err := l.Account(ctx, id); err != nil {
		return err
	}
	return l.q().SetAccountClosed(ctx, gen.SetAccountClosedParams{Closed: 0, ID: id})
}
