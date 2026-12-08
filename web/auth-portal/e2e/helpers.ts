import { expect, type Locator, type Page } from '@playwright/test'

export const E2E_BASE = process.env.E2E_BASE ?? 'https://iam.example.com'

export const E2E_USER = process.env.E2E_USER ?? ''
export const E2E_PASSWORD = process.env.E2E_PASSWORD ?? ''

function requireCredentials(): { user: string; password: string } {
  if (!E2E_USER || !E2E_PASSWORD) {
    throw new Error('E2E_USER / E2E_PASSWORD missing — create .env.e2e at the repo root (see docs/testing.md)')
  }
  return { user: E2E_USER, password: E2E_PASSWORD }
}

/**
 * Sign in through the real chain: portal login card → Keycloak form → back to
 * the account page. Leaves the page on /#/account with a live session.
 */
export async function signIn(page: Page): Promise<void> {
  const { user, password } = requireCredentials()
  await page.goto(`${E2E_BASE}/#/login`)
  const continueButton = page.getByRole('button', { name: 'Continue' })
  // A previous run may have left a session: the card then offers "Open account".
  const openAccount = page.getByRole('button', { name: 'Open account' })
  await expect(continueButton.or(openAccount)).toBeVisible()
  if (await openAccount.isVisible()) {
    await openAccount.click()
  } else {
    await continueButton.click()
    await page.waitForURL(/\/auth\/realms\/main\/protocol\/openid-connect\/auth/)
    await page.locator('#username').fill(user)
    await page.locator('#password').fill(password)
    await page.locator('#kc-login').click()
  }
  await page.waitForURL(/#\/account/)
  await expect(page.locator('h1')).toBeVisible()
}

/** Open a console view by its hash (e.g. 'users') and wait for the page header. */
export async function openAdmin(page: Page, hash: string): Promise<void> {
  await page.goto(`${E2E_BASE}/#/admin/${hash}`)
  await expect(page.locator('main h1')).toBeVisible()
}

/** The page's h1 (the console header, or the account name). */
export async function expectHeading(page: Page, text: string | RegExp): Promise<void> {
  await expect(page.locator('main h1, h1').first()).toHaveText(text)
}

/** Sonner toast element — every console action reports through it. */
export function toast(page: Page): Locator {
  return page.locator('[data-sonner-toast]').first()
}
