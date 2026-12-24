package web

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"mwga/internal/auth"
	"mwga/internal/web/views"
)

// tokens is Settings > API tokens: the logged-in user's own tokens.
func (s *Server) tokens(w http.ResponseWriter, r *http.Request) {
	s.renderTokens(w, r, http.StatusOK, views.TokensPage{}, false)
}

// renderTokens fills in the user's tokens and renders the page, or only #tokens after
// a create or a revoke. Every render is no-store, so a new token isn't cached.
func (s *Server) renderTokens(w http.ResponseWriter, r *http.Request, status int, p views.TokensPage, body bool) {
	u := currentUser(r)
	tokens, err := s.auth.ListAPITokens(r.Context(), u.ID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	p.Username, p.Tokens = u.Username, tokens
	if body {
		s.render(w, r, status, views.TokensBody(p))
		return
	}
	s.render(w, r, status, views.Tokens(p))
}

// createToken makes a token for the logged-in user once their password checks out,
// and shows it this one time.
func (s *Server) createToken(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(r.FormValue("name"))
	token, err := s.auth.CreateAPITokenWithPassword(r.Context(), currentUser(r).ID, r.FormValue("password"), name)
	p := views.TokensPage{Name: name}
	if msg, refused := passwordCheckRefused(w, r, err); refused {
		p.FormError = msg
		s.renderTokens(w, r, http.StatusTooManyRequests, p, true)
		return
	}
	switch {
	case err == nil:
		audit(r, slog.LevelInfo, "api token created", "mwga.api_token.name", name)
		s.renderTokens(w, r, http.StatusOK, views.TokensPage{New: &views.NewToken{Name: name, Token: token}}, true)
		return
	case errors.Is(err, auth.ErrWrongPassword):
		audit(r, slog.LevelWarn, "api token refused: wrong password", "mwga.api_token.name", name)
		p.FormError = "The current password is wrong."
	case errors.Is(err, auth.ErrTokenNameEmpty):
		p.FormError = "Type a name for the token."
	case errors.Is(err, auth.ErrTokenNameTooLong):
		p.FormError = "Keep the name to 64 characters."
	case errors.Is(err, auth.ErrTokenExists):
		p.FormError = "You already have a token named " + name + "."
	default:
		s.serverError(w, r, err)
		return
	}
	s.renderTokens(w, r, http.StatusUnprocessableEntity, p, true)
}

// revokeToken deletes one of the logged-in user's tokens, by name.
func (s *Server) revokeToken(w http.ResponseWriter, r *http.Request) {
	name := r.FormValue("name")
	err := s.auth.RevokeAPIToken(r.Context(), currentUser(r).ID, name)
	switch {
	case errors.Is(err, auth.ErrTokenNotFound):
		s.renderTokens(w, r, http.StatusUnprocessableEntity, views.TokensPage{Error: "You have no token named " + name + "."}, true)
	case err != nil:
		s.serverError(w, r, err)
	default:
		audit(r, slog.LevelInfo, "api token revoked", "mwga.api_token.name", name)
		s.renderTokens(w, r, http.StatusOK, views.TokensPage{}, true)
	}
}

func (s *Server) passwordPage(w http.ResponseWriter, r *http.Request) {
	u, _ := r.Context().Value(userKey{}).(auth.User)
	s.render(w, r, http.StatusOK, views.Password(u.Username, false, ""))
}

// passwordCheckRefused is the form's message when the current password wasn't
// checked at all: after too many wrong ones, or with every check slot taken. It sets
// Retry-After; refused is false for any other outcome.
func passwordCheckRefused(w http.ResponseWriter, r *http.Request, err error) (msg string, refused bool) {
	var tooMany *auth.TooManyAttemptsError
	switch {
	case errors.As(err, &tooMany):
		seconds := int((tooMany.RetryAfter + time.Second - 1) / time.Second)
		audit(r, slog.LevelWarn, "password check refused: too many failures", "mwga.retry_after_seconds", seconds)
		w.Header().Set("Retry-After", strconv.Itoa(seconds))
		return "Too many wrong passwords. Try again in " + minutes(tooMany.RetryAfter) + ".", true
	case errors.Is(err, auth.ErrBusy):
		w.Header().Set("Retry-After", "5")
		return "Too many password checks at once. Try again in a moment.", true
	}
	return "", false
}

// changePassword checks the current password and that the new one was typed the
// same twice; the session making the change stays signed in, the others end.
func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) {
	u, _ := r.Context().Value(userKey{}).(auth.User)
	msg := ""
	if next := r.FormValue("new"); next != r.FormValue("confirm") {
		msg = "The new passwords don't match."
	} else {
		session, _ := r.Cookie(s.sessionCookieName()) // the session middleware already required it
		err := s.auth.ChangePassword(r.Context(), u.ID, session.Value, r.FormValue("current"), next)
		if msg, refused := passwordCheckRefused(w, r, err); refused {
			s.render(w, r, http.StatusTooManyRequests, views.Password(u.Username, false, msg))
			return
		}
		switch {
		case errors.Is(err, auth.ErrWrongPassword):
			audit(r, slog.LevelWarn, "password change refused: wrong current password")
			msg = "The current password is wrong."
		case errors.Is(err, auth.ErrPasswordTooShort):
			msg = "Use at least 12 characters."
		case errors.Is(err, auth.ErrPasswordTooLong):
			msg = "Use at most 72 characters, fewer with accented letters or emoji."
		case err != nil:
			s.serverError(w, r, err)
			return
		default:
			audit(r, slog.LevelInfo, "password changed")
		}
	}
	if msg != "" {
		s.render(w, r, http.StatusUnprocessableEntity, views.Password(u.Username, false, msg))
		return
	}
	s.render(w, r, http.StatusOK, views.Password(u.Username, true, ""))
}
