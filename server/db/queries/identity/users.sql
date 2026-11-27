-- name: FindUserByLogin :one
SELECT id, tenant_id, login_name, password_hash, display_name, department_id,
       phone, email, status, must_change_password, last_login_at
FROM sys_user
WHERE tenant_id = ? AND login_name = ? AND deleted_at IS NULL
LIMIT 1;

-- name: FindUserByID :one
SELECT id, tenant_id, login_name, password_hash, display_name, department_id,
       phone, email, status, must_change_password, last_login_at
FROM sys_user
WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL
LIMIT 1;

-- name: UpdateLastLogin :exec
UPDATE sys_user
SET last_login_at = ?
WHERE tenant_id = ? AND id = ?;

-- name: CountUsers :one
SELECT COUNT(*) FROM sys_user;

-- name: InsertUser :exec
INSERT INTO sys_user
    (id, tenant_id, login_name, password_hash, display_name, status, must_change_password)
VALUES (?, ?, ?, ?, ?, ?, ?);

-- name: InsertTenant :exec
INSERT INTO sys_tenant (id, name, status)
VALUES (?, ?, 1)
ON DUPLICATE KEY UPDATE name = VALUES(name);

-- name: UpsertPermission :exec
INSERT INTO sys_permission (code, name, type, parent_code, route, sort_no, is_system)
VALUES (?, ?, ?, ?, ?, ?, 1)
ON DUPLICATE KEY UPDATE
    name = VALUES(name), type = VALUES(type), parent_code = VALUES(parent_code),
    route = VALUES(route), sort_no = VALUES(sort_no);

-- name: InsertRole :exec
INSERT INTO sys_role (id, tenant_id, code, name, description, is_system)
VALUES (?, ?, ?, ?, ?, ?);

-- name: InsertUserRole :exec
INSERT INTO sys_user_role (user_id, role_id) VALUES (?, ?);

-- name: InsertRolePermission :exec
INSERT INTO sys_role_permission (role_id, permission) VALUES (?, ?);

-- name: UpsertRoleDataScope :exec
INSERT INTO sys_role_data_scope (role_id, resource, scope_type, custom_ids)
VALUES (?, ?, ?, ?)
ON DUPLICATE KEY UPDATE scope_type = VALUES(scope_type);

-- name: UpsertCompanyProfile :exec
INSERT INTO sys_company_profile (tenant_id, name, short_name)
VALUES (?, ?, ?)
ON DUPLICATE KEY UPDATE name = VALUES(name), short_name = VALUES(short_name);

-- name: UpsertConfig :exec
INSERT INTO sys_config (tenant_id, config_key, config_value, description)
VALUES (?, ?, ?, ?)
ON DUPLICATE KEY UPDATE config_value = VALUES(config_value);
