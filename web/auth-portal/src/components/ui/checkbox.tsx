import * as React from 'react'
import * as CheckboxPrimitive from '@radix-ui/react-checkbox'
import { cn } from '../../lib/utils'

// Small Apple-style checkbox (rounded square, system blue when on).
const Checkbox = React.forwardRef<
  React.ElementRef<typeof CheckboxPrimitive.Root>,
  React.ComponentPropsWithoutRef<typeof CheckboxPrimitive.Root>
>(({ className, ...props }, ref) => (
  <CheckboxPrimitive.Root
    ref={ref}
    className={cn(
      'group peer grid h-[16px] w-[16px] shrink-0 place-items-center rounded-[4px]',
      'border border-white/25 bg-white/[0.06] outline-none transition-colors',
      'data-[state=checked]:border-[#0a84ff] data-[state=checked]:bg-[#0a84ff]',
      'data-[state=indeterminate]:border-[#0a84ff] data-[state=indeterminate]:bg-[#0a84ff]',
      'focus-visible:ring-2 focus-visible:ring-[#0a84ff]/45 disabled:opacity-40',
      className,
    )}
    {...props}
  >
    <CheckboxPrimitive.Indicator className="text-[#fff]">
      <svg className="hidden h-[11px] w-[11px] group-data-[state=checked]:block" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="3.2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
        <path d="m5 12.5 5 5L19 7" />
      </svg>
      <svg className="hidden h-[11px] w-[11px] group-data-[state=indeterminate]:block" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="3.2" strokeLinecap="round" aria-hidden="true">
        <path d="M6 12h12" />
      </svg>
    </CheckboxPrimitive.Indicator>
  </CheckboxPrimitive.Root>
))
Checkbox.displayName = CheckboxPrimitive.Root.displayName

export { Checkbox }
