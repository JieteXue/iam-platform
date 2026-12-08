-- Usernames keep the casing the person chose, but must stay unique ignoring
-- case (Keycloak enforces the same rule).
CREATE UNIQUE INDEX IF NOT EXISTS iam_user_username_lower_key
    ON iam.iam_user (lower(username));
