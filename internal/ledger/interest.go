package ledger

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"time"

	"mwga/internal/db/gen"
)

// Interest accounts: the server works out what an account earns and adds the
// transaction, daily or monthly. See docs/specs/interest-accounts.md.

const (
	Daily   = "daily"
	Monthly = "monthly"
)

// InterestHour is when the server adds the interest that is due (cmd/mwga). A period
// still not counted after that hour of the day following it is missing.
const InterestHour = 5

const (
	interestPayee = "Interest"
	wholePercent  = 100_000   // 100% in thousandths of a percent, the unit of rates
	centParts     = 1_000_000 // interest.unpaid is in millionths of a cent
)

// Interest is how an account earns interest; the zero value is an account that never did.
type Interest struct {
	Active     bool
	Schedule   string // Daily or Monthly
	TANB, Tax  int64  // the bank's yearly gross rate and the withholding tax, in thousandths of a percent
	YearDays   int64  // 360 or 365
	CategoryID string // on-budget accounts only; "" leaves it to the rules
	CardID     string // the card the interest goes to, if any

	// Set by Ledger.Interest while active, and ignored by SetInterest.
	Next         string // the last day of the next period to pay
	MissingSince string // the first date a run should have paid but didn't; "" when up to date
}

// Interest returns an account's interest settings.
func (l *Ledger) Interest(ctx context.Context, accountID string) (Interest, error) {
	i, err := l.q().GetInterest(ctx, accountID)
	if errors.Is(err, sql.ErrNoRows) {
		return Interest{}, nil
	}
	if err != nil {
		return Interest{}, err
	}
	out := Interest{
		Active: i.Active == 1, Schedule: i.Schedule, TANB: i.Tanb, Tax: i.Tax, YearDays: i.YearDays,
		CategoryID: i.CategoryID.String, CardID: i.CardID.String,
	}
	if !out.Active {
		return out, nil
	}
	end, err := periodEnd(i)
	if err != nil {
		return Interest{}, err
	}
	out.Next = end.Format(DateLayout)
	now := l.now()
	if due := time.Date(end.Year(), end.Month(), end.Day()+1, InterestHour, 0, 0, 0, now.Location()); !now.Before(due) {
		out.MissingSince = out.Next
	}
	return out, nil
}

// SetInterest saves an account's interest settings. Turning it on starts with the
// period yesterday is in, and pays it at once if it has ended: what today's run would
// have added. It never goes back to a day already counted. New rates apply from today:
// the days before are counted with the old ones. Turning it off keeps the stored
// values and drops what was counted but not paid.
func (l *Ledger) SetInterest(ctx context.Context, accountID string, in Interest) error {
	return l.inTx(ctx, func(q *gen.Queries) error {
		a, err := openAccount(ctx, q, accountID)
		if err != nil {
			return err
		}
		if !in.Active {
			return q.TurnOffInterest(ctx, accountID)
		}
		if err := validateInterest(ctx, q, a, in); err != nil {
			return err
		}
		row := gen.SaveInterestParams{
			AccountID: accountID, Active: 1, Schedule: in.Schedule, Tanb: in.TANB, Tax: in.Tax, YearDays: in.YearDays,
			CategoryID: nullString(in.CategoryID), CardID: nullString(in.CardID),
		}
		now := l.now()
		yesterday := time.Date(now.Year(), now.Month(), now.Day()-1, 0, 0, 0, 0, time.UTC)

		old, err := q.GetInterest(ctx, accountID)
		switch {
		case err != nil && !errors.Is(err, sql.ErrNoRows):
			return err
		case err == nil && old.Active == 1:
			if err := l.payDue(ctx, q, &old); err != nil {
				return err
			}
			same := old.Schedule == in.Schedule && old.Tanb == in.TANB && old.Tax == in.Tax && old.YearDays == in.YearDays
			if !same {
				if err := countInterest(ctx, q, &old, yesterday); err != nil {
					return err
				}
			}
			row.CountedThrough, row.Unpaid = old.CountedThrough, old.Unpaid
		default:
			before := yesterday.AddDate(0, 0, -1)
			if in.Schedule == Monthly {
				before = time.Date(yesterday.Year(), yesterday.Month(), 0, 0, 0, 0, 0, time.UTC)
			}
			row.CountedThrough = max(before.Format(DateLayout), old.CountedThrough)
		}
		if err := q.SaveInterest(ctx, row); err != nil {
			return err
		}
		saved, err := q.GetInterest(ctx, accountID)
		if err != nil {
			return err
		}
		return l.payDue(ctx, q, &saved)
	})
}

