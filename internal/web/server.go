// Package web serves the HTML pages, static files and the JSON API.
package web

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/go-chi/chi/v5"

	"mwga/internal/auth"
	"mwga/internal/budget"
	"mwga/internal/ledger"
	"mwga/internal/stats"
	"mwga/internal/web/api"
	"mwga/internal/web/static"
	"mwga/internal/web/views"
)

const (
	// sessionCookie has the __Host- prefix: browsers take it only Secure, for Path=/
	// and with no Domain, so a sibling subdomain can't set or overwrite it. Dev mode
	// serves plain http, where a Secure cookie isn't kept, so it uses devSessionCookie.
	sessionCookie    = "__Host-mwga_session"
	devSessionCookie = "mwga_session"

	themeCookie   = "mwga_theme"
	privacyCookie = "mwga_privacy"
	cardsCookie   = "mwga_cards"
)

type Server struct {
	ledger *ledger.Ledger
	auth   *auth.Service
	budget *budget.Budget
	stats  *stats.Stats
	// Dev drops the Secure cookie flag so login works over plain http://localhost.
	Dev bool
	// Version is the build shown under the profile ("v0.2.2", or "dev" locally).
	Version string
	// DB is for importing an Actual export, which writes with its own queries.
	DB *sql.DB
}

func New(l *ledger.Ledger, a *auth.Service, b *budget.Budget, st *stats.Stats) *Server {
	return &Server{ledger: l, auth: a, budget: b, stats: st}
}

