import * as React from 'react'
import * as ContextMenuPrimitive from '@radix-ui/react-context-menu'
import { cn } from '../../lib/utils'

const ContextMenu = ContextMenuPrimitive.Root
const ContextMenuTrigger = ContextMenuPrimitive.Trigger
const ContextMenuSeparatorPrimitive = ContextMenuPrimitive.Separator

const ContextMenuContent = React.forwardRef<
  React.ElementRef<typeof ContextMenuPrimitive.Content>,
  React.ComponentPropsWithoutRef<typeof ContextMenuPrimitive.Content>
>(({ className, ...props }, ref) => (
  <ContextMenuPrimitive.Portal>
    <ContextMenuPrimitive.Content
      ref={ref}
      data-kind="dark"
      style={{ '--radius': 12, '--density': 0.5 } as React.CSSProperties}
      className={cn(
        'glass z-50 min-w-[200px] overflow-hidden py-1 text-[13px] text-[#f2f2f7]',
        'shadow-[0_16px_36px_-12px_rgba(0,0,0,0.85)] outline-none',
        className,
      )}
      {...props}
    />
  </ContextMenuPrimitive.Portal>
))
ContextMenuContent.displayName = ContextMenuPrimitive.Content.displayName

const ContextMenuItem = React.forwardRef<
  React.ElementRef<typeof ContextMenuPrimitive.Item>,
  React.ComponentPropsWithoutRef<typeof ContextMenuPrimitive.Item> & { destructive?: boolean }
>(({ className, destructive, ...props }, ref) => (
  <ContextMenuPrimitive.Item
    ref={ref}
    className={cn(
      'flex cursor-default select-none items-center gap-2 px-3 py-[7px] outline-none',
      'data-[disabled]:pointer-events-none data-[disabled]:opacity-40',
      destructive ? 'text-[#ff6961] data-[highlighted]:bg-[#ff453a]/15' : 'data-[highlighted]:bg-white/[0.08]',
      className,
    )}
    {...props}
  />
))
ContextMenuItem.displayName = ContextMenuPrimitive.Item.displayName

const ContextMenuLabel = React.forwardRef<
  React.ElementRef<typeof ContextMenuPrimitive.Label>,
  React.ComponentPropsWithoutRef<typeof ContextMenuPrimitive.Label>
>(({ className, ...props }, ref) => (
  <ContextMenuPrimitive.Label ref={ref} className={cn('px-3 py-1 text-[11px] text-[#6e6e73]', className)} {...props} />
))
ContextMenuLabel.displayName = ContextMenuPrimitive.Label.displayName

const ContextMenuSeparator = React.forwardRef<
  React.ElementRef<typeof ContextMenuSeparatorPrimitive>,
  React.ComponentPropsWithoutRef<typeof ContextMenuSeparatorPrimitive>
>(({ className, ...props }, ref) => (
  <ContextMenuSeparatorPrimitive ref={ref} className={cn('mx-2 my-1 h-px bg-white/[0.07]', className)} {...props} />
))
ContextMenuSeparator.displayName = ContextMenuPrimitive.Separator.displayName

export { ContextMenu, ContextMenuTrigger, ContextMenuContent, ContextMenuItem, ContextMenuLabel, ContextMenuSeparator }
