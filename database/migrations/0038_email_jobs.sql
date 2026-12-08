-- Durable transactional email queue. The rendered body is sealed with
-- NOTIFY_SECRET_KEY_FILE (AES-256-GCM) because invitation links carry a
-- single-use token; it is cleared once the message is sent or given up on.
CREATE TABLE IF NOT EXISTS iam.iam_email_job (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    kind            text NOT NULL,
    platform_id     uuid REFERENCES iam.iam_platform(id) ON DELETE SET NULL,
    to_email        text NOT NULL,
    subject         text NOT NULL,
    body_enc        bytea,
    status          text NOT NULL DEFAULT 'pending'
                    CHECK (status IN ('pending', 'sending', 'sent', 'failed')),
    attempts        int NOT NULL DEFAULT 0,
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    last_error      text NOT NULL DEFAULT '',
    created_at      timestamptz NOT NULL DEFAULT now(),
    sent_at         timestamptz
);

CREATE INDEX IF NOT EXISTS idx_iam_email_job_claim
    ON iam.iam_email_job (status, next_attempt_at);
CREATE INDEX IF NOT EXISTS idx_iam_email_job_created
    ON iam.iam_email_job (created_at);
