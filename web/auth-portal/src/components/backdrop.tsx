import type { HTMLProps, ReactNode } from 'react'
import { cn } from '../lib/utils'

// Neutral backdrop lit by a soft beam raking in from the upper left (115°).
// The beams are masked so they fade before reaching the edges; the glass panel
// carries the rest of the material story.
export function Backdrop({ className, children, ...props }: HTMLProps<HTMLDivElement> & { children: ReactNode }) {
  return (
    <div
      className={cn('app-backdrop relative flex min-h-screen flex-col items-center justify-center overflow-hidden bg-[#050506]', className)}
      {...props}
    >
      <div aria-hidden="true" className="app-beams pointer-events-none absolute inset-0">
        <div className="absolute inset-0 bg-[linear-gradient(150deg,#101114_0%,#0a0a0c_38%,#000000_100%)]" />

        <div className="absolute inset-0 [mask-image:radial-gradient(ellipse_90%_80%_at_50%_38%,black_25%,transparent_82%)]">
          <div className="absolute inset-0 bg-[linear-gradient(115deg,transparent_30%,rgba(255,255,255,0.05)_43%,rgba(255,255,255,0.12)_50%,rgba(255,255,255,0.05)_57%,transparent_70%)] blur-[54px]" />
          <div className="absolute inset-0 bg-[linear-gradient(115deg,transparent_45%,rgba(158,186,255,0.06)_50%,transparent_55%)] blur-[30px]" />
          <div className="absolute inset-0 translate-y-[24vh] bg-[linear-gradient(115deg,transparent_50%,rgba(255,255,255,0.04)_57%,transparent_65%)] blur-[44px]" />
        </div>

        <div className="absolute inset-0 bg-[radial-gradient(38%_30%_at_18%_4%,rgba(255,255,255,0.06),transparent_70%)]" />
        <div className="absolute inset-0 bg-[radial-gradient(ellipse_80%_70%_at_50%_44%,transparent_45%,rgba(0,0,0,0.55)_100%)]" />
        <div className="bg-grain absolute inset-0" />
      </div>
      {children}
    </div>
  )
}
