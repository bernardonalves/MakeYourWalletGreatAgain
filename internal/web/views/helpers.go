package views

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"mwga/internal/budget"
	"mwga/internal/ledger"
	"mwga/internal/stats"
)

// TransferPrefix marks a payee that is another account: "Transfer: Savings" makes
// the transaction a transfer with Savings.
const TransferPrefix = "Transfer: "

func money(cents int64) string { return ledger.FormatAmount(cents) }

func amountClass(cents int64) string {
	if cents < 0 {
		return "tabular-nums text-rose-700 dark:text-rose-400"
	}
	return "tabular-nums text-emerald-700 dark:text-emerald-400"
}

func pageURL(accountID string, page int) string {
	return fmt.Sprintf("/accounts/%s?page=%d", accountID, page)
}

const (
	input  = "block w-full rounded-lg border border-navy-300 bg-white px-3 py-2.5 text-base dark:border-navy-700 dark:bg-navy-900"
	label  = "block text-sm font-medium text-navy-600 dark:text-navy-400 mb-1"
	button = "rounded-lg bg-navy-900 px-4 py-2.5 font-medium text-white hover:bg-navy-800 active:bg-navy-950 disabled:opacity-50 dark:bg-navy-600 dark:hover:bg-navy-500 dark:active:bg-navy-700"
	subtle = "rounded-lg border border-navy-300 px-3 py-2 text-sm dark:border-navy-700"
	// chip is a checkbox drawn as a toggle pill: filled while ticked.
	chip   = "cursor-pointer rounded-full px-3 py-1.5 text-sm ring-1 ring-navy-300 select-none hover:bg-navy-100 has-checked:bg-navy-900 has-checked:text-white has-checked:ring-navy-900 has-focus-visible:outline-2 has-focus-visible:outline-navy-500 dark:ring-navy-700 dark:hover:bg-navy-800 dark:has-checked:bg-navy-600 dark:has-checked:ring-navy-600"
	danger = "rounded-lg border border-rose-300 px-3 py-2 text-sm text-rose-700 dark:border-rose-800 dark:text-rose-400"
	card   = "rounded-xl bg-white shadow-sm ring-1 ring-navy-200 dark:bg-navy-900 dark:ring-navy-800"

	// The payee picker's list, its section headings and its options.
	pickerList    = "absolute inset-x-0 top-full z-30 mt-1 max-h-64 overflow-y-auto overscroll-contain rounded-lg bg-white py-1 shadow-lg ring-1 ring-navy-200 dark:bg-navy-900 dark:ring-navy-700"
	pickerHeading = "px-3 pt-2 pb-1 text-xs font-medium tracking-wide text-navy-500 uppercase"
	pickerOption  = "cursor-pointer px-3 py-2 hover:bg-navy-100 aria-selected:bg-navy-100 dark:hover:bg-navy-800 dark:aria-selected:bg-navy-800"

	// fileInput styles the file picker's button like the other subtle buttons.
	fileInput = "block w-full text-sm text-navy-600 file:mr-3 file:rounded-lg file:border file:border-navy-300 file:bg-white file:px-3 file:py-2 file:text-sm file:font-medium file:text-navy-900 hover:file:bg-navy-50 dark:text-navy-300 dark:file:border-navy-700 dark:file:bg-navy-900 dark:file:text-navy-100"

	// tile is a square toolbar button: icon on top, label below, all the same size.
	tile        = "relative flex size-20 sm:size-26 flex-col items-center justify-center gap-2 rounded-xl px-1 text-center text-xs leading-tight font-medium [&>svg]:size-6"
	tileOutline = "bg-white text-navy-700 shadow-sm ring-1 ring-navy-200 hover:bg-navy-50 dark:bg-navy-900 dark:text-navy-200 dark:ring-navy-800 dark:hover:bg-navy-800"
	link        = "font-medium text-navy-700 underline underline-offset-2 hover:text-navy-950 dark:text-navy-300 dark:hover:text-white"
)

// budgetInput renders a budget amount for an input: empty for zero, signed otherwise.
func budgetInput(cents int64) string {
	if cents == 0 {
		return ""
	}
	if cents < 0 {
		return "-" + ledger.FormatPlain(cents)
	}
	return ledger.FormatPlain(cents)
}

// progress is the share of the budget used (expenses) or received (income), 0-100.
func progress(c budget.CategoryMonth) int {
	used := -c.Spent
	if c.IsIncome {
		used = c.Spent
	}
	switch {
	case used <= 0:
		return 0
	case c.Budgeted <= 0 || used >= c.Budgeted:
		return 100
	}
	return int(used * 100 / c.Budgeted)
}

const barBase = "mt-2 block h-1.5 w-full appearance-none overflow-hidden rounded-full bg-navy-200 dark:bg-navy-800 [&::-webkit-progress-bar]:bg-navy-200 dark:[&::-webkit-progress-bar]:bg-navy-800 "

