import { expect, test, type Locator, type Page } from '@playwright/test'
import { openAdmin, signIn } from './helpers'

const ERROR_BOUNDARY = 'This page hit an error'
/** How many platforms to probe when looking for an optional feature (primary-only button, SMTP row). */
const MAX_PROBE = 5

/** The console's page-level error boundary must never be on screen. */
async function expectNoErrorBoundary(page: Page): Promise<void> {
  await expect(page.getByText(ERROR_BOUNDARY)).toHaveCount(0)
}

/** Main-content scope: the sidebar also has buttons named like the tabs. */
function main(page: Page): Locator {
  return page.locator('main')
}

/** Segmented controls are Radix ToggleGroups: their options are role="radio". */
function segment(page: Page, label: string): Locator {
  return main(page).getByRole('radio', { name: label, exact: true })
}

function platformRows(page: Page): Locator {
  // Each Row is a button holding a monospace platform code.
  return main(page)
    .getByRole('button')
    .filter({ has: page.locator('div.font-mono') })
}

/**
 * Open the platform row at `index`. Returns its display name, or null when the
 * account administers fewer platforms than that.
 */
async function openPlatformAt(page: Page, index: number): Promise<string | null> {
  await openAdmin(page, 'platforms')
  await expect(page.getByText('Platforms you administer')).toBeVisible()
  const rows = platformRows(page)
  if (index >= (await rows.count())) return null
  const row = rows.nth(index)
  // Each row is "name\ncode"; the name is the first non-empty line.
  const name = (await row.innerText()).split('\n').map((line) => line.trim()).filter(Boolean)[0] ?? ''
  await row.click()
  await expect(page).toHaveURL(/#\/admin\/platforms\/[0-9a-f-]{36}/)
  return name
}


/** Call the admin API with the portal's own session token. */
async function apiCall(page: Page, method: string, path: string, body?: unknown) {
  return page.evaluate(
    async ({ method, path, body }) => {
      const raw = sessionStorage.getItem('iam.portal.tokens')
      const token = raw ? (JSON.parse(raw) as { access_token?: string }).access_token : null
      const res = await fetch(path, {
        method,
        headers: { Authorization: `Bearer ${token ?? ''}`, ...(body ? { 'Content-Type': 'application/json' } : {}) },
        body: body ? JSON.stringify(body) : undefined,
      })
      const text = await res.text()
      return { status: res.status, json: text ? (JSON.parse(text) as Record<string, unknown>) : null }
    },
    { method, path, body },
  )
}

const openFirstPlatform = (page: Page) => openPlatformAt(page, 0)

/** Confirm the permission delete dialog (its footer action shares the title). */
async function perDialogConfirm(page: Page) {
  const dialog = page.getByRole('dialog')
  await expect(dialog).toBeVisible()
  await dialog.getByRole('button', { name: 'Delete permission', exact: true }).click()
}

test.describe('platform detail', () => {
  test.beforeEach(async ({ page }) => {
    await signIn(page)
  })

  test('the platform list opens a detail page headed by the platform name', async ({ page }) => {
    const name = await openFirstPlatform(page)
    if (!name) {
      test.skip(true, 'this account administers no platform (empty list)')
      return
    }
    await expect(main(page).locator('h1')).toHaveText(name)
    await expect(main(page).getByText('Platform name', { exact: true })).toBeVisible()
    await expectNoErrorBoundary(page)
  })

  test('all five tabs render their content', async ({ page }) => {
    const name = await openFirstPlatform(page)
    if (!name) {
      test.skip(true, 'this account administers no platform (empty list)')
      return
    }
    const content = main(page)

    // Overview (default)
    await expect(content.getByText('Details', { exact: true })).toBeVisible()
    await expectNoErrorBoundary(page)

    // Administrators: either the empty state or at least one @handle row.
    await segment(page, 'Administrators').click()
    await expect(
      content.getByText('No administrator assigned').or(content.getByText(/^@[A-Za-z0-9._-]+/)).first(),
    ).toBeVisible()
    await expectNoErrorBoundary(page)

    // Sign-in: the shared-profile card and the realm scope chip.
    await segment(page, 'Sign-in').click()
    await expect(content.getByText('Shared profile fields', { exact: true })).toBeVisible()
    await expect(content.getByText(/scope=/).first()).toBeVisible()
    await expectNoErrorBoundary(page)

    // Access: its own Roles / Permissions segmented control.
    await segment(page, 'Access').click()
    await expect(segment(page, 'Roles')).toBeVisible()
    await expect(segment(page, 'Permissions')).toBeVisible()
    await expectNoErrorBoundary(page)

    // Audit: the five column headers.
    await segment(page, 'Audit').click()
    for (const column of ['Time', 'Actor', 'Action', 'Detail', 'Subject']) {
      await expect(content.getByText(column, { exact: true }).first()).toBeVisible()
    }
    await expectNoErrorBoundary(page)
  })

  test('sign-in callbacks are editable for the platform owner and for global administrators', async ({ page }) => {
    const name = await openFirstPlatform(page)
    if (!name) {
      test.skip(true, 'this account administers no platform (empty list)')
      return
    }
    const content = main(page)
    await segment(page, 'Sign-in').click()
    await expect(content.getByText('Shared profile fields', { exact: true })).toBeVisible()
    await expectNoErrorBoundary(page)

    // Editing lives on each callback row now, not in the header strip.
    await expect(content.getByRole('button', { name: 'Sign-in actions' })).toBeVisible()
    // Each row edits itself: one textarea at a time, and cancelling restores
    // the read-only row.
    const edits = content.getByRole('button', { name: 'Edit', exact: true })
    await expect(edits).toHaveCount(2)
    await edits.first().click()
    await expect(content.locator('textarea')).toHaveCount(1)
    await expect(content.locator('textarea')).toHaveValue(/oidc\/callback/)
    await content.getByRole('button', { name: 'Cancel', exact: true }).click()
    await expect(content.locator('textarea')).toHaveCount(0)
    await expect(content.getByText('Post-logout return', { exact: true }).first()).toBeVisible()
    await edits.nth(1).click()
    await expect(content.locator('textarea')).toHaveCount(1)
    await expect(content.locator('textarea')).toHaveValue(/calendar/)
    await content.getByRole('button', { name: 'Cancel', exact: true }).click()
    await expect(edits).toHaveCount(2)
    await expectNoErrorBoundary(page)
  })

  test('email delivery shows its senders, or the empty state, and never sends in tests', async ({ page }) => {
    // Only a platform with an SMTP row can exercise the test dialog; the rest
    // must still render the panel with the "No provider" empty state.
    let exercised = false
    for (let i = 0; i < MAX_PROBE; i += 1) {
      const name = await openPlatformAt(page, i)
      if (!name) break
      const content = main(page)
      await segment(page, 'Sign-in').click()
      await expect(content.getByText('Email delivery', { exact: true })).toBeVisible()
      await expectNoErrorBoundary(page)

      const testButtons = content.getByRole('button', { name: 'Test', exact: true })
      if ((await testButtons.count()) === 0) {
        await expect(content.getByText('No provider', { exact: true })).toBeVisible()
        continue
      }

      exercised = true
      await testButtons.first().click()
      const dialog = page.getByRole('dialog')
      await expect(dialog).toBeVisible()
      await expect(dialog.getByText('Send a test message')).toBeVisible()
      // Close — never press "Send test": the suite runs against production.
      await dialog.getByRole('button', { name: 'Close', exact: true }).click()
      await expect(dialog).toHaveCount(0)
      await expectNoErrorBoundary(page)
      break
    }
    if (!exercised) {
      test.info().annotations.push({
        type: 'note',
        description: `no platform among the first ${MAX_PROBE} has an SMTP provider, so only the empty state was asserted`,
      })
    }
  })

  test('audit time ranges switch cleanly and an impossible search comes back empty', async ({ page }) => {
    const name = await openFirstPlatform(page)
    if (!name) {
      test.skip(true, 'this account administers no platform (empty list)')
      return
    }
    const content = main(page)
    await segment(page, 'Audit').click()
    await expect(content.getByText('Actor', { exact: true }).first()).toBeVisible()

    for (const range of ['24h', '7d', '30d', 'All']) {
      await segment(page, range).click()
      await expectNoErrorBoundary(page)
    }

    await content.getByPlaceholder('Search action or detail').fill('zzz-no-such-event-zzz')
    await expect(
      content.getByText('No events match').or(content.getByText(/^0 events$/)).first(),
    ).toBeVisible({ timeout: 15_000 })
    await expectNoErrorBoundary(page)
  })

  test('access tab exposes permission and role edit/delete actions', async ({ page }) => {
    const name = await openFirstPlatform(page)
    if (!name) {
      test.skip(true, 'this account administers no platform (empty list)')
      return
    }
    await segment(page, 'Access').click()
    await main(page).getByRole('radio', { name: 'Permissions', exact: true }).click()

    // Permissions: each row has its own "…" with rename/delete.
    const actions = main(page).getByRole('button', { name: /^Actions for / }).first()
    await expect(actions).toBeVisible()
    await actions.click()
    await expect(page.getByRole('menuitem', { name: 'Rename…' })).toBeVisible()
    await expect(page.getByRole('menuitem', { name: 'Delete permission…' })).toBeVisible()
    await page.keyboard.press('Escape')

    // Selecting a row shows the floating bulk bar; in the light theme it is a
    // white capsule, not the dark bar tuned for the black stage.
    await main(page).getByRole('button').filter({ has: page.locator('div.font-mono') }).last().click()
    const bar = page.locator('.bulk-bar')
    await expect(bar).toBeVisible()
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'light')
    await expect
      .poll(async () => bar.evaluate((el) => getComputedStyle(el).backgroundColor))
      .toMatch(/^rgba?\(255, 255, 255/)

    // The checked box is system blue, not the neutral fill the light theme
    // uses for unchecked boxes (the base class used to win over the state).
    const checked = page.locator('[role="checkbox"][data-state="checked"]').first()
    await expect(checked).toBeVisible()
    await expect
      .poll(async () => checked.evaluate((el) => getComputedStyle(el).backgroundColor))
      .toBe('rgb(0, 122, 255)')
    await page.keyboard.press('Escape')

    // Roles: the editor has a "…" with rename/delete for the role.
    await main(page).getByRole('radio', { name: 'Roles', exact: true }).click()
    const roleRow = main(page).getByRole('button').filter({ has: page.locator('div.font-mono') }).first()
    await roleRow.click()
    const dialog = page.getByRole('dialog')
    await expect(dialog).toBeVisible()
    await dialog.getByRole('button', { name: 'Role actions' }).click()
    await expect(page.getByRole('menuitem', { name: 'Duplicate role' })).toBeVisible()
    await expect(page.getByRole('menuitem', { name: 'Rename role…' })).toBeVisible()
    await expect(page.getByRole('menuitem', { name: 'Delete role…' })).toBeVisible()
  })

  test('permissions and roles can be renamed and deleted from the access tab', async ({ page }) => {
    const name = await openFirstPlatform(page)
    if (!name) {
      test.skip(true, 'this account administers no platform (empty list)')
      return
    }
    const pid = page.url().split('/').pop() ?? ''
    const rand = Math.random().toString(36).slice(2, 8)
    const permName = `E2E perm ${rand}`
    const roleName = `E2E role ${rand}`
    const perm = await apiCall(page, 'POST', `/api/v1/platform-admin/${pid}/permissions`, {
      code: `e2e-fx-perm-${rand}`, name: permName, resource_type: 'doc', action: 'read',
    })
    const role = await apiCall(page, 'POST', `/api/v1/platform-admin/${pid}/roles`, {
      code: `e2e-fx-role-${rand}`, name: roleName,
    })
    expect(perm.status).toBe(201)
    expect(role.status).toBe(201)
    const permId = String(perm.json?.id ?? '')
    const roleId = String(role.json?.id ?? '')
    try {
      await segment(page, 'Access').click()
      await main(page).getByRole('radio', { name: 'Permissions', exact: true }).click()

      // Rename, then delete, a disposable permission.
      await page.getByPlaceholder('Search permissions').first().fill(permName)
      await page.getByRole('button', { name: `Actions for ${permName}` }).click()
      await page.getByRole('menuitem', { name: 'Rename…' }).click()
      const permDialog = page.getByRole('dialog')
      await expect(permDialog).toBeVisible()
      await permDialog.getByRole('textbox').fill(`${permName} renamed`)
      await permDialog.getByRole('button', { name: 'Save', exact: true }).click()
      await expect(page.getByText(`${permName} renamed`)).toBeVisible()

      await page.getByRole('button', { name: `Actions for ${permName} renamed` }).click()
      await page.getByRole('menuitem', { name: 'Delete permission…' }).click()
      await perDialogConfirm(page)
      await expect(page.getByText(`${permName} renamed`)).toHaveCount(0)

      // Roles: the editor's "…" renames and deletes.
      await page.getByPlaceholder('Search permissions').first().fill('')
      await main(page).getByRole('radio', { name: 'Roles', exact: true }).click()
      await main(page).getByRole('button').filter({ hasText: roleName }).first().click()
      const roleDialog = page.getByRole('dialog')
      await expect(roleDialog).toBeVisible()
      await roleDialog.getByRole('button', { name: 'Role actions' }).click()
      await page.getByRole('menuitem', { name: 'Rename role…' }).click()
      const renameDialog = page.getByRole('dialog')
      await renameDialog.getByRole('textbox').first().fill(`${roleName} renamed`)
      await renameDialog.getByRole('button', { name: 'Save', exact: true }).click()
      await expect(roleDialog.getByText(`${roleName} renamed`)).toBeVisible()

      await roleDialog.getByRole('button', { name: 'Role actions' }).click()
      await page.getByRole('menuitem', { name: 'Delete role…' }).click()
      const deleteDialog = page.getByRole('dialog')
      await deleteDialog.getByRole('button', { name: 'Delete role', exact: true }).click()
      await expect(page.getByText(`${roleName} renamed`)).toHaveCount(0)
    } finally {
      if (permId) await apiCall(page, 'DELETE', `/api/v1/platform-admin/${pid}/permissions/${permId}`)
      if (roleId) await apiCall(page, 'DELETE', `/api/v1/platform-admin/${pid}/roles/${roleId}`)
    }
  })
})
