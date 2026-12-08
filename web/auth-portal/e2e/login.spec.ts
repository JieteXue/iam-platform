import { expect, test } from '@playwright/test'
import { E2E_USER, signIn } from './helpers'

test.describe('sign-in and account page', () => {
  test('signs in through Keycloak and lands on the account page', async ({ page }) => {
    await signIn(page)
    await expect(page.getByText(`@${E2E_USER}`).first()).toBeVisible()
    await expect(page.getByRole('button', { name: 'Edit' })).toBeVisible()
  })

  test('edit mode shows every profile field and cancels back to read-only', async ({ page }) => {
    await signIn(page)

    await page.getByRole('button', { name: 'Edit' }).click()
    await expect(page.getByRole('heading', { name: 'Edit profile' })).toBeVisible()

    // The edit form collects exactly these six fields; a missing one means the
    // form cannot save a complete profile.
    for (const label of ['First name', 'Last name', 'Chinese name', 'Username', 'Student / Staff ID', 'Email']) {
      await expect(page.getByText(label, { exact: false }).first()).toBeVisible()
    }
    await expect(page.getByRole('button', { name: 'Save' })).toBeVisible()

    await page.getByRole('button', { name: 'Cancel' }).click()
    await expect(page.getByRole('heading', { name: 'Profile' })).toBeVisible()
    await expect(page.getByRole('button', { name: 'Edit' })).toBeVisible()
  })
})
