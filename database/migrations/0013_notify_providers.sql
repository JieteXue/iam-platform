-- Database-managed delivery providers. Today only SMTP is supported; the
-- `type` discriminator leaves room for SMS/webhook providers later.
CREATE TABLE IF NOT EXISTS iam.iam_notify_provider (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  name varchar(100) NOT NULL UNIQUE,
  type varchar(20) NOT NULL DEFAULT 'smtp' CHECK (type IN ('smtp')),
  platform_id uuid REFERENCES iam.iam_platform(id) ON DELETE CASCADE, -- NULL = global default
  config jsonb NOT NULL DEFAULT '{}'::jsonb, -- {host, port, username, password, from, tls}
  enabled boolean NOT NULL DEFAULT true,
  created_by varchar(200) NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_iam_notify_provider_platform
  ON iam.iam_notify_provider (platform_id, enabled);
