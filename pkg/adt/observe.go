package adt

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// --- Process observation orchestrator ---
//
// ObserveProcess drives one FM/BAPI call under trace, then correlates the call tree, the
// customizing/config reads, and the before/after field-level data changes into a readable
// ProcessObservation. A pluggable "lens" adds domain findings (first lens: partner
// determination / ship-to).

// FieldChangeKind classifies a data change.
type FieldChangeKind string

const (
	ChangeModified FieldChangeKind = "changed"
	ChangeAdded    FieldChangeKind = "added"
	ChangeRemoved  FieldChangeKind = "removed"
)

// FieldChange is a single per-field before->after difference.
type FieldChange struct {
	Entity string          `json:"entity"`
	Kind   FieldChangeKind `json:"kind"`
	Row    int             `json:"row,omitempty"` // -1 for structures
	Field  string          `json:"field"`
	Old    string          `json:"old,omitempty"`
	New    string          `json:"new,omitempty"`
}

// ObserveRequest configures a process observation.
type ObserveRequest struct {
	Function            string         `json:"function"`
	Params              map[string]any `json:"params,omitempty"`
	Watch               []WatchTarget  `json:"watch,omitempty"`
	Simulate            bool           `json:"simulate"`
	Commit              bool           `json:"commit"`
	SQL                 bool           `json:"sql"`
	ABAP                bool           `json:"abap"`
	Lens                string         `json:"lens,omitempty"`                // "auto" (default), "partner", "none"
	ConfigTablePrefixes []string       `json:"configTablePrefixes,omitempty"` // classify config reads
}

// ProcessObservation is the correlated result of an observed process.
type ProcessObservation struct {
	Function    string              `json:"function"`
	Simulated   bool                `json:"simulated"`
	Subrc       int                 `json:"subrc"`
	CallTree    []TraceCallTreeNode `json:"callTree,omitempty"`
	ConfigReads []DBAccess          `json:"configReads,omitempty"`
	DBAccesses  []DBAccess          `json:"dbAccesses,omitempty"`
	DataChanges []FieldChange       `json:"dataChanges,omitempty"`
	Exports     map[string]any      `json:"exports,omitempty"`
	Tables      map[string]any      `json:"tables,omitempty"`
	Lens        string              `json:"lens,omitempty"`
	Findings    []string            `json:"findings,omitempty"`
	Narrative   string              `json:"narrative,omitempty"`
	Notes       []string            `json:"notes,omitempty"`
}

// defaultConfigPrefixes are common ABAP customizing/config table name prefixes.
var defaultConfigPrefixes = []string{"T", "TVAP", "TVAK", "TPAER", "TPAR", "V_", "TVKO", "TVTA"}

// ObserveProcess runs one traced call and correlates the results into a ProcessObservation.
func ObserveProcess(ctx context.Context, ws *DebugWebSocketClient, req ObserveRequest) (*ProcessObservation, error) {
	if ws == nil {
		return nil, fmt.Errorf("websocket client is nil")
	}
	// Default to a broad-but-safe capture.
	traced, err := ws.CallTraced(ctx, CallTracedRequest{
		Function: req.Function,
		Params:   req.Params,
		Watch:    req.Watch,
		SQL:      req.SQL || true, // SQL trace is the robust core; always on
		ABAP:     req.ABAP,
		Simulate: req.Simulate,
		Commit:   req.Commit,
	})
	if err != nil {
		return nil, err
	}

	obs := &ProcessObservation{
		Function:   traced.Function,
		Simulated:  traced.Simulated,
		Subrc:      traced.Subrc,
		CallTree:   traced.CallTree,
		DBAccesses: traced.DBAccesses,
		Exports:    traced.Exports,
		Tables:     traced.Tables,
	}
	if traced.CallTreeError != "" {
		obs.Notes = append(obs.Notes, "ABAP call-tree capture was best-effort: "+traced.CallTreeError)
	}

	prefixes := req.ConfigTablePrefixes
	if len(prefixes) == 0 {
		prefixes = defaultConfigPrefixes
	}
	obs.ConfigReads = classifyConfigReads(traced.DBAccesses, prefixes)
	obs.DataChanges = SnapshotDiff(traced.Before, traced.After)

	applyLens(req, obs)
	obs.Narrative = buildNarrative(obs)
	return obs, nil
}

// classifyConfigReads returns the SELECT accesses whose table matches a config prefix.
func classifyConfigReads(accesses []DBAccess, prefixes []string) []DBAccess {
	var out []DBAccess
	for _, a := range accesses {
		if !strings.EqualFold(a.Operation, "SELECT") {
			continue
		}
		up := strings.ToUpper(a.Table)
		for _, p := range prefixes {
			if strings.HasPrefix(up, strings.ToUpper(p)) {
				out = append(out, a)
				break
			}
		}
	}
	return out
}

