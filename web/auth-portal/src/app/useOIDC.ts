import { useEffect, useState } from 'react'
import { completeGitHubLink, completeLogin } from '../auth'

// Keeps the browser title in sync with the public routes. The console sets its
// own title per page, so admin views are skipped.
export function useDocumentTitle(view: string, section: string) {
  useEffect(() => {
    if (view === 'admin') return
    const names: Record<string, string> = {
      login: 'Sign in', account: 'Account', activate: 'Activate account', verify: 'Verify email', docs: 'Developer docs', status: 'Status',
    }
    document.title = `${names[view] ?? 'IAM'} · IAM`
  }, [view, section])
}

// Runs once on boot: finishes an OIDC redirect, then a GitHub link round-trip.
export function useAuthBootstrap() {
  const [booting, setBooting] = useState(true)
  const [fatal, setFatal] = useState('')

  useEffect(() => {
    let alive = true
    void (async () => {
      try {
        await completeLogin()
      } catch (err) {
        if (alive) setFatal(err instanceof Error ? err.message : 'Sign-in failed')
      }
      // A GitHub link round-trip lands here with a nonce instead of a code.
      completeGitHubLink()
      if (alive) setBooting(false)
    })()
    return () => {
      alive = false
    }
  }, [])

  return { booting, fatal }
}
