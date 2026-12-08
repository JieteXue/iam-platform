-- Attribute sharing: a platform stores the user attributes it is allowed to
-- receive. NULL means "legacy": every attribute, Keycloak client untouched.
ALTER TABLE iam.iam_platform
    ADD COLUMN IF NOT EXISTS requested_attributes text[];

ALTER TABLE iam.iam_platform_request
    ADD COLUMN IF NOT EXISTS requested_attributes text[];

-- A platform owner can also ask a global administrator to change the field
-- list; that is a third kind of request.
ALTER TABLE iam.iam_platform_request
    DROP CONSTRAINT IF EXISTS iam_platform_request_kind_check;
ALTER TABLE iam.iam_platform_request
    ADD CONSTRAINT iam_platform_request_kind_check
    CHECK (kind IN ('platform', 'platform_admin', 'platform_attributes'));

-- "One pending request per person" must not block other kinds; scope it to new
-- platform applications only (the code index already is).
DROP INDEX IF EXISTS iam.iam_platform_request_pending_applicant;
CREATE UNIQUE INDEX IF NOT EXISTS iam_platform_request_pending_platform_applicant
    ON iam.iam_platform_request (applicant_user_id)
    WHERE status = 'pending' AND kind = 'platform';

-- One pending attribute change per platform at a time.
CREATE UNIQUE INDEX IF NOT EXISTS iam_platform_request_pending_attributes
    ON iam.iam_platform_request (target_platform_id)
    WHERE status = 'pending' AND kind = 'platform_attributes';
