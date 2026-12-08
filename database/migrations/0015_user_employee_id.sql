-- Internal self-registration collects the staff number ("工号") from Keycloak's
-- user profile; store it for access reviews, exports and SCIM.
ALTER TABLE iam.iam_user
    ADD COLUMN IF NOT EXISTS employee_id varchar(64);

CREATE UNIQUE INDEX IF NOT EXISTS uq_iam_user_employee_id
    ON iam.iam_user (employee_id) WHERE employee_id IS NOT NULL;
