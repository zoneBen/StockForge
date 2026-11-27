// Package scope resolves data-scope restrictions from capabilities
// (docs/08 §7.3). Only the server-side capability set is trusted.
package scope

import (
	"strconv"

	"stockforge/server/internal/core/authx"
)

// WarehouseIDs returns the warehouse restriction for the first matching
// resource. restricted=false means ALL (or no scope configured).
func WarehouseIDs(caps *authx.Capabilities, resources ...string) (ids []string, restricted bool) {
	for _, resource := range resources {
		s, ok := lookup(caps, resource)
		if !ok {
			continue
		}
		switch s.Type {
		case "ALL", "":
			return nil, false
		case "CUSTOM":
			return s.WarehouseIDs, true
		default:
			// Unsupported scopes (SELF/DEPT) do not apply to warehouses in M1.
			return nil, false
		}
	}
	return nil, false
}

// PartnerIDs returns the partner restriction for the first matching resource.
func PartnerIDs(caps *authx.Capabilities, resources ...string) (ids []string, restricted bool) {
	for _, resource := range resources {
		s, ok := lookup(caps, resource)
		if !ok {
			continue
		}
		switch s.Type {
		case "ALL", "":
			return nil, false
		case "CUSTOM":
			return s.PartnerIDs, true
		default:
			return nil, false
		}
	}
	return nil, false
}

// AccountIDs returns the finance-account restriction for the first matching
// resource. restricted=false means ALL (or no scope configured).
func AccountIDs(caps *authx.Capabilities, resources ...string) (ids []string, restricted bool) {
	for _, resource := range resources {
		s, ok := lookup(caps, resource)
		if !ok {
			continue
		}
		switch s.Type {
		case "ALL", "":
			return nil, false
		case "CUSTOM":
			return s.AccountIDs, true
		default:
			return nil, false
		}
	}
	return nil, false
}

func lookup(caps *authx.Capabilities, resource string) (authx.DataScope, bool) {
	if caps == nil || caps.DataScopes == nil {
		return authx.DataScope{}, false
	}
	s, ok := caps.DataScopes[resource]
	return s, ok
}

// Contains reports whether id is allowed by an optional restriction.
func Contains(ids []string, restricted bool, id int64) bool {
	if !restricted {
		return true
	}
	if id == 0 {
		return false
	}
	for _, candidate := range ids {
		if candidate == formatID(id) {
			return true
		}
	}
	return false
}

func formatID(id int64) string { return strconv.FormatInt(id, 10) }
