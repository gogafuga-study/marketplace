-- name: CreateRefreshToken :exec
INSERT INTO refresh_tokens(user_id,token_hash,expires_at)
VALUES ($1,$2,$3);

-- name: ConsumeRefreshToken :one
DELETE FROM refresh_tokens
WHERE token_hash = $1 AND expires_at > NOW()
RETURNING user_id;

-- name: DeleteRefreshToken :exec
DELETE FROM refresh_tokens
WHERE token_hash = $1;