import { useEffect, useState } from 'react'
import {
  ChevronRight,
  Copy,
  Eye,
  EyeOff,
  Filter,
  Folder,
  Home,
  Layers,
  LayoutGrid,
  List,
  MoreHorizontal,
  Plus,
  RotateCw,
  Search,
  Terminal,
  ArrowUpRight,
  Check,
  CircleAlert,
  Download,
  LogOut,
  MonitorSmartphone,
  AppWindow,
  BookOpen,
  KeyRound,
  Inbox,
  ShieldCheck,
  UsersIcon,
  Trash2,
  type LucideIcon,
} from 'lucide-react'

const ICONS: Record<string, LucideIcon> = {
  home: Home,
  users: UsersIcon,
  grid: LayoutGrid,
  list: List,
  search: Search,
  filter: Filter,
  chevron: ChevronRight,
  more: MoreHorizontal,
  platform: Layers,
  folder: Folder,
  plus: Plus,
  eye: Eye,
  eyeOff: EyeOff,
  copy: Copy,
  rotate: RotateCw,
  terminal: Terminal,
  key: KeyRound,
  external: ArrowUpRight,
  book: BookOpen,
  inbox: Inbox,
  shield: ShieldCheck,
  alert: CircleAlert,
  check: Check,
  download: Download,
  logout: LogOut,
  device: MonitorSmartphone,
  apps: AppWindow,
  trash: Trash2,
}

// Apple writes dates as "Nov 30, 2026 at 10:27", not "11/30/2026, 10:27:30 AM".

const dateTimeFmt = new Intl.DateTimeFormat(undefined, {
  month: 'short', day: 'numeric', year: 'numeric', hour: 'numeric', minute: '2-digit',
})

export const formatDateTime = (iso: string) => dateTimeFmt.format(new Date(iso))

export const formatDate = (iso: string) =>
  new Intl.DateTimeFormat(undefined, { month: 'short', day: 'numeric', year: 'numeric' }).format(new Date(iso))

export function Icon({ name, className, size = 18 }: { name: string; className?: string; size?: number }) {
  const Glyph = ICONS[name] ?? LayoutGrid
  return <Glyph size={size} strokeWidth={1.7} className={className} aria-hidden="true" />
}

/** True below the tablet breakpoint; the shell switches to an iOS tab bar. */

export function useIsMobile(maxWidth = 767) {
  const query = `(max-width: ${maxWidth}px)`
  const [mobile, setMobile] = useState(() =>
    typeof window === 'undefined' ? false : window.matchMedia(query).matches,
  )
  useEffect(() => {
    const mq = window.matchMedia(query)
    const onChange = () => setMobile(mq.matches)
    onChange()
    mq.addEventListener('change', onChange)
    return () => mq.removeEventListener('change', onChange)
  }, [query])
  return mobile
}

/** Small gray label above an inset group — iOS "grouped list" header. */

export const relativeTime = (iso: string) => {
  const diff = Date.now() - new Date(iso).getTime()
  const min = Math.round(diff / 60000)
  if (min < 1) return 'just now'
  if (min < 60) return `${min}m ago`
  const hours = Math.round(min / 60)
  if (hours < 24) return `${hours}h ago`
  const days = Math.round(hours / 24)
  if (days < 7) return `${days}d ago`
  return new Date(iso).toLocaleDateString()
}

// ---- shared user attributes ------------------------------------------------
