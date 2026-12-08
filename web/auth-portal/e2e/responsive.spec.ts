import { test, expect } from '@playwright/test'
import type { Page } from '@playwright/test'
import { signIn, openAdmin, expectHeading } from './helpers'

/**
 * Layout smoke: every primary surface must fit the viewport without a
 * document-level horizontal scrollbar, and must not log errors while mounting.
 * The Finder and wide tables scroll inside their own containers; the page
 * itself never should. These were real phone complaints ("内容超出", "抖动").
 */

const failures: string[] = []

async function assertNoOverflow(page: Page, label: string) {
  const { doc, win } = await page.evaluate(() => ({
    doc: document.documentElement.scrollWidth,
    win: window.innerWidth,
  }))
  expect(doc, `${label}: document scrollWidth ${doc} > viewport ${win}`).toBeLessThanOrEqual(win + 1)
}

// The edge proxy injects Cloudflare Web Analytics, which our CSP blocks by
// design. Ignore that one script until analytics injection is turned off for
// this hostname (see HANDOFF.md, "已知问题").
const IGNORED_CONSOLE = ['static.cloudflareinsights.com']

async function collectErrors(page: Page, sink: string[]) {
  page.on('pageerror', (err) => sink.push(err.message))
  page.on('console', (msg) => {
    if (msg.type() !== 'error') return
    const text = msg.text()
    if (IGNORED_CONSOLE.some((needle) => text.includes(needle))) return
    sink.push(text)
  })
}

test.describe('layout · desktop 1280', () => {
  test('account and console surfaces fit without page-level overflow', async ({ page }) => {
    const errors: string[] = []
    await collectErrors(page, errors)
    await signIn(page)
    await assertNoOverflow(page, 'account')

    for (const [hash, heading] of [
      ['', /overview/i],
      ['users', /users/i],
      ['groups', /groups/i],
      ['global-groups', /global groups/i],
      ['audit', /audit/i],
    ] as const) {
      await page.goto(`${process.env.E2E_BASE ?? 'https://iam.example.com'}/#/admin${hash ? `/${hash}` : ''}`)
      await expect(page.locator('h1')).toBeVisible()
      await expectHeading(page, heading)
      await assertNoOverflow(page, `admin/${hash || 'overview'}`)
    }
    expect(errors, errors.join('\n')).toHaveLength(0)
  })
})

test.describe('layout · phone 390×844', () => {
  test.use({ viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true })

  test('account and console surfaces fit the phone shell', async ({ page }) => {
    const errors: string[] = []
    await collectErrors(page, errors)
    await signIn(page)
    await assertNoOverflow(page, 'account (phone)')

    for (const [hash, heading] of [
      ['', /overview/i],
      ['users', /users/i],
      ['groups', /groups/i],
      ['audit', /audit/i],
    ] as const) {
      await page.goto(`${process.env.E2E_BASE ?? 'https://iam.example.com'}/#/admin${hash ? `/${hash}` : ''}`)
      await expect(page.locator('h1')).toBeVisible()
      await expectHeading(page, heading)
      await assertNoOverflow(page, `admin/${hash || 'overview'} (phone)`)
    }
    expect(errors, errors.join('\n')).toHaveLength(0)
  })
})

/**
 * Full-surface sweep: every console view (plus account editing, the platform
 * detail tabs, the request dialog and the developer docs) must mount without a
 * page error, a console error, or a document-level horizontal scrollbar.
 */

const BASE = process.env.E2E_BASE ?? 'https://iam.example.com'

async function platformId(page: Page): Promise<string | null> {
  return page.evaluate(async () => {
    try {
      const raw = sessionStorage.getItem('iam.portal.tokens')
      const token = raw ? (JSON.parse(raw) as { access_token?: string }).access_token : null
      const res = await fetch('/api/v1/me/platforms?limit=50', { headers: token ? { Authorization: `Bearer ${token}` } : {} })
      if (!res.ok) return null
      const body = (await res.json()) as { items?: Array<{ id: string }> }
      return body.items?.[0]?.id ?? null
    } catch {
      return null
    }
  })
}

