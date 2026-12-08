import { useEffect, useState } from 'react'
import { toast } from 'sonner'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { api, type FilterTemplate } from '../../admin/api'
import { Dialog, DialogContent, DialogTitle } from '../../components/ui/dialog'
import { Input } from '../../components/ui/input'
import { AddButton, Empty, MiniButton, PillButton, SkeletonRows } from '../../admin/ui'
import { FilterBuilder } from '../../admin/filter/lazy'
import { describeFilter } from '../../admin/filter/summary'
import { emptyFilter, isEmptyFilter, normalizeLegacy as normalizeFilter, type FilterGroup } from '../../admin/filter/types'

export function FilterTemplates() {
  const queryClient = useQueryClient()
  const templatesQuery = useQuery({ queryKey: ['templates'], queryFn: () => api.groupFilterTemplates() })
  const items = templatesQuery.data?.items ?? (templatesQuery.isLoading ? null : [])
  const [groups, setGroups] = useState<{ id: string; name: string; code: string }[]>([])
  const [platforms, setPlatforms] = useState<{ id: string; name: string; code: string }[]>([])
  const [editing, setEditing] = useState<null | { id?: string }>(null)
  const [name, setName] = useState('')
  const [filter, setFilter] = useState<FilterGroup>(emptyFilter())
  const [preview, setPreview] = useState<{ count: number | null; names: string[] }>({ count: null, names: [] })
  const [busy, setBusy] = useState(false)
  const [deleteTarget, setDeleteTarget] = useState<FilterTemplate | null>(null)

  useEffect(() => {
    api.adminGlobalGroups().then((p) => setGroups((p.items ?? []).map((g) => ({ id: g.id, name: g.name, code: g.code })))).catch(() => {})
    api.myPlatforms().then((p) => setPlatforms((p.items ?? []).map((x) => ({ id: x.id, name: x.name, code: x.code })))).catch(() => {})
  }, [])

  useEffect(() => {
    if (!editing || isEmptyFilter(filter)) { setPreview({ count: 0, names: [] }); return }
    const t = window.setTimeout(() => {
      api.adminPreviewMemberFilter(filter)
        .then((p) => setPreview({ count: p.total, names: p.items.slice(0, 6).map((u) => u.display_name || u.username) }))
        .catch(() => setPreview({ count: null, names: [] }))
    }, 400)
    return () => window.clearTimeout(t)
  }, [editing, filter])

  const openNew = () => { setEditing({}); setName(''); setFilter(emptyFilter()); setPreview({ count: 0, names: [] }) }
  const openEdit = (t: FilterTemplate) => { setEditing({ id: t.id }); setName(t.name); setFilter(normalizeFilter(t.member_filter)); setPreview({ count: null, names: [] }) }

  const save = async () => {
    if (!editing || !name.trim() || isEmptyFilter(filter)) return
    setBusy(true)
    try {
      if (editing.id) {
        const current = items?.find((x) => x.id === editing.id)
        if (current && current.name !== name.trim()) await api.adminRenameFilterTemplate(editing.id, name.trim())
      }
      await api.adminCreateFilterTemplate(name.trim(), filter)
      toast.success('Template saved')
      setEditing(null)
      await queryClient.invalidateQueries({ queryKey: ['templates'] })
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not save the template')
    } finally {
      setBusy(false)
    }
  }

  const remove = async () => {
    if (!deleteTarget) return
    try {
      await api.adminDeleteFilterTemplate(deleteTarget.id)
      toast.success('Template deleted')
      setDeleteTarget(null)
      await queryClient.invalidateQueries({ queryKey: ['templates'] })
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not delete the template')
    }
  }

  return (
    <div className="space-y-4">
      <div className="flex items-center gap-2">
        <span className="text-[11px] text-[#6e6e73]">{items?.length ?? 0} templates</span>
        <div className="ml-auto"><AddButton label="New template" onClick={openNew} /></div>
      </div>
      <div data-kind="dark" className="glass glass-card overflow-hidden">
        {items === null ? <SkeletonRows rows={4} /> : items.length === 0 ? (
          <Empty>No templates yet. Save a rule from any smart group, or create one here.</Empty>
        ) : items.map((t) => (
          <div key={t.id} className="flex items-center gap-3 border-t border-white/[0.05] px-4 py-3 first:border-t-0">
            <div className="min-w-0 flex-1">
              <div className="truncate text-[13px] text-white">{t.name}</div>
              <div className="truncate text-[11px] text-[#6e6e73]">{describeFilter(t.member_filter, { groups, platforms })}</div>
            </div>
            <MiniButton onClick={() => openEdit(t)}>Edit</MiniButton>
            <MiniButton danger onClick={() => setDeleteTarget(t)}>Delete</MiniButton>
          </div>
        ))}
      </div>

      <Dialog open={Boolean(editing)} onOpenChange={(o) => { if (!o) setEditing(null) }}>
        <DialogContent sheet className="max-w-[640px] p-5">
          <DialogTitle>{editing?.id ? 'Edit template' : 'New template'}</DialogTitle>
          <div className="mt-3 space-y-2">
            <Input data-kind="dark" value={name} onChange={(e) => setName(e.target.value)} placeholder="Template name" className="h-10 text-[14px]" />
            <FilterBuilder value={filter} onChange={setFilter} refs={{ groups, platforms }} preview={preview} />
            {isEmptyFilter(filter) && <p className="text-[11px] text-[#ffb340]">Add at least one rule.</p>}
          </div>
          <div className="mt-5 flex justify-end gap-2 [&>button]:h-9 [&>button]:px-4 [&>button]:text-[14px]">
            <PillButton className="glass-inner" onClick={() => setEditing(null)}>Cancel</PillButton>
            <PillButton className="glass-inner" primary disabled={busy || !name.trim() || isEmptyFilter(filter)} onClick={() => void save()}>Save</PillButton>
          </div>
        </DialogContent>
      </Dialog>

      <Dialog open={Boolean(deleteTarget)} onOpenChange={(o) => { if (!o) setDeleteTarget(null) }}>
        <DialogContent className="max-w-[420px] p-5">
          <DialogTitle>Delete template?</DialogTitle>
          <p className="mt-1 text-[12px] leading-relaxed text-[#8e8e93]">
            “{deleteTarget?.name}” will be removed. Groups already using its rule are not affected.
          </p>
          <div className="mt-5 flex justify-end gap-2 [&>button]:h-9 [&>button]:px-4 [&>button]:text-[14px]">
            <PillButton className="glass-inner" onClick={() => setDeleteTarget(null)}>Cancel</PillButton>
            <PillButton destructive onClick={() => void remove()}>Delete</PillButton>
          </div>
        </DialogContent>
      </Dialog>
    </div>
  )
}
