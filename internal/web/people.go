package web

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"mwga/internal/auth"
	"mwga/internal/web/views"
)

// requireAdmin lets only the household's admin through.
func (s *Server) requireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, _ := r.Context().Value(userKey{}).(auth.User); !u.Admin {
			s.message(w, r, http.StatusForbidden, "Not allowed", "Only the household's admin manages people.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) people(w http.ResponseWriter, r *http.Request) {
	users, err := s.auth.ListUsers(r.Context())
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	u, _ := r.Context().Value(userKey{}).(auth.User)
	s.render(w, r, http.StatusOK, views.People(users, u.ID, nil, ""))
}

// peopleChanged re-renders #people after a change: with the one-time password after an
// add or reset, or with the error at the top.
func (s *Server) peopleChanged(w http.ResponseWriter, r *http.Request, err error, pw *views.NewPassword) {
	status, msg := http.StatusOK, ""
	switch {
	case errors.Is(err, auth.ErrNoSuchUser):
		s.message(w, r, http.StatusNotFound, "Not found", "That user doesn't exist.")
		return
	case errors.Is(err, auth.ErrUserExists):
		status, msg = http.StatusUnprocessableEntity, "There is already a user with that name."
	case errors.Is(err, auth.ErrEmptyUsername):
		status, msg = http.StatusUnprocessableEntity, "Type a username."
	case errors.Is(err, auth.ErrAdminProtected):
		status, msg = http.StatusUnprocessableEntity, "The admin's account can't be changed here."
	case err != nil:
		s.serverError(w, r, err)
		return
	}
	if msg != "" {
		pw = nil
	}
	users, err := s.auth.ListUsers(r.Context())
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	u, _ := r.Context().Value(userKey{}).(auth.User)
	s.render(w, r, status, views.PeopleBody(users, u.ID, pw, msg))
}

func (s *Server) addUser(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(r.FormValue("name"))
	password, err := s.auth.AddUser(r.Context(), name)
	if err == nil {
		audit(r, slog.LevelInfo, "user added", "mwga.target_user.name", name)
	}
	s.peopleChanged(w, r, err, &views.NewPassword{Username: name, Password: password})
}

func (s *Server) renameUser(w http.ResponseWriter, r *http.Request) {
	id, name := userParam(r), strings.TrimSpace(r.FormValue("name"))
	err := s.auth.RenameUser(r.Context(), id, name)
	if err == nil {
		audit(r, slog.LevelInfo, "user renamed", "mwga.target_user.id", id, "mwga.target_user.new_name", name)
	}
	s.peopleChanged(w, r, err, nil)
}

// resetUserPassword gives the user a new random password and signs them out
// everywhere; with the box ticked, it also revokes their API tokens.
func (s *Server) resetUserPassword(w http.ResponseWriter, r *http.Request) {
	id := userParam(r)
	revoke := r.FormValue("tokens") == "revoke"
	password, err := s.auth.ResetPassword(r.Context(), id, revoke)
	pw := &views.NewPassword{Password: password, TokensRevoked: revoke}
	if users, lerr := s.auth.ListUsers(r.Context()); lerr == nil {
		for _, u := range users {
			if u.ID == id {
				pw.Username = u.Username
			}
		}
	}
	if err == nil {
		audit(r, slog.LevelInfo, "password reset", "mwga.target_user.name", pw.Username, "mwga.api_tokens_revoked", revoke)
	}
	s.peopleChanged(w, r, err, pw)
}

func (s *Server) deactivateUser(w http.ResponseWriter, r *http.Request) {
	id := userParam(r)
	err := s.auth.SetActive(r.Context(), id, false)
	if err == nil {
		audit(r, slog.LevelInfo, "user deactivated", "mwga.target_user.id", id)
	}
	s.peopleChanged(w, r, err, nil)
}

func (s *Server) activateUser(w http.ResponseWriter, r *http.Request) {
	id := userParam(r)
	err := s.auth.SetActive(r.Context(), id, true)
	if err == nil {
		audit(r, slog.LevelInfo, "user activated", "mwga.target_user.id", id)
	}
	s.peopleChanged(w, r, err, nil)
}

// userParam is the {id} of the user being changed; an id that isn't a number matches no user.
func userParam(r *http.Request) int64 {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	return id
}
