/**
 * OIDC flows: discovery, PKCE sign-in (incl. the registration form), the
 * authorization-code callback, silent token refresh and Keycloak's
 * client-initiated GitHub account linking.
 */

import {
  base64Url,
  challengeFor,
  clientID,
  getTokens,
  isOIDC,
  issuerBase,
  parseJwt,
  randomString,
  redirectURI,
  RETURN_KEY,
  STATE_KEY,
  storeTokens,
  VERIFIER_KEY,
  type Metadata,
} from './storage'

let metadata: Metadata | null = null
let refreshPromise: Promise<boolean> | null = null

const DISCOVERY_KEY = 'iam.oidc.discovery'

/**
 * Keycloak publishes absolute endpoint URLs under its own hostname. When the
 * portal is served from a second host (an alias domain, an internal name), a
 * browser fetch to that other origin is a cross-origin request — and the edge
 * CSP (`connect-src 'self'`) blocks it, which surfaces as "Failed to fetch".
 * Every endpoint is reachable through the same `/auth` path on this origin, so
 * rewrite foreign origins to ours. Same-origin URLs are left untouched.
 */
function sameOrigin(url: string | undefined): string | undefined {
  if (!url) return url
  try {
    const parsed = new URL(url)
    if (parsed.origin === window.location.origin) return url
    return window.location.origin + parsed.pathname + parsed.search
  } catch {
    return url
  }
}

function localise(meta: Metadata): Metadata {
  // The authorization endpoint must stay on Keycloak's canonical host: the
  // login form posts back there and its AUTH_SESSION cookie lives on that host.
  // Rewriting it to an alias makes Keycloak answer "Cookie not found".
  // Token/logout calls are plain fetches, so they can go through this origin's
  // /auth proxy and never hit the edge CSP (`connect-src 'self'`).
  return {
    ...meta,
    token_endpoint: sameOrigin(meta.token_endpoint) as string,
    end_session_endpoint: sameOrigin(meta.end_session_endpoint),
  }
}

export async function getMetadata(): Promise<Metadata> {
  if (metadata) return metadata
  // The discovery document is stable; cache it per tab so a full reload does
  // not spend a round trip before the token refresh can start.
  try {
    const raw = sessionStorage.getItem(DISCOVERY_KEY)
    if (raw) {
      const cached = JSON.parse(raw) as { at: number; meta: Metadata }
      if (cached.at && Date.now() - cached.at < 3_600_000 && cached.meta?.authorization_endpoint) {
        metadata = localise(cached.meta)
        return metadata
      }
    }
  } catch {
    /* ignore a corrupt cache */
  }
  const res = await fetch(`${issuerBase()}/.well-known/openid-configuration`, { credentials: 'omit' })
  if (!res.ok) throw new Error(`Identity service unreachable (${res.status})`)
  metadata = localise((await res.json()) as Metadata)
  try {
    sessionStorage.setItem(DISCOVERY_KEY, JSON.stringify({ at: Date.now(), meta: metadata }))
  } catch {
    /* storage may be full or blocked */
  }
  return metadata
}

export interface LoginOptions {
  /** Send the user straight to the Keycloak registration form. */
  register?: boolean
}

export async function beginLogin(returnTo = '#/account', opts: LoginOptions = {}): Promise<void> {
  if (!isOIDC()) {
    window.location.hash = returnTo
    return
  }
  const meta = await getMetadata()
  // Keycloak's /registrations endpoint validates PKCE like the authorization
  // endpoint, so send the same challenge and use it as the entry point.
  const endpoint = opts.register
    ? meta.authorization_endpoint.replace(/\/auth$/, '/registrations')
    : meta.authorization_endpoint
  const verifier = randomString(48)
  const state = randomString(24)
  sessionStorage.setItem(VERIFIER_KEY, verifier)
  sessionStorage.setItem(STATE_KEY, state)
  sessionStorage.setItem(RETURN_KEY, returnTo)

  const url = new URL(endpoint)
  url.searchParams.set('client_id', clientID)
  url.searchParams.set('response_type', 'code')
  url.searchParams.set('scope', 'openid profile email')
  url.searchParams.set('redirect_uri', redirectURI())
  url.searchParams.set('state', state)
  url.searchParams.set('code_challenge', await challengeFor(verifier))
  url.searchParams.set('code_challenge_method', 'S256')
  window.location.assign(url.toString())
}

function cleanCallbackURL() {
  const url = new URL(window.location.href)
  for (const key of ['code', 'state', 'session_state', 'error', 'error_description']) {
    url.searchParams.delete(key)
  }
  window.history.replaceState({}, document.title, url.pathname + url.hash)
}

