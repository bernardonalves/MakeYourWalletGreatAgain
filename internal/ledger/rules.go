package ledger

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"mwga/internal/db/gen"
)

// Rules fill in new transactions: a rule whose conditions match renames the payee or
// makes a transfer, sets the category and sets the card. Each rule belongs to one
// list, a budget or OffBudget, and only sees that list's transactions. See
// docs/specs/phase-3.md, docs/specs/rules-per-budget.md and docs/specs/rule-transfers.md.

// OffBudget is the list of the off-budget accounts' rules.
const OffBudget = ""

// Condition compares one field of a transaction: the payee name as typed or the
// notes, ignoring case (is, contains, starts_with a text), or the account or the
// category (is).
type Condition struct {
	Field         string // "payee", "notes", "account" or "category"
	Op            string // "is", "contains" or "starts_with"
	Value         string // payee and notes
	AccountID     string // account
	AccountName   string
	CategoryID    string // category
	CategoryName  string
	CategoryGroup string
}

var (
	ruleFields = map[string]bool{"payee": true, "notes": true, "account": true, "category": true}
	ruleOps    = map[string]bool{"is": true, "contains": true, "starts_with": true}
)

func (c Condition) matches(payee, notes, accountID, categoryID string) bool {
	switch c.Field {
	case "account":
		return c.AccountID == accountID
	case "category":
		return c.CategoryID == categoryID
	}
	text := payee
	if c.Field == "notes" {
		text = notes
	}
	text, v := strings.ToLower(strings.TrimSpace(text)), strings.ToLower(c.Value)
	switch c.Op {
	case "is":
		return text == v
	case "contains":
		return strings.Contains(text, v)
	case "starts_with":
		return strings.HasPrefix(text, v)
	}
	return false
}

type Rule struct {
	ID         string
	BudgetID   string // the list: a budget, or OffBudget
	MatchAny   bool   // any condition; false: all of them
	Conditions []Condition
	// Actions: at least one.
	SetPayeeID, SetPayeeName                         string
	SetCategoryID, SetCategoryName, SetCategoryGroup string
	SetCardID, SetCardName                           string
	CardAccountID, CardAccountName                   string
	// A transfer to any account, instead of a payee.
	SetTransferAccountID, SetTransferAccountName string
	TransferAccountClosed                        bool
}

func (r Rule) matches(payee, notes, accountID, categoryID string) bool {
	if len(r.Conditions) == 0 {
		return false
	}
	for _, c := range r.Conditions {
		ok := c.matches(payee, notes, accountID, categoryID)
		if ok && r.MatchAny {
			return true
		}
		if !ok && !r.MatchAny {
			return false
		}
	}
	return !r.MatchAny
}

// RuleInput is a rule as the editor saves it. SetPayee is a payee name, created
// when mwga doesn't have it yet.
type RuleInput struct {
	BudgetID             string // the list; UpdateRule keeps the rule's
	MatchAny             bool
	Conditions           []Condition
	SetPayee             string
	SetTransferAccountID string // instead of SetPayee
	SetCategoryID        string
	SetCardID            string
}

func rulesCount(n int64) string {
	if n == 1 {
		return "1 rule"
	}
	return fmt.Sprintf("%d rules", n)
}

// Rules lists one list's rules, in the order they run.
func (l *Ledger) Rules(ctx context.Context, list string) ([]Rule, error) {
	rules, err := loadRules(ctx, l.q())
	return rulesOf(rules, list), err
}

func rulesOf(rules []Rule, list string) []Rule {
	var out []Rule
	for _, r := range rules {
		if r.BudgetID == list {
			out = append(out, r)
		}
	}
	return out
}

func (l *Ledger) Rule(ctx context.Context, id string) (Rule, error) {
	_, r, err := findRule(ctx, l.q(), id)
	return r, err
}

