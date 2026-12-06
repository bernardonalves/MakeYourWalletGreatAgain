package web

import (
	"net/http"
	"strings"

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
	v, err := s.budget.Month(r.Context(), month)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, views.BudgetMonth(views.BudgetPage{View: v, Current: s.budget.CurrentMonth()}))
}

func (s *Server) budgetEditPage(w http.ResponseWriter, r *http.Request) {
	month, ok := s.month(w, r)
	if !ok {
		return
	}
	s.renderBudgetEdit(w, r, http.StatusOK, month, nil, "")
}

func (s *Server) renderBudgetEdit(w http.ResponseWriter, r *http.Request, status int, month string, values map[string]string, errMsg string) {
	v, err := s.budget.Month(r.Context(), month)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, status, views.BudgetEdit(views.BudgetPage{View: v, Current: s.budget.CurrentMonth(), Values: values, Error: errMsg}))
}

// saveBudget reads one amount per visible category ("b_<id>"); empty means zero.
func (s *Server) saveBudget(w http.ResponseWriter, r *http.Request) {
	month, ok := s.month(w, r)
	if !ok {
		return
	}
	v, err := s.budget.Month(r.Context(), month)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	values := map[string]string{}
	amounts := map[string]int64{}
	var bad []string
	for _, g := range v.Groups {
		for _, c := range g.Categories {
			raw := strings.TrimSpace(r.FormValue("b_" + c.ID))
			values[c.ID] = raw
			if raw == "" {
				amounts[c.ID] = 0
				continue
			}
			cents, err := ledger.ParseAmount(raw)
			if err != nil {
				bad = append(bad, c.Name)
				continue
			}
			amounts[c.ID] = cents
		}
	}
	if len(bad) > 0 {
		s.renderBudgetEdit(w, r, http.StatusUnprocessableEntity, month, values, "Not a valid amount: "+strings.Join(bad, ", "))
		return
	}
	if err := s.budget.SetBudgets(r.Context(), month, amounts); err != nil {
		s.fail(w, r, err)
		return
	}
	http.Redirect(w, r, "/budget/"+month, http.StatusSeeOther)
}

func (s *Server) budgetAction(w http.ResponseWriter, r *http.Request) {
	month, ok := s.month(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	var err error
	switch chi.URLParam(r, "action") {
	case "copy-last-month":
		err = s.budget.CopyLastMonth(ctx, month)
	case "avg-3":
		err = s.budget.SetAverage(ctx, month, 3)
	case "avg-6":
		err = s.budget.SetAverage(ctx, month, 6)
	case "avg-12":
		err = s.budget.SetAverage(ctx, month, 12)
	case "zero":
		err = s.budget.Zero(ctx, month)
	default:
		err = ledger.ErrNotFound
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	http.Redirect(w, r, "/budget/"+month+"/edit", http.StatusSeeOther)
}

func (s *Server) budgetCategoryPage(w http.ResponseWriter, r *http.Request) {
	month, ok := s.month(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	c, err := s.budget.Category(ctx, month, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	g, err := s.ledger.CategoryGroup(ctx, c.GroupID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	last, err := s.budget.Category(ctx, budget.AddMonths(month, -1), id)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	avgs, err := s.budget.Averages(ctx, month, id, c.IsIncome)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	txs, err := s.budget.Transactions(ctx, month, id)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, views.BudgetCategory(views.BudgetCategoryPage{
		Month: month, Current: s.budget.CurrentMonth(), Category: c, GroupName: g.Name,
		LastMonth: last.Budgeted, Averages: avgs, Transactions: txs, Error: r.URL.Query().Get("error"),
	}))
}

func (s *Server) budgetCategory(w http.ResponseWriter, r *http.Request) {
	month, ok := s.month(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	back := "/budget/" + month + "/categories/" + id
	var err error
	switch op := r.FormValue("op"); op {
	case "save":
		var cents int64
		if raw := strings.TrimSpace(r.FormValue("amount")); raw != "" {
			cents, err = ledger.ParseAmount(raw)
		}
		if err == nil {
			err = s.budget.SetBudgets(ctx, month, map[string]int64{id: cents})
		}
	case "last", "avg3", "avg6", "avg12", "year-end":
		err = s.budget.Fill(ctx, month, id, op)
	case "rollover-on", "rollover-off":
		err = s.budget.SetRollover(ctx, month, id, op == "rollover-on")
	default:
		err = ledger.ErrNotFound
	}
	s.back(w, r, back, err)
}
