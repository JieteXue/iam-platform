-- Query-shape indexes found by the 2026-12 data-layer sweep.
-- Audit console filters by the platform embedded in the detail payload.
CREATE INDEX IF NOT EXISTS idx_iam_audit_platform
    ON iam.iam_audit_log ((lower(detail->>'platform_id')));

-- The outbox worker claims by status ordered by id; the table is append-only
-- and grows with every mutation, so keep the claim scan off a seq scan.
CREATE INDEX IF NOT EXISTS idx_iam_outbox_status_id
    ON iam.iam_outbox_event (status, id);

-- session_device rows are keyed by Keycloak session and pruned by age.
CREATE INDEX IF NOT EXISTS idx_iam_session_device_updated
    ON iam.session_device (updated_at);