func (s *Server) Handler() http.Handler {
	r := chi.NewRouter()
	r.Use(s.securityHeaders, limitBody)

	staticFiles := http.StripPrefix("/static/", http.FileServerFS(static.FS))
	r.Get("/static/*", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("v") != "" {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		staticFiles.ServeHTTP(w, r)
	})
	// The service worker and manifest live at the root so the worker's scope is the whole app.
	r.Get("/sw.js", serveFile("sw.js", "text/javascript"))
	r.Get("/manifest.webmanifest", serveFile("manifest.webmanifest", "application/manifest+json"))

	r.Mount("/api/v1", api.New(s.ledger, s.auth).Handler())

	r.Group(func(r chi.Router) {
		r.Use(http.NewCrossOriginProtection().Handler)
		r.Get("/login", s.loginPage)
		r.Post("/login", s.login)
		r.Post("/logout", s.logout)

		r.Group(func(r chi.Router) {
			r.Use(s.requireLogin)
			r.Get("/", s.home)
			r.Post("/preferences", s.savePreferences)
			r.Post("/budgets/current", s.pickBudget)
			r.Get("/budget", s.budgetHome)
			r.Get("/budget/{month}", s.budgetMonth)
			r.Post("/budget/{month}/actions/{action}", s.budgetAction)
			r.Post("/budget/{month}/budgeting", s.setBudgeting)
			r.Get("/stats", s.statsHome)
			r.Get("/stats/{month}", s.statsMonth)
			r.Get("/budget/{month}/categories/{id}", s.categoryRow)
			r.Post("/budget/{month}/categories/{id}", s.budgetCategory)
			r.Get("/accounts", s.accounts)
			r.Get("/accounts/new", s.newAccountPage)
			r.Post("/accounts/import", s.importAccount)
			r.Post("/accounts", s.createAccount)
			r.Get("/accounts/on-budget", s.combined)
			r.Get("/accounts/{id}", s.register)
			r.Post("/accounts/{id}", s.renameAccount)
			r.Post("/accounts/{id}/close", s.closeAccount)
			r.Post("/accounts/{id}/reopen", s.reopenAccount)
			r.Post("/accounts/{id}/import", s.importTransactions)
			r.Post("/accounts/{id}/interest", s.saveInterest)
			r.Post("/accounts/{id}/interest/run", s.runInterest)
			r.Get("/accounts/{id}/cards", s.cardsSection)
			r.Get("/accounts/{id}/cards/edit", s.editCardBalances)
			r.Get("/accounts/{id}/cards/move", s.moveMoneyForm)
			r.Post("/accounts/{id}/cards/move", s.moveMoney)
			r.Get("/accounts/{id}/reconcile", s.reconcilePage)
			r.Post("/accounts/{id}/reconcile", s.reconcile)
			r.Post("/accounts/{id}/cards/balances", s.saveCardBalances)
			r.Post("/accounts/{id}/cards", s.createCard)
			r.Post("/cards/{id}", s.renameCard)
			r.Post("/cards/{id}/delete", s.deleteCard)

			r.Post("/transactions", s.createTransaction)
			r.Get("/transactions/new", s.newTransactionPage)
			r.Post("/transactions/new", s.addTransaction)
			r.Get("/transactions/fields", s.transactionFields)
			r.Get("/settings", s.settings)
			r.Get("/settings/password", s.passwordPage)
			r.Post("/settings/password", s.changePassword)
			r.Get("/settings/tokens", s.tokens)
			r.Post("/settings/tokens", s.createToken)
			r.Post("/settings/tokens/revoke", s.revokeToken)
			r.Group(func(r chi.Router) {
				r.Use(s.requireAdmin)
				r.Get("/people", s.people)
				r.Post("/people", s.addUser)
				r.Post("/people/{id}", s.renameUser)
				r.Post("/people/{id}/reset", s.resetUserPassword)
				r.Post("/people/{id}/deactivate", s.deactivateUser)
				r.Post("/people/{id}/activate", s.activateUser)
				r.Get("/budgets", s.budgets)
				r.Post("/budgets", s.createBudget)
				r.Post("/budgets/{id}", s.renameBudget)
				r.Post("/budgets/{id}/move", s.moveBudget)
				r.Post("/budgets/{id}/close", s.closeBudget)
				r.Post("/budgets/{id}/reopen", s.reopenBudget)
				r.Get("/budgets/{id}/copy", s.copyPage)
				r.Post("/budgets/{id}/copy", s.copyCategories)
				r.Get("/budgets/{id}/import", s.importActualPage)
				r.Post("/budgets/{id}/import", s.importActual)
			})
			r.Get("/transactions/{id}/edit", s.editTransaction)
			r.Post("/transactions/{id}", s.updateTransaction)
			r.Post("/transactions/{id}/delete", s.deleteTransaction)
			r.Post("/transactions/{id}/cleared", s.setCleared)
			r.Post("/transactions/{id}/unlock", s.unlock)
			r.Get("/rules", s.rules)
			r.Get("/rules/new", s.newRule)
			r.Post("/rules", s.createRule)
			r.Post("/rules/form", s.ruleForm)
			r.Get("/rules/{id}", s.editRule)
			r.Post("/rules/{id}", s.updateRule)
			r.Post("/rules/{id}/move", s.moveRule)
			r.Post("/rules/{id}/delete", s.deleteRule)
			r.Post("/rules/{id}/apply", s.applyRule)
			r.Post("/rules/{id}/copy", s.copyRule)
			r.Post("/rules/{id}/move-to", s.moveRuleTo)
			r.Get("/refresh", s.refresh)

			r.Get("/categories", s.categories)
			r.Post("/categories", s.createCategory)
			r.Post("/categories/{id}", s.updateCategory)
			r.Post("/categories/{id}/delete", s.deleteCategory)
			r.Post("/categories/{id}/move", s.moveCategory)
			r.Post("/groups", s.createGroup)
			r.Post("/groups/{id}", s.updateGroup)
			r.Post("/groups/{id}/delete", s.deleteGroup)
			r.Post("/groups/{id}/move", s.moveGroup)

			r.Get("/payees", s.payees)
			r.Post("/payees/{id}", s.renamePayee)
			r.Post("/payees/{id}/merge", s.mergePayee)
			r.Post("/payees/{id}/delete", s.deletePayee)
		})
	})
	return r
}

// maxBody bounds every request body but the imports'. Forms are a few KB; without a
// bound, a multipart body to any route, /login included, spools to disk unbounded.
const maxBody = 1 << 20

// securityHeaders goes on every response: pages, API JSON, redirects and files.
// HSTS is left out in dev mode, which serves plain http.
func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; form-action 'self'; base-uri 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		if !s.Dev {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		next.ServeHTTP(w, r)
	})
}

// limitBody caps the request body at maxBody, or at maxActualImport on the import
// routes, whose handlers set their own, tighter limits within that.
func limitBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		limit := int64(maxBody)
		if strings.HasSuffix(r.URL.Path, "/import") {
			limit = maxActualImport
		}
		r.Body = http.MaxBytesReader(w, r.Body, limit)
		next.ServeHTTP(w, r)
	})
}

func serveFile(name, contentType string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		b, err := fs.ReadFile(static.FS, name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(b)
	}
}

type userKey struct{}

// currentUser is the logged-in user; zero on routes without a session.
func currentUser(r *http.Request) auth.User {
	u, _ := r.Context().Value(userKey{}).(auth.User)
	return u
}

// maxLogValue is how many bytes the audit log keeps of a name or header a request
// sent: a 1 MB X-Forwarded-For on a failed login would be a 1 MB log line.
const maxLogValue = 256

