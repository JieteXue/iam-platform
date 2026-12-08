-- Permissions become disableable without deleting bindings; authorization
-- checks ignore disabled permissions.
ALTER TABLE iam.iam_permission
    ADD COLUMN IF NOT EXISTS status varchar(20) NOT NULL DEFAULT 'active'
    CHECK (status IN ('active', 'disabled'));

CREATE INDEX IF NOT EXISTS idx_iam_permission_platform_status
    ON iam.iam_permission (platform_id, status);
