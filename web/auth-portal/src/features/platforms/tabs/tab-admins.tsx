import { useEffect, useState } from 'react'
import { toast } from 'sonner'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { api, type AdminUser, type PlatformOwner } from '../../../admin/api'
import { Dialog, DialogContent, DialogTitle } from '../../../components/ui/dialog'
import { AddButton, Avatar, Card, Empty, MiniButton, PillButton, Row, SearchField, SkeletonRows } from '../../../admin/ui'

const go = (hash: string) => {
  window.location.hash = hash
}

/** Administrators tab: who runs the platform and who can appoint the rest. */
export function TabAdmins({ platformId, currentUserId, isPrimary }: {
  platformId: string
  currentUserId?: string
  isPrimary: boolean
}) {
  const [adminDialogOpen, setAdminDialogOpen] = useState(false)
  const [adminQuery, setAdminQuery] = useState('')
  const [adminCandidates, setAdminCandidates] = useState<AdminUser[]>([])
  const [adminBusy, setAdminBusy] = useState(false)
  const queryClient = useQueryClient()
  const ownersQuery = useQuery({ queryKey: ['platform-owners', platformId], queryFn: () => api.owners(platformId) })
  const owners = ownersQuery.isLoading ? null : (ownersQuery.data?.items ?? [])

  const refreshAdmins = async () => {
    await queryClient.invalidateQueries({ queryKey: ['platform-owners', platformId] })
  }

  const addAdmin = async (u: AdminUser) => {
    setAdminBusy(true)
    try {
      await api.addPlatformAdmin(platformId, u.id)
      toast.success(`${u.display_name} is now an administrator`)
      setAdminDialogOpen(false)
      await refreshAdmins()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not add the administrator')
    } finally {
      setAdminBusy(false)
    }
  }

  const removeAdmin = async (o: PlatformOwner) => {
    setAdminBusy(true)
    try {
      await api.removePlatformAdmin(platformId, o.user_id)
      toast.success(`${o.display_name} is no longer an administrator`)
      await refreshAdmins()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not remove the administrator')
    } finally {
      setAdminBusy(false)
    }
  }

  const transferPrimary = async (o: PlatformOwner) => {
    setAdminBusy(true)
    try {
      await api.transferPrimaryOwner(platformId, o.user_id)
      toast.success(`${o.display_name} is now the primary administrator`, { description: 'You are an ordinary administrator now.' })
      await refreshAdmins()
      go('#/admin/platforms')
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not hand over')
    } finally {
      setAdminBusy(false)
    }
  }

  useEffect(() => {
    if (!adminDialogOpen || adminQuery.trim().length < 2) {
      setAdminCandidates([])
      return
    }
    const timer = window.setTimeout(() => {
      api.platformUsers(platformId, adminQuery.trim()).then((p) => setAdminCandidates(p.items.slice(0, 8))).catch(() => setAdminCandidates([]))
    }, 200)
    return () => window.clearTimeout(timer)
  }, [adminQuery, adminDialogOpen, platformId])

  return (
    <>
      <section>
        <div className="mb-1.5 flex items-center justify-between px-1">
          <span className="text-[11px] font-medium text-[#8e8e93]">Administrators</span>
          {isPrimary && <AddButton label="Add administrator" onClick={() => { setAdminQuery(''); setAdminCandidates([]); setAdminDialogOpen(true) }} />}
        </div>
        <Card>
          {owners === null ? <SkeletonRows rows={2} /> : owners.length === 0 ? <Empty>No administrator assigned</Empty> : owners.map((o) => (
            <Row key={o.user_id} className="group">
              <Avatar name={o.display_name || o.username} seed={o.username} size={28} />
              <div className="min-w-0 flex-1">
                <div className="flex items-center gap-2">
                  <span className="truncate text-[14px]">{o.display_name}{o.user_id === currentUserId ? ' · you' : ''}</span>
                  {o.primary && <span className="shrink-0 rounded-full bg-[#0a84ff]/15 px-2 py-[1px] text-[10px] text-[#64b5ff]">Primary</span>}
                </div>
                <div className="truncate text-[11px] text-[#8e8e93]">@{o.username}{o.email ? ` · ${o.email}` : ''}</div>
              </div>
              {isPrimary && !o.primary && (
                <div className="flex shrink-0 items-center gap-1.5 opacity-100 transition-opacity sm:opacity-0 sm:group-hover:opacity-100 sm:focus-within:opacity-100">
                  <MiniButton disabled={adminBusy} onClick={() => void transferPrimary(o)}>Make primary</MiniButton>
                  <MiniButton danger disabled={adminBusy} onClick={() => void removeAdmin(o)}>Remove</MiniButton>
                </div>
              )}
            </Row>
          ))}
        </Card>
        <p className="mt-1.5 px-1 text-[11px] leading-relaxed text-[#6e6e73]">
          {isPrimary
            ? 'You can appoint administrators, or hand the role over — which demotes you.'
            : 'Only the primary administrator can change this list.'}
        </p>
      </section>

      <Dialog open={adminDialogOpen} onOpenChange={(open) => { setAdminDialogOpen(open); if (!open) { setAdminQuery(''); setAdminCandidates([]) } }}>
        <DialogContent className="max-w-[440px] p-5">
          <DialogTitle>Add administrator</DialogTitle>
          <p className="mt-1 text-[11px] leading-relaxed text-[#8e8e93]">
            Administrators manage this platform's roles, permissions and groups. Only you, the primary administrator, can appoint or remove them.
          </p>
          <div className="mt-3">
            <SearchField nested value={adminQuery} onChange={setAdminQuery} placeholder="Search by name, username or email" />
          </div>
          <div className="mt-2 max-h-[300px] overflow-y-auto rounded-[10px] bg-white/[0.03]">
            {adminCandidates.length === 0 ? (
              <p className="px-3 py-4 text-center text-[12px] text-[#6e6e73]">Type at least two characters</p>
            ) : adminCandidates.map((u) => {
              const already = Boolean(owners?.some((o) => o.user_id === u.id))
              return (
                <div key={u.id} className="flex items-center gap-2.5 border-t border-white/[0.05] px-3 py-2 first:border-t-0">
                  <span className="grid h-6 w-6 place-items-center rounded-full bg-white/[0.08] text-[10px]">{u.display_name.slice(0, 1)}</span>
                  <div className="min-w-0 flex-1">
                    <div className="truncate text-[13px]">{u.display_name}</div>
                    <div className="truncate text-[11px] text-[#8e8e93]">@{u.username}{u.email ? ` · ${u.email}` : ''}</div>
                  </div>
                  <PillButton disabled={already || adminBusy} onClick={() => void addAdmin(u)}>
                    {already ? 'Administrator' : 'Add'}
                  </PillButton>
                </div>
              )
            })}
          </div>
          <div className="mt-5 flex justify-end [&>button]:h-9 [&>button]:px-4 [&>button]:text-[14px]">
            <PillButton className="glass-inner" onClick={() => setAdminDialogOpen(false)}>Done</PillButton>
          </div>
        </DialogContent>
      </Dialog>
    </>
  )
}
