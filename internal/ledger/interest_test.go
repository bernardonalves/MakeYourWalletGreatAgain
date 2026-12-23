package ledger

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

// clock sets the ledger's time to a day at noon.
func clock(t *testing.T, l *Ledger, day string) {
	t.Helper()
	d, err := time.ParseInLocation(DateLayout, day, time.Local)
	if err != nil {
		t.Fatal(err)
	}
	l.now = func() time.Time { return d.Add(12 * time.Hour) }
}

// earning is an off-budget account with a balance since 2026-12-01, and the clock at
// today, when its interest is turned on.
func earning(t *testing.T, today string, cents int64, in Interest) (*Ledger, string) {
	t.Helper()
	f := setup(t)
	create(t, f.l, TxInput{AccountID: f.inv, Date: "2026-12-01", Amount: cents, PayeeName: "Deposit"})
	clock(t, f.l, today)
	in.Active = true
	if err := f.l.SetInterest(context.Background(), f.inv, in); err != nil {
		t.Fatal(err)
	}
	return f.l, f.inv
}

func pay(t *testing.T, l *Ledger, day string) {
	t.Helper()
	clock(t, l, day)
	if err := l.PayInterest(context.Background()); err != nil {
		t.Fatal(err)
	}
}

// paid lists an account's interest transactions, oldest first, as "2026-12-02 49".
func paid(t *testing.T, l *Ledger, accountID string) string {
	t.Helper()
	rows, _, err := l.Register(context.Background(), accountID, 1)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, r := range rows {
		if strings.HasPrefix(r.Notes, "TANB ") {
			out = append([]string{fmt.Sprintf("%s %d", r.Date, r.Amount)}, out...)
		}
	}
	return strings.Join(out, ", ")
}

func wantPaid(t *testing.T, l *Ledger, accountID, want string) {
	t.Helper()
	if got := paid(t, l, accountID); got != want {
		t.Fatalf("interest = %q, want %q", got, want)
	}
}

func rates(schedule string) Interest {
	return Interest{Schedule: schedule, TANB: 2500, Tax: 28000, YearDays: 365}
}