// findRule returns the rules of its list, in order, and the one with id.
func findRule(ctx context.Context, q *gen.Queries, id string) ([]Rule, Rule, error) {
	rules, err := loadRules(ctx, q)
	if err != nil {
		return nil, Rule{}, err
	}
	for _, r := range rules {
		if r.ID == id {
			return rulesOf(rules, r.BudgetID), r, nil
		}
	}
	return nil, Rule{}, ErrNotFound
}

// loadRules returns every list's rules.
func loadRules(ctx context.Context, q *gen.Queries) ([]Rule, error) {
	rows, err := q.ListRules(ctx)
	if err != nil {
		return nil, err
	}
	conds, err := q.ListRuleConditions(ctx)
	if err != nil {
		return nil, err
	}
	byRule := map[string][]Condition{}
	for _, c := range conds {
		byRule[c.RuleID] = append(byRule[c.RuleID], Condition{
			Field: c.Field, Op: c.Op, Value: c.Value, AccountID: c.AccountID, AccountName: c.AccountName,
			CategoryID: c.CategoryID, CategoryName: c.CategoryName, CategoryGroup: c.CategoryGroup,
		})
	}
	out := make([]Rule, len(rows))
	for i, r := range rows {
		out[i] = Rule{
			ID: r.ID, BudgetID: r.BudgetID, MatchAny: r.MatchAny == 1, Conditions: byRule[r.ID],
			SetPayeeID: r.SetPayeeID, SetPayeeName: r.SetPayeeName,
			SetCategoryID: r.SetCategoryID, SetCategoryName: r.SetCategoryName, SetCategoryGroup: r.SetCategoryGroup,
			SetCardID: r.SetCardID, SetCardName: r.SetCardName, CardAccountID: r.CardAccountID, CardAccountName: r.CardAccountName,
			SetTransferAccountID: r.SetTransferAccountID, SetTransferAccountName: r.TransferAccountName,
			TransferAccountClosed: r.TransferAccountClosed == 1,
		}
	}
	return out, nil
}

// applyRules runs the rules of a's list on a new transaction (one of
// CreateTransaction's inputs or a CSV row): rules that rename the payee or make a
// transfer first, then the rest, each in list order, every rule seeing the
// transaction as filled in so far. That repeats until a round changes nothing, so a
// rule can match on a category a later rule set. For each field the first rule that
// sets it wins; a transfer counts as the payee, which later conditions still see as
// typed. The payee is always renamed; a transfer to a closed account or to a itself
// is no action; the category and the card are set only when none was picked, and the
// card only in its own account. Each field changes at most once, so it ends. The
// caller makes the transfer (see transferLeg).
func applyRules(rules []Rule, payee, notes string, a Account, category, card string) (newPayee, transfer, newCategory, newCard string) {
	renamed := false
	for changed := true; changed; {
		changed = false
		for _, renames := range []bool{true, false} {
			for _, r := range rules {
				moves := r.SetTransferAccountID != "" && !r.TransferAccountClosed && r.SetTransferAccountID != a.ID
				if r.BudgetID != a.BudgetID || (r.SetPayeeID != "" || moves) != renames || !r.matches(payee, notes, a.ID, category) {
					continue
				}
				switch {
				case renamed:
				case r.SetPayeeID != "":
					payee, renamed, changed = r.SetPayeeName, true, true
				case moves:
					transfer, renamed, changed = r.SetTransferAccountID, true, true
				}
				if category == "" && r.SetCategoryID != "" {
					category, changed = r.SetCategoryID, true
				}
				if card == "" && r.SetCardID != "" && r.CardAccountID == a.ID {
					card, changed = r.SetCardID, true
				}
			}
		}
	}
	return payee, transfer, category, card
}

