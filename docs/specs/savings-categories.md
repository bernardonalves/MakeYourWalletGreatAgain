# Savings categories

Goal: an expense category can be marked as **savings**, the way one can be marked hidden. On the Statistics page, money in a savings category counts as saved, not spent: it flows under the **Saved** node instead of under its group.

Example: a "Vacation Fund" category that takes 300.00 a month, moved to an off-budget savings account. Today the Statistics page shows it as spending. Marked as savings, it shows under Saved.

Out of scope:
- **The Budget page:** its spent, balances and saved stay a port of Actual's tracking budget, where a savings category is spending like any other.
- **Marking whole groups:** tick each category. A group whose categories are all savings simply drops out of the spending side.
- **Income categories:** they can't be savings.
- **The API:** `GET /categories` doesn't report the flag.
- **The Actual import:** Actual has no such flag, so imported categories start as not savings.

## Done when

1. On the Categories page, an expense category's **More** panel has a **Savings** box next to Hidden. While ticked, the panel's label reads "Savings" (or "Hidden, savings").
2. Income groups' categories have no Savings box, and the database refuses the flag on them.
3. On `/stats/{month}`, savings categories leave their group and appear under **Saved**, in the diagram and in the table. Spent no longer includes them.
4. Statistics' Income still matches the Budget page; Statistics' Spent plus the savings categories equals the Budget page's spent.
5. A month with no savings categories draws the same nodes and flows as today, with From savings renamed **From earlier months**.
6. `mise run lint`, `mise run check-generated` and `mise run coverage` pass.

## The numbers

- **Spent:** expense categories that aren't savings, net (payments minus refunds), as today.
- **Each savings category:** its net for the month, positive when money went into savings.
- **Saved** = Income - Spent. Moving money into a savings category doesn't change Saved; it only says where the saved money went.
- **Left over** = Saved - the savings categories: income that was neither spent nor moved to a savings category, so it stayed in the on-budget accounts.

Example: income 2,000.00, spending 1,400.00, Vacation Fund 300.00. Spent 1,400.00, Saved 600.00, made of Vacation Fund 300.00 and Left over 300.00.

## Decisions

| Topic | Decision | Why |
|---|---|---|
| Where the flag lives | A `savings` column on `categories`, 0 or 1, edited like `hidden`. Not on groups. | The owner asked for categories; one flag per category keeps mixed groups possible |
| Income categories | No box in the UI. A trigger refuses `savings = 1` in an income group. Moving a savings category into an income group clears the flag. | Savings is a kind of outflow; income can't be one |
| Hidden and savings | Hidden wins: a hidden savings category is left out, as every hidden category is | Same rule as today |
| Diagram | The Saved node gets children in the category column: each savings category with money in, then **Left over** when positive. They are green, like Saved. Without savings categories, Saved has no children, as today. | "Group with the savings part"; every column still adds up |
| Moving more than was left | When the savings categories take more than Income - Spent, Left over is negative: the diagram drops it and the left column's **From earlier months** node covers the difference. The Saved node then shows what went into savings, and the summary's Saved nets out what came from earlier months. | A Sankey can't draw a negative flow; the summary stays Income - Spent |
| From savings renamed | The left column's second node is now **From earlier months**, with its name and amount on two lines (the longer name doesn't fit on one), so column 0 nodes are at least as tall as a group's. | The owner's choice: with savings categories, "From savings -> Saved" would read as moving savings to savings; it's the money already in the accounts |
| Left over | Kept as the name | The owner's choice |
| A savings category that gave money back | Net negative (more taken out of savings than put in): left out of the diagram, shown with its net in the table. It doesn't change Saved, because the money it brought back counts when it's spent. | Same rule as a spending category with more refunds than payments |
| Table | A second section under the spending table: **Saved**, with each savings category, Left over (negative allowed) and the total, each with its share of income | Share of spending means nothing for saved money; share of income is the savings rate |
| Copying categories between budgets | Copies the flag, like hidden | Same as hidden |

## Data

- **Migration `00011_savings_categories.sql`:** `ALTER TABLE categories ADD COLUMN savings INTEGER NOT NULL DEFAULT 0 CHECK (savings IN (0, 1))`, plus triggers `categories_savings_insert` and `categories_savings_update` that abort when `savings = 1` and the group is an income group. Group `is_income` never changes after creation, so the category triggers are enough.
- **Queries:** `ListCategories`, `CreateCategory` and `UpdateCategory` carry `savings`.
- **Ledger:** `Category.Savings`; `UpdateCategory(ctx, id, name, groupID string, hidden, savings bool)` clears `savings` when the target group is an income group. `CopyCategories` copies it.
- **Stats:**

```go
type Month struct {
	Month                string
	Income, Spent, Saved int64      // Saved = Income - Spent; < 0 when spending beat income
	Groups               []Group    // expense groups, without their savings categories
	Savings              []Category // savings categories in Budget page order; Spent > 0 when money went in
	LeftOver             int64      // Saved - the savings categories; may be negative
	Uncategorized        int64
	Users                []int64
}
```

`Layout` draws only positive flows, as today, so it works from the drawn amounts: with `spent` the groups' drawn spending and `P` the positive savings categories, the Saved node is `P + max(Income - spent - P, 0)`, its children are the positive savings categories and, when positive, `Income - spent - P` as Left over, and From earlier months is `max(spent + P - Income, 0)`. With `P = 0` that is today's layout. The table carries the nets.

## Tests

- **`db`:** the CHECK and both triggers.
- **`ledger`:** saving the flag; moving to an income group clears it; copying a budget's categories copies it.
- **`stats`:**
  - savings categories leave Spent and their group; Saved = Income - Spent;
  - Spent + savings = the Budget page's spent for the same month;
  - hidden savings category left out; per-who filtering still adds up;
  - a negative savings category stays in the table and out of the diagram;
  - layout: Saved's children sum to it; Left over present only when positive; moving more than was left adds From earlier months and both columns still balance; a month without savings categories draws the same nodes and flows as before.
- **`web`:** the box saves and its label; no box in income groups; the stats page shows the Saved section and keeps a savings category out of the spending table.
- **Browser check:** Categories page and Statistics, desktop and phone, light and dark.

## Implementation order

1. Migration, queries, ledger and the Categories page box, with tests.
2. Stats numbers and layout, with tests.
3. Stats page: diagram children, the Saved table, with tests and the browser check.
4. Docs: `architecture.md` (data model, statistics, glossary), decision 39, README feature line, AGENTS.md status.
