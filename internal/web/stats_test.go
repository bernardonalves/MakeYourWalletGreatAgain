package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"mwga/internal/ledger"
)

func TestStatisticsPage(t *testing.T) {
	ts := newTestServer(t)
	ctx := context.Background()
	ts.a.AddUser(ctx, "her")
	me, _ := ts.a.UserByName(ctx, "me")
	her, _ := ts.a.UserByName(ctx, "her")
	chk, _ := ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Checking", BudgetID: ledger.DefaultBudget})
	food, _ := ts.l.CreateCategoryGroup(ctx, ledger.DefaultBudget, "Food", false)
	groceries, _ := ts.l.CreateCategory(ctx, food, "Groceries")
	home, _ := ts.l.CreateCategoryGroup(ctx, ledger.DefaultBudget, "Home", false)
	rent, _ := ts.l.CreateCategory(ctx, home, "Rent")
	inc, _ := ts.l.CreateCategoryGroup(ctx, ledger.DefaultBudget, "Income", true)
	salary, _ := ts.l.CreateCategory(ctx, inc, "Salary")
	for _, tx := range []ledger.TxInput{
		{AccountID: chk, Date: "2026-12-01", Amount: 300000, CategoryID: salary, ForUserID: me.ID},
		{AccountID: chk, Date: "2026-12-02", Amount: -4550, CategoryID: groceries, ForUserID: her.ID},
		{AccountID: chk, Date: "2026-12-03", Amount: -90000, CategoryID: rent},
	} {
		if _, _, err := ts.l.CreateTransaction(ctx, tx); err != nil {
			t.Fatal(err)
		}
	}
	get := func(path string) (int, string) {
		rec := ts.do(t, httptest.NewRequest(http.MethodGet, path, nil))
		return rec.Code, rec.Body.String()
	}

	if rec := ts.do(t, httptest.NewRequest(http.MethodGet, "/stats?who=shared", nil)); rec.Code != http.StatusSeeOther || !strings.HasPrefix(rec.Header().Get("Location"), "/stats/") || !strings.HasSuffix(rec.Header().Get("Location"), "?who=shared") {
		t.Fatalf("/stats: %d %s", rec.Code, rec.Header().Get("Location"))
	}
	code, body := get("/stats/2026-12")
	for _, want := range []string{"<svg", ">Income<", ">Food<", ">Home<", ">Saved<", "Groceries", `aria-current="page" class="rounded-full bg-navy-900`, ">Everyone<", ">Shared<", ">her<", "2,054.50", "45.50", "5%", "95%"} {
		if !strings.Contains(body, want) {
			t.Errorf("everyone view lacks %s", want)
		}
	}
	if code != http.StatusOK || !strings.Contains(body, `href="/stats" aria-current="page"`) {
		t.Fatalf("stats page, with its phone tab lit: %d", code)
	}

	_, body = get("/stats/2026-12?who=" + strconv.FormatInt(her.ID, 10))
	if !strings.Contains(body, ">Groceries<") || strings.Contains(body, ">Rent<") || !strings.Contains(body, ">From earlier months<") {
		t.Fatalf("her view: only her groceries, paid from savings")
	}
	if !strings.Contains(body, `href="/stats/2026-11?who=`+strconv.FormatInt(her.ID, 10)+`"`) {
		t.Fatal("month arrows drop the who")
	}
	_, body = get("/stats/2026-12?who=shared")
	if !strings.Contains(body, ">Rent<") || strings.Contains(body, ">Groceries<") {
		t.Fatal("shared view: only the rent")
	}
	if _, body = get("/stats/2026-10"); !strings.Contains(body, "No income or spending this month.") || strings.Contains(body, `aria-label="Where this month`) {
		t.Fatal("empty month")
	}
	if code, _ = get("/stats/2026-13"); code != http.StatusNotFound {
		t.Fatalf("bad month: %d", code)
	}
	// A savings category leaves the spending table for the Saved one.
	goals, _ := ts.l.CreateCategoryGroup(ctx, ledger.DefaultBudget, "Goals", false)
	vacation, _ := ts.l.CreateCategory(ctx, goals, "Vacation")
	if err := ts.l.UpdateCategory(ctx, vacation, "Vacation", goals, false, true); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ts.l.CreateTransaction(ctx, ledger.TxInput{AccountID: chk, Date: "2026-12-04", Amount: -60000, CategoryID: vacation}); err != nil {
		t.Fatal(err)
	}
	_, body = get("/stats/2026-12")
	diagram, tables, _ := strings.Cut(body, ">Category</th>")
	spending, saved, ok := strings.Cut(tables, "Of income")
	if !ok || strings.Contains(spending, "Vacation</td>") || strings.Contains(spending, "Goals</td>") || !strings.Contains(saved, "Vacation</td>") || !strings.Contains(saved, "Left over</td>") {
		t.Fatal("Vacation should be in the Saved table only")
	}
	for _, want := range []string{"600.00", "20%", "1,454.50", "48%", "2,054.50", "68%"} {
		if !strings.Contains(saved, want) {
			t.Errorf("Saved table lacks %s", want)
		}
	}
	if !strings.Contains(diagram, ">Vacation<") || !strings.Contains(diagram, ">Left over<") {
		t.Error("Vacation and Left over not drawn under Saved")
	}
	if _, body = get("/budget/2026-12"); !strings.Contains(body, `href="/stats/2026-12"`) || !strings.Contains(body, `<a href="/stats" class=`) {
		t.Fatal("no Statistics links on the budget page or in the sidebar")
	}
}
