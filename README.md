<p align="center">
  <img src="assets/mwga.png" alt="mwga logo" width="380">
</p>

<h1 align="center">mwga</h1>

<p align="center"><b>Make ur Wallet Great Again.</b> It's huge. Really huge.</p>

<p align="center"><sub>A parody. mwga is not affiliated with, endorsed by, or connected to Donald J. Trump or any campaign. The logo is an AI-generated caricature, and every quote is made up.</sub></p>

Folks, this is mwga. The greatest budgeting app in the history of budgeting apps, maybe ever. Self-hosted, server-first, and it replaces Actual Budget. Many people are saying it. Very smart people.

Specs, beautiful specs, one for every feature: [docs/specs](docs/specs/).

## Why mwga? We had a sync problem. A total disaster.

The old app did "local-first" sync. Every phone, every laptop, its own copy. And what happened? Duplicate transactions. Deleted transactions. Very unfair to your wallet. Sad!

So we did something nobody thought was possible. One server. A very strong server, the strongest. Every change goes straight to it. No sync, no merging, no duplicates. Zero. Press Save twice? One transaction. Believe me.

## Tremendous features

- **Accounts:** on budget, off budget, transfers between them, cleared flags. Off-budget accounts don't get categories. The database refuses. Strong database.
- **Rules:** "payee contains continente" becomes payee Continente, category Groceries, on every new transaction: the form, the Shortcuts, CSV imports. "Category is Electricity" can set the payee and the card too, and "payee contains poupanca" can make it a transfer to Savings, linking the other side when it's already there. Each budget has its own rules, and so do off-budget accounts; copy or move them between lists. Make one from any transaction in one tap. They never touch a category or card you picked. Tremendous rules, everybody follows them.
- **Reconcile:** type what each card's app (or the bank) shows. If mwga agrees, every transaction gets cleared and locked, and a locked transaction stays exactly as it was until you unlock it. Nobody can touch it. Not even you. Very secure, the most secure.
- **Your household, your people:** the main account adds everyone else, with a password that shows up once, and can reset it, rename them or switch them off. Say who every transaction was for, or Shared. And mwga remembers who typed it in, even when it came from the Shortcut. Total transparency.
- **Cards:** every account can have its cards, and every card has its balance. Pay with a card and its balance goes down, all by itself. Move money from one card to another, and mwga does the math. The best math. If the cards don't add up to the account, mwga tells you to look for the missing transaction. Nothing gets past us.
- **Interest:** tell mwga what the account pays (TANB) and what the tax man takes, daily or monthly, and every morning at 05:00 it adds the interest by itself. Server was off? It catches up. Never pays a day twice. Your money makes money, and you do nothing. The best kind of nothing.
- **Several budgets:** a household budget, a side-business budget, as many as you like, each with its own accounts and categories. Copy categories from one to another with a few ticks. Everything you have today lands in Default. Nobody has ever seen budgets like these.
- **Combined view:** every transaction of a budget in one list, from all its accounts. Tick any mix of people, whole groups and single categories (uncategorized too), and see the total. Edit right there. Incredible.
- **Statistics:** every month as a beautiful Sankey. Income flows into your groups, your groups into categories, and what's left is Saved. Mark a category as savings, and its money goes to Saved too, where it belongs. Look at everyone, at shared money, or at one person. Many people are saying it's the most beautiful chart they've ever seen.
- **Tracking budget:** budgeted, spent and balance for every category, every month. Rollover that actually rolls over, not like the other guys, where it quietly stopped after a year. Don't want to budget? Turn it off and just see what you spend in every category. Your choice. Total freedom.
- **Edit everything in place:** tap a transaction, a budget amount, a category, and change it right there. No running around between pages. Very efficient.
- **Import from Actual:** brings over accounts, categories, payees, transactions, budgets and rollovers, then checks every balance and every budget month against Actual. It has to say "0 mismatches". Got more than one Actual budget? Make a budget in mwga for each and import them one by one, from Settings > Budgets. Perfect import, totally perfect.
- **One account at a time, from Actual's CSV:** export an account from its menu in Actual, then pick the file on the New account page, or in an account's settings to add what's new. Already there? Skipped. No duplicates. We don't do duplicates.
- **On your iPhone:** install it from Safari's "Add to Home Screen". Bottom tabs: Accounts, Budget, Home, Add, Statistics. Settings is a button on Home. Home is the logo and one of the great quotes, a different one every time. Beautiful.
- **Apple Shortcuts:** a JSON API with tokens, which everyone makes for themselves in Settings, no server access needed. Add a transaction without even opening the app. Tap your card, pick the account and the category (or let the rules decide), done: [here's how](docs/iphone-shortcut.md). Trigger running late? Screenshot the payment in Wallet and share it; the shortcut reads the amount, the store and the date right off the picture. Incredible.
- **Embezzle and Bestow:** one tap blurs every amount on the screen. For when people are looking at your phone. And they are always looking, believe me. Bestow brings them back.
- **Light and Dark:** both very beautiful, and it follows your phone until you choose.

## Develop, for the very smart people

```sh
mise install                 # Go, sqlc, templ, Tailwind CLI, golangci-lint at pinned versions
mise run test
MWGA_DEV=1 mise run run      # http://127.0.0.1:8080, MWGA_DEV=1 allows login over plain http
```

`mise run generate` regenerates the sqlc and templ code, `mise run css` rebuilds Tailwind. Both outputs are committed. We keep everything. Nothing gets lost.

The same checks CI runs. You can run them yourself, nobody has to tell you:

| Task | What it does |
|---|---|
| `mise run lint` | golangci-lint (`.golangci.yml`): vet, staticcheck, errcheck, gofmt and more. Very strict |
| `mise run vulncheck` | govulncheck: known Go vulnerabilities in the code mwga calls, standard library included. Nothing gets in |
| `mise run check-generated` | Regenerates the code and the CSS, fails if any committed file changes |
| `mise run coverage` | Tests, fails below `COVERAGE_MIN` (70%) of hand-written code |
| `mise run test-race` | Tests with the race detector. GitHub's CI runs it; the Raspberry Pi runner's kernel can't. Sad! |

Before you touch the code, read [AGENTS.md](AGENTS.md). It has the rules, and it points to the architecture, the decisions and the operations runbook in `docs/`. Tremendous documentation. People say it's the best documentation they've ever seen.

## Run with Docker. A beautiful, tiny image

Built from scratch. Literally `FROM scratch`. No operating system, no shell, nothing to attack. Just the binary, with the time zones baked right in. About 6 megabytes. People can't believe how small it is. Data lives in `/data`.

```sh
docker run -d --name mwga -p 127.0.0.1:8080:8080 -v mwga-data:/data ghcr.io/bernardonalves/mwga:latest
docker exec -it mwga /mwga create-user <username>
docker exec mwga /mwga create-token <username> iphone-shortcuts   # optional: users can also make their own in Settings > API tokens
docker exec mwga /mwga rename-user <old> <new>                     # any user, the admin included
docker exec mwga /mwga delete-account <name>                       # a closed off-budget account, for good: see docs/operations.md

# Optional, into an empty database (or add --budget <name> for an empty budget); it must end with "0 mismatches":
docker cp actual-export.zip mwga:/data/actual-export.zip
docker exec mwga /mwga import-actual /data/actual-export.zip
```

Rather build it yourself? `docker build -t mwga .` and run `mwga` instead of the `ghcr.io` name. Same tiny image.

Put it behind a TLS proxy that forwards the `Host` header. The port above listens on `127.0.0.1` only, for a proxy on the same host; a proxy in another container shares a Docker network with mwga instead, and nothing publishes the port. Plain http on your network sends API tokens in the clear. Very bad! mwga sends HSTS, so browsers stick to https once they've seen it. Set `TZ` (for example `-e TZ=Europe/Lisbon`) so "today", the current budget month and the 05:00 interest run are on your time, not somebody else's.

## Run the binary

```sh
mise exec -- go build -o mwga ./cmd/mwga     # cross-compile with GOOS=linux GOARCH=amd64 (pure Go, no C compiler)
./mwga create-user <username>
./mwga import-actual <actual-export.zip>   # an empty database; --budget <name> for an empty budget
./mwga serve
```

Environment: `MWGA_DB` (default `./mwga.db`), `MWGA_ADDR` (default `127.0.0.1:8080`; the image uses `0.0.0.0:8080`), `MWGA_DEV=1` for plain-http development.

## CI and releases, the best actions

mwga lives in two places. A private Gitea, where it's developed and released for one household, and this public GitHub repository, which gets `master` from Gitea when it's ready to be seen. The same workflows in `.github/workflows` run on both. One set, two places. Nobody thought it was possible:

- `ci.yml` lints, checks the generated files and runs the tests on every push to `master` and every pull request, except the ones that only touch docs. GitHub runs the race detector too.
- `release.yml` runs when you say so: Actions tab, "Release", enter a version like `v1.0.0`. It pushes the image for linux/amd64 and linux/arm64 (`ghcr.io/<owner>/mwga` on GitHub, the Gitea registry on Gitea), then creates the tag and the release. Lint and tests already ran on the push, so it doesn't do them twice. A beautiful release.
- `mirror.yml` runs on Gitea only, when you say so, and pushes `master` to GitHub.

Setup, one time: on GitHub, nothing but making the package public after the first release; on Gitea, a few Actions variables and secrets. Both are in [docs/operations.md](docs/operations.md). Pull requests are welcome here; they land through Gitea, so the mirror keeps working.

## License and disclaimers

The code is [MIT](LICENSE). The logo and the app icons (`assets/mwga.png`, `internal/web/static/*.png`) are an AI-generated parody caricature of a public figure, there only as mwga's look: the license covers the code and grants no rights in anyone's name or likeness.

By deploying or using mwga, you confirm that you have read and accept these disclaimers:

- **Parody:** mwga, its name, logo, taglines and labels are parody. It is not affiliated with, endorsed by, or connected to Donald J. Trump or any campaign, and every quote is made up.
- **No warranty:** mwga is provided as is, without warranty of any kind, as the [MIT license](LICENSE) says.
- **Not financial advice:** mwga records and adds up what you enter. Nothing it shows is financial, tax or legal advice.
- **Your instance, your data:** whoever deploys mwga runs it, secures it and backs up its data. The authors never see that data and aren't responsible for it.

---

<sub>Parody. Not affiliated with, endorsed by, or ever said by Donald J. Trump.</sub>
