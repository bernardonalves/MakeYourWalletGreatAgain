package web

import (
	"errors"
	"net/http"

	"mwga/internal/auth"
	"mwga/internal/web/views"
)

// tokens lists the logged-in user's API tokens.
func (s *Server) tokens(w http.ResponseWriter, r *http.Request) {
	u, _ := r.Context().Value(userKey{}).(auth.User)
	tokens, err := s.auth.ListAPITokens(r.Context(), u.ID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, views.Tokens(u.Username, tokens))
}

func (s *Server) passwordPage(w http.ResponseWriter, r *http.Request) {
	u, _ := r.Context().Value(userKey{}).(auth.User)
	s.render(w, r, http.StatusOK, views.Password(u.Username, false, ""))
}

// changePassword checks the current password and that the new one was typed the
// same twice; the session making the change stays signed in, the others end.
func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) {
	u, _ := r.Context().Value(userKey{}).(auth.User)
	msg := ""
	if next := r.FormValue("new"); next != r.FormValue("confirm") {
		msg = "The new passwords don't match."
	} else {
		session, _ := r.Cookie(sessionCookie) // the session middleware already required it
		err := s.auth.ChangePassword(r.Context(), u.ID, session.Value, r.FormValue("current"), next)
		switch {
		case errors.Is(err, auth.ErrWrongPassword):
			msg = "The current password is wrong."
		case errors.Is(err, auth.ErrEmptyPassword):
			msg = "Type a new password."
		case err != nil:
			s.serverError(w, r, err)
			return
		}
	}
	if msg != "" {
		s.render(w, r, http.StatusUnprocessableEntity, views.Password(u.Username, false, msg))
		return
	}
	s.render(w, r, http.StatusOK, views.Password(u.Username, true, ""))
}
