# Decisions

Each entry records a choice, why it was made, and what it costs. Add one when you make a choice someone could reasonably reverse later, and update or replace an entry instead of contradicting it in code. Newest last.

## 1. Server-first, online-only (2026-12-05)

- **Decision:** every write goes straight to the server. No local database, no sync, no offline edit queue.
- **Why:** mwga replaces Actual Budget, whose local-first CRDT sync duplicated and deleted transactions across devices. The causes, traced in its code, are in [research/actual-budget-features.md](research/actual-budget-features.md): client-side writers with no server-side uniqueness.
- **Cost:** no connection, no edits. The service worker shows an offline page and never queues anything.

## 2. Go with the standard library, chi, sqlc, goose and templ (2026-12-06)

- **Decision:** Go 1.27; `net/http` plus chi for routing; sqlc for typed queries; goose migrations embedded and run on start; templ for HTML.
- **Why:**
  - a single small binary that runs on a Raspberry Pi;
  - the mainstream Go stack rather than a framework;
  - Buffalo was rejected as barely maintained, and PocketBase for breaking changes before 1.0.
- **Cost:** login, forms and admin-like screens are written by hand.

## 3. SQLite through modernc (2026-12-06)

- **Decision:** one SQLite file in WAL mode, opened with a pure-Go driver.
- **Why:** one household's data; no C compiler, so cross-compiling and `FROM scratch` images just work.
- **Cost:** one writer at a time (`BEGIN IMMEDIATE`, `busy_timeout`), which is fine at this scale.

## 4. Money as integer cents, UUID primary keys (2026-12-06)

- **Decision:** `INTEGER` minor units; `TEXT` UUIDs, keeping Actual's ids on import and using UUIDv7 for new rows.
- **Why:** no float rounding; import is a straight copy; UUIDv7 sorts by creation.
- **Cost:** one currency's worth of decimals (two). Multi-currency is out of scope.

## 5. Retry-safe creates through client-supplied ids (2026-12-06)

- **Decision:** the new-transaction form and the API carry the transaction id; creating an id that exists is a no-op.
- **Why:** pressing Save twice or retrying a request can never duplicate, without extra machinery.

## 6. Scope: tracking budget, manual entry (2026-12-06)

- **Decision:** only the tracking budget (budgeted vs spent). No envelope budgeting, schedules, tags, goal templates, bank sync, split transactions or file import.
- **Why:** that's how the owner uses Actual. Specs: [phase 1](specs/phase-1.md), [phase 2](specs/phase-2.md).
- **Cost:** the Actual importer refuses split transactions.

## 7. Import Actual with a parity check (2026-12-06)

- **Decision:** `import-actual` reads Actual's export with Actual's own view logic. It must end with `0 mismatches` for every balance and every budget month, recomputed from Actual's tables.
- **Why:** the user's data proves the import correct before anyone relies on it.

## 8. Rollover as change points (2026-12-06)

- **Decision:** store "from month M, rollover on/off", not a flag per month.
- **Why:** Actual writes a flag per existing month, so rollover silently stops about a year later. On import, mwga keeps Actual's behaviour exactly, so the numbers match, and reports where it stops.

## 9. Edit in place with htmx 4 (2026-12-06)

- **Decision:** rows open as editors inside the page. Saving re-renders the section named by `from`, or sends out-of-band updates so the focused input survives.
- **Why:** the owner wanted Actual-like editing without sub-pages.
- **Cost:** a spreadsheet-style desktop grid was considered and not built.

## 10. Sidebar on desktop, tab bar on phones (2026-12-06)

- **Decision:** desktop sidebar with Home, Budget, Settings, accounts grouped on/off budget, display toggles and the user. On phones, bottom tabs: Accounts, Budget, Home, Add, Statistics, with Settings as a button on Home (since 2026-12-13). Home (`/`, added 2026-12-08) shows the logo and one random login tagline.
- **Why:** a sidebar doesn't fit 390 px; Add is the main phone action.

## 11. Look: navy palette, Trump-parody voice (2026-12-06)

- **Decision:**
  - a `navy` scale around `#1F2638`;
  - the logo from `assets/mwga.png`;
  - the name "Make ur Wallet Great Again";
  - login taglines, the README and some labels ("Embezzle", "Bestow") in a Trump-parody voice, with parody disclaimers in the README (top, bottom, and "License and disclaimers", which says the MIT license grants no rights in the AI-generated caricature, and that deploying or using mwga accepts the disclaimers).
- **Why:** the owner's branding.
- **Cost:** keep the quotes unattributed so they read as parody, not as things he said.

## 12. Off-budget transactions never have categories (2026-12-06)

- **Decision:** the ledger clears them, triggers make the database refuse them, and the form hides the field.
- **Why:** off-budget accounts are tracked, not budgeted, as in Actual.

## 13. Preferences in cookies, rendered by the server (2026-12-06)

- **Decision:** theme, privacy mode and the account page's cards panel (added 2026-12-09) are per-browser cookies, applied as classes on `<html>` when the page renders.
- **Why:** no flash of the wrong theme, no inline script (the CSP forbids it), and phone and laptop can differ.

