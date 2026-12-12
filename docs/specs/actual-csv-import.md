# Import an account from an Actual CSV

Goal: bring one account over from Actual Budget using the CSV that Actual's account screen exports (the account's menu, **Export**). It works at any time, as a new account or into an existing one. That is the difference from `mwga import-actual`, which needs an empty database.

Out of scope: budgets, rules, other CSV layouts, linking transfers, creating categories. The two last are the owner's choices; see Decisions.

## Done when

1. On the New account page, choosing an Actual CSV creates the account with the file's name and every transaction in it. The account balance equals the sum of the file's amounts.
2. In an account's Settings, importing the same file again adds nothing ("0 imported, N skipped"). Importing a later export adds only the new transactions.
3. A file with a bad row imports nothing and names the row's line number.
4. Categories that exist in mwga (same group and name, any case) are kept. The others come in uncategorized, and the summary lists them.
5. `mise run lint`, `mise run check-generated` and `mise run coverage` pass.

## The file

Actual writes it with `exportQueryToCSV` (`packages/loot-core/src/server/transactions/export/export-to-csv.ts` at commit `fe34284`, called from `desktop-client/src/components/accounts/Account.tsx`).

| Column | Actual writes | mwga uses it as |
|---|---|---|
| `Account` | the account's name | The new account's name, unless one is typed. A file naming more than one account is refused: export one account at a time. Ignored when importing into an existing account. |
| `Date` | `YYYY-MM-DD` | the date |
| `Payee` | the payee's name. For a transfer, the other account's name | The payee, found or created by name (case-insensitive), as typed payees are. `Starting Balance` (Actual's and mwga's name for it) also marks the row as the starting balance. |
| `Notes` | notes, with `(SPLIT INTO n) ` on a split's parent and `(SPLIT i OF n) ` on its parts | the notes, without that prefix |
| `Category_Group`, `Category` | the category's group and name | an existing mwga category with that group and name, ignoring case; none means uncategorized |
| `Amount` | decimal with a `.`, negative for money out; `0` on a split's parent | the amount, parsed with `ledger.ParseAmount` |
| `Split_Amount` | the total on a split's parent, `0` elsewhere | a row with a non-zero `Split_Amount` is the parent and is skipped; its parts are imported |
| `Cleared` | `Cleared`, `Not cleared` or `Reconciled` | cleared; `Reconciled` sets both cleared and reconciled |

Quirks the parser handles:
- **Byte order mark:** the file starts with a UTF-8 BOM, which is dropped.
- **Formula guard:** text starting with `=`, `+`, `-`, `@`, a tab or a carriage return is written with a `'` in front, so spreadsheets don't run it. That `'` is removed.
- **Columns by name:** the header row is required, and columns may come in any order. `Date` and `Amount` are required; the rest are optional.

## Decisions

| Topic | Decision | Why |
|---|---|---|
| Where | The **New account** page can create an account from a file, and **Account Settings** can import a file into that account | The owner asked for both |
| Transfers | Plain transactions, with the other account's name as the payee | The owner's choice; the CSV doesn't mark transfers |
| Categories | Only existing ones, matched by group and name. The rest are uncategorized and listed in the summary | The owner's choice |
| Splits | Each part becomes its own transaction, with the parent's date and payee; the parent row is skipped | mwga has no splits. The parts keep their categories, and the balance stays right |
| Already imported | A row is skipped when the account already has a transaction with the same date and amount that no earlier row of this file has used up. Counted per date and amount | Catches earlier CSV imports, the zip import and hand-entered transactions whatever the payee is called, while two identical coffees on one day still both come in |
| All or nothing | One database transaction. A bad row stops the import, and the error names its line | No half-imported accounts |
| Order | Rows on the same day keep the file's order in the register | |
| Off-budget accounts | Categories are dropped, as everywhere | Off-budget transactions never have categories |
| Size | Uploads over 10 MB are refused | A decade of transactions is well under 1 MB |

## Parser (`internal/importer/actualcsv`)

```go
type File struct {
	Account string             // from the Account column, "" if absent
	Rows    []ledger.ImportRow // in file order, split parents left out
}

func Parse(r io.Reader) (File, error)
```

Errors are `ledger.ValidationError`s, so the pages show them: `line 14: date must look like 2026-12-31`, `line 9: amount ...`, `the file has no Amount column`, `the file has transactions from 2 accounts (Checking, Savings); export one account at a time`.

## Ledger (`internal/ledger/import.go`)

```go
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

func (l *Ledger) ImportTransactions(ctx context.Context, accountID string, rows []ImportRow) (ImportResult, error)
func (l *Ledger) ImportAccount(ctx context.Context, in NewAccount, rows []ImportRow) (string, ImportResult, error)
```

- **`ImportAccount`:** creates the account (its starting balance comes from the file, not from `NewAccount`) and imports the rows, in one transaction.
- **Account:** must be open.
- **Rows:** each is inserted with its cleared, reconciled and starting-balance flags and a new `NewID`. Imported rows have no card, so no card balance moves.
- **Skipping:** a new query `CountByDateAmount(account_id)` returns how many transactions the account has per (date, amount). Each matching row uses one up and is skipped.
- **Categories:** matched through `ListCategories`, keyed on the lowercased group and category names.

## Pages

New account page (`views.NewAccount`): below the current form, a second card **Import from Actual**:
- **Fields:** a file input (`accept=".csv,text/csv"`), an optional name (placeholder "From the file") and **On budget**.
- **Form:** a plain `<form method="post" action="/accounts/import" enctype="multipart/form-data">`.
- **Result:** success renders a summary page (`views.ImportDone`) with "Imported N transactions into <account>", the uncategorized list, and a link to the account. A bad file re-renders the New account page with the error (422).

Account Settings modal (`accountSettings`), for open accounts only:
- **Section:** **Import from Actual**, with a file input and an **Import** button.
- **Form:** `hx-post="/accounts/{id}/import"` with `hx-encoding="multipart/form-data"`.
- **Result:** `#register` comes back with the modal open and a green summary: "Imported N, skipped M already in this account", plus the uncategorized list (the first 10, then "and X more"). Errors use the existing `AccountError`.

| Route | Does |
|---|---|
| `POST /accounts/import` | Parse, `ImportAccount`, summary page |
| `POST /accounts/{id}/import` | Parse, `ImportTransactions`, re-render `#register` |

## Tests

- **`actualcsv`:**
  - a real-shaped export with a BOM, a formula-guarded payee, a split (parent skipped, parts kept, prefixes stripped), the three cleared values and a starting balance;
  - columns in another order;
  - the missing-column, bad-date, bad-amount and two-accounts errors, with line numbers.
- **`ledger`:**
  - `ImportAccount` creates the account with the right balance and flags;
  - importing twice skips everything;
  - two identical rows on one day against one existing transaction import one;
  - categories match ignoring case, and unknown ones are uncategorized and listed once;
  - off-budget drops categories;
  - a closed account is refused;
  - a bad row leaves nothing behind.
- **`web`:**
  - both routes with a small file;
  - the 422 page with the line number;
  - the modal coming back open with the summary.

## Implementation order

1. `CountByDateAmount` query and `ledger` import, with tests.
2. `internal/importer/actualcsv` parser, with tests.
3. Web: the two forms, the routes, the summary page and the modal notice, with tests and a browser check.
4. Docs:
   - `architecture.md`: the importer section;
   - `decisions.md`: entry 20 (CSV import: plain transfers, existing categories only, skipping by date and amount);
   - `README.md`: a feature line.