// SnapshotDiff computes per-field before->after changes between two snapshots.
// It is a pure function (no I/O) so it is unit-testable without a system.
func SnapshotDiff(before, after *Snapshot) []FieldChange {
	var changes []FieldChange
	if before == nil {
		before = &Snapshot{}
	}
	if after == nil {
		after = &Snapshot{}
	}

	beforeByName := map[string]SnapshotEntity{}
	for _, e := range before.Entities {
		beforeByName[strings.ToUpper(e.Name)] = e
	}
	afterByName := map[string]SnapshotEntity{}
	for _, e := range after.Entities {
		afterByName[strings.ToUpper(e.Name)] = e
	}

	// Union of entity names, sorted for stable output.
	names := map[string]bool{}
	for n := range beforeByName {
		names[n] = true
	}
	for n := range afterByName {
		names[n] = true
	}
	sorted := make([]string, 0, len(names))
	for n := range names {
		sorted = append(sorted, n)
	}
	sort.Strings(sorted)

	for _, name := range sorted {
		b, hasB := beforeByName[name]
		a, hasA := afterByName[name]
		switch {
		case hasB && hasA:
			changes = append(changes, diffEntity(name, b, a)...)
		case hasA:
			changes = append(changes, diffEntity(name, SnapshotEntity{Kind: a.Kind, Name: a.Name}, a)...)
		case hasB:
			changes = append(changes, diffEntity(name, b, SnapshotEntity{Kind: b.Kind, Name: b.Name})...)
		}
	}
	return changes
}

func diffEntity(name string, b, a SnapshotEntity) []FieldChange {
	if b.Kind == WatchTable || a.Kind == WatchTable {
		return diffRows(name, b.Rows, a.Rows)
	}
	return diffFields(name, -1, b.Fields, a.Fields)
}

func diffFields(entity string, row int, before, after map[string]string) []FieldChange {
	var changes []FieldChange
	fields := map[string]bool{}
	for f := range before {
		fields[f] = true
	}
	for f := range after {
		fields[f] = true
	}
	sorted := make([]string, 0, len(fields))
	for f := range fields {
		sorted = append(sorted, f)
	}
	sort.Strings(sorted)
	for _, f := range sorted {
		bv, hasB := before[f]
		av, hasA := after[f]
		if bv == av {
			continue
		}
		kind := ChangeModified
		if !hasB {
			kind = ChangeAdded
		} else if !hasA {
			kind = ChangeRemoved
		}
		changes = append(changes, FieldChange{Entity: entity, Kind: kind, Row: row, Field: f, Old: bv, New: av})
	}
	return changes
}

func diffRows(entity string, before, after []map[string]string) []FieldChange {
	var changes []FieldChange
	max := len(before)
	if len(after) > max {
		max = len(after)
	}
	for i := 0; i < max; i++ {
		switch {
		case i < len(before) && i < len(after):
			changes = append(changes, diffFields(entity, i, before[i], after[i])...)
		case i < len(after):
			changes = append(changes, diffFields(entity, i, nil, after[i])...)
		default:
			changes = append(changes, diffFields(entity, i, before[i], nil)...)
		}
	}
	return changes
}

// --- Lenses ---

// partnerTables are the customizing/master tables that drive SD partner determination.
var partnerTables = map[string]bool{
	"TPAER": true, "TPAR": true, "TVAP": true, "TVAK": true,
	"KNVP": true, "KNVV": true, "VBPA": true, "TPAKD": true,
}

// partnerFunctionLabels maps common SD partner functions to labels.
var partnerFunctionLabels = map[string]string{
	"AG": "sold-to", "WE": "ship-to", "RE": "bill-to", "RG": "payer", "SP": "forwarding agent",
}

func applyLens(req ObserveRequest, obs *ProcessObservation) {
	lens := strings.ToLower(strings.TrimSpace(req.Lens))
	if lens == "none" {
		return
	}
	if lens == "" || lens == "auto" {
		if looksLikePartnerDetermination(obs) {
			lens = "partner"
		}
	}
	switch lens {
	case "partner":
		obs.Lens = "partner-determination"
		obs.Findings = append(obs.Findings, partnerFindings(obs)...)
	}
}

func looksLikePartnerDetermination(obs *ProcessObservation) bool {
	if strings.Contains(strings.ToUpper(obs.Function), "SALESORDER") ||
		strings.Contains(strings.ToUpper(obs.Function), "SALES_ORDER") {
		return true
	}
	for _, a := range obs.DBAccesses {
		if partnerTables[strings.ToUpper(a.Table)] {
			return true
		}
	}
	return false
}

