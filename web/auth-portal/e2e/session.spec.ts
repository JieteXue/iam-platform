import { expect, test } from '@playwright/test'
import { E2E_BASE, openAdmin, signIn } from './helpers'

/**
 * Session lifecycle: what the console does when the browser's tokens are no
 * longer accepted, and that "sign out this device" really leaves.
 */

test.describe('session lifecycle', () => {
  test('a rejected token returns to sign-in with an explanation', async ({ page }) => {
    await signIn(page)
    // Break both tokens: the silent refresh cannot rescue the request.
    await page.evaluate(() => {
      const raw = sessionStorage.getItem('iam.portal.tokens')
      if (!raw) throw new Error('no tokens to corrupt')
      const tokens = JSON.parse(raw) as { access_token: string; refresh_token?: string }
      tokens.access_token = 'invalid.access.token'
      if (tokens.refresh_token) tokens.refresh_token = 'invalid.refresh.token'
      sessionStorage.setItem('iam.portal.tokens', JSON.stringify(tokens))
    })

    // A hash-only goto is a same-document navigation: reload so the app re-reads
    // the corrupted tokens instead of using the ones still in memory.
    await page.reload()
    await expect(page).toHaveURL(/#\/login/)
    await expect(page.getByText(/your session ended/i)).toBeVisible()
    // The broken tokens are gone, so a reload cannot loop back into the console.
    const stored = await page.evaluate(() => sessionStorage.getItem('iam.portal.tokens'))
    expect(stored).toBeNull()
  })

  test('signing out this device leaves the console immediately', async ({ page }) => {
    await signIn(page)
    await openAdmin(page, 'sessions')
    const row = page.locator('main div.relative.flex').filter({ hasText: 'This device' }).last()
    await expect(row).toBeVisible()
    await row.getByRole('button', { name: 'Sign out' }).click()

    // logout() clears local state before the SSO round-trip, then leaves for
    // Keycloak's end-session page which returns to the portal sign-in card.
    // Do not query sessionStorage here: the page is navigating away.
    await expect(page.getByRole('button', { name: 'Continue' })).toBeVisible({ timeout: 20_000 })
    await page.goto(`${E2E_BASE}/#/admin`)
    await expect(page).toHaveURL(/#\/login/)
    await expect(page.getByRole('button', { name: 'Continue' })).toBeVisible()
  })
})
