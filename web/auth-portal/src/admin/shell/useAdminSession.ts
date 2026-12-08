import { useEffect, useMemo, useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { getJSON, type ProfileResponse } from '../../api'
import { api } from '../api'
import { useIsMobile } from '../ui'
import type { View } from './routes'

/**
 * Everything the console shell needs to know about who is looking at it:
 * identity, the platforms they administer, and the transient shell state
 * (command palette, mobile breakpoint, document title).
 */
export function useAdminSession(view: View) {
  const queryClient = useQueryClient()
  const [palette, setPalette] = useState(false)
  const mobileShell = useIsMobile()
  const platformsQuery = useQuery({
    queryKey: ['platforms'],
    queryFn: async () => {
      const page = await api.myPlatforms()
      return { items: page.items ?? [], globalAdmin: Boolean(page.global_admin) }
    },
  })
  const profileQuery = useQuery({
    queryKey: ['profile'],
    queryFn: () => getJSON<ProfileResponse>('/me/profile'),
  })
  const platforms = platformsQuery.data?.items ?? []
  const globalAdmin = platformsQuery.data?.globalAdmin ?? false
  const profile = profileQuery.data ?? null
  const error = platformsQuery.isError
    ? (platformsQuery.error instanceof Error ? platformsQuery.error.message : 'Could not load the console')
    : ''
  const refreshPlatforms = async () => {
    await queryClient.invalidateQueries({ queryKey: ['platforms'] })
  }
  const prefetchView = (id: string) => {
    if (id === 'templates') {
      void queryClient.prefetchQuery({ queryKey: ['templates'], queryFn: () => api.groupFilterTemplates() })
    }
  }

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault()
        setPalette((v) => !v)
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [])

  const title = useMemo(() => {
    if (view.name === 'platform') return platforms.find((p) => p.id === view.platformId)?.name ?? 'Platform'
    return {
      overview: 'Overview', users: 'Users', 'global-groups': 'Global groups', groups: 'Groups', templates: 'Templates', platforms: 'Platforms', audit: 'Audit log',
      requests: 'Requests', tokens: 'Command line', applications: 'Applications', sessions: 'Sessions', security: 'Security', notfound: 'Page not found',
    }[view.name]
  }, [view, platforms])

  useEffect(() => {
    window.scrollTo({ top: 0 })
    document.title = `${title ?? 'Console'} · IAM Console`
  }, [title, view.name, view.platformId])

  return { platforms, globalAdmin, profile, error, refreshPlatforms, prefetchView, palette, setPalette, mobileShell, title }
}
