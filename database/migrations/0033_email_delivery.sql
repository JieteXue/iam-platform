-- Per-recipient email rate limiting: one row per delivery attempt that was
-- allowed to send. The application reserves a row before handing the message
-- to SMTP and deletes it again if sending fails.
CREATE TABLE IF NOT EXISTS iam.iam_email_delivery (
    id       bigserial PRIMARY KEY,
    email    text NOT NULL,
    kind     text NOT NULL,
    subject  text NOT NULL DEFAULT '',
    sent_at  timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_iam_email_delivery_email_kind
    ON iam.iam_email_delivery (email, kind, sent_at DESC);
CREATE INDEX IF NOT EXISTS idx_iam_email_delivery_email
    ON iam.iam_email_delivery (email, sent_at DESC);
