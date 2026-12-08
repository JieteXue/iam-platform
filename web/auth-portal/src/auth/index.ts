/**
 * Public auth surface. Importers keep using `from '../auth'` / `from './auth'`;
 * internals live in storage.ts (config + token state), oidc.ts (OIDC/link
 * flows) and session.ts (current user, fetch, logout).
 */

export { authMode, isOIDC, isAuthenticated, subscribe } from './storage'
export {
  beginLogin,
  completeLogin,
  beginGitHubLink,
  completeGitHubLink,
  takeLinkResult,
  type LoginOptions,
  type LinkResult,
} from './oidc'
export { currentUser, useSessionUser, authorizedFetch, logout, accountConsoleURL, type SessionUser } from './session'
