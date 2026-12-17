package ledger

import (
	"context"
	"fmt"
	"strings"

	"mwga/internal/db/gen"
)

// Rules fill in new transactions: a rule whose conditions match renames the payee
// and sets the category. See docs/specs/phase-3.md.

// Condition compares one field of a transaction, ignoring case: the payee name as
// typed or the notes (is, contains, starts_with a text), or the account (is).
type Condition struct {
	Field       string // "payee", "notes" or "account"
	Op          string // "is", "contains" or "starts_with"
	Value       string // payee and notes
	AccountID   string // account
	AccountName string
}

var (
	ruleFields = map[string]bool{"payee": true, "notes": true, "account": true}
	ruleOps    = map[string]bool{"is": true, "contains": true, "starts_with": true}
)

func (c Condition) matches(payee, notes, accountID string) bool {
	if c.Field == "account" {
		return c.AccountID == accountID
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
	MatchAny   bool // any condition; false: all of them
	Conditions []Condition
	// Actions: either may be empty, not both.
	SetPayeeID, SetPayeeName       string
	SetCategoryID, SetCategoryName string
	CategoryBudgetID               string // the budget of SetCategoryID
	CategoryBudgetName             string
}

func (r Rule) matches(payee, notes, accountID string) bool {
	if len(r.Conditions) == 0 {
		return false
	}
	for _, c := range r.Conditions {
		ok := c.matches(payee, notes, accountID)
		if ok && r.MatchAny {
			return true
		}
		if !ok && !r.MatchAny {
			return false
		}
	}
	return !r.MatchAny
}

// setsCategoryIn says whether the rule's category applies to a transaction in account a: an
// on-budget account of the category's budget.
func (r Rule) setsCategoryIn(a Account) bool {
	return r.SetCategoryID != "" && a.OnBudget && a.BudgetID == r.CategoryBudgetID
}

// RuleInput is a rule as the editor saves it. SetPayee is a payee name, created
// when mwga doesn't have it yet.
type RuleInput struct {
	MatchAny      bool
	Conditions    []Condition
	SetPayee      string
	SetCategoryID string
}

func rulesCount(n int64) string {
	if n == 1 {
		return "1 rule"
	}
	return fmt.Sprintf("%d rules", n)
}

func (l *Ledger) Rules(ctx context.Context) ([]Rule, error) {
	return loadRules(ctx, l.q())
}

func (l *Ledger) Rule(ctx context.Context, id string) (Rule, error) {
	_, r, err := findRule(ctx, l.q(), id)
	return r, err
}

// findRule returns every rule, in order, and the one with id.
func findRule(ctx context.Context, q *gen.Queries, id string) ([]Rule, Rule, error) {
	rules, err := loadRules(ctx, q)
	if err != nil {
		return nil, Rule{}, err
	}
	for _, r := range rules {
		if r.ID == id {
			return rules, r, nil
		}
	}
	return nil, Rule{}, ErrNotFound
}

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
		byRule[c.RuleID] = append(byRule[c.RuleID], Condition{Field: c.Field, Op: c.Op, Value: c.Value, AccountID: c.AccountID, AccountName: c.AccountName})
	}
	out := make([]Rule, len(rows))
	for i, r := range rows {
		out[i] = Rule{
			ID: r.ID, MatchAny: r.MatchAny == 1, Conditions: byRule[r.ID],
			SetPayeeID: r.SetPayeeID, SetPayeeName: r.SetPayeeName,
			SetCategoryID: r.SetCategoryID, SetCategoryName: r.SetCategoryName,
			CategoryBudgetID: r.CategoryBudgetID, CategoryBudgetName: r.CategoryBudgetName,
		}
	}
	return out, nil
}

// applyRules runs the rules on a new transaction (one of CreateTransaction's
// inputs or a CSV row): rules that rename the payee first, then the rest, each in
// list order, every rule seeing the payee as renamed so far. For each field the
// first rule that sets it wins. The payee is always renamed; the category is set
// only when none was picked, and only in an on-budget account of its budget.
func applyRules(rules []Rule, payee, notes string, a Account, category string) (string, string) {
	renamed := false
	for _, renames := range []bool{true, false} {
		for _, r := range rules {
			if (r.SetPayeeID != "") != renames || !r.matches(payee, notes, a.ID) {
				continue
			}
			if r.SetPayeeID != "" && !renamed {
				payee, renamed = r.SetPayeeName, true
			}
			if category == "" && r.setsCategoryIn(a) {
				category = r.SetCategoryID
			}
		}
	}
	return payee, category
}