func bar(c budget.CategoryMonth) string {
	switch {
	case c.IsIncome:
		return barBase + "[&::-webkit-progress-value]:bg-emerald-600 [&::-moz-progress-bar]:bg-emerald-600"
	case c.Balance < 0:
		return barBase + "[&::-webkit-progress-value]:bg-rose-600 [&::-moz-progress-bar]:bg-rose-600"
	}
	return barBase + "[&::-webkit-progress-value]:bg-navy-600 [&::-moz-progress-bar]:bg-navy-600 dark:[&::-webkit-progress-value]:bg-navy-400 dark:[&::-moz-progress-bar]:bg-navy-400"
}

// shortNotes cuts notes to 40 characters for one-line titles.
func shortNotes(s string) string {
	r := []rune(s)
	if len(r) <= 40 {
		return s
	}
	return strings.TrimSpace(string(r[:40])) + "..."
}

// onBudget reports whether the account takes categories. Off-budget accounts never do.
func onBudget(o FormOptions, accountID string) bool {
	for _, a := range o.Accounts {
		if a.ID == accountID {
			return a.OnBudget
		}
	}
	return true
}

// offBudgetTitle is the first line of an off-budget row: the transfer and notes,
// else the notes, else the date.
func offBudgetTitle(r ledger.RegisterRow) string {
	switch {
	case r.TransferAccountName != "" && r.Notes != "":
		return "Transfer: " + r.TransferAccountName + " - " + shortNotes(r.Notes)
	case r.TransferAccountName != "":
		return "Transfer: " + r.TransferAccountName
	case r.Notes != "":
		return shortNotes(r.Notes)
	}
	return r.Date
}

// offBudgetSubtitle is the second line: the date (unless it is already the title), the payee and the card.
func offBudgetSubtitle(r ledger.RegisterRow) string {
	var parts []string
	if offBudgetTitle(r) != r.Date {
		parts = append(parts, r.Date)
	}
	if r.Payee != "" {
		parts = append(parts, r.Payee)
	}
	if r.CardName != "" {
		parts = append(parts, r.CardName)
	}
	if r.ForName != "" {
		parts = append(parts, r.ForName)
	}
	return strings.Join(parts, " - ")
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func ftoa(f float64) string { return strconv.FormatFloat(f, 'f', 1, 64) }

// shorten cuts a label to n characters, so long names don't run off the diagram.
func shorten(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "..."
	}
	return s
}

func statsURL(month string, who ledger.Who) string {
	if who == ledger.All {
		return "/stats/" + month
	}
	return "/stats/" + month + "?who=" + who.String()
}

func whoPill(active bool) string {
	if active {
		return "rounded-full bg-navy-900 px-3 py-1.5 text-sm font-medium text-white dark:bg-navy-600"
	}
	return "rounded-full px-3 py-1.5 text-sm ring-1 ring-navy-300 hover:bg-navy-100 dark:ring-navy-700 dark:hover:bg-navy-800"
}

// share is part of total as a whole percentage, or "" when there's nothing to share.
func share(part, total int64) string {
	if total <= 0 || part <= 0 {
		return ""
	}
	return strconv.FormatInt((part*100+total/2)/total, 10) + "%"
}

// Group colours for the Statistics page, by the group's position. Full class names,
// so Tailwind finds them.
var (
	groupFills = []string{"fill-sky-500", "fill-violet-500", "fill-rose-500", "fill-teal-500", "fill-orange-500", "fill-indigo-500", "fill-lime-500", "fill-fuchsia-500", "fill-cyan-500", "fill-pink-500"}
	groupFlows = []string{"fill-sky-500/35", "fill-violet-500/35", "fill-rose-500/35", "fill-teal-500/35", "fill-orange-500/35", "fill-indigo-500/35", "fill-lime-500/35", "fill-fuchsia-500/35", "fill-cyan-500/35", "fill-pink-500/35"}
	swatches   = []string{"bg-sky-500", "bg-violet-500", "bg-rose-500", "bg-teal-500", "bg-orange-500", "bg-indigo-500", "bg-lime-500", "bg-fuchsia-500", "bg-cyan-500", "bg-pink-500"}
)

func nodeFill(n stats.Node) string {
	switch n.Kind {
	case stats.KindIncome:
		return "fill-navy-700 dark:fill-navy-300"
	case stats.KindEarlier:
		return "fill-amber-500"
	case stats.KindSaved:
		return "fill-emerald-600"
	}
	return groupFills[n.Color%len(groupFills)]
}

func linkFill(l stats.Link) string {
	if l.Kind == stats.KindSaved {
		return "fill-emerald-500/35"
	}
	return groupFlows[l.Color%len(groupFlows)]
}

