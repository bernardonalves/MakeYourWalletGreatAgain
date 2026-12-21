package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"mwga/internal/ledger"
)

func TestInterestSettings(t *testing.T) {
	ts := newTestServer(t)
	ctx := context.Background()
	chk, _ := ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Checking", BudgetID: ledger.DefaultBudget, StartingBalance: 10000})
	inv, _ := ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Broker"})
	card, _ := ts.l.CreateCard(ctx, chk, "Visa")
	g, _ := ts.l.CreateCategoryGroup(ctx, ledger.DefaultBudget, "Income", true)
	cat, _ := ts.l.CreateCategory(ctx, g, "Bank interest")
	get := func(id string) string {
		t.Helper()
		rec := ts.do(t, httptest.NewRequest(http.MethodGet, "/accounts/"+id, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("account page: %d", rec.Code)
		}
		return rec.Body.String()
	}
	has := func(body string, want bool, parts ...string) {
		t.Helper()
		for _, p := range parts {
			if strings.Contains(body, p) != want {
				t.Fatalf("contains %q = %v, want %v:\n%s", p, !want, want, body)
			}
		}
	}

	// Never set: unticked, a 365-day year, and no guess at the tax.
	page := get(chk)
	has(page, true, `name="active" value="1" class`, `name="tax" value=""`, `<option value="365" selected`, `id="interest-category"`, `id="interest-card"`)
	has(page, false, "Earns ", "The interest of ", "Interest is missing", "Saving turns interest off")
	has(get(inv), false, `id="interest-category"`, `id="interest-card"`)

	form := url.Values{"active": {"1"}, "schedule": {"monthly"}, "tanb": {"2,5"}, "tax": {""}, "year_days": {"360"}, "category": {cat}, "card": {card}}
	rec := ts.post(t, "/accounts/"+chk+"/interest", form)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("empty tax: %d", rec.Code)
	}
	has(rec.Body.String(), true, "0 if you&#39;re exempt", "data-open", `name="tanb" value="2,5"`, `value="monthly" selected`, `<option value="360" selected`,
		`value="`+cat+`" selected`, `value="`+card+`" selected`, `name="active" value="1" checked`)
	if i, _ := ts.l.Interest(ctx, chk); i.Active {
		t.Fatal("an empty tax was saved")
	}
	form.Set("tax", "19.6")
	form.Set("tanb", "abc")
	if rec := ts.post(t, "/accounts/"+chk+"/interest", form); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "enter the TANB") {
		t.Fatalf("bad TANB: %d", rec.Code)
	}
	form.Set("tanb", "0")
	if rec := ts.post(t, "/accounts/"+chk+"/interest", form); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "above 0%") {
		t.Fatalf("zero TANB: %d", rec.Code)
	}

	form.Set("tanb", "2,5")
	rec = ts.post(t, "/accounts/"+chk+"/interest", form)
	if rec.Code != http.StatusOK {
		t.Fatalf("save: %d %s", rec.Code, rec.Body.String())
	}
	has(rec.Body.String(), true, "Earns 2.5% TANB, paid monthly", "The interest of ", "is added at 05:00 the day after", "Saving turns interest off", `name="tax" value="19.6"`)
	want := ledger.Interest{Active: true, Schedule: ledger.Monthly, TANB: 2500, Tax: 19600, YearDays: 360, CategoryID: cat, CardID: card}
	i, _ := ts.l.Interest(ctx, chk)
	if i.Next = ""; i != want {
		t.Fatalf("saved %+v, want %+v", i, want)
	}

	// Off: the hidden fields don't matter, and the values stay for next time.
	rec = ts.post(t, "/accounts/"+chk+"/interest", url.Values{"tanb": {"junk"}, "tax": {""}})
	if rec.Code != http.StatusOK {
		t.Fatalf("off: %d", rec.Code)
	}
	has(rec.Body.String(), true, `name="tanb" value="2.5"`)
	has(rec.Body.String(), false, "Earns ", "The interest of ")

	if rec := ts.post(t, "/accounts/nope/interest", form); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown account: %d", rec.Code)
	}
}

func TestAddMissingInterest(t *testing.T) {
	const missing, dot = "Interest is missing since ", `title="Interest is missing"`
	ts := newTestServer(t)
	ctx := context.Background()
	inv, _ := ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Broker"})
	page := "/accounts/" + inv
	day := func(ago int) string { return time.Now().AddDate(0, 0, -ago).Format(ledger.DateLayout) }
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := ts.db.ExecContext(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	count := func() int {
		_, n, _ := ts.l.Register(ctx, inv, 1)
		return n
	}
	if _, _, err := ts.l.CreateTransaction(ctx, ledger.TxInput{AccountID: inv, Date: day(10), Amount: 1000000}); err != nil {
		t.Fatal(err)
	}
	if rec := ts.post(t, page+"/interest", url.Values{"active": {"1"}, "schedule": {"daily"}, "tanb": {"2.5"}, "tax": {"28"}, "year_days": {"365"}}); rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), missing) {
		t.Fatalf("save: %d", rec.Code)
	}

	if rows, _, _ := ts.l.Register(ctx, inv, 1); len(rows) != 2 || rows[0].Date != day(0) || rows[0].Amount != 49 {
		t.Fatalf("turning it on should add yesterday's interest: %+v", rows)
	}

	exec(`DELETE FROM transactions WHERE notes LIKE 'TANB %'`)
	exec(`UPDATE interest SET counted_through = ?`, day(4)) // three runs missed
	body := ts.do(t, httptest.NewRequest(http.MethodGet, page, nil)).Body.String()
	if !strings.Contains(body, missing+day(3)) || !strings.Contains(body, dot) || !strings.Contains(body, "Add missing interest") {
		t.Fatalf("no sign of the missing interest: %s", body)
	}

	exec(`CREATE TRIGGER broken BEFORE INSERT ON transactions BEGIN SELECT RAISE(ABORT, 'broken'); END`)
	rec := ts.post(t, page+"/interest/run", nil)
	if body = rec.Body.String(); rec.Code != http.StatusInternalServerError || !strings.Contains(body, "Adding the interest failed") ||
		!strings.Contains(body, "data-open") || !strings.Contains(body, missing) || strings.Contains(body, "broken") || count() != 1 {
		t.Fatalf("failing run: %d %s", rec.Code, body)
	}
	exec(`DROP TRIGGER broken`)

	for range 2 {
		rec = ts.post(t, page+"/interest/run", nil)
		if body = rec.Body.String(); rec.Code != http.StatusOK || strings.Contains(body, missing) || strings.Contains(body, dot) ||
			!strings.Contains(body, "The interest of ") || !strings.Contains(body, "data-open") || count() != 4 {
			t.Fatalf("run: %d, %d transactions, %s", rec.Code, count(), body)
		}
	}
}
