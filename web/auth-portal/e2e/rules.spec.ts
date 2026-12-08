import { test, expect } from './fixtures'
import { openAdmin, expectHeading, signIn } from './helpers'

/**
 * Rule-entry guards. The API rejects a platform-scoped rule that has no
 * constraint (422) and refuses references to groups the caller cannot see
 * (403), so the console must never offer those actions in the first place.
 */
test.describe('smart-rule guards', () => {
  test.beforeEach(async ({ page, finder }) => {
    await signIn(page)
    await finder.ensure()
    await openAdmin(page, 'global-groups')
    await expectHeading(page, /global groups/i)
  })

  test('an empty smart rule cannot be previewed or saved', async ({ page, finder }) => {
    test.skip(!finder.ok, 'finder fixtures unavailable')
    const { ids } = finder.data!
    await page.locator(`[data-item-id="${ids[0]}"]`).click()
    await page.getByRole('button', { name: 'Set filter' }).click()

    const dialog = page.getByRole('dialog')
    await expect(dialog).toBeVisible()
    await expect(dialog.getByText(/Add at least one rule/i)).toBeVisible()
    // The rule builder also has a (template) Save; the dialog action is the
    // capsule PillButton.
    await expect(dialog.locator('button[data-pill]').filter({ hasText: /^Save$/ })).toBeDisabled()
    // No match panel: opening it would fire the request the API rejects.
    await expect(dialog.getByRole('button', { name: /View matches/ })).toHaveCount(0)
  })

  test('add-by-filter needs a condition before it can preview', async ({ page, finder }) => {
    test.skip(!finder.ok, 'finder fixtures unavailable')
    const { ids } = finder.data!
    await page.locator(`[data-item-id="${ids[0]}"]`).click()
    await page.getByRole('button', { name: 'Add people' }).click()

    const dialog = page.getByRole('dialog')
    await expect(dialog).toBeVisible()
    await expect(dialog.getByRole('button', { name: 'Preview' })).toBeDisabled()
    await expect(dialog.getByText(/Set a condition first/i)).toBeVisible()
  })
})
