import * as React from 'react'
import { useState } from 'react'
import { cn } from '../lib/utils'

export const go = (hash: string) => {
  window.location.hash = hash
}

export function Spinner({ className }: { className?: string }) {
  return (
    <span
      className={cn(
        'inline-block h-6 w-6 animate-spin rounded-full border-2 border-white/10 border-t-[#8e8e93]',
        className,
      )}
    />
  )
}

export function Icon({ path, className }: { path: string; className?: string }) {
  return (
    <svg viewBox="0 0 16 16" className={cn('h-3.5 w-3.5', className)} fill="none" aria-hidden="true">
      <path d={path} stroke="currentColor" strokeWidth="1.3" strokeLinecap="round" strokeLinejoin="round" />
    </svg>
  )
}

export function Callout({ children, tone = 'info' }: { children: React.ReactNode; tone?: 'info' | 'warn' }) {
  const tones = {
    info: 'bg-[#0a84ff]/10 text-[#64b5ff] ring-[#0a84ff]/20',
    warn: 'bg-[#ff9f0a]/10 text-[#ffb340] ring-[#ff9f0a]/20',
  }
  return (
    <div className={cn('mt-3 rounded-xl px-3.5 py-2.5 text-[12px] leading-relaxed ring-1', tones[tone])}>{children}</div>
  )
}


// Docs surfaces styled with the app's own theme-aware utilities (white/… remaps
// per theme), so the developer docs match the console instead of fumadocs'
// light-only defaults leaking into dark mode.
export function Cards({ children, className }: { children: React.ReactNode; className?: string }) {
  return <div className={cn('grid gap-2', className)}>{children}</div>
}

export function Card({ title, description, href }: { title: string; description: string; href: string }) {
  return (
    <a
      href={href}
      target="_blank"
      rel="noreferrer"
      className="block rounded-xl bg-white/[0.05] px-4 py-3 ring-1 ring-white/[0.08] transition-colors hover:bg-white/[0.1]"
    >
      <div className="text-[14px] font-medium text-white">{title}</div>
      <div className="mt-0.5 break-all font-mono text-[11px] text-[#8e8e93]">{description}</div>
    </a>
  )
}

export function Tabs({ items, children }: { items: string[]; children: React.ReactNode }) {
  const [active, setActive] = useState(items[0])
  const kids = React.Children.toArray(children) as React.ReactElement<{ value: string }>[]
  const current = kids.find((k) => k.props.value === active) ?? kids[0]
  return (
    <div>
      <div className="mb-2 inline-flex rounded-[10px] bg-white/[0.06] p-1 ring-1 ring-white/[0.06]">
        {items.map((it) => (
          <button
            key={it}
            type="button"
            onClick={() => setActive(it)}
            className={cn(
              'rounded-[8px] px-3 py-1 text-[12px] transition-colors',
              active === it ? 'bg-white/[0.14] text-white' : 'text-[#8e8e93] hover:text-white',
            )}
          >
            {it}
          </button>
        ))}
      </div>
      {current}
    </div>
  )
}

export function Tab({ children }: { value: string; children: React.ReactNode }) {
  return <>{children}</>
}

export function Accordions({ children }: { type?: 'single' | 'multiple'; children: React.ReactNode }) {
  return <div className="mt-3 space-y-1.5">{children}</div>
}

export function Accordion({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <details className="group overflow-hidden rounded-xl bg-white/[0.04] ring-1 ring-white/[0.07]">
      <summary className="flex cursor-pointer list-none items-center justify-between gap-3 px-3.5 py-2.5 text-[12.5px] text-white marker:hidden">
        <span>{title}</span>
        <span className="text-[#6e6e73] transition-transform group-open:rotate-45">+</span>
      </summary>
      <div className="border-t border-white/[0.06] px-3.5 py-2.5 text-[12px] leading-relaxed text-[#a1a1a6]">{children}</div>
    </details>
  )
}
