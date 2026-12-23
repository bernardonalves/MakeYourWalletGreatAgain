package ledger

import (
	"context"
	"database/sql"
	"slices"
	"strings"
	"time"

	"mwga/internal/db/gen"
)

// ImportRow is one transaction read from a file, such as an Actual CSV export
// (internal/importer/actualcsv).
type ImportRow struct {
	Line                                 int // in the file, for errors
	Date                                 string
	Amount                               int64
	Payee, Notes                         string
	Group, Category                      string
	Cleared, Reconciled, StartingBalance bool
}

type ImportResult struct {
	Imported, Skipped int
	Uncategorized     []string // "Group: Category" with no match in mwga, sorted, each once
}

// ImportTransactions adds rows to an open account in one database transaction, as
// added by userID. A row is skipped when the account already has a transaction with
// the same date and amount that no earlier row of the same import used up.
func (l *Ledger) ImportTransactions(ctx context.Context, accountID string, userID int64, rows []ImportRow) (ImportResult, error) {
	var res ImportResult
	err := l.inTx(ctx, func(q *gen.Queries) error {
		a, err := openAccount(ctx, q, accountID)
		if err != nil {
			return err
		}
		res, err = l.importRows(ctx, q, a, userID, rows)
		return err
	})
	return res, err
}

// ImportAccount creates an account and imports rows into it, in one database
// transaction. The starting balance comes from the rows, not from in; the rows are
// added by in.CreatedBy.
func (l *Ledger) ImportAccount(ctx context.Context, in NewAccount, rows []ImportRow) (string, ImportResult, error) {
	var res ImportResult
	name, err := cleanName("name", in.Name)
	if err != nil {
		return "", res, err
	}
	id := NewID()
	err = l.inTx(ctx, func(q *gen.Queries) error {
		if err := insertAccount(ctx, q, id, name, in.BudgetID); err != nil {
			return err
		}
		res, err = l.importRows(ctx, q, Account{ID: id, Name: name, OnBudget: in.BudgetID != "", BudgetID: in.BudgetID}, in.CreatedBy, rows)
		return err
	})
	if err != nil {
		return "", res, err
	}
	return id, res, nil
}

type dateAmount struct {
	date   string
	amount int64
}

func (l *Ledger) importRows(ctx context.Context, q *gen.Queries, a Account, userID int64, rows []ImportRow) (ImportResult, error) {
	var res ImportResult
	counts, err := q.CountByDateAmount(ctx, a.ID)
	if err != nil {
		return res, err
	}
	existing := map[dateAmount]int64{}
	for _, c := range counts {
		existing[dateAmount{c.Date, c.Amount}] = c.N
	}
	cats, err := q.ListCategories(ctx)
	if err != nil {
		return res, err
	}
	byName := map[string]string{} // the account's budget's categories
	for _, c := range cats {
		if c.BudgetID == a.BudgetID {
			byName[strings.ToLower(c.GroupName)+"\x00"+strings.ToLower(c.Name)] = c.ID
		}
	}
	missing := map[string]bool{}
	rules, err := loadRules(ctx, q)
	if err != nil {
		return res, err
	}

	// Same-day rows keep the file's order: the register sorts by sort_order descending.
	base := l.sortOrder()
	for i, r := range rows {
		if _, err := time.Parse(DateLayout, r.Date); err != nil {
			return res, invalid("file", "line %d: date must look like 2026-12-31, got %q", r.Line, r.Date)
		}
		key := dateAmount{r.Date, r.Amount}
		if existing[key] > 0 {
			existing[key]--
			res.Skipped++
			continue
		}
		category := ""
		if a.OnBudget && r.Category != "" {
			category = byName[strings.ToLower(r.Group)+"\x00"+strings.ToLower(r.Category)]
		}
		payee, card, transfer := r.Payee, "", ""
		if !r.StartingBalance {
			payee, transfer, category, card = applyRules(rules, r.Payee, r.Notes, a, category, "")
		}
		var v validated // a rule's transfer: v.transfer and the categories of both legs
		var link *gen.Transaction
		if transfer != "" {
			var ok bool
			if link, ok, err = transferLeg(ctx, q, transfer, r.Date, r.Amount); err != nil {
				return res, err
			}
			if ok {
				t, err := loadAccount(ctx, q, transfer)
				if err != nil {
					return res, err
				}
				v = validated{account: &a, transfer: &t}
				category, v.otherCategory, _ = legCategories(a, &t, category)
				payee = ""
			}
		}
		if a.OnBudget && r.Category != "" && category == "" && v.transfer == nil {
			if r.Group != "" {
				missing[r.Group+": "+r.Category] = true
			} else {
				missing[r.Category] = true
			}
		}
		payeeID := ""
		if name := strings.TrimSpace(payee); name != "" {
			if payeeID, err = findOrCreatePayee(ctx, q, name); err != nil {
				return res, err
			}
		}
		id, otherID := NewID(), ""
		if v.transfer != nil {
			otherID = NewID()
			if link != nil {
				otherID = link.ID
			}
		}
		err := q.InsertTransaction(ctx, gen.InsertTransactionParams{
			ID: id, AccountID: a.ID, Date: r.Date, Amount: r.Amount,
			PayeeID: nullString(payeeID), CategoryID: nullString(category), CardID: nullString(card), Notes: r.Notes,
			Cleared: boolInt(r.Cleared || r.Reconciled), Reconciled: boolInt(r.Reconciled), TransferID: nullString(otherID),
			IsStartingBalance: boolInt(r.StartingBalance), SortOrder: base - float64(i), CreatedBy: nullUser(userID),
		})
		if err != nil {
			return res, err
		}
		switch {
		case link != nil:
			err = linkLeg(ctx, q, *link, id, v)
		case v.transfer != nil:
			err = l.insertCounterpart(ctx, q, otherID, id, TxInput{Date: r.Date, Amount: r.Amount, Notes: r.Notes, CreatedBy: userID}, v)
		}
		if err != nil {
			return res, err
		}
		if err := moveCard(ctx, q, sql.NullString{}, 0, nullString(card), r.Amount); err != nil {
			return res, err
		}
		res.Imported++
	}
	for name := range missing {
		res.Uncategorized = append(res.Uncategorized, name)
	}
	slices.Sort(res.Uncategorized)
	return res, nil
}
