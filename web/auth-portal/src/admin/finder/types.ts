import type { ReactNode } from 'react'

/** One row drawn by the Finder: a platform, a folder (group) or a file (member). */
export type FinderRow = {
  id: string
  kind: 'platform' | 'group' | 'member'
  name: string
  username?: string
  status?: string
  direct?: boolean
  via?: string
  badge?: string
}

/** One column of the Finder strip. `rows` must be folders first, then files. */
export type FinderColumn = {
  key: string
  rows: FinderRow[]
  width?: number
  memberHeader?: ReactNode
  memberEmpty?: ReactNode
  empty?: ReactNode
  loading?: boolean
}
