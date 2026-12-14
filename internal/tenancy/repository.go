package tenancy

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrOwnerMembershipProtected = errors.New("workspace owner membership cannot be removed")
	ErrMembershipNotFound       = errors.New("workspace membership not found")
	ErrPrincipalNotFound        = errors.New("principal not found")
	ErrWorkspaceNotFound        = errors.New("workspace not found")
	ErrInvalidPrincipalStatus   = errors.New("invalid principal status")
	ErrInvalidWorkspaceStatus   = errors.New("invalid workspace status")
	ErrPrincipalInactive        = errors.New("principal is not active")
	ErrWorkspaceInactive        = errors.New("workspace is not active")
)

type PrincipalType string

const (
	PrincipalHuman       PrincipalType = "human"
	PrincipalApplication PrincipalType = "application"
	PrincipalAgent       PrincipalType = "agent"
	PrincipalService     PrincipalType = "service"
)

type PrincipalStatus string

const (
	PrincipalActive    PrincipalStatus = "active"
	PrincipalSuspended PrincipalStatus = "suspended"
	PrincipalDeleted   PrincipalStatus = "deleted"
)

type WorkspaceKind string

const (
	WorkspacePersonal     WorkspaceKind = "personal"
	WorkspaceProject      WorkspaceKind = "project"
	WorkspaceOrganization WorkspaceKind = "organization"
)

type WorkspaceStatus string

const (
	WorkspaceActive    WorkspaceStatus = "active"
	WorkspaceSuspended WorkspaceStatus = "suspended"
	WorkspaceArchived  WorkspaceStatus = "archived"
)

type Principal struct {
	ID          string
	Type        PrincipalType
	Status      PrincipalStatus
	DisplayName *string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type Workspace struct {
	ID                   string
	Kind                 WorkspaceKind
	Status               WorkspaceStatus
	Name                 string
	OwnerPrincipalID     string
	CreatedByPrincipalID string
	CreatedAt            time.Time
	UpdatedAt            time.Time
}

type Membership struct {
	WorkspaceID        string
	PrincipalID        string
	AddedByPrincipalID string
	CreatedAt          time.Time
}

type CreatePrincipalParams struct {
	Type        PrincipalType
	DisplayName *string
}

type CreateWorkspaceParams struct {
	Kind                 WorkspaceKind
	Name                 string
	OwnerPrincipalID     string
	CreatedByPrincipalID string
}

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) CreatePrincipal(ctx context.Context, params CreatePrincipalParams) (Principal, error) {
	var principal Principal
	if err := r.pool.QueryRow(ctx, `
		INSERT INTO linkspan.principals (id, principal_type, display_name)
		VALUES (gen_random_uuid(), $1, $2)
		RETURNING id, principal_type, principal_status, display_name, created_at, updated_at
	`, params.Type, params.DisplayName).Scan(
		&principal.ID,
		&principal.Type,
		&principal.Status,
		&principal.DisplayName,
		&principal.CreatedAt,
		&principal.UpdatedAt,
	); err != nil {
		return Principal{}, fmt.Errorf("create principal: %w", err)
	}
	return principal, nil
}

func (r *Repository) GetPrincipal(ctx context.Context, id string) (Principal, error) {
	var principal Principal
	if err := r.pool.QueryRow(ctx, `
		SELECT id, principal_type, principal_status, display_name, created_at, updated_at
		FROM linkspan.principals
		WHERE id = $1
	`, id).Scan(
		&principal.ID,
		&principal.Type,
		&principal.Status,
		&principal.DisplayName,
		&principal.CreatedAt,
		&principal.UpdatedAt,
	); err != nil {
		return Principal{}, fmt.Errorf("get principal: %w", err)
	}
	return principal, nil
}

