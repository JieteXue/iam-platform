import { test, expect } from './fixtures'
import type { Page } from '@playwright/test'
import { signIn, openAdmin, expectHeading } from './helpers'

/**
 * Finder interaction contract (macOS column view semantics).
 *
 * The Finder strip renders one `role="listbox"` per column; rows carry
 * `data-item-id` and the focused row also carries `data-selected="1"`.
 * Column count is the only stable proxy for the drill-down path:
 *   Groups:        [platforms] → [groups + members] → [children + members] …
 *   Global groups: [root groups] → [children + members] → …
 */

const columns = (page: Page) => page.getByRole('listbox')
const column = (page: Page, index: number) => columns(page).nth(index)
const rowsIn = (page: Page, index: number) => column(page, index).locator('[data-item-id]')
const selectedIn = (page: Page, index: number) => column(page, index).locator('[data-selected="1"]')

/**
 * Click the pane's own background ("blank area").
 *
 * Empty states and section headers are `pointer-events-none`, so a real click
 * lands on the pane and follows the `target === currentTarget` contract. We
 * click near the bottom edge to stay clear of the row list.
 */
async function clickBlank(page: Page, index: number) {
  const col = column(page, index)
  const box = await col.boundingBox()
  if (!box) throw new Error('column has no box')
  await page.mouse.click(box.x + 8, box.y + box.height - 8)
}

/** Member (file) rows always render `@username`; folders never do. */
const groupRows = (page: Page, index: number) =>
  rowsIn(page, index).filter({ hasNotText: '@' })

/**
 * Wait until a Finder column has finished its first load: either rows exist or
 * the pane shows its empty label. `count()` alone races the fetch.
 */
async function awaitLoaded(page: Page, index: number) {
  const col = column(page, index)
  await expect(col).toBeVisible()
  await expect(
    col.locator('[data-item-id]').first().or(col.getByText(/No (global )?groups|Empty group|No members/)).first(),
  ).toBeVisible()
}

/** Open the platform column row whose label is the fixture's platform. */
async function openFixturePlatform(page: Page, name: string) {
  const row = rowsIn(page, 0).filter({ hasText: name }).first()
  await expect(row).toBeVisible()
  await row.click()
  await expect(columns(page)).toHaveCount(2)
  await awaitLoaded(page, 1)
}

