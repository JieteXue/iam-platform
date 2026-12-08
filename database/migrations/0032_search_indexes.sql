-- Faster console search: trigram indexes for the ILIKE '%q%' user/group lookups
-- plus a few status/audit indexes used by list pages.
CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE INDEX IF NOT EXISTS idx_iam_user_username_trgm
    ON iam.iam_user USING gin (username gin_trgm_ops);
CREATE INDEX IF NOT EXISTS idx_iam_user_display_trgm
    ON iam.iam_user USING gin (display_name gin_trgm_ops);
CREATE INDEX IF NOT EXISTS idx_iam_user_email_trgm
    ON iam.iam_user USING gin ((COALESCE(email, '')) gin_trgm_ops);
CREATE INDEX IF NOT EXISTS idx_iam_user_employee_trgm
    ON iam.iam_user USING gin ((COALESCE(employee_id, '')) gin_trgm_ops);

CREATE INDEX IF NOT EXISTS idx_iam_user_status ON iam.iam_user (status);
CREATE INDEX IF NOT EXISTS idx_iam_group_type_status ON iam.iam_group (group_type, status);
CREATE INDEX IF NOT EXISTS idx_iam_group_code_trgm ON iam.iam_group USING gin (code gin_trgm_ops);
CREATE INDEX IF NOT EXISTS idx_iam_group_name_trgm ON iam.iam_group USING gin (name gin_trgm_ops);
CREATE INDEX IF NOT EXISTS idx_iam_audit_actor ON iam.iam_audit_log (actor);
CREATE INDEX IF NOT EXISTS idx_iam_audit_action ON iam.iam_audit_log (action);