// transferLeg is how a rule's transfer to target goes for a new transaction of amount
// on date. The other leg is the target's one transaction on that date with the
// opposite amount that isn't a transfer or a starting balance; with none, a new leg
// (nil). With several, or a locked one, there is no transfer (ok false), so nothing
// gets a second copy.
func transferLeg(ctx context.Context, q *gen.Queries, target, date string, amount int64) (link *gen.Transaction, ok bool, err error) {
	rows, err := q.ListTransferMatches(ctx, gen.ListTransferMatchesParams{AccountID: target, Date: date, Amount: -amount})
	switch {
	case err != nil:
		return nil, false, err
	case len(rows) == 0:
		return nil, true, nil
	case len(rows) == 1 && rows[0].Reconciled == 0:
		return &rows[0], true, nil
	}
	return nil, false, nil
}

// linkLeg makes m, a transaction already in v.transfer, the other leg of id: its
// payee and who go, and its category follows the transfer rules; cleared, the card
// and the notes stay.
func linkLeg(ctx context.Context, q *gen.Queries, m gen.Transaction, id string, v validated) error {
	category, _, _ := legCategories(*v.transfer, v.account, m.CategoryID.String)
	if v.otherCategory != "" {
		category = v.otherCategory
	}
	m.PayeeID, m.ForUserID, m.CategoryID, m.TransferID = sql.NullString{}, sql.NullInt64{}, nullString(category), nullString(id)
	return q.UpdateTransaction(ctx, updateParams(m))
}

// listName is a budget's name, or "Off budget".
func listName(ctx context.Context, q *gen.Queries, list string) (string, error) {
	if list == OffBudget {
		return "Off budget", nil
	}
	b, err := q.GetBudget(ctx, list)
	if err != nil {
		return "", invalid("list", "unknown budget")
	}
	if b.Closed == 1 {
		return "", invalid("list", "%s is closed", b.Name)
	}
	return b.Name, nil
}

func validRule(ctx context.Context, q *gen.Queries, in RuleInput) (RuleInput, error) {
	if _, err := listName(ctx, q, in.BudgetID); err != nil {
		return in, err
	}
	inList := func(categoryID string) error {
		if in.BudgetID == OffBudget {
			return fmt.Errorf("off-budget transactions have no category")
		}
		if b, err := categoryBudget(ctx, q, categoryID); err != nil {
			return fmt.Errorf("unknown category")
		} else if b != in.BudgetID {
			return fmt.Errorf("that category is in another budget")
		}
		return nil
	}
	var conds []Condition
	for _, c := range in.Conditions {
		c.Value = strings.TrimSpace(c.Value)
		if c.Field == "account" || c.Field == "category" {
			c.Op = "is"
		}
		if !ruleFields[c.Field] || !ruleOps[c.Op] {
			return in, invalid("conditions", "unknown condition")
		}
		switch c.Field {
		case "account":
			if c.AccountID == "" {
				continue
			}
			a, err := loadAccount(ctx, q, c.AccountID)
			if err != nil {
				return in, invalid("conditions", "unknown account")
			}
			if a.BudgetID != in.BudgetID {
				return in, invalid("conditions", "%s isn't in this list", a.Name)
			}
			c.Value, c.CategoryID = "", ""
		case "category":
			if c.CategoryID == "" {
				continue
			}
			if err := inList(c.CategoryID); err != nil {
				return in, invalid("conditions", "%s", err)
			}
			c.Value, c.AccountID = "", ""
		default:
			if c.Value == "" {
				continue
			}
			c.AccountID, c.CategoryID = "", ""
		}
		conds = append(conds, c)
	}
	if len(conds) == 0 {
		return in, invalid("conditions", "add a condition: what the rule looks for")
	}
	in.Conditions = conds
	in.SetPayee = strings.TrimSpace(in.SetPayee)
	if in.SetPayee == "" && in.SetTransferAccountID == "" && in.SetCategoryID == "" && in.SetCardID == "" {
		return in, invalid("actions", "pick a payee, a transfer, a category or a card: what the rule does")
	}
	if in.SetTransferAccountID != "" {
		if in.SetPayee != "" {
			return in, invalid("actions", "a rule renames the payee or makes a transfer, not both")
		}
		t, err := loadAccount(ctx, q, in.SetTransferAccountID)
		if err != nil {
			return in, invalid("actions", "unknown transfer account")
		}
		if t.Closed {
			return in, invalid("actions", "%s is closed", t.Name)
		}
	}
	if in.SetCategoryID != "" {
		if err := inList(in.SetCategoryID); err != nil {
			return in, invalid("actions", "%s", err)
		}
	}
	if in.SetCardID != "" {
		k, err := q.GetCard(ctx, in.SetCardID)
		if err != nil {
			return in, invalid("actions", "unknown card")
		}
		if a, err := loadAccount(ctx, q, k.AccountID); err != nil {
			return in, err
		} else if a.BudgetID != in.BudgetID {
			return in, invalid("actions", "that card's account isn't in this list")
		}
	}
	return in, nil
}

