-- GitHub credential vault: one authorization gives identity + a public_repo
-- token used to star repositories on the user's behalf.
CREATE TABLE IF NOT EXISTS iam.iam_github_identity (
    user_id            uuid PRIMARY KEY REFERENCES iam.iam_user(id) ON DELETE CASCADE,
    github_id          bigint NOT NULL,
    github_login       text NOT NULL,
    access_token       bytea NOT NULL,
    refresh_token      bytea,
    access_expires_at  timestamptz,
    refresh_expires_at timestamptz,
    scopes             text NOT NULL DEFAULT '',
    needs_reconnect    boolean NOT NULL DEFAULT false,
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now(),
    last_used_at       timestamptz
);

-- One GitHub account may be linked to at most one IAM user.
CREATE UNIQUE INDEX IF NOT EXISTS uq_iam_github_identity_github
    ON iam.iam_github_identity (github_id);

-- OAuth state is single-use and short lived (10 minutes, enforced in queries).
CREATE TABLE IF NOT EXISTS iam.iam_github_oauth_state (
    state      text PRIMARY KEY,
    user_id    uuid NOT NULL REFERENCES iam.iam_user(id) ON DELETE CASCADE,
    return_to  text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    used_at    timestamptz
);

CREATE INDEX IF NOT EXISTS idx_iam_github_oauth_state_created
    ON iam.iam_github_oauth_state (created_at);

-- Repositories a user may star through IAM (allow-list).
CREATE TABLE IF NOT EXISTS iam.iam_github_repo (
    owner      text NOT NULL,
    name       text NOT NULL,
    created_by text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (owner, name)
);
