package web

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/a-h/templ"

	"mwga/internal/ledger"
	"mwga/internal/web/views"
)

// combined is the combined view: every on-budget account's transactions, filtered by
// ?who= and ?category=. A filter change swaps only the list.
func (s *Server) combined(w http.ResponseWriter, r *http.Request) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	s.renderCombined(w, r, r.URL.Query(), page, partial(r))
}

// renderCombined renders the view for the filters in q, the whole page or only
// #register. After an edit (from a "combined:" section) the sidebar's balances
// update out of band.
func (s *Server) renderCombined(w http.ResponseWriter, r *http.Request, q url.Values, page int, body bool) {
	ctx := r.Context()
	f, category, query := combinedFilter(q)
	if page < 1 {
		page = 1
	}
	rows, count, total, err := s.ledger.OnBudgetRegister(ctx, f, page)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	groups, err := s.ledger.CategoryGroups(ctx)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	users, err := s.auth.ListUsers(ctx)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	choices := []views.WhoChoice{{Label: "Everyone", Who: ledger.All}, {Label: "Shared", Who: ledger.Shared}}
	for _, u := range users {
		if u.Active || ledger.Who(u.ID) == f.Who {
			choices = append(choices, views.WhoChoice{Label: u.Username, Who: ledger.Who(u.ID)})
		}
	}
	if len(users) < 2 {
		choices = choices[:2] // nobody to choose between: the Who filter hides
	}
	p := views.CombinedPage{
		Rows: rows, Count: count, Total: total, Page: page, Pages: (count + ledger.PageSize - 1) / ledger.PageSize,
		Who: f.Who, Category: category, Choices: choices, Groups: groups, Query: query, From: combinedFrom(page, query),
	}
	if !body {
		s.render(w, r, http.StatusOK, views.Combined(p))
		return
	}
	if !strings.HasPrefix(r.URL.Path, "/accounts/on-budget") {
		side, err := s.sidebarAccounts(ctx, "on-budget")
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		s.render(w, r, http.StatusOK, templ.Join(views.CombinedBody(p), side))
		return
	}
	s.render(w, r, http.StatusOK, views.CombinedBody(p))
}

// combinedFilter reads the filters: who, and category as "" (all), "none"
// (uncategorized), "group:<id>" or a category id. query is them again as URL
// parameters, without the defaults, for page links and the editor's section.
func combinedFilter(q url.Values) (f ledger.RegisterFilter, category, query string) {
	f.Who = ledger.ParseWho(q.Get("who"))
	category = q.Get("category")
	switch {
	case category == "none":
		f.Uncategorized = true
	case strings.HasPrefix(category, "group:"):
		f.GroupID = strings.TrimPrefix(category, "group:")
	default:
		f.CategoryID = category
	}
	v := url.Values{}
	if f.Who != ledger.All {
		v.Set("who", f.Who.String())
	}
	if category != "" {
		v.Set("category", category)
	}
	return f, category, v.Encode()
}

// combinedFrom names the combined view's section, so an inline edit re-renders it
// with the same filters and page: "combined:<page>:<filters>".
func combinedFrom(page int, query string) string {
	return fmt.Sprintf("combined:%d:%s", page, query)
}
