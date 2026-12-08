-- Group hierarchy: a child group inherits the role bindings of its ancestors.
-- Groups never nest across scopes (platform / organization / global).
ALTER TABLE iam.iam_group
    ADD COLUMN IF NOT EXISTS parent_group_id uuid REFERENCES iam.iam_group(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_iam_group_parent ON iam.iam_group (parent_group_id);

-- Soft delete keeps the identifier/history but frees the code.
ALTER TABLE iam.iam_group DROP CONSTRAINT IF EXISTS iam_group_status_check;
ALTER TABLE iam.iam_group
    ADD CONSTRAINT iam_group_status_check CHECK (status IN ('active', 'disabled', 'deleted'));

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
        OR parent.organization_id IS DISTINCT FROM NEW.organization_id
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

DROP TRIGGER IF EXISTS trg_iam_group_parent ON iam.iam_group;
CREATE TRIGGER trg_iam_group_parent
    BEFORE INSERT OR UPDATE OF parent_group_id ON iam.iam_group
    FOR EACH ROW EXECUTE FUNCTION iam.check_group_parent();
