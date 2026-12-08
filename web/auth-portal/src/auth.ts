/**
 * Backwards-compatible entry point: the implementation was split into
 * src/auth/{storage,oidc,session}.ts. Existing imports of `./auth` keep working.
 */
export * from './auth/index'
