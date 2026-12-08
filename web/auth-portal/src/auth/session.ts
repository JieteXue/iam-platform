/**
 * Session surface used by the UI: current user, authorized fetch, logout and
 * the Keycloak account-console link.
 */

import { useEffect, useReducer } from 'react'
import { clearTokens, clientID, getTokens, isOIDC, issuerBase, parseJwt, redirectURI, subscribe } from './storage'
import { getMetadata, refreshTokens } from './oidc'

export interface SessionUser {
  name: string
  sub?: string
}

export function currentUser(): SessionUser | null {
  const tokens = getTokens()
  if (!isOIDC() || !tokens) return null
  const claims = parseJwt(tokens.id_token) ?? parseJwt(tokens.access_token)
  if (!claims) return { name: '已登录' }
  return {
    name: (claims.preferred_username as string) || (claims.email as string) || '已登录',
    sub: claims.sub as string | undefined,
  }
}

export function useSessionUser(): SessionUser | null {
  const [, force] = useReducer((x: number) => x + 1, 0)
  useEffect(() => subscribe(force), [])
  return currentUser()
}

/** Keycloak account console: edit name, student/staff ID and email. */
export function accountConsoleURL(): string {
  return `${issuerBase()}/account/`
}

export async function authorizedFetch(input: RequestInfo | URL, init: RequestInit = {}): Promise<Response> {
  const doFetch = () => {
    const headers = new Headers(init.headers)
    if (typeof navigator !== 'undefined' && navigator.userAgent) {
      headers.set('X-Client-User-Agent', navigator.userAgent)
    }
    if (isOIDC()) {
      const token = getTokens()?.access_token
      if (token) headers.set('Authorization', `Bearer ${token}`)
    } else {
      const devUser = window.localStorage.getItem('iam.dev.user')
      headers.set('X-IAM-Actor', devUser || 'console-admin')
      if (devUser) headers.set('X-IAM-Dev-User', devUser)
    }
    return fetch(input, { ...init, headers })
  }
  let res = await doFetch()
  if (res.status === 401 && isOIDC() && (await refreshTokens())) res = await doFetch()
  if (res.status === 401 && isOIDC()) {
    clearTokens()
    // The session ended elsewhere (signed out on another page/device). Leave
    // the console for sign-in instead of showing a dead page.
    const hash = window.location.hash
    if (!hash.startsWith('#/login') && !hash.startsWith('#/verify')) {
      window.location.assign(window.location.origin + '/#/login?ended=1')
    }
  }
  return res
}

export async function logout(): Promise<void> {
  const token = getTokens()?.id_token
  let endSession: string | undefined
  try {
    endSession = (await getMetadata()).end_session_endpoint
  } catch {
    /* ignore */
  }
  clearTokens()
  if (!endSession) {
    window.location.assign(window.location.origin + '/')
    return
  }
  const url = new URL(endSession)
  url.searchParams.set('client_id', clientID)
  url.searchParams.set('post_logout_redirect_uri', redirectURI())
  if (token) url.searchParams.set('id_token_hint', token)
  window.location.assign(url.toString())
}
