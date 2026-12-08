-- Self-service onboarding: users may be provisioned on first OIDC login and
-- start in a pending state until an administrator approves them.

ALTER TABLE iam.iam_user DROP CONSTRAINT IF EXISTS iam_user_status_check;
ALTER TABLE iam.iam_user
    ADD CONSTRAINT iam_user_status_check CHECK (status IN ('active', 'disabled', 'pending'));

ALTER TABLE iam.iam_user
    ADD COLUMN IF NOT EXISTS email_verified boolean NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS provisioned_by varchar(50) NOT NULL DEFAULT 'admin',
    ADD COLUMN IF NOT EXISTS last_login_at timestamptz;

-- One account per email; linking by verified email relies on this invariant.
CREATE UNIQUE INDEX IF NOT EXISTS uq_iam_user_email
    ON iam.iam_user (lower(email)) WHERE email IS NOT NULL;

-- Platform invitations: created before the person registers, applied on the
-- first login that matches the invited email address.
CREATE TABLE IF NOT EXISTS iam.iam_invitation (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    email            varchar(255) NOT NULL,
    platform_id      uuid NOT NULL REFERENCES iam.iam_platform(id) ON DELETE CASCADE,
    group_ids        uuid[] NOT NULL DEFAULT '{}',
    role_ids         uuid[] NOT NULL DEFAULT '{}',
    status           varchar(20) NOT NULL DEFAULT 'pending'
                     CHECK (status IN ('pending', 'accepted', 'revoked', 'expired')),
    token_hash       text NOT NULL UNIQUE,
    expires_at       timestamptz NOT NULL,
    created_by       varchar(200) NOT NULL DEFAULT '',
    created_at       timestamptz NOT NULL DEFAULT now(),
    accepted_user_id uuid REFERENCES iam.iam_user(id) ON DELETE SET NULL,
    accepted_at      timestamptz
);

CREATE INDEX IF NOT EXISTS idx_iam_invitation_email
    ON iam.iam_invitation (lower(email), status);

CREATE INDEX IF NOT EXISTS idx_iam_invitation_platform
    ON iam.iam_invitation (platform_id, status);
