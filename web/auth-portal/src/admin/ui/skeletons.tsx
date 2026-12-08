import { type ReactNode } from 'react'
import { LoaderCircle } from 'lucide-react'
import { Icon } from './format'

export function ErrorState({ message, onRetry }: { message: string; onRetry: () => void }) {
  return (
    <div className="flex flex-col items-center gap-2 px-6 py-10 text-center">
      <span className="mb-0.5 grid h-9 w-9 place-items-center rounded-full bg-[#ff453a]/12 text-[#ff8b84] ring-1 ring-[#ff453a]/20">
        <Icon name="alert" size={16} />
      </span>
      <p className="text-[13px] font-medium text-[#d1d1d6]">Could not load</p>
      <p className="max-w-[380px] text-[12px] leading-relaxed text-[#8e8e93]">{message}</p>
      <button
        onClick={onRetry}
        className="mt-1.5 inline-flex h-8 items-center rounded-full bg-white/[0.08] px-3.5 text-[12px] text-[#d1d1d6] ring-1 ring-white/[0.06] transition-colors hover:bg-white/[0.12] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#0a84ff]/40"
      >
        Try again
      </button>
    </div>
  )
}

/** Placeholder rows while a list loads (Apple keeps the layout steady). */

export function SkeletonRows({ rows = 3 }: { rows?: number }) {
  return (
    <>
      {Array.from({ length: rows }).map((_, i) => (
        <div
          key={i}
          className="relative flex items-center gap-3 px-4 py-3 before:absolute before:inset-x-4 before:top-0 before:h-px before:bg-white/[0.055] first:before:hidden"
          aria-hidden="true"
        >
          <span className="h-7 w-7 shrink-0 animate-pulse rounded-full bg-white/[0.07]" />
          <span className="min-w-0 flex-1 space-y-1.5">
            <span className="block h-3 animate-pulse rounded bg-white/[0.08]" style={{ width: `${58 + ((i * 13) % 22)}%` }} />
            <span className="block h-2.5 animate-pulse rounded bg-white/[0.05]" style={{ width: `${30 + ((i * 17) % 18)}%` }} />
          </span>
        </div>
      ))}
    </>
  )
}

export function Empty({ children, icon, title, action }: { children: ReactNode; icon?: string; title?: string; action?: ReactNode }) {
  return (
    <div className="flex flex-col items-center gap-2 px-6 py-11 text-center">
      {icon ? (
        <span className="mb-0.5 grid h-9 w-9 place-items-center rounded-full bg-white/[0.06] text-[#8e8e93] ring-1 ring-white/[0.05]">
          <Icon name={icon} size={17} />
        </span>
      ) : null}
      {title ? <p className="text-[13px] font-medium text-[#d1d1d6]">{title}</p> : null}
      <p className="max-w-[360px] text-[12px] leading-relaxed text-[#8e8e93]">{children}</p>
      {action ? <div className="mt-1.5">{action}</div> : null}
    </div>
  )
}

export function Loading() {
  return (
    <div className="flex items-center justify-center py-14">
      <LoaderCircle size={20} strokeWidth={1.8} className="animate-spin text-white/60" />
    </div>
  )
}


/** Apple toolbar “+”: a 30px glass circle (forwards ref/props for menu triggers). */
