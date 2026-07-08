//go:build integration

package adt

import (
	"context"
	"os"
	"testing"
	"time"
)

// TestPFCGReadRoleIntegration exercises the pfcg domain against a live ZADT_VSP system.
// Run with: go test -tags=integration ./pkg/adt/ -run PFCGReadRole
// Requires SAP_URL, SAP_USER, SAP_PASSWORD (and optionally SAP_CLIENT, VSP_TEST_ROLE).
func TestPFCGReadRoleIntegration(t *testing.T) {
	url := os.Getenv("SAP_URL")
	user := os.Getenv("SAP_USER")
	pass := os.Getenv("SAP_PASSWORD")
	if url == "" || user == "" || pass == "" {
		t.Skip("SAP_URL/SAP_USER/SAP_PASSWORD not set; skipping integration test")
	}
	client := os.Getenv("SAP_CLIENT")
	if client == "" {
		client = "001"
	}
	role := os.Getenv("VSP_TEST_ROLE")
	if role == "" {
		role = "SAP_ALL_DISPLAY" // read-only lookup of a commonly present role
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	ws := NewDebugWebSocketClient(url, client, user, pass, os.Getenv("SAP_INSECURE") == "true")
	if err := ws.Connect(ctx); err != nil {
		t.Fatalf("connect ZADT_VSP: %v", err)
	}
	defer ws.Close()

	st, err := ws.ReadRole(ctx, role)
	if err != nil {
		t.Fatalf("ReadRole(%s): %v", role, err)
	}
	t.Logf("role %s exists=%v type=%s transactions=%d", st.Name, st.Exists, st.Type, len(st.Transactions))
}
