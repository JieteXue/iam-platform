-- GitHub-style fine-grained personal access tokens. A token carries a list of
-- granted scopes such as 'profile:read' or 'admin:write'. The sentinel '*'
-- marks a pre-existing token as "same as its owner" so migration does not
-- silently narrow anyone's automation.
ALTER TABLE iam.iam_api_token
    ADD COLUMN IF NOT EXISTS scopes text[] NOT NULL DEFAULT '{}';

-- Existing tokens (created before scopes existed) keep full owner-equivalent
-- access. New tokens are always written with an explicit, non-empty scope set.
UPDATE iam.iam_api_token SET scopes = ARRAY['*'] WHERE scopes = '{}';
