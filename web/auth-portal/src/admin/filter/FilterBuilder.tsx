import { useEffect, useMemo, useState } from 'react'
import { QueryBuilder, type Field, type OptionList, type RuleGroupType } from 'react-querybuilder'
import 'react-querybuilder/dist/query-builder.css'
import { type FilterGroup, type FilterRefs, REF_FIELDS } from './types'
import { parseDsl, stringifyDsl } from './dsl'
import { isEmptyFilter, normalizeLegacy } from './types'
import { api, type FilterTemplate } from '../api'
import { ruleErrorMessage } from '../api/errors'
import { cn } from '../../lib/utils'

const OP_LABELS: Record<string, string> = {
  contains: 'contains', not_contains: 'does not contain', equals: 'is', not_equals: 'is not',
  starts_with: 'starts with', ends_with: 'ends with', between: 'between',
  before: 'before', after: 'after', is_empty: 'is empty', is_not_empty: 'is not empty',
  is: 'is', is_not: 'is not',
}
const ops = (names: string[]): OptionList => names.map((name) => ({ name, label: OP_LABELS[name] ?? name }))
const TEXT_OPS = ['contains', 'not_contains', 'equals', 'not_equals', 'starts_with', 'ends_with', 'is_empty', 'is_not_empty']

const FIELDS: Field[] = [
  { name: 'username', label: 'Username', operators: ops(TEXT_OPS) },
  { name: 'display_name', label: 'Display name', operators: ops(TEXT_OPS) },
  { name: 'email', label: 'Email', operators: ops(TEXT_OPS) },
  { name: 'employee_id', label: 'Student / staff ID', operators: ops([...TEXT_OPS, 'between']) },
  { name: 'status', label: 'Status', operators: ops(['equals', 'not_equals']) },
  { name: 'created_at', label: 'Created date', operators: ops(['before', 'after', 'between']) },
  { name: 'in_group', label: 'Member of group', operators: ops(['is', 'is_not']) },
  { name: 'in_platform', label: 'Member of platform', operators: ops(['is', 'is_not']) },
  { name: 'has_role', label: 'Has role', operators: ops(['is', 'is_not']) },
]
const OPERATORS: OptionList = Object.keys(OP_LABELS).map((name) => ({ name, label: OP_LABELS[name] }))

function refOptions(field: string, refs: FilterRefs) {
  const list = field === 'in_group' ? refs.groups : field === 'in_platform' ? refs.platforms : refs.roles
  return (list ?? []).map((x) => ({ name: x.id, label: x.name }))
}

function GlassSelect({ options, value, onChange }: { options: OptionList; value: unknown; onChange: (v: string) => void }) {
  const list = (options as { name: string; label?: string }[]) ?? []
  return (
    <select className="rqb-select" value={String(value ?? '')} onChange={(e) => onChange(e.target.value)}>
      {list.map((o) => <option key={o.name} value={o.name}>{o.label ?? o.name}</option>)}
    </select>
  )
}

function GlassValueEditor(props: any) {
  const field = String(props.field)
  const operator = String(props.operator)
  const value = props.value
  if (field === 'status') {
    return (
      <select className="rqb-select" value={value ?? 'active'} onChange={(e) => props.handleOnChange(e.target.value)}>
        <option value="active">Active</option>
        <option value="disabled">Disabled</option>
      </select>
    )
  }
  if (REF_FIELDS.has(field)) {
    const options = refOptions(field, props.__refs ?? {})
    if (!options.length) return <input className="rqb-input" value={value ?? ''} placeholder="id" onChange={(e) => props.handleOnChange(e.target.value)} />
    return (
      <select className="rqb-select" value={value ?? ''} onChange={(e) => props.handleOnChange(e.target.value)}>
        <option value="">Choose…</option>
        {options.map((o) => <option key={o.name} value={o.name}>{o.label}</option>)}
      </select>
    )
  }
  if (operator === 'between') {
    const arr = Array.isArray(value) ? value : ['', '']
    return (
      <span className="rqb-between">
        <input className="rqb-input" value={arr[0] ?? ''} placeholder="from" onChange={(e) => props.handleOnChange([e.target.value, arr[1] ?? ''])} />
        <span className="rqb-between-sep">–</span>
        <input className="rqb-input" value={arr[1] ?? ''} placeholder="to" onChange={(e) => props.handleOnChange([arr[0] ?? '', e.target.value])} />
      </span>
    )
  }
  return <input className="rqb-input" value={value ?? ''} placeholder="value" onChange={(e) => props.handleOnChange(e.target.value)} />
}

function ActionPill({ label, onClick, kind }: { label: string; onClick: (e: any) => void; kind?: 'add' | 'remove' | 'move' }) {
  if (kind === 'remove') {
    return (
      <button type="button" className="rqb-iconbtn" title="Remove" aria-label="Remove" onClick={onClick}>
        <span aria-hidden>✕</span>
      </button>
    )
  }
  return (
    <button type="button" className="rqb-addbtn" onClick={onClick}>
      <span aria-hidden className="rqb-plus">+</span> {label}
    </button>
  )
}

