-- The 平台主管理员 is a person, not a machine identity. Platforms whose primary
-- owner ended up being a service account (svc-<platform>-admin, @iam.local) get
-- the earliest human administrator instead. Runs again safely.
UPDATE iam.iam_platform p
SET primary_owner_id = (
    SELECT b.user_id
    FROM iam.iam_user_role_binding b
    JOIN iam.iam_role r ON r.id = b.role_id AND r.platform_id = p.id AND r.is_super_admin
    JOIN iam.iam_user u ON u.id = b.user_id
    WHERE b.status = 'active'
      AND b.scope_type = 'GLOBAL'
      AND u.username NOT LIKE 'svc-%'
      AND COALESCE(u.email, '') NOT LIKE '%@iam.local'
    ORDER BY b.created_at
    LIMIT 1
)
WHERE p.primary_owner_id IS NOT NULL
  AND p.primary_owner_id IN (
      SELECT u.id FROM iam.iam_user u
      WHERE u.username LIKE 'svc-%' OR COALESCE(u.email, '') LIKE '%@iam.local'
  )
  AND EXISTS (
      SELECT 1
      FROM iam.iam_user_role_binding b
      JOIN iam.iam_role r ON r.id = b.role_id AND r.platform_id = p.id AND r.is_super_admin
      JOIN iam.iam_user u ON u.id = b.user_id
      WHERE b.status = 'active' AND b.scope_type = 'GLOBAL'
        AND u.username NOT LIKE 'svc-%'
        AND COALESCE(u.email, '') NOT LIKE '%@iam.local'
  );
