import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import * as ToggleGroup from '@radix-ui/react-toggle-group'
import { cn } from '../../lib/utils'
import { Checkbox } from '../../components/ui/checkbox'
import { Icon } from './format'
import { AttributeGroupLike, LevelBadge } from './badges'

export function Segmented({ value, options, onChange }: { value: string; options: [string, string][]; onChange: (v: string) => void }) {
  // Radix needs non-empty values; "All" is the empty string in our call sites.
  const encode = (v: string) => (v === '' ? '__all' : v)
  const decode = (v: string) => (v === '__all' ? '' : v)

  const rootRef = useRef<HTMLDivElement>(null)
  const thumbRef = useRef<HTMLSpanElement>(null)
  const boxRef = useRef<HTMLSpanElement>(null)
  const prevBox = useRef<{ x: number; w: number } | null>(null)
  const [thumb, setThumb] = useState<{ x: number; w: number } | null>(null)

  const measure = () => {
    const root = rootRef.current
    if (!root) return
    const active = root.querySelector<HTMLElement>('[data-state="on"]')
    if (!active) {
      setThumb(null)
      return
    }
    const x = active.offsetLeft
    const w = active.offsetWidth
    // Same box: keep the identical object so no effect re-fires and interrupts
    // a travel that is still running.
    setThumb((prev) => (prev && prev.x === x && prev.w === w ? prev : { x, w }))
  }

  useLayoutEffect(() => {
    measure()
  }, [value, options.length])

  // iOS 26's indicator is liquid: it stretches past the track while it travels,
  // leads with its front edge, and relaxes with a small horizontal overshoot.
  // Scale only — the outer box owns position and width.
  const reduce = () => typeof window !== 'undefined' && window.matchMedia('(prefers-reduced-motion: reduce)').matches

  // One effect owns the move: travel of the box plus the liquid deform of the
  // glass inside it. Splitting them broke the deform — the travel ran first and
  // consumed the "previous box", so the deform always thought nothing had moved.
  useEffect(() => {
    const box = boxRef.current
    const glass = thumbRef.current
    if (!box || !thumb) return
    const prev = prevBox.current
    prevBox.current = thumb

    // First measurement: place the glass, nothing to animate from.
    if (prev === null) {
      box.style.width = `${thumb.w}px`
      box.style.transform = `translateX(${thumb.x}px)`
      return
    }

    const moved = prev.x !== thumb.x || prev.w !== thumb.w
    if (!moved) return

    if (reduce() || typeof box.animate !== 'function') {
      box.style.width = `${thumb.w}px`
      box.style.transform = `translateX(${thumb.x}px)`
      return
    }

    box.style.width = `${thumb.w}px`
    box.style.transform = `translateX(${thumb.x}px)`
    const travel = box.animate(
      [
        { width: `${prev.w}px`, transform: `translateX(${prev.x}px)` },
        { width: `${thumb.w}px`, transform: `translateX(${thumb.x}px)` },
      ],
      { duration: 320, easing: 'cubic-bezier(0.34, 1.4, 0.5, 1)' },
    )
    travel.onfinish = () => travel.cancel()

    if (glass && typeof glass.animate === 'function') {
      // Anchor the horizontal stretch at the trailing edge so the front leads.
      glass.style.transformOrigin = thumb.x >= prev.x ? 'left center' : 'right center'
      glass.animate(
        [
          { transform: 'scale(1, 1)' },
          // 28px tall × 1.34 ≈ 37.5px: it clears the 32px track by ~2.7px a side.
          { transform: 'scale(1.1, 1.34)', offset: 0.28 },
          { transform: 'scale(1.04, 1.12)', offset: 0.58 },
          { transform: 'scale(1.02, 1.0)', offset: 0.82 },
          { transform: 'scale(1, 1)' },
        ],
        { duration: 420, easing: 'cubic-bezier(0.34, 1.4, 0.5, 1)' },
      )
    }
  }, [thumb])

  useEffect(() => {
    const root = rootRef.current
    if (!root || typeof ResizeObserver === 'undefined') return
    const ro = new ResizeObserver(() => measure())
    ro.observe(root)
    for (const child of Array.from(root.children)) ro.observe(child)
    return () => ro.disconnect()
  }, [options.length])

  return (
    // On a phone a long segmented control scrolls sideways instead of squeezing
    // its labels; the track keeps its natural width.
    <div className="-mx-1 max-w-[calc(100%+8px)] overflow-x-auto px-1 py-1 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden">
    <ToggleGroup.Root
      ref={rootRef}
      type="single"
      value={encode(value)}
      onValueChange={(v) => onChange(decode(v))}
      aria-label="View"
      // UIKit metrics: 32pt tall, corner radius 8pt (0.25 × height), 2pt inset.
      data-seg="track"
      className="relative inline-flex shrink-0 rounded-[8px] bg-black/30 p-[2px] shadow-[inset_0_1px_2px_rgba(0,0,0,0.45)] ring-1 ring-white/[0.06]"
    >
      {thumb && (
        <span
          ref={boxRef}
          aria-hidden="true"
          className="pointer-events-none absolute bottom-[2px] left-0 top-[2px]"
        >
          {/* the deformable glass itself — stretches outside the track mid-travel */}
          <span
            ref={thumbRef}
            data-seg="thumb"
            className="absolute inset-0 rounded-[7px] bg-white/[0.16] ring-1 ring-white/25 backdrop-blur-md"
            style={{ boxShadow: '0 2px 10px rgba(0,0,0,0.45), inset 0 1px 0 rgba(255,255,255,0.32), inset 0 -1px 0 rgba(255,255,255,0.06)' }}
          />
        </span>
      )}
      {options.map(([v, label], i) => {
        const prevSelected = i > 0 && options[i - 1][0] === value
        return (
        <ToggleGroup.Item
          key={v || '__all'}
          value={encode(v)}
          className={cn(
            // 13pt semibold, 28pt inner height → 7pt inner radius (same 0.25 ratio).
            'relative z-10 whitespace-nowrap rounded-[7px] px-3 py-[6px] text-[13px] font-semibold leading-[16px] tracking-[-0.01em] transition-colors duration-200',
            'text-[#9a9aa0] hover:text-white data-[state=on]:text-white',
            'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#0a84ff]/40',
          )}
        >
          {label}
          {/* UIKit draws a hairline between segments, except next to the thumb. */}
          {i > 0 && !prevSelected && v !== value && (
            <span aria-hidden="true" className="absolute bottom-[6px] left-0 top-[6px] w-px bg-white/[0.12]" />
          )}
        </ToggleGroup.Item>
        )
      })}
    </ToggleGroup.Root>
    </div>
  )
}