type Props = {
  value: FilterGroup
  onChange: (q: FilterGroup) => void
  refs: FilterRefs
  preview?: { count: number | null; names: string[] }
  /** When set, templates are read/saved in this platform's scope. */
  platformId?: string
}

export function FilterBuilder({ value, onChange, refs, preview, platformId }: Props) {
  const [mode, setMode] = useState<'visual' | 'text'>('visual')
  const [text, setText] = useState(() => stringifyDsl(value, refs))
  const [error, setError] = useState('')
  const [templates, setTemplates] = useState<FilterTemplate[]>([])
  const [tplSave, setTplSave] = useState(false)
  const [tplName, setTplName] = useState('')
  const [tplError, setTplError] = useState('')
  const [tplManage, setTplManage] = useState(false)
  const [renamingId, setRenamingId] = useState('')
  const [renameName, setRenameName] = useState('')

  useEffect(() => {
    if (mode === 'text') setText(stringifyDsl(value, refs))
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [mode])

  const reloadTemplates = () => {
    api.groupFilterTemplates(platformId).then((r) => setTemplates(r.items ?? [])).catch(() => setTemplates([]))
  }
  useEffect(() => { reloadTemplates() }, [])

  const applyTemplate = (id: string) => {
    const t = templates.find((x) => x.id === id)
    if (t) onChange(normalizeLegacy(t.member_filter))
  }
  const saveTemplate = async () => {
    if (!tplName.trim()) { setTplError('Name is required'); return }
    // A platform template is validated by the API (422 on an empty rule).
    if (isEmptyFilter(value)) { setTplError('Add at least one rule before saving a template'); return }
    try {
      if (platformId) await api.platformCreateFilterTemplate(platformId, tplName.trim(), value)
      else await api.adminCreateFilterTemplate(tplName.trim(), value)
      setTplSave(false); setTplName(''); setTplError('')
      reloadTemplates()
    } catch (err) {
      setTplError(ruleErrorMessage(err, 'Could not save template'))
    }
  }

  const renameTemplate = async (t: FilterTemplate) => {
    if (!renameName.trim()) return
    setTplError('')
    try {
      if (t.platform_id && platformId) await api.platformRenameFilterTemplate(platformId, t.id, renameName.trim())
      else await api.adminRenameFilterTemplate(t.id, renameName.trim())
      setRenamingId(''); setRenameName('')
      reloadTemplates()
    } catch (err) {
      setTplError(err instanceof Error ? err.message : 'Could not rename template')
    }
  }

  const deleteTemplate = async (t: FilterTemplate) => {
    setTplError('')
    try {
      if (t.platform_id && platformId) await api.platformDeleteFilterTemplate(platformId, t.id)
      else await api.adminDeleteFilterTemplate(t.id)
      reloadTemplates()
    } catch (err) {
      setTplError(err instanceof Error ? err.message : 'Could not delete template')
    }
  }

  const controlElements = useMemo(() => ({
    valueEditor: (p: any) => <GlassValueEditor {...p} __refs={refs} />,
    fieldSelector: (p: any) => <GlassSelect options={p.options} value={p.value} onChange={p.handleOnChange} />,
    operatorSelector: (p: any) => <GlassSelect options={p.options} value={p.value} onChange={p.handleOnChange} />,
    combinatorSelector: (p: any) => (
      <span className="rqb-combinator">
        {(['and', 'or'] as const).map((c) => (
          <button
            key={c}
            type="button"
            className={String(p.value) === c ? 'is-active' : ''}
            onClick={() => p.handleOnChange(c)}
          >
            {c.toUpperCase()}
          </button>
        ))}
      </span>
    ),
    addRuleAction: (p: any) => <ActionPill label="Rule" kind="add" onClick={p.handleOnClick} />,
    addGroupAction: (p: any) => <ActionPill label="Group" kind="add" onClick={p.handleOnClick} />,
    removeRuleAction: (p: any) => <ActionPill label="Remove" kind="remove" onClick={p.handleOnClick} />,
    removeGroupAction: (p: any) => <ActionPill label="Remove" kind="remove" onClick={p.handleOnClick} />,
    notToggle: (p: any) => (
      <button
        type="button"
        className={`rqb-not${p.checked ? ' is-active' : ''}`}
        title="Negate this group"
        onClick={() => p.handleOnChange(!p.checked)}
      >
        NOT
      </button>
    ),
  }), [refs])

  return (
    <div className="rqb-glass">
      <div className="rqb-bar">
        <div className="rqb-mode">
          {(['visual', 'text'] as const).map((m) => (
            <button key={m} type="button" className={mode === m ? 'is-active' : ''} onClick={() => setMode(m)}>
              {m === 'visual' ? 'Builder' : 'Text'}
            </button>
          ))}
        </div>
        <select className="rqb-select rqb-template" value="" onChange={(e) => e.target.value && applyTemplate(e.target.value)} aria-label="Load a rule template">
          <option value="">Templates…</option>
          {templates.some((t) => !t.platform_id) && (
            <optgroup label="Global">
              {templates.filter((t) => !t.platform_id).map((t) => <option key={t.id} value={t.id}>{t.name}</option>)}
            </optgroup>
          )}
          {platformId && templates.some((t) => t.platform_id) && (
            <optgroup label="This platform">
              {templates.filter((t) => t.platform_id).map((t) => <option key={t.id} value={t.id}>{t.name}</option>)}
            </optgroup>
          )}
        </select>
        <button type="button" className="rqb-addbtn" onClick={() => { setTplSave((v) => !v); setTplError('') }}>
          {tplSave ? 'Cancel' : 'Save'}
        </button>
        {templates.length > 0 && (
          <button type="button" className="rqb-addbtn" onClick={() => setTplManage((v) => !v)}>
            {tplManage ? 'Done' : 'Manage'}
          </button>
        )}
        {preview && (
          <span className="rqb-count">
            {preview.count === null ? 'Checking…' : `${preview.count} ${preview.count === 1 ? 'person' : 'people'} match`}
          </span>
        )}
      </div>

      {tplSave && (
        <div className="mb-2 flex flex-wrap items-center gap-2 rounded-[10px] bg-white/[0.04] p-2 ring-1 ring-white/[0.05]">
          <input className="rqb-input min-w-0 flex-1" value={tplName} onChange={(e) => setTplName(e.target.value)} placeholder="Template name" />
          <button type="button" className="rqb-addbtn" onClick={() => void saveTemplate()}>Save template</button>
          {tplError && <span className="text-[11px] text-[#ff6961]">{tplError}</span>}
        </div>
      )}

      {tplManage && (
        <div className="mb-2 max-h-40 overflow-y-auto rounded-[10px] bg-white/[0.03] ring-1 ring-white/[0.05]">
          {templates.map((t) => (
            <div key={t.id} className="border-t border-white/[0.05] px-2.5 py-1.5 first:border-t-0">
              {renamingId === t.id ? (
                <div className="flex items-center gap-2">
                  <input className="rqb-input min-w-0 flex-1" value={renameName} onChange={(e) => setRenameName(e.target.value)} autoFocus />
                  <button type="button" className="rqb-addbtn" onClick={() => void renameTemplate(t)}>Save</button>
                  <button type="button" className="rqb-addbtn" onClick={() => { setRenamingId(''); setRenameName('') }}>Cancel</button>
                </div>
              ) : (
                <div className="flex items-center gap-2">
                  <div className="min-w-0 flex-1">
                    <div className="truncate text-[12px] text-[#d1d1d6]">{t.name}</div>
                    <div className="truncate text-[10px] text-[#6e6e73]">{stringifyDsl(normalizeLegacy(t.member_filter), refs) || 'No conditions'}</div>
                  </div>
                  <span className={cn('shrink-0 rounded-full px-1.5 py-[1px] text-[9px]', t.platform_id ? 'bg-[#0a84ff]/15 text-[#64b5ff]' : 'bg-white/[0.08] text-[#8e8e93]')}>
                    {t.platform_id ? 'Platform' : 'Global'}
                  </span>
                  <button type="button" className="rqb-iconbtn" title="Rename template" onClick={() => { setRenamingId(t.id); setRenameName(t.name) }}>
                    <span aria-hidden>✎</span>
                  </button>
                  <button type="button" className="rqb-iconbtn" title="Delete template" onClick={() => void deleteTemplate(t)}>
                    <span aria-hidden>✕</span>
                  </button>
                </div>
              )}
            </div>
          ))}
        </div>
      )}

      {mode === 'visual' ? (
        <div className="rqb-scroll">
          <QueryBuilder
            query={value as unknown as RuleGroupType}
            fields={FIELDS}
            operators={OPERATORS}
            controlElements={controlElements}
            onQueryChange={(q) => onChange(q as unknown as FilterGroup)}
            showNotToggle
            showCloneButtons={false}
            showLockButtons={false}
            resetOnFieldChange
          />
        </div>
      ) : (
        <div>
          <textarea
            value={text}
            onChange={(e) => {
              setText(e.target.value)
              try {
                const parsed = parseDsl(e.target.value, refs)
                setError('')
                onChange(parsed)
              } catch (err) {
                setError(err instanceof Error ? err.message : 'Could not parse')
              }
            }}
            spellCheck={false}
            rows={5}
            className="rqb-textarea"
            placeholder='employee_id starts_with "2024" and (email ends_with "@example.edu" or in_group is "class-a")'
          />
          {error
            ? <p className="rqb-hint rqb-error">{error}</p>
            : <p className="rqb-hint">Use and / or / not and brackets. Group, platform and role values use their code.</p>}
        </div>
      )}

      {preview && preview.names.length > 0 && (
        <p className="rqb-hint rqb-names">{preview.names.slice(0, 6).join(', ')}{preview.names.length > 6 ? ' …' : ''}</p>
      )}
    </div>
  )
}
