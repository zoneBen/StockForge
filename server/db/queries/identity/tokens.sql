-- name: InsertRefreshToken :exec
INSERT INTO sys_refresh_token
    (id, tenant_id, user_id, token_hash, device_id, device_name, ip, expires_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?);

-- name: FindRefreshTokenByHash :one
SELECT id, tenant_id, user_id, token_hash,
       COALESCE(device_id, ''), COALESCE(device_name, ''), COALESCE(ip, ''),
       expires_at, revoked_at
FROM sys_refresh_token
WHERE token_hash = ?
LIMIT 1;

-- name: RevokeRefreshToken :exec
UPDATE sys_refresh_token
SET revoked_at = ?
WHERE id = ? AND revoked_at IS NULL;

-- name: RevokeUserRefreshTokens :exec
UPDATE sys_refresh_token
SET revoked_at = ?
WHERE tenant_id = ? AND user_id = ? AND revoked_at IS NULL;

-- name: DeleteExpiredRefreshTokens :exec
DELETE FROM sys_refresh_token
WHERE expires_at < ? AND (revoked_at IS NOT NULL OR expires_at < ?);