export async function completeLogin(): Promise<boolean> {
  if (!isOIDC()) return false
  const params = new URLSearchParams(window.location.search)
  const code = params.get('code')
  const state = params.get('state')
  const oidcError = params.get('error')
  if (!code && !oidcError) return false

  const savedState = sessionStorage.getItem(STATE_KEY)
  const verifier = sessionStorage.getItem(VERIFIER_KEY)
  const returnTo = sessionStorage.getItem(RETURN_KEY) ?? '#/account'
  cleanCallbackURL()
  sessionStorage.removeItem(STATE_KEY)
  sessionStorage.removeItem(VERIFIER_KEY)
  sessionStorage.removeItem(RETURN_KEY)

  if (oidcError) throw new Error(params.get('error_description') || oidcError)
  if (!code || !state || !savedState || state !== savedState || !verifier) {
    // The code did not come from a flow this tab started: typically a Keycloak
    // self-registration or invitation link that redirects back here. Start a
    // fresh PKCE flow; the user usually still has a Keycloak SSO session, so it
    // returns at once with a code we can verify.
    await beginLogin('#/login')
    return true
  }

  const meta = await getMetadata()
  const body = new URLSearchParams({
    grant_type: 'authorization_code',
    client_id: clientID,
    code,
    redirect_uri: redirectURI(),
    code_verifier: verifier,
  })
  const res = await fetch(meta.token_endpoint, {
    method: 'POST',
    headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
    body,
  })
  if (!res.ok) throw new Error(`Could not exchange the authorization code (${res.status})`)
  const data = (await res.json()) as {
    access_token: string
    refresh_token?: string
    id_token?: string
    expires_in?: number
  }
  storeTokens({
    access_token: data.access_token,
    refresh_token: data.refresh_token,
    id_token: data.id_token,
    expires_at: Date.now() + (data.expires_in ?? 300) * 1000,
  })
  if (returnTo) window.location.hash = returnTo
  return true
}

export async function refreshTokens(): Promise<boolean> {
  const current = getTokens()
  if (!current?.refresh_token) return false
  if (refreshPromise) return refreshPromise
  refreshPromise = (async () => {
    try {
      const meta = await getMetadata()
      const body = new URLSearchParams({
        grant_type: 'refresh_token',
        client_id: clientID,
        refresh_token: current.refresh_token!,
      })
      const res = await fetch(meta.token_endpoint, {
        method: 'POST',
        headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
        body,
      })
      if (!res.ok) return false
      const data = (await res.json()) as {
        access_token: string
        refresh_token?: string
        id_token?: string
        expires_in?: number
      }
      const latest = getTokens() ?? current
      storeTokens({
        access_token: data.access_token,
        refresh_token: data.refresh_token ?? latest.refresh_token,
        id_token: data.id_token ?? latest.id_token,
        expires_at: Date.now() + (data.expires_in ?? 300) * 1000,
      })
      return true
    } catch {
      return false
    } finally {
      refreshPromise = null
    }
  })()
  return refreshPromise
}

const LINK_NONCE_KEY = 'iam.link.nonce'
const LINK_RESULT_KEY = 'iam.link.result'

export type LinkResult = 'ok' | 'error'

/**
 * Starts Keycloak's client-initiated account linking for GitHub. The user is
 * already signed in (there is a Keycloak SSO cookie), so Keycloak sends the
 * browser to GitHub and links the returned identity to that user.
 */
export async function beginGitHubLink(): Promise<void> {
  if (!isOIDC()) throw new Error('GitHub linking is not available in dev mode')
  const meta = await getMetadata()
  const endpoint = meta.authorization_endpoint.replace(/\/protocol\/openid-connect\/auth$/, '/broker/github/link')
  if (endpoint === meta.authorization_endpoint) throw new Error('Identity service did not expose a broker endpoint')
  const nonce = randomString(24)
  // Keycloak proves the link request belongs to this browser session with
  // hash = base64url(sha256(nonce + sessionId + clientId + provider)).
  const sid = parseJwt(getTokens()?.access_token)?.sid
  if (typeof sid !== 'string' || !sid) throw new Error('Session id unavailable; sign in again')
  const digest = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(nonce + sid + clientID + 'github'))
  const hash = base64Url(new Uint8Array(digest))
  sessionStorage.setItem(LINK_NONCE_KEY, nonce)
  const url = new URL(endpoint)
  url.searchParams.set('client_id', clientID)
  url.searchParams.set('redirect_uri', redirectURI())
  url.searchParams.set('nonce', nonce)
  url.searchParams.set('hash', hash)
  window.location.assign(url.toString())
}

/** Reads the outcome of a link round-trip once, then forgets it. */
export function takeLinkResult(): LinkResult | null {
  const value = sessionStorage.getItem(LINK_RESULT_KEY)
  if (value !== 'ok' && value !== 'error') return null
  sessionStorage.removeItem(LINK_RESULT_KEY)
  return value
}

/**
 * Handles the redirect back from Keycloak's broker. The nonce proves the
 * response belongs to the link we started; it is compared before anything is
 * shown to the user.
 */
export function completeGitHubLink(): boolean {
  const params = new URLSearchParams(window.location.search)
  const nonce = params.get('nonce')
  const error = params.get('error') || params.get('link_error')
  if (!nonce && !error) return false
  const expected = sessionStorage.getItem(LINK_NONCE_KEY)
  sessionStorage.removeItem(LINK_NONCE_KEY)
  const ok = Boolean(nonce && expected && nonce === expected && !error)
  sessionStorage.setItem(LINK_RESULT_KEY, ok ? 'ok' : 'error')
  for (const key of ['nonce', 'error', 'error_description', 'link_error', 'state', 'session_state', 'linked']) {
    params.delete(key)
  }
  const query = params.toString()
  window.history.replaceState({}, document.title, window.location.pathname + (query ? `?${query}` : '') + window.location.hash)
  if (ok) window.location.hash = '#/account'
  return true
}