## 14. Gitea Actions, Gitea-native (2026-12-07)

- **Decision:**
  - workflows in `.gitea/workflows`, using `gitea.*` contexts;
  - the only action is the short-form `actions/checkout@v6` (the runner can't reach gitea.com);
  - every other step is shell plus mise tasks, so CI runs exactly what developers run.
- **Why:** the code lives on Gitea, not GitHub.
- **Superseded** by decision 34: the workflows moved to `.github/workflows`, use `github.*` contexts, and run on both Gitea and GitHub. Shell plus mise tasks stay; decision 35 adds Docker's official actions to `actions/checkout@v6`.

## 15. CI coverage minimum, no race detector in CI (2026-12-07)

- **Decision:** `mise run coverage` fails below 70% of hand-written code (generated files excluded, measured with `-coverpkg=./...`). The race detector is a local task (`test-race`).
- **Why:** the runner is an arm64 Raspberry Pi whose kernel has a 39-bit address space; the race detector needs 48.

## 16. Image `FROM scratch` (2026-12-07)

- **Decision:** the final stage is `scratch`, with time zones embedded via `-tags timetzdata` and a numeric non-root user.
- **Why:** the runner's BuildKit fails pulling `gcr.io` (distroless) over IPv6 without falling back; `scratch` needs no pull and is smaller. mwga never calls out over TLS, so no CA certificates are needed.
- **Cost:** if mwga ever makes outbound HTTPS calls, CA certificates have to be added.

## 17. Gitea release image in an organization, pushed by a bot account (2026-12-07)

- **Decision:**
  - the Gitea release pushes `<gitea host>/<organization>/mwga`, logging in as a bot account with `RELEASE_TOKEN`; the organization and the account are Actions variables (decision 34);
  - the workflow's own token creates the tag and release;
  - the release doesn't re-run lint and tests (they run on every push).
- **Why:** Gitea lets only the owner write a *user's* packages (`determineAccessMode` in Gitea's `services/context/package.go`). An organization grants package write per team; the bot's team needs Packages: Write.

## 18. The iPhone shortcut as Cherri code (2026-12-07)

- **Decision:** "Log to mwga" lives in `docs/shortcuts/log-to-mwga.cherri`, built and signed by `mise run shortcut` on macOS. The signed file isn't committed. The server and token come from import questions. Since 2026-12-13 it is two files, `simple-log-to-mwga.cherri` and `screenshot-log-to-mwga.cherri` (decision 25).
- **Why:** reviewable, versioned, and no secrets in the repository. Payments come in uncleared until checked against a statement.

## 19. Card balances are stored and moved by card transactions (2026-12-08)

- **Decision:** each card stores its balance. Setting it by hand overrides it; a write to a transaction that names the card moves it by the difference from its current value. Card balances are never recomputed from history. Balances typed by hand are saved whatever their total; when it differs from the account balance, the cards section asks to check that every transaction is registered.
- **Why:** the owner wants the balances to be what the cards show: typed balances stay as typed and are never refused, and card payments keep them current. Deriving balances from transactions was considered and rejected.
- **Cost:** every transaction write path has to call `moveCard`. Transactions without a card (all Shortcut and API payments today) make the cards drift until the balances are set again.

## 20. Import an account from Actual's CSV export (2026-12-12)

- **Decision:** the CSV from Actual's account menu can create an account or top up an existing one, at any time.
  - Transfers come in as plain transactions, with the other account's name as the payee.
  - Only categories that already exist are used; the rest are uncategorized and listed.
  - A row is skipped when the account already has a transaction with the same date and amount, counted per date and amount.
  - Split parts become separate transactions.
- **Why:** `import-actual` needs an empty database, and the owner keeps adding to mwga. Date and amount catch earlier imports, the zip import and hand-entered transactions whatever their payee is called. Linking transfers and creating categories were offered and declined, to keep the import predictable.
- **Cost:** imported transfers aren't linked, and on-budget ones show as uncategorized. Two different transactions with the same date and amount, one already in mwga and one only in the file, look like the same one, so the second isn't imported.

## 21. Budgeting can be turned off (2026-12-12)

- **Decision:** a "Budget each category" switch in the budget page's settings. Off, the budget page only tracks what each category spent or received each month. The switch is stored in the database (`settings`, key `budgeting`), so every device shows the same mode. Budget amounts are kept, hidden, and come back when it's turned on.
- **Why:** the owner wants a mode that tracks spending by category without budgeting each category in advance. It's a household's way of using the app, not a per-device display choice like the theme (decision 13).
- **Cost:** a settings table for one value, and the budget templates render two ways.

## 22. Users of a household: who, added by, and API tokens per user (2026-12-12)

- **Decision:**
  - The household's people are its user accounts. The first user is the admin, the only one who adds users (random password shown once), resets their passwords (sessions end, tokens stay), renames them, and deactivates or activates them (sessions end, tokens stop until reactivated). The admin's own account is read-only there.
  - Each transaction can say which user it was for (or Shared, never on transfers) and records which user added it: the browser session, the API token's owner, or the importing user. Who defaults to that same user in the forms and the API; CSV imports stay Shared, since an old account history isn't one person's.
  - Every API token belongs to a user. The CLI takes the username (`create-token <username> <name>`), and Settings > API tokens lists yours read-only.
  - The migration gave everything existing to the first user and made them admin.
