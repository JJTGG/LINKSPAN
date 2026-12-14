-- +goose Up

CREATE TABLE linkspan.principals (
    id uuid PRIMARY KEY,
    principal_type text NOT NULL
        CHECK (principal_type IN ('human', 'application', 'agent', 'service')),
    principal_status text NOT NULL DEFAULT 'active'
        CHECK (principal_status IN ('active', 'suspended', 'deleted')),
    display_name text
        CHECK (display_name IS NULL OR length(btrim(display_name)) > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE linkspan.workspaces (
    id uuid PRIMARY KEY,
    workspace_kind text NOT NULL
        CHECK (workspace_kind IN ('personal', 'project', 'organization')),
    workspace_status text NOT NULL DEFAULT 'active'
        CHECK (workspace_status IN ('active', 'suspended', 'archived')),
    name text NOT NULL CHECK (length(btrim(name)) > 0),
    owner_principal_id uuid NOT NULL
        REFERENCES linkspan.principals (id) ON DELETE RESTRICT,
    created_by_principal_id uuid NOT NULL
        REFERENCES linkspan.principals (id) ON DELETE RESTRICT,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE linkspan.workspace_memberships (
    workspace_id uuid NOT NULL
        REFERENCES linkspan.workspaces (id) ON DELETE CASCADE,
    principal_id uuid NOT NULL
        REFERENCES linkspan.principals (id) ON DELETE RESTRICT,
    added_by_principal_id uuid NOT NULL
        REFERENCES linkspan.principals (id) ON DELETE RESTRICT,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (workspace_id, principal_id)
);

-- Workspace creation must insert the owner membership in the same transaction.
ALTER TABLE linkspan.workspaces
    ADD CONSTRAINT workspaces_owner_membership_fk
    FOREIGN KEY (id, owner_principal_id)
    REFERENCES linkspan.workspace_memberships (workspace_id, principal_id)
    DEFERRABLE INITIALLY DEFERRED;

CREATE INDEX workspaces_owner_idx
    ON linkspan.workspaces (owner_principal_id);

CREATE INDEX workspace_memberships_principal_idx
    ON linkspan.workspace_memberships (principal_id, workspace_id);

-- +goose Down

ALTER TABLE linkspan.workspaces
    DROP CONSTRAINT workspaces_owner_membership_fk;

DROP TABLE linkspan.workspace_memberships;
DROP TABLE linkspan.workspaces;
DROP TABLE linkspan.principals;
