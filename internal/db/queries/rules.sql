-- name: ListRules :many
SELECT r.id, r.match_any,
  CAST(IFNULL(r.set_payee_id, '') AS TEXT) AS set_payee_id,
  CAST(IFNULL(p.name, '') AS TEXT) AS set_payee_name,
  CAST(IFNULL(r.set_category_id, '') AS TEXT) AS set_category_id,
  CAST(IFNULL(c.name, '') AS TEXT) AS set_category_name,
  CAST(IFNULL(g.budget_id, '') AS TEXT) AS category_budget_id,
  CAST(IFNULL(b.name, '') AS TEXT) AS category_budget_name
FROM rules r
LEFT JOIN payees p ON p.id = r.set_payee_id
LEFT JOIN categories c ON c.id = r.set_category_id
LEFT JOIN category_groups g ON g.id = c.group_id
LEFT JOIN budgets b ON b.id = g.budget_id
ORDER BY r.sort_order, r.id;

-- name: ListRuleConditions :many
SELECT rc.rule_id, rc.field, rc.op, rc.value,
  CAST(IFNULL(rc.account_id, '') AS TEXT) AS account_id,
  CAST(IFNULL(a.name, '') AS TEXT) AS account_name
FROM rule_conditions rc
LEFT JOIN accounts a ON a.id = rc.account_id
ORDER BY rc.rule_id, rc.position;

-- name: NextRuleSortOrder :one
SELECT CAST(IFNULL(MAX(sort_order), 0) + 1 AS REAL) FROM rules;

-- name: CreateRule :exec
INSERT INTO rules (id, match_any, set_payee_id, set_category_id, sort_order) VALUES (?, ?, ?, ?, ?);

-- name: UpdateRule :exec
UPDATE rules SET match_any = ?, set_payee_id = ?, set_category_id = ? WHERE id = ?;

-- name: SetRuleSortOrder :exec
UPDATE rules SET sort_order = ? WHERE id = ?;

-- name: DeleteRule :execrows
DELETE FROM rules WHERE id = ?;

-- name: DeleteRuleConditions :exec
DELETE FROM rule_conditions WHERE rule_id = ?;

-- name: CreateRuleCondition :exec
INSERT INTO rule_conditions (id, rule_id, field, op, value, account_id, position) VALUES (?, ?, ?, ?, ?, ?, ?);

-- name: CountRulesForPayee :one
SELECT COUNT(*) FROM rules WHERE set_payee_id = ?;

-- name: CountRulesForCategory :one
SELECT COUNT(*) FROM rules WHERE set_category_id = ?;

-- name: RepointRulePayee :exec
UPDATE rules SET set_payee_id = sqlc.arg(to_id) WHERE set_payee_id = sqlc.arg(from_id);

-- name: CountRulesOnAccount :one
SELECT COUNT(DISTINCT rule_id) FROM rule_conditions WHERE account_id = ?;

-- name: DeleteRulesOnAccount :exec
DELETE FROM rules WHERE id IN (SELECT rule_id FROM rule_conditions WHERE account_id = ?);

-- name: ListRuleCandidates :many
-- Transactions a rule can change: not transfers, starting balances or locked ones.
SELECT t.id, t.date, t.amount, t.notes, t.account_id, a.name AS account_name, a.on_budget,
  CAST(IFNULL(a.budget_id, '') AS TEXT) AS budget_id,
  CAST(IFNULL(t.payee_id, '') AS TEXT) AS payee_id,
  CAST(IFNULL(p.name, '') AS TEXT) AS payee_name,
  CAST(IFNULL(t.category_id, '') AS TEXT) AS category_id,
  CAST(IFNULL(c.name, '') AS TEXT) AS category_name
FROM transactions t
JOIN accounts a ON a.id = t.account_id
LEFT JOIN payees p ON p.id = t.payee_id
LEFT JOIN categories c ON c.id = t.category_id
WHERE t.transfer_id IS NULL AND t.is_starting_balance = 0 AND t.reconciled = 0
ORDER BY t.date DESC, t.sort_order DESC;

-- name: SetTransactionPayeeAndCategory :exec
UPDATE transactions SET payee_id = ?, category_id = ? WHERE id = ?;
