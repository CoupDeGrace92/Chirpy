-- name: CleanupRefreshTokens :one
WITH deleted AS (
    DELETE FROM refresh_tokens
    WHERE expires_at < NOW() - INTERVAL '1 hour'
    RETURNING 1
)
SELECT COUNT(*)::int AS deleted_count
FROM deleted;