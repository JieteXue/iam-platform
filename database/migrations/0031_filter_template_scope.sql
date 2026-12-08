-- Rule templates become two-tier: global (platform_id NULL, visible to all)
-- and platform-private (platform_id set, visible to that platform only).
ALTER TABLE iam.iam_group_filter_template
    DROP CONSTRAINT IF EXISTS iam_group_filter_template_name_key;

ALTER TABLE iam.iam_group_filter_template
    ADD COLUMN IF NOT EXISTS platform_id uuid REFERENCES iam.iam_platform(id) ON DELETE CASCADE;

CREATE UNIQUE INDEX IF NOT EXISTS uq_filter_template_global
    ON iam.iam_group_filter_template (name) WHERE platform_id IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uq_filter_template_platform
    ON iam.iam_group_filter_template (platform_id, name) WHERE platform_id IS NOT NULL;
