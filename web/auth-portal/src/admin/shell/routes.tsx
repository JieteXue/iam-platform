import { Component, lazy, Suspense, type ReactNode } from 'react'
import type { ProfileResponse } from '../../api'
import { Enter } from '../../lib/motion'
import type { Platform } from '../api'
import { Card, Icon, PillButton, SkeletonRows } from '../ui'
import { Overview } from './Overview'

export type ViewName = 'overview' | 'users' | 'global-groups' | 'groups' | 'templates' | 'platforms' | 'platform' | 'audit' | 'requests' | 'tokens' | 'applications' | 'sessions' | 'security' | 'notfound'
export type View = { name: ViewName; platformId?: string }

export const go = (hash: string) => {
  window.location.hash = hash
}

// A page that throws must not blank the whole console (that is what happened
// when the Finder crashed): show what broke and let the person recover.
export class PageBoundary extends Component<{ resetKey: string; children: ReactNode }, { error: Error | null }> {
  state = { error: null as Error | null }
  static getDerivedStateFromError(error: Error) {
    return { error }
  }
  componentDidUpdate(prev: { resetKey: string }) {
    if (prev.resetKey !== this.props.resetKey && this.state.error) this.setState({ error: null })
  }
  render() {
    if (!this.state.error) return this.props.children
    return (
      <Card>
        <div className="flex flex-col items-center gap-3 px-6 py-10 text-center">
          <span className="grid h-10 w-10 place-items-center rounded-full bg-[#ff453a]/12 text-[#ff8b84] ring-1 ring-[#ff453a]/20">
            <Icon name="alert" size={18} />
          </span>
          <div>
            <p className="text-[14px] font-medium text-white">This page hit an error</p>
            <p className="mx-auto mt-1 max-w-[420px] break-words text-[12px] leading-relaxed text-[#8e8e93]">{this.state.error.message}</p>
          </div>
          <div className="flex gap-2">
            <PillButton onClick={() => this.setState({ error: null })}>Try again</PillButton>
            <PillButton className="glass-inner" onClick={() => window.location.reload()}>Reload</PillButton>
          </div>
        </div>
      </Card>
    )
  }
}

// The rule editor pulls in react-querybuilder; keep it out of the initial
// console chunk and load it the first time someone opens a rule dialog.
const MyApplications = lazy(() => import('../../features/me').then((m) => ({ default: m.MyApplications })))
const MySessions = lazy(() => import('../../features/me').then((m) => ({ default: m.MySessions })))
const MySecurity = lazy(() => import('../../features/me').then((m) => ({ default: m.MySecurity })))
const APITokens = lazy(() => import('../../features/me').then((m) => ({ default: m.APITokens })))
const Users = lazy(() => import('../../features/users').then((m) => ({ default: m.Users })))
const FilterTemplates = lazy(() => import('../../features/templates').then((m) => ({ default: m.FilterTemplates })))
const Audit = lazy(() => import('../../features/audit').then((m) => ({ default: m.Audit })))
const PlatformDetail = lazy(() => import('../../features/platforms/detail').then((m) => ({ default: m.PlatformDetail })))
const GlobalGroups = lazy(() => import('../../features/global-groups').then((m) => ({ default: m.GlobalGroups })))
const Groups = lazy(() => import('../../features/groups').then((m) => ({ default: m.Groups })))
const Platforms = lazy(() => import('../../features/platforms/list').then((m) => ({ default: m.Platforms })))
const PlatformRequests = lazy(() => import('../../features/onboarding').then((m) => ({ default: m.PlatformRequests })))

function NotFound() {
  return (
    <Card>
      <div className="flex flex-col items-center gap-3 px-6 py-12 text-center">
        <span className="grid h-11 w-11 place-items-center rounded-full bg-white/[0.06] text-[#8e8e93] ring-1 ring-white/[0.08]">
          <Icon name="alert" size={20} />
        </span>
        <div>
          <p className="text-[15px] font-medium text-white">This page doesn&rsquo;t exist</p>
          <p className="mx-auto mt-1 max-w-[360px] text-[12px] leading-relaxed text-[#8e8e93]">
            The link may be mistyped or the page was moved. Head back to the overview to keep going.
          </p>
        </div>
        <PillButton onClick={() => go('#/admin')}>Back to Overview</PillButton>
      </div>
    </Card>
  )
}

export function ViewRoutes({ view, platforms, profile, globalAdmin, refreshPlatforms }: {
  view: View
  platforms: Platform[]
  profile: ProfileResponse | null
  globalAdmin: boolean
  refreshPlatforms: () => Promise<void>
}) {
  return (
    <PageBoundary resetKey={`${view.name}:${view.platformId ?? ''}`}>
    <Enter key={`${view.name}:${view.platformId ?? ''}`}>
    {view.name === 'overview' && <Overview globalAdmin={globalAdmin} platforms={platforms} />}
    {view.name === 'notfound' && <NotFound />}
    {view.name === 'users' && globalAdmin && <Suspense fallback={<SkeletonRows rows={6} />}><Users /></Suspense>}
    {view.name === 'global-groups' && globalAdmin && <Suspense fallback={<SkeletonRows rows={5} />}><GlobalGroups /></Suspense>}
    {view.name === 'templates' && globalAdmin && <Suspense fallback={<SkeletonRows rows={4} />}><FilterTemplates /></Suspense>}
    {view.name === 'groups' && <Suspense fallback={<SkeletonRows rows={5} />}><Groups platforms={platforms} /></Suspense>}
    {view.name === 'platforms' && <Suspense fallback={<SkeletonRows rows={4} />}><Platforms platforms={platforms} /></Suspense>}
    {view.name === 'platform' && view.platformId && (
      <Suspense fallback={<SkeletonRows rows={6} />}>
        <PlatformDetail
          platformId={view.platformId}
          currentUserId={profile?.user.id}
          globalAdmin={globalAdmin}
          onRenamed={() => void refreshPlatforms()}
        />
      </Suspense>
    )}
    {view.name === 'audit' && globalAdmin && <Suspense fallback={<SkeletonRows rows={5} />}><Audit platforms={platforms} /></Suspense>}
    {view.name === 'requests' && <Suspense fallback={<SkeletonRows rows={5} />}><PlatformRequests globalAdmin={globalAdmin} /></Suspense>}
    {view.name === 'tokens' && <Suspense fallback={<SkeletonRows rows={4} />}><APITokens /></Suspense>}
    {view.name === 'applications' && <Suspense fallback={<SkeletonRows rows={4} />}><MyApplications /></Suspense>}
    {view.name === 'sessions' && <Suspense fallback={<SkeletonRows rows={4} />}><MySessions /></Suspense>}
    {view.name === 'security' && <Suspense fallback={<SkeletonRows rows={4} />}><MySecurity /></Suspense>}
    </Enter>
    </PageBoundary>
  )
}