- **Why:** the owner shares the app and wants spending split by person, to know who typed what in, and to manage the household's accounts from the web app. A token without an owner couldn't say who added a transaction.
- **Cost:** the token commands changed shape. "Ambos" became an empty who labelled Shared. Users can't be deleted, only deactivated. The API and Shortcut don't set a who yet.

## 23. Statistics as a server-drawn Sankey (2026-12-13)

- **Decision:** the Statistics page shows a month as Income -> group -> category, with Saved or From savings to balance it, for everyone, shared money or one user. It counts what the Budget page counts (categorized, on-budget, hidden categories left out). `internal/stats` lays it out, and a templ component draws it as SVG.
- **Why:** the owner wants to see each month by category and by person. Drawing on the server keeps the CSP's `default-src 'self'`, adds no library to vendor, works without JavaScript, and makes the geometry testable.
- **Cost:** no interaction beyond hover titles. A category whose refunds outweigh its spending only shows in the table, since a flow can't be negative.

## 24. The Payee field is a picker in app.js, not a datalist (2026-12-13)

- **Decision:** the Payee field renders its options (other accounts as transfers, then payees) as a hidden ARIA listbox, which `app.js` opens on focus and filters as you type. The Payees page's "Merge into" fields share one such list, so the page doesn't carry a copy of every payee per row.
- **Why:** with a `<datalist>`, the iPhone app showed no list at all and desktop Safari only showed one while typing, so the owner couldn't pick an account or an existing payee. The picker looks and works the same in every browser and needs no new dependency.
- **Cost:** about 90 lines of JavaScript to keep, and every form still carries the full payee list in its HTML (as the datalist did).

## 25. The shortcut can log a payment from a Wallet screenshot (2026-12-13)

- **Decision:** a second shortcut, "Screenshot Log to mwga" (`screenshot-log-to-mwga.cherri`), does what the first does and also takes a shared image, or the latest screenshot when run by hand within 15 minutes of taking it. It reads the amount, the store and the date with Live Text, then asks the usual questions with the amount and the payee filled in. Spec: [shortcut-screenshot.md](specs/shortcut-screenshot.md).
- **Why:** the Wallet trigger fires late or not at all (locked phone, slow card providers), and Wallet has no way to share a payment. A screenshot of the payment's screen is the one thing always at hand, and Live Text reads it on the phone.
- **Two files:** the original stays as "Simple Log to mwga" (`simple-log-to-mwga.cherri`) for the trigger alone, without the Share sheet entry or Photos access. A third, "Tap Card Automation" (`tap-card-automation.cherri`), only holds the Wallet trigger and runs Simple Log to mwga with the payment as text, so updating the mwga shortcut on iOS 27 doesn't delete the trigger. Only one shortcut should carry the Wallet trigger, or each payment is logged twice.
- **Cost:** the reading rules follow Wallet's current layout (amount, then store, then a day-first date) and may need changing when Apple changes it. The shortcut shows in every Share sheet, since limiting its input to images could cut off the trigger's data. It needs Photos access to read the latest screenshot.

## 26. Users create and revoke their own API tokens in the web app (2026-12-14)

- **Decision:** Settings > API tokens creates and revokes the logged-in user's own tokens. Creating asks for the current password and shows the token once, with a Copy button; revoking asks for a confirm only. The CLI commands stay. Spec: [api-tokens-in-web.md](specs/api-tokens-in-web.md).
- **Why:** setting up the iPhone Shortcut shouldn't need someone with server access. The password check is there because a token outlives the session and a password change.
- **Cost:** none in the schema. The admin still can't manage other users' tokens; deactivating a user stops them.

## 27. One CI job, skipped for docs-only changes, with fast password hashing in tests (2026-12-14)

- **Decision:**
  - lint, the generated-files check and the tests run as steps of one job (`ci.yml`), the last two even when lint fails;
  - a push or pull request that only changes `docs/**` or Markdown files runs no CI;
  - tests set `auth.PasswordCost` to bcrypt's minimum cost in each package's `TestMain`; production keeps the default.
- **Why:** each job took about 4.5 minutes on the Raspberry Pi. Most of it was compiling the dependencies from scratch, which the two jobs did twice at the same time, and bcrypt at the default cost was about 90% of the web tests' CPU time.
- **Cost:** one CI status instead of two. A docs change gets no CI, which never checked docs anyway. Tests no longer run bcrypt at production cost; nothing depends on that.

## 28. Closed off-budget accounts can be deleted for good, from the command line (2026-12-16)

