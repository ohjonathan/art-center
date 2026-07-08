// Package roleprov implements Excel-driven PFCG role provisioning: parsing a workbook of
// desired role state, validating it, diffing it against the live system (dry-run), and
// applying it through the ZADT_VSP pfcg service.
package roleprov

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/ohjonathan/art-center/pkg/adt"
)

// Workbook is the parsed desired state: a set of roles keyed by name (order preserved).
type Workbook struct {
	Roles []adt.RoleSpec
}

// Severity classifies a validation issue.
type Severity string

const (
	SeverityError   Severity = "error"
	SeverityWarning Severity = "warning"
)

// Issue is a validation finding tied to a role (or "" for workbook-level).
type Issue struct {
	Role     string
	Severity Severity
	Message  string
}

func (i Issue) String() string {
	scope := i.Role
	if scope == "" {
		scope = "(workbook)"
	}
	return fmt.Sprintf("[%s] %s: %s", i.Severity, scope, i.Message)
}

// HasErrors reports whether any issue is an error.
func HasErrors(issues []Issue) bool {
	for _, i := range issues {
		if i.Severity == SeverityError {
			return true
		}
	}
	return false
}

// RoleReader reads the live state of a role (satisfied by *adt.DebugWebSocketClient).
type RoleReader interface {
	ReadRole(ctx context.Context, role string) (*adt.RoleState, error)
}

// RoleWriter applies role changes (satisfied by *adt.DebugWebSocketClient).
type RoleWriter interface {
	CreateOrUpdateRole(ctx context.Context, spec adt.RoleSpec) (*adt.PfcgActionResult, error)
	SetRoleMenu(ctx context.Context, role string, txs []adt.RoleMenuTx, apps []adt.RoleFioriApp) (*adt.PfcgActionResult, error)
	MergeAuthDefaults(ctx context.Context, role string) (*adt.PfcgActionResult, error)
	GenerateProfile(ctx context.Context, role string) (*adt.PfcgActionResult, error)
	CreateComposite(ctx context.Context, composite, description string, members []string) (*adt.PfcgActionResult, error)
	DeriveRole(ctx context.Context, role, parent string, orgLevels []adt.RoleOrgLevel) (*adt.PfcgActionResult, error)
	AssignUsers(ctx context.Context, role string, users []adt.RoleUserAssign) (*adt.PfcgActionResult, error)
}

// Validate checks the workbook for structural problems. It never touches SAP.
func Validate(wb *Workbook) []Issue {
	var issues []Issue
	seen := map[string]bool{}
	names := map[string]bool{}
	for _, r := range wb.Roles {
		names[strings.ToUpper(r.Name)] = true
	}

	for _, r := range wb.Roles {
		name := strings.ToUpper(strings.TrimSpace(r.Name))
		if name == "" {
			issues = append(issues, Issue{Severity: SeverityError, Message: "role with empty name"})
			continue
		}
		if seen[name] {
			issues = append(issues, Issue{Role: name, Severity: SeverityError, Message: "duplicate role definition"})
		}
		seen[name] = true

		switch r.Type {
		case adt.RoleSingle, adt.RoleComposite, adt.RoleDerived:
		case "":
			issues = append(issues, Issue{Role: name, Severity: SeverityWarning, Message: "no Type set; defaulting to Single"})
		default:
			issues = append(issues, Issue{Role: name, Severity: SeverityError, Message: fmt.Sprintf("unknown Type %q (use Single/Composite/Derived)", r.Type)})
		}

		if r.Type == adt.RoleDerived {
			if r.ParentRole == "" {
				issues = append(issues, Issue{Role: name, Severity: SeverityError, Message: "Derived role requires ParentRole"})
			} else if !names[strings.ToUpper(r.ParentRole)] {
				issues = append(issues, Issue{Role: name, Severity: SeverityWarning, Message: fmt.Sprintf("ParentRole %s not defined in this workbook (must already exist on the system)", r.ParentRole)})
			}
		}

		if r.Type == adt.RoleComposite {
			if len(r.Members) == 0 {
				issues = append(issues, Issue{Role: name, Severity: SeverityWarning, Message: "Composite role has no members"})
			}
			if len(r.Transactions) > 0 || len(r.FioriApps) > 0 {
				issues = append(issues, Issue{Role: name, Severity: SeverityWarning, Message: "Composite roles do not carry their own menu; Transactions/FioriApps will be ignored"})
			}
		}

		if r.Description == "" {
			issues = append(issues, Issue{Role: name, Severity: SeverityWarning, Message: "no Description"})
		}

		for _, app := range r.FioriApps {
			switch app.AppType {
			case adt.FioriCatalog, adt.FioriGroup, adt.FioriSpace, adt.FioriPage, adt.FioriTargetMapping, adt.FioriTile:
			default:
				issues = append(issues, Issue{Role: name, Severity: SeverityError, Message: fmt.Sprintf("Fiori app %q has unknown AppType %q", app.AppID, app.AppType)})
			}
			if strings.TrimSpace(app.AppID) == "" {
				issues = append(issues, Issue{Role: name, Severity: SeverityError, Message: "Fiori app row missing AppId"})
			}
		}

		for _, u := range r.Users {
			if strings.TrimSpace(u.User) == "" {
				issues = append(issues, Issue{Role: name, Severity: SeverityError, Message: "user assignment row missing User"})
			}
		}
	}

	// Stable order for deterministic output.
	sort.SliceStable(issues, func(i, j int) bool {
		if issues[i].Role != issues[j].Role {
			return issues[i].Role < issues[j].Role
		}
		return issues[i].Severity < issues[j].Severity
	})
	return issues
}
