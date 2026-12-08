-- Flexible organization model:
--   tenant + organization + main hierarchy + typed relations + memberships + policies
-- Groups remain independent authorization subjects.

CREATE TABLE IF NOT EXISTS iam.iam_tenant (
    id          uuid PRIMARY KEY,
    code        varchar(100) NOT NULL UNIQUE,
    name        varchar(200) NOT NULL,
    status      varchar(20) NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
    created_at  timestamptz NOT NULL DEFAULT now()
);

INSERT INTO iam.iam_tenant (id, code, name)
VALUES ('00000000-0000-0000-0000-000000000001', 'default', '默认租户')
ON CONFLICT DO NOTHING;

CREATE TABLE IF NOT EXISTS iam.iam_organization_type (
    code                   varchar(50) PRIMARY KEY,
    name                   varchar(100) NOT NULL,
    allow_children         boolean NOT NULL DEFAULT true,
    allow_multiple_parents boolean NOT NULL DEFAULT false,
    membership_policy      jsonb NOT NULL DEFAULT '{}'::jsonb,
    default_admin_policy   jsonb NOT NULL DEFAULT '{}'::jsonb,
    attributes_schema      jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at             timestamptz NOT NULL DEFAULT now()
);

INSERT INTO iam.iam_organization_type (code, name, allow_children) VALUES
  ('COMPANY', '公司', true),
  ('UNIVERSITY', '高校', true),
  ('DIVISION', '事业部 / 中心', true),
  ('DEPARTMENT', '部门', true),
  ('TEAM', '团队', false),
  ('PROJECT_ORG', '项目组织', false),
  ('COMMITTEE', '委员会', false),
  ('PARTNER_ORG', '外部合作组织', false),
  ('VIRTUAL_ORG', '虚拟组织', false)
ON CONFLICT DO NOTHING;

ALTER TABLE iam.iam_organization
    ADD COLUMN IF NOT EXISTS tenant_id uuid NOT NULL DEFAULT '00000000-0000-0000-0000-000000000001',
    ADD COLUMN IF NOT EXISTS org_type varchar(50) NOT NULL DEFAULT 'DEPARTMENT',
    ADD COLUMN IF NOT EXISTS attributes jsonb NOT NULL DEFAULT '{}'::jsonb;

ALTER TABLE iam.iam_organization DROP CONSTRAINT IF EXISTS iam_organization_code_key;
CREATE UNIQUE INDEX IF NOT EXISTS uq_iam_organization_tenant_code
    ON iam.iam_organization (tenant_id, code);
CREATE INDEX IF NOT EXISTS idx_iam_organization_type
    ON iam.iam_organization (tenant_id, org_type);

ALTER TABLE iam.iam_organization
    ADD CONSTRAINT fk_iam_organization_tenant
    FOREIGN KEY (tenant_id) REFERENCES iam.iam_tenant(id);
ALTER TABLE iam.iam_organization
    ADD CONSTRAINT fk_iam_organization_type
    FOREIGN KEY (org_type) REFERENCES iam.iam_organization_type(code);

UPDATE iam.iam_organization SET org_type='UNIVERSITY' WHERE code='default';

CREATE TABLE IF NOT EXISTS iam.iam_organization_relation (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id      uuid NOT NULL DEFAULT '00000000-0000-0000-0000-000000000001',
    source_org_id  uuid NOT NULL REFERENCES iam.iam_organization(id) ON DELETE CASCADE,
    target_org_id  uuid NOT NULL REFERENCES iam.iam_organization(id) ON DELETE CASCADE,
    relation_type  varchar(50) NOT NULL CHECK (relation_type IN (
        'COLLABORATES_WITH', 'PARTNERS_WITH', 'DELEGATES_TO', 'REPORTS_TO', 'OWNS_RESOURCE'
    )),
    attributes     jsonb NOT NULL DEFAULT '{}'::jsonb,
    valid_from     timestamptz,
    valid_until    timestamptz,
    status         varchar(20) NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
    created_at     timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT chk_iam_org_relation_self CHECK (source_org_id <> target_org_id),
    UNIQUE (source_org_id, target_org_id, relation_type)
);

CREATE INDEX IF NOT EXISTS idx_iam_org_relation_source ON iam.iam_organization_relation (source_org_id, status);
CREATE INDEX IF NOT EXISTS idx_iam_org_relation_target ON iam.iam_organization_relation (target_org_id, status);

CREATE TABLE IF NOT EXISTS iam.iam_organization_membership (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id        uuid NOT NULL DEFAULT '00000000-0000-0000-0000-000000000001',
    organization_id  uuid NOT NULL REFERENCES iam.iam_organization(id) ON DELETE CASCADE,
    user_id          uuid NOT NULL REFERENCES iam.iam_user(id) ON DELETE CASCADE,
    membership_type  varchar(50) NOT NULL DEFAULT 'MEMBER',
    is_primary       boolean NOT NULL DEFAULT false,
    valid_from       timestamptz,
    valid_until      timestamptz,
    status           varchar(20) NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    UNIQUE (organization_id, user_id),
    CONSTRAINT chk_iam_org_membership_window CHECK (valid_until IS NULL OR valid_from IS NULL OR valid_until > valid_from)
);

CREATE INDEX IF NOT EXISTS idx_iam_org_membership_user ON iam.iam_organization_membership (user_id, status);
CREATE INDEX IF NOT EXISTS idx_iam_org_membership_org ON iam.iam_organization_membership (organization_id, status);
CREATE UNIQUE INDEX IF NOT EXISTS uq_iam_org_primary_member
    ON iam.iam_organization_membership (tenant_id, user_id)
    WHERE is_primary = true AND status = 'active';

CREATE TABLE IF NOT EXISTS iam.iam_organization_policy (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id  uuid NOT NULL REFERENCES iam.iam_organization(id) ON DELETE CASCADE,
    policy_type      varchar(100) NOT NULL,
    inheritance_mode varchar(50) NOT NULL DEFAULT 'NONE' CHECK (inheritance_mode IN ('NONE', 'CHILDREN', 'EXPLICIT')),
    allow_cross_org  boolean NOT NULL DEFAULT false,
    configuration    jsonb NOT NULL DEFAULT '{}'::jsonb,
    updated_at       timestamptz NOT NULL DEFAULT now(),
    UNIQUE (organization_id, policy_type)
);

CREATE TABLE IF NOT EXISTS iam.iam_organization_closure (
    ancestor_id    uuid NOT NULL REFERENCES iam.iam_organization(id) ON DELETE CASCADE,
    descendant_id  uuid NOT NULL REFERENCES iam.iam_organization(id) ON DELETE CASCADE,
    depth          integer NOT NULL CHECK (depth >= 0),
    PRIMARY KEY (ancestor_id, descendant_id)
);

CREATE INDEX IF NOT EXISTS idx_iam_org_closure_descendant
    ON iam.iam_organization_closure (descendant_id, ancestor_id);

-- Backfill closure for the existing parent_id hierarchy.
INSERT INTO iam.iam_organization_closure (ancestor_id, descendant_id, depth)
WITH RECURSIVE tree AS (
    SELECT id AS ancestor_id, id AS descendant_id, 0 AS depth
    FROM iam.iam_organization
    UNION ALL
    SELECT t.ancestor_id, o.id, t.depth + 1
    FROM tree t
    JOIN iam.iam_organization o ON o.parent_id = t.descendant_id
)
SELECT ancestor_id, descendant_id, depth FROM tree
ON CONFLICT DO NOTHING;
