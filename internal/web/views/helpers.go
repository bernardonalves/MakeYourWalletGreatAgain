package views

import (
	"fmt"

	"mwga/internal/ledger"
)

func money(cents int64) string { return ledger.FormatAmount(cents) }

func amountClass(cents int64) string {
	if cents < 0 {
		return "tabular-nums text-rose-700 dark:text-rose-400"
	}
	return "tabular-nums text-emerald-700 dark:text-emerald-400"
}

func pageURL(accountID string, page int) string {
	return fmt.Sprintf("/accounts/%s?page=%d", accountID, page)
}

const (
	input  = "block w-full rounded-lg border border-stone-300 bg-white px-3 py-2.5 text-base dark:border-stone-700 dark:bg-stone-900"
	label  = "block text-sm font-medium text-stone-600 dark:text-stone-400 mb-1"
	button = "rounded-lg bg-teal-700 px-4 py-2.5 font-medium text-white active:bg-teal-800 disabled:opacity-50"
	subtle = "rounded-lg border border-stone-300 px-3 py-2 text-sm dark:border-stone-700"
	danger = "rounded-lg border border-rose-300 px-3 py-2 text-sm text-rose-700 dark:border-rose-800 dark:text-rose-400"
	card   = "rounded-xl bg-white shadow-sm ring-1 ring-stone-200 dark:bg-stone-900 dark:ring-stone-800"
	link   = "text-teal-700 underline-offset-2 hover:underline dark:text-teal-400"
)
