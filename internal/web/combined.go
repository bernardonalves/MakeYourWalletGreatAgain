package web

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"

	"github.com/a-h/templ"

	"mwga/internal/ledger"
	"mwga/internal/web/views"
)

// combined is the combined view: every on-budget account's transactions, filtered by
// repeated ?who=, ?group= and ?category= parameters. A filter change answers with
// only the list; the back button's full-page request gets the whole page. Opening a
// budget's view picks that budget for the other pages too.
func (s *Server) combined(w http.ResponseWriter, r *http.Request) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	p, err := s.combinedPage(r, r.URL.Query(), page)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if r.URL.Query().Get("budget") != "" {
		s.rememberBudget(w, p.Budget)
	}
	if partial(r) {
		s.render(w, r, http.StatusOK, views.CombinedFiltered(p))
		return
	}
	s.render(w, r, http.StatusOK, views.Combined(p))
}

// renderCombinedBody re-renders the whole view after an edit made in it, with the
// sidebar's balances out of band.
func (s *Server) renderCombinedBody(w http.ResponseWriter, r *http.Request, q url.Values, page int) {
	p, err := s.combinedPage(r, q, page)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	side, err := s.sidebarAccounts(r.Context(), "on-budget", p.Budget.ID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, templ.Join(views.CombinedBody(p), side))
}

// combinedPage is the view for ?budget= (the current budget if it's missing).
func (s *Server) combinedPage(r *http.Request, q url.Values, page int) (views.CombinedPage, error) {
	ctx := r.Context()
	b, _, err := s.currentBudget(r)
	if err != nil {
		return views.CombinedPage{}, err
	}
	if id := q.Get("budget"); id != "" && id != b.ID {
		if b, err = s.ledger.Budget(ctx, id); err != nil {
			return views.CombinedPage{}, err
		}
	}
	f, query := combinedFilter(q)
	if page < 1 {
		page = 1
	}
	rows, count, total, err := s.ledger.BudgetRegister(ctx, b.ID, f, page)
	if err != nil {
		return views.CombinedPage{}, err
	}
	groups, err := s.ledger.CategoryGroups(ctx, b.ID)
	if err != nil {
		return views.CombinedPage{}, err
	}
	users, err := s.auth.ListUsers(ctx)
	if err != nil {
		return views.CombinedPage{}, err
	}
	var choices []views.WhoChoice
	if len(users) > 1 { // nobody to choose between otherwise
		choices = append(choices, views.WhoChoice{Label: "Shared", Who: ledger.Shared})
		for _, u := range users {
			if u.Active || slices.Contains(f.Who, ledger.Who(u.ID)) {
				choices = append(choices, views.WhoChoice{Label: u.Username, Who: ledger.Who(u.ID)})
			}
		}
	}
	return views.CombinedPage{
		Budget: b, Rows: rows, Count: count, Total: total, Page: page, Pages: (count + ledger.PageSize - 1) / ledger.PageSize,
		Filter: f, Choices: choices, Groups: groups, Query: query, From: combinedFrom(page, b.ID, query),
	}, nil
}

// combinedFilter reads the filters: who ("shared" or a user id), group ids, and
// category ids or "none" (uncategorized), each repeatable. query is them again as URL
// parameters, for page links and the editor's section.
func combinedFilter(q url.Values) (ledger.RegisterFilter, string) {
	var f ledger.RegisterFilter
	v := url.Values{}
	for _, s := range q["who"] {
		if w := ledger.ParseWho(s); w != ledger.All && !slices.Contains(f.Who, w) {
			f.Who = append(f.Who, w)
			v.Add("who", w.String())
		}
	}
	for _, s := range q["group"] {
		if s != "" && !slices.Contains(f.GroupIDs, s) {
			f.GroupIDs = append(f.GroupIDs, s)
			v.Add("group", s)
		}
	}
	for _, s := range q["category"] {
		switch {
		case s == "none" && !f.Uncategorized:
			f.Uncategorized = true
			v.Add("category", s)
		case s != "" && s != "none" && !slices.Contains(f.CategoryIDs, s):
			f.CategoryIDs = append(f.CategoryIDs, s)
			v.Add("category", s)
		}
	}
	return f, v.Encode()
}

// combinedFrom names the combined view's section, so an inline edit re-renders it
// with the same budget, filters and page: "combined:<page>:<budget and filters>".
func combinedFrom(page int, budgetID, query string) string {
	v, _ := url.ParseQuery(query)
	v.Set("budget", budgetID)
	return fmt.Sprintf("combined:%d:%s", page, v.Encode())
}
