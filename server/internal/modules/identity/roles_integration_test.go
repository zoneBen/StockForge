package identity

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strconv"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/clock"
	"stockforge/server/internal/core/database"
	"stockforge/server/internal/core/idgen"
)

// TestRoleAdminLifecycle exercises role CRUD, permission/scope/policy
// replacement and user-role assignment against real MySQL.
func TestRoleAdminLifecycle(t *testing.T) {
	dsn := os.Getenv("STOCKFORGE_TEST_DSN")
	if dsn == "" {
		dsn = os.Getenv("STOCKFORGE_TEST_DATABASE_DSN")
	}
	if dsn == "" {
		t.Skip("STOCKFORGE_TEST_DSN / STOCKFORGE_TEST_DATABASE_DSN is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	ids := idgen.MustNew(987)
	if err := Seed(ctx, db, ids, nil); err != nil {
		t.Fatalf("seed: %v", err)
	}
	svc := NewService(NewStore(db, ids, clock.System{}), nil, clock.System{}, Settings{})

	suffix := strconv.FormatInt(time.Now().UnixNano()%1_000_000_000, 10)
	role, err := svc.CreateRole(ctx, TenantID, RoleInput{Code: "tester_" + suffix, Name: "测试角色" + suffix, Description: "integration"})
	if err != nil {
		t.Fatalf("create role: %v", err)
	}
	roleID, _ := strconv.ParseInt(role.ID, 10, 64)
	defer func() {
		_, _ = db.ExecContext(context.Background(), `DELETE FROM sys_role_permission WHERE role_id = ?`, roleID)
		_, _ = db.ExecContext(context.Background(), `DELETE FROM sys_role_data_scope WHERE role_id = ?`, roleID)
		_, _ = db.ExecContext(context.Background(), `DELETE FROM sys_role_field_policy WHERE role_id = ?`, roleID)
		_, _ = db.ExecContext(context.Background(), `DELETE FROM sys_role WHERE id = ?`, roleID)
	}()

	role, err = svc.SetRolePermissions(ctx, TenantID, roleID, RolePermissionsInput{Permissions: []string{"system.role.view", "sales.sales_order.view"}})
	if err != nil {
		t.Fatalf("set permissions: %v", err)
	}
	if role.PermissionCount != 2 {
		t.Fatalf("permission count = %d", role.PermissionCount)
	}
	role, err = svc.SetRoleScopes(ctx, TenantID, roleID, RoleScopesInput{Scopes: []RoleDataScope{
		{Resource: "inventory.stock", ScopeType: "ALL"},
		{Resource: "masterdata.partner", ScopeType: "CUSTOM", PartnerIDs: []string{"1"}},
	}})
	if err != nil {
		t.Fatalf("set scopes: %v", err)
	}
	if role.DataScopeCount != 2 {
		t.Fatalf("scope count = %d", role.DataScopeCount)
	}
	role, err = svc.SetRoleFieldPolicies(ctx, TenantID, roleID, RolePoliciesInput{Policies: []RoleFieldPolicy{
		{Resource: "inventory.stock", FieldKey: "avg_cost", Access: "MASKED"},
	}})
	if err != nil {
		t.Fatalf("set policies: %v", err)
	}
	if role.FieldPolicyCount != 1 {
		t.Fatalf("policy count = %d", role.FieldPolicyCount)
	}

	login := "tester_" + suffix
	user, err := svc.CreateUser(ctx, TenantID, UserCreateInput{
		LoginName: login, Password: "Password123", DisplayName: "测试用户", RoleIDs: []string{role.ID}, Status: 1,
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	userID, _ := strconv.ParseInt(user.ID, 10, 64)
	defer func() {
		_, _ = db.ExecContext(context.Background(), `DELETE FROM sys_user_role WHERE user_id = ?`, userID)
		_, _ = db.ExecContext(context.Background(), `DELETE FROM sys_refresh_token WHERE user_id = ?`, userID)
		_, _ = db.ExecContext(context.Background(), `DELETE FROM sys_user WHERE id = ?`, userID)
	}()
	if len(user.Roles) != 1 || user.Roles[0].ID != role.ID {
		t.Fatalf("unexpected user roles: %+v", user.Roles)
	}

	if err := svc.DeleteRole(ctx, TenantID, roleID); err == nil {
		t.Fatal("deleting an assigned role must fail")
	}
	if err := svc.SetUserRoles(ctx, TenantID, userID, userID, UserRolesInput{}); err != nil {
		t.Fatalf("clear user roles: %v", err)
	}
	if err := svc.DeleteRole(ctx, TenantID, roleID); err != nil {
		t.Fatalf("delete unused role: %v", err)
	}

	roles, err := svc.ListRoleAdmin(ctx, TenantID, "admin")
	if err != nil {
		t.Fatalf("list roles: %v", err)
	}
	var adminID int64
	for _, item := range roles {
		if item.Code == adminRoleCode {
			adminID, _ = strconv.ParseInt(item.ID, 10, 64)
		}
	}
	if adminID == 0 {
		t.Fatal("seeded admin role missing")
	}
	_, err = svc.UpdateRole(ctx, TenantID, adminID, RoleUpdateInput{Name: "改名"})
	var appErr *apperr.Error
	if !errors.As(err, &appErr) || appErr.Code != apperr.CodeConflict {
		t.Fatalf("system role update must conflict, got %v", err)
	}
}