// audit logs a security event with who made the request (user.name) and from
// where. Behind the TLS proxy, network.peer.address is the proxy, and
// http.request.header.x-forwarded-for is the header as it came, which the client
// can add to. Never pass it a password or a token. Each text is cut to maxLogValue,
// or the header to its last maxLogValue, so what a request sends can't make a log line
// of any size.
func audit(r *http.Request, level slog.Level, msg string, args ...any) {
	if u := currentUser(r); u.Username != "" {
		args = append(args, "user.name", u.Username)
	}
	for i, a := range args {
		if v, ok := a.(string); ok && len(v) > maxLogValue {
			args[i] = v[:maxLogValue]
		}
	}
	if host, port, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		p, _ := strconv.Atoi(port)
		args = append(args, "network.peer.address", host, "network.peer.port", p)
	}
	if f := r.Header.Values("X-Forwarded-For"); len(f) > 0 {
		// The end is kept: the proxy adds the address it saw last.
		var kept []string
		for room := maxLogValue; len(f) > 0 && room > 0; f = f[:len(f)-1] {
			v := f[len(f)-1]
			v = v[max(0, len(v)-room):]
			kept = append([]string{v}, kept...)
			room -= len(v) + 1
		}
		args = append(args, "http.request.header.x-forwarded-for", kept)
	}
	slog.Log(r.Context(), level, msg, args...)
}

func (s *Server) sessionCookieName() string {
	if s.Dev {
		return devSessionCookie
	}
	return sessionCookie
}

func (s *Server) requireLogin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(s.sessionCookieName())
		if err == nil {
			u, err := s.auth.SessionUser(r.Context(), c.Value)
			if err == nil {
				next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userKey{}, u)))
				return
			}
			if !errors.Is(err, auth.ErrNoSession) {
				s.serverError(w, r, err)
				return
			}
		}
		http.Redirect(w, r, "/login", http.StatusSeeOther)
	})
}

func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusOK, views.Home(views.Tagline()))
}

