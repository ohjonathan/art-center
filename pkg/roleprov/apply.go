package roleprov

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/ohjonathan/art-center/pkg/adt"
)

// ApplyOptions controls how the workbook is applied.
type ApplyOptions struct {
	// DryRun records the steps that would run without calling the system.
	DryRun bool
	// Transport is the default transport for roles that don't specify one.
	Transport string
	// SkipProfileGen disables authorization profile generation.
	SkipProfileGen bool
	// SkipUsers disables user assignment.
	SkipUsers bool
}

// StepResult is the outcome of a single provisioning step.
type StepResult struct {
	Step     string `json:"step"`
	Success  bool   `json:"success"`
	Verified bool   `json:"verified"`
	Message  string `json:"message,omitempty"`
}

// RoleApplyResult aggregates the steps for one role.
type RoleApplyResult struct {
	Role  string       `json:"role"`
	Type  adt.RoleType `json:"type"`
	Steps []StepResult `json:"steps"`
}

// Failed reports whether any step failed.
func (r RoleApplyResult) Failed() bool {
	for _, s := range r.Steps {
		if !s.Success {
			return true
		}
	}
	return false
}

// ApplyResult is the full run result plus an audit log.
type ApplyResult struct {
	DryRun    bool              `json:"dryRun"`
	StartedAt time.Time         `json:"startedAt"`
	Roles     []RoleApplyResult `json:"roles"`
	Audit     []string          `json:"audit"`
}

// Apply provisions all roles in the workbook via the writer, honoring ApplyOptions.
// When DryRun is true, no writer methods are called; the intended steps are recorded instead.
func Apply(ctx context.Context, wb *Workbook, writer RoleWriter, opts ApplyOptions) (*ApplyResult, error) {
	res := &ApplyResult{DryRun: opts.DryRun, StartedAt: time.Now()}

	for i := range wb.Roles {
		spec := wb.Roles[i]
		if opts.Transport != "" && spec.Transport == "" {
			spec.Transport = opts.Transport
		}
		rr := RoleApplyResult{Role: spec.Name, Type: effectiveType(spec)}

		switch effectiveType(spec) {
		case adt.RoleComposite:
			applyComposite(ctx, writer, spec, opts, &rr, res)
		case adt.RoleDerived:
			applyDerived(ctx, writer, spec, opts, &rr, res)
		default:
			applySingle(ctx, writer, spec, opts, &rr, res)
		}

		res.Roles = append(res.Roles, rr)
	}
	return res, nil
}

func applySingle(ctx context.Context, w RoleWriter, spec adt.RoleSpec, opts ApplyOptions, rr *RoleApplyResult, res *ApplyResult) {
	runStep(ctx, res, rr, opts, "createOrUpdateRole", func() (*adt.PfcgActionResult, error) {
		return w.CreateOrUpdateRole(ctx, spec)
	})
	if len(spec.Transactions) > 0 || len(spec.FioriApps) > 0 {
		runStep(ctx, res, rr, opts, "setMenu", func() (*adt.PfcgActionResult, error) {
			return w.SetRoleMenu(ctx, spec.Name, spec.Transactions, spec.FioriApps)
		})
		runStep(ctx, res, rr, opts, "mergeAuthDefaults", func() (*adt.PfcgActionResult, error) {
			return w.MergeAuthDefaults(ctx, spec.Name)
		})
	}
	if spec.GenerateProfile && !opts.SkipProfileGen {
		runStep(ctx, res, rr, opts, "generateProfile", func() (*adt.PfcgActionResult, error) {
			return w.GenerateProfile(ctx, spec.Name)
		})
	}
	applyUsers(ctx, w, spec, opts, rr, res)
}

