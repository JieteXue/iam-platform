-- Platform-owned organizations: a platform super administrator may build its own
-- organization tree without touching global organizations (platform_id IS NULL).

ALTER TABLE iam.iam_organization
    ADD COLUMN IF NOT EXISTS platform_id uuid REFERENCES iam.iam_platform(id) ON DELETE CASCADE;

-- Organization codes become unique per platform; global organizations keep a
-- global namespace.
ALTER TABLE iam.iam_organization DROP CONSTRAINT IF EXISTS iam_organization_code_key;

CREATE UNIQUE INDEX IF NOT EXISTS uq_iam_organization_global_code
    ON iam.iam_organization (code) WHERE platform_id IS NULL;

CREATE UNIQUE INDEX IF NOT EXISTS uq_iam_organization_platform_code
    ON iam.iam_organization (platform_id, code) WHERE platform_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_iam_organization_platform
    ON iam.iam_organization (platform_id);
