-- name: CreateProductImage :one
INSERT INTO product_images(product_id,object_key,content_type,size_bytes)
VALUES ($1,$2,$3,$4)
RETURNING *;

-- name: ListProductImages :many
SELECT * FROM product_images
WHERE product_id = $1
ORDER BY created_at ASC,id ASC;

-- name: GetProductImageByID :one
SELECT * FROM product_images
WHERE id = $1 AND product_id = $2; 

-- name: DeleteProductImage :execrows
DELETE FROM product_images
WHERE id = $1 AND product_id = $2; 