func (r *Repository) CreateWorkspace(ctx context.Context, params CreateWorkspaceParams) (Workspace, error) {
	name := strings.TrimSpace(params.Name)
	if name == "" {
		return Workspace{}, errors.New("workspace name must not be empty")
	}

	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return Workspace{}, fmt.Errorf("begin workspace creation: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := requireActivePrincipal(ctx, tx, params.OwnerPrincipalID); err != nil {
		return Workspace{}, fmt.Errorf("validate workspace owner: %w", err)
	}
	if params.CreatedByPrincipalID != params.OwnerPrincipalID {
		if err := requireActivePrincipal(ctx, tx, params.CreatedByPrincipalID); err != nil {
			return Workspace{}, fmt.Errorf("validate workspace creator: %w", err)
		}
	}

	var workspace Workspace
	if err := tx.QueryRow(ctx, `
		INSERT INTO linkspan.workspaces (
			id, workspace_kind, name, owner_principal_id, created_by_principal_id
		)
		VALUES (gen_random_uuid(), $1, $2, $3, $4)
		RETURNING id, workspace_kind, workspace_status, name, owner_principal_id,
		          created_by_principal_id, created_at, updated_at
	`, params.Kind, name, params.OwnerPrincipalID, params.CreatedByPrincipalID).Scan(
		&workspace.ID,
		&workspace.Kind,
		&workspace.Status,
		&workspace.Name,
		&workspace.OwnerPrincipalID,
		&workspace.CreatedByPrincipalID,
		&workspace.CreatedAt,
		&workspace.UpdatedAt,
	); err != nil {
		return Workspace{}, fmt.Errorf("insert workspace: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO linkspan.workspace_memberships (
			workspace_id, principal_id, added_by_principal_id
		)
		VALUES ($1, $2, $3)
	`, workspace.ID, params.OwnerPrincipalID, params.CreatedByPrincipalID); err != nil {
		return Workspace{}, fmt.Errorf("insert workspace owner membership: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return Workspace{}, fmt.Errorf("commit workspace creation: %w", err)
	}
	return workspace, nil
}

func (r *Repository) GetWorkspace(ctx context.Context, id string) (Workspace, error) {
	var workspace Workspace
	if err := r.pool.QueryRow(ctx, `
		SELECT id, workspace_kind, workspace_status, name, owner_principal_id,
		       created_by_principal_id, created_at, updated_at
		FROM linkspan.workspaces
		WHERE id = $1
	`, id).Scan(
		&workspace.ID,
		&workspace.Kind,
		&workspace.Status,
		&workspace.Name,
		&workspace.OwnerPrincipalID,
		&workspace.CreatedByPrincipalID,
		&workspace.CreatedAt,
		&workspace.UpdatedAt,
	); err != nil {
		return Workspace{}, fmt.Errorf("get workspace: %w", err)
	}
	return workspace, nil
}

func (r *Repository) AddMember(ctx context.Context, workspaceID, principalID, addedByPrincipalID string) (Membership, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return Membership{}, fmt.Errorf("begin membership addition: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var status WorkspaceStatus
	if err := tx.QueryRow(ctx, `
		SELECT workspace_status
		FROM linkspan.workspaces
		WHERE id = $1
		FOR SHARE
	`, workspaceID).Scan(&status); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Membership{}, ErrWorkspaceNotFound
		}
		return Membership{}, fmt.Errorf("get workspace status: %w", err)
	}
	if status != WorkspaceActive {
		return Membership{}, ErrWorkspaceInactive
	}
	if err := requireActivePrincipal(ctx, tx, principalID); err != nil {
		return Membership{}, fmt.Errorf("validate member principal: %w", err)
	}
	if addedByPrincipalID != principalID {
		if err := requireActivePrincipal(ctx, tx, addedByPrincipalID); err != nil {
			return Membership{}, fmt.Errorf("validate adding principal: %w", err)
		}
	}

	var membership Membership
	if err := tx.QueryRow(ctx, `
		INSERT INTO linkspan.workspace_memberships (
			workspace_id, principal_id, added_by_principal_id
		)
		VALUES ($1, $2, $3)
		RETURNING workspace_id, principal_id, added_by_principal_id, created_at
	`, workspaceID, principalID, addedByPrincipalID).Scan(
		&membership.WorkspaceID,
		&membership.PrincipalID,
		&membership.AddedByPrincipalID,
		&membership.CreatedAt,
	); err != nil {
		return Membership{}, fmt.Errorf("add workspace member: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Membership{}, fmt.Errorf("commit membership addition: %w", err)
	}
	return membership, nil
}

func (r *Repository) RemoveMember(ctx context.Context, workspaceID, principalID string) error {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("begin membership removal: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var ownerPrincipalID string
	if err := tx.QueryRow(ctx, `
		SELECT owner_principal_id
		FROM linkspan.workspaces
		WHERE id = $1
		FOR UPDATE
	`, workspaceID).Scan(&ownerPrincipalID); err != nil {
		return fmt.Errorf("get workspace owner: %w", err)
	}
	if ownerPrincipalID == principalID {
		return ErrOwnerMembershipProtected
	}

	result, err := tx.Exec(ctx, `
		DELETE FROM linkspan.workspace_memberships
		WHERE workspace_id = $1 AND principal_id = $2
	`, workspaceID, principalID)
	if err != nil {
		return fmt.Errorf("remove workspace member: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrMembershipNotFound
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit membership removal: %w", err)
	}
	return nil
}

func (r *Repository) ListMembers(ctx context.Context, workspaceID string) ([]Membership, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT workspace_id, principal_id, added_by_principal_id, created_at
		FROM linkspan.workspace_memberships
		WHERE workspace_id = $1
		ORDER BY created_at, principal_id
	`, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list workspace members: %w", err)
	}
	defer rows.Close()

	memberships := make([]Membership, 0)
	for rows.Next() {
		var membership Membership
		if err := rows.Scan(
			&membership.WorkspaceID,
			&membership.PrincipalID,
			&membership.AddedByPrincipalID,
			&membership.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan workspace membership: %w", err)
		}
		memberships = append(memberships, membership)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate workspace memberships: %w", err)
	}
	return memberships, nil
}

