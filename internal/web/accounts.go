package web

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"mwga/internal/ledger"
	"mwga/internal/web/views"
)

func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	accounts, err := s.ledger.Accounts(r.Context())
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	for _, a := range accounts {
		if !a.Closed {
			http.Redirect(w, r, "/accounts/"+a.ID, http.StatusSeeOther)
			return
		}
	}
	http.Redirect(w, r, "/accounts/new", http.StatusSeeOther)
}

func (s *Server) accounts(w http.ResponseWriter, r *http.Request) {
	accounts, err := s.ledger.Accounts(r.Context())
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, views.Accounts(accounts))
}

func (s *Server) newAccountPage(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusOK, views.NewAccount("", "1", "", ""))
}

func (s *Server) createAccount(w http.ResponseWriter, r *http.Request) {
	name, onBudget, balance := r.FormValue("name"), r.FormValue("on_budget"), r.FormValue("balance")
	in := ledger.NewAccount{Name: name, OnBudget: onBudget != ""}
	var err error
	if strings.TrimSpace(balance) != "" {
		in.StartingBalance, err = ledger.ParseAmount(balance)
	}
	var id string
	if err == nil {
		id, err = s.ledger.CreateAccount(r.Context(), in)
	}
	if ve := validationMsg(err); ve != "" {
		s.render(w, r, http.StatusUnprocessableEntity, views.NewAccount(name, onBudget, balance, ve))
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	http.Redirect(w, r, "/accounts/"+id, http.StatusSeeOther)
}

func (s *Server) register(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	s.renderRegister(w, r, http.StatusOK, id, page, views.TxForm{})
}

// renderRegister shows an account's transactions with the add form, keeping form values after an error.
func (s *Server) renderRegister(w http.ResponseWriter, r *http.Request, status int, accountID string, page int, form views.TxForm) {
	ctx := r.Context()
	a, err := s.ledger.Account(ctx, accountID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if page < 1 {
		page = 1
	}
	rows, total, err := s.ledger.Register(ctx, accountID, page)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	opts, err := s.formOptions(r, accountID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if form.ID == "" {
		form = views.TxForm{ID: ledger.NewID(), Date: s.ledger.Today(), Kind: "expense", Cleared: true}
	}
	s.render(w, r, status, views.Register(views.RegisterPage{
		Account: a, Rows: rows, Page: page, Pages: (total + ledger.PageSize - 1) / ledger.PageSize,
		Form: form, Options: opts,
	}))
}

func (s *Server) editAccountPage(w http.ResponseWriter, r *http.Request) {
	a, err := s.ledger.Account(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, views.EditAccount(a, r.URL.Query().Get("error")))
}

func (s *Server) renameAccount(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	err := s.ledger.RenameAccount(r.Context(), id, r.FormValue("name"))
	if err != nil {
		s.back(w, r, "/accounts/"+id+"/edit", err)
		return
	}
	http.Redirect(w, r, "/accounts/"+id, http.StatusSeeOther)
}

func (s *Server) closeAccount(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := s.ledger.CloseAccount(r.Context(), id); err != nil {
		s.back(w, r, "/accounts/"+id+"/edit", err)
		return
	}
	http.Redirect(w, r, "/accounts", http.StatusSeeOther)
}

func (s *Server) reopenAccount(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := s.ledger.ReopenAccount(r.Context(), id); err != nil {
		s.back(w, r, "/accounts/"+id+"/edit", err)
		return
	}
	http.Redirect(w, r, "/accounts/"+id, http.StatusSeeOther)
}
