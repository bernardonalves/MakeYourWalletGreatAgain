-- name: ListCategoryGroups :many
SELECT * FROM category_groups ORDER BY is_income, sort_order, name;

-- name: ListCategories :many
SELECT c.id, c.group_id, c.name, c.hidden, c.savings, c.sort_order, g.name AS group_name, g.is_income, g.hidden AS group_hidden, g.budget_id
FROM categories c JOIN category_groups g ON g.id = c.group_id
ORDER BY g.is_income, g.sort_order, g.name, c.sort_order, c.name;

-- name: GetCategoryGroup :one
SELECT * FROM category_groups WHERE id = ?;

-- name: GetCategory :one
SELECT * FROM categories WHERE id = ?;

-- name: FindCategoriesByName :many
SELECT c.id, c.name, g.name AS group_name
FROM categories c JOIN category_groups g ON g.id = c.group_id
WHERE c.name = sqlc.arg(name) AND g.budget_id = sqlc.arg(budget_id);

-- name: NextGroupSortOrder :one
SELECT CAST(IFNULL(MAX(sort_order), 0) + 1 AS REAL) FROM category_groups;

-- name: NextCategorySortOrder :one
SELECT CAST(IFNULL(MAX(sort_order), 0) + 1 AS REAL) FROM categories WHERE group_id = ?;

-- name: CreateCategoryGroup :exec
INSERT INTO category_groups (id, budget_id, name, is_income, hidden, sort_order) VALUES (?, ?, ?, ?, ?, ?);

-- name: UpdateCategoryGroup :exec
UPDATE category_groups SET name = ?, hidden = ? WHERE id = ?;

-- name: SetCategoryGroupSortOrder :exec
UPDATE category_groups SET sort_order = ? WHERE id = ?;

-- name: DeleteCategoryGroup :exec
DELETE FROM category_groups WHERE id = ?;

-- name: CountCategoriesInGroup :one
SELECT COUNT(*) FROM categories WHERE group_id = ?;

-- name: CreateCategory :exec
INSERT INTO categories (id, group_id, name, hidden, savings, sort_order) VALUES (?, ?, ?, ?, ?, ?);

-- name: UpdateCategory :exec
UPDATE categories SET name = ?, group_id = ?, hidden = ?, savings = ? WHERE id = ?;

-- name: SetCategorySortOrder :exec
UPDATE categories SET sort_order = ? WHERE id = ?;

-- name: DeleteCategory :exec
DELETE FROM categories WHERE id = ?;

-- name: CountTransactionsForCategory :one
SELECT COUNT(*) FROM transactions WHERE category_id = ?;
