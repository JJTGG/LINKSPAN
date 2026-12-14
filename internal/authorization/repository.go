package authorization

import (
    "context"
    "errors"
    "fmt"
    "strings"
    "time"

    "github.com/jackc/pgx/v5"
    "github.com/jackc/pgx/v5/pgconn"
    "github.com/jackc/pgx/v5/pgxpool"
)

var (
    ErrInvalidGrant = errors.New("invalid capability grant")
    ErrGrantNotFound = errors.New("active capability grant not found")
    ErrGrantAlreadyExists = errors.New("active capability grant already exists")
    ErrWorkspaceNotFound = errors.New("workspace not found")
    ErrPrincipalNotFound = errors.New("principal not found")
    ErrNotWorkspaceMember = errors.New("principal is not a workspace member")
    ErrWorkspaceInactive = errors.New("workspace is not active")
    ErrPrincipalInactive = errors.New("principal is not active")
)

type Grant struct {
    ID string
    WorkspaceID string
    GranteePrincipalID string
    GrantorPrincipalID string
    ResourceType string
    ResourceID *string
    Capability string
    CreatedAt time.Time
    RevokedAt *time.Time
    RevokedByPrincipalID *string
}

type GrantParams struct {
    WorkspaceID string
    GranteePrincipalID string
    GrantorPrincipalID string
    ResourceType string
    ResourceID *string
    Capability string
}

type Decision struct {
    Allowed bool
    Reason string
}

const (
    ReasonAllowed = "allowed"
    ReasonPrincipalInactive = "principal_inactive"
    ReasonWorkspaceInactive = "workspace_inactive"
    ReasonNotMember = "not_workspace_member"
    ReasonNoGrant = "no_matching_grant"
)

type Repository struct { pool *pgxpool.Pool }

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

// GrantCapability persists an explicit grant. The caller must authorize grant administration.
func (r *Repository) GrantCapability(ctx context.Context, params GrantParams) (Grant, error) {
    params.ResourceType = strings.TrimSpace(params.ResourceType)
    params.Capability = strings.TrimSpace(params.Capability)
    if params.WorkspaceID == "" || params.GranteePrincipalID == "" || params.GrantorPrincipalID == "" || params.ResourceType == "" || params.Capability == "" {
        return Grant{}, ErrInvalidGrant
    }
    if params.ResourceID != nil {
        value := strings.TrimSpace(*params.ResourceID)
        if value == "" { return Grant{}, ErrInvalidGrant }
        params.ResourceID = &value
    }
    tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
    if err != nil { return Grant{}, fmt.Errorf("begin grant transaction: %w", err) }
    defer func() { _ = tx.Rollback(context.Background()) }()
    var workspaceStatus string
    if err := tx.QueryRow(ctx, `SELECT workspace_status FROM linkspan.workspaces WHERE id = $1 FOR SHARE`, params.WorkspaceID).Scan(&workspaceStatus); err != nil {
        if errors.Is(err, pgx.ErrNoRows) { return Grant{}, ErrWorkspaceNotFound }
        return Grant{}, fmt.Errorf("read grant workspace: %w", err)
    }
    if workspaceStatus != "active" { return Grant{}, ErrWorkspaceInactive }
    for _, principalID := range uniquePrincipalIDs(params.GranteePrincipalID, params.GrantorPrincipalID) {
        var status string
        if err := tx.QueryRow(ctx, `SELECT principal_status FROM linkspan.principals WHERE id = $1 FOR SHARE`, principalID).Scan(&status); err != nil {
            if errors.Is(err, pgx.ErrNoRows) { return Grant{}, ErrPrincipalNotFound }
            return Grant{}, fmt.Errorf("read grant principal: %w", err)
        }
        if status != "active" { return Grant{}, ErrPrincipalInactive }
        var member bool
        if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM linkspan.workspace_memberships WHERE workspace_id = $1 AND principal_id = $2)`, params.WorkspaceID, principalID).Scan(&member); err != nil {
            return Grant{}, fmt.Errorf("check grant membership: %w", err)
        }
        if !member { return Grant{}, ErrNotWorkspaceMember }
    }
    var grant Grant
    err = tx.QueryRow(ctx, `
        INSERT INTO linkspan.capability_grants (id, workspace_id, grantee_principal_id, grantor_principal_id, resource_type, resource_id, capability)
        VALUES (gen_random_uuid(), $1, $2, $3, $4, $5, $6)
        RETURNING id, workspace_id, grantee_principal_id, grantor_principal_id, resource_type, resource_id, capability, created_at, revoked_at, revoked_by_principal_id
    `, params.WorkspaceID, params.GranteePrincipalID, params.GrantorPrincipalID, params.ResourceType, params.ResourceID, params.Capability).Scan(
        &grant.ID, &grant.WorkspaceID, &grant.GranteePrincipalID, &grant.GrantorPrincipalID, &grant.ResourceType, &grant.ResourceID, &grant.Capability, &grant.CreatedAt, &grant.RevokedAt, &grant.RevokedByPrincipalID,
    )
    if err != nil {
        var pgErr *pgconn.PgError
        if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "capability_grants_active_unique_idx" { return Grant{}, ErrGrantAlreadyExists }
        return Grant{}, fmt.Errorf("insert capability grant: %w", err)
    }
    if err := tx.Commit(ctx); err != nil { return Grant{}, fmt.Errorf("commit capability grant: %w", err) }
    return grant, nil
}

// RevokeCapability records revocation and retains the grant history.
func (r *Repository) RevokeCapability(ctx context.Context, workspaceID, grantID, revokedByPrincipalID string) error {
    if workspaceID == "" || grantID == "" || revokedByPrincipalID == "" { return ErrInvalidGrant }
    tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
    if err != nil { return fmt.Errorf("begin revocation transaction: %w", err) }
    defer func() { _ = tx.Rollback(context.Background()) }()
    var workspaceStatus string
    if err := tx.QueryRow(ctx, `SELECT workspace_status FROM linkspan.workspaces WHERE id = $1 FOR SHARE`, workspaceID).Scan(&workspaceStatus); err != nil {
        if errors.Is(err, pgx.ErrNoRows) { return ErrWorkspaceNotFound }
        return fmt.Errorf("read revocation workspace: %w", err)
    }
    if workspaceStatus != "active" { return ErrWorkspaceInactive }
    var principalStatus string
    if err := tx.QueryRow(ctx, `SELECT principal_status FROM linkspan.principals WHERE id = $1 FOR SHARE`, revokedByPrincipalID).Scan(&principalStatus); err != nil {
        if errors.Is(err, pgx.ErrNoRows) { return ErrPrincipalNotFound }
        return fmt.Errorf("read revoking principal: %w", err)
    }
    if principalStatus != "active" { return ErrPrincipalInactive }
    var member bool
    if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM linkspan.workspace_memberships WHERE workspace_id = $1 AND principal_id = $2)`, workspaceID, revokedByPrincipalID).Scan(&member); err != nil {
        return fmt.Errorf("check revoker membership: %w", err)
    }
    if !member { return ErrNotWorkspaceMember }
    result, err := tx.Exec(ctx, `UPDATE linkspan.capability_grants SET revoked_at = now(), revoked_by_principal_id = $3 WHERE workspace_id = $1 AND id = $2 AND revoked_at IS NULL`, workspaceID, grantID, revokedByPrincipalID)
    if err != nil { return fmt.Errorf("revoke capability grant: %w", err) }
    if result.RowsAffected() == 0 { return ErrGrantNotFound }
    if err := tx.Commit(ctx); err != nil { return fmt.Errorf("commit revocation: %w", err) }
    return nil
}

