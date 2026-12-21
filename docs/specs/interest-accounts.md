# Interest accounts

Goal: any account can be marked as earning interest. You enter its yearly rate (TANB), its withholding tax and whether it pays daily or monthly. mwga works out the interest and adds the transaction by itself.

Out of scope:
- Balance tiers (one rate up to an amount, another above it) and promotional rates that end on a date.
- Term deposits, loans and interest charged on a negative balance.
- Reports of gross interest and tax withheld.
- Interest for time before the account was marked (except the current month, see Turning it on).
- Recalculating interest that was already added.

## Done when

1. Account Settings has an **Interest** section with a switch, the schedule, TANB %, withholding tax % and the days in the bank's year. An account with it on shows its rate and schedule under its name.
2. An account paying daily gets one transaction per day, dated the day the bank pays it (the day after); an account paying monthly gets one per month, dated the last day of the month.
3. If the server was off, the missing transactions are added when it starts again, with their right dates and none twice.
4. Deleting or editing an interest transaction sticks: mwga never adds it again or changes it back.
5. Turning the switch off stops new transactions and keeps the ones already there, and the values typed.
6. When the 05:00 run was missed or failed, the Interest section says so and has a button that adds what is missing.
7. `mise run lint`, `mise run check-generated`, `mise run coverage` and `mise run test-race` pass.

## How the interest is worked out

For each day, from the account's balance at the end of that day (every transaction dated up to it, cleared or not):

```
net interest of the day = balance x TANB / days in the year x (1 - withholding tax)
```

