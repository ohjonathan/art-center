package adt

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// --- PFCG domain (ZADT_VSP zcl_vsp_pfcg_service) ---
//
// These types model PFCG single/composite/derived roles: their menu (transactions + Fiori
// apps), org levels, composite membership, and user assignments. They are the wire contract
// between the Go role-provisioning engine (pkg/roleprov) and the ABAP pfcg service.

// RoleType classifies a PFCG role.
type RoleType string

const (
	RoleSingle    RoleType = "Single"
	RoleComposite RoleType = "Composite"
	RoleDerived   RoleType = "Derived"
)

// FioriAppType classifies a Fiori launchpad menu node.
type FioriAppType string

const (
	FioriCatalog       FioriAppType = "Catalog"
	FioriGroup         FioriAppType = "Group"
	FioriSpace         FioriAppType = "Space"
	FioriPage          FioriAppType = "Page"
	FioriTargetMapping FioriAppType = "TargetMapping"
	FioriTile          FioriAppType = "Tile"
)

// RoleMenuTx is a transaction-code menu entry.
type RoleMenuTx struct {
	TCode       string `json:"tcode"`
	Description string `json:"description,omitempty"`
}

// RoleFioriApp is a Fiori launchpad menu entry.
type RoleFioriApp struct {
	AppType          FioriAppType `json:"appType"`
	AppID            string       `json:"appId"`
	RequiredServices []string     `json:"requiredServices,omitempty"`
	Description      string       `json:"description,omitempty"`
}

// RoleOrgLevel is an organizational-level value for a derived role.
type RoleOrgLevel struct {
	Field     string `json:"field"`
	ValueFrom string `json:"valueFrom"`
	ValueTo   string `json:"valueTo,omitempty"`
}

// RoleUserAssign assigns a role to a user with an optional validity window.
type RoleUserAssign struct {
	User      string `json:"user"`
	ValidFrom string `json:"validFrom,omitempty"` // YYYYMMDD
	ValidTo   string `json:"validTo,omitempty"`   // YYYYMMDD
}

// RoleSpec is the desired state of a role from the workbook.
type RoleSpec struct {
	Name            string           `json:"name"`
	Description     string           `json:"description,omitempty"`
	Type            RoleType         `json:"type"`
	ParentRole      string           `json:"parentRole,omitempty"`
	Transport       string           `json:"transport,omitempty"`
	GenerateProfile bool             `json:"generateProfile"`
	Transactions    []RoleMenuTx     `json:"transactions,omitempty"`
	FioriApps       []RoleFioriApp   `json:"fioriApps,omitempty"`
	OrgLevels       []RoleOrgLevel   `json:"orgLevels,omitempty"`
	Members         []string         `json:"members,omitempty"` // composite -> single roles
	Users           []RoleUserAssign `json:"users,omitempty"`
}

// RoleState is the live state of a role read from the system (used for diffing).
type RoleState struct {
	Name             string           `json:"name"`
	Exists           bool             `json:"exists"`
	Description      string           `json:"description,omitempty"`
	Type             RoleType         `json:"type,omitempty"`
	ParentRole       string           `json:"parentRole,omitempty"`
	ProfileGenerated bool             `json:"profileGenerated"`
	Transactions     []RoleMenuTx     `json:"transactions,omitempty"`
	FioriApps        []RoleFioriApp   `json:"fioriApps,omitempty"`
	OrgLevels        []RoleOrgLevel   `json:"orgLevels,omitempty"`
	Members          []string         `json:"members,omitempty"`
	Users            []RoleUserAssign `json:"users,omitempty"`
}

// PfcgActionResult is the outcome of a single pfcg write action.
type PfcgActionResult struct {
	Action string `json:"action"`
	Role   string `json:"role"`
	// Success reports whether the SAP-side call reported no error.
	Success bool `json:"success"`
	// Verified is false when the ABAP service used a release-sensitive path that a security
	// admin should confirm on the target system.
	Verified bool           `json:"verified"`
	Message  string         `json:"message,omitempty"`
	Details  map[string]any `json:"details,omitempty"`
}

// pfcgTimeout is the default timeout for pfcg domain calls (profile generation can be slow).
const pfcgTimeout = 120 * time.Second

