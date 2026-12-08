import { existsSync, readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { defineConfig } from '@playwright/test'

// Three-line .env reader: E2E credentials belong to a person, not the repo, so
// they live in an untracked .env.e2e at the repo root. Real env vars win.
for (const candidate of [resolve(process.cwd(), '.env.e2e'), resolve(process.cwd(), '../../.env.e2e')]) {
  if (!existsSync(candidate)) continue
  for (const line of readFileSync(candidate, 'utf8').split('\n')) {
    const match = line.match(/^\s*([A-Z0-9_]+)\s*=\s*(.*?)\s*$/)
    if (match && !process.env[match[1]]) process.env[match[1]] = match[2].replace(/^["']|["']$/g, '')
  }
  break
}

const baseURL = process.env.E2E_BASE ?? 'https://iam.example.com'

export default defineConfig({
  testDir: './e2e',
  timeout: 45_000,
  expect: { timeout: 10_000 },
  // Production is a shared deployment: one browser at a time keeps runs from
  // interfering with each other (and with whoever is using the console).
  workers: 1,
  fullyParallel: false,
  forbidOnly: Boolean(process.env.CI),
  retries: 0,
  reporter: [['list']],
  use: {
    baseURL,
    viewport: { width: 1280, height: 900 },
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
    actionTimeout: 15_000,
  },
})
