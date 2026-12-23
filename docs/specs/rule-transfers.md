# Rules: transfer to another account

A rule can turn a new transaction into a transfer: "If payee contains "poupanca" -> transfer to Savings". The other leg is created, or linked when it is already there, as when you pick "Transfer: Savings" in the transaction form.

Builds on [rules-per-budget.md](rules-per-budget.md).

## Editor

- The "Rename the payee to" picker lists **Transfer to or from** above the payees, with every open account, as the transaction form's picker does. Picking "Transfer: Savings" saves a transfer action instead of a payee.
- A typed "Transfer: X" where X isn't an open account is refused with 422: "no open account named X".
- A rule has a payee or a transfer, never both.
- Sentence: `If payee contains "poupanca" -> transfer to Savings`. A closed target reads "transfer to Savings (closed)".

## Running

- A transfer is a payee action: it runs in the rename pass, and the first rule that sets a payee or a transfer wins.
- Skipped when the transaction is already a transfer (as now), when its account is the target, or when the target is closed.
- The transaction becomes a transfer, as from the form:
  - the payee and who are cleared; the card stays on its leg;
  - the category follows the transfer rules (`legCategories`): none within one budget or off budget, kept on the on-budget leg between on and off budget, kept on its own leg between two budgets. A category that can't stay is dropped, whether picked or set by a rule.
- Later rules' payee conditions still see the payee text as typed and renamed.
- Everywhere rules run now: the form, the Add page, the API and Shortcuts, CSV imports and the interest job.

## The other leg

Candidates are the target account's transactions on the same date with the opposite amount that aren't a transfer or a starting balance.

- **No candidate:** a new leg is created (same date, opposite amount, the notes, not cleared), as for a transfer from the form.
- **One candidate, not locked:** it becomes the other leg. It is linked, its payee is dropped, its category follows the transfer rules, and its cleared, card and notes stay.
- **Several candidates, or a locked one:** the transfer is skipped and the payee stays as typed; the rule's other actions still apply. Nothing gets a second copy, and you link it by hand.
- Importing the other account's CSV later skips the leg already there (same date and amount, as now). A bank transfer that lands a day later matches neither way: fix it by hand.

## Apply to existing

- Transfers only happen on new transactions. Apply to existing uses the rule's other actions (category, card) and leaves the payee alone; the section says so on a rule with a transfer.

## Lists, copy and move

- The target can be any open account, in any budget or off budget, since transfers between budgets already work. The transfer action always carries on copy and move.

## Closing and deleting

- Closing the target: its rules stop transferring.
- Deleting a closed off-budget account also deletes the rules transferring to it, counted in the preview, as for the rules matching on it.

## Data

- `rules.set_transfer_account_id REFERENCES accounts`, with `CHECK (set_payee_id IS NULL OR set_transfer_account_id IS NULL)`, and counted in the "at least one action" CHECK.
- Migration `00013` rebuilds `rules` for the new CHECKs. `00012` already ran on a development database, so it stays as it is.

## Implementation order

1. Migration, queries, ledger: `applyRules` returns the transfer; `createTransaction` and `importRows` share one link-or-create step; `ruleChanges` ignores the transfer; `carryRule` carries the target. Tests.
2. Web: the picker in the rule editor, the sentence, the Apply note. Tests and a browser check.
3. Docs: architecture.md, decision 41, README.
