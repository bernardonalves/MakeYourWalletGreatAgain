# AGENTS.md

mwga is a self-hosted, **server-first** budgeting app that replaces Actual Budget for one household. Every write is a server request with one source of truth. Judge every change by that: a design that adds client-side storage, sync or an offline write queue brings back the bug mwga exists to remove.

## Read before you work

- [docs/architecture.md](docs/architecture.md): **before changing code.** Packages, data-model invariants, domain rules, the htmx edit-in-place flow, the glossary.
- [docs/decisions.md](docs/decisions.md): **before reversing a choice or adding a dependency.** Record every new choice there as a numbered entry.
- [docs/operations.md](docs/operations.md): **when CI fails, or for releasing, deploying or backups.**
- [docs/research/actual-budget-features.md](docs/research/actual-budget-features.md): **before porting a feature from Actual.** How Actual does it, with links to its source.
- [docs/specs/](docs/specs/): the original phase specs. Where they and `architecture.md` disagree, `architecture.md` and the code win.

Status: phases 1 (ledger, API, importer) and 2 (tracking budget), cards ([docs/specs/cards.md](docs/specs/cards.md)) the Actual CSV import ([docs/specs/actual-csv-import.md](docs/specs/actual-csv-import.md)), who / added by with per-user API tokens ([docs/specs/added-by-and-who.md](docs/specs/added-by-and-who.md)), statistics ([docs/specs/statistics.md](docs/specs/statistics.md)), the screenshot shortcut ([docs/specs/shortcut-screenshot.md](docs/specs/shortcut-screenshot.md)), API tokens in the web app ([docs/specs/api-tokens-in-web.md](docs/specs/api-tokens-in-web.md)) deleting closed off-budget accounts ([docs/specs/delete-closed-account.md](docs/specs/delete-closed-account.md)) the combined view ([docs/specs/combined-view.md](docs/specs/combined-view.md)) multiple budgets ([docs/specs/multiple-budgets.md](docs/specs/multiple-budgets.md)) and importing an Actual budget into one of them ([docs/specs/import-actual-into-budget.md](docs/specs/import-actual-into-budget.md)) interest accounts ([docs/specs/interest-accounts.md](docs/specs/interest-accounts.md)) and savings categories ([docs/specs/savings-categories.md](docs/specs/savings-categories.md)) are built. Phase 3 ([docs/specs/phase-3.md](docs/specs/phase-3.md)), reconciliation and rules, is built, with rules per budget ([docs/specs/rules-per-budget.md](docs/specs/rules-per-budget.md)) and rule transfers ([docs/specs/rule-transfers.md](docs/specs/rule-transfers.md)). The offline page's fix ([docs/specs/offline-page.md](docs/specs/offline-page.md)) is built. Next, per the phase 1 plan, is phase 4: reports and phone polish.

## Workflow

1. Run tools through mise at the versions pinned in `mise.toml`: `mise run <task>` (`mise tasks` lists them) or `mise exec -- <tool>`. After changing a tool's version, run `mise lock` and commit `mise.lock` with it; CI refuses tools that aren't in it.
2. After editing `internal/db/queries/`, `internal/db/migrations/`, a `.templ` file or `internal/web/app.css`, run `mise run generate ::: css` (the `:::` runs both tasks), and commit the generated files with the change.
3. Done means these four pass, the same checks CI runs:
   - `mise run lint`
   - `mise run vulncheck`
   - `mise run check-generated`
   - `mise run coverage` (70% minimum)

   Also run `mise run test-race` when you touch goroutines or shared state; only GitHub's CI runs it.
4. **`master` goes public:** the Mirror workflow, run by hand, copies it to GitHub with every commit since the last run (decisions 34 and 36). Commits must not name private hosts, organizations or accounts, or carry personal data; those live in Gitea's Actions variables and secrets.
5. Work on a branch and commit at each working step. Commit subjects are imperative sentences ("Add X", "Shortcut: leave card payments uncleared"). `master` is the main branch. Push only when the owner asks.

## Code rules

- **Writes** go through a `ledger` or `budget` method, one database transaction each. Handlers parse the request, call the method and render.
- **Schema changes** are a new goose migration in `internal/db/migrations`. Treat applied migrations as frozen. Back each invariant in the database too (`CHECK`, triggers, `UNIQUE`), the way migration `00003` enforces "off-budget transactions have no category".
- **Card balances** are stored, not derived. Any code that inserts, updates or deletes transactions moves the affected cards with `moveCard` in the same database transaction ([decision 19](docs/decisions.md)).
- **Money** is `int64` cents. Parse user input with `ledger.ParseAmount`. Render with `views` helpers inside `class="money"`, so privacy mode blurs it.
- **IDs** come from `ledger.NewID` (UUIDv7). Creates accept a client-supplied id and treat an existing id as success. That is how retries stay duplicate-free.
- **htmx is version 4** (vendored 4.0.2): attribute inheritance is explicit, and 4xx responses swap. Validation errors return 422 with the re-rendered form. Check htmx 4 docs, since htmx 2 examples behave differently.
- **CSP is `default-src 'self'`**: behaviour goes in `internal/web/static/app.js`, styling in Tailwind classes inside `internal/web/views`, the only folder Tailwind scans.
- **Budget math** is a port of Actual's tracking budget. After changing it, an `import-actual` of a real export must still print `0 mismatches`.
- **Tests** live next to their package. `db.OpenTest(t)` gives a fresh migrated database.

## CI

One set of workflows in `.github/workflows` (`ci.yml`, `release.yml`, `mirror.yml`) runs on both the private Gitea and GitHub (decision 34). Never add a `.gitea/workflows` folder: Gitea would run it instead.
- **Contexts:** use `github.*` and `secrets.GITHUB_TOKEN`, which Gitea provides too. Private names come from `vars` and `secrets`, set only in Gitea.
- **Differences:** a step that must differ checks `GITHUB_SERVER_URL` (`https://github.com` on GitHub). `test-race` runs on GitHub only, and `mirror.yml` on Gitea only, by hand.
- **Gitea's runner** is an arm64 Raspberry Pi with network and kernel limits, listed in `docs/operations.md`.
- **Steps:** the only actions are the short-form `actions/checkout` and, in the release, Docker's official `docker/setup-buildx-action`, `docker/login-action` and `docker/build-push-action` (decision 35), each pinned to a full commit SHA with its version in a comment, and every checkout with `persist-credentials: false` (decision 46). Images (the Dockerfile's `FROM` and `# syntax` lines, the release's BuildKit builder and SBOM scanner) are pinned by digest (decision 49). Every other step is shell plus mise tasks, including the release itself, one call to the releases API that both places share. `docs/operations.md` says how to bump mise, a tool or an action.

## Voice and look

- **Name:** "mwga", in full **"Make ur Wallet Great Again"**, always spelled "ur".
- **Parody voice:** the README, the login taglines and a few labels ("Embezzle", "Bestow") are written in a Trump-parody voice, and the logo is an AI-generated caricature. Keep the README's parody disclaimers: its top and bottom lines and the "License and disclaimers" section, which deploying or using mwga accepts.
- **Plain text:** code, comments, `docs/` and commit messages are plain technical English.
- **Colours:** primary UI uses the `navy` palette (base `#1F2638`). Red and green mark money out and money in.
- **Characters:** plain ASCII punctuation in code and docs: hyphens and straight quotes.
