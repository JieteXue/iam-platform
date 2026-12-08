ALTER TABLE iam.iam_outbox_event
    ADD COLUMN IF NOT EXISTS claimed_at timestamptz;

CREATE INDEX IF NOT EXISTS idx_iam_outbox_claim
    ON iam.iam_outbox_event (status, id);
