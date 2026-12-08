-- Reusable smart-group rules ("templates") managed by IAM administrators.
CREATE TABLE IF NOT EXISTS iam.iam_group_filter_template (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name          text NOT NULL UNIQUE,
    member_filter jsonb NOT NULL,
    created_by    text NOT NULL DEFAULT '',
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now()
);
