package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"mwga/internal/db"
	"mwga/internal/ledger"
)

// deleteAccount prints what deleting a closed off-budget account would remove. With
// --yes it writes a backup copy of the database next to dbPath, then deletes it.
func deleteAccount(ctx context.Context, conn *sql.DB, dbPath string, args []string, out io.Writer) error {
	yes := false
	var names []string
	for _, a := range args {
		if a == "--yes" {
			yes = true
		} else {
			names = append(names, a)
		}
	}
	if len(names) != 1 {
		return fmt.Errorf("delete-account takes an account name, and --yes to delete it\n\n%s", usage)
	}
	l := ledger.New(conn)
	a, err := l.ResolveAccount(ctx, names[0])
	if errors.Is(err, ledger.ErrNotFound) {
		return fmt.Errorf("no account named %q", names[0])
	}
	if err != nil {
		return err
	}
	// Refusals come before the backup, so they leave no file behind.
	d, err := l.AccountDeletion(ctx, a.ID)
	if err != nil {
		return err
	}
	if !yes {
		fmt.Fprintf(out, "%s (closed, off budget) would be deleted with %s and %s.\n", a.Name, plural(d.Transactions, "transaction"), plural(d.Cards, "card"))
		if d.Transfers > 0 {
			fmt.Fprintf(out, "%s other accounts: their other side stays there, as a plain transaction paid to %q.\n", plural(d.Transfers, "transfer")+" with", a.Name)
		}
		if d.Locked > 0 {
			fmt.Fprintf(out, "%d of its transactions are locked by a reconciliation; they go too.\n", d.Locked)
		}
		if d.Rules > 0 {
			fmt.Fprintf(out, "%s matching on it or setting one of its cards go too.\n", plural(d.Rules, "rule"))
		}
		// Accounts closed in mwga hold nothing, but ones imported closed from Actual can.
		if a.Balance != 0 {
			fmt.Fprintf(out, "It still holds %s, which goes with it.\n", ledger.FormatAmount(a.Balance))
		}
		fmt.Fprintf(out, "Nothing has changed. To delete it, run this again with --yes; a backup copy of the database is written first.\n")
		return nil
	}

	backup := fmt.Sprintf("%s.before-delete-%s-%s", dbPath, slug(a.Name), time.Now().Format("20060102-150405"))
	if err := db.Backup(ctx, conn, backup); err != nil {
		return fmt.Errorf("backing up to %s: %w", backup, err)
	}
	if d, err = l.DeleteAccount(ctx, a.ID); err != nil {
		return err
	}
	fmt.Fprintf(out, "Deleted %s, with %s and %s.\n", a.Name, plural(d.Transactions, "transaction"), plural(d.Cards, "card"))
	if a.Balance != 0 {
		fmt.Fprintf(out, "The %s it held went with it.\n", ledger.FormatAmount(a.Balance))
	}
	if d.Transfers > 0 {
		fmt.Fprintf(out, "The other side of %s is now paid to %q.\n", plural(d.Transfers, "transfer"), a.Name)
	}
	fmt.Fprintf(out, "Backup from just before: %s\n", backup)
	return nil
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

var unsafeChars = regexp.MustCompile(`[^A-Za-z0-9_-]+`)

// slug makes an account name safe in a file name: "Old Broker / EUR" -> "Old-Broker-EUR".
func slug(name string) string {
	if s := strings.Trim(unsafeChars.ReplaceAllString(name, "-"), "-"); s != "" {
		return s
	}
	return "account"
}
