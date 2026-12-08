ALTER TABLE iam.iam_role
    ADD COLUMN IF NOT EXISTS is_super_admin boolean NOT NULL DEFAULT false;

CREATE UNIQUE INDEX IF NOT EXISTS uq_iam_role_platform_super_admin
    ON iam.iam_role (platform_id) WHERE is_super_admin;

-- Existing platforms get a super administrator role.
INSERT INTO iam.iam_role (platform_id, code, name, description, is_super_admin)
SELECT id, 'super_admin', '平台超级管理员', '平台内最高权限，不能修改全局资源', true
FROM iam.iam_platform
ON CONFLICT (platform_id, code) DO UPDATE SET is_super_admin = true;

-- The super administrator implicitly receives all current platform permissions.
INSERT INTO iam.iam_role_permission (role_id, permission_id)
SELECT r.id, p.id
FROM iam.iam_role r
JOIN iam.iam_permission p ON p.platform_id = r.platform_id
WHERE r.is_super_admin = true
ON CONFLICT DO NOTHING;

-- Every existing platform must have at least one owner. Use the earliest active
-- user as a temporary owner; operations can reassign it later.
INSERT INTO iam.iam_user_role_binding
    (user_id, platform_id, role_id, scope_type, created_by)
SELECT u.id, r.platform_id, r.id, 'GLOBAL', 'migration'
FROM iam.iam_role r
JOIN LATERAL (
    SELECT id FROM iam.iam_user WHERE status='active' ORDER BY created_at LIMIT 1
) u ON true
WHERE r.is_super_admin = true
  AND NOT EXISTS (
      SELECT 1 FROM iam.iam_user_role_binding b
      WHERE b.role_id=r.id AND b.platform_id=r.platform_id
        AND b.status='active' AND b.scope_type='GLOBAL'
  )
ON CONFLICT DO NOTHING;
