package web

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/a-h/templ"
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
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	p, err := s.registerPage(r, chi.URLParam(r, "id"), page, views.RegisterPage{})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, views.Register(p))
}

// renderRegisterBody renders just the #register section, for htmx swaps.
func (s *Server) renderRegisterBody(w http.ResponseWriter, r *http.Request, status int, accountID string, page int, base views.RegisterPage) {
	p, err := s.registerPage(r, accountID, page, base)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	side, err := s.sidebarAccounts(r.Context(), accountID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, status, templ.Join(views.RegisterBody(p), side))
}

// registerPage fills in the account, rows and options; base carries form values,
// errors and open sections.
func (s *Server) registerPage(r *http.Request, accountID string, page int, base views.RegisterPage) (views.RegisterPage, error) {
	ctx := r.Context()
	p := base
	a, err := s.ledger.Account(ctx, accountID)
	if err != nil {
		return p, err
	}
	if page < 1 {
		page = 1
	}
	rows, total, err := s.ledger.Register(ctx, accountID, page)
	if err != nil {
		return p, err
	}
	opts, err := s.formOptions(r, accountID)
	if err != nil {
		return p, err
	}
	if p.Form.ID == "" {
		p.Form = views.TxForm{ID: ledger.NewID(), AccountID: accountID, Date: s.ledger.Today(), Kind: "expense", Cleared: true}
	}
	if p.Cards, err = s.ledger.Cards(ctx, accountID); err != nil {
		return p, err
	}
	p.Account, p.Rows, p.Page, p.Options = a, rows, page, opts
	p.Pages = (total + ledger.PageSize - 1) / ledger.PageSize
	p.From = registerFrom(accountID, page)
	return p, nil
}

// Account settings re-render the register; a validation error opens the settings with the message.
func (s *Server) accountSetting(w http.ResponseWriter, r *http.Request, apply func(id string) error) {
	id := chi.URLParam(r, "id")
	err := apply(id)
	if msg := validationMsg(err); msg != "" {
		s.renderRegisterBody(w, r, http.StatusUnprocessableEntity, id, 1, views.RegisterPage{SettingsOpen: true, AccountError: msg})
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.renderRegisterBody(w, r, http.StatusOK, id, 1, views.RegisterPage{})
}

func (s *Server) renameAccount(w http.ResponseWriter, r *http.Request) {
	s.accountSetting(w, r, func(id string) error { return s.ledger.RenameAccount(r.Context(), id, r.FormValue("name")) })
}

func (s *Server) closeAccount(w http.ResponseWriter, r *http.Request) {
	s.accountSetting(w, r, func(id string) error { return s.ledger.CloseAccount(r.Context(), id) })
}

func (s *Server) reopenAccount(w http.ResponseWriter, r *http.Request) {
	s.accountSetting(w, r, func(id string) error { return s.ledger.ReopenAccount(r.Context(), id) })
}
