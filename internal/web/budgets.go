package web

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"mwga/internal/ledger"
	"mwga/internal/web/views"
)

// budgetCookie remembers, per browser, the budget last picked on any page: the one
// the Budget, Statistics, Categories and Rules pages and the Combined view show.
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
	b, err := s.ledger.Budget(r.Context(), r.FormValue("budget"))
	if err != nil || b.Closed {
		s.fail(w, r, ledger.ErrNotFound)
		return
	}
	s.rememberBudget(w, b)
	back := r.FormValue("back")
	if !localPath(back) {
		back = "/budget"
	}
	http.Redirect(w, r, back, http.StatusSeeOther)
}

// localPath is a path on this site: it starts with one "/", and holds no '\' or
// control character, which browsers turn into "/" or drop: "/\evil.example" and
// "/<tab>/evil.example" both lead to //evil.example.
func localPath(p string) bool {
	bad := func(c rune) bool { return c == '\\' || c < 0x20 || c == 0x7f }
	return strings.HasPrefix(p, "/") && !strings.HasPrefix(p, "//") && !strings.ContainsFunc(p, bad)
}

// rememberBudget makes b the budget this browser's pages show, from the next request
// on. A closed budget is not remembered.
func (s *Server) rememberBudget(w http.ResponseWriter, b ledger.Budget) {
	if b.Closed {
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: budgetCookie, Value: b.ID, Path: "/", MaxAge: 365 * 24 * 60 * 60,
		HttpOnly: true, Secure: !s.Dev, SameSite: http.SameSiteLaxMode,
	})
}

// budgets is Settings > Budgets, for the admin.
func (s *Server) budgets(w http.ResponseWriter, r *http.Request) {
	p, err := s.budgetsPage(r)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, views.Budgets(p))
}

// budgetsChanged re-renders #budgets after a change, with a validation error at the top.
func (s *Server) budgetsChanged(w http.ResponseWriter, r *http.Request, err error) {
	status, msg := http.StatusOK, validationMsg(err)
	if msg != "" {
		status = http.StatusUnprocessableEntity
	} else if err != nil {
		s.fail(w, r, err)
		return
	}
	p, err := s.budgetsPage(r)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	p.Error = msg
	s.render(w, r, status, views.BudgetsBody(p))
}

func (s *Server) budgetsPage(r *http.Request) (views.BudgetsPage, error) {
	all, err := s.ledger.Budgets(r.Context())
	if err != nil {
		return views.BudgetsPage{}, err
	}
	empty, err := s.ledger.EmptyBudgets(r.Context())
	return views.BudgetsPage{Budgets: all, Empty: empty}, err
}

func (s *Server) createBudget(w http.ResponseWriter, r *http.Request) {
	_, err := s.ledger.CreateBudget(r.Context(), r.FormValue("name"))
	s.budgetsChanged(w, r, err)
}

func (s *Server) renameBudget(w http.ResponseWriter, r *http.Request) {
	s.budgetsChanged(w, r, s.ledger.RenameBudget(r.Context(), chi.URLParam(r, "id"), r.FormValue("name")))
}

func (s *Server) moveBudget(w http.ResponseWriter, r *http.Request) {
	s.budgetsChanged(w, r, s.ledger.MoveBudget(r.Context(), chi.URLParam(r, "id"), r.FormValue("dir") == "up"))
}

func (s *Server) closeBudget(w http.ResponseWriter, r *http.Request) {
	s.budgetsChanged(w, r, s.ledger.CloseBudget(r.Context(), chi.URLParam(r, "id")))
}

func (s *Server) reopenBudget(w http.ResponseWriter, r *http.Request) {
	s.budgetsChanged(w, r, s.ledger.ReopenBudget(r.Context(), chi.URLParam(r, "id")))
}

// copyPage picks another budget's categories to copy into {id}; ?from= picks the
// budget to copy from (the first other one if missing).
func (s *Server) copyPage(w http.ResponseWriter, r *http.Request) {
	p, err := s.copyPageFor(r, r.URL.Query().Get("from"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, views.CopyCategories(p))
}

func (s *Server) copyPageFor(r *http.Request, from string) (views.CopyPage, error) {
	ctx := r.Context()
	to, err := s.ledger.Budget(ctx, chi.URLParam(r, "id"))
	if err != nil {
		return views.CopyPage{}, err
	}
	all, err := s.ledger.Budgets(ctx)
	if err != nil {
		return views.CopyPage{}, err
	}
	p := views.CopyPage{To: to}
	for _, b := range all {
		if b.ID != to.ID {
			p.Sources = append(p.Sources, b)
			if b.ID == from || (from == "" && p.From.ID == "") {
				p.From = b
			}
		}
	}
	if p.From.ID != "" {
		p.Groups, err = s.ledger.CategoryGroups(ctx, p.From.ID)
	}
	return p, err
}

// copyCategories copies the ticked categories and goes back to Settings > Budgets,
// saying what was added and what was already there.
func (s *Server) copyCategories(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	to, from := chi.URLParam(r, "id"), r.FormValue("from")
	res, err := s.ledger.CopyCategories(ctx, from, to, r.Form["category"])
	if msg := validationMsg(err); msg != "" || (err == nil && len(r.Form["category"]) == 0) {
		if msg == "" {
			msg = "Tick the categories to copy."
		}
		p, perr := s.copyPageFor(r, from)
		if perr != nil {
			s.fail(w, r, perr)
			return
		}
		p.Error = msg
		s.render(w, r, http.StatusUnprocessableEntity, views.CopyCategories(p))
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	all, err := s.ledger.Budgets(ctx)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, views.Budgets(views.BudgetsPage{Budgets: all, Notice: copyNotice(res)}))
}

func copyNotice(res ledger.CopyResult) string {
	msg := fmt.Sprintf("Copied %d %s and %d %s.", res.Groups, plural(res.Groups, "group", "groups"), res.Categories, plural(res.Categories, "category", "categories"))
	if skipped := res.SkippedGroups + res.SkippedCategories; skipped > 0 {
		msg += fmt.Sprintf(" Already there: %d %s and %d %s.", res.SkippedGroups, plural(res.SkippedGroups, "group", "groups"),
			res.SkippedCategories, plural(res.SkippedCategories, "category", "categories"))
	}
	return msg
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
