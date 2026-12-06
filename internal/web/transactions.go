package web

import (
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"mwga/internal/ledger"
	"mwga/internal/web/views"
)

const transferPrefix = "Transfer: "

func (s *Server) createTransaction(w http.ResponseWriter, r *http.Request) {
	form := readTxForm(r)
	in, err := s.txInput(r, form)
	if err == nil {
		_, _, err = s.ledger.CreateTransaction(r.Context(), in)
	}
	if msg := validationMsg(err); msg != "" {
		form.Error = msg
		s.renderRegister(w, r, http.StatusUnprocessableEntity, form.AccountID, 1, form)
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	http.Redirect(w, r, "/accounts/"+form.AccountID, http.StatusSeeOther)
}

func (s *Server) editTransactionPage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	t, err := s.ledger.Transaction(ctx, chi.URLParam(r, "id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	form := views.TxForm{
		ID: t.ID, AccountID: t.AccountID, Date: t.Date, Kind: "expense", Amount: ledger.FormatPlain(t.Amount),
		Payee: t.PayeeName, CategoryID: t.CategoryID, Notes: t.Notes, Cleared: t.Cleared,
	}
	if t.Amount > 0 {
		form.Kind = "income"
	}
	if t.TransferAccountID != "" {
		other, err := s.ledger.Account(ctx, t.TransferAccountID)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		form.Payee = transferPrefix + other.Name
	}
	s.renderEditTransaction(w, r, http.StatusOK, form, t.Reconciled)
}

func (s *Server) renderEditTransaction(w http.ResponseWriter, r *http.Request, status int, form views.TxForm, reconciled bool) {
	opts, err := s.formOptions(r, "")
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, status, views.EditTransaction(form, opts, reconciled))
}

func (s *Server) updateTransaction(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	form := readTxForm(r)
	form.ID = chi.URLParam(r, "id")
	old, err := s.ledger.Transaction(ctx, form.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	in, err := s.txInput(r, form)
	if err == nil {
		err = s.ledger.UpdateTransaction(ctx, form.ID, in)
	}
	if msg := validationMsg(err); msg != "" {
		form.Error = msg
		s.renderEditTransaction(w, r, http.StatusUnprocessableEntity, form, old.Reconciled)
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	http.Redirect(w, r, "/accounts/"+in.AccountID, http.StatusSeeOther)
}

func (s *Server) deleteTransaction(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	t, err := s.ledger.Transaction(ctx, chi.URLParam(r, "id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.ledger.DeleteTransaction(ctx, t.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	http.Redirect(w, r, "/accounts/"+t.AccountID, http.StatusSeeOther)
}

func readTxForm(r *http.Request) views.TxForm {
	return views.TxForm{
		ID:         r.FormValue("id"),
		AccountID:  r.FormValue("account_id"),
		Date:       r.FormValue("date"),
		Kind:       r.FormValue("kind"),
		Amount:     r.FormValue("amount"),
		Payee:      strings.TrimSpace(r.FormValue("payee")),
		CategoryID: r.FormValue("category_id"),
		Notes:      strings.TrimSpace(r.FormValue("notes")),
		Cleared:    r.FormValue("cleared") != "",
	}
}

// txInput turns form values into a ledger input. The amount is entered without a
// sign (the iPhone decimal keypad has no minus key); "kind" decides the sign.
// A payee of "Transfer: <account name>" makes a transfer.
func (s *Server) txInput(r *http.Request, f views.TxForm) (ledger.TxInput, error) {
	cents, err := ledger.ParseAmount(f.Amount)
	if err != nil {
		return ledger.TxInput{}, err
	}
	if cents < 0 {
		cents = -cents
	}
	if f.Kind != "income" {
		cents = -cents
	}
	in := ledger.TxInput{
		ID: f.ID, AccountID: f.AccountID, Date: f.Date, Amount: cents,
		CategoryID: f.CategoryID, Notes: f.Notes, Cleared: f.Cleared, PayeeName: f.Payee,
	}
	if name, ok := strings.CutPrefix(f.Payee, transferPrefix); ok {
		a, err := s.ledger.ResolveAccount(r.Context(), strings.TrimSpace(name))
		if err == nil {
			in.TransferAccountID, in.PayeeName = a.ID, ""
		} else if !errors.Is(err, ledger.ErrNotFound) {
			return in, err
		}
	}
	return in, nil
}

// formOptions lists payee suggestions (transfer targets first), categories and open accounts.
func (s *Server) formOptions(r *http.Request, accountID string) (views.FormOptions, error) {
	ctx := r.Context()
	var o views.FormOptions
	accounts, err := s.ledger.Accounts(ctx)
	if err != nil {
		return o, err
	}
	for _, a := range accounts {
		if a.Closed {
			continue
		}
		o.Accounts = append(o.Accounts, a)
		if a.ID != accountID {
			o.Payees = append(o.Payees, transferPrefix+a.Name)
		}
	}
	payees, err := s.ledger.Payees(ctx)
	if err != nil {
		return o, err
	}
	for _, p := range payees {
		o.Payees = append(o.Payees, p.Name)
	}
	o.Groups, err = s.ledger.CategoryGroups(ctx)
	return o, err
}

func validationMsg(err error) string {
	var ve *ledger.ValidationError
	if errors.As(err, &ve) {
		return ve.Msg
	}
	return ""
}
