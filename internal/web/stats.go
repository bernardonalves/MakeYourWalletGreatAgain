package web

import (
	"net/http"
	"slices"

	"mwga/internal/ledger"
	"mwga/internal/stats"
	"mwga/internal/web/views"
)

// statsHome opens the current month, keeping ?who=.
func (s *Server) statsHome(w http.ResponseWriter, r *http.Request) {
	url := "/stats/" + s.budget.CurrentMonth()
	if r.URL.RawQuery != "" {
		url += "?" + r.URL.RawQuery
	}
	http.Redirect(w, r, url, http.StatusSeeOther)
}

// statsMonth shows a month as a Sankey for ?who= (everyone, shared or one user).
func (s *Server) statsMonth(w http.ResponseWriter, r *http.Request) {
	month, ok := s.month(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	who := ledger.ParseWho(r.URL.Query().Get("who"))
	b, budgets, err := s.currentBudget(r)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	m, err := s.stats.Month(ctx, b.ID, month, who)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	users, err := s.auth.ListUsers(ctx)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	// The switch offers active users, and anyone with transactions this month.
	choices := []views.WhoChoice{{Label: "Everyone", Who: ledger.All}, {Label: "Shared", Who: ledger.Shared}}
	for _, u := range users {
		if u.Active || slices.Contains(m.Users, u.ID) || ledger.Who(u.ID) == who {
			choices = append(choices, views.WhoChoice{Label: u.Username, Who: ledger.Who(u.ID)})
		}
	}
	s.render(w, r, http.StatusOK, views.Stats(views.StatsPage{Budget: b, Budgets: budgets,
		Month: m, Sankey: stats.Layout(m), Who: who, Choices: choices, Current: s.budget.CurrentMonth(),
	}))
}
