-- +goose Up

CREATE TABLE linkspan.capability_grants (
    id uuid PRIMARY KEY,
    workspace_id uuid NOT NULL,
    grantee_principal_id uuid NOT NULL,
    grantor_principal_id uuid NOT NULL,
    resource_type text NOT NULL CHECK (length(btrim(resource_type)) > 0),
    resource_id text CHECK (resource_id IS NULL OR length(btrim(resource_id)) > 0),
    capability text NOT NULL CHECK (length(btrim(capability)) > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    revoked_at timestamptz,
    revoked_by_principal_id uuid,
    CONSTRAINT capability_grants_grantee_membership_fk
        FOREIGN KEY (workspace_id, grantee_principal_id)
        REFERENCES linkspan.workspace_memberships (workspace_id, principal_id) ON DELETE CASCADE,
    CONSTRAINT capability_grants_grantor_membership_fk
        FOREIGN KEY (workspace_id, grantor_principal_id)
        REFERENCES linkspan.workspace_memberships (workspace_id, principal_id) ON DELETE RESTRICT,
    CONSTRAINT capability_grants_revoker_membership_fk
        FOREIGN KEY (workspace_id, revoked_by_principal_id)
        REFERENCES linkspan.workspace_memberships (workspace_id, principal_id) ON DELETE RESTRICT,
    CONSTRAINT capability_grants_revocation_pair_check
        CHECK ((revoked_at IS NULL) = (revoked_by_principal_id IS NULL))
);

CREATE UNIQUE INDEX capability_grants_active_unique_idx
    ON linkspan.capability_grants (workspace_id, grantee_principal_id, resource_type, COALESCE(resource_id, ''), capability)
    WHERE revoked_at IS NULL;

CREATE INDEX capability_grants_lookup_idx
    ON linkspan.capability_grants (workspace_id, grantee_principal_id, resource_type, capability)
    WHERE revoked_at IS NULL;

-- +goose Down
DROP TABLE linkspan.capability_grants;
