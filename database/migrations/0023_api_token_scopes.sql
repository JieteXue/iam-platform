-- GitHub-style fine-grained tokens: a token can be limited to the platforms it
-- is meant for. An empty list means "every platform this person administers".
ALTER TABLE iam.iam_api_token
    ADD COLUMN IF NOT EXISTS platform_ids uuid[] NOT NULL DEFAULT '{}';
