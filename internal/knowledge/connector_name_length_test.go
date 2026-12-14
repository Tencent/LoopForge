package knowledge

import (
	"context"
	"strings"
	"testing"
)

// knowledge_connectors.name is varchar(128). A longer name used to reach
// MySQL and surface a raw "Data too long for column 'name'" error; both the
// create and the update path must reject it with a localized message first.
func TestConnectorNameRejectsOverlongNames(t *testing.T) {
	allowConnectorTestOrigins(t, "http://127.0.0.1:1")
	svc := NewService(newMemoryConnectorStore(), func() string { return "conn_name" })
	ctx := context.Background()
	long := strings.Repeat("名", 129)

	if _, err := svc.CreateConnector(ctx, 1, ConnectorInput{
		Name: long, Type: "mcp", Endpoint: "http://127.0.0.1:1/mcp",
	}); err == nil {
		t.Fatal("CreateConnector accepted a name longer than the column")
	}

	conn, err := svc.CreateConnector(ctx, 1, ConnectorInput{
		Name: "合规名称", Type: "mcp", Endpoint: "http://127.0.0.1:1/mcp",
	})
	if err != nil {
		t.Fatalf("CreateConnector: %v", err)
	}
	if _, err := svc.UpdateConnector(ctx, 1, conn.ID, ConnectorInput{Name: long}); err == nil {
		t.Fatal("UpdateConnector accepted a name longer than the column")
	}
	kept, ok := svc.store.GetKnowledgeConnector(1, conn.ID)
	if !ok || kept.Name != "合规名称" {
		t.Fatalf("rejected update must not change the stored name: %+v", kept)
	}

	// Exactly the column width still works, and multi-byte names are counted
	// by character rather than byte.
	atLimit := strings.Repeat("名", 128)
	updated, err := svc.UpdateConnector(ctx, 1, conn.ID, ConnectorInput{Name: atLimit})
	if err != nil {
		t.Fatalf("UpdateConnector at the column width: %v", err)
	}
	if updated.Name != atLimit {
		t.Fatalf("name = %q, want the %d-character name", updated.Name, 128)
	}
}