// sendPfcgRequest sends a request to the pfcg domain and returns the raw response data.
func (c *DebugWebSocketClient) sendPfcgRequest(ctx context.Context, action string, params map[string]any) (json.RawMessage, error) {
	if !c.IsConnected() {
		return nil, fmt.Errorf("not connected")
	}
	resp, err := c.SendDomainRequest(ctx, "pfcg", action, params, pfcgTimeout)
	if err != nil {
		return nil, err
	}
	if !resp.Success {
		if resp.Error != nil {
			return nil, fmt.Errorf("%s: %s", resp.Error.Code, resp.Error.Message)
		}
		return nil, fmt.Errorf("pfcg %s failed", action)
	}
	return resp.Data, nil
}

// structToParams round-trips a struct through JSON into a params map for the WS layer.
func structToParams(v any) (map[string]any, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	if m == nil {
		m = map[string]any{}
	}
	return m, nil
}

// ReadRole reads the live state of a role for diffing (read-only).
func (c *DebugWebSocketClient) ReadRole(ctx context.Context, role string) (*RoleState, error) {
	data, err := c.sendPfcgRequest(ctx, "readRole", map[string]any{"role": role})
	if err != nil {
		return nil, err
	}
	var state RoleState
	if len(data) > 0 {
		if err := json.Unmarshal(data, &state); err != nil {
			return nil, err
		}
	}
	if state.Name == "" {
		state.Name = role
	}
	return &state, nil
}

func (c *DebugWebSocketClient) pfcgAction(ctx context.Context, action string, params map[string]any) (*PfcgActionResult, error) {
	data, err := c.sendPfcgRequest(ctx, action, params)
	if err != nil {
		return nil, err
	}
	var res PfcgActionResult
	if len(data) > 0 {
		if err := json.Unmarshal(data, &res); err != nil {
			return nil, err
		}
	}
	if res.Action == "" {
		res.Action = action
	}
	return &res, nil
}

// CreateOrUpdateRole upserts the role header (name + description + type).
func (c *DebugWebSocketClient) CreateOrUpdateRole(ctx context.Context, spec RoleSpec) (*PfcgActionResult, error) {
	params, err := structToParams(spec)
	if err != nil {
		return nil, err
	}
	return c.pfcgAction(ctx, "createOrUpdateRole", params)
}

// SetRoleMenu sets the role menu (transactions + Fiori app nodes).
func (c *DebugWebSocketClient) SetRoleMenu(ctx context.Context, role string, txs []RoleMenuTx, apps []RoleFioriApp) (*PfcgActionResult, error) {
	params, err := structToParams(struct {
		Role         string         `json:"role"`
		Transactions []RoleMenuTx   `json:"transactions"`
		FioriApps    []RoleFioriApp `json:"fioriApps"`
	}{role, txs, apps})
	if err != nil {
		return nil, err
	}
	return c.pfcgAction(ctx, "setMenu", params)
}

// MergeAuthDefaults pulls SU24 default authorization values into the role.
func (c *DebugWebSocketClient) MergeAuthDefaults(ctx context.Context, role string) (*PfcgActionResult, error) {
	return c.pfcgAction(ctx, "mergeAuthDefaults", map[string]any{"role": role})
}

// GenerateProfile generates the authorization profile for the role.
func (c *DebugWebSocketClient) GenerateProfile(ctx context.Context, role string) (*PfcgActionResult, error) {
	return c.pfcgAction(ctx, "generateProfile", map[string]any{"role": role})
}

// CreateComposite maintains a composite role and its member single roles.
func (c *DebugWebSocketClient) CreateComposite(ctx context.Context, composite, description string, members []string) (*PfcgActionResult, error) {
	return c.pfcgAction(ctx, "createComposite", map[string]any{
		"role":        composite,
		"description": description,
		"members":     members,
	})
}

// DeriveRole creates/updates a derived role from a parent and sets org levels.
func (c *DebugWebSocketClient) DeriveRole(ctx context.Context, role, parent string, orgLevels []RoleOrgLevel) (*PfcgActionResult, error) {
	params, err := structToParams(struct {
		Role       string         `json:"role"`
		ParentRole string         `json:"parentRole"`
		OrgLevels  []RoleOrgLevel `json:"orgLevels"`
	}{role, parent, orgLevels})
	if err != nil {
		return nil, err
	}
	return c.pfcgAction(ctx, "deriveRole", params)
}

// AssignUsers assigns the role to users (and runs user comparison on the ABAP side).
func (c *DebugWebSocketClient) AssignUsers(ctx context.Context, role string, users []RoleUserAssign) (*PfcgActionResult, error) {
	params, err := structToParams(struct {
		Role  string           `json:"role"`
		Users []RoleUserAssign `json:"users"`
	}{role, users})
	if err != nil {
		return nil, err
	}
	return c.pfcgAction(ctx, "assignUsers", params)
}
