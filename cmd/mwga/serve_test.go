package main

import (
	"context"
	"testing"
	"time"

	"mwga/internal/db"
	"mwga/internal/ledger"
)

func TestNextInterestRun(t *testing.T) {
	lisbon, err := time.LoadLocation("Europe/Lisbon")
	if err != nil {
		t.Fatal(err)
	}
	const layout = "2006-01-02 15:04 -0700"
	for now, want := range map[string]string{
		"2026-12-21 04:59 +0000": "2026-12-21 05:00 +0000",
		"2026-12-21 05:00 +0000": "2026-12-22 05:00 +0000",
		"2026-12-31 18:00 +0000": "2027-01-01 05:00 +0000",
		// The clocks go forward on 2027-03-28 and back on 2027-10-31, both at 01:00 UTC.
		"2027-03-27 05:00 +0000": "2027-03-28 05:00 +0100",
		"2027-10-30 05:00 +0100": "2027-10-31 05:00 +0000",
	} {
		n, err := time.Parse(layout, now)
		if err != nil {
			t.Fatal(err)
		}
		if got := nextInterestRun(n.In(lisbon)).Format(layout); got != want {
			t.Errorf("after %s: %s, want %s", now, got, want)
		}
	}
}

// The server adds what is missing as soon as it starts, and stops when asked.
func TestInterestRunsAtStart(t *testing.T) {
	conn := db.OpenTest(t)
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	l := ledger.New(conn)
	a, err := l.CreateAccount(ctx, ledger.NewAccount{Name: "Savings"})
	if err != nil {
		t.Fatal(err)
	}
	day := func(ago int) string { return time.Now().AddDate(0, 0, -ago).Format(ledger.DateLayout) }
	if _, _, err := l.CreateTransaction(ctx, ledger.TxInput{AccountID: a, Date: day(10), Amount: 1000000}); err != nil {
		t.Fatal(err)
	}
	if err := l.SetInterest(ctx, a, ledger.Interest{Active: true, Schedule: ledger.Daily, TANB: 2500, YearDays: 365}); err != nil {
		t.Fatal(err)
	}
	// Three missed days, instead of the one turning it on just paid.
	if _, err := conn.ExecContext(ctx, `DELETE FROM transactions WHERE notes LIKE 'TANB %'; UPDATE interest SET counted_through = ?`, day(4)); err != nil {
		t.Fatal(err)
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		payInterest(ctx, l)
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, n, err := l.Register(ctx, a, 1); err != nil {
			t.Fatal(err)
		} else if n == 4 { // the deposit and three days
			break
		} else if time.Now().After(deadline) {
			t.Fatalf("%d transactions after 5 seconds, want 4", n)
		}
		time.Sleep(10 * time.Millisecond)
	}
	stop()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("still running after the server stopped")
	}
}
