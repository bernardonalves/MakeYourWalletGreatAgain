package web

import (
	"errors"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/go-chi/chi/v5"

	"mwga/internal/auth"
	"mwga/internal/importer/actual"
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

// maxActualImport bounds an Actual export upload; years of data are a few MB.
const maxActualImport = 64 << 20

// importActualPage is Settings > Budgets > Import from Actual: the form that imports
// an Actual export into the empty budget {id}.
func (s *Server) importActualPage(w http.ResponseWriter, r *http.Request) {
	b, err := s.ledger.Budget(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, views.ImportActual(views.ImportActualPage{Budget: b}))
}

// importActual imports the uploaded export into {id} and shows the result; a refused
// import shows the form again with the reason.
func (s *Server) importActual(w http.ResponseWriter, r *http.Request) {
	b, err := s.ledger.Budget(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	rep, err := s.importUpload(w, r, b.ID)
	var refused *actual.Refusal
	if errors.As(err, &refused) {
		s.render(w, r, http.StatusUnprocessableEntity, views.ImportActual(views.ImportActualPage{Budget: b, Error: refused.Error()}))
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, views.ImportActual(views.ImportActualPage{Budget: b, Report: &rep}))
}

// importUpload copies the uploaded "file" to a temporary file, since the importer
// opens the export as a zip on disk, and imports it into budgetID.
func (s *Server) importUpload(w http.ResponseWriter, r *http.Request, budgetID string) (actual.Report, error) {
	choose := &actual.Refusal{Err: errors.New("choose the .zip exported from Actual")}
	r.Body = http.MaxBytesReader(w, r.Body, maxActualImport)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return actual.Report{}, &actual.Refusal{Err: errors.New("the file is larger than 64 MB")}
		}
		return actual.Report{}, choose
	}
	f, _, err := r.FormFile("file")
	if err != nil {
		return actual.Report{}, choose
	}
	defer f.Close()
	tmp, err := os.CreateTemp("", "mwga-actual-*.zip")
	if err != nil {
		return actual.Report{}, err
	}
	defer os.Remove(tmp.Name())
	_, err = io.Copy(tmp, f)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return actual.Report{}, err
	}
	return actual.ImportInto(r.Context(), s.DB, tmp.Name(), budgetID)
}
