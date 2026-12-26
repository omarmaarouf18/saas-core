package reviewerauth

import (
	"fmt"
	"net/http"

	"github.com/project/shared/infra/handlerutil"
)

// Role is a console staff level (ADR-0033). Each level can do everything the
// levels below it can.
type Role string

const (
	// RoleSupport is customer service, the lowest level.
	RoleSupport Role = "support"
	// RoleManager decides on accounts, documents, money and moderation.
	RoleManager Role = "manager"
	// RoleAdmin also owns platform-wide actions and the console team.
	RoleAdmin Role = "admin"

	// RoleCustom is not a level: the reviewer holds a role an admin put
	// together, and may do only what is in Identity.Permissions. A service from
	// before custom roles reads it as RoleSupport.
	RoleCustom Role = "custom"
)

// ErrCodeInsufficientRole is the `code` of the 403 a reviewer gets for an
// action above their level.
const ErrCodeInsufficientRole = "insufficient_role"

func (r Role) rank() int {
	switch r {
	case RoleAdmin:
		return 3
	case RoleManager:
		return 2
	case RoleCustom:
		return 0
	default:
		return 1
	}
}

// Normalize returns r, or RoleSupport when r is not a known level. A
// reviewer stored before levels existed, or with a mistyped level, gets the
// least access.
func (r Role) Normalize() Role {
	switch r {
	case RoleManager, RoleAdmin, RoleCustom:
		return r
	default:
		return RoleSupport
	}
}

// AtLeast reports whether r is minimum or above it. An unknown r counts as
// RoleSupport; an unknown minimum is refused to everyone. RoleCustom is below
// every level.
func (r Role) AtLeast(minimum Role) bool {
	return minimum.Valid() && r.rank() >= minimum.rank()
}

// Valid reports whether r is one of the three levels.
func (r Role) Valid() bool {
	return r == RoleSupport || r == RoleManager || r == RoleAdmin
}

// ParseRole reads a level typed by an operator. Unlike Normalize it refuses
// an unknown value.
func ParseRole(s string) (Role, error) {
	if r := Role(s); r.Valid() {
		return r, nil
	}
	return "", fmt.Errorf("unknown role %q: use %s, %s or %s", s, RoleSupport, RoleManager, RoleAdmin)
}

// Allow reports whether id may do what p covers. When not, it answers 403 and
// ships a REVIEWER_ACTION_DENIED security event for service.
func Allow(w http.ResponseWriter, r *http.Request, service string, id Identity, p Permission) bool {
	if id.Can(p) {
		return true
	}
	level := p.Level()
	handlerutil.ShipSecurityEvent(r.Context(), "REVIEWER_ACTION_DENIED", service, id.ID, "",
		fmt.Sprintf("%s %s needs %s (%s), reviewer is %s", r.Method, r.URL.Path, p, level, id.Role.Normalize()), handlerutil.GetClientIP(r))
	message := fmt.Sprintf("this action needs the %s level", level)
	if id.Role == RoleCustom {
		message = "your role does not include this"
	}
	handlerutil.WriteJSON(w, http.StatusForbidden, map[string]string{
		"error":               ErrCodeInsufficientRole,
		"code":                ErrCodeInsufficientRole,
		"message":             message,
		"required_role":       string(level),
		"required_permission": string(p),
	})
	return false
}
