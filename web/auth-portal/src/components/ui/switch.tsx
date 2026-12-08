// shadcn/ui Switch (Radix), iOS-style proportions.
import * as React from 'react'
import * as SwitchPrimitives from '@radix-ui/react-switch'
import { cn } from '../../lib/utils'

const Switch = React.forwardRef<
  React.ElementRef<typeof SwitchPrimitives.Root>,
  React.ComponentPropsWithoutRef<typeof SwitchPrimitives.Root>
>(({ className, ...props }, ref) => (
  <SwitchPrimitives.Root
    className={cn(
      // UIKit: 51 × 31 track, 27pt thumb, 2pt inset each side.
      'peer inline-flex h-[31px] w-[51px] shrink-0 cursor-pointer items-center rounded-full border-0 transition-colors duration-200',
      'focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-[#0a84ff]/40',
      'data-[state=checked]:bg-[#30d158] data-[state=unchecked]:bg-white/[0.16]',
      'disabled:cursor-not-allowed disabled:opacity-40',
      className,
    )}
    {...props}
    ref={ref}
  >
    <SwitchPrimitives.Thumb
      className={cn(
        'pointer-events-none block h-[27px] w-[27px] rounded-full bg-[#fff] shadow-[0_1px_3px_rgba(0,0,0,0.35),0_3px_8px_rgba(0,0,0,0.22)] motion-reduce:transition-none',
        'transition-transform duration-[280ms] ease-[cubic-bezier(0.34,1.4,0.5,1)]',
        'data-[state=checked]:translate-x-[22px] data-[state=unchecked]:translate-x-[2px]',
      )}
    />
  </SwitchPrimitives.Root>
))
Switch.displayName = SwitchPrimitives.Root.displayName

export { Switch }
