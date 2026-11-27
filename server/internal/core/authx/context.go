package authx

import "context"

// DataScope is the resolved data-range policy for one resource.
type DataScope struct {
	Type          string   `json:"type"`
	WarehouseIDs  []string `json:"warehouse_ids,omitempty"`
	PartnerIDs    []string `json:"partner_ids,omitempty"`
	AccountIDs    []string `json:"account_ids,omitempty"`
	DepartmentIDs []string `json:"department_ids,omitempty"`
	UserID        string   `json:"user_id,omitempty"`
}

// Capabilities is the server-authoritative permission set for a user.
type Capabilities struct {
	UserID            int64                        `json:"-"`
	TenantID          int64                        `json:"-"`
	DisplayName       string                       `json:"display_name,omitempty"`
	Roles             []string                     `json:"roles,omitempty"`
	Permissions       []string                     `json:"permissions"`
	DataScopes        map[string]DataScope         `json:"data_scopes,omitempty"`
	FieldPolicies     map[string]map[string]string `json:"field_policies,omitempty"`
	PermissionVersion int                          `json:"permission_version"`
}

// Has reports whether the user holds permission.
func (c *Capabilities) Has(permission string) bool {
	if c == nil {
		return false
	}
	for _, p := range c.Permissions {
		if p == permission {
			return true
		}
	}
	return false
}

// HasAny reports whether the user holds at least one permission.
func (c *Capabilities) HasAny(permissions ...string) bool {
	for _, p := range permissions {
		if c.Has(p) {
			return true
		}
	}
	return false
}

// FieldAccess returns the policy for resource.field ("" when unset).
func (c *Capabilities) FieldAccess(resource, field string) string {
	if c == nil || c.FieldPolicies == nil {
		return ""
	}
	fields, ok := c.FieldPolicies[resource]
	if !ok {
		return ""
	}
	return fields[field]
}

// AuthContext is attached to the request context by the auth middleware.
type AuthContext struct {
	UserID            int64
	TenantID          int64
	PermissionVersion int
	Capabilities      *Capabilities
}

type authKey struct{}

// WithAuth stores an AuthContext on ctx.
func WithAuth(ctx context.Context, ac *AuthContext) context.Context {
	return context.WithValue(ctx, authKey{}, ac)
}

// FromContext returns the AuthContext, or nil when unauthenticated.
func FromContext(ctx context.Context) *AuthContext {
	if ctx == nil {
		return nil
	}
	ac, _ := ctx.Value(authKey{}).(*AuthContext)
	return ac
}

// CapabilitiesFrom returns the capabilities on ctx, or nil.
func CapabilitiesFrom(ctx context.Context) *Capabilities {
	if ac := FromContext(ctx); ac != nil {
		return ac.Capabilities
	}
	return nil
}
