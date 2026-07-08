package adt

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// --- trace domain (ZADT_VSP zcl_vsp_trace_service) ---
//
// The trace service captures an aggregate ABAP + SQL trace of exactly one driven FM/BAPI call,
// plus before/after snapshots of watch-listed structures/tables. The ABAP side returns fully
// structured JSON so Go never has to parse ADT trace XML for this path.

// WatchKind selects what a WatchTarget points at.
type WatchKind string

const (
	WatchStructure WatchKind = "structure" // a DDIC structure / global variable
	WatchTable     WatchKind = "table"     // a transparent table (with key filter)
)

// WatchTarget names a structure/table to snapshot before and after the call.
type WatchTarget struct {
	Kind      WatchKind         `json:"kind"`
	Name      string            `json:"name"`
	KeyFilter map[string]string `json:"keyFilter,omitempty"`
}

// TraceCallTreeNode is one node in the aggregated ABAP call hierarchy.
type TraceCallTreeNode struct {
	Type      string              `json:"type,omitempty"` // FORM, METHOD, FUNCTION, EVENT
	Name      string              `json:"name,omitempty"`
	Program   string              `json:"program,omitempty"`
	Include   string              `json:"include,omitempty"`
	Line      int                 `json:"line,omitempty"`
	GrossTime int64               `json:"grossTime,omitempty"` // microseconds
	NetTime   int64               `json:"netTime,omitempty"`   // microseconds
	Calls     int                 `json:"calls,omitempty"`
	Children  []TraceCallTreeNode `json:"children,omitempty"`
}

// DBAccess is one database access observed in the trace.
type DBAccess struct {
	Table       string            `json:"table"`
	Operation   string            `json:"operation"` // SELECT, INSERT, UPDATE, DELETE, MODIFY
	Records     int               `json:"records,omitempty"`
	Statement   string            `json:"statement,omitempty"`
	WhereValues map[string]string `json:"whereValues,omitempty"`
}

// SnapshotEntity is a captured structure (Fields) or table selection (Rows).
type SnapshotEntity struct {
	Kind   WatchKind           `json:"kind"`
	Name   string              `json:"name"`
	Fields map[string]string   `json:"fields,omitempty"`
	Rows   []map[string]string `json:"rows,omitempty"`
}

// Snapshot is a point-in-time capture of watch-listed entities.
type Snapshot struct {
	Entities []SnapshotEntity `json:"entities,omitempty"`
}

// TracedCallResult is the full structured result of a callTraced request.
type TracedCallResult struct {
	Function      string              `json:"function"`
	Subrc         int                 `json:"subrc"`
	Exports       map[string]any      `json:"exports,omitempty"`
	Tables        map[string]any      `json:"tables,omitempty"`
	CallTree      []TraceCallTreeNode `json:"callTree,omitempty"`
	DBAccesses    []DBAccess          `json:"dbAccesses,omitempty"`
	TraceID       string              `json:"traceId,omitempty"`
	Before        *Snapshot           `json:"before,omitempty"`
	After         *Snapshot           `json:"after,omitempty"`
	Simulated     bool                `json:"simulated"`
	CallTreeError string              `json:"callTreeError,omitempty"` // set when SAT capture was best-effort/unavailable
}

// CallTracedRequest configures a single measured execution.
type CallTracedRequest struct {
	Function string         `json:"function"`
	Params   map[string]any `json:"params,omitempty"`
	Watch    []WatchTarget  `json:"watch,omitempty"`
	SQL      bool           `json:"sql"`  // capture SQL trace
	ABAP     bool           `json:"abap"` // capture ABAP call-tree trace
	// Simulate requests a non-persistent run: BAPI simulate variant if available, otherwise
	// the call is followed by ROLLBACK WORK instead of COMMIT.
	Simulate bool `json:"simulate"`
	// Commit requests an explicit COMMIT WORK after the call (ignored when Simulate is true).
	Commit bool `json:"commit"`
}

const traceTimeout = 180 * time.Second

// CallTraced runs one FM/BAPI call with tracing + before/after snapshots and returns the
// fully structured result.
func (c *DebugWebSocketClient) CallTraced(ctx context.Context, req CallTracedRequest) (*TracedCallResult, error) {
	if !c.IsConnected() {
		return nil, fmt.Errorf("not connected")
	}
	params, err := structToParams(req)
	if err != nil {
		return nil, err
	}
	resp, err := c.SendDomainRequest(ctx, "trace", "callTraced", params, traceTimeout)
	if err != nil {
		return nil, err
	}
	if !resp.Success {
		if resp.Error != nil {
			return nil, fmt.Errorf("%s: %s", resp.Error.Code, resp.Error.Message)
		}
		return nil, fmt.Errorf("callTraced failed")
	}
	var result TracedCallResult
	if len(resp.Data) > 0 {
		if err := json.Unmarshal(resp.Data, &result); err != nil {
			return nil, err
		}
	}
	if result.Function == "" {
		result.Function = req.Function
	}
	return &result, nil
}

// Snapshot captures the current values of watch-listed entities (read-only).
func (c *DebugWebSocketClient) Snapshot(ctx context.Context, watch []WatchTarget) (*Snapshot, error) {
	if !c.IsConnected() {
		return nil, fmt.Errorf("not connected")
	}
	params, err := structToParams(struct {
		Watch []WatchTarget `json:"watch"`
	}{watch})
	if err != nil {
		return nil, err
	}
	resp, err := c.SendDomainRequest(ctx, "trace", "snapshot", params, 60*time.Second)
	if err != nil {
		return nil, err
	}
	if !resp.Success {
		if resp.Error != nil {
			return nil, fmt.Errorf("%s: %s", resp.Error.Code, resp.Error.Message)
		}
		return nil, fmt.Errorf("snapshot failed")
	}
	var snap Snapshot
	if len(resp.Data) > 0 {
		if err := json.Unmarshal(resp.Data, &snap); err != nil {
			return nil, err
		}
	}
	return &snap, nil
}
