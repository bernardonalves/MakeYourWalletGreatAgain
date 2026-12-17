package web

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/a-h/templ"
	"github.com/go-chi/chi/v5"

	"mwga/internal/auth"
	"mwga/internal/ledger"
	"mwga/internal/web/views"
)

// A "from" value names the page section an inline editor lives in, so saving can
// re-render it: "register:<account id>:<page>", "budget:<month>:<category id>" or
// "combined:<page>:<filters>" (see combinedFrom).
func registerFrom(accountID string, page int) string {
	return fmt.Sprintf("register:%s:%d", accountID, page)
}

// renderFrom re-renders the section named by from and retargets the htmx swap to it.
func (s *Server) renderFrom(w http.ResponseWriter, r *http.Request, from string) {
	parts := strings.SplitN(from, ":", 3)
	if len(parts) != 3 {
		http.Error(w, "bad from", http.StatusBadRequest)
		return
	}
	w.Header().Set("HX-Reswap", "outerHTML")
	switch parts[0] {
	case "budget":
		w.Header().Set("HX-Retarget", "#budget")
		s.renderBudgetBody(w, r, http.StatusOK, parts[1], parts[2])
	case "register":
		page, _ := strconv.Atoi(parts[2])
		w.Header().Set("HX-Retarget", "#register")
		s.renderRegisterBody(w, r, http.StatusOK, parts[1], page, views.RegisterPage{})
	case "combined":
		page, _ := strconv.Atoi(parts[1])
		filters, _ := url.ParseQuery(parts[2])
		w.Header().Set("HX-Retarget", "#register")
		s.renderCombinedBody(w, r, filters, page)
	default:
		http.Error(w, "bad from", http.StatusBadRequest)
	}
}

func (s *Server) refresh(w http.ResponseWriter, r *http.Request) {
	s.renderFrom(w, r, r.URL.Query().Get("from"))
}