- **Decision:** `mwga delete-account <name>` previews; with `--yes` it writes a `VACUUM INTO` backup and deletes the account, its cards and its transactions in one database transaction. The other side of each transfer stays as a plain transaction paid to a payee named after the account. Spec: [delete-closed-account.md](specs/delete-closed-account.md).
- **Why:** old accounts (an Actual import's closed broker or savings accounts) clutter the database for good. Keeping the other sides means no other balance or budget figure changes.
- **Cost:** no undo but the backup file. No web button: it is rare, irreversible, and for whoever runs the server. A closed account imported from Actual can still hold money; the preview shows the amount instead of refusing.

## 29. A combined view of every on-budget account (2026-12-17)

- **Decision:** `/accounts/on-budget` lists every on-budget account's transactions with three checkbox filters in the URL (who, group, category; group and category add up), reusing the register's rows and inline editor. `Who` moves from `stats` to `ledger` so both can use it. Spec: [combined-view.md](specs/combined-view.md).
- **Why:** the owner wants to see across accounts by person and category without opening each account or the Budget page.
- **Cost:** two queries repeat the same filter clause (sqlc has no fragments). The id lists are JSON arrays read with `json_each`: `sqlc.slice` bound LIMIT and OFFSET swapped, and `LIMIT x, y` broke sqlc's parser. The first pushed URL in the app made `HX-Request-Type: full` requests (history restores) render whole pages, through `partial(r)`.

## 30. Several budgets in one instance (2026-12-17)

- **Decision:** a budget holds on-budget accounts and category groups, and through them categories, amounts, rollovers and transactions. Migration `00007` puts everything into a Default budget. Every user sees every budget; only the admin adds, renames, reorders, closes and reopens them, and budgets are closed, never deleted. Copy categories copies ticked groups and categories between budgets. Accounts don't move between budgets. The budget a page shows is remembered per browser. Spec: [multiple-budgets.md](specs/multiple-budgets.md).
- **Why:** the owner wants separate budgets (a household, a side business) on one instance, without losing anything that exists today.
- **Cost:**
  - group names went from unique to unique per budget, which needed a table rebuild in the migration, with deferred foreign keys;
  - the amounts table is now `budget_amounts`;
  - every budget call takes a budget id;
  - a transfer between two budgets takes a category on each side, entered from each side's register;
  - the budget picked is per browser, so a link opened on another device can show another budget (the Combined view names its budget in the URL).

## 31. Import an Actual budget into an empty mwga budget (2026-12-17)

- **Decision:** an Actual export can be imported into any empty open budget, from Settings > Budgets (admin) or `import-actual --budget`, next to existing data. Off-budget accounts and payees are shared; a payee whose name mwga already has is merged into it; an account name already used refuses the import. Spec: [import-actual-into-budget.md](specs/import-actual-into-budget.md).
- **Why:** with several budgets (decision 30), the owner can bring each Actual budget file into its own mwga budget.
- **Cost:**
  - Actual starts every budget file with the same category ids, so a group, category or payee whose id is taken gets a new id, and the import keeps a map from Actual's ids for the budget check. Only account and transaction ids tell that an export was imported before;
  - merging into a budget that already has data, and updating an earlier import from a newer export, are not supported: the target must be empty.

## 32. Reconcile per card, and a lock that holds (2026-12-17)

- **Decision:** Reconcile asks for each card's balance (or the account's without cards) and compares it with mwga, cleared or not. A match clears and locks every transaction of the account; one card off locks nothing. A locked transaction can't be edited, cleared or deleted until it is unlocked, by tapping its lock; the ledger and triggers enforce it. Spec: [phase-3.md](specs/phase-3.md).
- **Why:** the owner checks card apps and the bank, not statements with a cleared total, and wants a checked balance to stay checked. Actual only warns before editing a reconciled transaction.
- **Cost:**
  - reconciled transactions imported from Actual are now locked too;
  - a correction to an old locked transaction is two steps (unlock, edit);
  - there is no partial reconciliation or statement date: an account matches as a whole, up to now;
  - the triggers block deletes, so `delete-account` unlocks the account's rows first.

## 33. Rules run on the server, in list order (2026-12-17)

- **Decision:** rules rename the payee and set the category of new transactions from every entry point (the form, the Add page, the API, CSV imports), inside the database transaction that saves them. Renames run first, then the rest, each in list order; for each field the first rule that sets it wins; a category picked by hand always wins. Rules don't run on edits, transfers, starting balances or `import-actual`. Spec: [phase-3.md](specs/phase-3.md).
- **Why:** the Shortcuts send Wallet's merchant names ("CONTINENTE BATALHA 1234"); a rule turns them into one payee and a category without the phone choosing one. Actual runs rules on each device and ranks them by a specificity score with stages; an ordered list reads like mail filters and needs no explaining.
- **Cost:**
  - only two actions (payee, category) and three condition fields (payee, notes, account) for now;
  - no automatic category learning: Make a rule turns a transaction into a rule in one tap instead;
  - a rule's category belongs to one budget, and the rule sets nothing in other budgets' accounts;
  - payees, categories and accounts a rule uses can't be deleted without changing the rule first (accounts deleted with `delete-account` take their rules along).

## 34. Public on GitHub, mirrored from a private Gitea (2026-12-18)

