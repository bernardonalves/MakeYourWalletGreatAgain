-- name: ListRules :many
-- Every list's rules; budget_id '' is the off-budget accounts' list.
SELECT r.id, CAST(IFNULL(r.budget_id, '') AS TEXT) AS budget_id, r.match_any,
  CAST(IFNULL(r.set_payee_id, '') AS TEXT) AS set_payee_id,
  CAST(IFNULL(p.name, '') AS TEXT) AS set_payee_name,
  CAST(IFNULL(r.set_category_id, '') AS TEXT) AS set_category_id,
  CAST(IFNULL(c.name, '') AS TEXT) AS set_category_name,
  CAST(IFNULL(g.name, '') AS TEXT) AS set_category_group,
  CAST(IFNULL(r.set_card_id, '') AS TEXT) AS set_card_id,
  CAST(IFNULL(k.name, '') AS TEXT) AS set_card_name,
  CAST(IFNULL(k.account_id, '') AS TEXT) AS card_account_id,
  CAST(IFNULL(a.name, '') AS TEXT) AS card_account_name,
  CAST(IFNULL(r.set_transfer_account_id, '') AS TEXT) AS set_transfer_account_id,
  CAST(IFNULL(ta.name, '') AS TEXT) AS transfer_account_name,
  CAST(IFNULL(ta.closed, 0) AS INTEGER) AS transfer_account_closed
FROM rules r
LEFT JOIN payees p ON p.id = r.set_payee_id
LEFT JOIN categories c ON c.id = r.set_category_id
LEFT JOIN category_groups g ON g.id = c.group_id
LEFT JOIN cards k ON k.id = r.set_card_id
LEFT JOIN accounts a ON a.id = k.account_id
LEFT JOIN accounts ta ON ta.id = r.set_transfer_account_id
ORDER BY r.sort_order, r.id;

-- name: ListRuleConditions :many
SELECT rc.rule_id, rc.field, rc.op, rc.value,
  CAST(IFNULL(rc.account_id, '') AS TEXT) AS account_id,
  CAST(IFNULL(a.name, '') AS TEXT) AS account_name,
  CAST(IFNULL(rc.category_id, '') AS TEXT) AS category_id,
  CAST(IFNULL(c.name, '') AS TEXT) AS category_name,
  CAST(IFNULL(g.name, '') AS TEXT) AS category_group
FROM rule_conditions rc
LEFT JOIN accounts a ON a.id = rc.account_id
LEFT JOIN categories c ON c.id = rc.category_id
LEFT JOIN category_groups g ON g.id = c.group_id
ORDER BY rc.rule_id, rc.position;

-- name: NextRuleSortOrder :one
SELECT CAST(IFNULL(MAX(sort_order), 0) + 1 AS REAL) FROM rules;

-- name: CreateRule :exec
INSERT INTO rules (id, budget_id, match_any, set_payee_id, set_category_id, set_card_id, set_transfer_account_id, sort_order)
VALUES (?, ?, ?, ?, ?, ?, ?, ?);

-- name: UpdateRule :exec
UPDATE rules SET budget_id = ?, match_any = ?, set_payee_id = ?, set_category_id = ?, set_card_id = ?, set_transfer_account_id = ?
WHERE id = ?;

-- name: SetRuleSortOrder :exec
UPDATE rules SET sort_order = ? WHERE id = ?;

-- name: DeleteRule :execrows
DELETE FROM rules WHERE id = ?;

-- name: DeleteRuleConditions :exec
DELETE FROM rule_conditions WHERE rule_id = ?;

-- name: CreateRuleCondition :exec
INSERT INTO rule_conditions (id, rule_id, field, op, value, account_id, category_id, position) VALUES (?, ?, ?, ?, ?, ?, ?, ?);

-- name: CountRulesForPayee :one
SELECT COUNT(*) FROM rules WHERE set_payee_id = ?;

-- name: CountRulesForCategory :one
-- Rules that set the category or match on it.
SELECT COUNT(*) FROM rules r
WHERE r.set_category_id = sqlc.arg(category_id)
  OR EXISTS (SELECT 1 FROM rule_conditions rc WHERE rc.rule_id = r.id AND rc.category_id = sqlc.arg(category_id));

-- name: CountRulesForCard :one
SELECT COUNT(*) FROM rules WHERE set_card_id = ?;

-- name: RepointRulePayee :exec
UPDATE rules SET set_payee_id = sqlc.arg(to_id) WHERE set_payee_id = sqlc.arg(from_id);

-- name: CountRulesOnAccount :one
-- Rules matching on the account, setting one of its cards or transferring to it.
SELECT COUNT(*) FROM rules
WHERE id IN (SELECT rc.rule_id FROM rule_conditions rc WHERE rc.account_id = sqlc.arg(account_id))
  OR set_card_id IN (SELECT k.id FROM cards k WHERE k.account_id = sqlc.arg(account_id))
  OR set_transfer_account_id = sqlc.arg(account_id);

-- name: DeleteRulesOnAccount :exec
DELETE FROM rules
WHERE id IN (SELECT rc.rule_id FROM rule_conditions rc WHERE rc.account_id = sqlc.arg(account_id))
  OR set_card_id IN (SELECT k.id FROM cards k WHERE k.account_id = sqlc.arg(account_id))
  OR set_transfer_account_id = sqlc.arg(account_id);

-- name: ListRuleCandidates :many
-- Transactions a rule can change: not transfers, starting balances or locked ones.
SELECT t.id, t.date, t.amount, t.notes, t.account_id, a.name AS account_name, a.on_budget,
  CAST(IFNULL(a.budget_id, '') AS TEXT) AS budget_id,
  CAST(IFNULL(t.card_id, '') AS TEXT) AS card_id,
  CAST(IFNULL(k.name, '') AS TEXT) AS card_name,
  CAST(IFNULL(t.payee_id, '') AS TEXT) AS payee_id,
  CAST(IFNULL(p.name, '') AS TEXT) AS payee_name,
  CAST(IFNULL(t.category_id, '') AS TEXT) AS category_id,
  CAST(IFNULL(c.name, '') AS TEXT) AS category_name
FROM transactions t
JOIN accounts a ON a.id = t.account_id
LEFT JOIN payees p ON p.id = t.payee_id
LEFT JOIN categories c ON c.id = t.category_id
LEFT JOIN cards k ON k.id = t.card_id
WHERE t.transfer_id IS NULL AND t.is_starting_balance = 0 AND t.reconciled = 0
ORDER BY t.date DESC, t.sort_order DESC;

-- name: SetTransactionFromRule :exec
UPDATE transactions SET payee_id = ?, category_id = ?, card_id = ? WHERE id = ?;
