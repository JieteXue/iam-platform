import { useEffect, useState } from 'react'
import { toast } from 'sonner'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { api, type AuditEntry, type PlatformOIDC } from '../../../admin/api'
import { Dialog, DialogContent, DialogTitle } from '../../../components/ui/dialog'
import { Input } from '../../../components/ui/input'
import { Card, ErrorState, Loading, PillButton, Segmented } from '../../../admin/ui'
import { TabAccess } from './tab-access'
import { TabAdmins } from './tab-admins'
import { TabAudit } from './tab-audit'
import { TabOverview } from './tab-overview'
import { TabSignin } from './tab-signin'
import { TabIntegration } from './tab-integration'

export type PlatformTab = 'overview' | 'admins' | 'signin' | 'access' | 'audit' | 'integration'

/** Platform detail: one query set here, one file per tab for the rest. */
export function PlatformDetail({ platformId, currentUserId, globalAdmin, onRenamed }: {
  platformId: string
  currentUserId?: string
  globalAdmin?: boolean
  onRenamed?: () => void
}) {
  const [tab, setTab] = useState<PlatformTab>('overview')
  const [activity, setActivity] = useState<AuditEntry[] | null>(null)
  const [oidc, setOidc] = useState<PlatformOIDC | null>(null)
  const [renameOpen, setRenameOpen] = useState(false)
  const [renameValue, setRenameValue] = useState('')
  const [reloadTick, setReloadTick] = useState(0)
  const queryClient = useQueryClient()

  const summaryQuery = useQuery({ queryKey: ['platform-summary', platformId], queryFn: () => api.summary(platformId) })
  const bindingsQuery = useQuery({ queryKey: ['platform-bindings', platformId], queryFn: () => api.bindings(platformId) })
  const summary = summaryQuery.data ?? null
  const bindings = (bindingsQuery.data?.items ?? []).filter((x) => x.status === 'active')
  const bindingCount = bindings.length
  const detailError = summaryQuery.isError
    ? (summaryQuery.error instanceof Error ? summaryQuery.error.message : 'This platform could not be loaded')
    : ''

  const refresh = async () => {
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: ['platform-summary', platformId] }),
      queryClient.invalidateQueries({ queryKey: ['platform-owners', platformId] }),
      queryClient.invalidateQueries({ queryKey: ['platform-bindings', platformId] }),
    ])
    setReloadTick((n) => n + 1)
  }

  const refreshSummary = async () => {
    await queryClient.invalidateQueries({ queryKey: ['platform-summary', platformId] })
  }

  const isPrimary = Boolean(summary?.platform.primary_owner_id && summary.platform.primary_owner_id === currentUserId)

  useEffect(() => {
    void (async () => {
      try {
        const log = await api.audit('', { platformId, limit: 6 })
        setActivity(log.items ?? [])
      } catch {
        setActivity([])
      }
      try {
        setOidc(await api.platformOIDC(platformId))
      } catch {
        setOidc(null)
      }
    })()
  }, [platformId, reloadTick])

  if (!summary) {
    return detailError ? (
      <Card><ErrorState message={detailError} onRetry={() => void refresh()} /></Card>
    ) : (
      <Loading />
    )
  }

  return (
    <div className="space-y-6">
      <Segmented
        value={tab}
        onChange={(v) => setTab(v as PlatformTab)}
        options={[
          ['overview', 'Overview'],
          ['admins', 'Administrators'],
          ['signin', 'Sign-in'],
          ['access', 'Access'],
          ['integration', 'API integration'],
          ['audit', 'Audit'],
        ]}
      />

      {tab === 'overview' && (
        <TabOverview
          platformId={platformId}
          summary={summary}
          bindingCount={bindingCount}
          activity={activity}
          oidc={oidc}
          globalAdmin={globalAdmin}
          onRename={(name) => { setRenameValue(name); setRenameOpen(true) }}
        />
      )}

      {tab === 'admins' && (
        <TabAdmins platformId={platformId} currentUserId={currentUserId} isPrimary={isPrimary} />
      )}

      {tab === 'signin' && (
        <TabSignin platformId={platformId} isPrimary={isPrimary} globalAdmin={Boolean(globalAdmin)} oidc={oidc} setOidc={setOidc} onRefresh={refresh} />
      )}

      {tab === 'access' && (
        <TabAccess platformId={platformId} summary={summary} bindings={bindings} onRefresh={refreshSummary} />
      )}

      {tab === 'integration' && <TabIntegration platformId={platformId} />}

      {tab === 'audit' && <TabAudit platformId={platformId} />}

      <Dialog open={renameOpen} onOpenChange={setRenameOpen}>
        <DialogContent className="max-w-[420px] p-5">
          <DialogTitle>Rename platform</DialogTitle>
          <p className="mt-1 text-[11px] leading-relaxed text-[#8e8e93]">
            Shown in every console and in authorization sources. The code, the OIDC client and permission prefixes stay the same.
          </p>
          <div className="mt-3">
            <Input data-kind="dark" value={renameValue} onChange={(e) => setRenameValue(e.target.value)} className="glass glass-field glass-inner h-10 text-[14px]" />
          </div>
          <div className="mt-5 flex justify-end gap-2 [&>button]:h-9 [&>button]:px-4 [&>button]:text-[14px]">
            <PillButton className="glass-inner" onClick={() => setRenameOpen(false)}>Cancel</PillButton>
            <PillButton
              className="glass-inner"
              primary
              disabled={!renameValue.trim() || renameValue.trim() === summary.platform.name}
              onClick={() => {
                void (async () => {
                  try {
                    await api.renamePlatform(platformId, renameValue.trim())
                    toast.success('Platform renamed')
                    setRenameOpen(false)
                    await refreshSummary()
                    onRenamed?.()
                  } catch (err) {
                    toast.error(err instanceof Error ? err.message : 'Could not rename the platform')
                  }
                })()
              }}
            >
              Save
            </PillButton>
          </div>
        </DialogContent>
      </Dialog>
    </div>
  )
}
