package authorization

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/JJTGG/LINKSPAN/internal/tenancy"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestCapabilityGrantLifecycleAndDenyByDefault(t *testing.T) {
	databaseURL := os.Getenv("LINKSPAN_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("LINKSPAN_TEST_DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open database pool: %v", err)
	}
	t.Cleanup(pool.Close)
	tenancyRepo, repository := tenancy.NewRepository(pool), NewRepository(pool)
	principalIDs := []string{}
	workspaceID := ""
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()
		if workspaceID != "" {
			_, _ = pool.Exec(cleanupCtx, \`DELETE FROM linkspan.workspaces WHERE id = $1\`, workspaceID)
		}
		for _, id := range principalIDs {
			_, _ = pool.Exec(cleanupCtx, \`DELETE FROM linkspan.principals WHERE id = $1\`, id)
		}
	})
	createPrincipal := func(name string) tenancy.Principal {
		t.Helper()
		principal, err := tenancyRepo.CreatePrincipal(ctx, tenancy.CreatePrincipalParams{Type: tenancy.PrincipalHuman, DisplayName: &name})
		if err != nil {
			t.Fatalf("create principal: %v", err)
		}
		principalIDs = append(principalIDs, principal.ID)
		return principal
	}
	owner := createPrincipal("authorization-owner")
	member := createPrincipal("authorization-member")
	grantor := createPrincipal("authorization-grantor")
	outsider := createPrincipal("authorization-outsider")
	workspace, err := tenancyRepo.CreateWorkspace(ctx, tenancy.CreateWorkspaceParams{Kind: tenancy.WorkspaceProject, Name: "authorization-workspace", OwnerPrincipalID: owner.ID, CreatedByPrincipalID: owner.ID})
	if err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	workspaceID = workspace.ID
	if _, err := tenancyRepo.AddMember(ctx, workspace.ID, member.ID, owner.ID); err != nil {
		t.Fatalf("add member: %v", err)
	}
	if _, err := tenancyRepo.AddMember(ctx, workspace.ID, grantor.ID, owner.ID); err != nil {
		t.Fatalf("add grantor member: %v", err)
	}
	resourceID := "repo:org/project"
	decision, err := repository.Authorize(ctx, workspace.ID, member.ID, "repository", &resourceID, "repository.read")
	if err != nil || decision.Allowed || decision.Reason != ReasonNoGrant {
		t.Fatalf("decision without grant = %#v, err %v", decision, err)
	}
	grant, err := repository.GrantCapability(ctx, GrantParams{WorkspaceID: workspace.ID, GranteePrincipalID: member.ID, GrantorPrincipalID: owner.ID, ResourceType: "repository", ResourceID: &resourceID, Capability: "repository.read"})
	if err != nil {
		t.Fatalf("grant capability: %v", err)
	}
	if _, err := repository.GrantCapability(ctx, GrantParams{WorkspaceID: workspace.ID, GranteePrincipalID: member.ID, GrantorPrincipalID: owner.ID, ResourceType: "repository", ResourceID: &resourceID, Capability: "repository.read"}); !errors.Is(err, ErrGrantAlreadyExists) {
		t.Fatalf("duplicate grant error = %v", err)
	}
	decision, err = repository.Authorize(ctx, workspace.ID, member.ID, "repository", &resourceID, "repository.read")
	if err != nil || !decision.Allowed {
		t.Fatalf("matching grant decision = %#v, err %v", decision, err)
	}
	otherResource := "repo:org/other"
	decision, err = repository.Authorize(ctx, workspace.ID, member.ID, "repository", &otherResource, "repository.read")
	if err != nil || decision.Allowed {
		t.Fatalf("different resource decision = %#v, err %v", decision, err)
	}
	decision, err = repository.Authorize(ctx, workspace.ID, outsider.ID, "repository", &resourceID, "repository.read")
	if err != nil || decision.Allowed || decision.Reason != ReasonNotMember {
		t.Fatalf("outsider decision = %#v, err %v", decision, err)
	}
	if err := repository.RevokeCapability(ctx, workspace.ID, grant.ID, owner.ID); err != nil {
		t.Fatalf("revoke grant: %v", err)
	}
	if err := repository.RevokeCapability(ctx, workspace.ID, grant.ID, owner.ID); !errors.Is(err, ErrGrantNotFound) {
		t.Fatalf("revoke twice error = %v", err)
	}
	decision, err = repository.Authorize(ctx, workspace.ID, member.ID, "repository", &resourceID, "repository.read")
	if err != nil || decision.Allowed {
		t.Fatalf("revoked grant decision = %#v, err %v", decision, err)
	}
	if _, err := repository.GrantCapability(ctx, GrantParams{WorkspaceID: workspace.ID, GranteePrincipalID: outsider.ID, GrantorPrincipalID: owner.ID, ResourceType: "repository", Capability: "repository.read"}); !errors.Is(err, ErrNotWorkspaceMember) {
		t.Fatalf("grant to outsider error = %v", err)
	}

	grantorCreatedGrant, err := repository.GrantCapability(ctx, GrantParams{
		WorkspaceID: workspace.ID, GranteePrincipalID: member.ID, GrantorPrincipalID: grantor.ID,
		ResourceType: "repository", Capability: "repository.delete",
	})
	if err != nil {
		t.Fatalf("create grant by removable member: %v", err)
	}
	if err := tenancyRepo.RemoveMember(ctx, workspace.ID, grantor.ID); err != nil {
		t.Fatalf("remove grantor membership while retaining grant history: %v", err)
	}
	if err := repository.RevokeCapability(ctx, workspace.ID, grantorCreatedGrant.ID, owner.ID); err != nil {
		t.Fatalf("revoke grant after grantor membership removal: %v", err)
	}

	workspaceGrant, err := repository.GrantCapability(ctx, GrantParams{
		WorkspaceID: workspace.ID, GranteePrincipalID: member.ID, GrantorPrincipalID: owner.ID,
		ResourceType: "repository", Capability: "repository.list",
	})
	if err != nil {
		t.Fatalf("create resource-wide grant: %v", err)
	}
	if _, err := tenancyRepo.SetWorkspaceStatus(ctx, workspace.ID, tenancy.WorkspaceSuspended); err != nil {
		t.Fatalf("suspend workspace: %v", err)
	}
	decision, err = repository.Authorize(ctx, workspace.ID, member.ID, "repository", &resourceID, "repository.list")
	if err != nil || decision.Allowed || decision.Reason != ReasonWorkspaceInactive {
		t.Fatalf("suspended workspace decision = %#v, err %v", decision, err)
	}
	if err := repository.RevokeCapability(ctx, workspace.ID, workspaceGrant.ID, owner.ID); err != nil {
		t.Fatalf("revoke grant in suspended workspace: %v", err)
	}
}
