package web

import (
	"net/http"

	"github.com/a-h/templ"

	"mwga/internal/auth"
	"mwga/internal/ledger"
	"mwga/internal/web/views"
)

// newTransactionPage is the phone's Add tab. The account defaults to ?account=, else
// the first open on-budget account, else the first open one.
func (s *Server) newTransactionPage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	accounts, err := s.ledger.Accounts(ctx)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	open := views.OpenAccounts(accounts)
	account := r.URL.Query().Get("account")
	for _, a := range open {
		if account == "" && a.OnBudget {
			account = a.ID
		}
	}
	if account == "" && len(open) > 0 {
		account = open[0].ID
	}
	form := views.TxForm{ID: ledger.NewID(), AccountID: account, Date: s.ledger.Today(), Kind: "expense", Cleared: true,
		ForUserID: whoValue(currentUser(r).ID)}
	opts, err := s.formOptions(r, account)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, views.AddTransaction(views.AddPage{Form: form, Options: opts}))
}

// addTransaction saves and answers with a fresh form for the same account, date and kind.
func (s *Server) addTransaction(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	form := readTxForm(r)
	in, err := s.txInput(r, form)
	if err == nil {
		_, _, err = s.ledger.CreateTransaction(ctx, in)
	}
	page := views.AddPage{Form: form}
	status := http.StatusOK
	if msg := validationMsg(err); msg != "" {
		page.Form.Error, status = msg, http.StatusUnprocessableEntity
	} else if err != nil {
		s.serverError(w, r, err)
		return
	} else {
		a, err := s.ledger.Account(ctx, form.AccountID)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		page.AddedAmount, page.AddedAccount = in.Amount, a.Name
		page.Form = views.TxForm{ID: ledger.NewID(), AccountID: form.AccountID, Date: form.Date, Kind: form.Kind, Cleared: true,
			ForUserID: whoValue(currentUser(r).ID)}
	}
	if page.Options, err = s.formOptions(r, form.AccountID); err != nil {
		s.serverError(w, r, err)
		return
	}
	side, err := s.sidebarAccounts(ctx, "", "")
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, status, templ.Join(views.AddBody(page), side))
}

// transactionFields re-renders the inputs after the account changes, keeping what was typed.
func (s *Server) transactionFields(w http.ResponseWriter, r *http.Request) {
	form := readTxForm(r)
	opts, err := s.formOptions(r, form.AccountID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, views.TxFields(form, opts, true))
}

func (s *Server) settings(w http.ResponseWriter, r *http.Request) {
	u, _ := r.Context().Value(userKey{}).(auth.User)
	s.render(w, r, http.StatusOK, views.Settings(u.Username, u.Admin))
}
