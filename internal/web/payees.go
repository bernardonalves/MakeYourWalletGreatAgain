package web

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"mwga/internal/web/views"
)

func (s *Server) payees(w http.ResponseWriter, r *http.Request) {
	payees, err := s.ledger.Payees(r.Context())
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, views.Payees(payees))
}

func (s *Server) editPayeePage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	p, err := s.ledger.Payee(ctx, chi.URLParam(r, "id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	all, err := s.ledger.Payees(ctx)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, views.EditPayee(p, all, r.URL.Query().Get("error")))
}

func (s *Server) renamePayee(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := s.ledger.RenamePayee(r.Context(), id, r.FormValue("name")); err != nil {
		s.back(w, r, "/payees/"+id+"/edit", err)
		return
	}
	http.Redirect(w, r, "/payees", http.StatusSeeOther)
}

func (s *Server) mergePayee(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := s.ledger.MergePayee(r.Context(), id, r.FormValue("target")); err != nil {
		s.back(w, r, "/payees/"+id+"/edit", err)
		return
	}
	http.Redirect(w, r, "/payees", http.StatusSeeOther)
}

func (s *Server) deletePayee(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := s.ledger.DeletePayee(r.Context(), id); err != nil {
		s.back(w, r, "/payees/"+id+"/edit", err)
		return
	}
	http.Redirect(w, r, "/payees", http.StatusSeeOther)
}
