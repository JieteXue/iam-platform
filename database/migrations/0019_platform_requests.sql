-- Platform requests: anyone signed in may ask for a new platform. A global
-- administrator approves — which creates the platform, the super_admin role,
-- the applicant's ownership and the OIDC web client in one step — or rejects
-- with a note. Nothing is created before the approval.
CREATE TABLE IF NOT EXISTS iam.iam_platform_request (
    id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code               varchar(40) NOT NULL,
    name               varchar(200) NOT NULL,
    reason             text NOT NULL DEFAULT '',
    redirect_uris      text[] NOT NULL DEFAULT '{}',
    post_logout_uris   text[] NOT NULL DEFAULT '{}',
    applicant_user_id  uuid NOT NULL REFERENCES iam.iam_user(id) ON DELETE CASCADE,
    status             varchar(20) NOT NULL DEFAULT 'pending'
                       CHECK (status IN ('pending', 'approved', 'rejected')),
    reviewer_user_id   uuid REFERENCES iam.iam_user(id) ON DELETE SET NULL,
    review_note        text NOT NULL DEFAULT '',
    platform_id        uuid REFERENCES iam.iam_platform(id) ON DELETE SET NULL,
    -- The OIDC client is created on approval; its secret is handed to the
    -- applicant (platform owner) and never leaves the IAM database otherwise.
    oidc_client_id     varchar(120) NOT NULL DEFAULT '',
    oidc_client_secret text NOT NULL DEFAULT '',
    created_at         timestamptz NOT NULL DEFAULT now(),
    decided_at         timestamptz
);

-- One pending request per platform code, and one per applicant: a person must
-- wait for the decision instead of stacking duplicates.
CREATE UNIQUE INDEX IF NOT EXISTS iam_platform_request_pending_code
    ON iam.iam_platform_request (lower(code)) WHERE status = 'pending';
CREATE UNIQUE INDEX IF NOT EXISTS iam_platform_request_pending_applicant
    ON iam.iam_platform_request (applicant_user_id) WHERE status = 'pending';
CREATE INDEX IF NOT EXISTS iam_platform_request_status_idx
    ON iam.iam_platform_request (status, created_at DESC);
