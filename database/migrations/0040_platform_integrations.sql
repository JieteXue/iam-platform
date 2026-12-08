-- Agent-facing platform API integrations. A platform registers a standard
-- adapter at {base_url}/iam/v1 and the resource types/verbs it implements; a
-- personal token then grants a subset of those actions. IAM proxies calls on
-- the user's behalf using a Keycloak token exchange.
CREATE TABLE IF NOT EXISTS iam.iam_platform_integration (
    platform_id  uuid PRIMARY KEY REFERENCES iam.iam_platform(id) ON DELETE CASCADE,
    base_url     text NOT NULL,
    audience     text NOT NULL DEFAULT '',
    capabilities jsonb NOT NULL DEFAULT '{}'::jsonb,
    status       text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
    created_by   uuid,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);

-- Per-token platform API grants: [{"platform_id":"…","actions":["*"]|["event.list"]}].
ALTER TABLE iam.iam_api_token
    ADD COLUMN IF NOT EXISTS integration_grants jsonb NOT NULL DEFAULT '[]'::jsonb;