- **Decision:**
  - Gitea stays where mwga is developed and released for the household, with CI on the Raspberry Pi; `mirror.yml` pushes `master`, and only `master`, to the public GitHub repository (by hand since decision 36; on every push before);
  - one set of workflows in `.github/workflows` runs on both: Gitea reads that folder because there is no `.gitea/workflows` (it uses the first of the two that exists, `WorkflowDirs` in Gitea's `modules/setting/actions.go`), and Gitea hands out its token as `secrets.GITHUB_TOKEN` too. Where the two differ, the workflow checks `GITHUB_SERVER_URL`: the race detector runs on GitHub only, the release picks `ghcr.io` or the Gitea registry, and the mirror runs on Gitea only;
  - each place releases on its own: images on `ghcr.io` and versions from v1.0.0 on GitHub, the Gitea registry on Gitea; Gitea's tags never go to GitHub;
  - private names (hosts, organization, accounts) live in Gitea Actions variables and secrets, never in the repository, and commits use the GitHub noreply address; the history was rewritten once, before publishing, to remove them.
- **Why:** open the code without opening the household's infrastructure, and keep the Pi's CI and the private registry.
- **Cost:**
  - a `.gitea/workflows` folder must never come back: Gitea would run it and ignore `.github/workflows`;
  - the workflows branch on the platform in a few places, so a change has to work on both;
  - Gitea's built-in push mirror can't be used: it pushes every tag and, in mirror mode, deletes tags that exist only on GitHub (`services/mirror/mirror_push.go`);
  - every commit on `master` ends up public, docs and messages included;
  - changes made on GitHub (a merged pull request) have to come into Gitea first, or the next mirror push is refused.

## 35. Docker's official actions build the release image (2026-12-18)

- **Decision:** the release builds and pushes the image with `docker/setup-buildx-action@v3`, `docker/login-action@v3` and `docker/build-push-action@v6`, on both GitHub and Gitea. The tag and the release stay one `curl` call to the releases API. `docker/metadata-action` isn't used: the workflow sets the two tags and four labels itself.
- **Why:** Docker maintains these actions, they replace the hand-written builder, login and build commands, and they work on Gitea's runner too (Gitea's own runner builds its images with `build-push-action`). No release action works on both: `softprops/action-gh-release` is GitHub's, `gitea-release-action` is Gitea's and lives on gitea.com, which the runner can't reach; the shared API call needs neither.
- **Cost:**
  - three third-party actions the release depends on, pinned by major version (by commit since decision 46);
  - `metadata-action` would read the repository through the platform's API, which Gitea may not answer like GitHub, so its labels are written by hand;
  - `build-push-action`'s build summary uses GitHub's artifact service, so it is switched off on Gitea.

## 36. The mirror to GitHub runs by hand (2026-12-21)

- **Decision:** `mirror.yml` starts only from the Actions tab (`workflow_dispatch`), no longer on every push. It always checks out and pushes `master`, whatever branch the run was started from, and fails when `MIRROR_REPO` or `MIRROR_TOKEN` is missing.
- **Why:** publishing becomes a deliberate step, separate from pushing to Gitea.
- **Cost:**
  - GitHub's `master` lags behind Gitea's until someone runs it, so a GitHub release needs a mirror run first;
  - GitHub's CI, the only one with the race detector, checks the code only after a mirror run.

## 37. Moving money between two cards is not a transaction (2026-12-21)

- **Decision:** **Move money** in Card Details takes an amount off one card and adds it to another card of the same account (`ledger.MoveBetweenCards`). It only changes the two stored balances; nothing appears in the register.
- **Why:** the owner had to work out and type both balances by hand. The account's balance doesn't change, so a transaction would have an amount of zero or need two rows that cancel out, and would clutter the register and the budget.
- **Cost:**
  - no history: a wrong move is undone by moving the amount back;
  - unlike Edit balances, sending the same form twice moves the amount twice. The button is disabled while a move is being saved.

## 38. The server adds interest by itself, in mwga's first background job (2026-12-21)

- **Decision:** an account can be marked as earning interest, with its TANB, withholding tax, days in the year (365 or 360) and a daily or monthly schedule. `serve` adds the net interest as an ordinary transaction, at start and every day at 05:00. How far it has counted is stored (`interest.counted_through`, `unpaid`), not worked out from the transactions. The withholding tax has no default. Spec: [interest-accounts.md](specs/interest-accounts.md).
- **Why:**
  - the owner wants the balance to follow the bank without typing the interest;
  - a job in the server needs no cron or second container, and nobody has to open the app for a balance to be right, the Shortcuts and the API included. Adding it on page views would make reading a page write to the database;
  - stored progress lets interest transactions be edited, deleted or locked like any other and still never be paid twice;
  - the tax depends on the person (mainland, islands, exemptions), so a prefilled rate would be wrong for some without them noticing.
- **Cost:**
  - an exception to "nothing derived is stored", like the card balances: transactions added late to days already paid don't change their interest;
  - banks round in their own ways, so the total can be off by cents; Reconcile shows it, and editing the latest interest transaction fixes it;
  - `serve` now has a goroutine to stop before the database closes, and "today" depends on `TZ` being set;
  - one rate per account: no balance tiers and no promotional rates that end by themselves.