async function sweepSurfaces(page: Page, viewportLabel: string) {
  const errors: string[] = []
  await collectErrors(page, errors)
  await signIn(page)
  await assertNoOverflow(page, `${viewportLabel} account`)

  // Inline editing keeps the same card metrics as the read-only state.
  const edit = page.getByRole('button', { name: 'Edit' })
  if (await edit.count()) {
    await edit.click()
    await assertNoOverflow(page, `${viewportLabel} account edit`)
    await page.getByRole('button', { name: 'Cancel' }).click()
  }

  const views: Array<[string, RegExp]> = [
    ['', /overview/i],
    ['users', /users/i],
    ['groups', /groups/i],
    ['global-groups', /global groups/i],
    ['templates', /templates/i],
    ['platforms', /platforms/i],
    ['requests', /requests/i],
    ['tokens', /command line/i],
    ['applications', /applications/i],
    ['sessions', /sessions/i],
    ['security', /security/i],
    ['audit', /audit/i],
  ]
  for (const [hash, heading] of views) {
    await page.goto(`${BASE}/#/admin${hash ? `/${hash}` : ''}`)
    await expect(page.locator('main h1')).toBeVisible()
    await expectHeading(page, heading)
    await assertNoOverflow(page, `${viewportLabel} admin/${hash || 'overview'}`)
  }

  // The request dialog scrolls inside its own lane; the page must not grow.
  await page.goto(`${BASE}/#/admin/requests`)
  await page.getByRole('button', { name: /New request/ }).click()
  await expect(page.getByRole('dialog')).toBeVisible()
  await assertNoOverflow(page, `${viewportLabel} requests dialog`)
  await page.keyboard.press('Escape')
  await expect(page.getByRole('dialog')).toBeHidden()

  const id = await platformId(page)
  if (id) {
    await page.goto(`${BASE}/#/admin/platforms/${id}`)
    await expect(page.locator('main h1')).toBeVisible()
    await assertNoOverflow(page, `${viewportLabel} platform overview`)
    for (const tab of ['Administrators', 'Sign-in', 'Access', 'Audit', 'Overview']) {
      const control = page.getByRole('radio', { name: tab }).or(page.getByRole('button', { name: tab })).first()
      await control.click()
      await assertNoOverflow(page, `${viewportLabel} platform tab ${tab}`)
    }
  }

  await page.goto(`${BASE}/#/docs`)
  // Desktop has the sidebar; the phone layout collapses it into a chip strip
  // and keeps the section title in <main>, so anchor on the heading.
  await expect(page.locator('main h1').first()).toBeVisible()
  await assertNoOverflow(page, `${viewportLabel} docs`)

  expect(errors, errors.join('\n')).toHaveLength(0)
}

test.describe('layout sweep · desktop 1280', () => {
  test('every surface mounts without errors or page-level overflow', async ({ page }) => {
    await sweepSurfaces(page, 'desktop')
  })
})

test.describe('layout sweep · phone 390×844', () => {
  test.use({ viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true })

  test('every surface fits the phone shell', async ({ page }) => {
    await sweepSurfaces(page, 'phone')
  })
})

test.describe('appearance · both themes', () => {
  for (const theme of ['light', 'dark'] as const) {
    test(`${theme}: console surfaces mount cleanly`, async ({ page }) => {
      await page.addInitScript((t) => localStorage.setItem('iam.theme', t), theme)
      const errors: string[] = []
      page.on('pageerror', (err) => errors.push(err.message))
      page.on('console', (msg) => {
        if (msg.type() !== 'error') return
        if (IGNORED_CONSOLE.some((needle) => msg.text().includes(needle))) return
        errors.push(msg.text())
      })
      await signIn(page)
      for (const [hash, heading] of [
        ['', /overview/i],
        ['users', /users/i],
        ['groups', /groups/i],
        ['platforms', /platforms/i],
      ] as const) {
        await page.goto(`${process.env.E2E_BASE ?? 'https://iam.example.com'}/#/admin${hash ? `/${hash}` : ''}`)
        await expect(page.locator('h1')).toBeVisible()
        await expectHeading(page, heading)
        const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)
        expect(overflow, `${theme} admin/${hash || 'overview'} overflows`).toBeLessThanOrEqual(1)
      }
      expect(await page.evaluate(() => document.documentElement.dataset.theme)).toBe(theme)
      expect(errors, errors.join('\n')).toHaveLength(0)
    })
  }
})