func validateInterest(ctx context.Context, q *gen.Queries, a Account, in Interest) error {
	switch {
	case in.Schedule != Daily && in.Schedule != Monthly:
		return invalid("schedule", "pick daily or monthly interest")
	case in.TANB <= 0 || in.TANB > wholePercent:
		return invalid("tanb", "the TANB must be above 0%% and up to 100%%")
	case in.Tax < 0 || in.Tax > wholePercent:
		return invalid("tax", "the withholding tax must be between 0%% and 100%%")
	case in.YearDays != 360 && in.YearDays != 365:
		return invalid("year_days", "pick a year of 360 or 365 days")
	}
	if in.CategoryID != "" {
		b, err := categoryBudget(ctx, q, in.CategoryID)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
		if err != nil || b != a.BudgetID {
			return invalid("category", "pick a category of this account's budget")
		}
	}
	if in.CardID != "" {
		c, err := q.GetCard(ctx, in.CardID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err != nil || c.AccountID != a.ID {
			return invalid("card", "pick a card of this account")
		}
	}
	return nil
}

// PayInterest adds the interest due before today to every account that earns it. An
// account that fails doesn't stop the others.
func (l *Ledger) PayInterest(ctx context.Context) error {
	accounts, err := l.q().ListInterestAccounts(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for _, a := range accounts {
		if err := l.PayAccountInterest(ctx, a.ID); err != nil {
			errs = append(errs, fmt.Errorf("interest of %q: %w", a.Name, err))
		}
	}
	return errors.Join(errs...)
}

// PayAccountInterest adds the interest due before today to one account, all of it or
// none. It does nothing when nothing is due, or when the account's interest is off.
func (l *Ledger) PayAccountInterest(ctx context.Context, accountID string) error {
	return l.inTx(ctx, func(q *gen.Queries) error {
		i, err := q.GetInterest(ctx, accountID)
		if errors.Is(err, sql.ErrNoRows) || err == nil && i.Active == 0 {
			return nil
		}
		if err != nil {
			return err
		}
		return l.payDue(ctx, q, &i)
	})
}

// payDue counts and pays every period (a day or a month) that ended before today,
// oldest first, so each one earns on the interest before it. Whole cents become a
// transaction; the rest waits in unpaid. Banks credit daily interest during the next
// night, so it is dated the day after the one that earned it; monthly interest is
// dated the last day of its month.
func (l *Ledger) payDue(ctx context.Context, q *gen.Queries, i *gen.Interest) error {
	today := l.Today()
	for {
		end, err := periodEnd(*i)
		if err != nil {
			return err
		}
		if end.Format(DateLayout) >= today {
			return q.SetInterestCounted(ctx, gen.SetInterestCountedParams{
				CountedThrough: i.CountedThrough, Unpaid: i.Unpaid, AccountID: i.AccountID,
			})
		}
		if err := countInterest(ctx, q, i, end); err != nil {
			return err
		}
		cents := i.Unpaid / centParts
		if cents == 0 {
			continue
		}
		i.Unpaid -= cents * centParts
		date := end
		if i.Schedule == Daily {
			date = end.AddDate(0, 0, 1)
		}
		if _, err := l.createTransaction(ctx, q, NewID(), TxInput{
			AccountID: i.AccountID, Date: date.Format(DateLayout), Amount: cents, PayeeName: interestPayee,
			CategoryID: i.CategoryID.String, CardID: i.CardID.String,
			Notes: "TANB " + FormatPercent(i.Tanb) + "%, tax " + FormatPercent(i.Tax) + "%",
		}); err != nil {
			return err
		}
	}
}

// periodEnd is the last day of the period after counted_through: the next day, or
// the end of the next day's month.
func periodEnd(i gen.Interest) (time.Time, error) {
	through, err := time.Parse(DateLayout, i.CountedThrough)
	if err != nil {
		return through, err
	}
	next := through.AddDate(0, 0, 1)
	if i.Schedule == Monthly {
		return time.Date(next.Year(), next.Month()+1, 0, 0, 0, 0, 0, time.UTC), nil
	}
	return next, nil
}

// countInterest adds to unpaid what the account earned, after tax, on each day after
// counted_through up to end, from its balance at the end of that day. Days at zero or
// below earn nothing.
func countInterest(ctx context.Context, q *gen.Queries, i *gen.Interest, end time.Time) error {
	through, err := time.Parse(DateLayout, i.CountedThrough)
	if err != nil || !through.Before(end) {
		return err
	}
	last := end.Format(DateLayout)
	balance, err := q.GetBalanceOn(ctx, gen.GetBalanceOnParams{AccountID: i.AccountID, Date: i.CountedThrough})
	if err != nil {
		return err
	}
	changes, err := q.ListDailyChanges(ctx, gen.ListDailyChangesParams{AccountID: i.AccountID, After: i.CountedThrough, Through: last})
	if err != nil {
		return err
	}
	byDay := map[string]int64{}
	for _, c := range changes {
		byDay[c.Date] = c.Amount
	}
	sum := new(big.Int) // of the daily balances
	for d := through.AddDate(0, 0, 1); !d.After(end); d = d.AddDate(0, 0, 1) {
		if balance += byDay[d.Format(DateLayout)]; balance > 0 {
			sum.Add(sum, big.NewInt(balance))
		}
	}
	// sum x TANB x (1 - tax) / days in the year, rounded to a millionth of a cent.
	sum.Mul(sum, big.NewInt(i.Tanb*(wholePercent-i.Tax)))
	sum.Mul(sum, big.NewInt(centParts))
	perYear := big.NewInt(wholePercent * wholePercent * i.YearDays)
	sum.Add(sum, new(big.Int).Rsh(perYear, 1)).Quo(sum, perYear)
	i.Unpaid += sum.Int64()
	i.CountedThrough = last
	return nil
}

// ParsePercent converts "2.5", "2,5" or "2.5%" to thousandths of a percent (2500).
// It takes up to three decimals and no sign.
func ParsePercent(s string) (int64, error) {
	s = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "%"))
	whole, frac, _ := strings.Cut(strings.Replace(s, ",", ".", 1), ".")
	if whole == "" && frac == "" || len(whole) > 3 || len(frac) > 3 || !digits(whole) || !digits(frac) {
		return 0, invalid("percent", "%q is not a percentage", s)
	}
	return strconv.ParseInt("0"+whole+(frac + "000")[:3], 10, 64)
}

// FormatPercent renders thousandths of a percent without trailing zeros: "2.5".
func FormatPercent(p int64) string {
	return strconv.FormatFloat(float64(p)/1000, 'f', -1, 64)
}
