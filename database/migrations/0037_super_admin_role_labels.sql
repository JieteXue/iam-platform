-- The platform super-administrator role is seeded with a Chinese name and a
-- long Chinese description that leaked into the console (and was not even
-- accurate after organizations were removed). Use an English label and no
-- description; the code carries the meaning.
UPDATE iam.iam_role
SET name = 'Platform super administrator', description = '', updated_at = now()
WHERE code = 'super_admin' AND is_super_admin = true
  AND (name <> 'Platform super administrator' OR description <> '');
