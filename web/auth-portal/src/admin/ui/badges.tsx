import { cn } from '../../lib/utils'
import { avatarHue as hueOf } from '../../components/ui/avatar'
import { Icon } from './format'

export function Glyph({ name, seed }: { name: string; seed?: string }) {
  if (seed) {
    const hue = hueOf(seed)
    return (
      <span
        data-glyph=""
        className="grid h-7 w-7 shrink-0 place-items-center rounded-[8px]"
        style={{
          // The hue travels as a variable so the light theme can swap the
          // dark tinted tile for an iOS-style pale one without re-rendering.
          ['--glyph-h' as string]: String(hue),
          color: 'hsl(var(--glyph-h) 60% 78%)',
          background: 'hsl(var(--glyph-h) 32% 30% / 0.55)',
          boxShadow: 'inset 0 1px 0 rgba(255,255,255,0.12)',
        }}
      >
        <Icon name={name} size={15} />
      </span>
    )
  }
  return (
    <span className="grid h-7 w-7 shrink-0 place-items-center rounded-[8px] bg-white/[0.07] text-[#c7c7cc]">
      <Icon name={name} size={15} />
    </span>
  )
}

export function Chevron() {
  return <Icon name="chevron" size={14} className="shrink-0 text-[#5d5d63]" />
}

export function Status({ status }: { status: string }) {
  const tone =
    status === 'active' ? 'text-[#30d158]' :
    status === 'pending' ? 'text-[#ff9f0a]' :
    status === 'disabled' || status === 'rejected' ? 'text-[#ff453a]' : 'text-[#8e8e93]'
  return (
    <span className={cn('inline-flex items-center gap-1.5 text-[12px] capitalize', tone)}>
      <span className="h-1.5 w-1.5 rounded-full bg-current shadow-[0_0_6px_currentColor]" />
      {status}
    </span>
  )
}

/** One card, three columns, hairline dividers — iOS summary strip. */

export type AttributeLevelName = 'L1' | 'L2' | 'L3' | 'L4'

export interface AttributeGroupLike {
  key: string
  name: string
  name_en?: string
  attributes: { key: string; name: string; level: AttributeLevelName; claim?: string; description: string }[]
}

const LEVEL_STYLE: Record<string, string> = {
  L1: 'bg-[#30d158]/15 text-[#30d158]',
  L2: 'bg-[#0a84ff]/15 text-[#64a8ff]',
  L3: 'bg-[#ff9f0a]/15 text-[#ffb340]',
  L4: 'bg-white/[0.08] text-[#8e8e93]',
}

export function LevelBadge({ level }: { level: string }) {
  return (
    <span className={cn('rounded-full px-1.5 py-[1px] text-[10px] font-medium', LEVEL_STYLE[level] ?? LEVEL_STYLE.L4)}>
      {level}
    </span>
  )
}

// AttributePicker renders the catalog grouped by category. It is deliberately
// controlled: the caller owns the selected set so a pending approval can show
// the same UI read-only.

export function attributeNeedsApproval(groups: AttributeGroupLike[], selected: string[]) {
  const level = new Map<string, string>()
  for (const g of groups) for (const a of g.attributes) level.set(a.key, a.level)
  return selected.some((key) => level.get(key) === 'L2' || level.get(key) === 'L3')
}
