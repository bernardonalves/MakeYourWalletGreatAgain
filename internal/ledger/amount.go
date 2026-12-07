package ledger

import (
	"strconv"
	"strings"
	"unicode"
)

// ParseAmount converts user input to minor units (cents). It accepts "12.50",
// "12,50", "-12.5" and "1.234,56": the last '.' or ',' followed by 1-2 digits
// is the decimal separator, and every other separator is dropped. Spaces of any
// kind (iOS uses non-breaking ones to group thousands) are ignored, and the Unicode
// minus sign counts as '-'.
func ParseAmount(s string) (int64, error) {
	s = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		if r == '\u2212' {
			return '-'
		}
		return r
	}, s)
	neg := false
	if s != "" && (s[0] == '-' || s[0] == '+') {
		neg = s[0] == '-'
		s = s[1:]
	}
	if s == "" {
		return 0, invalid("amount", "amount is required")
	}

	whole, frac := s, ""
	if i := strings.LastIndexAny(s, ".,"); i >= 0 {
		if after := s[i+1:]; len(after) >= 1 && len(after) <= 2 {
			whole, frac = s[:i], after
		}
	}
	whole = strings.NewReplacer(".", "", ",", "").Replace(whole)
	if whole == "" {
		whole = "0"
	}
	if len(frac) == 1 {
		frac += "0"
	}
	if frac == "" {
		frac = "00"
	}
	if len(whole) > 13 || !digits(whole) || !digits(frac) {
		return 0, invalid("amount", "%q is not a valid amount", s)
	}

	w, _ := strconv.ParseInt(whole, 10, 64)
	f, _ := strconv.ParseInt(frac, 10, 64)
	cents := w*100 + f
	if neg {
		cents = -cents
	}
	return cents, nil
}

func digits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// FormatAmount renders minor units as "-1,234.56".
func FormatAmount(cents int64) string {
	sign := ""
	if cents < 0 {
		sign = "-"
		cents = -cents
	}
	whole := strconv.FormatInt(cents/100, 10)
	var b strings.Builder
	for i, r := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	frac := strconv.FormatInt(cents%100, 10)
	if len(frac) == 1 {
		frac = "0" + frac
	}
	return sign + b.String() + "." + frac
}

// FormatPlain renders minor units for an input field: "1234.56", no sign.
func FormatPlain(cents int64) string {
	if cents < 0 {
		cents = -cents
	}
	frac := strconv.FormatInt(cents%100, 10)
	if len(frac) == 1 {
		frac = "0" + frac
	}
	return strconv.FormatInt(cents/100, 10) + "." + frac
}
