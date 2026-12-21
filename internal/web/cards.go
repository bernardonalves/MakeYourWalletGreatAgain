package web

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"mwga/internal/ledger"
	"mwga/internal/web/views"
)

// cardsSection re-renders the account page's cards section (Cancel on its forms).
func (s *Server) cardsSection(w http.ResponseWriter, r *http.Request) {
	a, cards, err := s.accountCards(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, views.CardsSection(a, cards))
}

func (s *Server) editCardBalances(w http.ResponseWriter, r *http.Request) {
	a, cards, err := s.accountCards(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	values := map[string]string{}
	for _, c := range cards {
		values[c.ID] = ledger.FormatPlain(c.Balance)
	}
	s.render(w, r, http.StatusOK, views.CardBalancesForm(a, cards, values, ""))
}

// saveCardBalances sets every card's balance at once; the form comes back with the
// typed values and the error when they don't parse or don't add up.
func (s *Server) saveCardBalances(w http.ResponseWriter, r *http.Request) {
	a, cards, err := s.accountCards(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	values, balances := map[string]string{}, map[string]int64{}
	for _, c := range cards {
		values[c.ID] = r.FormValue("balance_" + c.ID)
		if err != nil {
			continue
		}
		if balances[c.ID], err = ledger.ParseAmount(values[c.ID]); err != nil {
			err = &ledger.ValidationError{Field: "cards", Msg: c.Name + ": " + validationMsg(err)}
		}
	}
	if err == nil {
		err = s.ledger.SetCardBalances(r.Context(), a.ID, balances)
	}
	if msg := validationMsg(err); msg != "" {
		s.render(w, r, http.StatusUnprocessableEntity, views.CardBalancesForm(a, cards, values, msg))
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.cardsSection(w, r)
}

func (s *Server) moveMoneyForm(w http.ResponseWriter, r *http.Request) {
	a, cards, err := s.accountCards(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, views.MoveMoneyForm(a, cards, views.MoveMoney{}))
}

// moveMoney moves an amount between two cards; the form comes back with the typed
// values and the error when it can't.
func (s *Server) moveMoney(w http.ResponseWriter, r *http.Request) {
	a, cards, err := s.accountCards(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	f := views.MoveMoney{From: r.FormValue("from"), To: r.FormValue("to"), Amount: r.FormValue("amount")}
	amount, err := ledger.ParseAmount(f.Amount)
	if err == nil {
		err = s.ledger.MoveBetweenCards(r.Context(), a.ID, f.From, f.To, amount)
	}
	if f.Error = validationMsg(err); f.Error != "" {
		s.render(w, r, http.StatusUnprocessableEntity, views.MoveMoneyForm(a, cards, f))
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.cardsSection(w, r)
}

func (s *Server) accountCards(r *http.Request) (ledger.Account, []ledger.Card, error) {
	a, err := s.ledger.Account(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		return a, nil, err
	}
	cards, err := s.ledger.Cards(r.Context(), a.ID)
	return a, cards, err
}

func (s *Server) createCard(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	_, err := s.ledger.CreateCard(r.Context(), id, r.FormValue("name"))
	s.cardSetting(w, r, id, err)
}

func (s *Server) renameCard(w http.ResponseWriter, r *http.Request) {
	c, err := s.ledger.Card(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.cardSetting(w, r, c.AccountID, s.ledger.RenameCard(r.Context(), c.ID, r.FormValue("name")))
}

func (s *Server) deleteCard(w http.ResponseWriter, r *http.Request) {
	c, err := s.ledger.Card(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.cardSetting(w, r, c.AccountID, s.ledger.DeleteCard(r.Context(), c.ID))
}

// cardSetting re-renders the register with the account settings open, where cards
// are managed, showing a validation error there.
func (s *Server) cardSetting(w http.ResponseWriter, r *http.Request, accountID string, err error) {
	if msg := validationMsg(err); msg != "" {
		s.renderRegisterBody(w, r, http.StatusUnprocessableEntity, accountID, 1, views.RegisterPage{SettingsOpen: true, AccountError: msg})
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.renderRegisterBody(w, r, http.StatusOK, accountID, 1, views.RegisterPage{SettingsOpen: true})
}