func (r *Repository) SetPrincipalStatus(ctx context.Context, principalID string, status PrincipalStatus) (Principal, error) {
	switch status {
	case PrincipalActive, PrincipalSuspended, PrincipalDeleted:
	default:
		return Principal{}, ErrInvalidPrincipalStatus
	}

	var principal Principal
	if err := r.pool.QueryRow(ctx, `
		UPDATE linkspan.principals
		SET principal_status = $2, updated_at = now()
		WHERE id = $1
		RETURNING id, principal_type, principal_status, display_name, created_at, updated_at
	`, principalID, status).Scan(
		&principal.ID,
		&principal.Type,
		&principal.Status,
		&principal.DisplayName,
		&principal.CreatedAt,
		&principal.UpdatedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Principal{}, ErrPrincipalNotFound
		}
		return Principal{}, fmt.Errorf("set principal status: %w", err)
	}
	return principal, nil
}

// SetWorkspaceStatus persists workspace lifecycle state. Authorization and
// allowed transition policy are enforced by the calling service, not this repository.
func (r *Repository) SetWorkspaceStatus(ctx context.Context, workspaceID string, status WorkspaceStatus) (Workspace, error) {
	switch status {
	case WorkspaceActive, WorkspaceSuspended, WorkspaceArchived:
	default:
		return Workspace{}, ErrInvalidWorkspaceStatus
	}

	var workspace Workspace
	if err := r.pool.QueryRow(ctx, `
		UPDATE linkspan.workspaces
		SET workspace_status = $2, updated_at = now()
		WHERE id = $1
		RETURNING id, workspace_kind, workspace_status, name, owner_principal_id,
		          created_by_principal_id, created_at, updated_at
	`, workspaceID, status).Scan(
		&workspace.ID,
		&workspace.Kind,
		&workspace.Status,
		&workspace.Name,
		&workspace.OwnerPrincipalID,
		&workspace.CreatedByPrincipalID,
		&workspace.CreatedAt,
		&workspace.UpdatedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Workspace{}, ErrWorkspaceNotFound
		}
		return Workspace{}, fmt.Errorf("set workspace status: %w", err)
	}
	return workspace, nil
}

type principalStatusQuerier interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func requireActivePrincipal(ctx context.Context, q principalStatusQuerier, principalID string) error {
	var status PrincipalStatus
	if err := q.QueryRow(ctx, `
		SELECT principal_status
		FROM linkspan.principals
		WHERE id = $1
		FOR SHARE
	`, principalID).Scan(&status); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrPrincipalNotFound
		}
		return fmt.Errorf("read principal status: %w", err)
	}
	if status != PrincipalActive {
		return ErrPrincipalInactive
	}
	return nil
}
