-- Self-service join / activation channel: a platform-issued code lets people
-- register themselves, bound to their email address.

CREATE TABLE IF NOT EXISTS iam.iam_join_code (
    id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    platform_id        uuid NOT NULL REFERENCES iam.iam_platform(id) ON DELETE CASCADE,
    code               varchar(64) NOT NULL UNIQUE,
    name               varchar(200) NOT NULL DEFAULT '',
    default_role_ids   uuid[] NOT NULL DEFAULT '{}',
    group_ids          uuid[] NOT NULL DEFAULT '{}',
    max_uses           integer NOT NULL DEFAULT 0,   -- 0 = unlimited
    used_count         integer NOT NULL DEFAULT 0,
    require_approval   boolean NOT NULL DEFAULT true,
    enabled            boolean NOT NULL DEFAULT true,
    expires_at         timestamptz,
    created_by         varchar(200) NOT NULL DEFAULT '',
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_iam_join_code_platform ON iam.iam_join_code (platform_id, enabled);

CREATE TABLE IF NOT EXISTS iam.iam_join_registration (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    join_code_id   uuid NOT NULL REFERENCES iam.iam_join_code(id) ON DELETE CASCADE,
    email          varchar(255) NOT NULL,
    display_name   varchar(200) NOT NULL DEFAULT '',
    status         varchar(20) NOT NULL DEFAULT 'pending'
                   CHECK (status IN ('pending', 'activated', 'rejected')),
    user_id        uuid REFERENCES iam.iam_user(id) ON DELETE SET NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    activated_at   timestamptz,
    UNIQUE (join_code_id, email)
);

CREATE INDEX IF NOT EXISTS idx_iam_join_registration_email
    ON iam.iam_join_registration (lower(email), status);
