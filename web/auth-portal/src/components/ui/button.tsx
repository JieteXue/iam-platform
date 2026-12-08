import * as React from 'react'
import { cva, type VariantProps } from 'class-variance-authority'
import { cn } from '../../lib/utils'

// Apple-style control: capsule, gradient fill, top gloss, a specular highlight
// that follows the pointer, and a spring press.
const buttonVariants = cva(
  [
    'apple-btn relative isolate inline-flex select-none items-center justify-center gap-2 overflow-hidden',
    'whitespace-nowrap font-semibold tracking-[-0.01em]',
    'transition-[transform,box-shadow,background-color,filter] duration-200',
    '[transition-timing-function:cubic-bezier(0.34,1.56,0.64,1)]',
    'active:scale-[0.965] active:duration-100',
    'focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-[#0a84ff]/45',
    'disabled:pointer-events-none disabled:opacity-40',
  ].join(' '),
  {
    variants: {
      variant: {
        default:
          'bg-[linear-gradient(180deg,#2f94ff,#0a84ff_55%,#0a7cf0)] text-[#fff] ' +
          'shadow-[inset_0_1px_0_rgba(255,255,255,0.3),inset_0_0_0_0.5px_rgba(255,255,255,0.14),0_6px_18px_-8px_rgba(0,0,0,0.85)] ' +
          'hover:brightness-[1.05] hover:shadow-[inset_0_1px_0_rgba(255,255,255,0.36),inset_0_0_0_0.5px_rgba(255,255,255,0.18),0_8px_22px_-8px_rgba(0,0,0,0.9)]',
        secondary:
          'bg-white/[0.08] text-white backdrop-blur-xl ' +
          'shadow-[inset_0_1px_0_rgba(255,255,255,0.22),inset_0_0_0_0.5px_rgba(255,255,255,0.1),0_6px_18px_-8px_rgba(0,0,0,0.8)] ' +
          'hover:bg-white/[0.13] hover:shadow-[inset_0_1px_0_rgba(255,255,255,0.28),inset_0_0_0_0.5px_rgba(255,255,255,0.14),0_8px_22px_-8px_rgba(0,0,0,0.85)]',
        ghost: 'bg-transparent font-medium text-[#0a84ff] shadow-none hover:opacity-70',
        // iOS "Sign out" row: neutral glass capsule with a red label; the red
        // fill only appears on press, so it never reads as a second accent.
        destructive:
          'bg-white/[0.07] text-[#ff6961] backdrop-blur-xl ' +
          'shadow-[inset_0_1px_0_rgba(255,255,255,0.16),inset_0_0_0_0.5px_rgba(255,255,255,0.08)] ' +
          'hover:bg-[#ff453a]/12 hover:text-[#ff8a80] active:bg-[#ff453a]/16',
      },
      size: {
        default: 'h-[52px] rounded-full px-6 text-[16px]',
        sm: 'h-9 rounded-full px-4 text-[14px]',
        lg: 'h-14 rounded-full px-7 text-[17px]',
      },
    },
    defaultVariants: { variant: 'default', size: 'default' },
  },
)

export interface ButtonProps
  extends React.ButtonHTMLAttributes<HTMLButtonElement>,
    VariantProps<typeof buttonVariants> {}

const Button = React.forwardRef<HTMLButtonElement, ButtonProps>(
  ({ className, variant, size, onPointerMove, ...props }, ref) => {
    const track = (e: React.PointerEvent<HTMLButtonElement>) => {
      const el = e.currentTarget
      const rect = el.getBoundingClientRect()
      el.style.setProperty('--mx', `${((e.clientX - rect.left) / rect.width) * 100}%`)
      el.style.setProperty('--my', `${((e.clientY - rect.top) / rect.height) * 100}%`)
      onPointerMove?.(e)
    }
    return (
      <button
        ref={ref}
        data-variant={variant ?? 'default'}
        className={cn(buttonVariants({ variant, size, className }))}
        onPointerMove={track}
        {...props}
      />
    )
  },
)
Button.displayName = 'Button'

export { Button, buttonVariants }
