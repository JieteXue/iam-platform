-- Organization codes are already unique per scope (see 0006). The older
-- (tenant_id, code) uniqueness would prevent two platforms from reusing the
-- same department code, so it is dropped.
DROP INDEX IF EXISTS iam.uq_iam_organization_tenant_code;