func swatch(i int) string { return swatches[i%len(swatches)] }

// joinNonEmpty joins the non-empty parts with " - ".
func joinNonEmpty(parts ...string) string {
	var out []string
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, " - ")
}

// registerColumns are the desktop table columns: date, payee, category (on-budget
// accounts only), notes and amount.
// RowView says how a register row shows: which section re-renders after an edit
// (From), and which columns it has.
type RowView struct {
	From        string
	OffBudget   bool // no Category column
	ShowAccount bool // an Account column, in the combined view
}

func registerColumns(v RowView) string {
	switch {
	case v.ShowAccount:
		return "lg:grid-cols-[6.5rem_minmax(0,0.8fr)_minmax(0,1fr)_minmax(0,1fr)_minmax(0,1.2fr)_7.5rem]"
	case v.OffBudget:
		return "lg:grid-cols-[6.5rem_minmax(0,1fr)_minmax(0,1.5fr)_7.5rem]"
	}
	return "lg:grid-cols-[6.5rem_minmax(0,1fr)_minmax(0,1fr)_minmax(0,1.5fr)_7.5rem]"
}

func clearedVals(cleared bool) string {
	if cleared {
		return `{"cleared":"1"}`
	}
	return `{"cleared":"0"}`
}

func clearedTitle(cleared bool) string {
	if cleared {
		return "Cleared: tap to mark as not cleared"
	}
	return "Not cleared: tap to mark as cleared"
}

func clearedClass(cleared bool) string {
	if cleared {
		return "bg-emerald-600 text-white ring-emerald-600 group-hover:bg-emerald-700 dark:bg-emerald-600"
	}
	return "text-transparent ring-navy-300 group-hover:text-navy-300 dark:ring-navy-600 dark:group-hover:text-navy-600"
}

// categorySpent is what a category spent (expenses, shown positive) or received
// (income) in the month.
func categorySpent(c budget.CategoryMonth) int64 {
	if c.IsIncome {
		return c.Spent
	}
	return -c.Spent
}

func categorySpentClass(c budget.CategoryMonth) string {
	if c.IsIncome {
		return amountClass(c.Spent)
	}
	return ""
}

// shortTime shows a stored timestamp (RFC 3339) as "2026-12-12 14:05".
func shortTime(ts string) string {
	if t, err := time.Parse(time.RFC3339, ts); err == nil {
		return t.Local().Format("2006-01-02 15:04")
	}
	return ts
}

func lastUsed(ts string) string {
	if ts == "" {
		return "never"
	}
	return shortTime(ts)
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func importLine(res ledger.ImportResult) string {
	s := fmt.Sprintf("Imported %d %s", res.Imported, plural(res.Imported, "transaction", "transactions"))
	if res.Skipped > 0 {
		s += fmt.Sprintf(", skipped %d already in this account", res.Skipped)
	}
	return s + "."
}

// uncategorizedLine names the first 10 categories an import couldn't match.
func uncategorizedLine(names []string) string {
	n := len(names)
	s := fmt.Sprintf("%d %s in mwga, so those transactions are uncategorized: %s",
		n, plural(n, "category isn't", "categories aren't"), strings.Join(names[:min(n, 10)], ", "))
	if n > 10 {
		s += fmt.Sprintf(" and %d more", n-10)
	}
	return s + "."
}

// accountCards are the cards a transaction in the account can be paid with.
func accountCards(o FormOptions, accountID string) []ledger.Card {
	var out []ledger.Card
	for _, c := range o.Cards {
		if c.AccountID == accountID {
			out = append(out, c)
		}
	}
	return out
}

func cardsTotal(cards []ledger.Card) int64 {
	var total int64
	for _, c := range cards {
		total += c.Balance
	}
	return total
}

// combinedHref is a budget's combined view.
func combinedHref(budgetID string) string {
	return "/accounts/on-budget?budget=" + url.QueryEscape(budgetID)
}

// inBudget is the accounts of one budget.
func inBudget(accounts []ledger.Account, budgetID string) []ledger.Account {
	return filterAccounts(accounts, func(a ledger.Account) bool { return a.BudgetID == budgetID })
}

// makeRuleURL opens a new rule in the transaction's list, filled in from it: payee
// is its payee -> its category. "" for transfers and transactions without a payee.
func makeRuleURL(f TxForm, o FormOptions) string {
	if f.Payee == "" || strings.HasPrefix(f.Payee, TransferPrefix) {
		return ""
	}
	v := url.Values{"payee": {f.Payee}, "category": {f.CategoryID}}
	for _, a := range o.Accounts {
		if a.ID == f.AccountID {
			v.Set("list", ListParam(a.BudgetID))
		}
	}
	return "/rules/new?" + v.Encode()
}