func validRule(ctx context.Context, q *gen.Queries, in RuleInput) (RuleInput, error) {
	var conds []Condition
	for _, c := range in.Conditions {
		c.Value = strings.TrimSpace(c.Value)
		if c.Field == "account" {
			c.Op = "is"
		}
		if !ruleFields[c.Field] || !ruleOps[c.Op] {
			return in, invalid("conditions", "unknown condition")
		}
		if c.Field == "account" {
			if c.AccountID == "" {
				continue
			}
			if _, err := loadAccount(ctx, q, c.AccountID); err != nil {
				return in, invalid("conditions", "unknown account")
			}
			c.Value = ""
		} else {
			if c.Value == "" {
				continue
			}
			c.AccountID = ""
		}
		conds = append(conds, c)
	}
	if len(conds) == 0 {
		return in, invalid("conditions", "add a condition: what the rule looks for")
	}
	in.Conditions = conds
	in.SetPayee = strings.TrimSpace(in.SetPayee)
	if in.SetPayee == "" && in.SetCategoryID == "" {
		return in, invalid("actions", "pick a payee or a category: what the rule does")
	}
	if in.SetCategoryID != "" {
		if _, err := categoryBudget(ctx, q, in.SetCategoryID); err != nil {
			return in, invalid("actions", "unknown category")
		}
	}
	return in, nil
}

// CreateRule adds a rule at the end of the list.
func (l *Ledger) CreateRule(ctx context.Context, in RuleInput) (string, error) {
	id := NewID()
	return id, l.inTx(ctx, func(q *gen.Queries) error {
		return saveRule(ctx, q, id, in, true)
	})
}

func (l *Ledger) UpdateRule(ctx context.Context, id string, in RuleInput) error {
	return l.inTx(ctx, func(q *gen.Queries) error {
		if _, _, err := findRule(ctx, q, id); err != nil {
			return err
		}
		return saveRule(ctx, q, id, in, false)
	})
}

// saveRule writes a rule's match mode, actions and conditions, as a new rule or over
// what it had.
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
				ID: id, MatchAny: boolInt(in.MatchAny), SetPayeeID: nullString(payeeID), SetCategoryID: nullString(in.SetCategoryID), SortOrder: order,
			})
		}
		if err != nil {
			return err
		}
	} else {
		err = q.UpdateRule(ctx, gen.UpdateRuleParams{
			MatchAny: boolInt(in.MatchAny), SetPayeeID: nullString(payeeID), SetCategoryID: nullString(in.SetCategoryID), ID: id,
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
			ID: NewID(), RuleID: id, Field: c.Field, Op: c.Op, Value: c.Value, AccountID: nullString(c.AccountID), Position: int64(i),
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

// MoveRule moves a rule one place up or down the list.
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

// RuleChange is what applying a rule would do to one existing transaction.
type RuleChange struct {
	ID, Date, Account     string
	Amount                int64
	Payee, NewPayee       string // NewPayee "" when the payee stays
	Category, NewCategory string // NewCategory "" when the category stays
	newPayeeID, newCatID  string
}

// RuleChanges lists the existing transactions a rule would change, newest first.
// Transfers, starting balances and locked transactions are never changed. Unlike on
// new transactions, a category already set is replaced.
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
		if !r.matches(t.PayeeName, t.Notes, t.AccountID) {
			continue
		}
		c := RuleChange{ID: t.ID, Date: t.Date, Account: t.AccountName, Amount: t.Amount, Payee: t.PayeeName, Category: t.CategoryName,
			newPayeeID: t.PayeeID, newCatID: t.CategoryID}
		if r.SetPayeeID != "" && r.SetPayeeID != t.PayeeID {
			c.NewPayee, c.newPayeeID = r.SetPayeeName, r.SetPayeeID
		}
		a := Account{ID: t.AccountID, OnBudget: t.OnBudget == 1, BudgetID: t.BudgetID}
		if r.setsCategoryIn(a) && r.SetCategoryID != t.CategoryID {
			c.NewCategory, c.newCatID = r.SetCategoryName, r.SetCategoryID
		}
		if c.NewPayee != "" || c.NewCategory != "" {
			out = append(out, c)
		}
	}
	return out, nil
}

// ApplyRule makes the changes RuleChanges lists, in one database transaction, and
// says how many transactions changed.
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
			err := q.SetTransactionPayeeAndCategory(ctx, gen.SetTransactionPayeeAndCategoryParams{
				PayeeID: nullString(c.newPayeeID), CategoryID: nullString(c.newCatID), ID: c.ID,
			})
			if err != nil {
				return err
			}
		}
		n = len(changes)
		return nil
	})
	return n, err
}