test.describe('Finder · platform groups', () => {
  test.beforeEach(async ({ page, platformFinder }) => {
    await signIn(page)
    // Prepare two sibling groups inside one platform we can administer, so the
    // drill-down / multi-selection cases never depend on ambient data.
    await platformFinder.ensure()
    await openAdmin(page, 'groups')
    await expectHeading(page, /groups/i)
    // Regression guard: the view must render, not its error boundary
    // (this caught a real `Menuitem must be used within MenuContent` crash).
    await expect(page.getByText('This page hit an error')).toHaveCount(0)
  })

  test('drills platform → group and opens the next column', async ({ page, platformFinder }) => {
    test.skip(!platformFinder.ok, 'platform fixtures unavailable')
    const { ids, platformName } = platformFinder.data!
    await openFixturePlatform(page, platformName)

    const group = page.locator(`[data-item-id="${ids[0]}"]`)
    await expect(group).toBeVisible()
    await group.click()
    await expect(columns(page)).toHaveCount(3)
    // The drilled folder stays selected in its own column (visual path).
    await expect(selectedIn(page, 1)).toHaveCount(1)
    await expect(selectedIn(page, 1)).toHaveAttribute('data-item-id', ids[0])
  })

  test('keyboard: ArrowDown selects, Enter drills in, ArrowLeft steps back', async ({ page, platformFinder }) => {
    test.skip(!platformFinder.ok, 'platform fixtures unavailable')
    const { ids, platformName } = platformFinder.data!
    await openFixturePlatform(page, platformName)

    // Reset the path to [platform] so column 1 is focused with nothing selected.
    await clickBlank(page, 1)
    await expect(columns(page)).toHaveCount(2)
    await expect(selectedIn(page, 1)).toHaveCount(0)
    // The fixture groups must be settled again (a background refetch can clear
    // the column for a moment) before the first key press lands.
    await expect(groupRows(page, 1).first()).toBeVisible()

    const finder = page.getByLabel('Finder column view')
    await finder.focus()
    await page.keyboard.press('ArrowDown')
    await expect(selectedIn(page, 1)).toHaveCount(1)

    await page.keyboard.press('Enter')
    await expect(columns(page)).toHaveCount(3)

    await page.keyboard.press('ArrowLeft')
    await expect(columns(page)).toHaveCount(3)
    await expect(selectedIn(page, 1)).toHaveCount(1)

    // Focus really moved back to column 1: ArrowDown walks its own rows now
    // (the fixture always provides two siblings).
    const before = await selectedIn(page, 1).getAttribute('data-item-id')
    await page.keyboard.press('ArrowDown')
    await expect
      .poll(async () => selectedIn(page, 1).getAttribute('data-item-id'))
      .not.toBe(before)
    expect(ids).toContain(await selectedIn(page, 1).getAttribute('data-item-id'))
  })

  test('clicking a column blank area closes the deeper columns', async ({ page, platformFinder }) => {
    test.skip(!platformFinder.ok, 'platform fixtures unavailable')
    const { ids, platformName } = platformFinder.data!
    await openFixturePlatform(page, platformName)

    await page.locator(`[data-item-id="${ids[0]}"]`).click()
    await expect(columns(page)).toHaveCount(3)

    await clickBlank(page, 1)
    await expect(columns(page)).toHaveCount(2)
    await expect(selectedIn(page, 1)).toHaveCount(0)
  })

  test('right-click opens the menu and does not navigate or scroll', async ({ page, platformFinder }) => {
    test.skip(!platformFinder.ok, 'platform fixtures unavailable')
    const { ids, platformName } = platformFinder.data!
    await openFixturePlatform(page, platformName)

    const url = page.url()
    const scrollY = await page.evaluate(() => window.scrollY)

    await page.locator(`[data-item-id="${ids[0]}"]`).click({ button: 'right' })
    await expect(page.getByRole('menuitem', { name: /Rename group/ })).toBeVisible()
    await expect(page.getByRole('menuitem', { name: /Delete group/ })).toBeVisible()
    await expect(page.getByRole('menuitem', { name: /New group/ })).toBeVisible()

    await page.keyboard.press('Escape')
    await expect(page.getByRole('menuitem', { name: /Rename group/ })).toBeHidden()

    expect(page.url()).toBe(url)
    expect(await page.evaluate(() => window.scrollY)).toBe(scrollY)
    // A right-click selects the row (as macOS Finder does) and therefore opens
    // its contents pane; the menu must not navigate or scroll, but the path
    // legitimately grows to [platforms] [groups] [members].
    await expect(columns(page)).toHaveCount(3)
    await expect(selectedIn(page, 1)).toHaveAttribute('data-item-id', ids[0])
  })

  test('Meta-click builds one multi-selection and Escape clears it', async ({ page, platformFinder }) => {
    test.skip(!platformFinder.ok, 'platform fixtures unavailable')
    const { ids, platformName } = platformFinder.data!
    await openFixturePlatform(page, platformName)

    await page.locator(`[data-item-id="${ids[0]}"]`).click({ modifiers: ['Meta'] })
    await page.locator(`[data-item-id="${ids[1]}"]`).click({ modifiers: ['Meta'] })
    await expect(page.getByText('2 selected')).toBeVisible()

    await page.getByLabel('Finder column view').focus()
    await page.keyboard.press('Escape')
    await expect(page.getByText('2 selected')).toBeHidden()
    await expect(selectedIn(page, 1)).toHaveCount(0)
  })

  test('rubber-band drag inside an outer column selects without collapsing the path', async ({ page, platformFinder }) => {
    // Regression: a blank pointerdown used to run the "blank click" handler
    // immediately, which closed the deeper column mid-drag and made the
    // selection land on the wrong rows.
    test.skip(!platformFinder.ok, 'platform fixtures unavailable')
    const { ids, platformName } = platformFinder.data!
    await openFixturePlatform(page, platformName)

    await page.locator(`[data-item-id="${ids[0]}"]`).click()
    await expect(columns(page)).toHaveCount(3)
    await awaitLoaded(page, 1)

    const rows = rowsIn(page, 1)
    // Press below the last row (blank) and sweep upward: every row the band
    // covers is selected. The path must stay open — that is the regression.
    const rowCount = await rows.count()
    const wanted: string[] = []
    for (let i = 0; i < rowCount; i++) wanted.push((await rows.nth(i).getAttribute('data-item-id'))!)
    const box = (await column(page, 1).boundingBox())!
    const first = (await rows.nth(0).boundingBox())!
    const second = (await rows.nth(rowCount - 1).boundingBox())!
    // Start in the middle of the pane: the right gutter is the scrollbar and
    // a press there must scroll, not start a rubber band.
    const x = box.x + box.width / 2
    // Start at the pane's bottom blank area: the member header sits right
    // below the last folder, so "below row 2 + 40px" can land on its input.
    const startY = box.y + box.height - 6
    await page.mouse.move(x, startY)
    await page.mouse.down()
    await page.mouse.move(x, first.y + 2, { steps: 14 })
    await page.mouse.up()

    // The path is untouched (the drilled column is still open) and both rows
    // in the dragged column are selected as one run.
    await expect(columns(page)).toHaveCount(3)
    const selected = column(page, 1).locator('[data-selected="1"]')
    await expect(selected).toHaveCount(rowCount)
    for (const id of wanted) await expect(page.locator(`[data-item-id="${id}"][data-selected="1"]`)).toHaveCount(1)
    await expect(page.getByText(`${rowCount} selected`)).toBeVisible()
  })

  test('member filters are clickable and the column stays inside the card', async ({ page, platformFinder }) => {
    test.skip(!platformFinder.ok, 'platform fixtures unavailable')
    const { ids, platformName } = platformFinder.data!
    await openFixturePlatform(page, platformName)
    await page.locator(`[data-item-id="${ids[0]}"]`).click()
    await expect(columns(page)).toHaveCount(3)

    // The member header used to sit behind `pointer-events-none`, so the
    // filter input and the source select could not be clicked at all.
    const filter = page.getByRole('textbox', { name: 'Filter members in this group' })
    await filter.click()
    await filter.pressSequentially('run')
    await expect(filter).toHaveValue('run')
    await filter.fill('')

    const source = page.getByRole('button', { name: 'Filter members by source' })
    await source.click()
    await expect(page.getByRole('menuitemradio', { name: 'Direct only' })).toBeVisible()
    await page.keyboard.press('Escape')

    // The member column must scroll inside the card, never grow past it and be
    // clipped (which made the last rows unreachable).
    const pane = await columns(page).nth(2).boundingBox()
    const card = await page.locator('.glass-card').first().boundingBox()
    // The column is bounded by the card and scrolls inside it; before the fix
    // it grew to its content height and was clipped.
    expect(pane!.height).toBeLessThanOrEqual(card!.height)
    expect(await columns(page).nth(2).evaluate((el) => getComputedStyle(el).overflowY)).toBe('auto')
  })

  test('Backspace steps back one column', async ({ page, platformFinder }) => {
    // useFinderKeyboard maps Backspace to "go back" (macOS Finder also accepts
    // ⌘↑ / ⌘[); the keymap is shared by both Finder surfaces.
    test.skip(!platformFinder.ok, 'platform fixtures unavailable')
    const { ids, platformName } = platformFinder.data!
    await openFixturePlatform(page, platformName)

    await page.locator(`[data-item-id="${ids[0]}"]`).click()
    await expect(columns(page)).toHaveCount(3)
    await page.keyboard.press('Backspace')
    await expect(columns(page)).toHaveCount(2)
  })
})

