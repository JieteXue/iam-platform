-- Repo policy: the table now holds both exceptions, not only an allow-list.
--   kind = 'allow' : star only when GITHUB_STAR_ALLOW_ANY=false (strict mode)
--   kind = 'block' : never star, in either mode (emergency brake)
ALTER TABLE iam.iam_github_repo
    ADD COLUMN IF NOT EXISTS kind text NOT NULL DEFAULT 'allow';

ALTER TABLE iam.iam_github_repo
    DROP CONSTRAINT IF EXISTS iam_github_repo_kind_check;
ALTER TABLE iam.iam_github_repo
    ADD CONSTRAINT iam_github_repo_kind_check CHECK (kind IN ('allow', 'block'));

-- Per-user daily star budget: one row per user per day, incremented atomically
-- before the GitHub call so a retry loop cannot hammer the API.
CREATE TABLE IF NOT EXISTS iam.iam_github_star_quota (
    user_id uuid NOT NULL REFERENCES iam.iam_user(id) ON DELETE CASCADE,
    day     date NOT NULL,
    count   integer NOT NULL DEFAULT 0,
    PRIMARY KEY (user_id, day)
);
