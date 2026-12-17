package web

import (
	"errors"
	"net/http"
	"strings"

	"mwga/internal/ledger"
)

// budgetCookie remembers, per browser, which budget the Budget, Statistics and
// Categories pages show.
const budgetCookie = "mwga_budget"

// currentBudget is the budget those pages show: the one picked in this browser, or
// the first open budget. It also returns the open budgets, for the selector.
func (s *Server) currentBudget(r *http.Request) (ledger.Budget, []ledger.Budget, error) {
	open, err := s.ledger.OpenBudgets(r.Context())
	if err != nil {
		return ledger.Budget{}, nil, err
	}
	if len(open) == 0 {
		return ledger.Budget{}, nil, errors.New("no open budget") // closing the last one is refused
	}
	if c, err := r.Cookie(budgetCookie); err == nil {
		for _, b := range open {
			if b.ID == c.Value {
				return b, open, nil
			}
		}
	}
	return open[0], open, nil
}

// budgetFor is the budget a request acts on: the one categoryID belongs to; else the
// one the request names (budget=, which the Budget page's requests carry, so a tab
// keeps acting on the budget it shows); else the current one.
func (s *Server) budgetFor(r *http.Request, categoryID string) (ledger.Budget, []ledger.Budget, error) {
	current, open, err := s.currentBudget(r)
	if err != nil {
		return current, open, err
	}
	id := r.FormValue("budget")
	if categoryID != "" {
		if id, err = s.ledger.CategoryBudget(r.Context(), categoryID); err != nil {
			return current, open, err
		}
	}
	if id == "" || id == current.ID {
		return current, open, nil
	}
	b, err := s.ledger.Budget(r.Context(), id)
	return b, open, err
}

// pickBudget is the selector: it remembers the budget picked and goes back to the
// page it was on.
func (s *Server) pickBudget(w http.ResponseWriter, r *http.Request) {
	id := r.FormValue("budget")
	if b, err := s.ledger.Budget(r.Context(), id); err != nil || b.Closed {
		s.fail(w, r, ledger.ErrNotFound)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: budgetCookie, Value: id, Path: "/", MaxAge: 365 * 24 * 60 * 60,
		HttpOnly: true, Secure: !s.Dev, SameSite: http.SameSiteLaxMode,
	})
	back := r.FormValue("back")
	if !strings.HasPrefix(back, "/") || strings.HasPrefix(back, "//") {
		back = "/budget"
	}
	http.Redirect(w, r, back, http.StatusSeeOther)
}
