// Package api is the JSON API under /api/v1. It accepts only bearer tokens,
// never the session cookie, so a web page can't call it on the user's behalf.
package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"mwga/internal/auth"
	"mwga/internal/ledger"
)

type API struct {
	ledger *ledger.Ledger
	auth   *auth.Service
}

func New(l *ledger.Ledger, a *auth.Service) *API {
	return &API{ledger: l, auth: a}
}

func (x *API) Handler() http.Handler {
	r := chi.NewRouter()
	r.Use(x.requireToken)
	r.Post("/transactions", x.createTransaction)
	r.Get("/accounts", x.accounts)
	r.Get("/categories", x.categories)
	r.Get("/payees", x.payees)
	return r
}

func (x *API) requireToken(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || token == "" {
			w.Header().Set("WWW-Authenticate", "Bearer")
			writeError(w, http.StatusUnauthorized, "", "missing bearer token")
			return
		}
		u, err := x.auth.CheckAPIToken(r.Context(), strings.TrimSpace(token))
		if errors.Is(err, auth.ErrInvalidToken) {
			w.Header().Set("WWW-Authenticate", "Bearer")
			writeError(w, http.StatusUnauthorized, "", "invalid or revoked token")
			return
		}
		if err != nil {
			serverError(w, r, err)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userKey{}, u)))
	})
}

// userKey holds the token owner, who is recorded as having added transactions.
type userKey struct{}

// Money is minor units written as a JSON number with two decimals, e.g. -12.50.
type Money int64

func (m Money) MarshalJSON() ([]byte, error) {
	s := ledger.FormatPlain(int64(m))
	if m < 0 {
		s = "-" + s
	}
	return []byte(s), nil
}

type txRequest struct {
	ID       string          `json:"id"`
	Account  string          `json:"account"`
	Amount   json.RawMessage `json:"amount"`
	Payee    string          `json:"payee"`
	Category string          `json:"category"`
	Date     string          `json:"date"`
	Notes    string          `json:"notes"`
	Cleared  *bool           `json:"cleared"`
}

type txResponse struct {
	ID       string `json:"id"`
	Account  string `json:"account"`
	Date     string `json:"date"`
	Amount   Money  `json:"amount"`
	Payee    string `json:"payee"`
	Category string `json:"category"`
	Notes    string `json:"notes"`
	Cleared  bool   `json:"cleared"`
}

func (x *API) createTransaction(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var req txRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "", "invalid JSON: "+err.Error())
		return
	}

	u, _ := r.Context().Value(userKey{}).(auth.User)
	in := ledger.TxInput{ID: req.ID, Date: req.Date, PayeeName: req.Payee, Notes: strings.TrimSpace(req.Notes), Cleared: true, CreatedBy: u.ID, ForUserID: u.ID}
	if req.ID != "" {
		if _, err := uuid.Parse(req.ID); err != nil {
			writeError(w, http.StatusUnprocessableEntity, "id", "id must be a UUID")
			return
		}
	}
	if req.Cleared != nil {
		in.Cleared = *req.Cleared
	}
	if in.Date == "" {
		in.Date = x.ledger.Today()
	}
	amount, err := parseAmount(req.Amount)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "amount", err.Error())
		return
	}
	in.Amount = amount

	if strings.TrimSpace(req.Account) == "" {
		writeError(w, http.StatusUnprocessableEntity, "account", "account is required")
		return
	}
	a, err := x.ledger.ResolveAccount(ctx, strings.TrimSpace(req.Account))
	if errors.Is(err, ledger.ErrNotFound) {
		writeError(w, http.StatusUnprocessableEntity, "account", "unknown account "+req.Account)
		return
	}
	if err != nil {
		serverError(w, r, err)
		return
	}
	in.AccountID = a.ID

	// The category is looked up in the account's budget. Off-budget accounts take no
	// category, so one sent for them is left out, as before.
	var amb *ledger.AmbiguousCategoryError
	if ref := strings.TrimSpace(req.Category); ref != "" && a.BudgetID != "" {
		c, err := x.ledger.ResolveCategory(ctx, a.BudgetID, ref)
		switch {
		case errors.As(err, &amb):
			writeError(w, http.StatusUnprocessableEntity, "category", amb.Error())
			return
		case errors.Is(err, ledger.ErrNotFound):
			writeError(w, http.StatusUnprocessableEntity, "category", "unknown category "+ref)
			return
		case err != nil:
			serverError(w, r, err)
			return
		}
		in.CategoryID = c.ID
	}

	id, created, err := x.ledger.CreateTransaction(ctx, in)
	var ve *ledger.ValidationError
	if errors.As(err, &ve) {
		writeError(w, http.StatusUnprocessableEntity, ve.Field, ve.Msg)
		return
	}
	if err != nil {
		serverError(w, r, err)
		return
	}
	resp, err := x.transaction(r, id)
	if err != nil {
		serverError(w, r, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, resp)
}

