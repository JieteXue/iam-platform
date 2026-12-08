-- Personal access tokens for the command line. A token authenticates as its
-- owner exactly like a browser session (same /me and /platform-admin rights),
-- so a platform administrator can drive iamctl from their own machine without
-- copying a browser token. Only a hash is stored; the secret is shown once.
CREATE TABLE IF NOT EXISTS iam.iam_api_token (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      uuid NOT NULL REFERENCES iam.iam_user(id) ON DELETE CASCADE,
    name         varchar(100) NOT NULL DEFAULT '',
    prefix       varchar(20) NOT NULL DEFAULT '',
    secret_hash  text NOT NULL UNIQUE,
    created_at   timestamptz NOT NULL DEFAULT now(),
    last_used_at timestamptz,
    expires_at   timestamptz,
    revoked_at   timestamptz
);

CREATE INDEX IF NOT EXISTS iam_api_token_user_idx ON iam.iam_api_token (user_id);
