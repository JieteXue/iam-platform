import { useEffect, useState } from 'react'
import { toast } from 'sonner'
import { api } from '../../../admin/api'
import { Input } from '../../../components/ui/input'
import { Switch } from '../../../components/ui/switch'
import { ActionToggleGroup, Card, Icon, MiniButton, PillButton, Row, Section, SkeletonRows } from '../../../admin/ui'

const VERBS = ['list', 'get', 'create', 'update', 'delete']
const VERB_ACTIONS = VERBS.map((value) => ({ value, label: value }))
type Resource = { type: string; verbs: string[] }

/** Register the standard /iam/v1 adapter so tokens can call this platform. */
export function TabIntegration({ platformId }: { platformId: string }) {
  const [baseUrl, setBaseUrl] = useState('')
  const [audience, setAudience] = useState('')
  const [profile, setProfile] = useState(false)
  const [resources, setResources] = useState<Resource[]>([])
  const [status, setStatus] = useState<'active' | 'disabled'>('active')
  const [newType, setNewType] = useState('')
  const [busy, setBusy] = useState(false)
  const [loading, setLoading] = useState(true)

  useEffect(() => {
    let alive = true
    void (async () => {
      setLoading(true)
      try {
        const it = await api.platformIntegration(platformId)
        if (!alive) return
        setBaseUrl(it.base_url ?? '')
        setAudience(it.audience ?? '')
        setProfile(Boolean(it.capabilities?.profile))
        setResources(it.capabilities?.resources ?? [])
        setStatus(it.status ?? 'active')
      } catch {
        if (alive) {
          setBaseUrl(''); setAudience(''); setProfile(false); setResources([]); setStatus('active')
        }
      } finally {
        if (alive) setLoading(false)
      }
    })()
    return () => { alive = false }
  }, [platformId])

  const setVerbs = (type: string, verbs: string[]) => {
    setResources((prev) => prev.map((r) => (r.type === type ? { ...r, verbs } : r)))
  }

  const addType = () => {
    const t = newType.trim()
    if (!t || resources.some((r) => r.type === t)) return
    setResources((prev) => [...prev, { type: t, verbs: ['list', 'get'] }])
    setNewType('')
  }

  const save = async () => {
    setBusy(true)
    try {
      const clean = resources.filter((r) => r.verbs.length > 0)
      await api.savePlatformIntegration(platformId, {
        base_url: baseUrl.trim(),
        audience: audience.trim(),
        status,
        capabilities: { profile, resources: clean },
      })
      toast.success('Integration saved')
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not save the integration')
    } finally {
      setBusy(false)
    }
  }

  const test = async () => {
    setBusy(true)
    try {
      const out = await api.testPlatformIntegration(platformId)
      if (out.ok) toast.success(`Reachable (HTTP ${out.status})`)
      else toast.error(`Platform answered HTTP ${out.status}`)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Could not reach the platform')
    } finally {
      setBusy(false)
    }
  }

  if (loading) {
    return (
      <Section title="API integration">
        <Card><SkeletonRows rows={4} /></Card>
      </Section>
    )
  }

  return (
    <>
      <Section
        title="API integration"
        hint="Expose IAM's standard platform API contract at {base_url}/iam/v1 so a personal token can call this platform through IAM."
      >
        <Card>
          <Row className="flex-col items-stretch gap-1.5">
            <label htmlFor="agent-base-url" className="text-[12px] font-medium text-[#a1a1a6]">Base URL</label>
            <Input
              id="agent-base-url"
              data-kind="dark"
              placeholder="https://calendar.example.org"
              value={baseUrl}
              onChange={(e) => setBaseUrl(e.target.value)}
              className="glass glass-field glass-inner h-10 text-[14px]"
            />
            <p className="text-[10.5px] leading-relaxed text-[#6e6e73]">HTTPS only. The adapter lives under this origin.</p>
          </Row>
          <Row className="flex-col items-stretch gap-1.5">
            <label htmlFor="agent-audience" className="text-[12px] font-medium text-[#a1a1a6]">Token audience</label>
            <Input
              id="agent-audience"
              data-kind="dark"
              placeholder="defaults to <code>-web"
              value={audience}
              onChange={(e) => setAudience(e.target.value)}
              className="glass glass-field glass-inner h-10 text-[14px]"
            />
            <p className="text-[10.5px] leading-relaxed text-[#6e6e73]">Keycloak client that receives the exchanged token.</p>
          </Row>
        </Card>
      </Section>

      <Section
        title="Capabilities"
        hint="Only the actions declared here can be granted to a token."
        action={
          <span className="text-[11px] tabular-nums text-[#6e6e73]">
            {resources.length} resource type{resources.length === 1 ? '' : 's'}
          </span>
        }
      >
        <Card>
          <Row>
            <div className="min-w-0 flex-1">
              <div className="text-[14px]">Profile endpoint</div>
              <div className="mt-0.5 text-[11px] text-[#6e6e73]">
                Expose <span className="font-mono text-[10.5px]">GET /iam/v1/profile</span>.
              </div>
            </div>
            <Switch checked={profile} aria-label="Profile endpoint" onCheckedChange={setProfile} />
          </Row>

          {resources.length === 0 ? (
            <Row className="items-start">
              <span className="grid h-7 w-7 shrink-0 place-items-center rounded-full bg-white/[0.06] text-[#8e8e93]">
                <Icon name="platform" size={14} />
              </span>
              <div className="min-w-0">
                <div className="text-[13px]">No resource types yet</div>
                <div className="mt-0.5 text-[11px] leading-relaxed text-[#6e6e73]">
                  Add a type below, then pick the verbs it implements.
                </div>
              </div>
            </Row>
          ) : resources.map((r) => (
            <Row key={r.type} className="flex-wrap gap-y-2">
              <div className="min-w-0 flex-1">
                <div className="truncate font-mono text-[13px] text-[#d1d1d6]">{r.type}</div>
                <div className="mt-0.5 text-[11px] text-[#6e6e73]">
                  {r.verbs.length} verb{r.verbs.length === 1 ? '' : 's'}
                </div>
              </div>
              <ActionToggleGroup
                actions={VERB_ACTIONS}
                value={r.verbs}
                onChange={(next) => setVerbs(r.type, next)}
                label={`${r.type} verbs`}
              />
              <MiniButton
                danger
                icon="trash"
                onClick={() => setResources((prev) => prev.filter((x) => x.type !== r.type))}
                className="h-6 px-2 text-[11px]"
              >
                Remove
              </MiniButton>
            </Row>
          ))}

          <Row className="gap-2">
            <Input
              data-kind="dark"
              placeholder="New resource type, e.g. event"
              value={newType}
              onChange={(e) => setNewType(e.target.value)}
              onKeyDown={(e) => { if (e.key === 'Enter') { e.preventDefault(); addType() } }}
              className="glass glass-field glass-inner h-9 flex-1 text-[13px]"
            />
            <MiniButton icon="plus" onClick={addType} disabled={!newType.trim()} className="h-8 px-3">
              Add type
            </MiniButton>
          </Row>
        </Card>
      </Section>

      <Section title="Status">
        <Card>
          <Row>
            <div className="min-w-0 flex-1">
              <div className="text-[14px]">Active</div>
              <div className="mt-0.5 text-[11px] text-[#6e6e73]">Disabled integrations refuse every token call.</div>
            </div>
            <Switch checked={status === 'active'} aria-label="Integration active" onCheckedChange={(on) => setStatus(on ? 'active' : 'disabled')} />
          </Row>
          <Row className="justify-end gap-2 py-2.5">
            <PillButton size="md" className="glass-inner" disabled={busy || !baseUrl.trim()} onClick={() => void test()}>
              Test connection
            </PillButton>
            <PillButton size="md" className="glass-inner" primary disabled={busy || !baseUrl.trim()} onClick={() => void save()}>
              Save
            </PillButton>
          </Row>
        </Card>
      </Section>
    </>
  )
}