func (x *API) transaction(r *http.Request, id string) (txResponse, error) {
	ctx := r.Context()
	t, err := x.ledger.Transaction(ctx, id)
	if err != nil {
		return txResponse{}, err
	}
	resp := txResponse{ID: t.ID, Date: t.Date, Amount: Money(t.Amount), Payee: t.PayeeName, Notes: t.Notes, Cleared: t.Cleared}
	a, err := x.ledger.Account(ctx, t.AccountID)
	if err != nil {
		return resp, err
	}
	resp.Account = a.Name
	if t.CategoryID != "" {
		c, err := x.ledger.Category(ctx, t.CategoryID)
		if err != nil {
			return resp, err
		}
		resp.Category = c.Name
	}
	return resp, nil
}

// parseAmount accepts a JSON number (rounded to cents, so 12.500000000000002 from
// Shortcuts math still works) or a string parsed like the web form ("12,50").
func parseAmount(raw json.RawMessage) (int64, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return 0, errors.New("amount is required")
	}
	if raw[0] == '"' {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return 0, err
		}
		return ledger.ParseAmount(s)
	}
	var f float64
	if err := json.Unmarshal(raw, &f); err != nil {
		return 0, errors.New("amount must be a number or a string")
	}
	if math.Abs(f) >= 1e13 {
		return 0, errors.New("amount is too large")
	}
	return int64(math.Round(f * 100)), nil
}

type accountJSON struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	OnBudget bool   `json:"on_budget"`
	Budget   string `json:"budget,omitempty"` // the budget's name, for on-budget accounts
	Balance  Money  `json:"balance"`
}

func (x *API) accounts(w http.ResponseWriter, r *http.Request) {
	accounts, err := x.ledger.Accounts(r.Context())
	if err != nil {
		serverError(w, r, err)
		return
	}
	budgets, err := x.ledger.Budgets(r.Context())
	if err != nil {
		serverError(w, r, err)
		return
	}
	names := map[string]string{}
	for _, b := range budgets {
		names[b.ID] = b.Name
	}
	out := []accountJSON{}
	for _, a := range accounts {
		if !a.Closed {
			out = append(out, accountJSON{ID: a.ID, Name: a.Name, OnBudget: a.OnBudget, Budget: names[a.BudgetID], Balance: Money(a.Balance)})
		}
	}
	writeJSON(w, http.StatusOK, out)
}

type categoryJSON struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Group  string `json:"group"`
	Hidden bool   `json:"hidden"`
}

// categories lists a budget's categories: those of ?account='s budget (none for an
// off-budget account), or without it the Default budget's, which is what Shortcuts
// from before budgets ask for. ?visible=true leaves out hidden ones (and those in
// hidden groups), which suits pick lists in Shortcuts.
func (x *API) categories(w http.ResponseWriter, r *http.Request) {
	budgetID := ledger.DefaultBudget
	if ref := strings.TrimSpace(r.URL.Query().Get("account")); ref != "" {
		a, err := x.ledger.ResolveAccount(r.Context(), ref)
		if errors.Is(err, ledger.ErrNotFound) {
			writeError(w, http.StatusUnprocessableEntity, "account", "unknown account "+ref)
			return
		}
		if err != nil {
			serverError(w, r, err)
			return
		}
		budgetID = a.BudgetID
	}
	var groups []ledger.CategoryGroup
	if budgetID != "" {
		var err error
		if groups, err = x.ledger.CategoryGroups(r.Context(), budgetID); err != nil {
			serverError(w, r, err)
			return
		}
	}
	visibleOnly := r.URL.Query().Get("visible") == "true"
	out := []categoryJSON{}
	for _, g := range groups {
		for _, c := range g.Categories {
			hidden := c.Hidden || g.Hidden
			if visibleOnly && hidden {
				continue
			}
			out = append(out, categoryJSON{ID: c.ID, Name: c.Name, Group: g.Name, Hidden: hidden})
		}
	}
	writeJSON(w, http.StatusOK, out)
}

type payeeJSON struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (x *API) payees(w http.ResponseWriter, r *http.Request) {
	payees, err := x.ledger.Payees(r.Context())
	if err != nil {
		serverError(w, r, err)
		return
	}
	out := []payeeJSON{}
	for _, p := range payees {
		out = append(out, payeeJSON{ID: p.ID, Name: p.Name})
	}
	writeJSON(w, http.StatusOK, out)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v) // the client went away; nothing left to do
}

func writeError(w http.ResponseWriter, status int, field, msg string) {
	body := map[string]string{"error": msg}
	if field != "" {
		body["field"] = field
	}
	writeJSON(w, status, body)
}

func serverError(w http.ResponseWriter, r *http.Request, err error) {
	slog.Error("api request failed", "method", r.Method, "path", r.URL.Path, "err", err)
	writeError(w, http.StatusInternalServerError, "", "internal error, see server log")
}
