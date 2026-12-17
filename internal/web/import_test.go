package web

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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
