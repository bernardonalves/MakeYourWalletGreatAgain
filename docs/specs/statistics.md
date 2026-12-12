# Statistics: where each month's money went

Goal: a Statistics page that shows one month as a Sankey diagram: **Income -> category group -> category**, plus Saved, or "From savings" when the month spent more than came in. A switch picks whose money it shows: **Everyone** (all of it, merged), **Shared** (transactions with no who), or **one person**. A table under the diagram gives the same numbers.

Out of scope:
- **Other date ranges:** years, quarters, comparing months.
- **Splitting income by source:** income is one node.
- **Accounts:** off-budget accounts and filtering by account.
- **Exports.**

## Done when

1. `/stats/2026-12` shows December 2026 as a Sankey with Income on the left, groups in the middle, categories on the right, and Saved or "From savings" so every column adds up.
2. Everyone, Shared and each person's view show only that money. Everyone equals Shared plus every person.
3. The numbers match the Budget page for the same month: income received, expenses spent and saved.
4. It works on a phone, where the diagram scales to the width and the table carries the detail, and in dark and privacy modes.
5. The desktop sidebar has Statistics under Budget, and the Budget page has a Statistics link.
6. `mise run lint`, `mise run check-generated` and `mise run coverage` pass.

## Decisions

| Topic | Decision | Why |
|---|---|---|
| What counts | Categorized transactions in on-budget accounts, as on the Budget page. Hidden categories and groups are left out. Transfers never count. | The owner's choice; the numbers agree with the Budget page |
| Income | One node: the sum of the month's income categories | The owner's flow: Income -> Group -> Category |
| Spending per category | Net: payments minus refunds. A category whose refunds outweigh its spending is left out of the diagram, and its net shows in the table | A Sankey can't draw a negative flow |
| Saved / From savings | Income above spending flows to a **Saved** node in the group column. Spending above income comes from a **From savings** node next to Income, and each group takes its share from both left nodes in proportion. | Every column adds up, so the diagram balances |
| Who | `?who=all` (Everyone, the default), `?who=shared` (no who), or `?who=<user id>` | The owner's "per person, shared, or merged both" |
| Rendering | SVG drawn by the server (`internal/stats` lays it out, a templ component draws it). No JavaScript, no chart library. Each node and flow has a `<title>`, so hovering shows its amount. | CSP `default-src 'self'`, nothing new to vendor, works without JavaScript |
| Colours | Each group has a colour from a fixed palette, in the order the Budget page lists them. Its flows and categories reuse it; Saved is green and From savings amber. Flows are semi-transparent; text uses the theme's colours. | Readable in light and dark |
| Uncategorized | Not drawn. The page shows the Budget page's note: "N uncategorized transactions this month are not counted." | Same rule as the budget |
| Navigation | Desktop: a sidebar item under Budget. Phones: a Statistics link at the top of the Budget page. The bottom bar is unchanged. | The owner's choice |

## Data

A new query `MonthFlows(start, end)` returns, for on-budget categorized transactions in the month, `category_id`, `for_user_id` and the summed amount, grouped by both. `internal/stats` filters it by who in Go and joins it with `ListCategories` (names, groups, income or expense, hidden).

```go
type Flow struct{ From, To string; Amount int64 }

type Month struct {
	Month                  string
	Income, Spent, Saved   int64   // Saved is negative when the month spent more than came in
	Groups                 []Group // expense groups with their categories, in Budget page order
	Uncategorized          int64
}

func (s *Stats) Month(ctx context.Context, month string, who Who) (Month, error)
```

`Who` is All, Shared or a user id.

## Layout (`internal/stats/sankey.go`)

- **Columns:** three, in a 1000 x H viewBox. Column 0 holds Income and, when needed, From savings. Column 1 holds the groups and, when needed, Saved. Column 2 holds the categories.
- **Node height:** proportional to its amount. The column with the most nodes sets H, with a minimum of 8 units per node and 6 between nodes, so tiny categories stay visible. Each column is centred.
- **Flows:** cubic bands from the right edge of the source to the left edge of the target. They stack in target order at both ends, so bands never cross inside a node.
- **Labels:** each node's name and amount. In columns 0 and 1 they go right of the node, in column 2 left of it. Amounts are separate `<text class="money">` elements, so privacy mode blurs them.
- **Pure function:** `Layout(Month) Sankey` returns rectangles, paths and labels with coordinates. The template only draws them, and tests check the geometry.

## Page

`/stats/{month}` (and `/stats` redirecting to the current month), for every logged-in user:
- **Header:** the month with previous and next arrows, and "This month", as on the Budget page.
- **Who switch:** Everyone, Shared, each user who has transactions that month, or who is active. Plain links, so the browser's back button works.
- **Summary:** Income, Spent, Saved.
- **The diagram,** full width. A month with no income and no spending says so instead.
- **Table:** each group with its total and share of spending, its categories indented beneath. Then Income, Spent, Saved. Every amount sits in `class="money"`.
- **Note:** the uncategorized note, when there are any.

## Tests

- **`stats`:**
  - flows per who: Everyone = Shared + each person;
  - matches the budget's income, spent and saved for a month;
  - hidden categories and transfers left out;
  - refunds net, and a negative category dropped from the diagram;
  - Saved and From savings in each direction, so columns balance;
  - layout: node heights proportional, every column's total height equal, no overlap within a column, flows within their node edges.
- **`web`:**
  - the page renders for each who;
  - month navigation;
  - the sidebar and Budget page links;
  - a month with nothing.
- **Browser check:** desktop and phone, light and dark, in a month with several users.

## Implementation order

1. `MonthFlows` query and `internal/stats` numbers, with tests.
2. Sankey layout, with tests.
3. Page, links, styling, with tests and the browser check.
4. Docs: `architecture.md`, decision 23, README feature line.
