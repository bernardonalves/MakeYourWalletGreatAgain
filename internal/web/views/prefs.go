package views

import "context"

// Prefs are per-browser display choices, read from cookies on full-page renders.
type Prefs struct {
	Theme     string // "light", "dark", or "" to follow the system
	Privacy   bool   // blur amounts
	CardsOpen bool   // show the cards panel on account pages
}

type prefsKey struct{}

func WithPrefs(ctx context.Context, p Prefs) context.Context {
	return context.WithValue(ctx, prefsKey{}, p)
}

// htmlClass is the class list of <html>: the theme override, privacy mode and the
// cards panel.
func htmlClass(ctx context.Context) string {
	p, _ := ctx.Value(prefsKey{}).(Prefs)
	c := p.Theme
	if p.Privacy {
		c += " privacy"
	}
	if p.CardsOpen {
		c += " cards-open"
	}
	return c
}