func TestParsePercent(t *testing.T) {
	for in, want := range map[string]int64{"2.5": 2500, "2,5": 2500, " 2.125 % ": 2125, "28": 28000, "0": 0, "19.6": 19600, ".5": 500, "100": 100000} {
		if got, err := ParsePercent(in); err != nil || got != want {
			t.Errorf("ParsePercent(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, bad := range []string{"", " ", "%", ".", "abc", "-1", "1.2.3", "2.1234", "1000"} {
		if got, err := ParsePercent(bad); err == nil {
			t.Errorf("ParsePercent(%q) = %d, should fail", bad, got)
		}
	}
	for in, want := range map[int64]string{2500: "2.5", 28000: "28", 2125: "2.125", 0: "0", 5: "0.005"} {
		if got := FormatPercent(in); got != want {
			t.Errorf("FormatPercent(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestDailyInterest(t *testing.T) {
	l, a := earning(t, "2026-12-01", 1000000, rates(Daily))
	ctx := context.Background()

	pay(t, l, "2026-12-01")
	wantPaid(t, l, a, "") // the first day isn't over
	pay(t, l, "2026-12-02")
	wantPaid(t, l, a, "2026-12-02 49")
	pay(t, l, "2026-12-02")
	wantPaid(t, l, a, "2026-12-02 49") // twice adds nothing

	// Three days with the server off: one transaction each, fractions carried over
	// (0.4932 a day: 49, 49, 49, 50).
	pay(t, l, "2026-12-05")
	wantPaid(t, l, a, "2026-12-02 49, 2026-12-03 49, 2026-12-04 49, 2026-12-05 50")

	rows, _, _ := l.Register(ctx, a, 1)
	if r := rows[0]; r.Payee != "Interest" || r.Notes != "TANB 2.5%, tax 28%" || r.Cleared || r.ForName != "" {
		t.Fatalf("transaction: %+v", r)
	}
	if tx, _ := l.Transaction(ctx, rows[0].ID); tx.CreatedByName != "" {
		t.Fatalf("added by %q", tx.CreatedByName)
	}

	// Deleted and edited interest stays that way.
	if err := l.DeleteTransaction(ctx, rows[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := l.UpdateTransaction(ctx, rows[1].ID, TxInput{AccountID: a, Date: "2026-12-04", Amount: 60, PayeeName: "Interest", Notes: "TANB corrected"}); err != nil {
		t.Fatal(err)
	}
	pay(t, l, "2026-12-05")
	wantPaid(t, l, a, "2026-12-02 49, 2026-12-03 49, 2026-12-04 60")
}

func TestInterestOver360Days(t *testing.T) {
	in := rates(Daily)
	in.YearDays = 360
	l, a := earning(t, "2026-12-01", 1000000, in)
	pay(t, l, "2026-12-03")
	wantPaid(t, l, a, "2026-12-02 50, 2026-12-03 50") // exactly 0.50 a day
}

func TestInterestWithoutTax(t *testing.T) {
	in := rates(Daily)
	in.Tax = 0
	l, a := earning(t, "2026-12-01", 1000000, in)
	pay(t, l, "2026-12-03")
	wantPaid(t, l, a, "2026-12-02 68, 2026-12-03 68") // 0.6849
}

func TestSmallBalancesEarnInTime(t *testing.T) {
	l, a := earning(t, "2026-12-01", 5000, rates(Daily)) // 0.2466 of a cent a day
	pay(t, l, "2026-12-05")
	wantPaid(t, l, a, "")
	pay(t, l, "2026-12-11")
	wantPaid(t, l, a, "2026-12-06 1, 2026-12-10 1")
}

func TestMonthlyInterest(t *testing.T) {
	// Turned on in the middle of the month, which counts whole.
	l, a := earning(t, "2026-12-10", 1000000, rates(Monthly))
	ctx := context.Background()
	pay(t, l, "2026-12-31")
	wantPaid(t, l, a, "")
	pay(t, l, "2027-01-01")
	wantPaid(t, l, a, "2026-12-31 1528")

	// Two missed months: one transaction each, the second earning on the first.
	pay(t, l, "2027-03-01")
	wantPaid(t, l, a, "2026-12-31 1528, 2027-01-31 1531, 2027-02-28 1385")

	// A deposit earns from its date: 10 of 31 days.
	create(t, l, TxInput{AccountID: a, Date: "2027-03-22", Amount: 1000000, PayeeName: "Deposit"})
	pay(t, l, "2027-04-01")
	wantPaid(t, l, a, "2026-12-31 1528, 2027-01-31 1531, 2027-02-28 1385, 2027-03-31 2029")
	if i, _ := l.Interest(ctx, a); i.Next != "2027-04-30" || i.MissingSince != "" {
		t.Fatalf("next: %+v", i)
	}
}

func TestInterestSkipsDaysWithoutMoney(t *testing.T) {
	l, a := earning(t, "2026-12-01", 1000000, rates(Daily))
	create(t, l, TxInput{AccountID: a, Date: "2026-12-02", Amount: -1500000, PayeeName: "Loan"})
	pay(t, l, "2026-12-04")
	wantPaid(t, l, a, "2026-12-02 49")
}

func TestNewRateSplitsTheMonth(t *testing.T) {
	l, a := earning(t, "2026-12-01", 1000000, rates(Monthly))
	ctx := context.Background()
	set := func(day string, in Interest) {
		t.Helper()
		clock(t, l, day)
		if err := l.SetInterest(ctx, a, in); err != nil {
			t.Fatal(err)
		}
	}
	double := rates(Monthly)
	double.TANB, double.Active = 5000, true
	set("2026-12-17", double) // 16 days at 2.5%, 15 at 5%
	set("2026-12-17", double) // saving again changes nothing
	pay(t, l, "2027-01-01")
	wantPaid(t, l, a, "2026-12-31 2268") // 0.49315 x (16 + 30)

	// Monthly to daily in the middle of a month pays the days so far with the next one.
	daily := rates(Daily)
	daily.Active = true
	set("2027-01-11", daily)
	pay(t, l, "2027-01-13")
	rows := strings.Split(paid(t, l, a), ", ")
	if len(rows) != 3 || rows[1] != "2027-01-12 1038" || rows[2] != "2027-01-13 49" {
		t.Fatalf("after changing to daily: %q", rows)
	}
}

// Turning interest on adds what that morning's run would have added.
func TestTurningOnPaysWhatJustEnded(t *testing.T) {
	ctx := context.Background()
	l, a := earning(t, "2026-12-21", 1000000, rates(Daily))
	wantPaid(t, l, a, "2026-12-21 49")
	if i, _ := l.Interest(ctx, a); i.Next != "2026-12-21" || i.MissingSince != "" {
		t.Fatalf("status: %+v", i)
	}
	on := rates(Daily)
	on.Active = true
	for _, in := range []Interest{on, {}, on} { // saved again, off, and on again
		if err := l.SetInterest(ctx, a, in); err != nil {
			t.Fatal(err)
		}
	}
	wantPaid(t, l, a, "2026-12-21 49")

	l, a = earning(t, "2026-12-21", 1000000, rates(Monthly)) // the month isn't over
	wantPaid(t, l, a, "")
	l, a = earning(t, "2027-01-01", 1000000, rates(Monthly)) // the day December is paid
	wantPaid(t, l, a, "2026-12-31 1528")
	l, a = earning(t, "2027-01-02", 1000000, rates(Monthly)) // December was paid before mwga took over
	wantPaid(t, l, a, "")
}

func TestOffAndOnNeverPaysTwice(t *testing.T) {
	l, a := earning(t, "2026-12-01", 1000000, rates(Daily))
	ctx := context.Background()
	pay(t, l, "2026-12-03")
	const before = "2026-12-02 49, 2026-12-03 49"
	wantPaid(t, l, a, before)

	if err := l.SetInterest(ctx, a, Interest{}); err != nil {
		t.Fatal(err)
	}
	pay(t, l, "2026-12-10")
	wantPaid(t, l, a, before)
	if i, _ := l.Interest(ctx, a); i.Active || i.TANB != 2500 || i.Tax != 28000 || i.Schedule != Daily || i.Next != "" {
		t.Fatalf("off should keep the values: %+v", i)
	}

	// On again as monthly on the same day it was last paid through: December counts
	// from the 3rd, since the 1st and 2nd are paid.
	clock(t, l, "2026-12-10")
	in := rates(Monthly)
	in.Active = true
	if err := l.SetInterest(ctx, a, in); err != nil {
		t.Fatal(err)
	}
	pay(t, l, "2027-01-01")
	wantPaid(t, l, a, before+", 2026-12-31 1430") // 29 days

	// Off for good in an account that never had it: nothing to do.
	f := setup(t)
	if err := f.l.SetInterest(ctx, f.inv, Interest{}); err != nil {
		t.Fatal(err)
	}
	if i, err := f.l.Interest(ctx, f.inv); err != nil || i != (Interest{}) {
		t.Fatalf("never set: %+v %v", i, err)
	}
}

func TestInterestCategoryCardAndRules(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	clock(t, f.l, "2026-12-01")
	card := must(t)(f.l.CreateCard(ctx, f.savings, "Visa"))
	income := must(t)(f.l.CreateCategoryGroup(ctx, DefaultBudget, "Income", true))
	picked := must(t)(f.l.CreateCategory(ctx, income, "Savings interest"))
	byRule := must(t)(f.l.CreateCategory(ctx, income, "Other income"))
	if _, err := f.l.CreateRule(ctx, RuleInput{BudgetID: DefaultBudget, SetCategoryID: byRule, Conditions: []Condition{{Field: "payee", Op: "is", Value: "interest"}}}); err != nil {
		t.Fatal(err)
	}
	create(t, f.l, TxInput{AccountID: f.savings, Date: "2026-12-01", Amount: 1000000, CardID: card})

	in := rates(Daily)
	in.Active, in.CategoryID, in.CardID = true, picked, card
	if err := f.l.SetInterest(ctx, f.savings, in); err != nil {
		t.Fatal(err)
	}
	pay(t, f.l, "2026-12-02")
	in.CategoryID = ""
	if err := f.l.SetInterest(ctx, f.savings, in); err != nil {
		t.Fatal(err)
	}
	pay(t, f.l, "2026-12-03")
	rows, _, _ := f.l.Register(ctx, f.savings, 1)
	if rows[1].Category != "Savings interest" || rows[0].Category != "Other income" || rows[0].CardName != "Visa" {
		t.Fatalf("rows: %+v", rows[:2])
	}
	if c, _ := f.l.Card(ctx, card); c.Balance != balance(t, f.l, f.savings) || c.Balance != 1000098 {
		t.Fatalf("card = %d, account = %d", c.Balance, balance(t, f.l, f.savings))
	}
}

func TestInterestValidation(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	card := must(t)(f.l.CreateCard(ctx, f.checking, "Visa"))
	for _, c := range []struct {
		want   string
		change func(*Interest)
	}{
		{"daily or monthly", func(i *Interest) { i.Schedule = "weekly" }},
		{"TANB must be above 0%", func(i *Interest) { i.TANB = 0 }},
		{"between 0% and 100%", func(i *Interest) { i.Tax = 100001 }},
		{"360 or 365", func(i *Interest) { i.YearDays = 366 }},
		{"category of this account's budget", func(i *Interest) { i.CategoryID = f.groceries }}, // off budget
		{"category of this account's budget", func(i *Interest) { i.CategoryID = "nope" }},
		{"pick a card of this account", func(i *Interest) { i.CardID = card }},
		{"pick a card of this account", func(i *Interest) { i.CardID = "nope" }},
	} {
		in := rates(Daily)
		in.Active = true
		c.change(&in)
		wantError(t, f.l.SetInterest(ctx, f.inv, in), c.want)
	}
	if err := f.l.CloseAccount(ctx, f.inv); err != nil {
		t.Fatal(err)
	}
	in := rates(Daily)
	in.Active = true
	wantError(t, f.l.SetInterest(ctx, f.inv, in), "is closed")
}

func TestClosingTurnsInterestOff(t *testing.T) {
	l, a := earning(t, "2026-12-01", 1000000, rates(Monthly))
	ctx := context.Background()
	create(t, l, TxInput{AccountID: a, Date: "2026-12-10", Amount: -1000000, PayeeName: "Moved"})
	clock(t, l, "2026-12-11")
	if err := l.CloseAccount(ctx, a); err != nil {
		t.Fatal(err)
	}
	pay(t, l, "2027-01-05")
	if err := l.ReopenAccount(ctx, a); err != nil {
		t.Fatal(err)
	}
	pay(t, l, "2027-02-05")
	wantPaid(t, l, a, "")
	if i, _ := l.Interest(ctx, a); i.Active || i.TANB != 2500 {
		t.Fatalf("after closing: %+v", i)
	}
}

func TestMissingInterest(t *testing.T) {
	l, a := earning(t, "2026-12-01", 1000000, rates(Daily))
	ctx := context.Background()
	pay(t, l, "2026-12-02")
	at := func(value string) {
		t.Helper()
		d, err := time.ParseInLocation("2006-01-02 15:04", value, time.Local)
		if err != nil {
			t.Fatal(err)
		}
		l.now = func() time.Time { return d }
	}
	status := func(next, missing string) {
		t.Helper()
		if i, err := l.Interest(ctx, a); err != nil || i.Next != next || i.MissingSince != missing {
			t.Fatalf("status: %+v %v, want next %q missing %q", i, err, next, missing)
		}
	}
	at("2026-12-03 04:59") // the 2nd is over, but its run is still to come
	status("2026-12-02", "")
	at("2026-12-03 05:00")
	status("2026-12-02", "2026-12-02")

	// Another account's interest doesn't get in the way, and the button is safe to repeat.
	for range 2 {
		if err := l.PayAccountInterest(ctx, a); err != nil {
			t.Fatal(err)
		}
	}
	wantPaid(t, l, a, "2026-12-02 49, 2026-12-03 49")
	status("2026-12-03", "")
	if err := l.PayAccountInterest(ctx, "no such account"); err != nil {
		t.Fatalf("an account without interest: %v", err)
	}
}

func TestOneFailingAccountDoesNotStopTheRest(t *testing.T) {
	l, a := earning(t, "2026-12-01", 1000000, rates(Daily))
	ctx := context.Background()
	b := must(t)(l.CreateAccount(ctx, NewAccount{Name: "Second", StartingBalance: 1000000}))
	in := rates(Daily)
	in.Active = true
	if err := l.SetInterest(ctx, b, in); err != nil {
		t.Fatal(err)
	}
	fail := `CREATE TRIGGER broken BEFORE INSERT ON transactions WHEN NEW.account_id = '` + a + `' BEGIN SELECT RAISE(ABORT, 'broken'); END`
	if _, err := l.db.ExecContext(ctx, fail); err != nil {
		t.Fatal(err)
	}
	clock(t, l, "2026-12-03")
	err := l.PayInterest(ctx)
	wantError(t, err, `interest of "Investments"`)
	wantPaid(t, l, a, "")
	wantPaid(t, l, b, "2026-12-02 49, 2026-12-03 49")

	// Once it works again, nothing is lost.
	if _, err := l.db.ExecContext(ctx, `DROP TRIGGER broken`); err != nil {
		t.Fatal(err)
	}
	pay(t, l, "2026-12-03")
	wantPaid(t, l, a, "2026-12-02 49, 2026-12-03 49")
}