/**
 * Multi-select capsule group (Radix ToggleGroup). Apple HIG: a selected state
 * must not rely on colour alone, so the chosen items carry a checkmark. Used
 * for the resource verbs in the API integration tab and the token's Platform API actions.
 */
export function ActionToggleGroup({ actions, value, onChange, label, disabled, className }: {
  actions: { value: string; label: string }[]
  value: string[]
  onChange: (next: string[]) => void
  label: string
  disabled?: boolean
  className?: string
}) {
  return (
    <ToggleGroup.Root
      type="multiple"
      value={value}
      onValueChange={onChange}
      aria-label={label}
      disabled={disabled}
      className={cn('flex flex-wrap gap-1.5', className)}
    >
      {actions.map((a) => {
        const on = value.includes(a.value)
        return (
          <ToggleGroup.Item
            key={a.value}
            value={a.value}
            className={cn(
              'inline-flex h-6 items-center gap-0.5 rounded-full px-2.5 text-[11px] font-semibold tracking-[-0.01em]',
              'transition-[background-color,color,transform] duration-200 ease-out active:scale-[0.97] motion-reduce:transition-none',
              'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#0a84ff]/45',
              on
                ? 'bg-[#0a84ff] text-white shadow-[inset_0_1px_0_rgba(255,255,255,0.28),0_3px_10px_rgba(10,132,255,0.28)]'
                : 'bg-white/[0.06] text-[#c7c7cc] ring-1 ring-white/[0.07] hover:bg-white/[0.1] hover:text-white',
              disabled && 'cursor-not-allowed opacity-40',
            )}
          >
            <Icon name="check" size={10} className={cn('transition-opacity duration-200', on ? 'opacity-100' : 'opacity-0')} />
            {a.label}
          </ToggleGroup.Item>
        )
      })}
    </ToggleGroup.Root>
  )
}

