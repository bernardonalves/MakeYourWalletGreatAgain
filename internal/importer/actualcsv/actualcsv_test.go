package actualcsv

import (
	"strings"
	"testing"

	"mwga/internal/ledger"
)

// export is shaped like Actual's: BOM, formula-guarded text, a split, quoted notes.
const export = "\ufeffAccount,Date,Payee,Notes,Category_Group,Category,Amount,Split_Amount,Cleared\n" +
	"Checking,2026-12-03,Market,,Food,Groceries,-12.5,0,Cleared\n" +
	"Checking,2026-12-02,'=Weird Payee,'-minus note,,,-3,0,Not cleared\n" +
	"Checking,2026-12-02,Costco,(SPLIT INTO 2) big shop,,,0,-100,Cleared\n" +
	"Checking,2026-12-02,Costco,(SPLIT 1 OF 2) food,Food,Groceries,-60,0,Cleared\n" +
	"Checking,2026-12-02,Costco,(SPLIT 2 OF 2) ,Home,Supplies,-40,0,Cleared\n" +
	"Checking,2026-11-30,Savings,\"transfer, monthly\",,,-500,0,Reconciled\n" +
	"Checking,2026-11-01,Starting Balance,,Income,Starting Balances,2000,0,Reconciled\n"

func TestParseActualExport(t *testing.T) {
	f, err := Parse(strings.NewReader(export))
	if err != nil {
		t.Fatal(err)
	}
	want := []ledger.ImportRow{
		{Line: 2, Date: "2026-12-03", Amount: -1250, Payee: "Market", Group: "Food", Category: "Groceries", Cleared: true},
		{Line: 3, Date: "2026-12-02", Amount: -300, Payee: "=Weird Payee", Notes: "-minus note"},
		{Line: 5, Date: "2026-12-02", Amount: -6000, Payee: "Costco", Notes: "food", Group: "Food", Category: "Groceries", Cleared: true},
		{Line: 6, Date: "2026-12-02", Amount: -4000, Payee: "Costco", Group: "Home", Category: "Supplies", Cleared: true},
		{Line: 7, Date: "2026-11-30", Amount: -50000, Payee: "Savings", Notes: "transfer, monthly", Cleared: true, Reconciled: true},
		{Line: 8, Date: "2026-11-01", Amount: 200000, Payee: "Starting Balance", Group: "Income", Category: "Starting Balances", Cleared: true, Reconciled: true, StartingBalance: true},
	}
	if f.Account != "Checking" || len(f.Rows) != len(want) {
		t.Fatalf("account %q, %d rows: %+v", f.Account, len(f.Rows), f.Rows)
	}
	for i := range want {
		if f.Rows[i] != want[i] {
			t.Errorf("row %d:\n got %+v\nwant %+v", i, f.Rows[i], want[i])
		}
	}
}

func TestParseOnlyDateAndAmount(t *testing.T) {
	f, err := Parse(strings.NewReader("Amount,Date\n4.20,2026-12-01\n"))
	if err != nil || f.Account != "" || len(f.Rows) != 1 || f.Rows[0].Amount != 420 || f.Rows[0].Date != "2026-12-01" {
		t.Fatalf("%+v %v", f, err)
	}
}

func TestParseErrors(t *testing.T) {
	for name, c := range map[string]struct{ file, want string }{
		"empty":        {"", "the file is empty"},
		"no amount":    {"Date,Payee\n2026-12-01,Shop\n", "no Amount column"},
		"bad amount":   {"Date,Amount\n2026-12-01,1\n2026-12-02,lots\n", "line 3: "},
		"bad cleared":  {"Date,Amount,Cleared\n2026-12-01,1,maybe\n", `line 2: Cleared must be`},
		"two accounts": {"Account,Date,Amount\nChecking,2026-12-01,1\nSavings,2026-12-01,1\n", "2 accounts (Checking, Savings)"},
		"ragged":       {"Date,Amount\n2026-12-01,1,extra\n", "wrong number of fields"},
	} {
		_, err := Parse(strings.NewReader(c.file))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %q", name, err, c.want)
		}
	}
}
