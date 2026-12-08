-- Group codes become unique per scope: global groups keep a global namespace,
-- platform groups are unique per platform, organization groups per organization.
ALTER TABLE iam.iam_group DROP CONSTRAINT IF EXISTS iam_group_code_key;

CREATE UNIQUE INDEX IF NOT EXISTS uq_iam_group_global_code
    ON iam.iam_group (code) WHERE platform_id IS NULL AND organization_id IS NULL;

CREATE UNIQUE INDEX IF NOT EXISTS uq_iam_group_platform_code
    ON iam.iam_group (platform_id, code) WHERE platform_id IS NOT NULL;

CREATE UNIQUE INDEX IF NOT EXISTS uq_iam_group_organization_code
    ON iam.iam_group (organization_id, code) WHERE organization_id IS NOT NULL;
