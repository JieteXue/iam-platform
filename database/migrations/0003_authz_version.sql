CREATE TABLE IF NOT EXISTS iam.iam_authz_version (
    id       boolean PRIMARY KEY DEFAULT true CHECK (id),
    version  bigint NOT NULL DEFAULT 1
);

INSERT INTO iam.iam_authz_version (id, version) VALUES (true, 1)
ON CONFLICT DO NOTHING;
