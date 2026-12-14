package database

import (
	"context"
	"testing"
	"time"
)

func TestWorkspaceOwnerMustBeMember(t *testing.T) {
	databaseURL := testingDatabaseURL()
	if databaseURL == "" {
		t.Skip("LINKSPAN_TEST_DATABASE_URL is not set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := Open(ctx, databaseURL)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	t.Cleanup(pool.Close)

	var ownerID, memberID, workspaceID string
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()
		if workspaceID != "" {
			_, _ = pool.Exec(cleanupCtx, "DELETE FROM linkspan.workspaces WHERE id = $1", workspaceID)
		}
		if memberID != "" {
			_, _ = pool.Exec(cleanupCtx, "DELETE FROM linkspan.principals WHERE id = $1", memberID)
		}
		if ownerID != "" {
			_, _ = pool.Exec(cleanupCtx, "DELETE FROM linkspan.principals WHERE id = $1", ownerID)
		}
	})
	if err := pool.QueryRow(ctx, `
		INSERT INTO linkspan.principals (id, principal_type, display_name)
		VALUES (gen_random_uuid(), 'human', 'tenancy-test-owner')
		RETURNING id
	`).Scan(&ownerID); err != nil {
		t.Fatalf("create owner principal: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO linkspan.principals (id, principal_type, display_name)
		VALUES (gen_random_uuid(), 'application', 'tenancy-test-member')
		RETURNING id
	`).Scan(&memberID); err != nil {
		t.Fatalf("create member principal: %v", err)
	}


	// The deferred owner-membership constraint permits creation in one transaction,
	// but rejects a workspace that commits without its owner membership.
	incompleteTx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin incomplete workspace transaction: %v", err)
	}
	var incompleteWorkspaceID string
	if err := incompleteTx.QueryRow(ctx, `
		INSERT INTO linkspan.workspaces (
			id, workspace_kind, name, owner_principal_id, created_by_principal_id
		)
		VALUES (gen_random_uuid(), 'personal', 'incomplete-workspace', $1, $1)
		RETURNING id
	`, ownerID).Scan(&incompleteWorkspaceID); err != nil {
		_ = incompleteTx.Rollback(ctx)
		t.Fatalf("insert incomplete workspace: %v", err)
	}
	if err := incompleteTx.Commit(ctx); err == nil {
		t.Fatal("commit without owner membership succeeded, want foreign-key error")
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin workspace transaction: %v", err)
	}
	defer tx.Rollback(ctx)

	if err := tx.QueryRow(ctx, `
		INSERT INTO linkspan.workspaces (
			id, workspace_kind, name, owner_principal_id, created_by_principal_id
		)
		VALUES (gen_random_uuid(), 'personal', 'tenancy-test-workspace', $1, $1)
		RETURNING id
	`, ownerID).Scan(&workspaceID); err != nil {
		t.Fatalf("insert workspace: %v", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO linkspan.workspace_memberships (workspace_id, principal_id, added_by_principal_id)
		VALUES ($1, $2, $2)
	`, workspaceID, ownerID); err != nil {
		t.Fatalf("insert owner membership: %v", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO linkspan.workspace_memberships (workspace_id, principal_id, added_by_principal_id)
		VALUES ($1, $2, $3)
	`, workspaceID, memberID, ownerID); err != nil {
		t.Fatalf("insert member membership: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit workspace transaction: %v", err)
	}

	var membershipCount int
	if err := pool.QueryRow(ctx, `
		SELECT count(*)
		FROM linkspan.workspace_memberships
		WHERE workspace_id = $1
	`, workspaceID).Scan(&membershipCount); err != nil {
		t.Fatalf("count workspace memberships: %v", err)
	}
	if membershipCount != 2 {
		t.Fatalf("workspace membership count = %d, want 2", membershipCount)
	}

	if _, err := pool.Exec(ctx, `
		INSERT INTO linkspan.workspace_memberships (workspace_id, principal_id, added_by_principal_id)
		VALUES ($1, $2, $3)
	`, workspaceID, memberID, ownerID); err == nil {
		t.Fatal("duplicate workspace membership succeeded, want unique-constraint error")
	}
}
