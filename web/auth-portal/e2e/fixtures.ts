import { test as base, expect, type Page } from '@playwright/test'

/**
 * Finder data fixtures.
 *
 * The Finder specs need sibling + nested groups to exercise drill-down, multi
 * selection and preview. Production only ships a single chain, so those cases
 * were skipped. Here we build the tree on the fly through the real admin API,
 * authenticated with the browser's own session token (no ssh / extra creds),
 * and tear it down afterwards even when an assertion throws.
 *
 * Everything is prefixed `e2e-fx-`; teardown is idempotent (404 == success).
 */

const API = '/api/v1'
const PREFIX = 'e2e-fx-'

export const ROOT_CODE = 'e2e-fx-a'

export interface FinderFixtureData {
  ids: string[]
  rootCode: string
  username: string
}

interface RawResponse {
  status: number
  ok: boolean
  body: unknown
  text: string
}

/** Read the portal access token the page stored after sign-in. */
async function accessToken(page: Page): Promise<string> {
  const token = await page.evaluate(() => {
    try {
      const raw = sessionStorage.getItem('iam.portal.tokens')
      if (!raw) return null
      return (JSON.parse(raw) as { access_token?: string }).access_token ?? null
    } catch {
      return null
    }
  })
  if (!token) throw new Error('no access token in sessionStorage — call signIn(page) first')
  return token
}

/** Run one authenticated request inside the page (same origin, real token). */
async function api(page: Page, token: string, method: string, path: string, body?: unknown): Promise<RawResponse> {
  return page.evaluate(
    async ({ token, method, path, body }) => {
      const res = await fetch(path, {
        method,
        headers: {
          Authorization: `Bearer ${token}`,
          ...(body === undefined ? {} : { 'Content-Type': 'application/json' }),
        },
        body: body === undefined ? undefined : JSON.stringify(body),
      })
      const text = await res.text()
      let parsed: unknown = null
      try {
        parsed = text ? JSON.parse(text) : null
      } catch {
        parsed = null
      }
      return { status: res.status, ok: res.ok, body: parsed, text }
    },
    { token, method, path, body },
  )
}

function ensure(res: RawResponse, what: string): RawResponse {
  if (!res.ok) throw new Error(`${what} failed: HTTP ${res.status} ${res.text}`)
  return res
}

/** Delete any stray `e2e-fx-*` groups left by a previous crashed run. */
async function purge(page: Page, token: string): Promise<void> {
  const res = ensure(
    await api(page, token, 'GET', `${API}/groups?group_type=GLOBAL&q=${PREFIX}&limit=200`),
    'list leftover fixtures',
  )
  const items = ((res.body as { items?: Array<{ id: string }> })?.items ?? []).map((g) => g.id)
  // children before parents: sort by depth is unknown, so retry until empty.
  let remaining = items
  for (let round = 0; round < 6 && remaining.length; round++) {
    const still: string[] = []
    for (const id of remaining) {
      const del = await api(page, token, 'DELETE', `${API}/groups/${id}`)
      if (!del.ok && del.status !== 404) still.push(id)
    }
    remaining = still
  }
}

/**
 * Create the tree:
 *
 *   e2e-fx-a          (root, has member e2e-runner)
 *     ├ e2e-fx-a-child1
 *     └ e2e-fx-a-child2
 *   e2e-fx-b          (root sibling of a)
 */
export async function createFinderFixtures(page: Page): Promise<FinderFixtureData> {
  const token = await accessToken(page)
  await purge(page, token)

  const create = async (code: string, parent?: string): Promise<string> => {
    const res = ensure(
      await api(page, token, 'POST', `${API}/groups`, {
        code,
        name: code,
        group_type: 'GLOBAL',
        ...(parent ? { parent_group_id: parent } : {}),
      }),
      `create group ${code}`,
    )
    const id = (res.body as { id?: string })?.id
    if (!id) throw new Error(`create group ${code} returned no id: ${res.text}`)
    return id
  }

  const a = await create(`${PREFIX}a`)
  const b = await create(`${PREFIX}b`)
  const child1 = await create(`${PREFIX}a-child1`, a)
  const child2 = await create(`${PREFIX}a-child2`, a)

  const me = ensure(await api(page, token, 'GET', `${API}/me/profile`), 'read own profile')
  const user = (me.body as { user?: { id?: string; username?: string } }).user
  if (!user?.id) throw new Error('profile has no user id')
  ensure(
    await api(page, token, 'POST', `${API}/groups/${a}/members`, { user_id: user.id }),
    'add self as member',
  )

  return { ids: [a, b, child1, child2], rootCode: ROOT_CODE, username: user.username ?? '' }
}

