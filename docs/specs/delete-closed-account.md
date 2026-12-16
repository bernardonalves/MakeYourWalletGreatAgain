# Delete a closed off-budget account for good

Goal: a command, `mwga delete-account <name>`, that permanently deletes a closed off-budget account with its transactions and cards, for accounts that will never be used again (an old broker, a paid-off loan). Every other account's balance and history stay as they are.

Out of scope:
- **On-budget accounts,** and accounts that are still open: refused. Close first; on-budget history feeds the budget.
- **A button in the web app.** Deleting is rare and can't be undone, so it stays a command for whoever runs the server.
- **Cleaning up payees** that only the deleted transactions used: they stay, with 0 transactions, and can be deleted on the Payees page.
- **Undo,** other than the automatic backup below.

## Done when

1. `mwga delete-account "Old Broker"` deletes nothing. It prints what would go: the account, its cards, its transactions, and how many transfers to other accounts would become plain transactions. Then it says to run it again with `--yes`.
2. `mwga delete-account "Old Broker" --yes` writes a backup copy of the database, then deletes the account, its cards and all its transactions in one database transaction, and prints what it did and where the backup is.
3. The other side of each transfer stays in its account as a plain transaction with "Old Broker" as payee: same date, amount, category, notes, card and cleared flag. No other account's balance or card balance changes, and the budget doesn't either.
4. An open account, an on-budget account, or an unknown name is refused with a message, and nothing changes.
5. `mise run lint`, `mise run check-generated` and `mise run coverage` pass.

## Decisions

| Topic | Decision | Why |
|---|---|---|
| Which accounts | Closed **and** off budget. | The owner's request. Off-budget transactions never have categories, so the budget can't change |
| Money left in it | Allowed, and shown: "It still holds 1,289.73, which goes with it." | Closing in mwga requires a zero balance, but accounts imported closed from Actual can hold money (found on the owner's data, 2026-12-16). The owner asked for the transactions to go, so the command says so instead of refusing |
| Transfers to other accounts | The other side stays, as a plain transaction with the deleted account's name as payee (an existing payee of that name, or a new one). Everything else on it is kept. | Deleting both sides would change other accounts' balances. The payee keeps a record of where the money went |
| Budget after that | Unchanged. A categorized side keeps its category and still counts. An uncategorized on-budget side already showed in the "uncategorized" note as a transfer to an off-budget account, and still does. | Same rules as today, so `import-actual`'s numbers keep matching |
| Two steps | Without `--yes` it only prints the summary. | A typo can't delete anything, and the summary shows what's about to go |
| Backup | Before deleting, `VACUUM INTO` writes a full copy next to the database: `mwga.db.before-delete-<name>-<yyyymmdd-hhmmss>`. It works while the server runs. | Nothing else can undo it. One copy per deletion, removed by hand |
| Running server | The command runs in a second process against the same file, as `rename-user` does; SQLite's locking keeps them apart. Pages show the result on their next load. | No restart needed |
| Name or id | The account's name (any letter case) or its id, as `ResolveAccount` finds it. | Names are what people know |

## Code

- **`ledger.AccountDeletion(ctx, id) (Deletion, error)`:** the summary, read only: the account (with its balance), cards, transactions and transfers to other accounts. It refuses an open or on-budget account with a `ValidationError` saying why.
- **`ledger.DeleteAccount(ctx, id) (Deletion, error)`:** in one database transaction, checks the same, then:
  1. for each transfer to another account, clears `transfer_id` on both sides and gives the other side the payee;
  2. deletes the account's transactions, then its cards, then the account.
- **`db.Backup(ctx, conn, path)`:** `VACUUM INTO path`.
- **`cmd/mwga`:** `delete-account <name> [--yes]`, in the usage text.

## Tests

- **`ledger`:**
  - the summary counts cards, transactions and transfers;
  - deleting removes the account, its cards and transactions, and no other rows;
  - each transfer's other side becomes a plain transaction with the payee and keeps its date, amount, category, notes, card and cleared flag;
  - other accounts' balances and card balances, and the budget for the affected months, are the same before and after;
  - an open account and an on-budget account are refused, with nothing changed.
- **`db`:** a backup opens and holds the same rows.
- **`cmd/mwga`:** without `--yes` nothing changes; with it, the account is gone and the backup file exists.

## Implementation order

1. `ledger` summary and delete, `db.Backup`, with tests.
2. The command, with its test.
3. Docs: `architecture.md`, `operations.md` (next to backups), README command list, decision 28.
