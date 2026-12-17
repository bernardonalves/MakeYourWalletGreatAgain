package web

import (
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"mwga/internal/auth"
	"mwga/internal/importer/actualcsv"
	"mwga/internal/ledger"
	"mwga/internal/web/views"
)

const maxImport = 10 << 20

// importAccount creates an account from an Actual CSV export (New account page).
func (s *Server) importAccount(w http.ResponseWriter, r *http.Request) {
	f, err := readImport(w, r)
	var id, name string
	var res ledger.ImportResult
	if err == nil {
		name = strings.TrimSpace(r.FormValue("name"))
		if name == "" {
			name = f.Account
		}
		u, _ := r.Context().Value(userKey{}).(auth.User)
		in := ledger.NewAccount{Name: name, BudgetID: r.FormValue("budget"), CreatedBy: u.ID}
		id, res, err = s.ledger.ImportAccount(r.Context(), in, f.Rows)
	}
	if msg := validationMsg(err); msg != "" {
		s.newAccountForm(w, r, http.StatusUnprocessableEntity, views.NewAccountPage{BudgetID: r.FormValue("budget"), ImportError: msg}, true)
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, views.ImportDone(id, name, res))
}

// importTransactions adds an Actual CSV export to an account (Account Settings) and
// shows the summary in the settings modal.
func (s *Server) importTransactions(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	f, err := readImport(w, r)
	var res ledger.ImportResult
	if err == nil {
		u, _ := r.Context().Value(userKey{}).(auth.User)
		res, err = s.ledger.ImportTransactions(r.Context(), id, u.ID, f.Rows)
	}
	if msg := validationMsg(err); msg != "" {
		s.renderRegisterBody(w, r, http.StatusUnprocessableEntity, id, 1, views.RegisterPage{SettingsOpen: true, AccountError: msg})
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.renderRegisterBody(w, r, http.StatusOK, id, 1, views.RegisterPage{SettingsOpen: true, Imported: &res})
}

// readImport parses the uploaded "file" field as an Actual CSV export.
func readImport(w http.ResponseWriter, r *http.Request) (actualcsv.File, error) {
	r.Body = http.MaxBytesReader(w, r.Body, maxImport)
	if err := r.ParseMultipartForm(maxImport); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return actualcsv.File{}, &ledger.ValidationError{Field: "file", Msg: "the file is larger than 10 MB"}
		}
		return actualcsv.File{}, &ledger.ValidationError{Field: "file", Msg: "choose the CSV file exported from Actual"}
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		return actualcsv.File{}, &ledger.ValidationError{Field: "file", Msg: "choose the CSV file exported from Actual"}
	}
	defer file.Close()
	return actualcsv.Parse(file)
}
