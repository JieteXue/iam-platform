-- Every platform has exactly one 平台主管理员 (primary owner) plus any number of
-- 平台管理员 (super admins it appoints). Only the primary owner can appoint,
-- remove or hand over admins; handing over demotes the previous primary owner
-- to an ordinary platform administrator.
ALTER TABLE iam.iam_platform
    ADD COLUMN IF NOT EXISTS primary_owner_id uuid REFERENCES iam.iam_user(id) ON DELETE SET NULL;

-- Existing platforms: the first owner bound to super_admin becomes primary.
UPDATE iam.iam_platform p
SET primary_owner_id = (
    SELECT b.user_id
    FROM iam.iam_user_role_binding b
    JOIN iam.iam_role r ON r.id = b.role_id AND r.platform_id = p.id AND r.is_super_admin
    WHERE b.status = 'active'
    ORDER BY b.created_at
    LIMIT 1
)
WHERE p.primary_owner_id IS NULL;

-- Admin requests: "let me administer an existing platform", decided by that
-- platform's primary owner instead of a global administrator.
ALTER TABLE iam.iam_platform_request
    ADD COLUMN IF NOT EXISTS kind varchar(20) NOT NULL DEFAULT 'platform',
    ADD COLUMN IF NOT EXISTS target_platform_id uuid REFERENCES iam.iam_platform(id) ON DELETE CASCADE,
    ADD COLUMN IF NOT EXISTS decision_by_user_id uuid REFERENCES iam.iam_user(id) ON DELETE SET NULL;

ALTER TABLE iam.iam_platform_request
    DROP CONSTRAINT IF EXISTS iam_platform_request_kind_check;
ALTER TABLE iam.iam_platform_request
    ADD CONSTRAINT iam_platform_request_kind_check CHECK (kind IN ('platform', 'platform_admin'));

-- The "one pending per code" rule only applies to new-platform requests.
DROP INDEX IF EXISTS iam.iam_platform_request_pending_code;
CREATE UNIQUE INDEX IF NOT EXISTS iam_platform_request_pending_code
    ON iam.iam_platform_request (lower(code)) WHERE status = 'pending' AND kind = 'platform';

-- One pending admin request per person per platform.
CREATE UNIQUE INDEX IF NOT EXISTS iam_platform_request_pending_admin
    ON iam.iam_platform_request (applicant_user_id, target_platform_id)
    WHERE status = 'pending' AND kind = 'platform_admin';
