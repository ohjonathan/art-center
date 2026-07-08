package adt

import (
	"strings"
	"testing"
)

func TestSnapshotDiffStructures(t *testing.T) {
	before := &Snapshot{Entities: []SnapshotEntity{
		{Kind: WatchStructure, Name: "XVBPA", Fields: map[string]string{"PARVW": "", "KUNNR": ""}},
	}}
	after := &Snapshot{Entities: []SnapshotEntity{
		{Kind: WatchStructure, Name: "XVBPA", Fields: map[string]string{"PARVW": "WE", "KUNNR": "0000012345"}},
	}}

	changes := SnapshotDiff(before, after)
	if len(changes) != 2 {
		t.Fatalf("expected 2 field changes, got %d: %+v", len(changes), changes)
	}
	var sawPARVW bool
	for _, c := range changes {
		if c.Field == "PARVW" {
			sawPARVW = true
			if c.New != "WE" || c.Kind != ChangeModified {
				t.Errorf("PARVW change wrong: %+v", c)
			}
		}
	}
	if !sawPARVW {
		t.Errorf("expected a PARVW change; got %+v", changes)
	}
}

func TestSnapshotDiffTablesRowAdded(t *testing.T) {
	before := &Snapshot{Entities: []SnapshotEntity{
		{Kind: WatchTable, Name: "VBPA", Rows: []map[string]string{{"POSNR": "0", "PARVW": "AG"}}},
	}}
	after := &Snapshot{Entities: []SnapshotEntity{
		{Kind: WatchTable, Name: "VBPA", Rows: []map[string]string{
			{"POSNR": "0", "PARVW": "AG"},
			{"POSNR": "0", "PARVW": "WE"},
		}},
	}}

	changes := SnapshotDiff(before, after)
	var added int
	for _, c := range changes {
		if c.Kind == ChangeAdded && c.Row == 1 {
			added++
		}
	}
	if added == 0 {
		t.Fatalf("expected added-row field changes for row 1, got %+v", changes)
	}
}

func TestObservationTextAndMermaid(t *testing.T) {
	obs := &ProcessObservation{
		Function:  "BAPI_SALESORDER_CREATEFROMDAT2",
		Simulated: true,
		ConfigReads: []DBAccess{
			{Table: "TVAP", Operation: "SELECT", Records: 1},
		},
		DataChanges: []FieldChange{
			{Entity: "XVBPA", Field: "PARVW", Old: "", New: "WE", Kind: ChangeModified},
		},
		CallTree: []TraceCallTreeNode{
			{Type: "FORM", Name: "XVBPA_BEARBEITEN", Program: "SAPMV45A"},
		},
		Findings: []string{"Ship-to (WE) set on XVBPA"},
	}
	text := obs.Text()
	if !strings.Contains(text, "BAPI_SALESORDER_CREATEFROMDAT2") || !strings.Contains(text, "TVAP") {
		t.Errorf("text report missing expected content:\n%s", text)
	}
	if !strings.Contains(text, "XVBPA_BEARBEITEN") {
		t.Errorf("text report missing call tree:\n%s", text)
	}
	mmd := obs.Mermaid()
	if !strings.HasPrefix(mmd, "flowchart TD") || !strings.Contains(mmd, "XVBPA_BEARBEITEN") {
		t.Errorf("mermaid output unexpected:\n%s", mmd)
	}
	if _, err := obs.JSON(); err != nil {
		t.Errorf("JSON() error: %v", err)
	}
}

func TestClassifyConfigReads(t *testing.T) {
	acc := []DBAccess{
		{Table: "TVAP", Operation: "SELECT"},
		{Table: "MARA", Operation: "SELECT"}, // not a config prefix in defaults? starts with M -> excluded
		{Table: "VBAK", Operation: "INSERT"}, // not SELECT
	}
	reads := classifyConfigReads(acc, defaultConfigPrefixes)
	if len(reads) != 1 || reads[0].Table != "TVAP" {
		t.Fatalf("expected only TVAP classified as config read, got %+v", reads)
	}
}
