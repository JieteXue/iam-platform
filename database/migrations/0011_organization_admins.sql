-- Delegated organization administrators (a subset of platform administration).
-- A grant covers one organization, optionally its whole subtree.
CREATE TABLE IF NOT EXISTS iam.iam_organization_admin (
    org_id             uuid NOT NULL REFERENCES iam.iam_organization(id) ON DELETE CASCADE,
    user_id            uuid NOT NULL REFERENCES iam.iam_user(id) ON DELETE CASCADE,
    include_descendants boolean NOT NULL DEFAULT true,
    granted_by         varchar(200) NOT NULL DEFAULT '',
    created_at         timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (org_id, user_id)
);

CREATE INDEX IF NOT EXISTS idx_iam_org_admin_user
    ON iam.iam_organization_admin (user_id);
