# API tokens in the web app: create and revoke your own

Goal: every user can create and revoke their own API tokens on **Settings > API tokens**, so setting up the iPhone Shortcut no longer needs someone with server access. A new token is shown once, with a Copy button. The `create-token` and `revoke-token` commands keep working.

Out of scope:
- **Managing other users' tokens,** for the admin too. Deactivating a user already stops their tokens.
- **Expiry dates and permissions:** a token still does everything the API allows, until revoked.
- **Renaming a token.**
- **Server changes beyond the web app:** no migration; `auth` already creates, lists and revokes tokens per user.

## Done when

1. On Settings > API tokens, a user types a name and their current password, taps **Create token**, and sees the new `mwga_...` token once, with a Copy button.
2. The token works against `/api/v1` right away, as that user.
3. Reloading the page, or opening it later, never shows the token again; the list shows its name, when it was created and when it was last used.
4. **Revoke** (after a confirm) deletes it; the API refuses it from then on.
5. A user only ever sees and revokes their own tokens.
6. A missing name, a name they already use, or a wrong password re-shows the form with the error and creates nothing.
7. `docs/iphone-shortcut.md` tells people to create the token in Settings; `mise run lint`, `mise run check-generated` and `mise run coverage` pass.

## Decisions

| Topic | Decision | Why |
|---|---|---|
| Whose tokens | Only your own, for every user, the admin included. | Matches the page today and the CLI's per-user tokens; deactivation covers the admin's need |
| Creating asks for the password | Yes, the current password, checked like on Settings > Password. | A token keeps working after logout and after a password change, so creating one is when to prove it's you, not just someone at an unlocked browser |
| Revoking asks for the password | No: a confirm dialog ("Revoke "iphone"? Anything using it stops working."). | Revoking only takes access away |
| Showing the token | Once, in the response to Create: a green box with the token in monospace, a **Copy** button, and "Copy it now; it won't be shown again." The response is sent with `Cache-Control: no-store`. | Only its hash is stored, as today. `no-store` keeps it out of the browser's cache |
| Copy button | `data-copy` in `app.js`: copies the token with the Clipboard API and says "Copied". Without JavaScript the token is still there to select by hand. | Tokens are long; typing one on a phone is error-prone |
| Name | Required, trimmed, unique per user (the existing `UNIQUE (user_id, name)`), at most 64 characters. Suggested in the field: `iphone-shortcuts`. | Names tell tokens apart in the list and in `revoke-token` |
| Revoke target | `POST /settings/tokens/revoke` with the name in the form, scoped to the logged-in user. | Names can hold any character; no escaping in a URL |
| The CLI | Unchanged. The page mentions it in one line for people with server access. | Scripts and first setups still use it |

## Code

- **`auth`:**
  - Typed errors for the form: `ErrTokenNameEmpty`, `ErrTokenNameTooLong`, `ErrTokenExists` (replacing today's untyped ones). The CLI prints them as before.
  - `CreateAPITokenWithPassword(ctx, userID, password, name)` checks the password (`ErrWrongPassword`), then calls `CreateAPIToken`. The CLI keeps calling `CreateAPIToken`.
- **Web** (`internal/web/password.go`, which already serves the page):
  - `POST /settings/tokens` creates and answers with the page body, holding the new token, `Cache-Control: no-store`; 422 with the form and its error otherwise.
  - `POST /settings/tokens/revoke` revokes by name and answers with the page body; an unknown name is a 422 with "No token named ...".
  - Both use htmx (`hx-post`, swapping `#tokens`), like People.
- **Views** (`tokens.templ`): the list with a **Revoke** button per token, the **Create token** form (Name, Current password) and the one-time token box. The CLI box shrinks to one line.

## Tests

- **`auth`:** create with the right password returns a working token; a wrong password, an empty, too long or repeated name creates nothing.
- **`web`:**
  - creating shows the token once, with `no-store`, and it authenticates against `/api/v1/accounts` as that user;
  - the page loaded again lists the name but not the token;
  - each error case is a 422 with its message and no new token;
  - revoke removes it and the API then answers 401;
  - another user's token with the same name is untouched, and never listed.
- **Browser check:** create on a phone-sized window and a desktop one, Copy, revoke.

## Implementation order

1. `auth`: typed errors and `CreateAPITokenWithPassword`, with tests.
2. Web: routes, handlers, the page, the Copy button, with tests and the browser check.
3. Docs: `architecture.md`, decision 26, the Shortcut guide's "Before you start", README.
