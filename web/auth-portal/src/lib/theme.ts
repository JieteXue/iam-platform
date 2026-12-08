// Appearance: system (default), light or dark. The resolved value is written
// to <html data-theme> (our CSS) and <html class="dark"> (fumadocs/Tailwind
// `dark:` variants), and mirrored to color-scheme so form controls match.
export type ThemeMode = 'system' | 'light' | 'dark'
const KEY = 'iam.theme'
const listeners = new Set<() => void>()
const media = typeof window !== 'undefined' ? window.matchMedia('(prefers-color-scheme: dark)') : null

export function themeMode(): ThemeMode {
  try {
    const v = localStorage.getItem(KEY)
    if (v === 'light' || v === 'dark' || v === 'system') return v
  } catch {
    /* private mode */
  }
  return 'system'
}

export function resolvedTheme(): 'light' | 'dark' {
  const mode = themeMode()
  if (mode !== 'system') return mode
  return media?.matches ? 'dark' : 'light'
}

function paint() {
  const root = document.documentElement
  const dark = resolvedTheme() === 'dark'
  root.dataset.theme = dark ? 'dark' : 'light'
  root.classList.toggle('dark', dark)
  root.style.colorScheme = dark ? 'dark' : 'light'
}

export function applyTheme() {
  paint()
  listeners.forEach((fn) => fn())
}

export function setThemeMode(mode: ThemeMode) {
  try {
    localStorage.setItem(KEY, mode)
  } catch {
    /* ignore */
  }
  applyTheme()
}

import { useEffect, useState } from 'react'

export function useThemeMode(): ThemeMode {
  const [mode, setMode] = useState<ThemeMode>(themeMode())
  useEffect(() => subscribeTheme(() => setMode(themeMode())), [])
  return mode
}

export function useResolvedTheme(): 'light' | 'dark' {
  const [value, setValue] = useState<'light' | 'dark'>(resolvedTheme())
  useEffect(() => subscribeTheme(() => setValue(resolvedTheme())), [])
  return value
}

export function subscribeTheme(fn: () => void): () => void {
  listeners.add(fn)
  return () => listeners.delete(fn)
}

// Follow the OS while in "system" mode.
media?.addEventListener?.('change', () => {
  if (themeMode() === 'system') applyTheme()
})

applyTheme()