- **Example:** 10,000.00 at 2.5% TANB with 28% tax and a 365-day year earns 0.4932 a day after tax: 0.49 on most days, 0.50 on some. A 31-day month pays 15.28 and carries 0.77 of a cent into the next (before compounding).
- **Fractions of a cent** are kept and added to the next payment, so small balances still earn. A day that doesn't reach a whole cent adds no transaction.
- **Compounding:** interest already added is part of the balance, so it earns too.
- **Zero or negative balance:** that day earns nothing.
- **Days in the year:** 365 or 360, set per account, because banks differ. Banco de Portugal's [FAQ on interest](https://clientebancario.bportugal.pt/en/interest-rates) cites Actual/360, while Revolut's [Portuguese example](https://help.revolut.com/en-PT/help/app-features/savings-vaults/interest-and-tax-calculation-example/) divides by 365. (Both from search excerpts: the pages refuse automated reading.) The form starts on 365.

mwga's figure can differ from the bank's by a few cents, because each bank rounds in its own way. When Reconcile is off by cents, edit the latest interest transaction to match.

## Decisions

| Topic | Decision | Why |
|---|---|---|
| Monthly | Every day of the month counts with its own balance; one transaction pays them all | Money that was there for half the month earns half. Using only the last day's balance would be wrong after any large move |
| One transaction | The net amount, after tax | It is what reaches the account, so the balance matches the bank |
| Date | Daily: the day after the one that earned it, when the bank pays it (the owner's credits it around 02:00). Monthly: the last day of the month. Added by the first run after the day or month ends, normally at 05:00 the next morning | Daily rows line up with the bank's. Monthly interest counts in the budget month that earned it |
| Cleared | Not cleared | The bank hasn't confirmed it. Reconcile clears it with the rest |
| Payee, notes | Payee `Interest`; notes such as `TANB 2.5%, tax 28%` | No amounts in the notes: privacy mode can't blur them there |
| Category | Optional, on on-budget accounts only. Without one, the household's rules apply (`payee is Interest -> category ...`) | Same as any new transaction: a picked category wins over a rule |
| Card | Optional, shown only when the account has cards | Without a card, every payment would make the cards stop adding up |
| Who, added by | Shared, and added by nobody | No user added it |
| Withholding tax | No default: it has to be typed, and 0 is allowed | It depends on the person: the mainland, the islands and exemptions all differ. A prefilled rate would be wrong for some without them noticing |
| Transactions added late | Monthly: counted, if they are in before the month ends. Daily: days already paid stay as they are | Changing past transactions behind the owner's back would break a reconciled balance |
| New rate or tax | Applies from the day it is saved; earlier days of the month keep the old one | Banks change the rate on a date, not for the whole month |
| Closing the account | Turns interest off | A closed account takes no transactions |
| What runs it | A loop inside `mwga serve`: at start, then every day at 05:00 | No cron or second container to set up, and a missed run catches up by itself |

## Schema (migration `00010_interest.sql`)

```sql
CREATE TABLE interest (
  account_id      TEXT PRIMARY KEY REFERENCES accounts(id) ON DELETE CASCADE,
  active          INTEGER NOT NULL DEFAULT 1 CHECK (active IN (0, 1)),
  schedule        TEXT NOT NULL CHECK (schedule IN ('daily', 'monthly')),
  tanb            INTEGER NOT NULL CHECK (tanb BETWEEN 1 AND 100000),  -- thousandths of a percent: 2.5% is 2500
  tax             INTEGER NOT NULL CHECK (tax BETWEEN 0 AND 100000),   -- the same unit: 28% is 28000
  year_days       INTEGER NOT NULL CHECK (year_days IN (360, 365)),
  category_id     TEXT REFERENCES categories(id) ON DELETE SET NULL,
  card_id         TEXT REFERENCES cards(id) ON DELETE SET NULL,
  counted_through TEXT NOT NULL,              -- the last day already counted
  unpaid          INTEGER NOT NULL DEFAULT 0  -- net interest counted but not paid yet, in millionths of a cent
);
```

`counted_through` is what prevents duplicates: it moves in the same database transaction that adds the interest, so a day is counted once whatever happens to its transaction later.

## Ledger (`internal/ledger/interest.go`)

```go
type Interest struct {
	Active     bool
	Schedule   string // "daily" or "monthly"
	TANB, Tax  int64  // thousandths of a percent
	YearDays   int64  // 360 or 365
	CategoryID string
	CardID     string
}

func (l *Ledger) Interest(ctx context.Context, accountID string) (Interest, error) // zero value when never set
func (l *Ledger) SetInterest(ctx context.Context, accountID string, in Interest) error
func (l *Ledger) PayInterest(ctx context.Context) error // everything due before today, for every account
func (l *Ledger) PayAccountInterest(ctx context.Context, accountID string) error // the same, for one account
func ParsePercent(s string) (int64, error)              // "2,5" and "2.125" -> 2500 and 2125
```

- **`PayInterest`:** one database transaction per active, open account. It takes each period that has ended (a day or a month) from `counted_through` on, oldest first: adds the days' interest to `unpaid`, inserts a transaction for the whole cents, keeps the rest, moves `counted_through`. An account that fails is reported and doesn't stop the others.
- **`PayAccountInterest`** is the part of `PayInterest` that handles one account, so the button and the 05:00 run share the code. Pressing it twice, or while the run is working, adds nothing twice: writes take turns, and the second one finds the days already counted.
- **Inserting** goes through the same code as `CreateTransaction`, split so it can run inside an open database transaction. Rules, validation and card balances work as for any other transaction.
- **The sums** use `math/big`, never floats.
- **Turning it on** adds at once what that morning's 05:00 run would have added. Daily starts with yesterday's interest. Monthly starts with the 1st of the current month, since the bank pays the whole month; on the 1st itself it pays the month that just ended. Neither goes back to a day already counted, so off and on again never pays twice. (First built to start with today, which skipped the payment due that day.)
- **Saving while on:** finished periods are paid and, when the rate, tax, year or schedule changed, the days up to yesterday are counted with the old values first. Then the new values are stored.
- **Turning it off:** what was counted but not paid is dropped. The form says so before saving.
- **Validation:** TANB above 0 and up to 100, tax from 0 to 100, up to three decimals, both required (an empty tax is refused, never read as 0); the category must belong to the account's budget, the card to the account.

## Server (`cmd/mwga/serve.go`)

A goroutine calls `PayInterest` at start and every day at 05:00, logs errors, and stops with the server. "Today" and 05:00 are the server's, from `TZ`. The next run is worked out from the calendar after each one, not by adding 24 hours, so it stays at 05:00 when the clocks change.

## Pages

- **Account Settings, open accounts:** an **Interest** section between Cards and Import from Actual.
  - **This account earns interest:** a checkbox; the fields show only while it is ticked (CSS, no script).
  - **Fields:** Paid (Daily, Monthly), TANB %, Withholding tax % (starts empty, with the hint "0 if you're exempt"), Days in the year (365, the default, or 360), Category (on budget only) and Card (only with cards).
  - **Save** (`POST /accounts/{id}/interest`) re-renders `#register`. An error returns 422 with the dialog open and the typed values kept.
  - **Status line**, while it is on: `The interest of 2026-12-21 is added at 05:00 the day after.` When a period has ended and the 05:00 run after it has passed without counting it: `Interest is missing since 2026-12-18`, with an **Add missing interest** button. Between midnight and 05:00 nothing is missing yet.
  - **Add missing interest** (`POST /accounts/{id}/interest/run`) runs `PayAccountInterest` with the saved settings and re-renders `#register` with the dialog open, so the status line shows the result. If it fails again, the dialog shows an error and the log has the cause.
- **Account Settings tile:** an amber dot while interest is missing, like the one on Card Details, since a failed run is otherwise seen only by opening the dialog.
- **Account header:** `Earns 2.5% TANB, paid daily`, while it is on.

## Tests

- **`ledger`**, with a fixed clock:
  - daily and monthly amounts for the example above, with both day counts;
  - fractions carry over; a balance too small for a cent a day still pays in time;
  - a deposit in the middle of the month earns only from its date;
  - running twice adds nothing; three missed days add three transactions; a missed month adds one;
  - a deleted or edited interest transaction stays that way;
  - a new rate in the middle of the month splits the month; off and on again doesn't pay twice;
  - a tax of 0 pays the gross interest, and an empty tax is refused;
  - category and card are used, the card's balance moves, and a rule fills the category only when none is set;
  - closed accounts and negative balances get nothing; closing turns it off;
  - one failing account doesn't stop the rest;
  - `PayAccountInterest` pays only its account, and calling it again adds nothing.
- **`cmd/mwga`:** the next run is today's 05:00 before it and tomorrow's after it, also across a clock change.
- **`db`:** the `CHECK`s, and that deleting the account removes the row.
- **`web`:** saving, the 422 with the typed values, which fields show, the header line, and the button: absent when up to date, present (with the dot) after a missed run, and gone once it has worked.

## Implementation order

1. Migration, queries, `mise run generate`, `db` tests.
2. `ledger`: the split of `CreateTransaction`, `interest.go`, tests.
3. The loop in `serve.go`.
4. Web: the settings section, the header line, tests, a check in Chrome on desktop and phone sizes.
5. Docs: `architecture.md` (data model, domain rules, the loop, glossary: TANB, withholding tax), `decisions.md` (entry 38: the server's first background job, and stored interest progress), README, `AGENTS.md` status.
