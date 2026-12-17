package web

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"mwga/internal/ledger"
	"mwga/internal/web/views"
)

// reconcilePage asks for each card's balance, or the account's without cards.
func (s *Server) reconcilePage(w http.ResponseWriter, r *http.Request) {
	p, err := s.reconcileForm(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, views.Reconcile(p))
}

func (s *Server) reconcileForm(r *http.Request) (views.ReconcilePage, error) {
	ctx := r.Context()
	a, err := s.ledger.Account(ctx, chi.URLParam(r, "id"))
	if err != nil {
		return views.ReconcilePage{}, err
	}
	cards, err := s.ledger.Cards(ctx, a.ID)
	return views.ReconcilePage{Account: a, Cards: cards, Typed: map[string]string{}}, err
}

// reconcile checks the typed balances. A match locks the account's transactions and
// goes back to the account; otherwise the form comes back with the differences.
func (s *Server) reconcile(w http.ResponseWriter, r *http.Request) {
	p, err := s.reconcileForm(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	fields := map[string]string{"balance": ""} // form field -> card id
	if len(p.Cards) > 0 {
		fields = map[string]string{}
		for _, c := range p.Cards {
			fields["card_"+c.ID] = c.ID
		}
	}
	typed := map[string]int64{}
	for field, cardID := range fields {
		raw := strings.TrimSpace(r.FormValue(field))
		p.Typed[field] = raw
		v, err := ledger.ParseAmount(raw)
		if raw == "" || err != nil {
			p.Error = "Type every balance as an amount, like 1234.56."
			continue
		}
		typed[cardID] = v
	}
	if p.Error == "" {
		check, err := s.ledger.Reconcile(r.Context(), p.Account.ID, typed, currentUser(r).ID)
		if msg := validationMsg(err); msg != "" {
			p.Error = msg
		} else if err != nil {
			s.serverError(w, r, err)
			return
		} else if check.Matched {
			http.Redirect(w, r, "/accounts/"+p.Account.ID, http.StatusSeeOther)
			return
		}
		p.Check = &check
	}
	s.render(w, r, http.StatusUnprocessableEntity, views.Reconcile(p))
}

// unlock unlocks one transaction and re-renders where it was listed, or with edit=1
// opens its editor.
func (s *Server) unlock(w http.ResponseWriter, r *http.Request) {
	if err := s.ledger.Unlock(r.Context(), chi.URLParam(r, "id")); err != nil {
		s.fail(w, r, err)
		return
	}
	if r.URL.Query().Get("edit") == "1" {
		s.editTransaction(w, r)
		return
	}
	s.renderFrom(w, r, r.URL.Query().Get("from"))
}