func partnerFindings(obs *ProcessObservation) []string {
	var findings []string
	// Which partner-determination config tables were read.
	var hit []string
	for _, a := range obs.ConfigReads {
		if partnerTables[strings.ToUpper(a.Table)] {
			hit = append(hit, strings.ToUpper(a.Table))
		}
	}
	for _, a := range obs.DBAccesses {
		up := strings.ToUpper(a.Table)
		if partnerTables[up] && !strSliceContains(hit, up) {
			hit = append(hit, up)
		}
	}
	if len(hit) > 0 {
		findings = append(findings, "Partner determination touched: "+strings.Join(dedupStrings(hit), ", "))
	}
	// Partner-function field changes (e.g. XVBPA / VBPA PARVW/KUNNR).
	for _, ch := range obs.DataChanges {
		up := strings.ToUpper(ch.Field)
		if up == "PARVW" {
			label := partnerFunctionLabels[strings.ToUpper(ch.New)]
			if label == "" {
				label = "partner function"
			}
			findings = append(findings, fmt.Sprintf("Partner role %s (%s) set on %s", ch.New, label, ch.Entity))
		}
		if up == "KUNNR" && ch.New != "" {
			findings = append(findings, fmt.Sprintf("Partner number %s assigned on %s (row %d)", ch.New, ch.Entity, ch.Row))
		}
	}
	if len(findings) == 0 {
		findings = append(findings, "No partner-determination signals detected in this run (enable SQL trace + add XVBPA/VBPA to watch list).")
	}
	return findings
}

func buildNarrative(obs *ProcessObservation) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s executed (subrc=%d", obs.Function, obs.Subrc)
	if obs.Simulated {
		b.WriteString(", simulated")
	}
	b.WriteString("). ")
	if len(obs.ConfigReads) > 0 {
		fmt.Fprintf(&b, "%d customizing/config read(s); ", len(obs.ConfigReads))
	}
	if len(obs.DataChanges) > 0 {
		fmt.Fprintf(&b, "%d field change(s). ", len(obs.DataChanges))
	}
	for _, f := range obs.Findings {
		b.WriteString(f)
		b.WriteString(". ")
	}
	return strings.TrimSpace(b.String())
}

// Text renders a human-readable observation report.
func (o *ProcessObservation) Text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Process Observation: %s\n", o.Function)
	fmt.Fprintf(&b, "%s\n\n", strings.Repeat("=", 40))
	fmt.Fprintf(&b, "Result: subrc=%d simulated=%v\n", o.Subrc, o.Simulated)
	if o.Lens != "" {
		fmt.Fprintf(&b, "Lens: %s\n", o.Lens)
	}
	if o.Narrative != "" {
		fmt.Fprintf(&b, "\n%s\n", o.Narrative)
	}
	if len(o.Findings) > 0 {
		b.WriteString("\nFindings:\n")
		for _, f := range o.Findings {
			fmt.Fprintf(&b, "  - %s\n", f)
		}
	}
	if len(o.ConfigReads) > 0 {
		b.WriteString("\nConfig / customizing reads:\n")
		for _, a := range o.ConfigReads {
			fmt.Fprintf(&b, "  - %s %s (%d rows)\n", a.Operation, a.Table, a.Records)
		}
	}
	if len(o.DataChanges) > 0 {
		b.WriteString("\nField changes:\n")
		for _, ch := range o.DataChanges {
			fmt.Fprintf(&b, "  - %s.%s: %q -> %q\n", ch.Entity, ch.Field, ch.Old, ch.New)
		}
	}
	if len(o.CallTree) > 0 {
		b.WriteString("\nCall tree:\n")
		for _, n := range o.CallTree {
			writeCallTree(&b, n, 1)
		}
	}
	for _, note := range o.Notes {
		fmt.Fprintf(&b, "\nNote: %s\n", note)
	}
	return b.String()
}

func writeCallTree(b *strings.Builder, n TraceCallTreeNode, depth int) {
	fmt.Fprintf(b, "%s%s %s (%s)\n", strings.Repeat("  ", depth), n.Type, n.Name, n.Program)
	for _, c := range n.Children {
		writeCallTree(b, c, depth+1)
	}
}

// Mermaid renders the call tree as a mermaid flowchart.
func (o *ProcessObservation) Mermaid() string {
	var b strings.Builder
	b.WriteString("flowchart TD\n")
	root := fmt.Sprintf("n0[\"%s\"]\n", o.Function)
	b.WriteString("    " + root)
	counter := 0
	for _, n := range o.CallTree {
		writeMermaidNode(&b, "n0", n, &counter)
	}
	return b.String()
}

func writeMermaidNode(b *strings.Builder, parent string, n TraceCallTreeNode, counter *int) {
	*counter++
	id := fmt.Sprintf("n%d", *counter)
	label := n.Name
	if label == "" {
		label = n.Program
	}
	fmt.Fprintf(b, "    %s --> %s[\"%s %s\"]\n", parent, id, n.Type, label)
	for _, c := range n.Children {
		writeMermaidNode(b, id, c, counter)
	}
}

// JSON renders the observation as indented JSON.
func (o *ProcessObservation) JSON() (string, error) {
	data, err := json.MarshalIndent(o, "", "  ")
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func strSliceContains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

func dedupStrings(s []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, x := range s {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}
