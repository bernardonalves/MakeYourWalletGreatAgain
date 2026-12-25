# Architecture

mwga is one Go binary: an HTTP server rendering HTML with templ and htmx, a small JSON API, and a SQLite database. Every write goes to the server; there is no client-side state and no sync. Why each piece was chosen lives in [decisions.md](decisions.md); this file is how the pieces fit.

```
iPhone PWA / browser --- HTML forms + htmx ---+
Apple Shortcut --------- JSON + bearer token --+
                                               |
                                               v
cmd/mwga --> internal/web (chi router, handlers, templ views, static files)
                 |       +-- internal/web/api (JSON API)
                 v
internal/ledger   internal/budget   internal/auth   internal/importer/actual
                 |
                 v
internal/db/gen (sqlc) --> SQLite (modernc, WAL)
```

## Packages

| Package | Owns |
|---|---|
| `cmd/mwga` | Subcommands (`serve`, `create-user`, `rename-user`, `create-token`, `revoke-token`, `import-actual`, `delete-account`, `version`) the HTTP server lifecycle, and the interest job. `main.version` is set at build time. |
| `internal/db` | Opening SQLite (WAL, `foreign_keys`, `busy_timeout`, `BEGIN IMMEDIATE`) and running the embedded goose migrations on every start. `migrations/` is the schema; `queries/` is sqlc input; `gen/` is sqlc output. |
| `internal/ledger` | Accounts, cards, transactions, transfers, categories, payees, interest, amount parsing and formatting. All transaction rules live here. |
| `internal/budget` | The tracking budget: per month and category, budgeted, spent, carried in and balance; budget actions (copy, averages, zero, fill) and rollover settings. |
| `internal/stats` | The Statistics page's numbers: a month's income, spending per group and category, and what was saved, with the savings categories, for everyone, shared money or one user (the budget's rules, except that savings categories are saved, not spent), and `Layout`, which places them as a Sankey. |
| `internal/auth` | Users (bcrypt), sessions (server-side, sha256 of the cookie token), API tokens (sha256, `mwga_` prefix), each owned by one user. At `/settings/tokens` every user lists, creates and revokes their own: creating needs the current password (`CreateAPITokenWithPassword`) and shows the token once, in a `no-store` response with a Copy button (`data-copy` in `app.js`); revoking is by name, scoped to the logged-in user. The CLI creates and revokes them for any user. Changing the password (`/settings/password`) needs the current one and signs out every other session of the user. |
| `internal/importer/actual` | One-time import of an Actual Budget export into an empty database, with balance and budget checks against Actual's own rules. |
| `internal/importer/actualcsv` | Parses the CSV that Actual's account screen exports into `ledger.ImportRow`s. |
| `internal/web` | Routes, session middleware, CSRF, page and fragment rendering, preference cookies. |
| `internal/web/api` | The JSON API under `/api/v1`, bearer tokens only. |
| `internal/web/views` | templ components and their helpers. Tailwind scans only this folder. |
| `internal/web/static` | Embedded assets: built `app.css`, `app.js`, vendored `htmx.min.js`, service worker, manifest, icons, logos. |

Handlers never write SQL: every write is a `ledger` or `budget` method, and each method runs in one database transaction.

## Data model

The migrations in `internal/db/migrations` are the schema. The invariants worth knowing before touching it:

- **Money** is `INTEGER` minor units (cents) everywhere, `int64` in Go.
- **Dates** are `TEXT` `YYYY-MM-DD`; months are `YYYY-MM`.
- **IDs** are `TEXT` UUIDs. Imported rows keep Actual's ids; new rows use UUIDv7 (`ledger.NewID`). A transaction id a client sends (form or API) must be a UUID and is stored in canonical form (`ledger.CreateTransaction`); triggers (migrations `00014` and `00015`) refuse ids of transactions, accounts, category groups, categories and payees with anything but letters, digits, `-` and `_`, or longer than 64, since templates put them into URLs and selectors unescaped, and the Actual import refuses an export that has one (decision 45).
- **Transfers** are two transaction rows whose `transfer_id` points at each other. `transfer_id` is `UNIQUE` and its foreign key is `DEFERRABLE INITIALLY DEFERRED`, so both legs are inserted, updated or deleted in one transaction. A transfer row has no payee (`CHECK`).
- **Deleting an account** (`mwga delete-account`, `ledger.DeleteAccount`) is for closed off-budget accounts only. The other side of each of its transfers stays in its account as a plain transaction paid to a payee named after the deleted account, so no other balance, card balance or budget figure changes. The command writes a `VACUUM INTO` backup first (`db.Backup`).
- **Off-budget transactions never have a category.** The ledger clears it, and triggers (migration `00003`) make the database refuse it.
- **Account balances are computed on read** (`SUM(amount)`); nothing derived is stored.
- **Card balances are stored** (`cards.balance`), never recomputed from transactions. A card belongs to one account for good, and a transaction's card must belong to the transaction's account (triggers, migration `00004`). Deleting a card clears it from its transactions (`ON DELETE SET NULL`).
- **Locked transactions** (migration `00008`, [spec](specs/phase-3.md)): `reconciled = 1`. Reconcile sets it, with `cleared`, on every transaction of an account when the typed balances match. Triggers refuse changing a locked transaction's amount, account, date or cleared flag, or deleting it; the ledger refuses any edit, clear or delete of one, and an edit of a transfer leg that would change a locked other leg. Unlocking (`reconciled` back to 0) is always allowed. Payee merges and renames, category renames and card deletion still touch locked rows. `reconciliations` records each match: date, balance, how many it locked, who.
- **Rules** (migrations `00009`, `00012`, `00013`): each rule belongs to one list, `rules.budget_id`: a budget, or NULL for Off budget. `rules` holds the actions (`set_payee_id` or `set_transfer_account_id`, never both, `set_category_id`, `set_card_id`, at least one; the transfer can go to any account), `rule_conditions` the conditions (payee or notes with is, contains or starts with a text; account is an account; category is a category), in list order (`sort_order`). Triggers keep every part in the rule's list: a category (action or condition) in its budget, none off budget, an account or a card's account in the list; a rule with conditions can't change list in one UPDATE, so `MoveRuleTo` deletes the conditions first. The foreign keys are plain, so a payee, category, card or account a rule uses can't be deleted: `MergePayee` repoints rules first, `DeletePayee`, `DeleteCategory` and `DeleteCard` refuse naming the rules, and `DeleteAccount` deletes the rules matching on its account, setting one of its cards or transferring to it.
- **Interest** (migration `00010`, [spec](specs/interest-accounts.md)): one `interest` row per account that earns or earned it: on or off (`active`), schedule, TANB and withholding tax in thousandths of a percent, the days in the bank's year, an optional category and card, and the progress: `counted_through`, the last day counted, and `unpaid`, interest counted but not paid yet in millionths of a cent. `counted_through` moves in the same database transaction that inserts the interest, which is what keeps a day from being paid twice; nothing links the row to the transactions, so those can be edited or deleted freely. Triggers hold the category to the account's budget and the card to the account; deleting either clears it here.
- **Savings categories** (migration `00011`, [spec](specs/savings-categories.md)): `categories.savings`, 0 or 1. Only the Statistics page reads it. Triggers refuse it on a category in an income group; `UpdateCategory` clears it when a category moves into one, and `CopyCategories` copies it.
- **Budgets** (migration `00007`, [spec](specs/multiple-budgets.md)): `budgets` lists them (name, `budgeting`, `closed`, order). A budget holds on-budget accounts (`accounts.budget_id`) and category groups (`category_groups.budget_id`), and through them categories, amounts, rollovers and transactions. The migration put everything into the budget with id `default` (`ledger.DefaultBudget`), named Default. Triggers make the database refuse: an account on budget without a budget (or off budget with one), an account or a group moving to another budget, a category moving into another budget's group, and a transaction whose category is in another budget. Group names are unique per budget. Budgets are closed, never deleted; off-budget accounts, payees, users and tokens are shared.
- **Budget amounts** (`budget_amounts`, called `budgets` before `00007`): one row per (month, category); a missing row means 0, so zero amounts are deleted rather than stored.
- **Rollovers** are change points: "from month M on, rollover is on/off". The state in month M is the latest row at or before M.
- **Secrets** (session cookies, API tokens) are stored as sha256 hashes only.
- **Users, who and added by** (migration `00006`):
  - `users.is_admin` marks the household's main account (the first user); `users.active` = 0 blocks login, sessions and API tokens.
  - `transactions.for_user_id` is who a transaction was for (optional; empty is shared), and `transactions.created_by` who added it (set on create and never changed; empty for `import-actual`). Both point to `users`.
  - A trigger refuses a who on transfers. Users are deactivated, never deleted, so old transactions keep their names.
- **Settings** are household-wide `key`/`value` rows (migration `00005`); a missing row means the default. None is in use since `00007` moved `budgeting` onto each budget.

## Domain rules

- **Transfers** (ported from Actual's `transfer.ts`): editing one leg copies date, amount (negated) and notes to the other; `cleared` stays per leg. A transfer between two accounts of the same kind (both on-budget or both off-budget) has no category; between on- and off-budget, the category stays on the on-budget leg.
- **Tracking budget** (ported from Actual's `tracking.ts`): expense balance = budgeted + spent + previous balance if rollover was on last month; income balance = budgeted - received + the same carry. Spent counts on-budget accounts only. Hidden categories and hidden groups are left out of every total.
- **Budgeting off** (Budget settings, "Budget each category"): the budget page shows only what each category and group spent or received, and the month's income, expenses and saved. Budget inputs, balances, progress bars, rollover and fill buttons are hidden. Budget amounts stay stored and come back when it's turned on.
- **Amounts** from users go through `ledger.ParseAmount`: the last `.` or `,` followed by 1-2 digits is the decimal separator, other separators and any kind of space are dropped, and the Unicode minus counts.
- **Cards** (`docs/specs/cards.md`):
  - `SetCardBalances` sets every card of an account at once, as typed, whatever their total.
  - `MoveBetweenCards` takes an amount off one card and puts it on another of the same account, in one database transaction. The cards' total stays the same, so no transaction is recorded.
  - Every write to a transaction that names a card moves that card from its current balance (`moveCard`): create adds the amount, delete takes it back, edit takes the old amount off the old card and adds the new amount to the new card. Each transfer leg has its own card.
  - A transaction with no card moves only the account, so the cards drift. Whenever the cards' total differs from the account balance, the cards section asks to check that every transaction is registered.
  - A card is deleted only at a zero balance.
- **Interest** (`ledger/interest.go`):
  - A day earns `balance x TANB / days in the year x (1 - tax)` on the balance at its end, cleared or not; a day at zero or below earns nothing. Whole cents are paid and the rest waits in `unpaid`. The sums use `math/big`, never floats.
  - `payDue` pays every period that ended before today, oldest first: one transaction dated the day after (daily, when banks credit it) or the last day of the month (monthly), payee "Interest", not cleared, through `createTransaction` like any other, so rules and card balances apply.
  - `PayInterest` runs it for every account, one database transaction each, so one that fails doesn't stop the others. `PayAccountInterest` does one account, for the button in Account Settings.
  - Days already paid are never recounted. A new rate, tax or schedule counts the days up to yesterday with the old values first. Turning it on adds at once what that day's 05:00 run would have: daily starts with yesterday, monthly with the 1st of the month yesterday is in, but never on a day already counted. Turning it off, or closing the account, drops `unpaid`.
  - `Interest.MissingSince` is set when a period ended and the 05:00 run after it didn't count it.
- **Ordering** of a register: date descending, starting balances last within a day, then `sort_order` descending (insert time in milliseconds).
- **Rules** (`ledger/rules.go`, specs [phase-3](specs/phase-3.md), [rules-per-budget](specs/rules-per-budget.md)) run on every new transaction, inside `CreateTransaction` before `validate` (the form, the Add page, the API) and on each CSV row (`importRows`). Not on edits, transfers, starting balances or `import-actual`. Only the rules of the account's list run: its budget's, or Off budget's. Rules that rename the payee or make a transfer run first, then the rest, each in list order; the two passes repeat until nothing changes, so a rule matching on a category sees one a later rule set. Every rule sees the payee as renamed so far, and conditions compare it ignoring case. For each field the first rule that sets it wins. The payee is always renamed; a transfer counts as the payee (later conditions still see the payee as typed) and is no action to a closed account or the transaction's own; the category and the card are set only when none was picked, and the card only on its own account. CSV rows that get a card move its balance (`moveCard`). A rule's **transfer** ([spec](specs/rule-transfers.md)) turns the transaction into one, as from the form, so `legCategories` decides the categories; `transferLeg` finds the other leg: the target's one transaction on the same date with the opposite amount that isn't a transfer or a starting balance is linked (`linkLeg`: its payee and who go, its cleared, card and notes stay), none means a new leg, and several or a locked one mean no transfer, so nothing gets a second copy. **Apply to existing** (`RuleChanges`, `ApplyRule`), which never makes a transfer, changes the list's matching transactions that aren't transfers, starting balances or locked, replacing a category or card already set and moving both cards' balances. **Copy** and **move** (`CopyRuleTo`, `MoveRuleTo`) send a rule to another list through `carryRule`: payee and notes conditions and the payee and transfer actions carry; a category maps to the one with the same name there (the group name decides between two); an account condition, or a category condition with no match, refuses; a category or card action that can't carry is dropped and named; a rule with no action left refuses.

## Web layer

**Rendering.** `Server.render` writes either a full page (a component wrapped in `views.Layout`) or an htmx fragment. Full pages get extra request context from `pageContext`: the preference cookies (theme, privacy) and, when logged in, the sidebar data. Fragments skip that work. `Server.fail` and `Server.serverError` render a full message page, or just an error banner for htmx requests.

**Editing in place (htmx 4).**
- A row swaps itself for its editor (`hx-get .../edit`, `hx-swap="outerHTML"`).
- The editor carries a `from` value naming the section to re-render after Save, Cancel or Delete: `register:<account>:<page>` or `budget:<month>:<category>`. `renderFrom` re-renders that section and points the swap at it with `HX-Retarget`/`HX-Reswap`.
- Budget amount inputs save on `change` and answer with **out-of-band** updates only (row stats, group total, summary), so the input the user is typing in is never replaced.
- Anything that can change a balance also sends `#sidebar-accounts` out of band.
- htmx 4 differs from 2 in ways this code relies on: inheritance is explicit, and 4xx responses swap (validation errors return 422 with the form).

**Layout.** On wide screens a sidebar: Home, Budget, Settings, open accounts grouped by budget, then off budget, with totals, display toggles, the user, and under a divider the running build (`main.version` via `Server.Version`, like "mwga v0.2.2"; the phone's Settings page shows it under the user too). On phones a bottom tab bar: Accounts, Budget, Home (in the middle), Add (`/transactions/new`), Statistics. Home (`/`) shows the logo and one login tagline, picked at random on every visit; logging in and the installed app open there. On phones Home also has the Settings button, and the Home tab stays lit on Settings pages. On wide screens the account page is wider (`max-w-5xl` instead of `max-w-2xl`) and lists transactions as a table: Date, Payee (with the card below it), Category (on-budget accounts only), Notes, Amount. Phones keep two-line rows; both layouts are in each row (`TxRow`), switched by the `lg` breakpoint, and the inline editor replaces the whole row in either. Every row starts with a lock slot and ends with a cleared check, both outside the row's edit button. A tap on the check posts `POST /transactions/{id}/cleared` with the new state, which swaps just that row and updates the header's cleared total out of band (`#cleared-balance`); it changes only that leg's flag. A locked row shows a lock in its slot (tapping it confirms, then `POST /transactions/{id}/unlock` re-renders the section) and a dimmed check that doesn't change; tapping the row itself, here or on the Budget page, shows `TxLocked` ("Unlock and edit", which unlocks and opens the editor) instead of the editor. Changing the account in a transaction form re-renders its fields (`GET /transactions/fields`) so the Category, Card and Payee fields follow the account. The Payee field is a picker (`payeePicker`, behaviour in `app.js`): on focus it lists the other open accounts under "Transfer to or from" (picking one fills `Transfer: <name>`, which the server turns into a transfer) and every payee, narrows to what contains the typed text, and takes a click, a tap, or the arrow keys and Enter. A name that isn't listed is typed in and becomes a new payee. Without JavaScript it is a plain text input. The Payees page's "Merge into" fields use the same picker over one shared list (`#merge-targets`), which `app.js` moves under the field being opened; `data-exclude` leaves out the payee being merged. 

**Add page.** `/transactions/new` (`newTransactionPage`) fills its form from the query, which is how the Android app's payment prompts open it (decision 51): `account`, `id` (a UUID, kept in canonical form), `amount` (as given; Add checks it), `payee` (trimmed), `date` (`yyyy-mm-dd`) and `cleared=0` (unticks Cleared). A value that doesn't fit falls back to the default: a new id, today, Cleared ticked. Nothing is saved on GET. Add with an id that is already saved adds nothing and answers "Already added <amount> to <account>; nothing changed." with what was saved under that id, so a second tap of the same prompt, or Back and Add again, makes no duplicate.

**Account page toolbar.** Four square tiles sit under the account's name, each an icon over a two-line label (80px on phones, so all four fit in a row):
- **Add transaction** shows the new-transaction row (`#add-row`) at the top of the list and focuses its amount (`data-show` in `app.js`). The server renders the row open when the account has no transactions and after an add, so several can be entered in a row.
- **Card Details** toggles the cards panel. It is a preference like the theme (cookie `mwga_cards`, class `cards-open` on `<html>`), so it stays as set across page loads and `#register` re-renders. An amber dot on the button means the cards don't add up to the account balance. "Edit balances" and, with two or more cards, "Move money" (from, to, amount) swap the panel for a form in place.
- **Reconcile** (`/accounts/{id}/reconcile`, open accounts) asks for each card's balance, or the account's without cards, with empty fields. `ledger.Reconcile` compares them with each card's stored balance and, with cards, the cards' total with the account balance (cleared or not). A match clears and locks every unlocked transaction, records it and goes back to the account, whose header then shows "Reconciled <date> at <balance>"; otherwise the form comes back (422) with what was typed, what mwga has and the difference, and, when the cards don't add up, says a transaction has no card.
- **Account Settings** opens a `<dialog>` modal (`data-dialog` in `app.js`): rename, close or reopen, add, rename or delete cards, and set the interest. While interest is missing, the button has an amber dot and the dialog an **Add missing interest** button (`POST /accounts/{id}/interest/run`). The interest fields show only while their box is ticked (CSS), so they aren't `required`: a hidden empty field would block saving without a word. Its forms re-render `#register`; when that render carries an error or a card change, the dialog comes back with `data-open` and `app.js` opens it again after the swap (`htmx:after:swap`). A click on the backdrop closes it.

**Security.**
- The CSP is `default-src 'self'`: all JavaScript lives in `static/app.js`, with no inline scripts or styles.
- `Server.securityHeaders` sets the CSP, `nosniff`, `Referrer-Policy: same-origin` and, outside dev mode, `Strict-Transport-Security: max-age=31536000` on every response: pages, API JSON, redirects and files.
- Go's `http.CrossOriginProtection` guards every non-API route.
- The session cookie is `__Host-mwga_session`, `HttpOnly`, `SameSite=Lax`, `Secure`, `Path=/` and without a `Domain`, so a sibling subdomain can't set or overwrite it; with `MWGA_DEV=1`, on plain http, it is `mwga_session` and not `Secure`.
- The API accepts only bearer tokens, never the session cookie.
- The database file, its write-ahead log and `delete-account`'s backup are readable by their owner only (mode 600, set in `db.Open` and `db.Backup`), whatever the umask.
- Every request body is capped at 1 MB (`limitBody`), and at 64 MB on routes ending in `/import`, whose handlers set tighter limits of their own (10 MB for a CSV); an Actual export's `db.sqlite` may unpack to at most 1 GB (`actual.maxExportDB`). The server's `ReadTimeout` is 5 minutes and its `IdleTimeout` 2 minutes, and a request's headers may take 64 KB (`MaxHeaderBytes`) (decision 43).
- Login allows 5 failures in a row per username (`auth.throttle`), known or not and in any letter case; then the username waits 1 minute, doubling per further failure up to 1 hour, shown on the login page with 429. At most half the CPUs check passwords for logins at once; beyond that a login gets 503 (decision 44). Change password and a new API token count wrong current passwords the same way, per signed-in user (`auth.confirmPassword`), and answer 429.
- A password someone chooses (`create-user`, Change password) has at least 12 characters and at most 72 bytes, bcrypt's limit (`auth.checkPassword`); stored passwords aren't checked (decision 47).
- Logins, failed or refused logins, password changes and resets, API token creation and revocation, and changes to users go to the log through `web.audit`, with who (`user.name`) and from where (`network.peer.address`, `http.request.header.x-forwarded-for`), never a password or token (`docs/operations.md`, "Read the log").
- The log is JSON lines in the shape of the OpenTelemetry log data model (`internal/logs`, set up by `mwga serve`, which also routes net/http's error log there); attribute keys are OpenTelemetry semantic convention names, or `mwga.*` (decision 48).

**Budgets.** The Budget, Statistics, Categories and Rules pages show one budget: the one last picked in this browser, on any page, else the first open budget (`Server.currentBudget`). The pick is the `mwga_budget` cookie (`Server.rememberBudget`), set by `BudgetPicker`'s buttons through `POST /budgets/current`, which redirects back, and by opening a budget's Rules list (`/rules?list=<id>`; Off budget leaves it) or Combined view (`?budget=<id>`). The picker shows only with two or more open budgets. Requests on those pages name their budget (`hx-vals:inherited` with `budget=` on `#budget` and `#categories`), and handlers acting on one category use the category's own budget (`ledger.CategoryBudget`), so a tab keeps acting on the budget it shows after another tab switched (`Server.budgetFor`). The sidebar and the phone's Accounts page have one section per open budget, named after it, each with its own Combined view link (`/accounts/on-budget?budget=<id>`), then Off budget. New accounts pick a budget or Off budget. Transaction forms list the account's budget's categories; a transfer between two budgets takes a category on each side, the side being entered from the form, and editing one side keeps the other's (`legCategories`). Settings > Budgets (`/budgets`, admin only) adds, renames, reorders, closes (refused with open accounts or for the last open budget) and reopens budgets; **Copy categories** (`/budgets/{id}/copy?from=`) copies ticked categories with their groups from another budget, merging by name (`ledger.CopyCategories`), with a checkbox tree whose All and group boxes `app.js` keeps in step.

**Rules page.** Settings > Rules (`/rules?list=<budget id or off>`, every user; without `list`, the current budget's) shows one list: pills for each open budget and Off budget, then the rules as sentences (`views.RuleSentence`) with up, down and Delete, which swap `#rules`; `#rules` carries the list in `hx-vals:inherited`, so the swap re-renders the same list. The editor (`/rules/new?list=`, `/rules/{id}`) is a plain form with the list in a hidden input: a match select (all or any), the condition rows, the payee picker over every open account ("Transfer: <name>", which `ruleInput` turns into a transfer, or 422 when no open account has the name) and every payee (a new name becomes a payee when the rule is saved), a category select of the list's budget and a card select of the list's open accounts' cards (each hidden when the list has none). Each condition row sends `field`, `op`, `value`, `account` and `category`, so the five lists stay in step; changing a field, **Add condition** and the row's remove button post the form to `POST /rules/form`, which re-renders `#rule-conditions` (an account or category row gets its select). Saving goes to the saved rule's page, which lists what **Apply to existing** would change (the first 10) and applies it with `POST /rules/{id}/apply`, and has **Copy or move to another list** (`POST /rules/{id}/copy` and `/move-to` with `to`), which opens the rule in its new list and names what was left behind, or shows the refusal with 422. **Make a rule** in a transaction's editor opens `/rules/new?list=&payee=&category=` filled in from it.

**Statistics.** `/stats/{month}?who=all|shared|<user id>` draws the current budget's month as a Sankey: Income -> group -> category, with Saved when income is higher and From earlier months when spending is. Savings categories count as saved, not spent: Saved = Income - Spent, and when there are any, Saved flows on to each of them and to Left over, what stayed in the accounts. Only positive flows are drawn (a category that took in more than it spent shows in the tables only), so the diagram works from the drawn amounts. Every left node sends each middle node its share of the column total, so both columns add up. A Saved table under the spending one lists the savings categories, Left over (negative when more went into savings than was left) and Saved, as shares of income. `stats.Layout` is a pure function returning rectangles, paths and label positions in a 1000-unit-wide viewBox; the template only draws them as SVG, with no JavaScript. Group colours come from a fixed palette by the group's position, shared by the table's dots. Amounts are separate `<text class="money">` elements, so privacy mode blurs them. On phones the diagram keeps a 720px minimum width and scrolls sideways; the table below has every number.

**Combined view.** `/accounts/on-budget?budget=<id>` lists every transaction of one budget's accounts, closed accounts included, newest first (`ledger.BudgetRegister`: one query, plus a count-and-sum query with the same filters). Three checkbox filters, each a repeatable URL parameter: `who` (`shared` or a user id), `group` (ids) and `category` (ids, or `none` for uncategorized). Inside a filter any ticked item matches; who and the rest must both match; group and category add up. Nothing ticked means everything. Shared means no who and not a transfer or a starting balance; `none` is the Budget page's uncategorized rule. The id lists go to SQLite as JSON arrays read with `json_each`, because `sqlc.slice` binds LIMIT and OFFSET in the wrong order. Who is a row of toggle chips; Groups and Categories are `<details data-dropdown>` checkbox lists that `app.js` closes on a click outside or Escape (on phones they span the filter row). Each tick sends the form with `hx-get` to `#combined-list` and pushes the URL, so an open list stays open, and the response updates the buttons' titles and the Clear link out of band (`CombinedFiltered`). Rows are `TxRow` with `RowView{ShowAccount: true}`, which adds an Account column on desktop and the account to the phone's second line; the inline editor and the cleared check re-render the whole view (`#register`) through the `combined:<page>:<budget and filters>` section. htmx 4 restores a pushed URL with `HX-Request-Type: full`, so `partial(r)` treats only `partial` requests as section swaps; full ones get the whole page, sidebar included. Links: under each budget's accounts in the sidebar, first row of each budget's card on the phone's Accounts page. `Who` lives in `ledger`, shared with Statistics.

**People (admin only).** `/people` and its actions sit behind `requireAdmin` (403 for everyone else, and no link). The admin adds users (a random 16-character password, shown once), resets passwords (shown once; the user's sessions end, and their API tokens too if the admin ticks "and revoke API tokens", as after a suspected break-in), renames them, and deactivates or activates them (deactivating ends their sessions; `SessionUser` and `CheckAPIToken` also refuse inactive users). The admin's own row is read-only, tagged "admin" and "current", and `auth` refuses those actions on the admin. Only `mwga rename-user <old> <new>` (`auth.RenameByName`) renames the admin. Logins match names in any letter case, and everything points to the user's id, so a rename changes only the name shown and typed. The Who field lists Shared plus the active users, and shows only when the household has more than one user. Who defaults to the user adding the transaction: new forms preselect them (in a one-person household, a hidden field carries it), and the API uses the token's owner. Edits keep the transaction's who. CSV imports leave it Shared.

**Preferences.** Theme (`light`/`dark`/system), privacy (blur amounts) and the account page's cards panel are per-browser cookies set by `POST /preferences`. The server renders them as classes on `<html>`. `app.css` defines a `dark` variant that follows the system unless `<html>` says otherwise, a `privacy` variant and a `cards-open` variant. Every displayed amount is wrapped in `class="money"` so privacy mode can blur it.

**Static files** are embedded and served at `/static/<name>?v=<hash>` with immutable caching. The service worker and manifest are at the root. The service worker caches only `offline.html`: the app is online-only and never queues writes.

**Styling.** Tailwind 4 with a `navy` palette built around `#1F2638` (`internal/web/app.css`). Primary buttons, links, progress bars and checkboxes are navy; red and green mean money out and in.

## The interest job

`serve` runs one background goroutine (`payInterest` in `cmd/mwga/serve.go`): `ledger.PayInterest` at start, then every day at 05:00 (`ledger.InterestHour`) in the server's time zone. The next run comes from the calendar, not from adding 24 hours, so it stays at 05:00 when the clocks change. Each run adds everything due, so a server that was off catches up when it starts. Errors are logged as `adding interest failed`. On shutdown `serve` waits for the job before the database closes.

## JSON API

`/api/v1`: `POST /transactions` (the category is looked up in the account's budget), `GET /accounts` (with each on-budget account's `budget` name), `GET /categories` (`?account=` picks that account's budget, Default without it; `?visible=true` drops hidden ones), `GET /payees`.
- **Account and category:** either can be an id or a case-insensitive name. An ambiguous category name is a 422 listing the matching ids.
- **Amounts:** decimal (`-12.50`), as a JSON number or a string.
- **Retries:** an optional `id` (UUID) makes them safe; 201 on create, 200 when the id already exists.
- **Added by:** the token's owner.
- **Defaults:** `cleared` defaults to true and `date` to the server's today.
- **Cards:** the API doesn't set a card, so API transactions move only the account balance.

## Importer

`import-actual` copies alive rows from Actual's `db.sqlite` into an empty budget: the Default budget of an empty database (`actual.Import`), or with `--budget <name>` or Settings > Budgets > **Import from Actual** (`/budgets/{id}/import`, admin only, for budgets with no accounts and no groups) any empty budget next to existing data (`actual.ImportInto`, [spec](specs/import-actual-into-budget.md)).
- **Where things go:** on-budget accounts and every group into the target budget; off-budget accounts off budget; payees shared, and a payee whose name mwga already has is merged into it.
- **Ids:** rows keep Actual's ids. Actual starts every budget file with the same category ids, so a group, category or payee whose id mwga already uses gets a new one (`dataset.renamed`, applied on write and in the budget check). An account or transaction id already in mwga means the export was imported before: refused.
- **Refusals** (`actual.Refusal`): a budget that is closed or not empty, an account name already used, an export imported before, an export mwga can't read. They come before anything is written; the web shows them on the form with 422.
- **Payees and categories** are resolved through Actual's `payee_mapping` and `category_mapping`, the same way Actual's own views do.
- **Data shape:** it refuses to import split transactions or duplicate names. Transfers are re-linked into pairs, and off-budget categories are cleared.
- **Budgets:** it imports budget amounts and converts Actual's per-month rollover flags into change points. It reports rollovers that stop only because Actual never saved later months.
- **Checks:** it ends with a per-account balance comparison for the imported accounts and a budget comparison for every category and month of the target budget, recomputed from Actual's tables with Actual's rules. Both must print `0 mismatches`; the web shows a green notice or the differences.
- **Tests** build small exports with `importer/actual/actualtest`.

**Actual CSV import** ([spec](specs/actual-csv-import.md)) brings in one account at any time, from the CSV that Actual's account menu exports. It runs from the New account page (`POST /accounts/import`, creating the account) or from Account Settings (`POST /accounts/{id}/import`).
- **Parsing:** `actualcsv.Parse` reads columns by name, drops the byte order mark and Actual's `'` formula guard, skips split parents and keeps their parts, and refuses a file with more than one account.
- **Writing:** `ledger.ImportAccount` and `ledger.ImportTransactions` write all rows in one database transaction, or none.
- **Already there:** a row is skipped when the account already has a transaction with the same date and amount that no earlier row of the file has used up.
- **Categories:** only existing ones, matched by group and name ignoring case. The rest are uncategorized and listed in the summary.
- **Transfers:** plain transactions, with the other account's name as payee.

## Build and deployment

- **Assets are generated, then committed:** sqlc and templ output and the built CSS (`mise run generate ::: css`). The Docker build therefore needs only Go.
- **The image** is `FROM scratch`: the static binary (`CGO_ENABLED=0`, time zones embedded with `-tags timetzdata`), `USER 1000`, data in `/data`, an empty `/tmp` for the importer, `MWGA_ADDR=0.0.0.0:8080`.
- **Configuration** is environment only: `MWGA_DB`, `MWGA_ADDR`, `MWGA_DEV`, `TZ`.
- **Deploying, CI and releases:** see [operations.md](operations.md).

## iPhone shortcut (Cherri)

Two shortcuts, as source code in `docs/shortcuts/`. `mise run shortcut` compiles both on macOS and signs them with Apple's tooling. The signed files are gitignored; the user guide is [iphone-shortcut.md](iphone-shortcut.md).
- **Simple Log to mwga** (`simple-log-to-mwga.cherri`): the Wallet trigger only.
- **Screenshot Log to mwga** (`screenshot-log-to-mwga.cherri`): the same, plus logging from a screenshot.
- **Tap Card Automation** (`tap-card-automation.cherri`, imported from the owner's iPhone): holds the Wallet trigger and runs Simple Log to mwga with the payment as text. Cherri 2.4.0 can't write the Transaction trigger, so it is added on the phone after import.

Both also take the line of text Tap Card Automation passes ("Transaction: ... - Merchant: ... - Amount: ..."): the payee is what sits between `Merchant: ` and ` - Amount:`, and the amount is the first two-decimal number after `Amount:`. On iOS 27 the trigger lives inside a shortcut, so keeping it in a separate one lets the mwga shortcut be deleted and re-imported without losing it.

Screenshot Log to mwga checks its input in this order ([spec](specs/shortcut-screenshot.md)): the Wallet "Transaction" trigger (input with an `Amount`), that text (input containing `Amount:`), a shared image (`#define from sharesheet`), or nothing (the latest screenshot, if taken in the last 15 minutes). A picture goes through Live Text (`extractImageText`). The amount is the first number with two decimals, the payee the next non-empty line, and the date the first `d/m/yyyy`, sent as `yyyy-mm-dd`. Only the picture paths ask for the payee, and they send the date when one was read.

Cherri 2.4.0 behaviours this file works around:
- **Import questions** (`#question`) can only fill an action's field. Each answer goes into a `text()` action first, then into string interpolation.
- **HTTP headers** must be an inline dictionary literal in each `downloadURL`/`jsonRequest` call.
- **Dictionary literals are JSON:** variables go in as interpolated strings (`"-{amount}"`), which is why the API also parses amounts from text.
- **`@list += dict['key']` drops the key.** Extract the value with `getValue(dict, "key")` first.
- **`ShortcutInput['Amount']`** compiles to a property read, which is what the Wallet "Transaction" trigger provides. It can't go into a `const`: use a `@variable`.
- **`@variables` need the `@`** everywhere outside a string: conditions and action arguments.
- **Nested calls with several arguments don't parse** (`date(getImageDetail(x, "Date Taken"))`): use one `const` per call.
- **Typed arguments:** `replaceText`'s subject must be text, so pass `"{match}"`. `prompt`'s multiline flag is a text argument (`"false"`). Conditions compare only numbers and dates; for dates use `>` ("is after").
- **Regexes with braces** go in single quotes. `\u00A0` compiles to the character itself; `\n` stays an escape, which ICU reads as a newline.

To check a change, run `cherri docs/shortcuts/<file>.cherri --skip-sign` (the file comes first). It writes `<shortcut name>_unsigned.shortcut` next to the source, also gitignored. Convert that with `plutil -convert xml1 -o -` and read the actions.

## Glossary

- **On budget / off budget**: whether an account's transactions count toward the budget. Off-budget accounts (investments, loans) are tracked but never categorized.
- **Cleared**: the bank has the transaction. **Locked** (`reconciled`): cleared, and part of an account that matched the bank or the card apps on Reconcile; it can't change until unlocked.
- **Transfer**: money between two of your accounts; two linked rows.
- **Starting balance**: the first transaction of an account, flagged `is_starting_balance`.
- **Card**: a payment card in one account, holding part of that account's balance.
- **Rule**: conditions on a new transaction's payee, notes, account or category, and what to do when they match: rename the payee or make a transfer, set the category, set the card. Each rule belongs to one **list**: a budget, or Off budget.
- **TANB**: a bank's yearly gross interest rate, before tax. **Withholding tax**: the part of the interest the bank keeps for the state; mwga adds what is left.
- **Rollover**: a category's balance carries into the next month. **Carried in**: the amount that arrived from last month.
- **Who**: the user a transaction was for; empty is **Shared**. **Added by**: the user who created it, in the browser, through their API token or by a CSV import. **Admin**: the household's main account, the only one that manages users.
- **Uncategorized**: an on-budget transaction with no category that isn't a transfer between on-budget accounts or a starting balance. It doesn't count in the budget.
- **Visible**: not hidden, and not in a hidden group.
- **Savings category**: an expense category whose money the Statistics page counts as saved, not spent. **Left over**: Saved minus the savings categories.
- **From**: the section an inline editor re-renders (`register:...` or `budget:...`).
- **OOB**: an htmx out-of-band swap, used to update parts of the page other than the target.
