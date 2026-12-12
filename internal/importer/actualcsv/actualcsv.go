// Package actualcsv reads the CSV that Actual Budget's account screen exports
// (exportQueryToCSV in packages/loot-core/src/server/transactions/export/
// export-to-csv.ts at commit fe34284). See docs/specs/actual-csv-import.md.
package actualcsv

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"

	"mwga/internal/ledger"
)

type File struct {
	Account string             // from the Account column, "" if absent
	Rows    []ledger.ImportRow // in file order, split parents left out
}

// splitPrefix is what Actual puts in front of the notes of a split's parent and parts.
var splitPrefix = regexp.MustCompile(`^\(SPLIT (INTO \d+|\d+ OF \d+)\) ?`)

func Parse(r io.Reader) (File, error) {
	var f File
	br := bufio.NewReader(r)
	if b, _ := br.Peek(3); bytes.Equal(b, []byte("\xef\xbb\xbf")) {
		_, _ = br.Discard(3) // the 3 bytes were just peeked
	}
	cr := csv.NewReader(br)
	header, err := cr.Read()
	if errors.Is(err, io.EOF) {
		return f, invalid("the file is empty")
	}
	if err != nil {
		return f, invalid("this isn't a CSV file: %v", err)
	}
	col := map[string]int{}
	for i, h := range header {
		col[strings.TrimSpace(h)] = i
	}
	for _, need := range []string{"Date", "Amount"} {
		if _, ok := col[need]; !ok {
			return f, invalid("the file has no %s column; export it from the account's menu in Actual", need)
		}
	}

	var accounts []string
	for {
		rec, err := cr.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return f, invalid("%v", err)
		}
		line, _ := cr.FieldPos(0)
		get := func(name string) string {
			if i, ok := col[name]; ok && i < len(rec) {
				return unguard(strings.TrimSpace(rec[i]))
			}
			return ""
		}
		if a := get("Account"); a != "" && !slices.Contains(accounts, a) {
			accounts = append(accounts, a)
		}
		if split := get("Split_Amount"); split != "" {
			total, err := ledger.ParseAmount(split)
			if err != nil {
				return f, invalid("line %d: Split_Amount: %v", line, err)
			}
			if total != 0 {
				continue // a split's parent; its parts follow as their own rows
			}
		}
		amount, err := ledger.ParseAmount(get("Amount"))
		if err != nil {
			return f, invalid("line %d: %v", line, err)
		}
		row := ledger.ImportRow{
			Line: line, Date: get("Date"), Amount: amount, Payee: get("Payee"),
			Notes: strings.TrimSpace(splitPrefix.ReplaceAllString(get("Notes"), "")),
			Group: get("Category_Group"), Category: get("Category"),
		}
		switch c := get("Cleared"); c {
		case "Cleared":
			row.Cleared = true
		case "Reconciled":
			row.Cleared, row.Reconciled = true, true
		case "Not cleared", "":
		default:
			return f, invalid("line %d: Cleared must be Cleared, Not cleared or Reconciled, got %q", line, c)
		}
		row.StartingBalance = row.Payee == "Starting Balance"
		f.Rows = append(f.Rows, row)
	}
	if len(accounts) > 1 {
		return f, invalid("the file has transactions from %d accounts (%s); export one account at a time", len(accounts), strings.Join(accounts, ", "))
	}
	if len(accounts) == 1 {
		f.Account = accounts[0]
	}
	return f, nil
}

// unguard undoes Actual's spreadsheet formula guard: text starting with = + - @ or
// a tab or carriage return is written with a ' in front.
func unguard(s string) string {
	if len(s) > 1 && s[0] == '\'' && strings.ContainsRune("=+-@\t\r", rune(s[1])) {
		return s[1:]
	}
	return s
}

func invalid(format string, args ...any) error {
	return &ledger.ValidationError{Field: "file", Msg: fmt.Sprintf(format, args...)}
}
