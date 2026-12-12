-- name: InsertProduct :one
INSERT INTO products (org_grn, name, manager_grn) VALUES (@org_grn, @name, @manager_grn) RETURNING id;

-- name: ListProducts :many
SELECT p.id, p.org_grn, p.name, p.manager_grn, p.promotion_title, p.promotion_summary, p.promotion_intro,
       p.image_type, (p.image IS NOT NULL)::boolean AS has_image, p.published, p.created_at,
       (SELECT count(*) FROM product_processes x WHERE x.product_id = p.id)::int AS processes,
       (SELECT count(*) FROM product_items i WHERE i.product_id = p.id AND i.state <> 'done')::int AS open_items
FROM products p
WHERE p.org_grn = @org_grn
ORDER BY p.created_at, p.id
LIMIT @max;

-- name: GetProduct :one
SELECT p.id, p.org_grn, p.name, p.manager_grn, p.promotion_title, p.promotion_summary, p.promotion_intro,
       p.image_type, (p.image IS NOT NULL)::boolean AS has_image, p.published, p.created_at,
       (SELECT count(*) FROM product_processes x WHERE x.product_id = p.id)::int AS processes,
       (SELECT count(*) FROM product_items i WHERE i.product_id = p.id AND i.state <> 'done')::int AS open_items
FROM products p
WHERE p.org_grn = @org_grn AND p.id = @id;

-- name: LockProduct :one
SELECT published FROM products WHERE org_grn = @org_grn AND id = @id FOR UPDATE;

-- name: UpdateProduct :execrows
UPDATE products SET name = @name, manager_grn = @manager_grn, updated_at = now()
WHERE org_grn = @org_grn AND id = @id;

-- name: UpdatePromotion :exec
UPDATE products
SET promotion_title = @title, promotion_summary = @summary, promotion_intro = @intro,
    image_type = @image_type, image = sqlc.narg('image'), updated_at = now()
WHERE id = @id;

-- name: SetPublished :exec
UPDATE products SET published = @published, updated_at = now() WHERE id = @id;

-- name: DeleteProduct :execrows
DELETE FROM products WHERE org_grn = @org_grn AND id = @id;

-- name: ProductImage :one
SELECT image_type, image FROM products WHERE org_grn = @org_grn AND id = @id AND image IS NOT NULL;

-- name: ResolvesParticipant :one
SELECT (
    EXISTS (SELECT 1 FROM org_members m WHERE m.org_grn = @org_grn AND m.user_grn = @who)
 OR EXISTS (SELECT 1 FROM groups g WHERE g.org_grn = @org_grn AND g.grn = @who)
 OR EXISTS (SELECT 1 FROM agents a WHERE a.org_grn = @org_grn AND a.grn = @who)
 OR EXISTS (SELECT 1 FROM registered_bots b WHERE b.org_grn = @org_grn AND b.grn = @who AND b.state = 'active')
)::boolean AS found;

-- name: ProductProcesses :many
SELECT id, product_id, name, owner_grn FROM product_processes WHERE product_id = @product_id ORDER BY position;

-- name: ProductProcessNext :many
SELECT n.process_id, n.next_id FROM product_process_next n
JOIN product_processes p ON p.id = n.process_id
WHERE p.product_id = @product_id ORDER BY n.process_id, n.position;

-- name: GetProcess :one
SELECT p.id, p.product_id, p.name, p.owner_grn FROM product_processes p
JOIN products x ON x.id = p.product_id
WHERE x.org_grn = @org_grn AND p.id = @id;

-- name: InsertProcess :one
INSERT INTO product_processes (product_id, name, owner_grn) VALUES (@product_id, @name, @owner_grn) RETURNING id;

-- name: UpdateProcess :exec
UPDATE product_processes SET name = @name, owner_grn = @owner_grn WHERE id = @id;

-- name: ClearNext :exec
DELETE FROM product_process_next WHERE process_id = @process_id;

-- name: InsertNext :exec
INSERT INTO product_process_next (process_id, next_id, position) VALUES (@process_id, @next_id, @position);

-- name: CountProcessesOf :one
SELECT count(*)::int FROM product_processes WHERE product_id = @product_id AND id = ANY(@ids::uuid[]);

-- name: DeleteProcess :exec
DELETE FROM product_processes WHERE id = @id;

-- name: ProcessInUse :one
SELECT (EXISTS (SELECT 1 FROM product_items i WHERE i.process_id = @id)
     OR EXISTS (SELECT 1 FROM product_process_next n WHERE n.next_id = @id))::boolean AS in_use;

-- name: ProductItems :many
SELECT id, product_id, process_id, parent_id, title, content, state, changed_at
FROM product_items WHERE product_id = @product_id ORDER BY seq LIMIT @max;

-- name: InsertItem :one
INSERT INTO product_items (product_id, process_id, title, content, state)
VALUES (@product_id, @process_id, @title, @content, 'open') RETURNING id, changed_at;

-- name: GetItem :one
SELECT i.id, i.product_id, i.process_id, i.parent_id, i.title, i.content, i.state, i.changed_at
FROM product_items i JOIN products p ON p.id = i.product_id
WHERE p.org_grn = @org_grn AND i.id = @id;

-- name: LockItem :one
SELECT i.id, i.product_id, i.process_id, i.parent_id, i.title, i.content, i.state, i.changed_at
FROM product_items i WHERE i.id = @id FOR UPDATE;

-- name: LockSiblings :many
SELECT id, product_id, process_id, parent_id, title, content, state, changed_at
FROM product_items WHERE parent_id = @parent_id ORDER BY seq FOR UPDATE;

-- name: UpdateItemText :exec
UPDATE product_items SET title = @title, content = @content, changed_at = now() WHERE id = @id;

-- name: UpsertItem :exec
INSERT INTO product_items (id, product_id, process_id, parent_id, title, content, state, changed_at)
VALUES (@id, @product_id, @process_id, sqlc.narg('parent_id'), @title, @content, @state, @changed_at)
ON CONFLICT (id) DO UPDATE SET process_id = EXCLUDED.process_id, state = EXCLUDED.state, changed_at = EXCLUDED.changed_at;

-- name: InsertMove :exec
INSERT INTO product_moves (id, item_id, from_process, to_processes, actor_grn, moved_at)
VALUES (@id, @item_id, sqlc.narg('from_process'), @to_processes::uuid[], @actor_grn, @moved_at);

-- name: IsOrContains :one
SELECT (@party::text = @who::text OR EXISTS (
    SELECT 1 FROM group_members gm JOIN groups g ON g.grn = gm.group_grn
    WHERE g.org_grn = @org_grn AND g.grn = @party::text AND gm.member_grn = @who::text
))::boolean AS acts;

-- name: ProcessParties :one
SELECT p.manager_grn, x.owner_grn FROM product_processes x JOIN products p ON p.id = x.product_id
WHERE p.org_grn = @org_grn AND x.id = @id;

-- name: ItemParties :one
SELECT p.manager_grn, x.owner_grn FROM product_items i
JOIN product_processes x ON x.id = i.process_id
JOIN products p ON p.id = i.product_id
WHERE p.org_grn = @org_grn AND i.id = @id;
