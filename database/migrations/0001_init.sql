-- IAM core schema (PostgreSQL 14+).
-- Source of truth for identities, groups, platforms, roles and authorization bindings.
-- OpenFGA (when enabled) is only a projection of these relations.

CREATE SCHEMA IF NOT EXISTS iam;

CREATE OR REPLACE FUNCTION iam.touch_updated_at() RETURNS trigger AS $$
BEGIN
    NEW.updated_at = now();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- ---------------------------------------------------------------------------
-- Identity
-- ---------------------------------------------------------------------------

CREATE TABLE iam.iam_user (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    username      varchar(100) NOT NULL UNIQUE,
    display_name  varchar(200) NOT NULL,
    email         varchar(255),
    status        varchar(20) NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now()
);

CREATE TRIGGER trg_iam_user_updated_at
    BEFORE UPDATE ON iam.iam_user
    FOR EACH ROW EXECUTE FUNCTION iam.touch_updated_at();

CREATE TABLE iam.iam_identity (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid NOT NULL REFERENCES iam.iam_user(id) ON DELETE CASCADE,
    issuer      text NOT NULL,
    subject     text NOT NULL,
    provider    varchar(50) NOT NULL DEFAULT 'keycloak',
    created_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (issuer, subject)
);

CREATE INDEX idx_iam_identity_user ON iam.iam_identity (user_id);

-- ---------------------------------------------------------------------------
-- Organizations & platforms
-- ---------------------------------------------------------------------------

