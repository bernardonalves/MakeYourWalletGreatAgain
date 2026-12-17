package main

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"

	"golang.org/x/term"

	"mwga/internal/auth"
	"mwga/internal/db"
	"mwga/internal/importer/actual"
	"mwga/internal/ledger"
)

// version is set at build time: -ldflags "-X main.version=v1.2.3".
var version = "dev"

const usage = `usage: mwga <command>

commands:
  serve                       start the web server
  version                     print the version
  create-user <username>      add a login (prompts for the password)
  rename-user <old> <new>     rename a user, the admin included
  create-token <user> <name>  create an API token for a user and print it once
  revoke-token <user> <name>  delete one of a user's API tokens
  import-actual <export.zip>  import an Actual Budget export into an empty database;
                              add --budget <name> to import it into that empty budget
  delete-account <name>       show what deleting a closed off-budget account removes;
                              add --yes to back up the database and delete it

environment:
  MWGA_DB    database file (default ./mwga.db)
  MWGA_ADDR  listen address (default 127.0.0.1:8080)
  MWGA_DEV   set to 1 to allow login over plain http (drops the Secure cookie flag)
`

func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		fmt.Print(usage)
		return nil
	}
	cmd, args := args[0], args[1:]
	if cmd == "version" {
		fmt.Println(version)
		return nil
	}
	arg := func() (string, error) {
		if len(args) != 1 {
			return "", fmt.Errorf("%s takes exactly one argument\n\n%s", cmd, usage)
		}
		return args[0], nil
	}

	conn, err := db.Open(ctx, env("MWGA_DB", "mwga.db"))
	if err != nil {
		return err
	}
	defer conn.Close()
	// For the token commands: the user named first, then the token's name.
	userAndName := func() (auth.User, string, error) {
		if len(args) != 2 {
			return auth.User{}, "", fmt.Errorf("%s takes a username and a token name\n\n%s", cmd, usage)
		}
		u, err := auth.New(conn).UserByName(ctx, args[0])
		return u, args[1], err
	}

	switch cmd {
	case "serve":
		return serve(ctx, conn)
	case "create-user":
		name, err := arg()
		if err != nil {
			return err
		}
		pw, err := readPassword()
		if err != nil {
			return err
		}
		if err := auth.New(conn).CreateUser(ctx, name, pw); err != nil {
			return err
		}
		fmt.Printf("user %q created\n", name)
	case "rename-user":
		if len(args) != 2 {
			return fmt.Errorf("rename-user takes the current name and the new one\n\n%s", usage)
		}
		if err := auth.New(conn).RenameByName(ctx, args[0], args[1]); err != nil {
			return err
		}
		fmt.Printf("user %q is now %q\n", args[0], strings.TrimSpace(args[1]))
	case "create-token":
		u, name, err := userAndName()
		if err != nil {
			return err
		}
		token, err := auth.New(conn).CreateAPIToken(ctx, u.ID, name)
		if err != nil {
			return err
		}
		fmt.Printf("%s\n\nStore it now; it can't be shown again.\n", token)
	case "revoke-token":
		u, name, err := userAndName()
		if err != nil {
			return err
		}
		if err := auth.New(conn).RevokeAPIToken(ctx, u.ID, name); err != nil {
			return err
		}
		fmt.Printf("token %q revoked\n", name)
	case "delete-account":
		return deleteAccount(ctx, conn, env("MWGA_DB", "mwga.db"), args, os.Stdout)
	case "import-actual":
		return importActual(ctx, conn, args, os.Stdout)
	default:
		return fmt.Errorf("unknown command %q\n\n%s", cmd, usage)
	}
	return nil
}

func readPassword() (string, error) {
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil && line == "" {
			return "", err
		}
		return strings.TrimRight(line, "\r\n"), nil
	}
	fmt.Print("Password: ")
	pw, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Println()
	if err != nil {
		return "", err
	}
	fmt.Print("Repeat password: ")
	again, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Println()
	if err != nil {
		return "", err
	}
	if string(pw) != string(again) {
		return "", errors.New("passwords don't match")
	}
	return string(pw), nil
}

// importActual imports an Actual export into an empty database's Default budget or,
// with --budget, into that empty budget (by name or id).
func importActual(ctx context.Context, conn *sql.DB, args []string, out io.Writer) error {
	var paths []string
	ref := ""
	for i := 0; i < len(args); i++ {
		if args[i] == "--budget" && i+1 < len(args) {
			ref = args[i+1]
			i++
		} else {
			paths = append(paths, args[i])
		}
	}
	if len(paths) != 1 {
		return fmt.Errorf("import-actual takes an export file, and --budget <name> to import into that budget\n\n%s", usage)
	}
	var r actual.Report
	var err error
	into := ""
	if ref == "" {
		r, err = actual.Import(ctx, conn, paths[0])
	} else {
		var b ledger.Budget
		if b, err = budgetNamed(ctx, conn, ref); err != nil {
			return err
		}
		into = " into " + b.Name + ":"
		r, err = actual.ImportInto(ctx, conn, paths[0], b.ID)
	}
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Imported%s %d accounts, %d category groups, %d categories, %d payees, %d transactions.\n",
		into, r.Accounts, r.Groups, r.Categories, r.Payees, r.Transactions)
	list := func(title string, items []string) {
		if len(items) == 0 {
			return
		}
		fmt.Fprintf(out, "\n%s (%d):\n", title, len(items))
		for _, s := range items {
			fmt.Fprintln(out, "  "+s)
		}
	}
	list("Payees merged (same name)", r.MergedPayees)
	list("Categories skipped (their group was deleted)", r.SkippedCategories)
	list("Transfers without a matching other leg, imported as plain transactions", r.UnpairedTransfers)
	if r.OffBudgetCategoriesCleared > 0 {
		fmt.Fprintf(out, "\nCategories removed from %d off-budget transactions.\n", r.OffBudgetCategoriesCleared)
	}

	fmt.Fprintln(out)
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', tabwriter.AlignRight)
	fmt.Fprintln(w, "Account\tActual\tmwga\tActual cleared\tmwga cleared\t")
	for _, b := range r.Balances {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t\n", b.Account,
			ledger.FormatAmount(b.ActualBalance), ledger.FormatAmount(b.MwgaBalance),
			ledger.FormatAmount(b.ActualCleared), ledger.FormatAmount(b.MwgaCleared))
	}
	w.Flush()
	fmt.Fprintf(out, "\n%d mismatches\n", r.Mismatches)

	fmt.Fprintf(out, "\nImported %d budget amounts and %d rollover changes.\n", r.Budgets, r.Rollovers)
	list("Rollovers that stop because Actual saved no later months; turn them on again in mwga from that month if they should continue", r.RolloverStops)
	list("Budget mismatches (first 10)", r.BudgetMismatchSamples)
	fmt.Fprintf(out, "\n%d budget mismatches\n", r.BudgetMismatches)

	if r.Mismatches > 0 || r.BudgetMismatches > 0 {
		return errors.New("imported numbers don't match Actual")
	}
	return nil
}

// budgetNamed finds a budget by id or by name, in any case.
func budgetNamed(ctx context.Context, conn *sql.DB, ref string) (ledger.Budget, error) {
	budgets, err := ledger.New(conn).Budgets(ctx)
	if err != nil {
		return ledger.Budget{}, err
	}
	for _, b := range budgets {
		if b.ID == ref || strings.EqualFold(b.Name, strings.TrimSpace(ref)) {
			return b, nil
		}
	}
	return ledger.Budget{}, fmt.Errorf("no budget named %q", ref)
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
