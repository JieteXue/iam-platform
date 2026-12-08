import * as React from 'react'
import { cn } from '../../lib/utils'

// iOS-style filled text field.
const Input = React.forwardRef<HTMLInputElement, React.InputHTMLAttributes<HTMLInputElement>>(
  ({ className, type, ...props }, ref) => (
    <input
      type={type}
      ref={ref}
      className={cn(
        'flex h-12 w-full rounded-xl border-0 bg-white/[0.1] px-4 text-[15px] text-white backdrop-blur-xl',
        'shadow-[inset_0_1px_0_rgba(255,255,255,0.08)] ring-1 ring-white/[0.09]',
        'placeholder:text-[#6e6e73]',
        'transition-shadow focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-[#0a84ff]/45',
        'disabled:cursor-not-allowed disabled:opacity-40',
        className,
      )}
      {...props}
    />
  ),
)
Input.displayName = 'Input'

export { Input }
