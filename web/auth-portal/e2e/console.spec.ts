import { expect, test } from '@playwright/test'
import { openAdmin, expectHeading, signIn, toast } from './helpers'

test.describe('admin console', () => {
  test.beforeEach(async ({ page }) => {
    await signIn(page)
  })

  test('overview shows the statistics cards', async ({ page }) => {
    await openAdmin(page, 'overview')
    await expectHeading(page, 'Overview')
    for (const label of ['Users', 'Platforms', 'Pending']) {
      await expect(page.locator('main').getByText(label, { exact: true }).first()).toBeVisible()
    }
  })

  test('apply dialog asks only whether the platform needs GitHub info', async ({ page }) => {
    await openAdmin(page, 'requests')
    await expectHeading(page, 'Requests')
    await page.getByRole('button', { name: /New request/ }).click()
    const dialog = page.getByRole('dialog')
    await expect(dialog).toBeVisible()
    await expect(dialog.getByRole('switch', { name: 'Needs GitHub info' })).toBeVisible()
    // Basic profile fields are granted by default; the catalogue is not shown.
    await expect(dialog.getByText('User fields this platform needs')).toHaveCount(0)
    await expect(dialog.getByText('Chinese name')).toHaveCount(0)
    await expect(dialog.getByText('Student / Staff ID')).toHaveCount(0)
  })

  test('platform list opens a platform detail page', async ({ page }) => {
    await openAdmin(page, 'platforms')
    await expect(page.getByText('Platforms you administer')).toBeVisible()
    await page.locator('main button').filter({ hasText: /./ }).first().click()
    await expect(page).toHaveURL(/#\/admin\/platforms\/[0-9a-f-]{36}/)
    await expect(page.locator('main h1')).toBeVisible()
  })

  test('user drawer mirrors the IAM profile and can sync it', async ({ page }) => {
    await openAdmin(page, 'users')
    await expectHeading(page, 'Users')
    await page.locator('main button').filter({ hasText: '@' }).first().click()

    const dialog = page.getByRole('dialog')
    await expect(dialog).toBeVisible()
    await expect(dialog.getByText('Profile source')).toBeVisible()

    const sync = dialog.getByRole('button', { name: 'Sync from IAM' })
    await expect(sync).toBeVisible()
    await sync.click()
    await expect(toast(page)).toHaveText(/Already in sync|Synced from IAM/)
  })

  test('security page opens the Keycloak account console (not a blank frame)', async ({ page }) => {
    await openAdmin(page, 'security')
    await expectHeading(page, 'Security')
    await page.getByRole('button', { name: /Open the account console/i }).click()
    await page.waitForURL(/\/auth\/realms\/main\/account/, { timeout: 20_000 })
    // The console hangs on a spinner when /auth is not same-origin framable.
    await expect(page.getByText('Personal info', { exact: true }).first()).toBeVisible({ timeout: 20_000 })
  })

  test('the account menu exposes appearance as a submenu', async ({ page }) => {
    await openAdmin(page, 'overview')
    const trigger = page.locator('aside button').filter({ hasText: 'E2E Runner' }).first()
    await trigger.click()
    await page.getByRole('menuitem', { name: 'Appearance' }).hover()
    await page.getByRole('menuitemradio', { name: 'Light' }).click()
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'light')

    await trigger.click()
    await page.getByRole('menuitem', { name: 'Appearance' }).hover()
    await page.getByRole('menuitemradio', { name: 'Auto' }).click()
    await expect(page.locator('html')).toHaveAttribute('data-theme', /light|dark/)
  })

  test('an unknown admin route shows a not-found card instead of Overview', async ({ page }) => {
    await openAdmin(page, 'this-page-does-not-exist')
    await expectHeading(page, 'Page not found')
    await expect(page.getByText(/doesn.t exist/i)).toBeVisible()
    await page.getByRole('button', { name: 'Back to Overview' }).click()
    await expect(page).toHaveURL(/#\/admin$/)
    await expectHeading(page, 'Overview')
  })
})
