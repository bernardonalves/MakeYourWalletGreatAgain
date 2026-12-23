package ledger

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"mwga/internal/db/gen"
)

// TxInput is a transaction as entered by the user. Set TransferAccountID for a
// transfer (PayeeName is then ignored); otherwise PayeeName is looked up
// case-insensitively and created if missing.
type TxInput struct {
	ID                string // optional on create; makes retries idempotent
	AccountID         string
	Date              string
	Amount            int64
	PayeeName         string
	TransferAccountID string
	CategoryID        string
	CardID            string
	ForUserID         int64 // the user it was for ("who"); 0 is shared. Never set on transfers
	Notes             string
	Cleared           bool
	CreatedBy         int64 // the user adding it; 0 when unknown (command-line imports)
}

// Transaction is one stored row, with the names needed to show or edit it.
type Transaction struct {
	ID                string
	AccountID         string
	Date              string
	Amount            int64
	PayeeName         string
	TransferAccountID string
	CategoryID        string
	CardID            string
	ForUserID         int64
	Notes             string
	Cleared           bool
	Reconciled        bool
	CreatedByName     string // "" when unknown
}

type RegisterRow struct {
	ID                  string
	AccountID           string
	AccountName         string // shown in the combined view
	Date                string
	Amount              int64
	Payee               string
	TransferAccountName string
	Category            string
	CardName            string
	ForName             string // the user it was for; "" is shared
	Notes               string
	Cleared             bool
	Reconciled          bool
}

const PageSize = 100

// Register returns one page of an account's transactions, newest first, and the total count.
func (l *Ledger) Register(ctx context.Context, accountID string, page int) ([]RegisterRow, int, error) {
	if page < 1 {
		page = 1
	}
	rows, err := l.q().ListRegister(ctx, gen.ListRegisterParams{
		AccountID: accountID, Limit: PageSize, Offset: int64((page - 1) * PageSize),
	})
	if err != nil {
		return nil, 0, err
	}
	total, err := l.q().CountRegister(ctx, accountID)
	if err != nil {
		return nil, 0, err
	}
	out := make([]RegisterRow, len(rows))
	for i, r := range rows {
		out[i] = toRegisterRow(r)
	}
	return out, int(total), nil
}

// RegisterFilter narrows the combined view of every on-budget account. Inside each
// list any item matches; an empty list doesn't filter. Who and the categories must
// both match, and GroupIDs, CategoryIDs and Uncategorized add up: a group's
// categories, these categories, or uncategorized ones.
type RegisterFilter struct {
	Who           []Who    // Shared (no who, and not a transfer or a starting balance) and user ids
	GroupIDs      []string // every category of these groups
	CategoryIDs   []string // these categories
	Uncategorized bool     // the budget's uncategorized transactions
}

// BudgetRegister returns one page of every transaction in a budget's accounts, closed
// accounts included, newest first, with how many match the filter and their total.
func (l *Ledger) BudgetRegister(ctx context.Context, budgetID string, f RegisterFilter, page int) ([]RegisterRow, int, int64, error) {
	if page < 1 {
		page = 1
	}
	var shared int64
	users := []int64{}
	for _, w := range f.Who {
		switch {
		case w == Shared:
			shared = 1
		case w > 0:
			users = append(users, int64(w))
		}
	}
	p := gen.CountOnBudgetRegisterParams{
		BudgetID: nullString(budgetID), AnyWho: flag(len(f.Who) > 0), Shared: shared, UserIds: jsonList(users),
		AnyCategory: flag(len(f.GroupIDs) > 0 || len(f.CategoryIDs) > 0 || f.Uncategorized),
		GroupIds:    jsonList(f.GroupIDs), CategoryIds: jsonList(f.CategoryIDs), Uncategorized: flag(f.Uncategorized),
	}
	rows, err := l.q().ListOnBudgetRegister(ctx, gen.ListOnBudgetRegisterParams{
		BudgetID: p.BudgetID, AnyWho: p.AnyWho, Shared: p.Shared, UserIds: p.UserIds, AnyCategory: p.AnyCategory,
		GroupIds: p.GroupIds, CategoryIds: p.CategoryIds, Uncategorized: p.Uncategorized,
		Lim: PageSize, Off: int64((page - 1) * PageSize),
	})
	if err != nil {
		return nil, 0, 0, err
	}
	sum, err := l.q().CountOnBudgetRegister(ctx, p)
	if err != nil {
		return nil, 0, 0, err
	}
	out := make([]RegisterRow, len(rows))
	for i, r := range rows {
		out[i] = toRegisterRow(gen.ListRegisterRow(r))
	}
	return out, int(sum.N), sum.Total, nil
}