func applyDerived(ctx context.Context, w RoleWriter, spec adt.RoleSpec, opts ApplyOptions, rr *RoleApplyResult, res *ApplyResult) {
	runStep(ctx, res, rr, opts, "createOrUpdateRole", func() (*adt.PfcgActionResult, error) {
		return w.CreateOrUpdateRole(ctx, spec)
	})
	runStep(ctx, res, rr, opts, "deriveRole", func() (*adt.PfcgActionResult, error) {
		return w.DeriveRole(ctx, spec.Name, spec.ParentRole, spec.OrgLevels)
	})
	if spec.GenerateProfile && !opts.SkipProfileGen {
		runStep(ctx, res, rr, opts, "generateProfile", func() (*adt.PfcgActionResult, error) {
			return w.GenerateProfile(ctx, spec.Name)
		})
	}
	applyUsers(ctx, w, spec, opts, rr, res)
}

func applyComposite(ctx context.Context, w RoleWriter, spec adt.RoleSpec, opts ApplyOptions, rr *RoleApplyResult, res *ApplyResult) {
	runStep(ctx, res, rr, opts, "createComposite", func() (*adt.PfcgActionResult, error) {
		return w.CreateComposite(ctx, spec.Name, spec.Description, spec.Members)
	})
	applyUsers(ctx, w, spec, opts, rr, res)
}

func applyUsers(ctx context.Context, w RoleWriter, spec adt.RoleSpec, opts ApplyOptions, rr *RoleApplyResult, res *ApplyResult) {
	if len(spec.Users) == 0 || opts.SkipUsers {
		return
	}
	runStep(ctx, res, rr, opts, "assignUsers", func() (*adt.PfcgActionResult, error) {
		return w.AssignUsers(ctx, spec.Name, spec.Users)
	})
}

// runStep executes (or, in dry-run, records) one provisioning step.
func runStep(ctx context.Context, res *ApplyResult, rr *RoleApplyResult, opts ApplyOptions, name string, fn func() (*adt.PfcgActionResult, error)) {
	if opts.DryRun {
		rr.Steps = append(rr.Steps, StepResult{Step: name, Success: true, Verified: true, Message: "dry-run (not executed)"})
		res.Audit = append(res.Audit, fmt.Sprintf("DRYRUN %-18s %s", name, rr.Role))
		return
	}
	result, err := fn()
	step := StepResult{Step: name}
	if err != nil {
		step.Success = false
		step.Message = err.Error()
	} else if result != nil {
		step.Success = result.Success
		step.Verified = result.Verified
		step.Message = result.Message
	} else {
		step.Success = true
	}
	rr.Steps = append(rr.Steps, step)
	status := "OK"
	if !step.Success {
		status = "FAIL"
	} else if !step.Verified {
		status = "OK*"
	}
	res.Audit = append(res.Audit, fmt.Sprintf("%-5s %-18s %-30s %s", status, name, rr.Role, step.Message))
}

// Text renders a human-readable apply report.
func (r *ApplyResult) Text() string {
	var b strings.Builder
	mode := "APPLY"
	if r.DryRun {
		mode = "DRY-RUN"
	}
	fmt.Fprintf(&b, "Role Provisioning Result (%s)\n", mode)
	b.WriteString(strings.Repeat("=", 40) + "\n\n")
	var ok, failed int
	for _, role := range r.Roles {
		if role.Failed() {
			failed++
		} else {
			ok++
		}
		fmt.Fprintf(&b, "%s (%s)\n", role.Role, role.Type)
		for _, s := range role.Steps {
			mark := "OK"
			if !s.Success {
				mark = "FAIL"
			} else if !s.Verified {
				mark = "OK (unverified)"
			}
			fmt.Fprintf(&b, "    [%s] %s %s\n", mark, s.Step, s.Message)
		}
	}
	fmt.Fprintf(&b, "\nSummary: %d role(s) OK, %d with failures\n", ok, failed)
	if !r.DryRun {
		b.WriteString("\nNote: 'OK (unverified)' means the ABAP service used a release-sensitive path;\nhave a security admin confirm the resulting role on the target system.\n")
	}
	return b.String()
}