func (s *Server) loginPage(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusOK, views.Login("", views.Tagline()))
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	token, expires, err := s.auth.Login(r.Context(), r.FormValue("username"), r.FormValue("password"))
	name := r.FormValue("username")
	if len(name) > 64 {
		name = name[:64] // the log keeps no more of what was typed
	}
	if errors.Is(err, auth.ErrInvalidCredentials) {
		audit(r, slog.LevelWarn, "login failed", "user.name", name)
		s.render(w, r, http.StatusUnauthorized, views.Login("Wrong username or password.", views.Tagline()))
		return
	}
	var tooMany *auth.TooManyAttemptsError
	if errors.As(err, &tooMany) {
		audit(r, slog.LevelWarn, "login refused: too many failures", "user.name", name, "mwga.retry_after_seconds", int(tooMany.RetryAfter.Round(time.Second)/time.Second))
		w.Header().Set("Retry-After", strconv.Itoa(int((tooMany.RetryAfter+time.Second-1)/time.Second)))
		msg := "Too many failed logins. Try again in " + minutes(tooMany.RetryAfter) + "."
		s.render(w, r, http.StatusTooManyRequests, views.Login(msg, views.Tagline()))
		return
	}
	if errors.Is(err, auth.ErrBusy) {
		w.Header().Set("Retry-After", "5")
		s.render(w, r, http.StatusServiceUnavailable, views.Login("Too many logins at once. Try again in a moment.", views.Tagline()))
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	audit(r, slog.LevelInfo, "login", "user.name", name)
	http.SetCookie(w, &http.Cookie{
		Name: s.sessionCookieName(), Value: token, Path: "/", Expires: expires,
		HttpOnly: true, Secure: !s.Dev, SameSite: http.SameSiteLaxMode,
	})
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// minutes is d rounded up to whole minutes, as "1 minute" or "5 minutes".
func minutes(d time.Duration) string {
	n := int((d + time.Minute - 1) / time.Minute)
	if n == 1 {
		return "1 minute"
	}
	return strconv.Itoa(n) + " minutes"
}

// savePreferences stores the sidebar toggles (theme=light|dark, privacy=1|0) in
// cookies; the page has already switched itself.
func (s *Server) savePreferences(w http.ResponseWriter, r *http.Request) {
	set := func(name, value string) {
		http.SetCookie(w, &http.Cookie{
			Name: name, Value: value, Path: "/", MaxAge: 365 * 24 * 60 * 60,
			HttpOnly: true, Secure: !s.Dev, SameSite: http.SameSiteLaxMode,
		})
	}
	if t := r.FormValue("theme"); t == "light" || t == "dark" {
		set(themeCookie, t)
	}
	if p := r.FormValue("privacy"); p == "1" || p == "0" {
		set(privacyCookie, p)
	}
	if c := r.FormValue("cards"); c == "1" || c == "0" {
		set(cardsCookie, c)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(s.sessionCookieName()); err == nil {
		if err := s.auth.Logout(r.Context(), c.Value); err != nil {
			s.serverError(w, r, err)
			return
		}
	}
	http.SetCookie(w, &http.Cookie{
		Name: s.sessionCookieName(), Path: "/", Expires: time.Unix(0, 0), MaxAge: -1,
		HttpOnly: true, Secure: !s.Dev, SameSite: http.SameSiteLaxMode,
	})
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (s *Server) render(w http.ResponseWriter, r *http.Request, status int, c templ.Component) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := c.Render(s.pageContext(r), w); err != nil {
		slog.Error("render", "url.path", r.URL.Path, "exception.message", err)
	}
}

// pageContext adds what the layout needs for full-page renders: display
// preferences from cookies, and the sidebar's data for logged-in pages. htmx
// requests swap fragments and never render the layout, so they skip this.
func (s *Server) pageContext(r *http.Request) context.Context {
	ctx := r.Context()
	if partial(r) {
		return ctx
	}
	var p views.Prefs
	if c, err := r.Cookie(themeCookie); err == nil && (c.Value == "light" || c.Value == "dark") {
		p.Theme = c.Value
	}
	if c, err := r.Cookie(privacyCookie); err == nil {
		p.Privacy = c.Value == "1"
	}
	if c, err := r.Cookie(cardsCookie); err == nil {
		p.CardsOpen = c.Value == "1"
	}
	ctx = views.WithPrefs(ctx, p)
	u, ok := ctx.Value(userKey{}).(auth.User)
	if !ok {
		return ctx
	}
	accounts, err := s.ledger.Accounts(ctx)
	if err != nil {
		slog.Error("sidebar accounts", "exception.message", err)
		return ctx
	}
	current, budgets, err := s.currentBudget(r)
	if err != nil {
		slog.Error("sidebar budgets", "exception.message", err)
		return ctx
	}
	combined := r.URL.Query().Get("budget")
	if combined == "" {
		combined = current.ID
	}
	return views.WithSidebar(ctx, &views.Sidebar{Username: u.Username, Admin: u.Admin, Path: r.URL.Path,
		Accounts: views.OpenAccounts(accounts), Budgets: budgets, Combined: combined, Version: s.Version})
}

// sidebarAccounts is the sidebar's account list as an out-of-band update, sent
// with responses that may change balances. combined is the budget whose combined
// view is open, when active is "on-budget".
func (s *Server) sidebarAccounts(ctx context.Context, active, combined string) (templ.Component, error) {
	accounts, err := s.ledger.Accounts(ctx)
	if err != nil {
		return nil, err
	}
	budgets, err := s.ledger.OpenBudgets(ctx)
	if err != nil {
		return nil, err
	}
	return views.SidebarAccounts(views.OpenAccounts(accounts), budgets, active, combined, true), nil
}

// fail renders a validation error as 422, a missing row as 404, anything else as 500.
func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	var ve *ledger.ValidationError
	switch {
	case errors.As(err, &ve):
		s.message(w, r, http.StatusUnprocessableEntity, "Can't do that", ve.Msg)
	case errors.Is(err, ledger.ErrNotFound):
		s.message(w, r, http.StatusNotFound, "Not found", "That item doesn't exist anymore.")
	default:
		s.serverError(w, r, err)
	}
}

func (s *Server) serverError(w http.ResponseWriter, r *http.Request, err error) {
	slog.Error("request failed", "http.request.method", r.Method, "url.path", r.URL.Path, "exception.message", err)
	s.message(w, r, http.StatusInternalServerError, "Something went wrong", "The error was logged on the server.")
}

// partial is an htmx request that swaps one section. htmx also sends full-page
// requests (HX-Request-Type: full), when the back button restores a pushed URL.
func partial(r *http.Request) bool {
	return r.Header.Get("HX-Request") == "true" && r.Header.Get("HX-Request-Type") != "full"
}

// message renders a full page, or for htmx requests just a banner in place of the target.
func (s *Server) message(w http.ResponseWriter, r *http.Request, status int, title, msg string) {
	if partial(r) {
		s.render(w, r, status, views.ErrorBanner(title+": "+msg))
		return
	}
	s.render(w, r, status, views.Message(title, msg))
}