## 39. Savings categories count as saved on the Statistics page only (2026-12-23)

- **Decision:** an expense category can be marked as savings (`categories.savings`). The Statistics page counts its money as saved, not spent: Saved stays Income - Spent, and the Sankey draws the savings categories and Left over under Saved. The Budget page ignores the flag. From savings is renamed From earlier months. Spec: [savings-categories.md](specs/savings-categories.md).
- **Why:**
  - money moved to a vacation fund or an investment account is kept, not spent, and the owner wants the statistics to say so;
  - the Budget page is a port of Actual's tracking budget, where every expense category spends; changing it would break the `0 mismatches` check against real exports;
  - with savings categories, "From savings -> Saved" would read as savings moving into savings; the money is what the accounts already held.
- **Cost:**
  - the Statistics page's Spent and the Budget page's spent differ by the savings categories;
  - one flag per category, not per group: a savings group means ticking each of its categories.

## 40. Each rule belongs to one budget, or to Off budget (2026-12-23)

- **Decision:** `rules.budget_id` names a budget, or NULL for the Off budget list; a rule runs only on its list's accounts, and only uses that list's categories, accounts and cards. Rules gain a category condition and a card action. A rule moves between lists with Copy or Move, which carry what has the same meaning there (texts, the payee, categories by name) and leave the rest behind. Spec: [rules-per-budget.md](specs/rules-per-budget.md).
- **Why:**
  - a category condition or a card action only makes sense in one place: categories belong to a budget and cards to an account;
  - before, a rule ran everywhere and quietly did nothing where its category didn't fit; tying it to a list makes the editor show only what can work, and the database refuse the rest;
  - an Off budget list keeps rules for off-budget accounts (payee renames, cards) instead of leaving them in some budget.
- **Cost:**
  - a payee rename wanted in every budget is one rule per list; Copy makes the extra ones;
  - the migration has to guess the list of each existing rule from where it acted (the account condition, the category, else the first open budget), and drops the parts that never acted there.

## 41. A rule's transfer links the other leg when it is already there (2026-12-23)

- **Decision:** a rule can make a new transaction a transfer to any open account. The other account's one transaction on the same date with the opposite amount, not a transfer, starting balance or locked, becomes the other leg; with none, a new leg is created; with several, or a locked one, the rule makes no transfer. Apply to existing never makes transfers. The column comes in migration `00013`, since `00012` had already run on a development database. Spec: [rule-transfers.md](specs/rule-transfers.md).
- **Why:**
  - both accounts' statements often reach mwga (two CSV imports, the Shortcut on one side): linking the one already there keeps each movement once, which is what mwga exists for;
  - when the match is unclear or locked, a second copy would be the worse mistake, so the rule steps back and the transaction stays as typed;
  - turning old transactions into transfers would create or link legs across months of history in one click; new transactions only keeps that out of Apply's preview.
- **Cost:**
  - a bank transfer that lands a day later on the other side matches neither the link nor the CSV import's same-date check: it needs linking by hand;
  - two equal transfers on the same day to an account that already has both make no transfer.

## 42. CI fails on known Go vulnerabilities in code mwga calls (2026-12-23)

- **Decision:** `mise run vulncheck` runs govulncheck, pinned in `mise.toml`, as a CI step next to lint. It fails only when an advisory affects code mwga calls, the standard library included; advisories in modules or packages mwga doesn't reach are printed and pass.
- **Why:**
  - the Go 1.27.4 pin went unnoticed with four reachable standard library advisories, fixed in 1.27.5;
  - mwga serves the internet through a proxy, and most of those advisories are request-parsing DoS.
- **Cost:**
  - CI can turn red on a commit that changed nothing, when an advisory is published; the fix is a bump of Go (`mise.toml`, `go.mod` and the `Dockerfile` together) or of the module;
  - each CI run fetches the advisory database from vuln.go.dev, and builds govulncheck from source (`go install`), since jobs start with no tool cache.

## 43. Every request body has a size limit, and every request a read timeout (2026-12-23)

- **Decision:** a middleware on the whole router caps request bodies at 1 MB, or at 64 MB on routes ending in `/import`, whose handlers keep their own limits within that. The server reads a whole request, body included, within 5 minutes (`ReadTimeout`) and drops idle connections after 2 (`IdleTimeout`). There is no `WriteTimeout`. A request's headers may take 64 KB (`MaxHeaderBytes`), not Go's default of 1 MB.
- **Why:**
  - Go parses a `multipart/form-data` body on any `FormValue` call and writes file parts past 32 MB to the temp directory without an upper bound. Only the import handlers had a limit, so a request to `/login`, which needs no session, could fill the disk;
  - without `ReadTimeout`, a client sending a body a few bytes at a time held its connection, and those temp files, for as long as it liked;
  - forms are a few KB; the largest bodies are the two imports.
