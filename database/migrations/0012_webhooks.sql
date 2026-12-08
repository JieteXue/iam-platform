-- Outbound webhook subscriptions for business platforms.

ALTER TABLE iam.iam_outbox_event
    ADD COLUMN IF NOT EXISTS platform_id uuid REFERENCES iam.iam_platform(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_iam_outbox_platform
    ON iam.iam_outbox_event (platform_id, id);

CREATE TABLE IF NOT EXISTS iam.iam_webhook (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    platform_id  uuid REFERENCES iam.iam_platform(id) ON DELETE CASCADE,
    url          text NOT NULL,
    secret       text NOT NULL,
    description  text NOT NULL DEFAULT '',
    events       text[] NOT NULL DEFAULT '{}',
    enabled      boolean NOT NULL DEFAULT true,
    max_retries  integer NOT NULL DEFAULT 5,
    created_by   varchar(200) NOT NULL DEFAULT '',
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_iam_webhook_scope
    ON iam.iam_webhook (platform_id, enabled);

CREATE TABLE IF NOT EXISTS iam.iam_webhook_delivery (
    id              bigserial PRIMARY KEY,
    webhook_id      uuid NOT NULL REFERENCES iam.iam_webhook(id) ON DELETE CASCADE,
    event_id        bigint NOT NULL,
    event_type      varchar(100) NOT NULL,
    payload         jsonb NOT NULL,
    status          varchar(20) NOT NULL DEFAULT 'pending'
                    CHECK (status IN ('pending', 'delivered', 'failed')),
    attempts        integer NOT NULL DEFAULT 0,
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    last_error      text NOT NULL DEFAULT '',
    response_status integer,
    created_at      timestamptz NOT NULL DEFAULT now(),
    delivered_at    timestamptz,
    UNIQUE (webhook_id, event_id)
);

CREATE INDEX IF NOT EXISTS idx_iam_webhook_delivery_pending
    ON iam.iam_webhook_delivery (status, next_attempt_at);

CREATE INDEX IF NOT EXISTS idx_iam_webhook_delivery_webhook
    ON iam.iam_webhook_delivery (webhook_id, id DESC);

-- Cursor so the webhook worker does not rescan the whole outbox.
CREATE TABLE IF NOT EXISTS iam.iam_worker_cursor (
    name  varchar(50) PRIMARY KEY,
    value bigint NOT NULL DEFAULT 0
);

INSERT INTO iam.iam_worker_cursor (name, value) VALUES ('webhook', 0)
ON CONFLICT (name) DO NOTHING;

-- Start the webhook cursor at the current outbox head: subscriptions added later
-- should not receive historical events.
UPDATE iam.iam_worker_cursor
SET value = COALESCE((SELECT MAX(id) FROM iam.iam_outbox_event), 0)
WHERE name = 'webhook' AND value = 0;
