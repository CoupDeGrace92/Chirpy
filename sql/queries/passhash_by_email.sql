-- name: GetPassHash :one
SELECT * FROM users
WHERE email = $1;