// CreateRule adds a rule at the end of its list.
func (l *Ledger) CreateRule(ctx context.Context, in RuleInput) (string, error) {
	id := NewID()
	return id, l.inTx(ctx, func(q *gen.Queries) error {
		return saveRule(ctx, q, id, in, true)
	})
}

// UpdateRule saves a rule in its own list; MoveRuleTo changes lists.
func (l *Ledger) UpdateRule(ctx context.Context, id string, in RuleInput) error {
	return l.inTx(ctx, func(q *gen.Queries) error {
		_, r, err := findRule(ctx, q, id)
		if err != nil {
			return err
		}
		in.BudgetID = r.BudgetID
		return saveRule(ctx, q, id, in, false)
	})
}

// saveRule writes a rule's list, match mode, actions and conditions, as a new rule
// or over what it had.
func saveRule(ctx context.Context, q *gen.Queries, id string, in RuleInput, create bool) error {
	in, err := validRule(ctx, q, in)
	if err != nil {
		return err
	}
	payeeID := ""
	if in.SetPayee != "" {
		if payeeID, err = findOrCreatePayee(ctx, q, in.SetPayee); err != nil {
			return err
		}
	}
	if create {
		order, err := q.NextRuleSortOrder(ctx)
		if err == nil {
			err = q.CreateRule(ctx, gen.CreateRuleParams{
				ID: id, BudgetID: nullString(in.BudgetID), MatchAny: boolInt(in.MatchAny), SetPayeeID: nullString(payeeID),
				SetCategoryID: nullString(in.SetCategoryID), SetCardID: nullString(in.SetCardID),
				SetTransferAccountID: nullString(in.SetTransferAccountID), SortOrder: order,
			})
		}
		if err != nil {
			return err
		}
	} else {
		err = q.UpdateRule(ctx, gen.UpdateRuleParams{
			BudgetID: nullString(in.BudgetID), MatchAny: boolInt(in.MatchAny), SetPayeeID: nullString(payeeID),
			SetCategoryID: nullString(in.SetCategoryID), SetCardID: nullString(in.SetCardID),
			SetTransferAccountID: nullString(in.SetTransferAccountID), ID: id,
		})
		if err != nil {
			return err
		}
	}
	if err := q.DeleteRuleConditions(ctx, id); err != nil {
		return err
	}
	for i, c := range in.Conditions {
		err := q.CreateRuleCondition(ctx, gen.CreateRuleConditionParams{
			ID: NewID(), RuleID: id, Field: c.Field, Op: c.Op, Value: c.Value,
			AccountID: nullString(c.AccountID), CategoryID: nullString(c.CategoryID), Position: int64(i),
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (l *Ledger) DeleteRule(ctx context.Context, id string) error {
	n, err := l.q().DeleteRule(ctx, id)
	if err == nil && n == 0 {
		return ErrNotFound
	}
	return err
}

// MoveRule moves a rule one place up or down its list.
func (l *Ledger) MoveRule(ctx context.Context, id string, up bool) error {
	return l.inTx(ctx, func(q *gen.Queries) error {
		rules, _, err := findRule(ctx, q, id)
		if err != nil {
			return err
		}
		ids := make([]string, len(rules))
		for i, r := range rules {
			ids[i] = r.ID
		}
		return reorder(ids, id, up, func(id string, order float64) error {
			return q.SetRuleSortOrder(ctx, gen.SetRuleSortOrderParams{SortOrder: order, ID: id})
		})
	})
}

// carryRule is r as a rule of the list to. Payee and notes conditions, the payee and
// the transfer come as they are; categories go to the target budget's category of the same name
// (and group, when two share the name). Accounts and cards belong to their list, so
// they never come. A condition that can't come refuses, since the rule would match
// other transactions; an action that can't is left behind and named in dropped.
func carryRule(ctx context.Context, q *gen.Queries, r Rule, to string) (RuleInput, []string, error) {
	in := RuleInput{BudgetID: to, MatchAny: r.MatchAny, SetPayee: r.SetPayeeName, SetTransferAccountID: r.SetTransferAccountID}
	if to == r.BudgetID {
		return in, nil, invalid("list", "pick another list: the rule is already in this one")
	}
	name, err := listName(ctx, q, to)
	if err != nil {
		return in, nil, err
	}
	var cats []gen.ListCategoriesRow
	if to != OffBudget {
		all, err := q.ListCategories(ctx)
		if err != nil {
			return in, nil, err
		}
		for _, c := range all {
			if c.BudgetID == to {
				cats = append(cats, c)
			}
		}
	}
	find := func(category, group string) string {
		var ids []string
		inGroup := ""
		for _, c := range cats {
			if strings.EqualFold(c.Name, category) {
				ids = append(ids, c.ID)
				if strings.EqualFold(c.GroupName, group) {
					inGroup = c.ID
				}
			}
		}
		if len(ids) == 1 {
			return ids[0]
		}
		return inGroup
	}
	for _, c := range r.Conditions {
		switch c.Field {
		case "account":
			return in, nil, invalid("list", "the condition on %s can't come along: the account isn't in %s", c.AccountName, name)
		case "category":
			if c.CategoryID = find(c.CategoryName, c.CategoryGroup); c.CategoryID == "" {
				return in, nil, invalid("list", "%s has no category %s for the condition", name, c.CategoryName)
			}
		}
		in.Conditions = append(in.Conditions, c)
	}
	var dropped []string
	if r.SetCategoryID != "" {
		if in.SetCategoryID = find(r.SetCategoryName, r.SetCategoryGroup); in.SetCategoryID == "" {
			dropped = append(dropped, "the category "+r.SetCategoryName)
		}
	}
	if r.SetCardID != "" {
		dropped = append(dropped, "the card "+r.SetCardName)
	}
	if in.SetPayee == "" && in.SetTransferAccountID == "" && in.SetCategoryID == "" {
		return in, nil, invalid("list", "nothing would be left for the rule to do in %s", name)
	}
	return in, dropped, nil
}

// CopyRuleTo copies a rule to the end of another list (see carryRule), and returns
// the copy's id and what it left behind.
func (l *Ledger) CopyRuleTo(ctx context.Context, id, to string) (string, []string, error) {
	newID := NewID()
	var dropped []string
	err := l.inTx(ctx, func(q *gen.Queries) error {
		_, r, err := findRule(ctx, q, id)
		if err != nil {
			return err
		}
		in, d, err := carryRule(ctx, q, r, to)
		if err != nil {
			return err
		}
		dropped = d
		return saveRule(ctx, q, newID, in, true)
	})
	return newID, dropped, err
}

// MoveRuleTo moves a rule to the end of another list (see carryRule), and returns
// what it left behind.
func (l *Ledger) MoveRuleTo(ctx context.Context, id, to string) ([]string, error) {
	var dropped []string
	err := l.inTx(ctx, func(q *gen.Queries) error {
		_, r, err := findRule(ctx, q, id)
		if err != nil {
			return err
		}
		in, d, err := carryRule(ctx, q, r, to)
		if err != nil {
			return err
		}
		dropped = d
		// The old list's conditions go first: a rule can't change lists with them.
		if err := q.DeleteRuleConditions(ctx, id); err != nil {
			return err
		}
		if err := saveRule(ctx, q, id, in, false); err != nil {
			return err
		}
		order, err := q.NextRuleSortOrder(ctx)
		if err != nil {
			return err
		}
		return q.SetRuleSortOrder(ctx, gen.SetRuleSortOrderParams{SortOrder: order, ID: id})
	})
	return dropped, err
}

// RuleChange is what applying a rule would do to one existing transaction.
type RuleChange struct {
	ID, Date, Account     string
	Amount                int64
	Payee, NewPayee       string // NewPayee "" when the payee stays
	Category, NewCategory string // NewCategory "" when the category stays
	Card, NewCard         string // NewCard "" when the card stays
	newPayeeID, newCatID  string
	oldCardID, newCardID  string
}

// RuleChanges lists the existing transactions of its list a rule would change,
// newest first. Transfers, starting balances and locked transactions are never
// changed, and a rule's transfer only happens on new transactions. Unlike on new
// transactions, a category or card already set is replaced.
func (l *Ledger) RuleChanges(ctx context.Context, id string) ([]RuleChange, error) {
	r, err := l.Rule(ctx, id)
	if err != nil {
		return nil, err
	}
	return ruleChanges(ctx, l.q(), r)
}

func ruleChanges(ctx context.Context, q *gen.Queries, r Rule) ([]RuleChange, error) {
	rows, err := q.ListRuleCandidates(ctx)
	if err != nil {
		return nil, err
	}
	var out []RuleChange
	for _, t := range rows {
		if t.BudgetID != r.BudgetID || !r.matches(t.PayeeName, t.Notes, t.AccountID, t.CategoryID) {
			continue
		}
		c := RuleChange{ID: t.ID, Date: t.Date, Account: t.AccountName, Amount: t.Amount, Payee: t.PayeeName, Category: t.CategoryName, Card: t.CardName,
			newPayeeID: t.PayeeID, newCatID: t.CategoryID, oldCardID: t.CardID, newCardID: t.CardID}
		if r.SetPayeeID != "" && r.SetPayeeID != t.PayeeID {
			c.NewPayee, c.newPayeeID = r.SetPayeeName, r.SetPayeeID
		}
		if r.SetCategoryID != "" && r.SetCategoryID != t.CategoryID {
			c.NewCategory, c.newCatID = r.SetCategoryName, r.SetCategoryID
		}
		if r.SetCardID != "" && r.CardAccountID == t.AccountID && r.SetCardID != t.CardID {
			c.NewCard, c.newCardID = r.SetCardName, r.SetCardID
		}
		if c.NewPayee != "" || c.NewCategory != "" || c.NewCard != "" {
			out = append(out, c)
		}
	}
	return out, nil
}

// ApplyRule makes the changes RuleChanges lists, moving the cards' balances, in one
// database transaction, and says how many transactions changed.
func (l *Ledger) ApplyRule(ctx context.Context, id string) (int, error) {
	var n int
	err := l.inTx(ctx, func(q *gen.Queries) error {
		_, r, err := findRule(ctx, q, id)
		if err != nil {
			return err
		}
		changes, err := ruleChanges(ctx, q, r)
		if err != nil {
			return err
		}
		for _, c := range changes {
			err := q.SetTransactionFromRule(ctx, gen.SetTransactionFromRuleParams{
				PayeeID: nullString(c.newPayeeID), CategoryID: nullString(c.newCatID), CardID: nullString(c.newCardID), ID: c.ID,
			})
			if err != nil {
				return err
			}
			if c.newCardID != c.oldCardID {
				if err := moveCard(ctx, q, nullString(c.oldCardID), c.Amount, nullString(c.newCardID), c.Amount); err != nil {
					return err
				}
			}
		}
		n = len(changes)
		return nil
	})
	return n, err
}