/** Delete the tree, children first, tolerating already-gone rows. */
export async function deleteFinderFixtures(page: Page, ids: string[]): Promise<void> {
  const token = await accessToken(page)
  // Deepest last-created first: our creation order is [a, b, child1, child2].
  const order = [...ids].reverse()
  for (const id of order) {
    const res = await api(page, token, 'DELETE', `${API}/groups/${id}`)
    if (!res.ok && res.status !== 404) {
      throw new Error(`delete group ${id} failed: HTTP ${res.status} ${res.text}`)
    }
  }
}

export interface FinderFixture {
  /** True once the tree exists; tests `test.skip(!finder.ok, …)` on false. */
  ok: boolean
  data: FinderFixtureData | null
  /** Build the tree now (call from beforeEach after sign-in, before navigation). */
  ensure(): Promise<boolean>
}

/* ---------------------------------------------------------------------------
 * Platform Finder fixtures
 *
 * The platform-group Finder cases used to derive everything from whatever
 * platform rendered first, so they skipped (or flaked) whenever that platform
 * had no groups. We instead prepare two sibling groups in one platform the
 * signed-in admin can administer, tell the spec which platform to open, and
 * remove the groups afterwards.
 * ------------------------------------------------------------------------- */

export interface PlatformFinderData {
  ids: string[]
  platformId: string
  platformName: string
}

export interface PlatformFinderFixture {
  ok: boolean
  data: PlatformFinderData | null
  ensure(): Promise<boolean>
}

/** Prefer the calendar platform (stable, has real content) when present. */
function pickPlatform(rows: Array<{ id: string; code?: string; name: string }>) {
  return rows.find((p) => p.code === 'calendar') ?? rows[0]
}

async function createPlatformFinderFixtures(page: Page): Promise<PlatformFinderData> {
  const token = await accessToken(page)

  const mine = ensure(await api(page, token, 'GET', `${API}/me/platforms?limit=200`), 'list my platforms')
  const rows = ((mine.body as { items?: Array<{ id: string; code?: string; name: string }> })?.items ?? [])
  const platform = rows.length ? pickPlatform(rows) : undefined
  if (!platform) throw new Error('signed-in admin can administer no platform')

  // Clear leftovers from a crashed run in this platform only.
  const existing = ensure(
    await api(page, token, 'GET', `${API}/groups?group_type=PLATFORM&platform_id=${platform.id}&q=${PREFIX}pg&limit=200`),
    'list leftover platform fixtures',
  )
  for (const g of (existing.body as { items?: Array<{ id: string }> })?.items ?? []) {
    const del = await api(page, token, 'DELETE', `${API}/groups/${g.id}`)
    if (!del.ok && del.status !== 404) throw new Error(`purge ${g.id} failed: HTTP ${del.status} ${del.text}`)
  }

  const create = async (code: string): Promise<string> => {
    const res = ensure(
      await api(page, token, 'POST', `${API}/groups`, {
        code,
        name: code,
        group_type: 'PLATFORM',
        platform_id: platform.id,
      }),
      `create platform group ${code}`,
    )
    const id = (res.body as { id?: string })?.id
    if (!id) throw new Error(`create platform group ${code} returned no id: ${res.text}`)
    return id
  }

  const first = await create(`${PREFIX}pg-1`)
  const second = await create(`${PREFIX}pg-2`)

  return { ids: [first, second], platformId: platform.id, platformName: platform.name }
}

export const test = base.extend<{ finder: FinderFixture; platformFinder: PlatformFinderFixture }>({
  finder: async ({ page }, use) => {
    const fixture: FinderFixture = {
      ok: false,
      data: null,
      async ensure() {
        try {
          fixture.data = await createFinderFixtures(page)
          fixture.ok = true
          return true
        } catch (err) {
          console.error('[finder fixture] create failed:', err)
          fixture.ok = false
          return false
        }
      },
    }
    await use(fixture)
    // Teardown always runs — pass or fail — only if we created something.
    if (fixture.ok && fixture.data) {
      try {
        await deleteFinderFixtures(page, fixture.data.ids)
      } catch (err) {
        console.error('[finder fixture] teardown failed:', err)
      }
    }
  },

  platformFinder: async ({ page }, use) => {
    const fixture: PlatformFinderFixture = {
      ok: false,
      data: null,
      async ensure() {
        try {
          fixture.data = await createPlatformFinderFixtures(page)
          fixture.ok = true
          return true
        } catch (err) {
          console.error('[platform finder fixture] create failed:', err)
          fixture.ok = false
          return false
        }
      },
    }
    await use(fixture)
    if (fixture.ok && fixture.data) {
      try {
        await deleteFinderFixtures(page, fixture.data.ids)
      } catch (err) {
        console.error('[platform finder fixture] teardown failed:', err)
      }
    }
  },
})

export { expect }
