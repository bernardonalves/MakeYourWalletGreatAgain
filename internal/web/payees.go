package web

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"mwga/internal/ledger"
	"mwga/internal/web/views"
)

func (s *Server) payees(w http.ResponseWriter, r *http.Request) {
	payees, err := s.ledger.Payees(r.Context())
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, views.Payees(payees, ""))
}

// payeesChanged re-renders #payees after a change, showing a validation error at the top.
func (s *Server) payeesChanged(w http.ResponseWriter, r *http.Request, err error) {
	status, msg := http.StatusOK, validationMsg(err)
	if msg != "" {
		status = http.StatusUnprocessableEntity
	} else if err != nil {
		s.fail(w, r, err)
		return
	}
	payees, err := s.ledger.Payees(r.Context())
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, status, views.PayeesBody(payees, msg))
}

func (s *Server) renamePayee(w http.ResponseWriter, r *http.Request) {
	s.payeesChanged(w, r, s.ledger.RenamePayee(r.Context(), chi.URLParam(r, "id"), r.FormValue("name")))
}

// mergePayee merges this payee into the one named in "target".
func (s *Server) mergePayee(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	name := strings.TrimSpace(r.FormValue("target"))
	var target *ledger.Payee
	payees, err := s.ledger.Payees(ctx)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	for _, p := range payees {
		if strings.EqualFold(p.Name, name) {
			target = &p
		}
	}
	if target == nil {
		s.payeesChanged(w, r, &ledger.ValidationError{Field: "target", Msg: "no payee named " + name})
		return
	}
	s.payeesChanged(w, r, s.ledger.MergePayee(ctx, chi.URLParam(r, "id"), target.ID))
}

func (s *Server) deletePayee(w http.ResponseWriter, r *http.Request) {
	s.payeesChanged(w, r, s.ledger.DeletePayee(r.Context(), chi.URLParam(r, "id")))
}
