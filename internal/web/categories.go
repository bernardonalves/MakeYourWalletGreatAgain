package web

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"mwga/internal/web/views"
)

// categoriesPage is the current budget's categories, or the one the request names
// (the page's requests carry budget=).
func (s *Server) categoriesPage(r *http.Request, msg string) (views.CategoriesPage, error) {
	b, budgets, err := s.budgetFor(r, "")
	if err != nil {
		return views.CategoriesPage{}, err
	}
	groups, err := s.ledger.CategoryGroups(r.Context(), b.ID)
	return views.CategoriesPage{Budget: b, Budgets: budgets, Groups: groups, Error: msg}, err
}

func (s *Server) categories(w http.ResponseWriter, r *http.Request) {
	p, err := s.categoriesPage(r, "")
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, views.Categories(p))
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
	p, err := s.categoriesPage(r, msg)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, status, views.CategoriesBody(p))
}

func (s *Server) createGroup(w http.ResponseWriter, r *http.Request) {
	b, _, err := s.budgetFor(r, "")
	if err == nil {
		_, err = s.ledger.CreateCategoryGroup(r.Context(), b.ID, r.FormValue("name"), r.FormValue("is_income") != "")
	}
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
	err := s.ledger.UpdateCategory(r.Context(), chi.URLParam(r, "id"), r.FormValue("name"), r.FormValue("group_id"), r.FormValue("hidden") != "", r.FormValue("savings") != "")
	s.categoriesChanged(w, r, err)
}

func (s *Server) deleteCategory(w http.ResponseWriter, r *http.Request) {
	s.categoriesChanged(w, r, s.ledger.DeleteCategory(r.Context(), chi.URLParam(r, "id")))
}

func (s *Server) moveCategory(w http.ResponseWriter, r *http.Request) {
	s.categoriesChanged(w, r, s.ledger.MoveCategory(r.Context(), chi.URLParam(r, "id"), r.FormValue("dir") == "up"))
}
