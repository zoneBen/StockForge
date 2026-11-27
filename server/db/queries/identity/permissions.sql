-- name: ListRolesByUser :many
SELECT r.code
FROM sys_user_role ur
JOIN sys_role r ON r.id = ur.role_id AND r.tenant_id = ? AND r.deleted_at IS NULL
WHERE ur.user_id = ?
ORDER BY r.code;

-- name: ListPermissionsByUser :many
SELECT DISTINCT rp.permission
FROM sys_user_role ur
JOIN sys_role r ON r.id = ur.role_id AND r.tenant_id = ? AND r.deleted_at IS NULL
JOIN sys_role_permission rp ON rp.role_id = ur.role_id
WHERE ur.user_id = ?;

-- name: ListPermissionOverridesByUser :many
SELECT permission, effect
FROM sys_user_permission_override
WHERE user_id = ?;

-- name: ListFieldPoliciesByUser :many
SELECT rfp.resource, rfp.field_key, rfp.access
FROM sys_user_role ur
JOIN sys_role r ON r.id = ur.role_id AND r.tenant_id = ? AND r.deleted_at IS NULL
JOIN sys_role_field_policy rfp ON rfp.role_id = ur.role_id
WHERE ur.user_id = ?;

-- name: ListDataScopesByUser :many
SELECT rds.resource, rds.scope_type, rds.custom_ids
FROM sys_user_role ur
JOIN sys_role r ON r.id = ur.role_id AND r.tenant_id = ? AND r.deleted_at IS NULL
JOIN sys_role_data_scope rds ON rds.role_id = ur.role_id
WHERE ur.user_id = ?;