func flag(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

// jsonList encodes ids as a JSON array, which the queries read with json_each.
func jsonList[T int64 | string](ids []T) string {
	if ids == nil {
		return "[]"
	}
	b, _ := json.Marshal(ids)
	return string(b)
}

// RegisterRow returns one transaction as its account's register shows it.
func (l *Ledger) RegisterRow(ctx context.Context, id string) (RegisterRow, error) {
	r, err := l.q().GetRegisterRow(ctx, id)
	if err != nil {
		return RegisterRow{}, notFound(err)
	}
	return toRegisterRow(gen.ListRegisterRow(r)), nil
}

func toRegisterRow(r gen.ListRegisterRow) RegisterRow {
	return RegisterRow{
		ID: r.ID, AccountID: r.AccountID, AccountName: r.AccountName, Date: r.Date, Amount: r.Amount, Notes: r.Notes,
		Payee: r.PayeeName.String, TransferAccountName: r.TransferAccountName.String,
		Category: r.CategoryName.String, CardName: r.CardName.String, ForName: r.ForName.String,
		Cleared: r.Cleared == 1, Reconciled: r.Reconciled == 1,
	}
}

// SetCleared marks one transaction (one leg of a transfer) cleared or not. Nothing
// else changes: not the amount, the other leg, or any card balance.
func (l *Ledger) SetCleared(ctx context.Context, id string, cleared bool) error {
	t, err := l.q().GetTransaction(ctx, id)
	if err != nil {
		return notFound(err)
	}
	if t.Reconciled == 1 {
		return errLocked()
	}
	return l.q().SetTransactionCleared(ctx, gen.SetTransactionClearedParams{Cleared: boolInt(cleared), ID: id})
}

func (l *Ledger) Transaction(ctx context.Context, id string) (Transaction, error) {
	q := l.q()
	t, err := q.GetTransaction(ctx, id)
	if err != nil {
		return Transaction{}, notFound(err)
	}
	out := Transaction{
		ID: t.ID, AccountID: t.AccountID, Date: t.Date, Amount: t.Amount,
		CategoryID: t.CategoryID.String, CardID: t.CardID.String, ForUserID: t.ForUserID.Int64,
		Notes: t.Notes, Cleared: t.Cleared == 1, Reconciled: t.Reconciled == 1,
	}
	if t.CreatedBy.Valid {
		name, err := q.GetUsername(ctx, t.CreatedBy.Int64)
		if err != nil {
			return Transaction{}, err
		}
		out.CreatedByName = name
	}
	if t.PayeeID.Valid {
		p, err := q.GetPayee(ctx, t.PayeeID.String)
		if err != nil {
			return Transaction{}, err
		}
		out.PayeeName = p.Name
	}
	if t.TransferID.Valid {
		other, err := q.GetTransaction(ctx, t.TransferID.String)
		if err != nil {
			return Transaction{}, err
		}
		out.TransferAccountID = other.AccountID
	}
	return out, nil
}

// CreateTransaction inserts a transaction (and its counterpart for a transfer).
// If in.ID already exists, nothing changes and created is false. A client's in.ID
// must be a UUID, kept in canonical form: it ends up in URLs.
func (l *Ledger) CreateTransaction(ctx context.Context, in TxInput) (id string, created bool, err error) {
	id = in.ID
	if id == "" {
		id = NewID()
	} else if u, perr := uuid.Parse(id); perr != nil {
		return "", false, invalid("id", "id must be a UUID")
	} else {
		id = u.String()
	}
	err = l.inTx(ctx, func(q *gen.Queries) error {
		created, err = l.createTransaction(ctx, q, id, in)
		return err
	})
	return id, created, err
}

// createTransaction is CreateTransaction inside an open database transaction.
func (l *Ledger) createTransaction(ctx context.Context, q *gen.Queries, id string, in TxInput) (created bool, err error) {
	if _, err := q.GetTransaction(ctx, id); err == nil {
		return false, nil
	} else if !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	var link *gen.Transaction // a rule's transfer: the other leg already there
	if in.TransferAccountID == "" {
		if a, err := loadAccount(ctx, q, in.AccountID); err == nil {
			rules, err := loadRules(ctx, q)
			if err != nil {
				return false, err
			}
			var transfer string
			in.PayeeName, transfer, in.CategoryID, in.CardID = applyRules(rules, in.PayeeName, in.Notes, a, in.CategoryID, in.CardID)
			if transfer != "" {
				var ok bool
				if link, ok, err = transferLeg(ctx, q, transfer, in.Date, in.Amount); err != nil {
					return false, err
				} else if ok {
					in.TransferAccountID, in.PayeeName = transfer, ""
				}
			}
		}
	}
	v, err := validate(ctx, q, in)
	if err != nil {
		return false, err
	}
	row := gen.InsertTransactionParams{
		ID: id, AccountID: v.account.ID, Date: in.Date, Amount: in.Amount,
		PayeeID: nullString(v.payeeID), CategoryID: nullString(v.category), CardID: nullString(in.CardID),
		ForUserID: nullUser(v.forUser), Notes: in.Notes, Cleared: boolInt(in.Cleared), SortOrder: l.sortOrder(),
		CreatedBy: nullUser(in.CreatedBy),
	}
	if v.transfer != nil {
		otherID := NewID()
		if link != nil {
			otherID = link.ID
		}
		row.TransferID = nullString(otherID)
		if err := q.InsertTransaction(ctx, row); err != nil {
			return false, err
		}
		if link != nil {
			err = linkLeg(ctx, q, *link, id, v)
		} else {
			err = l.insertCounterpart(ctx, q, otherID, id, in, v)
		}
		if err != nil {
			return false, err
		}
	} else if err := q.InsertTransaction(ctx, row); err != nil {
		return false, err
	}
	return true, moveCard(ctx, q, sql.NullString{}, 0, row.CardID, in.Amount)
}

// UpdateTransaction rewrites a transaction and keeps its transfer counterpart in step:
// the counterpart follows date, amount (negated) and notes; cleared and the card stay
// per leg. Card balances move by the change on each leg.
func (l *Ledger) UpdateTransaction(ctx context.Context, id string, in TxInput) error {
	return l.inTx(ctx, func(q *gen.Queries) error {
		old, err := q.GetTransaction(ctx, id)
		if err != nil {
			return notFound(err)
		}
		if old.Reconciled == 1 {
			return errLocked()
		}
		v, err := validate(ctx, q, in)
		if err != nil {
			return err
		}

		var keep *gen.Transaction
		if old.TransferID.Valid {
			other, err := q.GetTransaction(ctx, old.TransferID.String)
			if err != nil {
				return err
			}
			if v.transfer != nil && other.AccountID == v.transfer.ID {
				keep = &other
			} else {
				if other.Reconciled == 1 {
					return otherLocked(ctx, q, other)
				}
				// Unlink first: the counterpart's UNIQUE transfer_id would block re-linking.
				old.TransferID = sql.NullString{}
				if err := q.UpdateTransaction(ctx, updateParams(old)); err != nil {
					return err
				}
				if err := q.DeleteTransaction(ctx, other.ID); err != nil {
					return err
				}
				if err := moveCard(ctx, q, other.CardID, other.Amount, sql.NullString{}, 0); err != nil {
					return err
				}
			}
		}

		row := gen.Transaction{
			ID: id, AccountID: v.account.ID, Date: in.Date, Amount: in.Amount,
			PayeeID: nullString(v.payeeID), CategoryID: nullString(v.category), CardID: nullString(in.CardID),
			ForUserID: nullUser(v.forUser), Notes: in.Notes, Cleared: boolInt(in.Cleared),
		}
		switch {
		case keep != nil:
			row.TransferID = nullString(keep.ID)
			before, oldAmount := *keep, keep.Amount
			keep.Date, keep.Amount, keep.Notes = in.Date, -in.Amount, in.Notes
			if !v.otherKeeps {
				keep.CategoryID = nullString(v.otherCategory)
			}
			if keep.Reconciled == 1 && *keep != before {
				return otherLocked(ctx, q, before)
			}
			if err := q.UpdateTransaction(ctx, updateParams(*keep)); err != nil {
				return err
			}
			if err := moveCard(ctx, q, keep.CardID, oldAmount, keep.CardID, keep.Amount); err != nil {
				return err
			}
			if err := q.UpdateTransaction(ctx, updateParams(row)); err != nil {
				return err
			}
		case v.transfer != nil:
			otherID := NewID()
			row.TransferID = nullString(otherID)
			if err := q.UpdateTransaction(ctx, updateParams(row)); err != nil {
				return err
			}
			if err := l.insertCounterpart(ctx, q, otherID, id, in, v); err != nil {
				return err
			}
		default:
			if err := q.UpdateTransaction(ctx, updateParams(row)); err != nil {
				return err
			}
		}
		return moveCard(ctx, q, old.CardID, old.Amount, row.CardID, in.Amount)
	})
}

// DeleteTransaction removes a transaction and, for a transfer, both legs.
func (l *Ledger) DeleteTransaction(ctx context.Context, id string) error {
	return l.inTx(ctx, func(q *gen.Queries) error {
		t, err := q.GetTransaction(ctx, id)
		if err != nil {
			return notFound(err)
		}
		if t.Reconciled == 1 {
			return errLocked()
		}
		if t.TransferID.Valid {
			other, err := q.GetTransaction(ctx, t.TransferID.String)
			if err != nil {
				return err
			}
			if other.Reconciled == 1 {
				return otherLocked(ctx, q, other)
			}
			if err := q.DeleteTransaction(ctx, other.ID); err != nil {
				return err
			}
			if err := moveCard(ctx, q, other.CardID, other.Amount, sql.NullString{}, 0); err != nil {
				return err
			}
		}
		if err := q.DeleteTransaction(ctx, id); err != nil {
			return err
		}
		return moveCard(ctx, q, t.CardID, t.Amount, sql.NullString{}, 0)
	})
}

func (l *Ledger) insertCounterpart(ctx context.Context, q *gen.Queries, otherID, id string, in TxInput, v validated) error {
	return q.InsertTransaction(ctx, gen.InsertTransactionParams{
		ID: otherID, AccountID: v.transfer.ID, Date: in.Date, Amount: -in.Amount,
		CategoryID: nullString(v.otherCategory), Notes: in.Notes,
		TransferID: nullString(id), SortOrder: l.sortOrder(), CreatedBy: nullUser(in.CreatedBy),
	})
}

type validated struct {
	account       *Account
	transfer      *Account
	payeeID       string
	category      string
	otherCategory string
	otherKeeps    bool // the other leg is in another budget and keeps its category
	forUser       int64
}

func validate(ctx context.Context, q *gen.Queries, in TxInput) (validated, error) {
	var v validated
	if _, err := time.Parse(DateLayout, in.Date); err != nil {
		return v, invalid("date", "date must look like 2026-12-31")
	}
	a, err := loadAccount(ctx, q, in.AccountID)
	if errors.Is(err, ErrNotFound) {
		return v, invalid("account", "unknown account")
	}
	if err != nil {
		return v, err
	}
	if a.Closed {
		return v, invalid("account", "account %q is closed", a.Name)
	}
	v.account = &a

	if in.TransferAccountID != "" {
		t, err := loadAccount(ctx, q, in.TransferAccountID)
		if errors.Is(err, ErrNotFound) {
			return v, invalid("payee", "unknown transfer account")
		}
		if err != nil {
			return v, err
		}
		if t.ID == a.ID {
			return v, invalid("payee", "can't transfer to the same account")
		}
		if t.Closed {
			return v, invalid("payee", "account %q is closed", t.Name)
		}
		v.transfer = &t
	} else if name := strings.TrimSpace(in.PayeeName); name != "" {
		if v.payeeID, err = findOrCreatePayee(ctx, q, name); err != nil {
			return v, err
		}
	}

	var categoryIn string // the budget the category belongs to
	if in.CategoryID != "" {
		if categoryIn, err = categoryBudget(ctx, q, in.CategoryID); errors.Is(err, ErrNotFound) {
			return v, invalid("category", "unknown category")
		} else if err != nil {
			return v, err
		}
	}
	if in.CardID != "" {
		c, err := q.GetCard(ctx, in.CardID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return v, err
		}
		if err != nil || c.AccountID != a.ID {
			return v, invalid("card", "pick a card of this account")
		}
	}
	if in.ForUserID != 0 {
		if _, err := q.GetUser(ctx, in.ForUserID); errors.Is(err, sql.ErrNoRows) {
			return v, invalid("who", "unknown user")
		} else if err != nil {
			return v, err
		}
		if v.transfer == nil {
			v.forUser = in.ForUserID
		}
	}
	v.category, v.otherCategory, v.otherKeeps = legCategories(a, v.transfer, in.CategoryID)
	// The category lands on the leg in an on-budget account; it must be that budget's.
	switch {
	case v.category != "" && categoryIn != a.BudgetID,
		v.otherCategory != "" && categoryIn != v.transfer.BudgetID:
		return v, invalid("category", "that category is in another budget")
	}
	return v, nil
}

// legCategories applies Actual's rules (transfer.ts): no category on
// off-budget accounts or on transfers between two accounts of the same kind;
// a transfer between on- and off-budget keeps the category on the on-budget leg.
// legCategories says where a transaction's category goes: on its own leg (own), on
// the transfer's other leg (other), or nowhere. Within one budget, and off budget, a
// transfer has none. Between two budgets each leg is money in or out of its own
// budget: the category goes on this leg, and the other leg keeps its own (keepOther).
func legCategories(a Account, transfer *Account, category string) (own, other string, keepOther bool) {
	switch {
	case transfer == nil && a.OnBudget:
		return category, "", false
	case transfer == nil, a.BudgetID == transfer.BudgetID:
		return "", "", false
	case a.OnBudget && transfer.OnBudget:
		return category, "", true
	case a.OnBudget:
		return category, "", false
	}
	return "", category, false
}

func findOrCreatePayee(ctx context.Context, q *gen.Queries, name string) (string, error) {
	p, err := q.GetPayeeByName(ctx, name)
	if err == nil {
		return p.ID, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	id := NewID()
	return id, q.CreatePayee(ctx, gen.CreatePayeeParams{ID: id, Name: name})
}

func updateParams(t gen.Transaction) gen.UpdateTransactionParams {
	return gen.UpdateTransactionParams{
		AccountID: t.AccountID, Date: t.Date, Amount: t.Amount, PayeeID: t.PayeeID,
		CategoryID: t.CategoryID, Notes: t.Notes, Cleared: t.Cleared, TransferID: t.TransferID, CardID: t.CardID, ForUserID: t.ForUserID, ID: t.ID,
	}
}
