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
	s.render(w, r, http.StatusOK, views.Categories(groups, r.URL.Query().Get("error")))
}

func (s *Server) createGroup(w http.ResponseWriter, r *http.Request) {
	_, err := s.ledger.CreateCategoryGroup(r.Context(), r.FormValue("name"), r.FormValue("is_income") != "")
	s.back(w, r, "/categories", err)
}

func (s *Server) editGroupPage(w http.ResponseWriter, r *http.Request) {
	g, err := s.ledger.CategoryGroup(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, views.EditGroup(g, r.URL.Query().Get("error")))
}

func (s *Server) updateGroup(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	err := s.ledger.UpdateCategoryGroup(r.Context(), id, r.FormValue("name"), r.FormValue("hidden") != "")
	if err != nil {
		s.back(w, r, "/groups/"+id+"/edit", err)
		return
	}
	http.Redirect(w, r, "/categories", http.StatusSeeOther)
}

func (s *Server) deleteGroup(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := s.ledger.DeleteCategoryGroup(r.Context(), id); err != nil {
		s.back(w, r, "/groups/"+id+"/edit", err)
		return
	}
	http.Redirect(w, r, "/categories", http.StatusSeeOther)
}

func (s *Server) moveGroup(w http.ResponseWriter, r *http.Request) {
	err := s.ledger.MoveCategoryGroup(r.Context(), chi.URLParam(r, "id"), r.FormValue("dir") == "up")
	s.back(w, r, "/categories", err)
}

func (s *Server) createCategory(w http.ResponseWriter, r *http.Request) {
	_, err := s.ledger.CreateCategory(r.Context(), r.FormValue("group_id"), r.FormValue("name"))
	s.back(w, r, "/categories", err)
}

func (s *Server) editCategoryPage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c, err := s.ledger.Category(ctx, chi.URLParam(r, "id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	groups, err := s.ledger.CategoryGroups(ctx)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, views.EditCategory(c, groups, r.URL.Query().Get("error")))
}

func (s *Server) updateCategory(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	err := s.ledger.UpdateCategory(r.Context(), id, r.FormValue("name"), r.FormValue("group_id"), r.FormValue("hidden") != "")
	if err != nil {
		s.back(w, r, "/categories/"+id+"/edit", err)
		return
	}
	http.Redirect(w, r, "/categories", http.StatusSeeOther)
}

func (s *Server) deleteCategory(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := s.ledger.DeleteCategory(r.Context(), id); err != nil {
		s.back(w, r, "/categories/"+id+"/edit", err)
		return
	}
	http.Redirect(w, r, "/categories", http.StatusSeeOther)
}

func (s *Server) moveCategory(w http.ResponseWriter, r *http.Request) {
	err := s.ledger.MoveCategory(r.Context(), chi.URLParam(r, "id"), r.FormValue("dir") == "up")
	s.back(w, r, "/categories", err)
}
