package ledger

import (
	"context"
	"strings"
	"testing"
)

// cards returns the account's card balances by name.
func cards(t *testing.T, l *Ledger, accountID string) map[string]int64 {
	t.Helper()
	cs, err := l.Cards(context.Background(), accountID)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]int64{}
	for _, c := range cs {
		out[c.Name] = c.Balance
	}
	return out
}

func wantCards(t *testing.T, l *Ledger, accountID string, want map[string]int64) {
	t.Helper()
	got := cards(t, l, accountID)
	for name, b := range want {
		if got[name] != b {
			t.Fatalf("cards = %v, want %v", got, want)
		}
	}
}

func wantError(t *testing.T, err error, contains string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), contains) {
		t.Fatalf("error = %v, want %q", err, contains)
	}
}

func TestCardBalancesMoveWithTransactions(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	a := must(t)(f.l.CreateCard(ctx, f.checking, "Visa"))
	b := must(t)(f.l.CreateCard(ctx, f.checking, "Meal"))
	if err := f.l.SetCardBalances(ctx, f.checking, map[string]int64{a: 60000, b: 40000}); err != nil {
		t.Fatal(err)
	}

	in := TxInput{AccountID: f.checking, Date: "2026-12-01", Amount: -500, PayeeName: "Cafe", CardID: a}
	id, _, err := f.l.CreateTransaction(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	wantCards(t, f.l, f.checking, map[string]int64{"Visa": 59500, "Meal": 40000})

	steps := []struct {
		amount int64
		card   string
		want   map[string]int64
	}{
		{-700, a, map[string]int64{"Visa": 59300, "Meal": 40000}},
		{-700, b, map[string]int64{"Visa": 60000, "Meal": 39300}},
		{-700, "", map[string]int64{"Visa": 60000, "Meal": 40000}},
		{-200, a, map[string]int64{"Visa": 59800, "Meal": 40000}},
	}
	for _, s := range steps {
		in.Amount, in.CardID = s.amount, s.card
		if err := f.l.UpdateTransaction(ctx, id, in); err != nil {
			t.Fatal(err)
		}
		wantCards(t, f.l, f.checking, s.want)
	}

	if err := f.l.DeleteTransaction(ctx, id); err != nil {
		t.Fatal(err)
	}
	wantCards(t, f.l, f.checking, map[string]int64{"Visa": 60000, "Meal": 40000})
}

func TestCardBalanceStartsFromTheTypedBalance(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	a := must(t)(f.l.CreateCard(ctx, f.checking, "Visa"))
	b := must(t)(f.l.CreateCard(ctx, f.checking, "Meal"))
	in := TxInput{AccountID: f.checking, Date: "2026-12-01", Amount: -1000, PayeeName: "Cafe", CardID: a}
	id, _, err := f.l.CreateTransaction(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	wantCards(t, f.l, f.checking, map[string]int64{"Visa": -1000})

	// The typed balances replace whatever the card's transactions added up to.
	if err := f.l.SetCardBalances(ctx, f.checking, map[string]int64{a: 9000, b: 90000}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.l.CreateTransaction(ctx, TxInput{AccountID: f.checking, Date: "2026-12-02", Amount: -500, CardID: a}); err != nil {
		t.Fatal(err)
	}
	wantCards(t, f.l, f.checking, map[string]int64{"Visa": 8500})

	// Editing the older transaction moves the card by the difference only.
	in.Amount = -1200
	if err := f.l.UpdateTransaction(ctx, id, in); err != nil {
		t.Fatal(err)
	}
	wantCards(t, f.l, f.checking, map[string]int64{"Visa": 8300, "Meal": 90000})
}

func TestCardComesBackWhenTransactionMovesAccount(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	a := must(t)(f.l.CreateCard(ctx, f.checking, "Visa"))
	in := TxInput{AccountID: f.checking, Date: "2026-12-01", Amount: -500, CardID: a}
	id, _, err := f.l.CreateTransaction(ctx, in)
	if err != nil {
		t.Fatal(err)
	}

	in.AccountID = f.savings
	wantError(t, f.l.UpdateTransaction(ctx, id, in), "pick a card of this account")
	in.CardID = ""
	if err := f.l.UpdateTransaction(ctx, id, in); err != nil {
		t.Fatal(err)
	}
	wantCards(t, f.l, f.checking, map[string]int64{"Visa": 0})
}

func TestTransferLegsMoveTheirOwnCards(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	visa := must(t)(f.l.CreateCard(ctx, f.checking, "Visa"))
	piggy := must(t)(f.l.CreateCard(ctx, f.savings, "Piggy"))

	out := TxInput{AccountID: f.checking, Date: "2026-12-01", Amount: -1000, TransferAccountID: f.savings, CardID: visa}
	id, _, err := f.l.CreateTransaction(ctx, out)
	if err != nil {
		t.Fatal(err)
	}
	wantCards(t, f.l, f.checking, map[string]int64{"Visa": -1000})
	wantCards(t, f.l, f.savings, map[string]int64{"Piggy": 0})

	rows, _, _ := f.l.Register(ctx, f.savings, 1)
	other := rows[0].ID
	in := TxInput{AccountID: f.savings, Date: "2026-12-01", Amount: 1000, TransferAccountID: f.checking, CardID: piggy}
	if err := f.l.UpdateTransaction(ctx, other, in); err != nil {
		t.Fatal(err)
	}
	wantCards(t, f.l, f.checking, map[string]int64{"Visa": -1000})
	wantCards(t, f.l, f.savings, map[string]int64{"Piggy": 1000})

	// Changing the amount on one leg moves the other leg's card too, and keeps it.
	out.Amount = -1500
	if err := f.l.UpdateTransaction(ctx, id, out); err != nil {
		t.Fatal(err)
	}
	wantCards(t, f.l, f.checking, map[string]int64{"Visa": -1500})
	wantCards(t, f.l, f.savings, map[string]int64{"Piggy": 1500})

	if err := f.l.DeleteTransaction(ctx, id); err != nil {
		t.Fatal(err)
	}
	wantCards(t, f.l, f.checking, map[string]int64{"Visa": 0})
	wantCards(t, f.l, f.savings, map[string]int64{"Piggy": 0})
}

func TestTurningATransferIntoAPaymentGivesTheOtherCardBack(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	piggy := must(t)(f.l.CreateCard(ctx, f.savings, "Piggy"))
	id, _, err := f.l.CreateTransaction(ctx, TxInput{AccountID: f.checking, Date: "2026-12-01", Amount: -1000, TransferAccountID: f.savings})
	if err != nil {
		t.Fatal(err)
	}
	rows, _, _ := f.l.Register(ctx, f.savings, 1)
	if err := f.l.UpdateTransaction(ctx, rows[0].ID, TxInput{AccountID: f.savings, Date: "2026-12-01", Amount: 1000, TransferAccountID: f.checking, CardID: piggy}); err != nil {
		t.Fatal(err)
	}
	if err := f.l.UpdateTransaction(ctx, id, TxInput{AccountID: f.checking, Date: "2026-12-01", Amount: -1000, PayeeName: "Shop"}); err != nil {
		t.Fatal(err)
	}
	wantCards(t, f.l, f.savings, map[string]int64{"Piggy": 0})
}

func TestSetCardBalancesSavesWhatTheUserSees(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	a := must(t)(f.l.CreateCard(ctx, f.checking, "Visa"))
	b := must(t)(f.l.CreateCard(ctx, f.checking, "Meal"))

	wantError(t, f.l.SetCardBalances(ctx, f.checking, map[string]int64{a: 100000}), "every card")
	wantError(t, f.l.SetCardBalances(ctx, f.checking, map[string]int64{a: 50000, "other": 50000}), "every card")
	wantCards(t, f.l, f.checking, map[string]int64{"Visa": 0, "Meal": 0})

	// 900.00 on cards against a 1,000.00 account balance is saved as typed.
	if err := f.l.SetCardBalances(ctx, f.checking, map[string]int64{a: 60000, b: 30000}); err != nil {
		t.Fatal(err)
	}
	wantCards(t, f.l, f.checking, map[string]int64{"Visa": 60000, "Meal": 30000})
}

func TestMoveBetweenCards(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	visa := must(t)(f.l.CreateCard(ctx, f.checking, "Visa"))
	meal := must(t)(f.l.CreateCard(ctx, f.checking, "Meal"))
	piggy := must(t)(f.l.CreateCard(ctx, f.savings, "Piggy"))
	if err := f.l.SetCardBalances(ctx, f.checking, map[string]int64{visa: 60000, meal: 40000}); err != nil {
		t.Fatal(err)
	}

	wantError(t, f.l.MoveBetweenCards(ctx, f.checking, visa, visa, 100), "two different cards")
	wantError(t, f.l.MoveBetweenCards(ctx, f.checking, visa, piggy, 100), "cards of this account")
	wantError(t, f.l.MoveBetweenCards(ctx, f.checking, "", meal, 100), "cards of this account")
	wantError(t, f.l.MoveBetweenCards(ctx, f.checking, visa, meal, 0), "above zero")
	wantError(t, f.l.MoveBetweenCards(ctx, f.checking, visa, meal, -100), "above zero")
	wantCards(t, f.l, f.checking, map[string]int64{"Visa": 60000, "Meal": 40000})

	if err := f.l.MoveBetweenCards(ctx, f.checking, visa, meal, 2550); err != nil {
		t.Fatal(err)
	}
	wantCards(t, f.l, f.checking, map[string]int64{"Visa": 57450, "Meal": 42550})
	// Below zero is allowed, like a payment that takes a card there.
	if err := f.l.MoveBetweenCards(ctx, f.checking, meal, visa, 50000); err != nil {
		t.Fatal(err)
	}
	wantCards(t, f.l, f.checking, map[string]int64{"Visa": 107450, "Meal": -7450})
	if b := balance(t, f.l, f.checking); b != 100000 {
		t.Fatalf("the account balance changed: %d", b)
	}
	if _, n, err := f.l.Register(ctx, f.checking, 1); err != nil || n != 1 {
		t.Fatalf("moving money added a transaction: %d %v", n, err)
	}

	if err := f.l.CloseAccount(ctx, f.savings); err != nil {
		t.Fatal(err)
	}
	wantError(t, f.l.MoveBetweenCards(ctx, f.savings, piggy, piggy, 1), "is closed")
}

func TestCardRules(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	visa := must(t)(f.l.CreateCard(ctx, f.checking, "Visa"))

	_, err := f.l.CreateCard(ctx, f.checking, "VISA")
	wantError(t, err, `a card named "VISA" already exists`)
	if _, err := f.l.CreateCard(ctx, f.savings, "Visa"); err != nil {
		t.Fatalf("same name in another account: %v", err)
	}
	_, err = f.l.CreateCard(ctx, f.checking, "  ")
	wantError(t, err, "required")
	meal := must(t)(f.l.CreateCard(ctx, f.checking, "Meal"))
	wantError(t, f.l.RenameCard(ctx, meal, "visa"), "already exists")
	if err := f.l.RenameCard(ctx, meal, "Lunch"); err != nil {
		t.Fatal(err)
	}

	_, _, err = f.l.CreateTransaction(ctx, TxInput{AccountID: f.savings, Date: "2026-12-01", Amount: -1, CardID: visa})
	wantError(t, err, "pick a card of this account")

	id, _, err := f.l.CreateTransaction(ctx, TxInput{AccountID: f.checking, Date: "2026-12-01", Amount: -500, CardID: visa})
	if err != nil {
		t.Fatal(err)
	}
	wantError(t, f.l.DeleteCard(ctx, visa), "move the remaining -5.00 to another card first")
	if err := f.l.SetCardBalances(ctx, f.checking, map[string]int64{visa: 0, meal: 99500}); err != nil {
		t.Fatal(err)
	}
	if err := f.l.DeleteCard(ctx, visa); err != nil {
		t.Fatal(err)
	}
	tx, err := f.l.Transaction(ctx, id)
	if err != nil || tx.CardID != "" {
		t.Fatalf("transaction after card delete: %+v %v", tx, err)
	}

	if err := f.l.CloseAccount(ctx, f.inv); err != nil {
		t.Fatal(err)
	}
	_, err = f.l.CreateCard(ctx, f.inv, "Old")
	wantError(t, err, "is closed")
}