- **Cost:**
  - a route that ends in `/import` gets the larger cap by its name: a new upload route must end in `/import` or raise the cap itself;
  - an export that takes more than 5 minutes to upload fails; on a slow link, copy it onto the server and use `mwga import-actual`;
  - without `WriteTimeout`, a client that stops reading a large response keeps its connection open; a `WriteTimeout` would also cut off a long Actual import while it runs.

## 44. Failed logins slow down per username, and password checks share a few slots (2026-12-23)

- **Decision:** a username gets 5 failed logins in a row, then waits 1 minute before the next try, doubling with each further failure up to 1 hour. Every name counts, known or not, matched in any letter case; a success clears the count, and failures are forgotten 15 minutes after the wait ends. Each try counts before its password check. The counts live in server memory (`auth.throttle`). At most half the CPUs (at least one) check passwords for logins at once; a login past that gets 503 at once. There is no limit per IP. The current password asked for again (Change password, a new API token) is counted the same way per signed-in user, apart from failed logins, and takes a slot too (`auth.confirmPassword`).
- **Why:**
  - online guessing had no bound, and passwords have no minimum length;
  - each try costs a bcrypt check, so a flood of logins could take every CPU;
  - per username needs no client IP: behind the proxy that means trusting `X-Forwarded-For`, which anyone reaching mwga's port directly can forge;
  - counting unknown names too, and making the right password wait as well, keeps a wait from telling whether a user exists or a guess was right;
  - counting before the check stops parallel guesses from slipping past the count.
- **Cost:**
  - someone who knows a username can keep it waiting, so it can't sign in on a new device; devices already signed in and API tokens keep working, and restarting mwga clears every count (`docs/operations.md`);
  - a restart also gives a guesser 5 fresh tries;
  - during a flood, real logins can get "Too many logins at once";
  - memory grows with the names tried in about the last 75 minutes, bounded by how fast the password check slots run. A name is kept as a hash, so a 1 MB username costs what a short one does.

## 45. A transaction id from a client must be a UUID, and the database keeps ids URL-safe (2026-12-23)

- **Decision:** `ledger.CreateTransaction` refuses a client-supplied id that isn't a UUID (422, field `id`) and stores the UUID in canonical form, for the web form and the API alike. Triggers (migration `00014`) refuse a transaction id, on insert or on a change of id, that is empty, longer than 64 or holds anything but letters, digits, `-` and `_`. The Actual import, which keeps the export's ids, refuses an export with such an id on any row it writes (`dataset.checkIDs`), and migration `00015` puts the same triggers on accounts, category groups, categories and payees.
- **Why:**
  - the web form took any text as the id, and templates build URLs and selectors from it (`hx-post="/transactions/<id>/cleared"`, `hx-target="#tx-<id>"`). A member could store the id `../people/2/deactivate?x=`; when the admin tapped that row, their browser sent a same-origin `POST /people/2/deactivate`, which cross-origin protection allows;
  - the API already checked for a UUID; one check in the ledger covers both;
  - the trigger checks only what URL safety needs, not the UUID shape, since imports keep Actual's ids and the importer's tests use short ones like `t1`.
- **Cost:**
  - a Shortcut or script that sent a non-UUID id now gets 422 instead of a stored transaction;
  - an export made by hand with other ids is refused; Actual's own ids are UUIDs;
  - rows stored before migration `00014` (or `00015`, for the other tables) are not checked. To look for a bad one: `SELECT id FROM transactions WHERE id = '' OR length(id) > 64 OR id GLOB '*[^0-9A-Za-z_-]*'`.

## 46. CI downloads only pinned, checked code (2026-12-23)

- **Decision:**
  - CI installs mise as a pinned release binary, checked against the SHA-256 from that release's `SHASUMS256.txt`, instead of piping `https://mise.run` into `sh`;
  - `mise.lock` holds the URL and checksum of every tool in `mise.toml` for linux-x64, linux-arm64 and macos-arm64 (`lockfile_platforms`), and CI installs with `MISE_LOCKED=1`, so a tool that isn't locked, or doesn't match, fails the step. govulncheck, built from source, is checked by Go's module checksums instead;
  - every action is pinned to a full commit SHA, with its version in a comment; still the short form decision 35 needs;
  - every checkout sets `persist-credentials: false`: no workflow pushes with the job token, and later steps no longer find it in `.git/config`.
- **Why:**
  - on Gitea, jobs run as root with the Docker socket mounted, so whatever a step downloads can take over the Raspberry Pi and reach the home network. An unpinned install script, a tool archive or a moved action tag were each a way in;
  - the release job holds `contents: write`, `packages: write` and the registry token;
  - a tag can be moved to other code; a commit can't.
- **Cost:**
  - bumping mise, a tool or an action takes a lookup and a commit (`docs/operations.md`, "Bump mise, a tool or an action");
  - pinned actions don't pick up fixes by themselves.

## 47. A chosen password is 12 characters to 72 bytes, with no other rules (2026-12-23)

- **Decision:**
  - `create-user` and Change password refuse a password shorter than 12 characters or longer than 72 bytes (`auth.checkPassword`). No rules on letters, digits or symbols, and no expiry;
  - passwords already stored are never checked, so older, shorter ones keep logging in until their owner changes them;
  - generated passwords (adding a user, resetting one) are 16 random characters and pass the rule.
