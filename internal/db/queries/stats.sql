-- name: MonthFlows :many
-- On-budget, categorized transactions of a month, summed per category and who.
SELECT CAST(t.category_id AS TEXT) AS category_id, t.for_user_id, CAST(SUM(t.amount) AS INTEGER) AS amount
FROM transactions t JOIN accounts a ON a.id = t.account_id AND a.on_budget = 1
WHERE t.category_id IS NOT NULL AND t.date >= sqlc.arg(start) AND t.date < sqlc.arg(end)
GROUP BY t.category_id, t.for_user_id;

-- name: UncategorizedByWho :many
-- The budget's uncategorized transactions of a month (see CountUncategorized), per who.
SELECT t.for_user_id, COUNT(*) AS n FROM transactions t
JOIN accounts a ON a.id = t.account_id AND a.budget_id = sqlc.arg(budget_id)
LEFT JOIN transactions t2 ON t2.id = t.transfer_id
LEFT JOIN accounts a2 ON a2.id = t2.account_id
WHERE t.category_id IS NULL AND t.is_starting_balance = 0
  AND t.date >= sqlc.arg(start) AND t.date < sqlc.arg(end)
  AND NOT (t.transfer_id IS NOT NULL AND a2.budget_id IS a.budget_id)
GROUP BY t.for_user_id;