// createTransaction re-renders the register with an empty form that keeps the date
// and kind, or with the typed values and the error.
func (s *Server) createTransaction(w http.ResponseWriter, r *http.Request) {
	form := readTxForm(r)
	in, err := s.txInput(r, form)
	if err == nil {
		_, _, err = s.ledger.CreateTransaction(r.Context(), in)
	}
	if msg := validationMsg(err); msg != "" {
		form.Error = msg
		s.renderRegisterBody(w, r, http.StatusUnprocessableEntity, form.AccountID, 1, views.RegisterPage{Form: form, AddOpen: true})
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	next := views.TxForm{ID: ledger.NewID(), AccountID: form.AccountID, Date: form.Date, Kind: form.Kind, Cleared: true, Focus: true,
		ForUserID: whoValue(currentUser(r).ID)}
	s.renderRegisterBody(w, r, http.StatusOK, form.AccountID, 1, views.RegisterPage{Form: next, AddOpen: true})
}

func (s *Server) editTransaction(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	t, err := s.ledger.Transaction(ctx, chi.URLParam(r, "id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if t.Reconciled {
		s.render(w, r, http.StatusOK, views.TxLocked(t.ID, r.URL.Query().Get("from")))
		return
	}
	form := views.TxForm{
		ID: t.ID, AccountID: t.AccountID, Date: t.Date, Kind: "expense", Amount: ledger.FormatPlain(t.Amount),
		Payee: t.PayeeName, CategoryID: t.CategoryID, CardID: t.CardID, ForUserID: whoValue(t.ForUserID), Notes: t.Notes,
		Cleared: t.Cleared, AddedBy: t.CreatedByName,
		From: r.URL.Query().Get("from"),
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
		form.Payee = views.TransferPrefix + other.Name
	}
	s.renderTxEditor(w, r, http.StatusOK, form)
}

func (s *Server) renderTxEditor(w http.ResponseWriter, r *http.Request, status int, form views.TxForm) {
	opts, err := s.formOptions(r, form.AccountID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, status, views.TxEditor(form, opts))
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
		form.Error, form.AddedBy = msg, old.CreatedByName
		s.renderTxEditor(w, r, http.StatusUnprocessableEntity, form)
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.renderFrom(w, r, form.From)
}

func (s *Server) deleteTransaction(w http.ResponseWriter, r *http.Request) {
	if err := s.ledger.DeleteTransaction(r.Context(), chi.URLParam(r, "id")); err != nil {
		s.fail(w, r, err)
		return
	}
	s.renderFrom(w, r, r.URL.Query().Get("from"))
}

// setCleared flips one row's cleared check and updates the account's cleared total.
func (s *Server) setCleared(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	if err := s.ledger.SetCleared(ctx, id, r.FormValue("cleared") == "1"); err != nil {
		s.fail(w, r, err)
		return
	}
	t, err := s.ledger.Transaction(ctx, id)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	a, err := s.ledger.Account(ctx, t.AccountID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	row, err := s.ledger.RegisterRow(ctx, id)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	// The combined view has no account header, so no cleared total to update.
	from := r.URL.Query().Get("from")
	if strings.HasPrefix(from, "combined:") {
		s.render(w, r, http.StatusOK, views.TxRow(row, views.RowView{From: from, ShowAccount: true}))
		return
	}
	s.render(w, r, http.StatusOK, templ.Join(
		views.TxRow(row, views.RowView{From: from, OffBudget: !a.OnBudget}),
		views.ClearedBalance(a.ClearedBalance, true),
	))
}

// whoValue is a transaction's who as the form sends it: "" for shared.
func whoValue(id int64) string {
	if id == 0 {
		return ""
	}
	return strconv.FormatInt(id, 10)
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
		CardID:     r.FormValue("card_id"),
		ForUserID:  r.FormValue("for_user_id"),
		Notes:      strings.TrimSpace(r.FormValue("notes")),
		Cleared:    r.FormValue("cleared") != "",
		From:       r.FormValue("from"),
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
		CategoryID: f.CategoryID, CardID: f.CardID, Notes: f.Notes, Cleared: f.Cleared,
		PayeeName: f.Payee,
	}
	if f.ForUserID != "" {
		if in.ForUserID, err = strconv.ParseInt(f.ForUserID, 10, 64); err != nil {
			return in, &ledger.ValidationError{Field: "who", Msg: "unknown user"}
		}
	}
	if u, ok := r.Context().Value(userKey{}).(auth.User); ok {
		in.CreatedBy = u.ID // kept only when creating; edits leave it alone
	}
	if name, ok := strings.CutPrefix(f.Payee, views.TransferPrefix); ok {
		a, err := s.ledger.ResolveAccount(r.Context(), strings.TrimSpace(name))
		if err == nil {
			in.TransferAccountID, in.PayeeName = a.ID, ""
		} else if !errors.Is(err, ledger.ErrNotFound) {
			return in, err
		}
	}
	return in, nil
}

// formOptions lists payee suggestions (transfer targets first), categories, open accounts and their cards.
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
			o.Transfers = append(o.Transfers, a.Name)
		}
	}
	payees, err := s.ledger.Payees(ctx)
	if err != nil {
		return o, err
	}
	for _, p := range payees {
		o.Payees = append(o.Payees, p.Name)
	}
	if o.Cards, err = s.ledger.OpenCards(ctx); err != nil {
		return o, err
	}
	if o.Users, err = s.auth.ListUsers(ctx); err != nil {
		return o, err
	}
	// The categories of the account's budget (none for an off-budget account).
	if a, err := s.ledger.Account(ctx, accountID); err == nil && a.BudgetID != "" {
		if o.Groups, err = s.ledger.CategoryGroups(ctx, a.BudgetID); err != nil {
			return o, err
		}
	}
	return o, err
}

func validationMsg(err error) string {
	var ve *ledger.ValidationError
	if errors.As(err, &ve) {
		return ve.Msg
	}
	return ""
}