- **Why:**
  - mwga is reachable from the internet for phones, and the login throttle (decision 44) only slows guessing per username; length is what makes guessing slow;
  - bcrypt refuses more than 72 bytes, which showed up as a 500 on Change password;
  - composition rules and expiry push people to predictable passwords (NIST SP 800-63B).
- **Cost:**
  - 72 bytes is fewer characters with accented letters or emoji; the message says so;
  - NIST SP 800-63B-4 asks for 15 characters when the password is the only factor, as here; 12 is a household compromise.

## 48. The log is JSON in the OpenTelemetry log data model's shape, from the standard library (2026-12-23)

- **Decision:**
  - `mwga serve` logs one JSON object a line to standard error, with the data model's fields: `timestamp`, `severity_text`, `severity_number`, `body`, `attributes` and `resource` (`service.name`, `service.version`). `internal/logs` is a `slog.Handler`, checked with `testing/slogtest`; net/http's error log goes through it too;
  - attribute keys are OpenTelemetry semantic convention names (`user.name`, `network.peer.address`, `url.path`, `exception.message`), and mwga's own start with `mwga.`;
  - an OpenTelemetry Collector reads it with the `filelog` receiver (`docs/operations.md`, "Send it to an OpenTelemetry Collector").
- **Why:**
  - any OpenTelemetry pipeline takes it in without a mwga-specific parser, and `docker logs` still reads as text;
  - the OpenTelemetry Go SDK with an OTLP exporter would add several modules for one household's log, and a network dependency at startup.
- **Cost:**
  - no OTLP export: a collector has to read the container's log files;
  - no trace or span ids, since mwga has no tracing;
  - JSON numbers reach the collector as doubles.

## 49. Images are pinned by digest, and carry provenance and an SBOM (2026-12-24)

- **Decision:**
  - the Dockerfile's `golang` base image and its `# syntax=docker/dockerfile:1` frontend, and the BuildKit builder and the SBOM scanner the release uses, are pinned by the digest of their multi-platform index, after the tag;
  - `release.yml` adds `provenance: mode=max` and an SBOM (`sbom:` with the pinned `docker/buildkit-syft-scanner`) to the image index, and runs only from `master`;
  - `mirror.yml` reads the repository only (`permissions: contents: read`) and sends `MIRROR_TOKEN` in an `Authorization` header set through `GIT_CONFIG_*` variables, not in the push URL.
- **Why:**
  - a tag can be moved to another image, like an action's (decision 46); BuildKit pulls the frontend and the scanner on the release runner, and the builder itself is a privileged container there;
  - provenance says which commit, base image and build arguments made an image, and the SBOM lists the Go modules in it, so a vulnerability report can be checked against a released image;
  - a release from another branch would publish code CI never checked on `master`;
  - a token in a URL can show up in git's messages, and a token on a command line in the process list.
- **Cost:**
  - Go's version is in four places, the digest among them (`docs/operations.md`, "Bump mise, a tool or an action");
  - provenance in `mode=max` records the git remote of the build: on Gitea, the private host, in an image that stays on that host;
  - each image index holds an attestation manifest (`unknown/unknown`) next to the two platforms.

## 51. The Add page fills its form from the URL (2026-12-25)

- **Decision:**
  - `GET /transactions/new` takes `id`, `amount`, `payee`, `date` and `cleared=0` in the query, next to `account`, and fills the form with them; anything that doesn't fit falls back to the default;
  - Add with an id that is already saved says "Already added", with the saved amount and account, instead of "Added".
- **Why:**
  - the Android app (its own repository) turns a card payment notification into a link to this page: the server's own form, pickers, validation and rules do the rest, and the phone needs no API token;
  - the link carries the prompt's id, so tapping it twice, or going Back and adding again, saves one transaction, and says so.
- **Cost:**
  - any link can fill the form, though nothing is saved until the user presses Add and the values are in plain view;
  - a link with the id of another transaction answers "Already added" with that transaction's amount and account, which tells a signed-in user nothing they couldn't already see.

## 52. The offline page is styled from a cached stylesheet, and Retry reloads the failed address (2026-12-25)

- **Decision:**
  - the offline page's styles move from an inline `<style>` to `static/offline.css`; the service worker caches both files and answers requests for the stylesheet from its cache;
  - Retry is `<a href="">`, which loads the address that failed, query included;
  - the cache is renamed `mwga-v2`, so installed workers update.
- **Why:**
  - the `Content-Security-Policy` (`default-src 'self'`) blocks inline styles, so the page showed unstyled; a hash for the inline style would tie the header of every page to one file's bytes;
  - the Android app's payment prompt opens a filled-in Add page URL (decision 51) and is gone once tapped; a Retry to `/` lost that form;
  - a browser replaces an installed worker only when `sw.js` changes.
- **Cost:**
  - a second cached file, still nothing but the offline page's own: decision 1 holds;
  - Retry after a failed form post (not an htmx one) loads its address as a GET, so what was typed is lost.
