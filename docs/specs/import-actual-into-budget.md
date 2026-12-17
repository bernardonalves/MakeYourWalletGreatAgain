# Import an Actual budget into one of mwga's budgets

Goal: import an Actual Budget export (the `.zip` from Actual's Settings > Export) into an empty mwga budget, on an instance that already has data, from the web or the command line. Today `import-actual` only fills an empty database.

Out of scope:
- **Merging into a budget that has data:** the target budget must be empty. Create a new budget first.
- **Actual's envelope budget amounts:** as today, only tracking budget amounts (`reflect_budgets`) come over; transactions and categories come over either way.
- **Updating an earlier import** with a newer export of the same Actual budget: it is refused (see Decisions).

## Done when

1. On **Settings > Budgets**, an empty open budget has **Import from Actual**. It opens a page with a file field; uploading an export imports it into that budget and shows the result: what was imported, each account's balance next to Actual's, and the budget check.
2. `mwga import-actual <export.zip> --budget <name>` does the same from the command line. Without `--budget`, it keeps working as today: an empty database, into the Default budget.
3. After an import, the target budget has Actual's on-budget accounts, category groups, categories, transactions, budget amounts and rollovers. Actual's off-budget accounts become off-budget accounts of the instance. Every other budget is exactly as it was.
4. An import that can't be done changes nothing and says why:
   - the budget isn't empty;
   - an account name is already used in mwga (the names are listed);
   - the export is already imported (its account or transaction ids are in mwga).
5. `mise run lint`, `mise run check-generated` and `mise run coverage` pass, and importing the owner's export into a new budget on a copy of their database prints 0 mismatches and leaves the Default budget's months identical.

## Decisions

| Topic | Decision | Why |
|---|---|---|
| Who | The admin, like the rest of Settings > Budgets. | Importing creates accounts for the whole household |
| Target | An open budget with no accounts and no category groups, usually one just created. | Merging into existing categories and accounts would need matching rules nobody asked for |
| Where things go | On-budget accounts, groups, categories, amounts and rollovers: the target budget. Off-budget accounts: off budget, shared like the others. Payees: shared. | The way budgets split the data |
| Payees | An Actual payee whose name (any case) is already in mwga is merged into it: its transactions use mwga's payee. Others are added. The result lists the merges. | Payee names are unique in mwga, and "Amazon" is the same shop in both |
| Account names | A name already used by any mwga account (any case) refuses the import, listing every clash. | Account names are unique in the instance, and guessing a new name would hide the clash |
| Ids | Imported rows keep Actual's ids, as today. An account or transaction id already in mwga means the export was imported before: refused. A group, category or payee id already in mwga gets a new id. (Built this way after the owner's second export shared 2 group and 5 category ids with the first: Actual starts every budget file with the same category ids.) | Importing the same budget twice would duplicate every transaction |
| Who and added by | Shared, and no added by, as today's import. | Actual has neither |
| The budget's budgeting setting | Left as it is. | Actual's file doesn't say how the owner wants it shown in mwga |
| Checks | The balance check covers the imported accounts only; the budget check covers the target budget. Same report as today. | Other accounts aren't in the export |
| One transaction | The whole import is one database transaction, as today. | A failure leaves nothing half done |
| Upload | A plain multipart form (`POST /budgets/{id}/import`, 64 MB at most), answered with the result page. | Exports with years of data are a few MB; no client state |
| CLI flag | `--budget <name>` (any case), or the budget's id. | The same name the web shows |

## Code

- **`importer/actual`:**
  - `Import(ctx, dst, zipPath)` stays for an empty database and calls the new `ImportInto(ctx, dst, zipPath, budgetID)` with `ledger.DefaultBudget`.
  - `ImportInto` checks the budget is open and empty, then loads the export as today, then checks account names and ids against mwga before writing, writes in one transaction with on-budget accounts and groups in `budgetID`, and runs the checks for the imported accounts and that budget.
  - Payees: before writing, each payee is looked up by name in mwga; a match is used instead of inserting (added to `Report.MergedPayees` as `"Amazon (already in mwga)"`).
- **Web:** `GET /budgets/{id}/import` (the form), `POST /budgets/{id}/import` (import, then the result page), both behind `requireAdmin`. The Budgets list shows **Import from Actual** for empty open budgets.
- **CLI:** `import-actual <export.zip> [--budget <name>]`, in the usage text.

## Tests

- **`importer/actual`:**
  - into an empty second budget next to a Default budget with data: accounts, groups, categories, transactions, amounts and rollovers land in the target, off-budget accounts off budget, and Default's months are identical before and after;
  - a payee already in mwga is merged, and its transactions point at it;
  - refused, with nothing changed: a budget with accounts, a budget with groups, a closed budget, an account name clash (listed), the same export twice;
  - the report covers only the imported accounts.
- **`web`:** the button only on empty open budgets; the form and the upload for the admin, 403 for others; the result page; a refusal shown on the form.
- **CLI:** `--budget` by name, an unknown budget, and the old behaviour without it.
- **Real data:** the owner's export into a new budget on a copy of their database.

## Implementation order

1. `importer/actual`: `ImportInto`, payee merging, the checks, with tests.
2. CLI flag, with its test.
3. Web: the button, the form, the result page, with tests and a browser check.
4. Docs: `architecture.md` (Importer), `operations.md`, README, decision 31.
