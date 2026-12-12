# Users of a household: who, added by, and API tokens per user

Goal:
- **Users:** the household's people are its user accounts. The main account (the admin) adds them, resets their passwords, renames them, and deactivates or reactivates them.
- **Who:** each transaction can say which user it was for.
- **Added by:** each transaction records which user added it.
- **Tokens:** every API token belongs to a user, and each user can see their own tokens.

The migration gives everything that already exists to the only user there is today, who becomes the admin.

Out of scope:
- **Editing history:** who changed a transaction later.
- **The JSON API and the Shortcut setting "who".**
- **Tokens in the web app:** creating or revoking them stays a CLI command.
- **Deleting users:** they are deactivated instead, so old transactions keep their names.

## Done when

1. After the migration, every existing transaction and API token belongs to the existing user, who is the admin.
2. The admin's People page lists the users. Adding one shows a random password once. Reset password shows a new one once and signs that user out everywhere; their API tokens keep working. Rename changes the login name. Deactivate signs the user out and blocks logins; activate undoes it.
3. Users who aren't the admin don't see People, and its routes answer 403 for them.
4. The "Who" field on every transaction form lists the active users. Rows show the user.
5. Transactions record "added by" from the browser, the API token's owner, or the importing user. The editor shows it.
6. Settings > API tokens lists the logged-in user's tokens.
7. `mise run lint`, `mise run check-generated` and `mise run coverage` pass.

## Decisions

| Topic | Decision | Why |
|---|---|---|
| People | Only user accounts. The Who field lists active users, plus an empty option, **Shared**, for money that isn't one person's (the old "Ambos"). | The owner's choice. An empty who reads naturally as shared |
| Admin | One flag on users. The migration and `mwga create-user` make the first user admin. Only the admin sees People and its routes | The owner: only the main account manages the household |
| New user | The admin types a username. mwga makes a random 16-character password and shows it once | The owner's choice; the user changes it in Settings > Password |
| Reset password | A new random password, shown once. The user's sessions all end; their API tokens keep working | The owner's choice |
| Deactivate | The user can't log in, and their sessions end at once: deleted, and `SessionUser` refuses inactive users anyway. Their API tokens stop working too, until they are activated again. The tokens are kept | A deactivated person shouldn't keep adding transactions through the Shortcut |
| Protecting the admin | The admin's own row on People is read-only, tagged "admin" and "current": no rename, reset or deactivate. The server refuses those actions on the admin too. Their own password goes through Settings > Password | No way to lock the household out; the owner asked for it read-only |
| Rename | Changes the login name. Unique regardless of case, as now | Users have only a username |
| Who on transfers | Never; the ledger clears it and a trigger refuses it | The owner's earlier list |
| Inactive users in Who | Not offered for new picks. A transaction already pointing to one keeps it, and the field still shows it | Old records stay correct |
| Login errors | A deactivated user gets the same "invalid username or password" as a wrong password | Doesn't tell strangers which accounts exist |
| Migration `00006` | Rewritten in place: the People table from the first draft is dropped from it, and nothing replaces it | This branch was never pushed or released, so no database outside test copies has `00006` |

## Schema (migration `00006_users_and_people.sql`)

```sql
-- +goose Up
ALTER TABLE users ADD COLUMN is_admin INTEGER NOT NULL DEFAULT 0;
ALTER TABLE users ADD COLUMN active INTEGER NOT NULL DEFAULT 1;
UPDATE users SET is_admin = 1 WHERE id = (SELECT MIN(id) FROM users);
ALTER TABLE transactions ADD COLUMN for_user_id INTEGER REFERENCES users(id);
ALTER TABLE transactions ADD COLUMN created_by INTEGER REFERENCES users(id);
UPDATE transactions SET created_by = (SELECT MIN(id) FROM users);
-- api_tokens is rebuilt with a required user_id and UNIQUE (user_id, name), as in the first draft.
```

- **Triggers:** `transactions_transfer_no_who_insert` and `_update` (`BEFORE UPDATE OF for_user_id, transfer_id`) raise `transfers cannot have a who`.
- **`+goose Down`:** reverses all of it.

## Code

- **`auth`:**
  - `User` gets `Admin` and `Active`. `SessionUser` returns them and treats an inactive user as no session. `Login` refuses inactive users. `CheckAPIToken` refuses tokens of inactive users.
  - **Admin's actions:** `ListUsers`, `AddUser(username) (password)`, `ResetPassword(userID) (password)` (also deletes the user's sessions), `RenameUser`, `SetActive(userID, active)` (deactivating deletes the sessions).
  - **`CreateUser`** (CLI) makes the first user admin.
  - **Tokens:** per user, as in the first draft: `CreateAPIToken(userID, name)`, `RevokeAPIToken(userID, name)`, `ListAPITokens`, `UserByName`.
- **`ledger`:**
  - `TxInput.ForUserID`, `TxInput.CreatedBy`, `Transaction.ForUserID`, `Transaction.CreatedByName`, `RegisterRow.ForName`.
  - `validate` refuses an unknown user and clears "who" on transfers.
  - The people code from the first draft goes away.
- **Web:**
  - `requireAdmin` guards `/people` and its actions (403 page otherwise).
  - The admin's own account can't be renamed, reset or deactivated from People (422 with a message).
  - **The Who field:** `FormOptions.Users` (from `auth.ListUsers`) feeds the select: active users, and the current one even if inactive.

## Pages

- **People** (`/people`, admin only):
  - One row per user: an editable name, an "admin" badge, the status, **Reset password** (confirm), and **Deactivate** or **Activate**.
  - An **Add user** form at the bottom.
  - A new or reset password appears in a green banner: "Password for <name>: <password>. Copy it now; it won't be shown again."
  - The admin's own row is read-only: the name as plain text, tagged "admin" and "current", with no buttons.
- **Links:** People is in the sidebar's Settings menu and the phone's Settings tab, for the admin only.
- **Transaction forms, rows, editor:** as in the first draft: the "Who" select (Shared + users), the user's name after the card on rows, "Added by <username>" in the editor.
- **Settings > API tokens:** as in the first draft.

## Tests

- **`db`:**
  - the migration on a database with one user, transactions and a token: admin, added by and token owner set;
  - the transfer trigger.
- **`auth`:**
  - first user admin;
  - add user returns a working password;
  - reset password changes it, ends sessions and keeps tokens;
  - deactivate blocks login, ends sessions and blocks tokens, and activate restores them;
  - rename and duplicate names;
  - per-user tokens.
- **`ledger`:**
  - who stored, refused when unknown, cleared on transfers;
  - added by on create, both transfer sides, kept on edit, on imports.
- **`web`:**
  - People: admin only (403 otherwise); add shows the password once; reset and deactivate sign the user out (their old cookie stops working); the admin's row is read-only with "admin" and "current" tags, and the server refuses renaming, resetting or deactivating it;
  - the Who select lists active users and Shared;
  - rows and the editor;
  - the tokens page shows only your tokens.

## Implementation order

1. Rewrite migration `00006` and the queries, and drop the people queries and ledger code. `db` tests.
2. `auth`: admin, active, user management, with tests.
3. `ledger`: who as a user id, with tests.
4. Web: the People page as user management, `requireAdmin`, the Who select, with tests and a browser check.
5. Docs: update what the first draft added (`architecture.md`, decision 22, README, Shortcut guide).
