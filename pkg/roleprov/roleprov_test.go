package roleprov

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ohjonathan/art-center/pkg/adt"
)

// TestTemplateRoundTrip generates the starter template and parses it back.
func TestTemplateRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "roles.xlsx")
	if err := GenerateTemplate(path); err != nil {
		t.Fatalf("GenerateTemplate: %v", err)
	}
	wb, issues, err := ParseWorkbook(path)
	if err != nil {
		t.Fatalf("ParseWorkbook: %v", err)
	}
	if len(wb.Roles) < 3 {
		t.Fatalf("expected >=3 roles from template, got %d", len(wb.Roles))
	}

	var clerk *adt.RoleSpec
	for i := range wb.Roles {
		if wb.Roles[i].Name == "ZDEMO_SALES_CLERK" {
			clerk = &wb.Roles[i]
		}
	}
	if clerk == nil {
		t.Fatalf("ZDEMO_SALES_CLERK not parsed; roles=%v", roleNames(wb))
	}
	if len(clerk.Transactions) < 3 {
		t.Errorf("expected >=3 transactions on clerk, got %d", len(clerk.Transactions))
	}
	if len(clerk.FioriApps) < 1 {
		t.Errorf("expected Fiori apps on clerk, got %d", len(clerk.FioriApps))
	}

	// The '#'-prefixed comment row must not become a role.
	for _, r := range wb.Roles {
		if strings.HasPrefix(r.Name, "#") {
			t.Errorf("comment row leaked into roles: %q", r.Name)
		}
	}

	// A composite role should have members.
	var comp *adt.RoleSpec
	for i := range wb.Roles {
		if wb.Roles[i].Name == "ZDEMO_SALES_ALL" {
			comp = &wb.Roles[i]
		}
	}
	if comp == nil || comp.Type != adt.RoleComposite || len(comp.Members) < 2 {
		t.Errorf("composite role not parsed correctly: %+v", comp)
	}
	_ = issues
}

func TestValidateDerivedRequiresParent(t *testing.T) {
	wb := &Workbook{Roles: []adt.RoleSpec{
		{Name: "ZDEMO_D", Type: adt.RoleDerived}, // no parent
	}}
	issues := Validate(wb)
	if !HasErrors(issues) {
		t.Fatalf("expected an error for derived role without parent, got %+v", issues)
	}
}

// --- fakes ---

type fakeReader struct {
	existing map[string]*adt.RoleState
}

func (f *fakeReader) ReadRole(_ context.Context, role string) (*adt.RoleState, error) {
	if st, ok := f.existing[strings.ToUpper(role)]; ok {
		return st, nil
	}
	return &adt.RoleState{Name: role, Exists: false}, nil
}

type fakeWriter struct {
	calls []string
}

func (w *fakeWriter) ok(action, role string) (*adt.PfcgActionResult, error) {
	w.calls = append(w.calls, action+":"+role)
	return &adt.PfcgActionResult{Action: action, Role: role, Success: true, Verified: true}, nil
}
func (w *fakeWriter) CreateOrUpdateRole(_ context.Context, s adt.RoleSpec) (*adt.PfcgActionResult, error) {
	return w.ok("createOrUpdateRole", s.Name)
}
func (w *fakeWriter) SetRoleMenu(_ context.Context, role string, _ []adt.RoleMenuTx, _ []adt.RoleFioriApp) (*adt.PfcgActionResult, error) {
	return w.ok("setMenu", role)
}
func (w *fakeWriter) MergeAuthDefaults(_ context.Context, role string) (*adt.PfcgActionResult, error) {
	return w.ok("mergeAuthDefaults", role)
}
func (w *fakeWriter) GenerateProfile(_ context.Context, role string) (*adt.PfcgActionResult, error) {
	return w.ok("generateProfile", role)
}
func (w *fakeWriter) CreateComposite(_ context.Context, role, _ string, _ []string) (*adt.PfcgActionResult, error) {
	return w.ok("createComposite", role)
}
func (w *fakeWriter) DeriveRole(_ context.Context, role, _ string, _ []adt.RoleOrgLevel) (*adt.PfcgActionResult, error) {
	return w.ok("deriveRole", role)
}
func (w *fakeWriter) AssignUsers(_ context.Context, role string, _ []adt.RoleUserAssign) (*adt.PfcgActionResult, error) {
	return w.ok("assignUsers", role)
}

func TestPlanCreateVsSkip(t *testing.T) {
	wb := &Workbook{Roles: []adt.RoleSpec{
		{Name: "ZDEMO_NEW", Type: adt.RoleSingle, Transactions: []adt.RoleMenuTx{{TCode: "VA01"}}},
		{Name: "ZDEMO_EXIST", Type: adt.RoleSingle, Transactions: []adt.RoleMenuTx{{TCode: "VA01"}}},
	}}
	reader := &fakeReader{existing: map[string]*adt.RoleState{
		"ZDEMO_EXIST": {Name: "ZDEMO_EXIST", Exists: true, Transactions: []adt.RoleMenuTx{{TCode: "VA01"}}},
	}}
	plan, err := Plan(context.Background(), wb, reader)
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	actions := map[string]PlanAction{}
	for _, r := range plan.Roles {
		actions[r.Role] = r.Action
	}
	if actions["ZDEMO_NEW"] != ActionCreate {
		t.Errorf("ZDEMO_NEW expected create, got %s", actions["ZDEMO_NEW"])
	}
	if actions["ZDEMO_EXIST"] != ActionSkip {
		t.Errorf("ZDEMO_EXIST expected skip (identical), got %s", actions["ZDEMO_EXIST"])
	}
}

func TestApplyDryRunAndReal(t *testing.T) {
	wb := &Workbook{Roles: []adt.RoleSpec{
		{Name: "ZDEMO_S", Type: adt.RoleSingle, GenerateProfile: true,
			Transactions: []adt.RoleMenuTx{{TCode: "VA01"}},
			Users:        []adt.RoleUserAssign{{User: "TESTUSER"}}},
		{Name: "ZDEMO_C", Type: adt.RoleComposite, Members: []string{"ZDEMO_S"}},
	}}

	// Dry-run: no writer calls.
	dw := &fakeWriter{}
	res, err := Apply(context.Background(), wb, dw, ApplyOptions{DryRun: true})
	if err != nil {
		t.Fatalf("Apply dry-run: %v", err)
	}
	if len(dw.calls) != 0 {
		t.Errorf("dry-run should not call writer, got %v", dw.calls)
	}
	if len(res.Roles) != 2 {
		t.Errorf("expected 2 role results, got %d", len(res.Roles))
	}

	// Real: writer called with the expected sequence.
	w := &fakeWriter{}
	if _, err := Apply(context.Background(), wb, w, ApplyOptions{}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	joined := strings.Join(w.calls, ",")
	for _, want := range []string{"createOrUpdateRole:ZDEMO_S", "setMenu:ZDEMO_S", "generateProfile:ZDEMO_S", "assignUsers:ZDEMO_S", "createComposite:ZDEMO_C"} {
		if !strings.Contains(joined, want) {
			t.Errorf("expected apply step %q in %q", want, joined)
		}
	}
}

func roleNames(wb *Workbook) []string {
	var n []string
	for _, r := range wb.Roles {
		n = append(n, r.Name)
	}
	return n
}
