import { useEffect, useState } from 'react'

export type View = 'login' | 'activate' | 'account' | 'admin' | 'docs' | 'verify' | 'status'

export type AdminRoute = { name: 'overview' | 'users' | 'global-groups' | 'groups' | 'templates' | 'platforms' | 'platform' | 'audit' | 'requests' | 'tokens' | 'applications' | 'sessions' | 'security' | 'notfound'; platformId?: string }

function parseRoute(): { view: View; code: string; admin: AdminRoute | null; docSection: string } {
  const hash = window.location.hash.replace(/^#\/?/, '')
  const [path, query = ''] = hash.split('?')
  const params = new URLSearchParams(query)

  if (path === 'admin' || path.startsWith('admin/')) {
    const seg = path.split('/')
    const name = seg[1] || 'overview'
    if (name === 'platforms') {
      return { view: 'admin', code: '', admin: { name: seg[2] ? 'platform' : 'platforms', platformId: seg[2] }, docSection: '' }
    }
    const known: AdminRoute['name'][] = ['overview', 'users', 'global-groups', 'groups', 'templates', 'audit', 'requests', 'tokens', 'applications', 'sessions', 'security']
    return { view: 'admin', code: '', admin: { name: known.includes(name as AdminRoute['name']) ? (name as AdminRoute['name']) : 'notfound' }, docSection: '' }
  }

  if (path === 'docs' || path.startsWith('docs/')) {
    return { view: 'docs', code: '', admin: null, docSection: path.split('/')[1] ?? '' }
  }
  if (path === 'verify') {
    return { view: 'verify', code: '', admin: null, docSection: '' }
  }
  if (path === 'status') {
    return { view: 'status', code: '', admin: null, docSection: '' }
  }
  if (path === 'me' || path.startsWith('me/')) {
    const seg = path.split('/')[1] ?? ''
    const target = ({ apps: 'applications', sessions: 'sessions', security: 'security' } as Record<string, string>)[seg] ?? 'overview'
    window.location.replace(`#/admin/${target}`)
    return { view: 'login', code: '', admin: null, docSection: '' }
  }
  const view: View = path === 'activate' || path === 'account' ? path : 'login'
  return { view, code: params.get('code') ?? '', admin: null, docSection: '' }
}

export function useRoute() {
  const [route, setRoute] = useState(parseRoute)
  useEffect(() => {
    const onChange = () => setRoute(parseRoute())
    window.addEventListener('hashchange', onChange)
    return () => window.removeEventListener('hashchange', onChange)
  }, [])
  return route
}

export const go = (hash: string) => {
  window.location.hash = hash
}
