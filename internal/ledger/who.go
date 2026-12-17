package ledger

import (
	"database/sql"
	"strconv"
)

// Who picks whose transactions to show: All, Shared (no who) or a user id. Statistics
// and the combined view filter by it, with ?who= values from String.
type Who int64

const (
	All    Who = -1
	Shared Who = 0
)

// ParseWho reads the ?who= value: "shared", a user id, or anything else for All.
func ParseWho(s string) Who {
	if s == "shared" {
		return Shared
	}
	if id, err := strconv.ParseInt(s, 10, 64); err == nil && id > 0 {
		return Who(id)
	}
	return All
}

// String is the ?who= value that selects w.
func (w Who) String() string {
	switch w {
	case All:
		return "all"
	case Shared:
		return "shared"
	}
	return strconv.FormatInt(int64(w), 10)
}

// Includes says whether a transaction for forUser (no value: shared) belongs to w.
func (w Who) Includes(forUser sql.NullInt64) bool {
	switch w {
	case All:
		return true
	case Shared:
		return !forUser.Valid
	}
	return forUser.Valid && forUser.Int64 == int64(w)
}