// Authorize denies by default. A resource-wide grant has a NULL resource_id.
func (r *Repository) Authorize(ctx context.Context, workspaceID, principalID, resourceType string, resourceID *string, capability string) (Decision, error) {
    resourceType, capability = strings.TrimSpace(resourceType), strings.TrimSpace(capability)
    if workspaceID == "" || principalID == "" || resourceType == "" || capability == "" { return Decision{}, ErrInvalidGrant }
    if resourceID != nil { value := strings.TrimSpace(*resourceID); if value == "" { return Decision{}, ErrInvalidGrant }; resourceID = &value }
    var principalStatus, workspaceStatus string
    var member, granted bool
    err := r.pool.QueryRow(ctx, `
        SELECT p.principal_status, w.workspace_status,
          EXISTS (SELECT 1 FROM linkspan.workspace_memberships m WHERE m.workspace_id = w.id AND m.principal_id = p.id),
          EXISTS (SELECT 1 FROM linkspan.capability_grants g WHERE g.workspace_id = w.id AND g.grantee_principal_id = p.id
            AND g.resource_type = $3 AND (g.resource_id IS NULL OR g.resource_id IS NOT DISTINCT FROM $4)
            AND g.capability = $5 AND g.revoked_at IS NULL)
        FROM linkspan.principals p CROSS JOIN linkspan.workspaces w WHERE p.id = $1 AND w.id = $2
    `, principalID, workspaceID, resourceType, resourceID, capability).Scan(&principalStatus, &workspaceStatus, &member, &granted)
    if err != nil {
        if errors.Is(err, pgx.ErrNoRows) { return Decision{Reason: ReasonNoGrant}, nil }
        return Decision{}, fmt.Errorf("evaluate capability authorization: %w", err)
    }
    switch {
    case principalStatus != "active": return Decision{Reason: ReasonPrincipalInactive}, nil
    case workspaceStatus != "active": return Decision{Reason: ReasonWorkspaceInactive}, nil
    case !member: return Decision{Reason: ReasonNotMember}, nil
    case !granted: return Decision{Reason: ReasonNoGrant}, nil
    default: return Decision{Allowed: true, Reason: ReasonAllowed}, nil
    }
}

func uniquePrincipalIDs(ids ...string) []string {
    seen := make(map[string]struct{}, len(ids))
    result := make([]string, 0, len(ids))
    for _, id := range ids { if _, ok := seen[id]; !ok { seen[id] = struct{}{}; result = append(result, id) } }
    return result
}