CREATE TABLE iam.iam_organization (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code        varchar(100) NOT NULL UNIQUE,
    name        varchar(200) NOT NULL,
    parent_id   uuid REFERENCES iam.iam_organization(id) ON DELETE SET NULL,
    status      varchar(20) NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX idx_iam_organization_parent ON iam.iam_organization (parent_id);

CREATE TRIGGER trg_iam_organization_updated_at
    BEFORE UPDATE ON iam.iam_organization
    FOR EACH ROW EXECUTE FUNCTION iam.touch_updated_at();

CREATE TABLE iam.iam_platform (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code        varchar(100) NOT NULL UNIQUE,
    name        varchar(200) NOT NULL,
    status      varchar(20) NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TRIGGER trg_iam_platform_updated_at
    BEFORE UPDATE ON iam.iam_platform
    FOR EACH ROW EXECUTE FUNCTION iam.touch_updated_at();

-- ---------------------------------------------------------------------------
-- Groups
-- ---------------------------------------------------------------------------

CREATE TABLE iam.iam_group (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code             varchar(100) NOT NULL UNIQUE,
    name             varchar(200) NOT NULL,
    group_type       varchar(30) NOT NULL CHECK (group_type IN ('GLOBAL', 'ORGANIZATION', 'PLATFORM')),
    organization_id  uuid REFERENCES iam.iam_organization(id) ON DELETE RESTRICT,
    platform_id      uuid REFERENCES iam.iam_platform(id) ON DELETE RESTRICT,
    description      text NOT NULL DEFAULT '',
    status           varchar(20) NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT chk_iam_group_scope CHECK (
        (group_type = 'GLOBAL' AND organization_id IS NULL AND platform_id IS NULL)
        OR (group_type = 'ORGANIZATION' AND organization_id IS NOT NULL AND platform_id IS NULL)
        OR (group_type = 'PLATFORM' AND platform_id IS NOT NULL)
    )
);

CREATE INDEX idx_iam_group_org ON iam.iam_group (organization_id);
CREATE INDEX idx_iam_group_platform ON iam.iam_group (platform_id);

CREATE TRIGGER trg_iam_group_updated_at
    BEFORE UPDATE ON iam.iam_group
    FOR EACH ROW EXECUTE FUNCTION iam.touch_updated_at();

CREATE TABLE iam.iam_group_member (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    group_id    uuid NOT NULL REFERENCES iam.iam_group(id) ON DELETE CASCADE,
    user_id     uuid NOT NULL REFERENCES iam.iam_user(id) ON DELETE CASCADE,
    joined_at   timestamptz NOT NULL DEFAULT now(),
    expires_at  timestamptz,
    status      varchar(20) NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
    UNIQUE (group_id, user_id)
);

CREATE INDEX idx_iam_group_member_user ON iam.iam_group_member (user_id, status);
CREATE INDEX idx_iam_group_member_group ON iam.iam_group_member (group_id, status);

-- ---------------------------------------------------------------------------
-- Roles & permissions (platform-scoped)
-- ---------------------------------------------------------------------------

CREATE TABLE iam.iam_role (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    platform_id  uuid NOT NULL REFERENCES iam.iam_platform(id) ON DELETE CASCADE,
    code         varchar(100) NOT NULL,
    name         varchar(200) NOT NULL,
    description  text NOT NULL DEFAULT '',
    status       varchar(20) NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (platform_id, code)
);

CREATE TRIGGER trg_iam_role_updated_at
    BEFORE UPDATE ON iam.iam_role
    FOR EACH ROW EXECUTE FUNCTION iam.touch_updated_at();

CREATE TABLE iam.iam_permission (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    platform_id    uuid NOT NULL REFERENCES iam.iam_platform(id) ON DELETE CASCADE,
    code           varchar(150) NOT NULL,
    name           varchar(200) NOT NULL,
    resource_type  varchar(100) NOT NULL DEFAULT '',
    action         varchar(100) NOT NULL DEFAULT '',
    created_at     timestamptz NOT NULL DEFAULT now(),
    UNIQUE (platform_id, code)
);

CREATE TABLE iam.iam_role_permission (
    role_id        uuid NOT NULL REFERENCES iam.iam_role(id) ON DELETE CASCADE,
    permission_id  uuid NOT NULL REFERENCES iam.iam_permission(id) ON DELETE CASCADE,
    PRIMARY KEY (role_id, permission_id)
);

CREATE TABLE iam.iam_resource (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    platform_id      uuid NOT NULL REFERENCES iam.iam_platform(id) ON DELETE CASCADE,
    resource_type    varchar(50) NOT NULL,
    code             varchar(150) NOT NULL,
    name             varchar(200) NOT NULL,
    parent_id        uuid REFERENCES iam.iam_resource(id) ON DELETE SET NULL,
    organization_id  uuid REFERENCES iam.iam_organization(id) ON DELETE SET NULL,
    status           varchar(20) NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
    created_at       timestamptz NOT NULL DEFAULT now(),
    UNIQUE (platform_id, resource_type, code)
);

CREATE INDEX idx_iam_resource_parent ON iam.iam_resource (parent_id);
CREATE INDEX idx_iam_resource_org ON iam.iam_resource (organization_id);

-- ---------------------------------------------------------------------------
-- Authorization bindings
-- ---------------------------------------------------------------------------

CREATE TABLE iam.iam_group_role_binding (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    group_id     uuid NOT NULL REFERENCES iam.iam_group(id) ON DELETE CASCADE,
    platform_id  uuid NOT NULL REFERENCES iam.iam_platform(id) ON DELETE CASCADE,
    role_id      uuid NOT NULL REFERENCES iam.iam_role(id) ON DELETE CASCADE,
    scope_type   varchar(30) NOT NULL DEFAULT 'GLOBAL' CHECK (scope_type IN ('GLOBAL', 'ORGANIZATION', 'PROJECT', 'RESOURCE')),
    scope_id     uuid,
    effect       varchar(10) NOT NULL DEFAULT 'ALLOW' CHECK (effect IN ('ALLOW')),
    status       varchar(20) NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'revoked')),
    valid_from   timestamptz NOT NULL DEFAULT now(),
    valid_until  timestamptz,
    created_by   varchar(200) NOT NULL DEFAULT '',
    created_at   timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT chk_iam_group_binding_scope CHECK (
        (scope_type = 'GLOBAL' AND scope_id IS NULL)
        OR (scope_type <> 'GLOBAL' AND scope_id IS NOT NULL)
    )
);

