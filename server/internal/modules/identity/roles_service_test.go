package identity

import (
	"testing"
)

func TestValidatePermissionCodes(t *testing.T) {
	out, err := validatePermissionCodes([]string{"system.role.view", "system.role.view", " sales.sales_order.view "})
	if err != nil {
		t.Fatalf("valid codes rejected: %v", err)
	}
	if len(out) != 2 || out[0] != "sales.sales_order.view" || out[1] != "system.role.view" {
		t.Fatalf("unexpected normalized codes: %v", out)
	}
	if _, err := validatePermissionCodes([]string{"system.unknown"}); err == nil {
		t.Fatal("unknown permission must be rejected")
	}
}

func TestValidateRoleScopes(t *testing.T) {
	scopes, err := validateRoleScopes([]RoleDataScope{
		{Resource: "inventory.stock", ScopeType: "ALL"},
		{Resource: "masterdata.partner", ScopeType: "CUSTOM", PartnerIDs: []string{"1", "2", "2"}},
	})
	if err != nil {
		t.Fatalf("valid scopes rejected: %v", err)
	}
	if len(scopes) != 2 || scopes[0].ScopeType != "ALL" || len(scopes[1].PartnerIDs) != 2 {
		t.Fatalf("unexpected scopes: %+v", scopes)
	}
	cases := []RoleDataScope{
		{Resource: "unknown.resource", ScopeType: "ALL"},
		{Resource: "inventory.stock", ScopeType: "SELF"},
		{Resource: "inventory.stock", ScopeType: "CUSTOM"},
		{Resource: "inventory.stock", ScopeType: "CUSTOM", WarehouseIDs: []string{"x"}},
	}
	for _, tc := range cases {
		if _, err := validateRoleScopes([]RoleDataScope{tc}); err == nil {
			t.Fatalf("expected rejection for %+v", tc)
		}
	}
}

func TestValidateRolePolicies(t *testing.T) {
	out, err := validateRolePolicies([]RoleFieldPolicy{
		{Resource: "inventory.stock", FieldKey: "avg_cost", Access: "masked"},
		{Resource: "inventory.stock", FieldKey: "custom.foo", Access: "HIDDEN"},
	})
	if err != nil {
		t.Fatalf("valid policies rejected: %v", err)
	}
	if out[0].Access != "MASKED" {
		t.Fatalf("expected normalized access, got %q", out[0].Access)
	}
	if _, err := validateRolePolicies([]RoleFieldPolicy{{Resource: "inventory.stock", FieldKey: "avg_cost", Access: "READONLY"}}); err == nil {
		t.Fatal("unsupported access must be rejected")
	}
	if _, err := validateRolePolicies([]RoleFieldPolicy{{Resource: "unknown", FieldKey: "x", Access: "VISIBLE"}}); err == nil {
		t.Fatal("unknown resource must be rejected")
	}
}

func TestRoleNameValidation(t *testing.T) {
	if err := validateRoleName("销售主管", "描述"); err != nil {
		t.Fatalf("valid name rejected: %v", err)
	}
	if err := validateRoleName("", ""); err == nil {
		t.Fatal("empty name must fail")
	}
}

func TestLoginNamePattern(t *testing.T) {
	for _, value := range []string{"admin", "sales.01", "zhang_san", "a-b"} {
		if !loginNamePattern.MatchString(value) {
			t.Fatalf("expected valid login: %s", value)
		}
	}
	for _, value := range []string{"ab", "with space", "中文"} {
		if loginNamePattern.MatchString(value) {
			t.Fatalf("expected invalid login: %s", value)
		}
	}
}
