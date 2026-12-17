# Combined view: every on-budget transaction in one list

Goal: a **Combined view** under the on-budget accounts that lists the transactions of every on-budget account together, newest first, with three checkbox filters: **who**, **group** and **category** (uncategorized included). Any mix can be ticked. It looks and edits like an account's register, with an Account column added.

Out of scope:
- **Off-budget accounts,** and a combined view for them.
- **Date filters** (a month or a range): the list pages through all of it, newest first.
- **Adding transactions** here: the Add tab and each account page do that.
- **A running balance:** it means nothing across accounts and filters.
- **Search** by payee or notes.

## Done when

1. The sidebar shows **Combined view** under the on-budget accounts, and the phone's Accounts page shows it at the top of the On budget card. It opens `/accounts/on-budget`.
2. The page lists the transactions of every on-budget account, open or closed, newest first, 100 per page, with the account on each row. On a desktop it is a table: Date, Account, Payee, Category, Notes, Amount, cleared check.
3. **Who** (Shared, each user), **Group** (each group) and **Category** (each category, and Uncategorized) are checkbox lists; any mix can be ticked, and nothing ticked means everything. The page shows how many transactions match and their total. The filters live in the URL, so a filtered view can be bookmarked and the back button works.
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
| Combining | Inside a filter, any ticked item matches. Who and the rest must both match. Group and Category add up: Food ticked under Group and Rent under Category give everything in Food, plus Rent. Nothing ticked in a filter leaves it out. | The owner's choice (2026-12-17): ticking a whole group shouldn't need its categories ticked too |
| Group | Every category in it, including ones added later. | Groups and categories are separate filters |
| Category: Uncategorized | A box in the Category list, with the budget's rule: no category, not a starting balance, not a transfer between two on-budget accounts. | The same transactions the Budget page's "uncategorized" note counts |
| Hidden groups and categories | Listed, marked "(hidden)". | This is for finding transactions, not budgeting |
| Filters in the URL | Repeated parameters: `?who=shared&who=<user id>&group=<id>&category=<id>&category=none&page=N`. Changing a filter goes back to page 1. | Bookmarkable, and the back button works. Same `who` values as Statistics |
| How filters apply | Who is a row of toggle chips. Group and Category are each a button that opens a checkbox list (a `<details>`), titled with what's ticked ("Groups: Food, Home", "Categories: 3"); the Category list is grouped under group headings and scrolls. Each tick sends the form (`hx-get`) and swaps only the summary and the list below the filters, so an open list stays open; the buttons' titles update out of band. A click outside closes an open list (`app.js`). A **Clear** link shows when anything is ticked. Without JavaScript, a Filter button submits the form. | Server-first, no client state; several ticks in a row without the list closing |
| Matches and total | "57 transactions, -1,234.00" above the list, in `class="money"`. | Answers "how much went to X" without the Budget page |
| Editing | Rows reuse `TxRow` and the inline editor, with a new `from` section, `combined:<page>:<filters>`. | The edit and cleared flows already re-render their section by `from` |
| Phone | The two-line rows of the register, with the account added to the second line. | Same as the register |

## Data

One query, `ListOnBudgetRegister`, with the register's columns plus `account_id` and `account_name`. It runs over every on-budget account with list filters (`sqlc.slice`): user ids, plus a Shared flag; group ids, category ids, plus an Uncategorized flag. An "any" flag per filter says whether it applies. Ordered like the register. `CountOnBudgetRegister` returns the count and the sum under the same filters.

```go
type RegisterFilter struct {
	Who           []Who    // Shared and user ids; empty for everyone
	GroupIDs      []string // every category of these groups
	CategoryIDs   []string // these categories
	Uncategorized bool     // with GroupIDs and CategoryIDs: any of them matches
}

func (l *Ledger) OnBudgetRegister(ctx context.Context, f RegisterFilter, page int) (rows []RegisterRow, count int, total int64, err error)
```

`RegisterRow` gains `AccountID` and `AccountName`. `Who` moves from `stats` to `ledger` (`stats` already imports `ledger` through `budget`, so the reverse would be a cycle), and `stats` uses `ledger.Who`.

## Pages

- **Sidebar:** under the on-budget accounts, a **Combined view** link with a list icon, highlighted on its page. No amount: the On budget heading already shows the total.
- **Phone Accounts page:** the first row of the On budget card.
- **`/accounts/on-budget`:** the title "Combined view", "On-budget accounts" under it, the filters, then `#combined-list`: the matches and total, the list and the page links, which keep the filters. All of it sits in `#register`, which an edit re-renders.

## Tests

- **`ledger`:**
  - every on-budget account's rows, closed ones too, and no off-budget rows;
  - each who, group and category alone, including that Shared leaves out transfers and starting balances, and Uncategorized matches the budget's count for a month;
  - combinations: two people, a group plus a category from another group, a group plus Uncategorized, and who with groups;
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
