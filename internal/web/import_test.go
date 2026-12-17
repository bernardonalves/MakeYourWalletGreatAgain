package web

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"mwga/internal/importer/actual/actualtest"
	"mwga/internal/ledger"
)

const actualExport = "\ufeffAccount,Date,Payee,Notes,Category_Group,Category,Amount,Split_Amount,Cleared\n" +
	"Checking,2026-12-03,Market,,Food,Groceries,-12.5,0,Cleared\n" +
	"Checking,2026-12-02,Arcade,,Fun,Games,-8,0,Not cleared\n" +
	"Checking,2026-11-01,Starting Balance,,,,100,0,Reconciled\n"

func (ts testServer) postFile(t *testing.T, path string, fields map[string]string, file string, htmx bool) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for k, v := range fields {
		mw.WriteField(k, v)
	}
	if file != "" {
		fw, _ := mw.CreateFormFile("file", "export.csv")
		fw.Write([]byte(file))
	}
	mw.Close()
	req := httptest.NewRequest(http.MethodPost, path, &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if htmx {
		req.Header.Set("HX-Request", "true")
	}
	return ts.do(t, req)
}

func TestImportAccountFromActualCSV(t *testing.T) {
	ts := newTestServer(t)
	ctx := context.Background()
	g, _ := ts.l.CreateCategoryGroup(ctx, ledger.DefaultBudget, "Food", false)
	ts.l.CreateCategory(ctx, g, "Groceries")

	if body := ts.do(t, httptest.NewRequest(http.MethodGet, "/accounts/new", nil)).Body.String(); !strings.Contains(body, `action="/accounts/import" enctype="multipart/form-data"`) {
		t.Fatal("new account page lacks the import form")
	}

	rec := ts.postFile(t, "/accounts/import", map[string]string{"budget": ledger.DefaultBudget}, actualExport, false)
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, "Imported 3 transactions.") || !strings.Contains(body, "Fun: Games") || !strings.Contains(body, "Open Checking") {
		t.Fatalf("import: %d %s", rec.Code, body)
	}
	accounts, _ := ts.l.Accounts(ctx)
	if len(accounts) != 1 || accounts[0].Name != "Checking" || accounts[0].Balance != 7950 || !accounts[0].OnBudget {
		t.Fatalf("accounts: %+v", accounts)
	}
	chk := accounts[0].ID

	// Same file again as a new account: the name is taken.
	rec = ts.postFile(t, "/accounts/import", nil, actualExport, false)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "already exists") {
		t.Fatalf("duplicate name: %d", rec.Code)
	}
	rec = ts.postFile(t, "/accounts/import", map[string]string{"name": "Other"}, "", false)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "choose the CSV file") {
		t.Fatalf("no file: %d", rec.Code)
	}

	// Into the existing account: everything is already there.
	if body := ts.do(t, httptest.NewRequest(http.MethodGet, "/accounts/"+chk, nil)).Body.String(); !strings.Contains(body, `hx-post="/accounts/`+chk+`/import" hx-encoding="multipart/form-data"`) {
		t.Fatal("account settings lack the import form")
	}
	rec = ts.postFile(t, "/accounts/"+chk+"/import", nil, actualExport+"Checking,2026-12-04,Bakery,,,,-2,0,Cleared\n", true)
	body = rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, `<dialog id="account-settings" data-open`) || !strings.Contains(body, "Imported 1 transaction, skipped 3 already in this account.") {
		t.Fatalf("top-up import: %d %s", rec.Code, body)
	}

	rec = ts.postFile(t, "/accounts/"+chk+"/import", nil, "Date,Amount\n2026-12-01,abc\n", true)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "line 2: ") || !strings.Contains(rec.Body.String(), `<dialog id="account-settings" data-open`) {
		t.Fatalf("bad file: %d %s", rec.Code, rec.Body.String())
	}
	if a, _ := ts.l.Account(ctx, chk); a.Balance != 7750 {
		t.Fatalf("balance after imports: %d", a.Balance)
	}
}

func TestImportActualIntoBudget(t *testing.T) {
	ts := newTestServer(t)
	ctx := context.Background()
	if _, err := ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Checking", BudgetID: ledger.DefaultBudget}); err != nil {
		t.Fatal(err)
	}
	trips, err := ts.l.CreateBudget(ctx, "Trips")
	if err != nil {
		t.Fatal(err)
	}
	export, err := os.ReadFile(actualtest.Export(t, `
INSERT INTO accounts VALUES ('vac', 'Vacation', 0, 0, 1, 0);
INSERT INTO category_groups VALUES ('trips', 'Trips', 0, 1, 0, 0);
INSERT INTO categories VALUES ('flights', 'Flights', 0, 'trips', 1, 0, 0);
INSERT INTO category_mapping VALUES ('flights', 'flights');
INSERT INTO transactions (id, acct, category, amount, date, sort_order) VALUES ('t1', 'vac', 'flights', -12000, 20261201, 1);
`))
	if err != nil {
		t.Fatal(err)
	}

	// Only empty open budgets offer the import.
	b := getAs(ts, ts.cookie, "/budgets").Body.String()
	if !strings.Contains(b, `href="/budgets/`+trips+`/import"`) || strings.Contains(b, `href="/budgets/default/import"`) {
		t.Fatalf("budgets page: %s", b)
	}
	if b := getAs(ts, ts.cookie, "/budgets/"+trips+"/import").Body.String(); !strings.Contains(b, `enctype="multipart/form-data"`) || !strings.Contains(b, "into Trips") {
		t.Fatalf("import form: %s", b)
	}

	// Refusals show on the form and change nothing.
	for name, c := range map[string]struct{ path, file, want string }{
		"not empty": {"/budgets/default/import", string(export), "isn&#39;t empty"},
		"not a zip": {"/budgets/" + trips + "/import", "Account,Date\n", "isn&#39;t a zip"},
		"no file":   {"/budgets/" + trips + "/import", "", "choose the .zip"},
	} {
		if rec := ts.postFile(t, c.path, nil, c.file, false); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), c.want) {
			t.Errorf("%s: %d, want %q in %s", name, rec.Code, c.want, rec.Body.String())
		}
	}
	if accounts, _ := ts.l.Accounts(ctx); len(accounts) != 1 {
		t.Fatalf("a refused import added accounts: %d", len(accounts))
	}

	rec := ts.postFile(t, "/budgets/"+trips+"/import", nil, string(export), false)
	b = rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(b, "Imported 1 account, 1 group, 1 category, 0 new payees and 1 transaction. Every balance and every budget month matches Actual.") ||
		!strings.Contains(b, `<button name="budget" value="`+trips+`"`) {
		t.Fatalf("result: %d %s", rec.Code, b)
	}
	if a, err := ts.l.ResolveAccount(ctx, "Vacation"); err != nil || a.BudgetID != trips {
		t.Fatalf("Vacation in %q: %v", a.BudgetID, err)
	}
	if b := getAs(ts, ts.cookie, "/budgets").Body.String(); strings.Contains(b, `/import"`) {
		t.Fatal("Trips isn't empty any more, but still offers the import")
	}

	pw, _ := ts.a.AddUser(ctx, "her")
	if rec := getAs(ts, loginAs(t, ts, "her", pw), "/budgets/"+trips+"/import"); rec.Code != http.StatusForbidden {
		t.Fatalf("not the admin: %d", rec.Code)
	}
}
