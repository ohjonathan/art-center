// Package mcp provides the MCP server implementation for ABAP ADT tools.
// handlers_observe.go implements the runtime-observability actions: structured FM/BAPI
// calls (call), traced execution (trace), process observation (observe), and snapshot
// diffing (analyze type data_diff).
package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/ohjonathan/art-center/pkg/adt"
	"github.com/mark3labs/mcp-go/mcp"
)

// routeObservabilityAction routes call/trace/observe and analyze type data_diff.
func (s *Server) routeObservabilityAction(ctx context.Context, action, objectType, objectName string, params map[string]any) (*mcp.CallToolResult, bool, error) {
	switch action {
	case "call":
		return s.callHandler(ctx, s.handleCallFunction, callArgs(objectName, params))
	case "trace":
		return s.callHandler(ctx, s.handleCallTraced, callArgs(objectName, params))
	case "observe":
		return s.callHandler(ctx, s.handleObserveProcess, callArgs(objectName, params))
	case "analyze":
		if strings.EqualFold(getStringParam(params, "type"), "data_diff") {
			return s.callHandler(ctx, s.handleDataDiff, params)
		}
	}
	return nil, false, nil
}

// callArgs assembles handler args from a universal target + params object.
func callArgs(objectName string, params map[string]any) map[string]any {
	args := map[string]any{}
	for k, v := range params {
		args[k] = v
	}
	if getStringParam(params, "function") == "" && objectName != "" {
		args["function"] = objectName
	}
	// FM args default to the params object minus control keys, unless an explicit "args" is set.
	if getObject(params, "args") == nil {
		fm := map[string]any{}
		control := map[string]bool{
			"function": true, "args": true, "simulate": true, "commit": true,
			"sql": true, "abap": true, "lens": true, "watch": true, "format": true, "type": true,
		}
		for k, v := range params {
			if !control[k] {
				fm[k] = v
			}
		}
		args["args"] = fm
	}
	return args
}

// blockIfReadOnly returns an error result when the client is in read-only mode.
func (s *Server) blockIfReadOnly(what string) *mcp.CallToolResult {
	if s.adtClient != nil && s.adtClient.Safety() != nil && s.adtClient.Safety().ReadOnly {
		return newToolResultError(fmt.Sprintf("%s is blocked: client is in read-only mode. Use simulate mode, or start vsp without --read-only.", what))
	}
	return nil
}

func decodeInto(v any, target any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, target)
}

func parseWatch(args map[string]any) []adt.WatchTarget {
	raw, ok := args["watch"]
	if !ok {
		return nil
	}
	var watch []adt.WatchTarget
	if err := decodeInto(raw, &watch); err != nil {
		return nil
	}
	return watch
}

func (s *Server) handleCallFunction(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := request.GetArguments()
	fn := strings.ToUpper(strings.TrimSpace(getStringParam(args, "function")))
	if fn == "" {
		return newToolResultError("function is required (e.g. RFC_SYSTEM_INFO, BAPI_SALESORDER_CREATEFROMDAT2)"), nil
	}
	if blocked := s.blockIfReadOnly("call"); blocked != nil {
		return blocked, nil
	}
	fmArgs := getObject(args, "args")
	if fmArgs == nil {
		fmArgs = map[string]any{}
	}
	if err := s.ensureDebugWSClient(ctx); err != nil {
		return newToolResultError(fmt.Sprintf("WebSocket (ZADT_VSP) unavailable: %v", err)), nil
	}
	res, err := s.debugWSClient.CallFunction(ctx, fn, fmArgs)
	if err != nil {
		return newToolResultError(fmt.Sprintf("call %s failed: %v", fn, err)), nil
	}
	return newToolResultJSON(res), nil
}

func (s *Server) handleCallTraced(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := request.GetArguments()
	fn := strings.ToUpper(strings.TrimSpace(getStringParam(args, "function")))
	if fn == "" {
		return newToolResultError("function is required"), nil
	}
	simulate, _ := getBoolParam(args, "simulate")
	commit, _ := getBoolParam(args, "commit")
	abap, _ := getBoolParam(args, "abap")
	if !simulate {
		if blocked := s.blockIfReadOnly("trace"); blocked != nil {
			return blocked, nil
		}
	}
	fmArgs := getObject(args, "args")
	if fmArgs == nil {
		fmArgs = map[string]any{}
	}
	if err := s.ensureDebugWSClient(ctx); err != nil {
		return newToolResultError(fmt.Sprintf("WebSocket (ZADT_VSP) unavailable: %v", err)), nil
	}
	res, err := s.debugWSClient.CallTraced(ctx, adt.CallTracedRequest{
		Function: fn,
		Params:   fmArgs,
		Watch:    parseWatch(args),
		SQL:      true,
		ABAP:     abap,
		Simulate: simulate,
		Commit:   commit,
	})
	if err != nil {
		return newToolResultError(fmt.Sprintf("trace %s failed: %v", fn, err)), nil
	}
	return newToolResultJSON(res), nil
}

func (s *Server) handleObserveProcess(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := request.GetArguments()
	fn := strings.ToUpper(strings.TrimSpace(getStringParam(args, "function")))
	if fn == "" {
		return newToolResultError("function is required (the process entry point, e.g. BAPI_SALESORDER_CREATEFROMDAT2)"), nil
	}
	simulate, hasSim := getBoolParam(args, "simulate")
	if !hasSim {
		simulate = true // safe default: observe without persisting
	}
	commit, _ := getBoolParam(args, "commit")
	abap, _ := getBoolParam(args, "abap")
	if !simulate {
		if blocked := s.blockIfReadOnly("observe"); blocked != nil {
			return blocked, nil
		}
	}
	fmArgs := getObject(args, "args")
	if fmArgs == nil {
		fmArgs = map[string]any{}
	}
	if err := s.ensureDebugWSClient(ctx); err != nil {
		return newToolResultError(fmt.Sprintf("WebSocket (ZADT_VSP) unavailable: %v", err)), nil
	}
	obs, err := adt.ObserveProcess(ctx, s.debugWSClient, adt.ObserveRequest{
		Function: fn,
		Params:   fmArgs,
		Watch:    parseWatch(args),
		Simulate: simulate,
		Commit:   commit,
		ABAP:     abap,
		SQL:      true,
		Lens:     getStringParam(args, "lens"),
	})
	if err != nil {
		return newToolResultError(fmt.Sprintf("observe %s failed: %v", fn, err)), nil
	}
	switch strings.ToLower(getStringParam(args, "format")) {
	case "json":
		return newToolResultJSON(obs), nil
	case "mermaid":
		return mcp.NewToolResultText(obs.Mermaid()), nil
	default:
		return mcp.NewToolResultText(obs.Text()), nil
	}
}

func (s *Server) handleDataDiff(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := request.GetArguments()
	var before, after adt.Snapshot
	if b, ok := args["before"]; ok {
		if err := decodeInto(b, &before); err != nil {
			return newToolResultError(fmt.Sprintf("invalid 'before' snapshot: %v", err)), nil
		}
	}
	if a, ok := args["after"]; ok {
		if err := decodeInto(a, &after); err != nil {
			return newToolResultError(fmt.Sprintf("invalid 'after' snapshot: %v", err)), nil
		}
	}
	changes := adt.SnapshotDiff(&before, &after)
	return newToolResultJSON(map[string]any{"changes": changes, "count": len(changes)}), nil
}
