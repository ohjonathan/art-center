package adt

import "testing"

func TestStructToParamsNested(t *testing.T) {
	spec := RoleSpec{
		Name:        "ZDEMO_ROLE",
		Description: "demo",
		Type:        RoleSingle,
		Transactions: []RoleMenuTx{
			{TCode: "VA01"},
			{TCode: "VA02"},
		},
		FioriApps: []RoleFioriApp{
			{AppType: FioriCatalog, AppID: "ZDEMO_BC", RequiredServices: []string{"API_X"}},
		},
	}
	m, err := structToParams(spec)
	if err != nil {
		t.Fatalf("structToParams error: %v", err)
	}
	if m["name"] != "ZDEMO_ROLE" {
		t.Errorf("expected name ZDEMO_ROLE, got %v", m["name"])
	}
	txs, ok := m["transactions"].([]any)
	if !ok || len(txs) != 2 {
		t.Fatalf("expected 2 transactions as array, got %T %v", m["transactions"], m["transactions"])
	}
	first, ok := txs[0].(map[string]any)
	if !ok || first["tcode"] != "VA01" {
		t.Errorf("expected first tcode VA01, got %v", txs[0])
	}
}

func TestCallTracedRequestParams(t *testing.T) {
	req := CallTracedRequest{
		Function: "BAPI_TEST",
		Params:   map[string]any{"IV_X": "1"},
		Watch:    []WatchTarget{{Kind: WatchTable, Name: "VBPA"}},
		SQL:      true,
		Simulate: true,
	}
	m, err := structToParams(req)
	if err != nil {
		t.Fatalf("structToParams error: %v", err)
	}
	if m["function"] != "BAPI_TEST" {
		t.Errorf("function not serialized: %v", m["function"])
	}
	if m["simulate"] != true {
		t.Errorf("simulate not serialized: %v", m["simulate"])
	}
}
