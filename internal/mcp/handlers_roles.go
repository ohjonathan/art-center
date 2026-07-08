// Package mcp provides the MCP server implementation for ABAP ADT tools.
// handlers_roles.go implements Excel-driven PFCG role provisioning
// (SAP action="provision", target="roles").
package mcp

import (
	"context"
	"fmt"
	"strings"

	"github.com/ohjonathan/art-center/pkg/roleprov"
	"github.com/mark3labs/mcp-go/mcp"
)

// routeProvisionAction routes SAP(action="provision", target="roles", ...).
func (s *Server) routeProvisionAction(ctx context.Context, action, objectType, objectName string, params map[string]any) (*mcp.CallToolResult, bool, error) {
	if action != "provision" {
		return nil, false, nil
	}
	kind := strings.ToUpper(objectType)
	if kind != "ROLES" && kind != "ROLE" && objectName != "" {
		kind = strings.ToUpper(objectName)
	}
	if kind != "ROLES" && kind != "ROLE" {
		return newToolResultError("provision currently supports target 'roles' (e.g. SAP(action=\"provision\", target=\"roles\", params={\"mode\":\"plan\",\"file\":\"roles.xlsx\"}))"), true, nil
	}
	return s.callHandler(ctx, s.handleProvisionRoles, params)
}

func (s *Server) handleProvisionRoles(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := request.GetArguments()
	mode := strings.ToLower(strings.TrimSpace(getStringParam(args, "mode")))
	if mode == "" {
		mode = "plan"
	}
	file := getStringParam(args, "file")

	switch mode {
	case "template":
		if file == "" {
			return newToolResultError("file is required for mode=template (output .xlsx path)"), nil
		}
		if err := roleprov.GenerateTemplate(file); err != nil {
			return newToolResultError(fmt.Sprintf("generate template: %v", err)), nil
		}
		return mcp.NewToolResultText(fmt.Sprintf("Wrote role provisioning template to %s", file)), nil

	case "export":
		return s.handleRoleExport(ctx, args)

	case "plan", "diff":
		return s.handleRolePlan(ctx, file)

	case "apply":
		return s.handleRoleApply(ctx, args, file)

	default:
		return newToolResultError(fmt.Sprintf("unknown mode %q (use plan, apply, template, export)", mode)), nil
	}
}

func (s *Server) handleRolePlan(ctx context.Context, file string) (*mcp.CallToolResult, error) {
	if file == "" {
		return newToolResultError("file is required (path to the roles .xlsx)"), nil
	}
	wb, issues, err := roleprov.ParseWorkbook(file)
	if err != nil {
		return newToolResultError(fmt.Sprintf("parse workbook: %v", err)), nil
	}
	issues = append(issues, roleprov.Validate(wb)...)

	// Best-effort live read for the diff; fall back to create-only if unavailable.
	var reader roleprov.RoleReader
	if err := s.ensureDebugWSClient(ctx); err == nil {
		reader = s.debugWSClient
	}
	plan, err := roleprov.Plan(ctx, wb, reader)
	if err != nil {
		return newToolResultError(fmt.Sprintf("plan: %v", err)), nil
	}

	var b strings.Builder
	b.WriteString(plan.Text())
	if len(issues) > 0 {
		b.WriteString("\nValidation:\n")
		for _, i := range issues {
			b.WriteString("  " + i.String() + "\n")
		}
	}
	if reader == nil {
		b.WriteString("\nNote: no live connection; roles shown as create. Connect ZADT_VSP for an accurate diff.\n")
	}
	return mcp.NewToolResultText(b.String()), nil
}

func (s *Server) handleRoleApply(ctx context.Context, args map[string]any, file string) (*mcp.CallToolResult, error) {
	if file == "" {
		return newToolResultError("file is required (path to the roles .xlsx)"), nil
	}
	if blocked := s.blockIfReadOnly("provision apply"); blocked != nil {
		return blocked, nil
	}
	confirm, _ := getBoolParam(args, "confirm")
	if !confirm {
		return newToolResultError("apply requires confirm=true. Run mode=plan first to review the dry-run, then re-run with confirm=true."), nil
	}
	wb, issues, err := roleprov.ParseWorkbook(file)
	if err != nil {
		return newToolResultError(fmt.Sprintf("parse workbook: %v", err)), nil
	}
	issues = append(issues, roleprov.Validate(wb)...)
	if roleprov.HasErrors(issues) {
		var b strings.Builder
		b.WriteString("Refusing to apply: workbook has validation errors:\n")
		for _, i := range issues {
			if i.Severity == roleprov.SeverityError {
				b.WriteString("  " + i.String() + "\n")
			}
		}
		return newToolResultError(b.String()), nil
	}
	if err := s.ensureDebugWSClient(ctx); err != nil {
		return newToolResultError(fmt.Sprintf("WebSocket (ZADT_VSP) unavailable: %v", err)), nil
	}
	skipUsers, _ := getBoolParam(args, "skip_users")
	skipProfile, _ := getBoolParam(args, "skip_profile")
	res, err := roleprov.Apply(ctx, wb, s.debugWSClient, roleprov.ApplyOptions{
		DryRun:         false,
		Transport:      getStringParam(args, "transport"),
		SkipUsers:      skipUsers,
		SkipProfileGen: skipProfile,
	})
	if err != nil {
		return newToolResultError(fmt.Sprintf("apply: %v", err)), nil
	}
	return mcp.NewToolResultText(res.Text()), nil
}

func (s *Server) handleRoleExport(ctx context.Context, args map[string]any) (*mcp.CallToolResult, error) {
	file := getStringParam(args, "file")
	if file == "" {
		return newToolResultError("file is required for mode=export (output .xlsx path)"), nil
	}
	var roles []string
	if r := getStringParam(args, "role"); r != "" {
		roles = append(roles, r)
	}
	if raw, ok := args["roles"]; ok {
		var list []string
		if err := decodeInto(raw, &list); err == nil {
			roles = append(roles, list...)
		}
	}
	if len(roles) == 0 {
		return newToolResultError("provide 'role' or 'roles' to export"), nil
	}
	if err := s.ensureDebugWSClient(ctx); err != nil {
		return newToolResultError(fmt.Sprintf("WebSocket (ZADT_VSP) unavailable: %v", err)), nil
	}
	wb := &roleprov.Workbook{}
	for _, r := range roles {
		st, err := s.debugWSClient.ReadRole(ctx, strings.ToUpper(r))
		if err != nil {
			return newToolResultError(fmt.Sprintf("read role %s: %v", r, err)), nil
		}
		wb.Roles = append(wb.Roles, roleprov.StateToSpec(st))
	}
	if err := roleprov.WriteWorkbook(file, wb); err != nil {
		return newToolResultError(fmt.Sprintf("write workbook: %v", err)), nil
	}
	return mcp.NewToolResultText(fmt.Sprintf("Exported %d role(s) to %s", len(roles), file)), nil
}
