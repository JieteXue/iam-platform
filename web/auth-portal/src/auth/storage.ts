/**
 * Shared auth primitives: build-time OIDC config, token persistence in
 * sessionStorage, subscriber fan-out and small crypto/JWT helpers.
 *
 * Every other module under src/auth/ imports from here; this file depends on
 * globals only, so the dependency direction stays one-way.
 */

const env = import.meta.env
export const authMode = (env.VITE_AUTH_MODE as string | undefined) ?? 'oidc'
const issuerPath = (env.VITE_OIDC_ISSUER as string | undefined) ?? '/auth/realms/main'
export const clientID = (env.VITE_OIDC_CLIENT_ID as string | undefined) ?? 'iam-admin-web'

const TOKEN_KEY = 'iam.portal.tokens'
export const VERIFIER_KEY = 'iam.portal.verifier'
export const STATE_KEY = 'iam.portal.state'
export const RETURN_KEY = 'iam.portal.return'

export interface Tokens {
  access_token: string
  refresh_token?: string
  id_token?: string
  expires_at: number
}

export interface Metadata {
  authorization_endpoint: string
  token_endpoint: string
  end_session_endpoint?: string
}

let tokens: Tokens | null = readTokens()
const listeners = new Set<() => void>()

function readTokens(): Tokens | null {
  try {
    const raw = sessionStorage.getItem(TOKEN_KEY)
    return raw ? (JSON.parse(raw) as Tokens) : null
  } catch {
    return null
  }
}

export function getTokens(): Tokens | null {
  return tokens
}

export function storeTokens(value: Tokens) {
  tokens = value
  sessionStorage.setItem(TOKEN_KEY, JSON.stringify(value))
  emit()
}

export function clearTokens() {
  tokens = null
  sessionStorage.removeItem(TOKEN_KEY)
  emit()
}

function emit() {
  listeners.forEach((fn) => fn())
}

export function subscribe(fn: () => void): () => void {
  listeners.add(fn)
  return () => listeners.delete(fn)
}

export const isOIDC = () => authMode === 'oidc'
export const isAuthenticated = () => !isOIDC() || tokens !== null

export function issuerBase(): string {
  return new URL(issuerPath, window.location.origin).toString().replace(/\/$/, '')
}

export function redirectURI(): string {
  return window.location.origin + '/'
}

export function base64Url(bytes: Uint8Array): string {
  let text = ''
  bytes.forEach((b) => (text += String.fromCharCode(b)))
  return btoa(text).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')
}

export function randomString(size = 32): string {
  const bytes = new Uint8Array(size)
  crypto.getRandomValues(bytes)
  return base64Url(bytes)
}

export async function challengeFor(verifier: string): Promise<string> {
  const digest = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(verifier))
  return base64Url(new Uint8Array(digest))
}

export function parseJwt(token?: string): Record<string, unknown> | null {
  if (!token) return null
  try {
    const payload = token.split('.')[1]
    const padded = payload.replace(/-/g, '+').replace(/_/g, '/').padEnd(Math.ceil(payload.length / 4) * 4, '=')
    const binary = atob(padded)
    const bytes = Uint8Array.from(binary, (c) => c.charCodeAt(0))
    return JSON.parse(new TextDecoder().decode(bytes)) as Record<string, unknown>
  } catch {
    return null
  }
}
