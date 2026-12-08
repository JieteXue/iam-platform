// shadcn/ui Select (Radix), dark palette.
import * as React from 'react'
import * as SelectPrimitive from '@radix-ui/react-select'
import { cn } from '../../lib/utils'

const Select = SelectPrimitive.Root
const SelectValue = SelectPrimitive.Value

const SelectTrigger = React.forwardRef<
  React.ElementRef<typeof SelectPrimitive.Trigger>,
  React.ComponentPropsWithoutRef<typeof SelectPrimitive.Trigger>
>(({ className, children, ...props }, ref) => (
  <SelectPrimitive.Trigger
    ref={ref}
    data-kind="dark"
    data-pill
    className={cn(
      'glass glass-control glass-inner flex h-[30px] items-center gap-1.5 px-3 text-[12px] text-[#f2f2f7]',
      'transition-colors hover:bg-white/[0.11] focus:outline-none focus-visible:ring-2 focus-visible:ring-[#0a84ff]/45',
      className,
    )}
    {...props}
  >
    {children}
    <SelectPrimitive.Icon className="text-[#8e8e93]">
      <svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d="M6 9.5 12 15.5 18 9.5" /></svg>
    </SelectPrimitive.Icon>
  </SelectPrimitive.Trigger>
))
SelectTrigger.displayName = SelectPrimitive.Trigger.displayName

const SelectContent = React.forwardRef<
  React.ElementRef<typeof SelectPrimitive.Content>,
  React.ComponentPropsWithoutRef<typeof SelectPrimitive.Content>
>(({ className, children, position = 'popper', ...props }, ref) => (
  <SelectPrimitive.Portal>
    <SelectPrimitive.Content
      ref={ref}
      data-kind="dark"
      style={{ '--radius': 12 } as React.CSSProperties}
      position={position}
      className={cn(
        'glass z-50 min-w-[180px] overflow-hidden py-1',
        'shadow-[0_16px_36px_-12px_rgba(0,0,0,0.85)] backdrop-blur-2xl',
        className,
      )}
      {...props}
    >
      <SelectPrimitive.Viewport>{children}</SelectPrimitive.Viewport>
    </SelectPrimitive.Content>
  </SelectPrimitive.Portal>
))
SelectContent.displayName = SelectPrimitive.Content.displayName

const SelectItem = React.forwardRef<
  React.ElementRef<typeof SelectPrimitive.Item>,
  React.ComponentPropsWithoutRef<typeof SelectPrimitive.Item>
>(({ className, children, ...props }, ref) => (
  <SelectPrimitive.Item
    ref={ref}
    className={cn(
      'flex cursor-default select-none items-center px-3 py-[6px] text-[13px] text-[#f2f2f7] outline-none',
      'data-[highlighted]:bg-white/[0.08] data-[state=checked]:text-[#0a84ff]',
      className,
    )}
    {...props}
  >
    <SelectPrimitive.ItemText>{children}</SelectPrimitive.ItemText>
  </SelectPrimitive.Item>
))
SelectItem.displayName = SelectPrimitive.Item.displayName

export { Select, SelectValue, SelectTrigger, SelectContent, SelectItem }
