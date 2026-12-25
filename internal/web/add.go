package web

import (
	"net/http"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/google/uuid"

	"mwga/internal/auth"
	"mwga/internal/ledger"
	"mwga/internal/web/views"
)

// newTransactionPage is the phone's Add tab. The account defaults to ?account=, else
// the first open on-budget account, else the first open one. The Android app's payment
// prompts fill the form from the query too: id, amount, payee, date and cleared=0.
// A value that doesn't fit falls back to the default; Save validates the rest.
func (s *Server) newTransactionPage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	accounts, err := s.ledger.Accounts(ctx)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	open := views.OpenAccounts(accounts)
	q := r.URL.Query()
	account := q.Get("account")
	for _, a := range open {
		if account == "" && a.OnBudget {
			account = a.ID
		}
	}
	if account == "" && len(open) > 0 {
		account = open[0].ID
	}
	form := views.TxForm{ID: ledger.NewID(), AccountID: account, Date: s.ledger.Today(), Kind: "expense",
		Amount: q.Get("amount"), Payee: strings.TrimSpace(q.Get("payee")), Cleared: q.Get("cleared") != "0",
		ForUserID: whoValue(currentUser(r).ID)}
	if id, err := uuid.Parse(q.Get("id")); err == nil {
		form.ID = id.String()
	}
	if _, err := time.Parse(ledger.DateLayout, q.Get("date")); err == nil {
		form.Date = q.Get("date")
	}
	opts, err := s.formOptions(r, account)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, views.AddTransaction(views.AddPage{Form: form, Options: opts}))
}

// addTransaction saves and answers with a fresh form for the same account, date and kind.
// An id that is already saved adds nothing and says so, with what was saved under it.
func (s *Server) addTransaction(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	form := readTxForm(r)
	in, err := s.txInput(r, form)
	var id string
	created := true
	if err == nil {
		id, created, err = s.ledger.CreateTransaction(ctx, in)
	}
	if err == nil && !created {
		var t ledger.Transaction
		if t, err = s.ledger.Transaction(ctx, id); err == nil {
			in.Amount, in.AccountID = t.Amount, t.AccountID
		}
	}
	page := views.AddPage{Form: form}
	status := http.StatusOK
	if msg := validationMsg(err); msg != "" {
		page.Form.Error, status = msg, http.StatusUnprocessableEntity
	} else if err != nil {
		s.serverError(w, r, err)
		return
	} else {
		a, err := s.ledger.Account(ctx, in.AccountID)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		page.AddedAmount, page.AddedAccount, page.AlreadyAdded = in.Amount, a.Name, !created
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
