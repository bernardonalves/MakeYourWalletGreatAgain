# Combined view: every on-budget transaction in one list

Goal: a **Combined view** under the on-budget accounts that lists the transactions of every on-budget account together, newest first, with filters for **who** and for **category** (a whole group, one category, or uncategorized). It looks and edits like an account's register, with an Account column added.

Out of scope:
- **Off-budget accounts,** and a combined view for them.
- **Date filters** (a month or a range): the list pages through all of it, newest first.
- **Adding transactions** here: the Add tab and each account page do that.
- **A running balance:** it means nothing across accounts and filters.
- **Search** by payee or notes.

## Done when

1. The sidebar shows **Combined view** under the on-budget accounts, and the phone's Accounts page shows it at the top of the On budget card. It opens `/accounts/on-budget`.
2. The page lists the transactions of every on-budget account, open or closed, newest first, 100 per page, with the account on each row. On a desktop it is a table: Date, Account, Payee, Category, Notes, Amount, cleared check.
3. **Who** (Everyone, Shared, each user) and **Category** (All, each group, each category, Uncategorized) narrow the list. The page shows how many transactions match and their total. The filters live in the URL, so a filtered view can be bookmarked and the back button works.
4. Tapping a row edits it in place, and the cleared check toggles, as in an account's register. Afterwards the list re-renders with the same filters and page.
5. `mise run lint`, `mise run check-generated` and `mise run coverage` pass.

## Decisions

| Topic | Decision | Why |
|---|---|---|
| Accounts included | Every on-budget account, closed ones too. | Closed on-budget accounts are part of the budget's history |
| Transfers | Both legs show, each in its own account, as "Transfer: <other account>". | That is what each account's register shows; the totals still add up |
| Who: Shared | No who, and not a transfer or a starting balance. | Transfers and starting balances belong to nobody, so Shared lists only shared spending and income. They show under Everyone |
| Who: a user | Transactions for that user. | Same as the Who field |
| Who filter shown | Only when the household has more than one user, like the Who field. | Nothing to choose otherwise |
| Category: a group | Every category in it. | The owner's "category/sub-category": groups and their categories |
| Category: Uncategorized | The budget's rule: no category, not a starting balance, not a transfer between two on-budget accounts. | The same transactions the Budget page's "uncategorized" note counts |
| Hidden categories | Listed in the Category filter, marked "(hidden)". | This is for finding transactions, not budgeting |
| Filters in the URL | `?who=all|shared|<user id>&category=<id>|group:<id>|none&page=N`. Changing a filter goes back to page 1. | Bookmarkable, and the back button works. Same `who` values as Statistics |
| How filters apply | Two selects in a form, `hx-get` on change, swapping the list and pushing the URL. Without JavaScript, a Filter button submits it. | Server-first, no client state |
| Matches and total | "57 transactions, -1,234.00" above the list, in `class="money"`. | Answers "how much went to X" without the Budget page |
| Editing | Rows reuse `TxRow` and the inline editor, with a new `from` section, `combined:<page>:<filters>`. | The edit and cleared flows already re-render their section by `from` |
| Phone | The two-line rows of the register, with the account added to the second line. | Same as the register |

## Data

One query, `ListOnBudgetRegister`, with the register's columns plus `account_id` and `account_name`. It runs over every on-budget account with optional filters (`sqlc.narg`): who (all, shared or a user id) and category (a category id, a group id, or uncategorized). Ordered like the register. `CountOnBudgetRegister` returns the count and the sum under the same filters.

```go
type RegisterFilter struct {
	Who           Who    // All, Shared or a user id, as on Statistics
	CategoryID    string // "" for all
	GroupID       string
	Uncategorized bool
}

func (l *Ledger) OnBudgetRegister(ctx context.Context, f RegisterFilter, page int) (rows []RegisterRow, count int, total int64, err error)
```

`RegisterRow` gains `AccountID` and `AccountName`. `Who` moves from `stats` to `ledger` (`stats` already imports `ledger` through `budget`, so the reverse would be a cycle), and `stats` uses `ledger.Who`.

## Pages

- **Sidebar:** under the on-budget accounts, a **Combined view** link with a list icon, highlighted on its page. No amount: the On budget heading already shows the total.
- **Phone Accounts page:** the first row of the On budget card.
- **`/accounts/on-budget`:** the title "Combined view", "On-budget accounts" under it, the filter form, the matches and total, then the list (`#register`) and the page links, which keep the filters.

## Tests

- **`ledger`:**
  - every on-budget account's rows, closed ones too, and no off-budget rows;
  - each who filter, including that Shared leaves out transfers and starting balances;
  - each category filter, Uncategorized matching the budget's uncategorized count for a month;
  - the count and total;
  - paging.
- **`web`:**
  - the sidebar and the Accounts page link;
  - the page with each filter;
  - the URL keeping filters across pages;
  - editing a row and toggling cleared re-render the list with the same filters;
  - no Who filter in a one-user household.
- **Browser check:** desktop and phone, filters, an edit.

## Implementation order

1. Query and `ledger.OnBudgetRegister`, with tests.
2. The page, filters, links and editing, with tests and the browser check.
3. Docs: `architecture.md`, decision 29, README feature line.
