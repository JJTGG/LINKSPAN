package tenancy

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/JJTGG/LINKSPAN/internal/database"
)

func TestRepositoryWorkspaceLifecycle(t *testing.T) {
	databaseURL := os.Getenv("LINKSPAN_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("LINKSPAN_TEST_DATABASE_URL is not set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	pool, err := database.Open(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(pool.Close)

	repository := NewRepository(pool)
	var principalIDs []string
	var workspaceID string
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()
		if workspaceID != "" {
			_, _ = pool.Exec(cleanupCtx, "DELETE FROM linkspan.workspaces WHERE id = $1", workspaceID)
		}
		for _, id := range principalIDs {
			_, _ = pool.Exec(cleanupCtx, "DELETE FROM linkspan.principals WHERE id = $1", id)
		}
	})

	createPrincipal := func(kind PrincipalType, name string) Principal {
		t.Helper()
		principal, err := repository.CreatePrincipal(ctx, CreatePrincipalParams{
			Type: kind, DisplayName: &name,
		})
		if err != nil {
			t.Fatalf("create principal: %v", err)
		}
		principalIDs = append(principalIDs, principal.ID)
		return principal
	}

	owner := createPrincipal(PrincipalHuman, "repository-test-owner")
	member := createPrincipal(PrincipalAgent, "repository-test-agent")

	if _, err := repository.CreateWorkspace(ctx, CreateWorkspaceParams{
		Kind: WorkspaceProject, Name: "   ", OwnerPrincipalID: owner.ID,
		CreatedByPrincipalID: owner.ID,
	}); err == nil {
		t.Fatal("empty workspace name succeeded")
	}

	workspace, err := repository.CreateWorkspace(ctx, CreateWorkspaceParams{
		Kind: WorkspaceProject, Name: " repository-test-project ",
		OwnerPrincipalID: owner.ID, CreatedByPrincipalID: owner.ID,
	})
	if err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	workspaceID = workspace.ID
	if workspace.Name != "repository-test-project" {
		t.Fatalf("workspace name = %q, want trimmed name", workspace.Name)
	}

	loadedWorkspace, err := repository.GetWorkspace(ctx, workspace.ID)
	if err != nil {
		t.Fatalf("get workspace: %v", err)
	}
	if loadedWorkspace.OwnerPrincipalID != owner.ID {
		t.Fatalf("workspace owner = %q, want %q", loadedWorkspace.OwnerPrincipalID, owner.ID)
	}

	loadedOwner, err := repository.GetPrincipal(ctx, owner.ID)
	if err != nil {
		t.Fatalf("get principal: %v", err)
	}
	if loadedOwner.Type != PrincipalHuman || loadedOwner.Status != PrincipalActive {
		t.Fatalf("loaded principal = %#v, want active human", loadedOwner)
	}

	if _, err := repository.AddMember(ctx, workspace.ID, member.ID, owner.ID); err != nil {
		t.Fatalf("add member: %v", err)
	}

	members, err := repository.ListMembers(ctx, workspace.ID)
	if err != nil {
		t.Fatalf("list members: %v", err)
	}
	if len(members) != 2 {
		t.Fatalf("membership count = %d, want 2", len(members))
	}

	if err := repository.RemoveMember(ctx, workspace.ID, owner.ID); !errors.Is(err, ErrOwnerMembershipProtected) {
		t.Fatalf("remove owner membership error = %v, want %v", err, ErrOwnerMembershipProtected)
	}
	if err := repository.RemoveMember(ctx, workspace.ID, member.ID); err != nil {
		t.Fatalf("remove member: %v", err)
	}
	if err := repository.RemoveMember(ctx, workspace.ID, member.ID); !errors.Is(err, ErrMembershipNotFound) {
		t.Fatalf("remove absent member error = %v, want %v", err, ErrMembershipNotFound)
	}

	members, err = repository.ListMembers(ctx, workspace.ID)
	if err != nil {
		t.Fatalf("list members after removal: %v", err)
	}
	if len(members) != 1 || members[0].PrincipalID != owner.ID {
		t.Fatalf("remaining memberships = %#v, want owner only", members)
	}

	if updated, err := repository.SetPrincipalStatus(ctx, member.ID, PrincipalSuspended); err != nil {
		t.Fatalf("suspend principal: %v", err)
	} else if updated.Status != PrincipalSuspended {
		t.Fatalf("principal status = %q, want suspended", updated.Status)
	}
	if _, err := repository.SetPrincipalStatus(ctx, member.ID, PrincipalStatus("unknown")); !errors.Is(err, ErrInvalidPrincipalStatus) {
		t.Fatalf("invalid principal status error = %v, want %v", err, ErrInvalidPrincipalStatus)
	}
	if _, err := repository.SetPrincipalStatus(ctx, "00000000-0000-0000-0000-000000000000", PrincipalActive); !errors.Is(err, ErrPrincipalNotFound) {
		t.Fatalf("missing principal error = %v, want %v", err, ErrPrincipalNotFound)
	}
	if _, err := repository.CreateWorkspace(ctx, CreateWorkspaceParams{
		Kind: WorkspaceProject, Name: "inactive-owner-project",
		OwnerPrincipalID: member.ID, CreatedByPrincipalID: member.ID,
	}); !errors.Is(err, ErrPrincipalInactive) {
		t.Fatalf("create workspace with suspended principal error = %v, want %v", err, ErrPrincipalInactive)
	}
	if _, err := repository.AddMember(ctx, workspace.ID, member.ID, owner.ID); !errors.Is(err, ErrPrincipalInactive) {
		t.Fatalf("add suspended principal error = %v, want %v", err, ErrPrincipalInactive)
	}
	if updated, err := repository.SetWorkspaceStatus(ctx, workspace.ID, WorkspaceArchived); err != nil {
		t.Fatalf("archive workspace: %v", err)
	} else if updated.Status != WorkspaceArchived {
		t.Fatalf("workspace status = %q, want archived", updated.Status)
	}
	if _, err := repository.SetWorkspaceStatus(ctx, workspace.ID, WorkspaceStatus("unknown")); !errors.Is(err, ErrInvalidWorkspaceStatus) {
		t.Fatalf("invalid workspace status error = %v, want %v", err, ErrInvalidWorkspaceStatus)
	}
	if _, err := repository.SetWorkspaceStatus(ctx, "00000000-0000-0000-0000-000000000000", WorkspaceActive); !errors.Is(err, ErrWorkspaceNotFound) {
		t.Fatalf("missing workspace error = %v, want %v", err, ErrWorkspaceNotFound)
	}
	if _, err := repository.AddMember(ctx, workspace.ID, owner.ID, owner.ID); !errors.Is(err, ErrWorkspaceInactive) {
		t.Fatalf("add member to archived workspace error = %v, want %v", err, ErrWorkspaceInactive)
	}

}
