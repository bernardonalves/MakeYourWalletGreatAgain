package web

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"mwga/internal/web/views"
)

func (s *Server) categories(w http.ResponseWriter, r *http.Request) {
	groups, err := s.ledger.CategoryGroups(r.Context())
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, views.Categories(groups, ""))
}

// categoriesChanged re-renders #categories after a change, showing a validation error at the top.
func (s *Server) categoriesChanged(w http.ResponseWriter, r *http.Request, err error) {
	status, msg := http.StatusOK, validationMsg(err)
	if msg != "" {
		status = http.StatusUnprocessableEntity
	} else if err != nil {
		s.fail(w, r, err)
		return
	}
	groups, err := s.ledger.CategoryGroups(r.Context())
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, status, views.CategoriesBody(groups, msg))
}

func (s *Server) createGroup(w http.ResponseWriter, r *http.Request) {
	_, err := s.ledger.CreateCategoryGroup(r.Context(), r.FormValue("name"), r.FormValue("is_income") != "")
	s.categoriesChanged(w, r, err)
}

func (s *Server) updateGroup(w http.ResponseWriter, r *http.Request) {
	err := s.ledger.UpdateCategoryGroup(r.Context(), chi.URLParam(r, "id"), r.FormValue("name"), r.FormValue("hidden") != "")
	s.categoriesChanged(w, r, err)
}

func (s *Server) deleteGroup(w http.ResponseWriter, r *http.Request) {
	s.categoriesChanged(w, r, s.ledger.DeleteCategoryGroup(r.Context(), chi.URLParam(r, "id")))
}

func (s *Server) moveGroup(w http.ResponseWriter, r *http.Request) {
	s.categoriesChanged(w, r, s.ledger.MoveCategoryGroup(r.Context(), chi.URLParam(r, "id"), r.FormValue("dir") == "up"))
}

func (s *Server) createCategory(w http.ResponseWriter, r *http.Request) {
	_, err := s.ledger.CreateCategory(r.Context(), r.FormValue("group_id"), r.FormValue("name"))
	s.categoriesChanged(w, r, err)
}

func (s *Server) updateCategory(w http.ResponseWriter, r *http.Request) {
	err := s.ledger.UpdateCategory(r.Context(), chi.URLParam(r, "id"), r.FormValue("name"), r.FormValue("group_id"), r.FormValue("hidden") != "")
	s.categoriesChanged(w, r, err)
}

func (s *Server) deleteCategory(w http.ResponseWriter, r *http.Request) {
	s.categoriesChanged(w, r, s.ledger.DeleteCategory(r.Context(), chi.URLParam(r, "id")))
}

func (s *Server) moveCategory(w http.ResponseWriter, r *http.Request) {
	s.categoriesChanged(w, r, s.ledger.MoveCategory(r.Context(), chi.URLParam(r, "id"), r.FormValue("dir") == "up"))
}
