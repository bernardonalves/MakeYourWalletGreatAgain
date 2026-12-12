package web

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"mwga/internal/web/views"
)

func (s *Server) people(w http.ResponseWriter, r *http.Request) {
	people, err := s.ledger.People(r.Context())
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, views.People(people, ""))
}

// peopleChanged re-renders #people after a change, showing a validation error at the top.
func (s *Server) peopleChanged(w http.ResponseWriter, r *http.Request, err error) {
	status, msg := http.StatusOK, validationMsg(err)
	if msg != "" {
		status = http.StatusUnprocessableEntity
	} else if err != nil {
		s.fail(w, r, err)
		return
	}
	people, err := s.ledger.People(r.Context())
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, status, views.PeopleBody(people, msg))
}

func (s *Server) createPerson(w http.ResponseWriter, r *http.Request) {
	_, err := s.ledger.CreatePerson(r.Context(), r.FormValue("name"))
	s.peopleChanged(w, r, err)
}

func (s *Server) renamePerson(w http.ResponseWriter, r *http.Request) {
	s.peopleChanged(w, r, s.ledger.RenamePerson(r.Context(), chi.URLParam(r, "id"), r.FormValue("name")))
}

func (s *Server) deletePerson(w http.ResponseWriter, r *http.Request) {
	s.peopleChanged(w, r, s.ledger.DeletePerson(r.Context(), chi.URLParam(r, "id")))
}
