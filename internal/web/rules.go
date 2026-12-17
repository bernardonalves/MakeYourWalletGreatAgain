package web

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"mwga/internal/ledger"
	"mwga/internal/web/views"
)

// rules is Settings > Rules, for every user.
func (s *Server) rules(w http.ResponseWriter, r *http.Request) {
	p, err := s.rulesPage(r)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, views.Rules(p))
}

func (s *Server) rulesPage(r *http.Request) (views.RulesPage, error) {
	rules, err := s.ledger.Rules(r.Context())
	if err != nil {
		return views.RulesPage{}, err
	}
	open, err := s.ledger.OpenBudgets(r.Context())
	return views.RulesPage{Rules: rules, ManyBudgets: len(open) > 1}, err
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
		s.serverError(w, r, err)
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

// newRule is the editor for a new rule. Make a rule (a transaction's editor) fills
// it in with ?payee= and ?category=.
func (s *Server) newRule(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := views.RuleForm{Conditions: []ledger.Condition{{Field: "payee", Op: "contains"}}, SetCategoryID: q.Get("category")}
	if payee := q.Get("payee"); payee != "" {
		f.Conditions = []ledger.Condition{{Field: "payee", Op: "is", Value: payee}}
	}
	s.renderRule(w, r, http.StatusOK, views.RulePage{Form: f})
}

// editRule is a saved rule's editor, with what applying it to existing
// transactions would change.
func (s *Server) editRule(w http.ResponseWriter, r *http.Request) {
	rule, err := s.ledger.Rule(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	p := views.RulePage{Form: views.RuleForm{
		ID: rule.ID, MatchAny: rule.MatchAny, Conditions: rule.Conditions, SetPayee: rule.SetPayeeName, SetCategoryID: rule.SetCategoryID,
	}}
	switch r.URL.Query().Get("done") {
	case "saved":
		p.Notice = "Saved. New transactions get it from now on."
	case "applied":
		p.Notice = "Applied to 1 transaction."
		if n := r.URL.Query().Get("n"); n != "1" {
			p.Notice = "Applied to " + n + " transactions."
		}
	}
	s.renderRule(w, r, http.StatusOK, p)
}

// renderRule fills in the editor's options and, for a saved rule, its changes.
func (s *Server) renderRule(w http.ResponseWriter, r *http.Request, status int, p views.RulePage) {
	o, err := s.ruleOptions(r)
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

func (s *Server) ruleOptions(r *http.Request) (views.RuleOptions, error) {
	ctx := r.Context()
	var o views.RuleOptions
	accounts, err := s.ledger.Accounts(ctx)
	if err != nil {
		return o, err
	}
	for _, a := range accounts {
		if !a.Closed {
			o.Accounts = append(o.Accounts, a)
		}
	}
	payees, err := s.ledger.Payees(ctx)
	if err != nil {
		return o, err
	}
	for _, p := range payees {
		o.Payees = append(o.Payees, p.Name)
	}
	budgets, err := s.ledger.OpenBudgets(ctx)
	if err != nil {
		return o, err
	}
	for _, b := range budgets {
		groups, err := s.ledger.CategoryGroups(ctx, b.ID)
		if err != nil {
			return o, err
		}
		o.Categories = append(o.Categories, views.BudgetCategories{Budget: b, Groups: groups})
	}
	return o, nil
}

// readRuleForm reads the editor: the conditions come as four lists in step (field,
// op, value, account).
func readRuleForm(r *http.Request) views.RuleForm {
	// FormValue parses the form, so r.Form is filled below.
	f := views.RuleForm{
		ID: chi.URLParam(r, "id"), MatchAny: r.FormValue("match") == "any",
		SetPayee: r.FormValue("set_payee"), SetCategoryID: r.FormValue("set_category"),
	}
	at := func(list []string, i int) string {
		if i < len(list) {
			return list[i]
		}
		return ""
	}
	for i, field := range r.Form["field"] {
		f.Conditions = append(f.Conditions, ledger.Condition{
			Field: field, Op: at(r.Form["op"], i), Value: at(r.Form["value"], i), AccountID: at(r.Form["account"], i),
		})
	}
	return f
}

func ruleInput(f views.RuleForm) ledger.RuleInput {
	return ledger.RuleInput{MatchAny: f.MatchAny, Conditions: f.Conditions, SetPayee: f.SetPayee, SetCategoryID: f.SetCategoryID}
}

// ruleForm re-renders the editor's conditions: after a field changes (an account
// row gets the account select), or with add or remove.
func (s *Server) ruleForm(w http.ResponseWriter, r *http.Request) {
	f := readRuleForm(r)
	if r.FormValue("add") != "" {
		f.Conditions = append(f.Conditions, ledger.Condition{Field: "payee", Op: "contains"})
	}
	if i, err := strconv.Atoi(r.FormValue("remove")); err == nil && i >= 0 && i < len(f.Conditions) {
		f.Conditions = append(f.Conditions[:i], f.Conditions[i+1:]...)
	}
	for i, c := range f.Conditions {
		if c.Field != "account" && c.Op == "is" && c.Value == "" && c.AccountID != "" {
			f.Conditions[i].Op = "contains" // a row that just stopped being an account
		}
	}
	o, err := s.ruleOptions(r)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, views.RuleConditions(f, o))
}

func (s *Server) createRule(w http.ResponseWriter, r *http.Request) {
	f := readRuleForm(r)
	id, err := s.ledger.CreateRule(r.Context(), ruleInput(f))
	s.ruleSaved(w, r, f, id, err)
}

func (s *Server) updateRule(w http.ResponseWriter, r *http.Request) {
	f := readRuleForm(r)
	s.ruleSaved(w, r, f, f.ID, s.ledger.UpdateRule(r.Context(), f.ID, ruleInput(f)))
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
