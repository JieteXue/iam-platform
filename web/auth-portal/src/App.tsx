import { Suspense, lazy } from 'react'
import { isAuthenticated, isOIDC } from './auth'
import { AccountView } from './app/AccountView'
import { ActivateView } from './app/ActivateView'
import { LoginCard } from './app/LoginCard'
import { VerifyMailView } from './app/VerifyMailView'
import { go, useRoute } from './app/routes'
import { Spinner } from './app/ui'
import { useAuthBootstrap, useDocumentTitle } from './app/useOIDC'
import { Backdrop } from './components/backdrop'

const AdminApp = lazy(() => import('./admin/AdminApp').then((m) => ({ default: m.AdminApp })))
const DocsView = lazy(() => import('./DocsView').then((m) => ({ default: m.DocsView })))
const StatusView = lazy(() => import('./StatusView').then((m) => ({ default: m.StatusView })))

export default function App() {
  const route = useRoute()
  const { booting, fatal } = useAuthBootstrap()
  useDocumentTitle(route.view, route.docSection)

  if (route.view === 'admin') {
    if (isOIDC() && !isAuthenticated()) {
      go('#/login')
      return null
    }
    return (
      <Suspense fallback={<div className="flex min-h-screen items-center justify-center"><Spinner /></div>}>
        <AdminApp view={route.admin ?? { name: 'overview' }} />
      </Suspense>
    )
  }

  if (route.view === 'status') {
    return (
      <Suspense fallback={<div className="flex min-h-screen items-center justify-center bg-[#050506]"><Spinner /></div>}>
        <StatusView />
      </Suspense>
    )
  }

  if (route.view === 'docs') {
    return (
      <div className="min-h-screen bg-[#050506]">
        <div className="relative flex min-h-screen w-full">
          <Suspense fallback={<div className="flex min-h-screen w-full items-center justify-center"><Spinner /></div>}>
            <DocsView section={route.docSection} />
          </Suspense>
        </div>
      </div>
    )
  }

  return (
    <Backdrop>
      <div className="relative z-10 w-full px-6">
        {booting ? (
          <Spinner className="mx-auto" />
        ) : route.view === 'activate' ? (
          <ActivateView initialCode={route.code} />
        ) : route.view === 'verify' ? (
          <VerifyMailView />
        ) : route.view === 'account' ? (
          <AccountView />
        ) : (
          <LoginCard fatal={fatal} />
        )}
      </div>
    </Backdrop>
  )
}