test.describe('Finder · global groups', () => {
  test.beforeEach(async ({ page, finder }) => {
    await signIn(page)
    // Build the e2e-fx tree while signed in, before navigating so the view
    // loads it on first paint. Teardown runs in the fixture even on failure.
    await finder.ensure()
    await openAdmin(page, 'global-groups')
    await expectHeading(page, /global groups/i)
    await expect(page.getByText('This page hit an error')).toHaveCount(0)
  })

  test('drills into a global group and opens the next column', async ({ page, finder }) => {
    test.skip(!finder.ok, 'finder fixtures unavailable')
    const { ids, rootCode } = finder.data!
    const root = page.locator(`[data-item-id="${ids[0]}"]`)
    await expect(root).toBeVisible()
    await root.click()
    await expect(columns(page)).toHaveCount(2)
    await expect(page.getByText('Global groups', { exact: true }).first()).toBeVisible()
    await awaitLoaded(page, 1)

    // Fixture child folder lives in the second column; drilling opens a third.
    const child = page.locator(`[data-item-id="${ids[2]}"]`)
    await expect(child).toBeVisible()
    await child.click()
    await expect(columns(page)).toHaveCount(3)
    await expect(page.getByText(rootCode, { exact: true }).first()).toBeVisible()
  })

  test('keyboard: ArrowDown selects and Enter drills into the highlighted group', async ({ page, finder }) => {
    test.skip(!finder.ok, 'finder fixtures unavailable')
    await awaitLoaded(page, 0)

    await page.getByLabel('Finder column view').focus()
    await page.keyboard.press('ArrowDown')
    await expect(selectedIn(page, 0)).toHaveCount(1)

    await page.keyboard.press('Enter')
    await expect(columns(page)).toHaveCount(2)

    await page.keyboard.press('ArrowLeft')
    await expect(columns(page)).toHaveCount(2)
    await expect(selectedIn(page, 0)).toHaveCount(1)
  })

  test('clicking a column blank area closes the deeper columns', async ({ page, finder }) => {
    test.skip(!finder.ok, 'finder fixtures unavailable')
    const { ids } = finder.data!
    await page.locator(`[data-item-id="${ids[0]}"]`).click()
    await expect(columns(page)).toHaveCount(2)
    await awaitLoaded(page, 1)

    await page.locator(`[data-item-id="${ids[2]}"]`).click()
    await expect(columns(page)).toHaveCount(3)

    await clickBlank(page, 1)
    await expect(columns(page)).toHaveCount(2)
  })

  test('right-click opens the menu and does not navigate or scroll', async ({ page, finder }) => {
    test.skip(!finder.ok, 'finder fixtures unavailable')
    const { ids } = finder.data!
    const url = page.url()
    const scrollY = await page.evaluate(() => window.scrollY)

    const root = page.locator(`[data-item-id="${ids[0]}"]`)
    await expect(root).toBeVisible()
    await root.click({ button: 'right' })
    await expect(page.getByRole('menuitem', { name: /Rename group/ })).toBeVisible()

    await page.keyboard.press('Escape')
    await expect(page.getByRole('menuitem', { name: /Rename group/ })).toBeHidden()

    expect(page.url()).toBe(url)
    expect(await page.evaluate(() => window.scrollY)).toBe(scrollY)
  })

  test('Meta-click builds one multi-selection and Escape clears it', async ({ page, finder }) => {
    test.skip(!finder.ok, 'finder fixtures unavailable')
    const { ids } = finder.data!
    const first = page.locator(`[data-item-id="${ids[0]}"]`)
    const second = page.locator(`[data-item-id="${ids[1]}"]`)
    await expect(first).toBeVisible()
    await expect(second).toBeVisible()

    await first.click({ modifiers: ['Meta'] })
    await second.click({ modifiers: ['Meta'] })
    await expect(page.getByText('2 selected')).toBeVisible()

    await page.getByLabel('Finder column view').focus()
    await page.keyboard.press('Escape')
    await expect(page.getByText('2 selected')).toBeHidden()
    await expect(selectedIn(page, 0)).toHaveCount(0)
  })

  test('rubber-band drag selects several rows and keeps the column open', async ({ page, finder }) => {
    test.skip(!finder.ok, 'finder fixtures unavailable')
    const { ids } = finder.data!
    // Drill two levels: column 1 is no longer the deepest, so a blank
    // pointerdown that closes deeper columns would be visible here.
    await page.locator(`[data-item-id="${ids[0]}"]`).click()
    await expect(columns(page)).toHaveCount(2)
    await awaitLoaded(page, 1)
    await page.locator(`[data-item-id="${ids[2]}"]`).click()
    await expect(columns(page)).toHaveCount(3)

    const rows = rowsIn(page, 1)
    const box = (await column(page, 1).boundingBox())!
    const first = (await rows.nth(0).boundingBox())!
    // Start in the middle of the pane: the right gutter is the scrollbar and
    // a press there must scroll, not start a rubber band. The pane's bottom is
    // blank below the last row/member header.
    const x = box.x + box.width / 2
    const startY = box.y + box.height - 6
    await page.mouse.move(x, startY)
    await page.mouse.down()
    await page.mouse.move(x, first.y + 2, { steps: 14 })
    await page.mouse.up()

    await expect(columns(page)).toHaveCount(3)
    // Every row the band touched is selected (folders and members alike).
    const bandTop = first.y + 2
    const covered: string[] = []
    for (let i = 0; i < (await rows.count()); i++) {
      const b = await rows.nth(i).boundingBox()
      const id = await rows.nth(i).getAttribute('data-item-id')
      if (b && id && b.y + b.height > bandTop && b.y < startY) covered.push(id)
    }
    expect(covered.length).toBeGreaterThanOrEqual(2)
    const selected = column(page, 1).locator('[data-selected="1"]')
    await expect(selected).toHaveCount(covered.length)
    for (const id of covered) await expect(page.locator(`[data-item-id="${id}"][data-selected="1"]`)).toHaveCount(1)
    await expect(page.getByText(`${covered.length} selected`)).toBeVisible()
  })

  test('selecting a member shows the preview pane', async ({ page, finder }) => {
    test.skip(!finder.ok, 'finder fixtures unavailable')
    const { ids } = finder.data!
    await page.locator(`[data-item-id="${ids[0]}"]`).click()
    await expect(columns(page)).toHaveCount(2)
    await awaitLoaded(page, 1)

    // Member rows render `@username`; folders never do.
    const member = rowsIn(page, 1).filter({ hasText: '@' }).first()
    await expect(member).toBeVisible()
    await member.click()

    // The preview pane (not the row) offers a direct "Remove from group" action
    // and echoes the member's @handle — proof the selection drove the preview.
    await expect(page.getByRole('button', { name: 'Remove from group' })).toBeVisible()
  })
})
