-- Organizations are removed. The product keeps one hierarchy: groups (nestable,
-- a child group inherits its ancestors' role bindings). Organization members,
-- organization-scoped bindings and organization admins were never consulted by
-- an authorization decision, so nothing has to be migrated except the one group
-- that happened to live inside an organization.

-- 1. Groups that belonged to an organization become global groups (keep code,
--    name, members and bindings). Column checks keep a replay from failing.
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM information_schema.columns
             WHERE table_schema='iam' AND table_name='iam_group' AND column_name='organization_id') THEN
    UPDATE iam.iam_group
    SET group_type = 'GLOBAL', organization_id = NULL, platform_id = NULL
    WHERE organization_id IS NOT NULL;
  END IF;
END $$;

-- 2. Nothing may still use an organization scope.
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM iam.iam_group_role_binding WHERE scope_type = 'ORGANIZATION') THEN
    RAISE EXCEPTION 'group bindings still use organization scope';
  END IF;
  IF EXISTS (SELECT 1 FROM iam.iam_user_role_binding WHERE scope_type = 'ORGANIZATION') THEN
    RAISE EXCEPTION 'user bindings still use organization scope';
  END IF;
END $$;

-- 3. Drop the organization columns.
ALTER TABLE iam.iam_resource DROP COLUMN IF EXISTS organization_id;
ALTER TABLE iam.iam_group DROP COLUMN IF EXISTS organization_id;

-- 4. Group scope is global or platform only.
ALTER TABLE iam.iam_group DROP CONSTRAINT IF EXISTS iam_group_group_type_check;
ALTER TABLE iam.iam_group
    ADD CONSTRAINT iam_group_group_type_check CHECK (group_type IN ('GLOBAL', 'PLATFORM'));
ALTER TABLE iam.iam_group DROP CONSTRAINT IF EXISTS chk_iam_group_scope;
ALTER TABLE iam.iam_group
    ADD CONSTRAINT chk_iam_group_scope CHECK (
        (group_type = 'GLOBAL' AND platform_id IS NULL)
        OR (group_type = 'PLATFORM' AND platform_id IS NOT NULL)
    );

DROP INDEX IF EXISTS uq_iam_group_global_code;
DROP INDEX IF EXISTS uq_iam_group_platform_code;
DROP INDEX IF EXISTS uq_iam_group_organization_code;
CREATE UNIQUE INDEX IF NOT EXISTS uq_iam_group_global_code
    ON iam.iam_group (code) WHERE platform_id IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uq_iam_group_platform_code
    ON iam.iam_group (platform_id, code) WHERE platform_id IS NOT NULL;

-- 5. The parent trigger compares platform only (the organization dimension is gone).
CREATE OR REPLACE FUNCTION iam.check_group_parent() RETURNS trigger AS $$
DECLARE
    parent iam.iam_group%ROWTYPE;
    cycle  boolean;
BEGIN
    IF NEW.parent_group_id IS NULL THEN
        RETURN NEW;
    END IF;
    IF NEW.parent_group_id = NEW.id THEN
        RAISE EXCEPTION 'group cannot be its own parent';
    END IF;
    SELECT * INTO parent FROM iam.iam_group WHERE id = NEW.parent_group_id;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'parent group not found';
    END IF;
    IF parent.group_type <> NEW.group_type
        OR parent.platform_id IS DISTINCT FROM NEW.platform_id THEN
        RAISE EXCEPTION 'parent group must be in the same scope';
    END IF;
    IF TG_OP = 'UPDATE' THEN
        WITH RECURSIVE up AS (
            SELECT id, parent_group_id FROM iam.iam_group WHERE id = NEW.parent_group_id
            UNION ALL
            SELECT g.id, g.parent_group_id FROM iam.iam_group g JOIN up ON g.id = up.parent_group_id
        )
        SELECT EXISTS(SELECT 1 FROM up WHERE id = NEW.id) INTO cycle;
        IF cycle THEN
            RAISE EXCEPTION 'group hierarchy cycle';
        END IF;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- 6. Binding scope has three values now.
ALTER TABLE iam.iam_group_role_binding DROP CONSTRAINT IF EXISTS iam_group_role_binding_scope_type_check;
ALTER TABLE iam.iam_group_role_binding
    ADD CONSTRAINT iam_group_role_binding_scope_type_check
    CHECK (scope_type IN ('GLOBAL', 'PROJECT', 'RESOURCE'));
ALTER TABLE iam.iam_user_role_binding DROP CONSTRAINT IF EXISTS iam_user_role_binding_scope_type_check;
ALTER TABLE iam.iam_user_role_binding
    ADD CONSTRAINT iam_user_role_binding_scope_type_check
    CHECK (scope_type IN ('GLOBAL', 'PROJECT', 'RESOURCE'));

-- 7. Drop the organization tables (children first).
DROP TABLE IF EXISTS iam.iam_organization_relation;
DROP TABLE IF EXISTS iam.iam_organization_membership;
DROP TABLE IF EXISTS iam.iam_organization_admin;
DROP TABLE IF EXISTS iam.iam_organization_policy;
DROP TABLE IF EXISTS iam.iam_organization_closure;
DROP TABLE IF EXISTS iam.iam_organization;
DROP TABLE IF EXISTS iam.iam_organization_type;
