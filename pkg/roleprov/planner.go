package roleprov

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/ohjonathan/art-center/pkg/adt"
)

// PlanAction classifies what will happen to a role.
type PlanAction string

const (
	ActionCreate PlanAction = "create"
	ActionUpdate PlanAction = "update"
	ActionSkip   PlanAction = "skip"
)

// RolePlan is the planned change for a single role.
type RolePlan struct {
	Role    string       `json:"role"`
	Type    adt.RoleType `json:"type"`
	Action  PlanAction   `json:"action"`
	Changes []string     `json:"changes,omitempty"`
}

// ProvisionPlan is the dry-run result across all roles.
type ProvisionPlan struct {
	Roles     []RolePlan `json:"roles"`
	ReadError string     `json:"readError,omitempty"`
}

// Plan diffs the workbook against live role state. If reader is nil (no system), every role
// is planned as a create with all desired content listed.
func Plan(ctx context.Context, wb *Workbook, reader RoleReader) (*ProvisionPlan, error) {
	plan := &ProvisionPlan{}
	for i := range wb.Roles {
		spec := wb.Roles[i]
		rp := RolePlan{Role: spec.Name, Type: effectiveType(spec)}

		var live *adt.RoleState
		if reader != nil {
			st, err := reader.ReadRole(ctx, spec.Name)
			if err != nil {
				// Record but continue; treat as create.
				plan.ReadError = err.Error()
			} else {
				live = st
			}
		}

		if live == nil || !live.Exists {
			rp.Action = ActionCreate
			rp.Changes = describeDesired(spec)
		} else {
			rp.Changes = diffAgainstLive(spec, live)
			if len(rp.Changes) == 0 {
				rp.Action = ActionSkip
			} else {
				rp.Action = ActionUpdate
			}
		}
		plan.Roles = append(plan.Roles, rp)
	}
	return plan, nil
}

func effectiveType(spec adt.RoleSpec) adt.RoleType {
	if spec.Type == "" {
		return adt.RoleSingle
	}
	return spec.Type
}

func describeDesired(spec adt.RoleSpec) []string {
	var c []string
	c = append(c, fmt.Sprintf("create %s role %q", effectiveType(spec), spec.Name))
	if len(spec.Transactions) > 0 {
		c = append(c, fmt.Sprintf("add %d transaction(s): %s", len(spec.Transactions), tcodeList(spec.Transactions)))
	}
	if len(spec.FioriApps) > 0 {
		c = append(c, fmt.Sprintf("add %d Fiori app(s): %s", len(spec.FioriApps), appList(spec.FioriApps)))
	}
	if len(spec.Members) > 0 {
		c = append(c, fmt.Sprintf("add %d composite member(s): %s", len(spec.Members), strings.Join(spec.Members, ", ")))
	}
	if len(spec.OrgLevels) > 0 {
		c = append(c, fmt.Sprintf("set %d org level(s)", len(spec.OrgLevels)))
	}
	if spec.GenerateProfile && effectiveType(spec) != adt.RoleComposite {
		c = append(c, "generate authorization profile")
	}
	if len(spec.Users) > 0 {
		c = append(c, fmt.Sprintf("assign %d user(s)", len(spec.Users)))
	}
	return c
}

func diffAgainstLive(spec adt.RoleSpec, live *adt.RoleState) []string {
	var c []string
	if spec.Description != "" && spec.Description != live.Description {
		c = append(c, fmt.Sprintf("description: %q -> %q", live.Description, spec.Description))
	}
	// Transactions to add (present in spec, absent live).
	liveTx := map[string]bool{}
	for _, t := range live.Transactions {
		liveTx[strings.ToUpper(t.TCode)] = true
	}
	var addTx []string
	for _, t := range spec.Transactions {
		if !liveTx[strings.ToUpper(t.TCode)] {
			addTx = append(addTx, strings.ToUpper(t.TCode))
		}
	}
	if len(addTx) > 0 {
		sort.Strings(addTx)
		c = append(c, "add transactions: "+strings.Join(addTx, ", "))
	}
	// Fiori apps to add.
	liveApp := map[string]bool{}
	for _, a := range live.FioriApps {
		liveApp[strings.ToUpper(a.AppID)] = true
	}
	var addApp []string
	for _, a := range spec.FioriApps {
		if !liveApp[strings.ToUpper(a.AppID)] {
			addApp = append(addApp, a.AppID)
		}
	}
	if len(addApp) > 0 {
		c = append(c, "add Fiori apps: "+strings.Join(addApp, ", "))
	}
	// Members.
	liveMem := map[string]bool{}
	for _, m := range live.Members {
		liveMem[strings.ToUpper(m)] = true
	}
	var addMem []string
	for _, m := range spec.Members {
		if !liveMem[strings.ToUpper(m)] {
			addMem = append(addMem, strings.ToUpper(m))
		}
	}
	if len(addMem) > 0 {
		c = append(c, "add composite members: "+strings.Join(addMem, ", "))
	}
	// Users.
	liveUsers := map[string]bool{}
	for _, u := range live.Users {
		liveUsers[strings.ToUpper(u.User)] = true
	}
	var addUsers []string
	for _, u := range spec.Users {
		if !liveUsers[strings.ToUpper(u.User)] {
			addUsers = append(addUsers, strings.ToUpper(u.User))
		}
	}
	if len(addUsers) > 0 {
		c = append(c, "assign users: "+strings.Join(addUsers, ", "))
	}
	return c
}

func tcodeList(txs []adt.RoleMenuTx) string {
	var s []string
	for _, t := range txs {
		s = append(s, strings.ToUpper(t.TCode))
	}
	return strings.Join(s, ", ")
}

func appList(apps []adt.RoleFioriApp) string {
	var s []string
	for _, a := range apps {
		s = append(s, fmt.Sprintf("%s:%s", a.AppType, a.AppID))
	}
	return strings.Join(s, ", ")
}

// Text renders a human-readable dry-run report.
func (p *ProvisionPlan) Text() string {
	var b strings.Builder
	b.WriteString("Role Provisioning Plan (dry-run)\n")
	b.WriteString(strings.Repeat("=", 40) + "\n\n")
	var create, update, skip int
	for _, r := range p.Roles {
		switch r.Action {
		case ActionCreate:
			create++
		case ActionUpdate:
			update++
		case ActionSkip:
			skip++
		}
		fmt.Fprintf(&b, "[%s] %s (%s)\n", strings.ToUpper(string(r.Action)), r.Role, r.Type)
		for _, c := range r.Changes {
			fmt.Fprintf(&b, "    - %s\n", c)
		}
	}
	fmt.Fprintf(&b, "\nSummary: %d create, %d update, %d skip\n", create, update, skip)
	if p.ReadError != "" {
		fmt.Fprintf(&b, "\nNote: could not read live state (%s); roles shown as create.\n", p.ReadError)
	}
	return b.String()
}
