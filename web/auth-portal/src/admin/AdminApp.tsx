import { AdminShell } from './shell/AdminShell'
import { useAdminSession } from './shell/useAdminSession'
import type { View } from './shell/routes'

export type { View }

/**
 * The console entry point. Everything else lives one level down:
 * `shell/routes` owns the view table and lazy boundaries, `shell/useAdminSession`
 * owns identity/platform state, `shell/AdminShell` owns the chrome.
 */
export function AdminApp({ view }: { view: View }) {
  const session = useAdminSession(view)
  return <AdminShell view={view} {...session} />
}
