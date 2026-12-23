package ledger

import (
	"context"
	"errors"

	"mwga/internal/db/gen"
)

type Account struct {
	ID             string
	Name           string
	OnBudget       bool   // in a budget
	BudgetID       string // "" off budget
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
			ID: r.ID, Name: r.Name, OnBudget: r.OnBudget == 1, BudgetID: r.BudgetID.String, Closed: r.Closed == 1,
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
		ID: a.ID, Name: a.Name, OnBudget: a.OnBudget == 1, BudgetID: a.BudgetID.String, Closed: a.Closed == 1,
		Balance: b.Balance, ClearedBalance: b.ClearedBalance,
	}, nil
}

type NewAccount struct {
	Name            string
	BudgetID        string // the budget it belongs to; "" for an off-budget account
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
		if err := insertAccount(ctx, q, id, name, in.BudgetID); err != nil || in.StartingBalance == 0 {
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

// insertAccount adds an account to an open budget, or off budget when budgetID is "".
func insertAccount(ctx context.Context, q *gen.Queries, id, name, budgetID string) error {
	if budgetID != "" {
		b, err := q.GetBudget(ctx, budgetID)
		if err != nil {
			return invalid("budget", "unknown budget")
		}
		if b.Closed == 1 {
			return invalid("budget", "budget %q is closed", b.Name)
		}
	}
	order, err := q.NextAccountSortOrder(ctx)
	if err != nil {
		return err
	}
	err = q.CreateAccount(ctx, gen.CreateAccountParams{
		ID: id, Name: name, OnBudget: boolInt(budgetID != ""), BudgetID: nullString(budgetID), SortOrder: order,
	})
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

// CloseAccount requires a zero balance, so closed accounts never hide money. It turns
// the account's interest off.
func (l *Ledger) CloseAccount(ctx context.Context, id string) error {
	a, err := l.Account(ctx, id)
	if err != nil {
		return err
	}
	if a.Balance != 0 {
		return invalid("balance", "move the remaining %s out before closing", FormatAmount(a.Balance))
	}
	return l.inTx(ctx, func(q *gen.Queries) error {
		if err := q.TurnOffInterest(ctx, id); err != nil {
			return err
		}
		return q.SetAccountClosed(ctx, gen.SetAccountClosedParams{Closed: 1, ID: id})
	})
}

func (l *Ledger) ReopenAccount(ctx context.Context, id string) error {
	if _, err := l.Account(ctx, id); err != nil {
		return err
	}
	return l.q().SetAccountClosed(ctx, gen.SetAccountClosedParams{Closed: 0, ID: id})
}

// Deletion is what deleting an account removes, or removed.
type Deletion struct {
	Account      Account
	Cards        int
	Transactions int
	// Transfers to other accounts. Their other side stays, as a plain transaction
	// paid to a payee named after the deleted account.
	Transfers int
	Locked    int // transactions locked by a reconciliation; they go too
	Rules     int // rules matching on the account or setting one of its cards; they go too
}

// AccountDeletion says what DeleteAccount would remove, without changing anything.
func (l *Ledger) AccountDeletion(ctx context.Context, id string) (Deletion, error) {
	return deletion(ctx, l.q(), id)
}

// DeleteAccount permanently deletes a closed off-budget account with its cards and
// transactions. Closing required a zero balance, and off-budget transactions have no
// category, so the budget doesn't change; the other side of each transfer stays in
// its account as a plain transaction, so no other balance changes either.
func (l *Ledger) DeleteAccount(ctx context.Context, id string) (Deletion, error) {
	var d Deletion
	err := l.inTx(ctx, func(q *gen.Queries) error {
		var err error
		if d, err = deletion(ctx, q, id); err != nil {
			return err
		}
		transfers, err := q.ListAccountTransfers(ctx, id)
		if err != nil {
			return err
		}
		if len(transfers) > 0 {
			payeeID, err := findOrCreatePayee(ctx, q, d.Account.Name)
			if err != nil {
				return err
			}
			for _, t := range transfers {
				if err := q.DetachTransfer(ctx, gen.DetachTransferParams{PayeeID: nullString(payeeID), ID: t.OtherID}); err != nil {
					return err
				}
			}
		}
		if err := q.UnlockAccountTransactions(ctx, id); err != nil {
			return err
		}
		if err := q.DeleteRulesOnAccount(ctx, nullString(id)); err != nil {
			return err
		}
		if err := q.DeleteAccountTransactions(ctx, id); err != nil {
			return err
		}
		if err := q.DeleteAccountCards(ctx, id); err != nil {
			return err
		}
		return q.DeleteAccount(ctx, id)
	})
	return d, err
}

func deletion(ctx context.Context, q *gen.Queries, id string) (Deletion, error) {
	a, err := loadAccount(ctx, q, id)
	if err != nil {
		return Deletion{}, err
	}
	if !a.Closed {
		return Deletion{}, invalid("account", "%s is open; close it first", a.Name)
	}
	if a.OnBudget {
		return Deletion{}, invalid("account", "%s is on budget; only off-budget accounts can be deleted", a.Name)
	}
	cards, err := q.ListAccountCards(ctx, id)
	if err != nil {
		return Deletion{}, err
	}
	n, err := q.CountAccountTransactions(ctx, id)
	if err != nil {
		return Deletion{}, err
	}
	transfers, err := q.ListAccountTransfers(ctx, id)
	if err != nil {
		return Deletion{}, err
	}
	locked, err := q.CountLockedTransactions(ctx, id)
	if err != nil {
		return Deletion{}, err
	}
	rules, err := q.CountRulesOnAccount(ctx, nullString(id))
	if err != nil {
		return Deletion{}, err
	}
	return Deletion{Account: a, Cards: len(cards), Transactions: int(n), Transfers: len(transfers), Locked: int(locked), Rules: int(rules)}, nil
}
