-- Keycloak user sessions carry no User-Agent, so the browser that signed in
-- reports its own so the console can name the device behind each session.
CREATE TABLE IF NOT EXISTS iam.session_device (
    session_id text PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES iam.iam_user(id) ON DELETE CASCADE,
    user_agent text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS session_device_user_idx ON iam.session_device (user_id);
