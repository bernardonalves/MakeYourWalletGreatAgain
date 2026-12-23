package web

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"mwga/internal/ledger"
	"mwga/internal/web/views"
)

// saveInterest saves an account's interest settings; an error reopens the settings
// with the typed values.
func (s *Server) saveInterest(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	f := views.InterestForm{
		Active: r.FormValue("active") != "", Schedule: r.FormValue("schedule"), TANB: r.FormValue("tanb"), Tax: r.FormValue("tax"),
		YearDays: r.FormValue("year_days"), CategoryID: r.FormValue("category"), CardID: r.FormValue("card"),
	}
	in, err := parseInterest(f)
	if err == nil {
		err = s.ledger.SetInterest(r.Context(), id, in)
	}
	if msg := validationMsg(err); msg != "" {
		s.renderRegisterBody(w, r, http.StatusUnprocessableEntity, id, 1, views.RegisterPage{SettingsOpen: true, AccountError: msg, InterestForm: &f})
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.renderRegisterBody(w, r, http.StatusOK, id, 1, views.RegisterPage{})
}

// parseInterest reads the typed settings. With the box unticked the rest doesn't matter.
func parseInterest(f views.InterestForm) (ledger.Interest, error) {
	in := ledger.Interest{Active: f.Active, Schedule: f.Schedule, YearDays: 365, CategoryID: f.CategoryID, CardID: f.CardID}
	if !f.Active {
		return in, nil
	}
	if f.YearDays == "360" {
		in.YearDays = 360
	}
	var err error
	if in.TANB, err = ledger.ParsePercent(f.TANB); err != nil {
		return in, &ledger.ValidationError{Field: "tanb", Msg: "enter the TANB as a percentage, like 2.5"}
	}
	if in.Tax, err = ledger.ParsePercent(f.Tax); err != nil {
		return in, &ledger.ValidationError{Field: "tax", Msg: "enter the withholding tax as a percentage, or 0 if you're exempt"}
	}
	return in, nil
}

// runInterest adds the interest a missed or failed run left out of one account.
func (s *Server) runInterest(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := s.ledger.PayAccountInterest(r.Context(), id); err != nil {
		slog.Error("adding interest failed", "mwga.account.id", id, "exception.message", err)
		s.renderRegisterBody(w, r, http.StatusInternalServerError, id, 1, views.RegisterPage{
			SettingsOpen: true, AccountError: "Adding the interest failed, and nothing was added. The cause is in the server's log.",
		})
		return
	}
	s.renderRegisterBody(w, r, http.StatusOK, id, 1, views.RegisterPage{SettingsOpen: true})
}
