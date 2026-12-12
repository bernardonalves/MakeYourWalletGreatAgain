# Added by, who, and API tokens per user

Goal: record which user added each transaction, let each transaction say who it was for (Eu, Namorada, Ambos), tie every API token to a user, and show the logged-in user their tokens. One migration gives everything that already exists to the only user there is today.

Out of scope:
- **Editing history:** who changed a transaction later.
- **The JSON API and the Shortcut setting "who":** they can be added once the field exists.
- **Creating or revoking tokens in the web app:** they stay CLI commands.
- **"(removido)" for deleted people:** a person in use can't be deleted (see Decisions).

## Done when

1. After the migration, every existing transaction and API token belongs to the existing user.
2. A transaction added in the browser, by the Shortcut, or by a CSV import records the user who added it. Its editor shows "Added by <username>".
3. Settings > People adds, renames and deletes people. The transaction forms have a "Who" field, and rows show the person.
4. Settings > API tokens lists the logged-in user's tokens, with name, created and last used.
5. `mwga create-token <username> <name>` and `mwga revoke-token <username> <name>` work per user.
6. `mise run lint`, `mise run check-generated` and `mise run coverage` pass.

## Decisions

| Topic | Decision | Why |
|---|---|---|
| Added by | `transactions.created_by`, set when a transaction is created and never changed by edits. A transfer's other side gets the same user. | It answers "who typed this in" |
| Added by for `import-actual` | Left empty: the command-line import has no logged-in user | It runs once, into an empty database |
| Who | A list of people kept in Settings. Each transaction can point to one, or to nobody. | The owner's Eu / Namorada / Ambos |
| Who on transfers | Never. The ledger clears it, and a trigger refuses it. | The owner's list: transfers have no category or who |
| Deleting a person | Only while no transaction uses them. Otherwise rename them. | Same rule as categories and payees; no "(removido)" placeholder needed |
| Person order | The order they were added | Short lists, typed once |
| Token owner | Every API token belongs to one user. Its transactions are "added by" that user. Token names are unique per user. | Two people can both name a token "iphone" |
| Token management | The web app lists your tokens read-only. Creating and revoking stay CLI commands, now taking the username. | A token must be copied when it's created, which the CLI already does safely |
| Migration | Everything existing goes to the user with the lowest id. There's exactly one user today. | The owner asked for that |

## Schema (migration `00006_users_and_people.sql`)

```sql
-- +goose Up
CREATE TABLE people (
  id         TEXT PRIMARY KEY,
  name       TEXT NOT NULL UNIQUE COLLATE NOCASE,
  sort_order REAL NOT NULL
);
ALTER TABLE transactions ADD COLUMN person_id TEXT REFERENCES people(id);
ALTER TABLE transactions ADD COLUMN created_by INTEGER REFERENCES users(id);
UPDATE transactions SET created_by = (SELECT MIN(id) FROM users);

-- api_tokens gets a required owner, so it is rebuilt with the rows copied over.
CREATE TABLE api_tokens_new (
  id           INTEGER PRIMARY KEY,
  user_id      INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  name         TEXT NOT NULL,
  token_hash   BLOB NOT NULL UNIQUE,
  created_at   TEXT NOT NULL,
  last_used_at TEXT,
  UNIQUE (user_id, name)
);
INSERT INTO api_tokens_new (id, user_id, name, token_hash, created_at, last_used_at)
SELECT id, (SELECT MIN(id) FROM users), name, token_hash, created_at, last_used_at
FROM api_tokens WHERE (SELECT MIN(id) FROM users) IS NOT NULL;
DROP TABLE api_tokens;
ALTER TABLE api_tokens_new RENAME TO api_tokens;
```

- **Triggers:** `transactions_transfer_no_person_insert` and `_update` (`BEFORE UPDATE OF person_id, transfer_id`) raise `transfers cannot have a who` when both `person_id` and `transfer_id` are set. Each goes in a goose `StatementBegin`/`StatementEnd` block, as in `00003`.
- **`+goose Down`:** reverses all of it.

## Code

- **`auth`:**
  - `CreateAPIToken(ctx, userID, name)` and `RevokeAPIToken(ctx, userID, name)`.
  - `CheckAPIToken` returns the token's `User`.
  - `UserByName` for the CLI, and `ListAPITokens(ctx, userID)` returning name, created and last used.
- **`ledger`:**
  - **Added by:** `TxInput` gets `CreatedBy int64`. `CreateTransaction` and `insertCounterpart` store it; updates leave it alone.
  - **Imports:** `ImportTransactions` and `ImportAccount` take the importing user's id.
  - **Who:** `TxInput`, `Transaction` and `RegisterRow` get `PersonID` (and `PersonName`, `CreatedByName` where shown). `validate` refuses an unknown person and clears it on transfers.
  - **People:** `People`, `CreatePerson`, `RenamePerson`, `DeletePerson` (refused while in use: `"X" is used by N transactions`).
- **API:** `requireToken` puts the token's user in the request context, and `createTransaction` records it as "added by".
- **CLI:** `create-token <username> <name>` and `revoke-token <username> <name>`; an unknown user is an error. `import-actual` leaves "added by" empty.

## Pages

- **Transaction forms** (`TxFields`: add row, inline editor, `/transactions/new`): a "Who" select ("Nobody" plus the people), below Card, shown when at least one person exists. The form can't tell a transfer apart until saving, so picking someone for a transfer is accepted and dropped.
- **Editor:** "Added by <username>" in small text above the buttons, when known.
- **Rows:** the person goes after the card. On phones it's on the second line (`... - Visa - Eu`); on desktop it's under the payee (`Visa - Eu`).
- **Settings > People** (`/people`): add, rename, delete, built like the Payees page. It's in the sidebar's Settings menu and the phone's Settings tab.
- **Settings > API tokens** (`/settings/tokens`): a table of the logged-in user's tokens (name, created, last used, or "never"), plus one line on creating and revoking from the CLI. It's in the sidebar's Settings menu and under Account on the phone's Settings tab.

## Tests

- **`db`:**
  - the migration on a database with one user, transactions and a token gives them all to that user;
  - the transfer trigger refuses a person on a transfer.
- **`auth`:**
  - tokens are per user (the same name works for two users);
  - `CheckAPIToken` returns the owner;
  - revoke needs the right user;
  - `ListAPITokens` shows only that user's tokens.
- **`ledger`:**
  - "added by" is stored on create, on both transfer sides, and kept on edit;
  - a person is stored, refused when unknown, and cleared on transfers;
  - people are added, renamed, refused as duplicates, and refused on delete while used.
- **`web`:**
  - added by on browser, API and CSV-import transactions;
  - the Who field and the row label;
  - the People page;
  - the tokens page shows only your tokens.

## Implementation order

1. Migration, queries, `db` tests.
2. `auth` and CLI, with tests.
3. `ledger`: added by, people, who, with tests.
4. Web and API: forms, rows, editor, People page, tokens page, with tests and a browser check.
5. Docs:
   - `architecture.md`: data model, auth, glossary "Who" and "Added by";
   - `decisions.md`: entry 22;
   - README: the CLI commands and a feature line;
   - `operations.md` if it shows `create-token`.
