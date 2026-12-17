package web

import (
	"context"
	"net/http"
	"strings"

	"github.com/a-h/templ"
	"github.com/go-chi/chi/v5"

	"mwga/internal/budget"
	"mwga/internal/ledger"
	"mwga/internal/web/views"
)

// month reads the {month} URL parameter; an invalid month is a 404.
func (s *Server) month(w http.ResponseWriter, r *http.Request) (string, bool) {
	m, err := budget.ParseMonth(chi.URLParam(r, "month"))
	if err != nil || m != chi.URLParam(r, "month") {
		s.fail(w, r, ledger.ErrNotFound)
		return "", false
	}
	return m, true
}

func (s *Server) budgetHome(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/budget/"+s.budget.CurrentMonth(), http.StatusSeeOther)
}

func (s *Server) budgetMonth(w http.ResponseWriter, r *http.Request) {
	month, ok := s.month(w, r)
	if !ok {
		return
	}
	p, err := s.budgetPage(r, month, "")
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, views.BudgetMonth(p))
}

// renderBudgetBody renders the #budget section with one category's details open (or none).
func (s *Server) renderBudgetBody(w http.ResponseWriter, r *http.Request, status int, month, open string) {
	if _, err := budget.ParseMonth(month); err != nil {
		s.fail(w, r, ledger.ErrNotFound)
		return
	}
	p, err := s.budgetPage(r, month, open)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	side, err := s.sidebarAccounts(r.Context(), "", "")
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, status, templ.Join(views.BudgetBody(p), side))
}

// budgetPage is one budget's month: the budget an open category belongs to, else
// the one the page's requests name (budget=, see BudgetBody), else the current one.
func (s *Server) budgetPage(r *http.Request, month, open string) (views.BudgetPage, error) {
	ctx := r.Context()
	p := views.BudgetPage{Current: s.budget.CurrentMonth(), Open: open}
	b, budgets, err := s.budgetFor(r, open)
	if err != nil {
		return p, err
	}
	p.Budget, p.Budgets, p.Budgeting = b, budgets, b.Budgeting
	if p.View, err = s.budget.Month(ctx, b.ID, month); err != nil {
		return p, err
	}
	if open == "" {
		return p, nil
	}
	c, err := s.budget.Category(ctx, month, open)
	if err != nil {
		return p, err
	}
	p.Detail, err = s.categoryDetail(ctx, month, c)
	return p, err
}

func (s *Server) categoryDetail(ctx context.Context, month string, c budget.CategoryMonth) (views.CategoryDetail, error) {
	var d views.CategoryDetail
	last, err := s.budget.Category(ctx, budget.AddMonths(month, -1), c.ID)
	if err != nil {
		return d, err
	}
	d.LastMonth = last.Budgeted
	if d.Averages, err = s.budget.Averages(ctx, month, c.ID, c.IsIncome); err != nil {
		return d, err
	}
	d.Transactions, err = s.budget.Transactions(ctx, month, c.ID)
	return d, err
}

func (s *Server) budgetAction(w http.ResponseWriter, r *http.Request) {
	month, ok := s.month(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	b, _, err := s.budgetFor(r, "")
	if err != nil {
		s.fail(w, r, err)
		return
	}
	switch chi.URLParam(r, "action") {
	case "copy-last-month":
		err = s.budget.CopyLastMonth(ctx, b.ID, month)
	case "avg-3":
		err = s.budget.SetAverage(ctx, b.ID, month, 3)
	case "avg-6":
		err = s.budget.SetAverage(ctx, b.ID, month, 6)
	case "avg-12":
		err = s.budget.SetAverage(ctx, b.ID, month, 12)
	case "zero":
		err = s.budget.Zero(ctx, b.ID, month)
	default:
		err = ledger.ErrNotFound
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.renderBudgetBody(w, r, http.StatusOK, month, "")
}

// setBudgeting turns budgeting each category on or off and re-renders the month
// with the settings still open.
func (s *Server) setBudgeting(w http.ResponseWriter, r *http.Request) {
	month, ok := s.month(w, r)
	if !ok {
		return
	}
	b, _, err := s.budgetFor(r, "")
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.budget.SetBudgeting(r.Context(), b.ID, r.FormValue("on") == "1"); err != nil {
		s.serverError(w, r, err)
		return
	}
	p, err := s.budgetPage(r, month, "")
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	p.SettingsOpen = true
	s.render(w, r, http.StatusOK, views.BudgetBody(p))
}

// categoryRow toggles a category's details (?open=true|false).
func (s *Server) categoryRow(w http.ResponseWriter, r *http.Request) {
	month, ok := s.month(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	c, err := s.budget.Category(ctx, month, chi.URLParam(r, "id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	open := r.URL.Query().Get("open") == "true"
	b, _, err := s.budgetFor(r, c.ID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	var d views.CategoryDetail
	if open {
		if d, err = s.categoryDetail(ctx, month, c); err != nil {
			s.serverError(w, r, err)
			return
		}
	}
	s.render(w, r, http.StatusOK, views.CategoryRow(month, c, open, d, b.Budgeting))
}

// budgetCategory handles one category: "save" stores the typed amount and answers
// with out-of-band updates for the row, its group and the summary; the fill and
// rollover operations re-render the whole month with the details kept open.
func (s *Server) budgetCategory(w http.ResponseWriter, r *http.Request) {
	month, ok := s.month(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	var err error
	switch op := r.FormValue("op"); op {
	case "save":
		var cents int64
		if raw := strings.TrimSpace(r.FormValue("amount")); raw != "" {
			if cents, err = ledger.ParseAmount(raw); err != nil {
				s.renderBudgetUpdates(w, r, http.StatusUnprocessableEntity, month, id, validationMsg(err))
				return
			}
		}
		b, _, err := s.budgetFor(r, id)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if err := s.budget.SetBudgets(ctx, b.ID, month, map[string]int64{id: cents}); err != nil {
			s.fail(w, r, err)
			return
		}
		s.renderBudgetUpdates(w, r, http.StatusOK, month, id, "")
		return
	case "last", "avg3", "avg6", "avg12", "year-end":
		err = s.budget.Fill(ctx, month, id, op)
	case "rollover-on", "rollover-off":
		err = s.budget.SetRollover(ctx, month, id, op == "rollover-on")
	default:
		err = ledger.ErrNotFound
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.renderBudgetBody(w, r, http.StatusOK, month, id)
}

func (s *Server) renderBudgetUpdates(w http.ResponseWriter, r *http.Request, status int, month, id, errMsg string) {
	b, _, err := s.budgetFor(r, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	v, err := s.budget.Month(r.Context(), b.ID, month)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	// Only budget inputs send these updates, and they exist only while budgeting.
	parts := []templ.Component{views.BudgetSummary(v, true, true)}
	for _, g := range v.Groups {
		for _, c := range g.Categories {
			if c.ID == id {
				parts = append(parts, views.GroupTotal(g, true, true), views.CategoryStats(c, errMsg, true))
			}
		}
	}
	s.render(w, r, status, templ.Join(parts...))
}
