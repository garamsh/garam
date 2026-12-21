package cowork

import "slices"

// Role is what a principal may do with a page. Each role takes what
// the one before it does, and a share names one (ADR-0363 decision 9).
type Role string

// The roles, the weakest first.
const (
	RoleView    Role = "view"
	RoleComment Role = "comment"
	RoleEdit    Role = "edit"
	RoleManage  Role = "manage"
)

// Roles are the roles, the weakest first.
var Roles = []Role{RoleView, RoleComment, RoleEdit, RoleManage}

// DefaultRole is the role a share takes where it names none.
const DefaultRole = RoleEdit

// Action is an IAM action on a page's document.
type Action string

// The actions, each the one its role adds to the role before it.
const (
	ActionRead    Action = "document.read"
	ActionComment Action = "document.comment"
	ActionWrite   Action = "document.write"
	ActionManage  Action = "document.manage"
)

// added holds, at each role's place in [Roles], the action it adds.
var added = []Action{ActionRead, ActionComment, ActionWrite, ActionManage}

// ParseRole reads the role a share names, [DefaultRole] where it names
// none.
func ParseRole(s string) (Role, error) {
	if s == "" {
		return DefaultRole, nil
	}
	if !slices.Contains(Roles, Role(s)) {
		return "", ErrRole
	}
	return Role(s), nil
}

// Actions are the actions the role carries, the weakest first: the
// permits a share of it becomes. A string that is no role carries none.
func (r Role) Actions() []Action {
	i := slices.Index(Roles, r)
	if i < 0 {
		return nil
	}
	return slices.Clone(added[:i+1])
}

// Allows reports whether the role carries the action.
func (r Role) Allows(a Action) bool {
	return slices.Contains(r.Actions(), a)
}

// RoleFrom is the strongest role whose every action is allowed: the
// role a page's answer names for its caller, read from what the
// policy service allows. It reports false where reading is not
// allowed.
func RoleFrom(allowed func(Action) bool) (Role, bool) {
	var role Role
	for i, a := range added {
		if !allowed(a) {
			break
		}
		role = Roles[i]
	}
	return role, role != ""
}