/** A failed load must not look like an empty list. */

export function SearchField({ value, onChange, placeholder, onFocus, shortcut, className, disabled, nested }: { value?: string; onChange?: (v: string) => void; placeholder: string; onFocus?: () => void; shortcut?: string; className?: string; disabled?: boolean; nested?: boolean }) {
  return (
    <div className={cn('relative', className)}>
      <Icon name="search" size={13} className="pointer-events-none absolute left-2.5 top-1/2 z-10 -translate-y-1/2 text-[#8e8e93]" />
      <input
        disabled={disabled}
        value={value ?? ''}
        onChange={(e) => onChange?.(e.target.value)}
        onFocus={onFocus}
        placeholder={placeholder}
        className={cn(
          'h-8 w-full rounded-[10px] bg-white/[0.08] pl-8 text-[12.5px] text-white',
          'shadow-[inset_0_1px_0_rgba(255,255,255,0.04)] ring-1 ring-white/[0.05]',
          nested && 'bg-white/[0.05]',
          shortcut ? 'pr-14' : 'pr-3',
          'outline-none placeholder:text-[#8e8e93] transition-shadow',
          'focus:ring-[3px] focus:ring-[#0a84ff]/30 disabled:cursor-not-allowed disabled:opacity-40',
        )}
      />
      {shortcut && (
        <span className="pointer-events-none absolute right-1.5 top-1/2 z-10 -translate-y-1/2 rounded-[5px] bg-white/[0.08] px-1.5 py-[1px] font-mono text-[10px] text-[#8e8e93]">
          {shortcut}
        </span>
      )}
    </div>
  )
}

export function AttributePicker({
  groups,
  selected,
  onChange,
  disabled,
  locked = ['user_id'],
}: {
  groups: AttributeGroupLike[]
  selected: string[]
  onChange?: (next: string[]) => void
  disabled?: boolean
  locked?: string[]
}) {
  const set = new Set(selected)
  const toggle = (key: string) => {
    if (!onChange) return
    const next = new Set(set)
    if (next.has(key)) {
      if (locked.includes(key)) return
      next.delete(key)
      if (key === 'email') next.delete('email_verified')
    } else {
      next.add(key)
      if (key === 'email') next.add('email_verified')
    }
    onChange([...next])
  }
  return (
    <div className="divide-y divide-white/[0.055]">
      {groups.map((group) => (
        <div key={group.key} className="px-4 py-2.5">
          <div className="mb-1.5 flex items-baseline gap-2">
            <span className="text-[12px] text-[#d1d1d6]">{group.name}</span>
            {group.name_en && <span className="text-[10.5px] uppercase tracking-wide text-[#5b5b60]">{group.name_en}</span>}
          </div>
          <div className="space-y-1">
            {group.attributes.map((attr) => {
              const on = set.has(attr.key)
              const isLocked = locked.includes(attr.key)
              return (
                <label
                  key={attr.key}
                  className={cn(
                    'flex items-start gap-2.5 rounded-[8px] px-2 py-1.5 transition-colors',
                    onChange && !disabled ? 'cursor-pointer hover:bg-white/[0.05]' : 'cursor-default',
                    on ? 'bg-white/[0.04]' : '',
                  )}
                >
                  <Checkbox
                    checked={on}
                    disabled={disabled || isLocked}
                    onCheckedChange={() => toggle(attr.key)}
                    className="mt-[2px]"
                  />
                  <span className="min-w-0 flex-1">
                    <span className="flex items-center gap-1.5">
                      <span className="text-[12.5px] text-white">{attr.name}</span>
                      <LevelBadge level={attr.level} />
                      {attr.claim && <span className="truncate font-mono text-[10.5px] text-[#5b5b60]">{attr.claim}</span>}
                      {isLocked && <span className="text-[10.5px] text-[#5b5b60]">required</span>}
                    </span>
                    <span className="mt-[1px] block text-[11px] leading-relaxed text-[#8e8e93]">{attr.description}</span>
                  </span>
                </label>
              )
            })}
          </div>
        </div>
      ))}
    </div>
  )
}

// attributeNeedsApproval mirrors the server rule: L2/L3 need a global admin.
