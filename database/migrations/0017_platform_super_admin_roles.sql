-- Older platforms (e.g. seeded demo rows) may lack the super_admin role that
-- platform ownership is expressed through. Ensure every platform has one.
INSERT INTO iam.iam_role (platform_id, code, name, description, is_super_admin)
SELECT p.id, 'super_admin', '平台超级管理员', '平台内最高权限，不能修改全局资源', true
FROM iam.iam_platform p
ON CONFLICT (platform_id, code) DO UPDATE SET is_super_admin = true;