CREATE INDEX idx_iam_group_binding_group ON iam.iam_group_role_binding (group_id, status);
CREATE INDEX idx_iam_group_binding_platform ON iam.iam_group_role_binding (platform_id, role_id, status);
CREATE INDEX idx_iam_group_binding_scope ON iam.iam_group_role_binding (scope_id);
CREATE UNIQUE INDEX uq_iam_group_binding_active
    ON iam.iam_group_role_binding (group_id, platform_id, role_id, scope_type, COALESCE(scope_id, '00000000-0000-0000-0000-000000000000'))
    WHERE status = 'active';

CREATE TABLE iam.iam_user_role_binding (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      uuid NOT NULL REFERENCES iam.iam_user(id) ON DELETE CASCADE,
    platform_id  uuid NOT NULL REFERENCES iam.iam_platform(id) ON DELETE CASCADE,
    role_id      uuid NOT NULL REFERENCES iam.iam_role(id) ON DELETE CASCADE,
    scope_type   varchar(30) NOT NULL DEFAULT 'GLOBAL' CHECK (scope_type IN ('GLOBAL', 'ORGANIZATION', 'PROJECT', 'RESOURCE')),
    scope_id     uuid,
    effect       varchar(10) NOT NULL DEFAULT 'ALLOW' CHECK (effect IN ('ALLOW')),
    status       varchar(20) NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'revoked')),
    valid_from   timestamptz NOT NULL DEFAULT now(),
    valid_until  timestamptz,
    created_by   varchar(200) NOT NULL DEFAULT '',
    created_at   timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT chk_iam_user_binding_scope CHECK (
        (scope_type = 'GLOBAL' AND scope_id IS NULL)
        OR (scope_type <> 'GLOBAL' AND scope_id IS NOT NULL)
    )
);

CREATE INDEX idx_iam_user_binding_user ON iam.iam_user_role_binding (user_id, status);
CREATE INDEX idx_iam_user_binding_platform ON iam.iam_user_role_binding (platform_id, role_id, status);
CREATE INDEX idx_iam_user_binding_scope ON iam.iam_user_role_binding (scope_id);
CREATE UNIQUE INDEX uq_iam_user_binding_active
    ON iam.iam_user_role_binding (user_id, platform_id, role_id, scope_type, COALESCE(scope_id, '00000000-0000-0000-0000-000000000000'))
    WHERE status = 'active';

-- ---------------------------------------------------------------------------
-- Audit, outbox, policy versioning
-- ---------------------------------------------------------------------------

CREATE TABLE iam.iam_audit_log (
    id            bigserial PRIMARY KEY,
    actor         varchar(200) NOT NULL DEFAULT '',
    action        varchar(100) NOT NULL,
    subject_type  varchar(50) NOT NULL,
    subject_id    uuid,
    detail        jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at    timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX idx_iam_audit_created ON iam.iam_audit_log (created_at DESC);
CREATE INDEX idx_iam_audit_subject ON iam.iam_audit_log (subject_type, subject_id);

CREATE TABLE iam.iam_outbox_event (
    id              bigserial PRIMARY KEY,
    event_id        uuid NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    event_type      varchar(100) NOT NULL,
    aggregate_type  varchar(50) NOT NULL,
    aggregate_id    uuid NOT NULL,
    payload         jsonb NOT NULL DEFAULT '{}'::jsonb,
    status          varchar(20) NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'processing', 'done', 'failed')),
    attempts        integer NOT NULL DEFAULT 0,
    last_error      text,
    occurred_at     timestamptz NOT NULL DEFAULT now(),
    processed_at    timestamptz
);

CREATE INDEX idx_iam_outbox_status ON iam.iam_outbox_event (status, id);

CREATE TABLE iam.iam_policy_version (
    id           bigserial PRIMARY KEY,
    version      integer NOT NULL UNIQUE,
    description  text NOT NULL DEFAULT '',
    created_at   timestamptz NOT NULL DEFAULT now()
);

INSERT INTO iam.iam_policy_version (version, description) VALUES (1, 'initial schema');

CREATE TABLE iam.iam_sync_checkpoint (
    name           varchar(100) PRIMARY KEY,
    last_event_id  bigint NOT NULL DEFAULT 0,
    updated_at     timestamptz NOT NULL DEFAULT now()
);
