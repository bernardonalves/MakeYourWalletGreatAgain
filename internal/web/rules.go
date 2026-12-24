package web

import (
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"mwga/internal/ledger"
	"mwga/internal/web/views"
)

// ruleLists are the open budgets, then Off budget, as the Rules page's switch
// shows them.
func (s *Server) ruleLists(r *http.Request) ([]views.RuleList, error) {
	open, err := s.ledger.OpenBudgets(r.Context())
	if err != nil {
		return nil, err
	}
	var out []views.RuleList
	for _, b := range open {
		out = append(out, views.RuleList{ID: b.ID, Name: b.Name})
	}
	return append(out, views.RuleList{ID: ledger.OffBudget, Name: "Off budget"}), nil
}

// ruleList is the list a request names (list=<budget id> or list=off), or the
// current budget's.
func (s *Server) ruleList(r *http.Request, lists []views.RuleList) (views.RuleList, error) {
	if v := r.FormValue("list"); v != "" {
		for _, l := range lists {
			if views.ListParam(l.ID) == v {
				return l, nil
			}
		}
		return views.RuleList{}, ledger.ErrNotFound
	}
	b, _, err := s.currentBudget(r)
	return views.RuleList{ID: b.ID, Name: b.Name}, err
}

// rules is Settings > Rules, for every user: one list's rules. Opening a budget's
// list picks that budget for the other pages too; Off budget leaves it.
func (s *Server) rules(w http.ResponseWriter, r *http.Request) {
	p, err := s.rulesPage(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if r.FormValue("list") != "" && p.List.ID != ledger.OffBudget {
		s.rememberBudget(w, ledger.Budget{ID: p.List.ID})
	}
	s.render(w, r, http.StatusOK, views.Rules(p))
}

func (s *Server) rulesPage(r *http.Request) (views.RulesPage, error) {
	lists, err := s.ruleLists(r)
	if err != nil {
		return views.RulesPage{}, err
	}
	list, err := s.ruleList(r, lists)
	if err != nil {
		return views.RulesPage{}, err
	}
	rules, err := s.ledger.Rules(r.Context(), list.ID)
	return views.RulesPage{Rules: rules, Lists: lists, List: list}, err
}

// rulesChanged re-renders #rules after a move or a delete.
func (s *Server) rulesChanged(w http.ResponseWriter, r *http.Request, err error) {
	status, msg := http.StatusOK, validationMsg(err)
	if msg != "" {
		status = http.StatusUnprocessableEntity
	} else if err != nil {
		s.fail(w, r, err)
		return
	}
	p, err := s.rulesPage(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	p.Error = msg
	s.render(w, r, status, views.RulesBody(p))
}

func (s *Server) moveRule(w http.ResponseWriter, r *http.Request) {
	s.rulesChanged(w, r, s.ledger.MoveRule(r.Context(), chi.URLParam(r, "id"), r.FormValue("dir") == "up"))
}

func (s *Server) deleteRule(w http.ResponseWriter, r *http.Request) {
	s.rulesChanged(w, r, s.ledger.DeleteRule(r.Context(), chi.URLParam(r, "id")))
}

// newRule is the editor for a new rule in ?list=. Make a rule (a transaction's
// editor) fills it in with ?payee= and ?category=.
func (s *Server) newRule(w http.ResponseWriter, r *http.Request) {
	lists, err := s.ruleLists(r)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	list, err := s.ruleList(r, lists)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	q := r.URL.Query()
	f := views.RuleForm{List: list, Conditions: []ledger.Condition{{Field: "payee", Op: "contains"}}}
	if list.ID != ledger.OffBudget {
		f.SetCategoryID = q.Get("category")
	}
	if payee := q.Get("payee"); payee != "" {
		f.Conditions = []ledger.Condition{{Field: "payee", Op: "is", Value: payee}}
	}
	s.renderRule(w, r, http.StatusOK, views.RulePage{Form: f})
}

// editRule is a saved rule's editor, with what applying it to existing
// transactions would change.
func (s *Server) editRule(w http.ResponseWriter, r *http.Request) {
	f, err := s.savedRuleForm(r, chi.URLParam(r, "id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	p, list := views.RulePage{Form: f}, f.List
	// The notice is made of fixed words and a number, never of text from the link.
	q := r.URL.Query()
	var left []string
	for _, d := range q["dropped"] {
		if (d == "category" || d == "card") && !slices.Contains(left, "its "+d) {
			left = append(left, "its "+d)
		}
	}
	without := ""
	if len(left) > 0 {
		without = ", without " + strings.Join(left, " and ") + ". Add what it needs from this list"
	}
	switch q.Get("done") {
	case "saved":
		p.Notice = "Saved. New transactions get it from now on."
	case "applied":
		p.Notice = "Applied to 1 transaction."
		if n, _ := strconv.Atoi(q.Get("n")); n != 1 {
			p.Notice = "Applied to " + strconv.Itoa(n) + " transactions."
		}
	case "copied":
		p.Notice = "Copied to " + list.Name + without + "."
	case "moved":
		p.Notice = "Moved to " + list.Name + without + "."
	}
	s.renderRule(w, r, http.StatusOK, p)
}

// savedRuleForm is a saved rule as its editor shows it.
func (s *Server) savedRuleForm(r *http.Request, id string) (views.RuleForm, error) {
	rule, err := s.ledger.Rule(r.Context(), id)
	if err != nil {
		return views.RuleForm{}, err
	}
	list := views.RuleList{ID: rule.BudgetID, Name: "Off budget"}
	if rule.BudgetID != ledger.OffBudget {
		b, err := s.ledger.Budget(r.Context(), rule.BudgetID)
		if err != nil {
			return views.RuleForm{}, err
		}
		list.Name = b.Name
	}
	f := views.RuleForm{
		ID: rule.ID, List: list, MatchAny: rule.MatchAny, Conditions: rule.Conditions,
		SetPayee: rule.SetPayeeName, SetCategoryID: rule.SetCategoryID, SetCardID: rule.SetCardID,
	}
	if rule.SetTransferAccountID != "" {
		f.SetPayee = views.TransferPrefix + rule.SetTransferAccountName
	}
	return f, nil
}

// renderRule fills in the editor's options and, for a saved rule, its changes.
func (s *Server) renderRule(w http.ResponseWriter, r *http.Request, status int, p views.RulePage) {
	o, err := s.ruleOptions(r, p.Form.List.ID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	p.Options = o
	if p.Form.ID != "" {
		if p.Changes, err = s.ledger.RuleChanges(r.Context(), p.Form.ID); err != nil {
			s.serverError(w, r, err)
			return
		}
	}
	s.render(w, r, status, views.RuleEditor(p))
}

// ruleOptions are what a list's rules can use: its open accounts and their cards,
// its budget's categories, every payee, every open account to transfer to, and the
// other lists to copy or move to.
func (s *Server) ruleOptions(r *http.Request, list string) (views.RuleOptions, error) {
	ctx := r.Context()
	var o views.RuleOptions
	accounts, err := s.ledger.Accounts(ctx)
	if err != nil {
		return o, err
	}
	for _, a := range accounts {
		if !a.Closed {
			o.Transfers = append(o.Transfers, a.Name)
		}
		if a.Closed || a.BudgetID != list {
			continue
		}
		o.Accounts = append(o.Accounts, a)
		cards, err := s.ledger.Cards(ctx, a.ID)
		if err != nil {
			return o, err
		}
		if len(cards) > 0 {
			o.Cards = append(o.Cards, views.AccountCards{Account: a, Cards: cards})
		}
	}
	payees, err := s.ledger.Payees(ctx)
	if err != nil {
		return o, err
	}
	for _, p := range payees {
		o.Payees = append(o.Payees, p.Name)
	}
	if list != ledger.OffBudget {
		if o.Groups, err = s.ledger.CategoryGroups(ctx, list); err != nil {
			return o, err
		}
	}
	o.Lists, err = s.ruleLists(r)
	return o, err
}

// readRuleForm reads the editor: the conditions come as five lists in step (field,
// op, value, account, category).
func (s *Server) readRuleForm(r *http.Request) (views.RuleForm, error) {
	// FormValue parses the form, so r.Form is filled below.
	f := views.RuleForm{
		ID: chi.URLParam(r, "id"), MatchAny: r.FormValue("match") == "any",
		SetPayee: r.FormValue("set_payee"), SetCategoryID: r.FormValue("set_category"), SetCardID: r.FormValue("set_card"),
	}
	lists, err := s.ruleLists(r)
	if err != nil {
		return f, err
	}
	if f.List, err = s.ruleList(r, lists); err != nil {
		return f, err
	}
	at := func(list []string, i int) string {
		if i < len(list) {
			return list[i]
		}
		return ""
	}
	for i, field := range r.Form["field"] {
		f.Conditions = append(f.Conditions, ledger.Condition{
			Field: field, Op: at(r.Form["op"], i), Value: at(r.Form["value"], i),
			AccountID: at(r.Form["account"], i), CategoryID: at(r.Form["category"], i),
		})
	}
	return f, nil
}

// ruleInput is the editor's rule for the ledger: a payee "Transfer: <account>"
// makes a transfer to that account.
func (s *Server) ruleInput(r *http.Request, f views.RuleForm) (ledger.RuleInput, error) {
	in := ledger.RuleInput{
		BudgetID: f.List.ID, MatchAny: f.MatchAny, Conditions: f.Conditions,
		SetPayee: f.SetPayee, SetCategoryID: f.SetCategoryID, SetCardID: f.SetCardID,
	}
	name, ok := strings.CutPrefix(strings.TrimSpace(f.SetPayee), views.TransferPrefix)
	if !ok {
		return in, nil
	}
	name = strings.TrimSpace(name)
	a, err := s.ledger.ResolveAccount(r.Context(), name)
	if errors.Is(err, ledger.ErrNotFound) || err == nil && a.Closed {
		return in, &ledger.ValidationError{Field: "actions", Msg: "no open account named " + name}
	}
	in.SetPayee, in.SetTransferAccountID = "", a.ID
	return in, err
}

// ruleForm re-renders the editor's conditions: after a field changes (an account or
// category row gets its select), or with add or remove.
func (s *Server) ruleForm(w http.ResponseWriter, r *http.Request) {
	f, err := s.readRuleForm(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if r.FormValue("add") != "" {
		f.Conditions = append(f.Conditions, ledger.Condition{Field: "payee", Op: "contains"})
	}
	if i, err := strconv.Atoi(r.FormValue("remove")); err == nil && i >= 0 && i < len(f.Conditions) {
		f.Conditions = append(f.Conditions[:i], f.Conditions[i+1:]...)
	}
	for i, c := range f.Conditions {
		if c.Field != "account" && c.Field != "category" && c.Op == "is" && c.Value == "" && (c.AccountID != "" || c.CategoryID != "") {
			f.Conditions[i].Op = "contains" // a row that just stopped being an account or a category
		}
	}
	o, err := s.ruleOptions(r, f.List.ID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, views.RuleConditions(f, o))
}

func (s *Server) createRule(w http.ResponseWriter, r *http.Request) {
	f, err := s.readRuleForm(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	in, err := s.ruleInput(r, f)
	id := ""
	if err == nil {
		id, err = s.ledger.CreateRule(r.Context(), in)
	}
	s.ruleSaved(w, r, f, id, err)
}

func (s *Server) updateRule(w http.ResponseWriter, r *http.Request) {
	f, err := s.readRuleForm(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	in, err := s.ruleInput(r, f)
	if err == nil {
		err = s.ledger.UpdateRule(r.Context(), f.ID, in)
	}
	s.ruleSaved(w, r, f, f.ID, err)
}

// ruleSaved goes to the saved rule's page, or shows the editor again with the error.
func (s *Server) ruleSaved(w http.ResponseWriter, r *http.Request, f views.RuleForm, id string, err error) {
	if msg := validationMsg(err); msg != "" {
		s.renderRule(w, r, http.StatusUnprocessableEntity, views.RulePage{Form: f, Error: msg})
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	http.Redirect(w, r, "/rules/"+id+"?done=saved", http.StatusSeeOther)
}

func (s *Server) applyRule(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	n, err := s.ledger.ApplyRule(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	http.Redirect(w, r, "/rules/"+id+"?done=applied&n="+strconv.Itoa(n), http.StatusSeeOther)
}

// copyRule and moveRuleTo send a rule to the list in to=, then open it there. When
// it can't go, the rule's page shows why.
func (s *Server) copyRule(w http.ResponseWriter, r *http.Request) {
	s.sendRule(w, r, true)
}

func (s *Server) moveRuleTo(w http.ResponseWriter, r *http.Request) {
	s.sendRule(w, r, false)
}

func (s *Server) sendRule(w http.ResponseWriter, r *http.Request, asCopy bool) {
	id := chi.URLParam(r, "id")
	to := r.FormValue("to")
	if to == "off" {
		to = ledger.OffBudget
	}
	var dropped []string
	var err error
	done, at := "moved", id
	if asCopy {
		done = "copied"
		at, dropped, err = s.ledger.CopyRuleTo(r.Context(), id, to)
	} else {
		dropped, err = s.ledger.MoveRuleTo(r.Context(), id, to)
	}
	if msg := validationMsg(err); msg != "" {
		f, err := s.savedRuleForm(r, id)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		s.renderRule(w, r, http.StatusUnprocessableEntity, views.RulePage{Form: f, Error: msg})
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	// The rule's page says which kind of action stayed behind, not its name.
	q := url.Values{"done": {done}}
	for _, d := range dropped {
		kind := "category"
		if strings.HasPrefix(d, "the card ") {
			kind = "card"
		}
		q.Add("dropped", kind)
	}
	http.Redirect(w, r, "/rules/"+at+"?"+q.Encode(), http.StatusSeeOther)
}
