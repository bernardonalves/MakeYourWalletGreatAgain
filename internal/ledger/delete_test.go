package ledger_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"mwga/internal/budget"
	"mwga/internal/db"
	"mwga/internal/ledger"
)

func TestDeleteAccount(t *testing.T) {
	ctx := context.Background()
	conn := db.OpenTest(t)
	l, b := ledger.New(conn), budget.New(conn)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	id := func(s string, err error) string {
		t.Helper()
		check(err)
		return s
	}
	tx := func(in ledger.TxInput) string {
		t.Helper()
		s, _, err := l.CreateTransaction(ctx, in)
		check(err)
		return s
	}
	// The other side of a transfer, found in its account by amount.
	otherSide := func(accountID string, amount int64) string {
		t.Helper()
		rows, _, err := l.Register(ctx, accountID, 1)
		check(err)
		for _, r := range rows {
			if r.Amount == amount {
				return r.ID
			}
		}
		t.Fatalf("no row of %d", amount)
		return ""
	}

	checking := id(l.CreateAccount(ctx, ledger.NewAccount{Name: "Checking", BudgetID: ledger.DefaultBudget, StartingBalance: 100000}))
	broker := id(l.CreateAccount(ctx, ledger.NewAccount{Name: "Broker"}))
	other := id(l.CreateAccount(ctx, ledger.NewAccount{Name: "Pension"}))
	investing := id(l.CreateCategory(ctx, id(l.CreateCategoryGroup(ctx, ledger.DefaultBudget, "Saving", false)), "Investing"))
	visa := id(l.CreateCard(ctx, checking, "Visa"))
	check(l.SetCardBalances(ctx, checking, map[string]int64{visa: 100000}))
	id(l.CreateCard(ctx, broker, "Broker card"))

	// Into Broker from Checking (categorized, by card, uncleared, with notes), a
	// dividend back to Checking, one inside Broker, and the rest out to Pension.
	in := tx(ledger.TxInput{AccountID: checking, Date: "2026-12-02", Amount: -30000, TransferAccountID: broker,
		CategoryID: investing, CardID: visa, Notes: "monthly", Cleared: false})
	tx(ledger.TxInput{AccountID: broker, Date: "2026-12-05", Amount: -5000, TransferAccountID: checking, Cleared: true})
	tx(ledger.TxInput{AccountID: broker, Date: "2026-12-06", Amount: 1200, PayeeName: "Dividend", Cleared: true})
	tx(ledger.TxInput{AccountID: broker, Date: "2026-12-07", Amount: -26200, TransferAccountID: other, Cleared: true})
	back, out := otherSide(checking, 5000), otherSide(other, 26200)
	plain := tx(ledger.TxInput{AccountID: checking, Date: "2026-12-08", Amount: -999, PayeeName: "Cafe", Cleared: true})

	// Only closed off-budget accounts.
	if _, err := l.AccountDeletion(ctx, broker); err == nil || !strings.Contains(err.Error(), "Broker is open; close it first") {
		t.Fatalf("open account: %v", err)
	}
	old := id(l.CreateAccount(ctx, ledger.NewAccount{Name: "Old savings", BudgetID: ledger.DefaultBudget}))
	check(l.CloseAccount(ctx, old))
	if _, err := l.DeleteAccount(ctx, old); err == nil || !strings.Contains(err.Error(), "Old savings is on budget") {
		t.Fatalf("on-budget account: %v", err)
	}
	if _, err := l.AccountDeletion(ctx, "nope"); !errors.Is(err, ledger.ErrNotFound) {
		t.Fatalf("unknown account: %v", err)
	}
	check(l.CloseAccount(ctx, broker))

	want := ledger.Deletion{Cards: 1, Transactions: 4, Transfers: 3}
	d, err := l.AccountDeletion(ctx, broker)
	check(err)
	if d.Account.Name != "Broker" || d.Cards != want.Cards || d.Transactions != want.Transactions || d.Transfers != want.Transfers {
		t.Fatalf("summary: %+v", d)
	}

	type snapshot struct {
		balances        [2]int64
		visa            int64
		month           budget.MonthView
		in, back, out   ledger.Transaction
		plain           ledger.Transaction
		otherAccountTxs int
	}
	snap := func() snapshot {
		t.Helper()
		var s snapshot
		for i, a := range []string{checking, other} {
			acct, err := l.Account(ctx, a)
			check(err)
			s.balances[i] = acct.Balance
		}
		cards, err := l.Cards(ctx, checking)
		check(err)
		s.visa = cards[0].Balance
		s.month, err = b.Month(ctx, ledger.DefaultBudget, "2026-12")
		check(err)
		for _, p := range []struct {
			to *ledger.Transaction
			id string
		}{{&s.in, in}, {&s.back, back}, {&s.out, out}, {&s.plain, plain}} {
			*p.to, err = l.Transaction(ctx, p.id)
			check(err)
		}
		for _, a := range []string{checking, other} {
			rows, _, err := l.Register(ctx, a, 1)
			check(err)
			s.otherAccountTxs += len(rows)
		}
		return s
	}
	before := snap()

	d, err = l.DeleteAccount(ctx, broker)
	check(err)
	if d.Cards != want.Cards || d.Transactions != want.Transactions || d.Transfers != want.Transfers {
		t.Fatalf("deleted: %+v", d)
	}
	if _, err := l.Account(ctx, broker); !errors.Is(err, ledger.ErrNotFound) {
		t.Fatalf("Broker still there: %v", err)
	}
	if cards, _ := l.Cards(ctx, broker); len(cards) != 0 {
		t.Fatalf("Broker's cards still there: %+v", cards)
	}

	after := snap()
	if before.balances != after.balances || before.visa != after.visa || before.otherAccountTxs != after.otherAccountTxs {
		t.Fatalf("other accounts changed: before %+v, after %+v", before, after)
	}
	if !reflect.DeepEqual(before.month, after.month) {
		t.Fatalf("budget changed:\n%+v\n%+v", before.month, after.month)
	}
	if before.plain != after.plain {
		t.Fatalf("an unrelated transaction changed: %+v", after.plain)
	}
	// Each other side is now a plain transaction paid to "Broker", otherwise unchanged.
	for name, p := range map[string][2]ledger.Transaction{"in": {before.in, after.in}, "back": {before.back, after.back}, "out": {before.out, after.out}} {
		was, now := p[0], p[1]
		if now.TransferAccountID != "" || now.PayeeName != "Broker" {
			t.Errorf("%s: still a transfer, or payee %q", name, now.PayeeName)
		}
		was.TransferAccountID, was.PayeeName = "", "Broker"
		if was != now {
			t.Errorf("%s changed beyond the transfer:\nwas %+v\nnow %+v", name, was, now)
		}
	}
	if after.in.CategoryID != investing || after.in.CardID != visa || after.in.Notes != "monthly" || after.in.Cleared {
		t.Fatalf("the categorized side lost something: %+v", after.in)
	}
}
