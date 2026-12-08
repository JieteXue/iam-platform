import type { ViewName } from './routes'

// Grouping follows GitHub's settings sidebar: a few small, named groups rather
// than one long list, each item a page you can point someone at.
export const NAV: { group: string; items: { id: ViewName; label: string; icon: string; adminOnly?: boolean; external?: string }[] }[] = [
  { group: 'General', items: [{ id: 'overview', label: 'Overview', icon: 'home' }] },
  { group: 'My account', items: [
    { id: 'applications', label: 'Applications', icon: 'apps' },
    { id: 'sessions', label: 'Sessions', icon: 'device' },
    { id: 'security', label: 'Security', icon: 'shield' },
  ] },
  // Requests is for everyone: that is how a person discovers they can apply.
  { group: 'Access', items: [
    { id: 'requests', label: 'Requests', icon: 'inbox' },
    { id: 'platforms', label: 'Platforms', icon: 'platform' },
    { id: 'global-groups', label: 'Global groups', icon: 'users', adminOnly: true },
    { id: 'groups', label: 'Groups', icon: 'grid' },
    { id: 'users', label: 'Users', icon: 'users', adminOnly: true },
    { id: 'templates', label: 'Templates', icon: 'grid', adminOnly: true },
    { id: 'audit', label: 'Audit log', icon: 'list', adminOnly: true },
  ] },
  { group: 'Developer', items: [
    { id: 'tokens', label: 'Command line', icon: 'terminal' },
    { id: 'overview', label: 'Developer docs', icon: 'book', external: '/#/docs' },
  ] },
]

// The phone shell keeps four places one tap away and folds the rest into a
// sheet, the way iOS apps do.
export const MOBILE_TABS: { id: ViewName; label: string; icon: string }[] = [
  { id: 'overview', label: 'Home', icon: 'home' },
  { id: 'platforms', label: 'Platforms', icon: 'platform' },
  { id: 'groups', label: 'Groups', icon: 'grid' },
  { id: 'requests', label: 'Requests', icon: 'inbox' },
]

export const DESCRIPTION: Record<ViewName, string> = {
  overview: 'Your account, and what is happening across the platforms you administer.',
  users: 'Accounts, approvals and profile completeness.',
  'global-groups': 'Platform-independent groups shared with every platform administrator.',
  groups: 'Groups hold people; roles hold permissions.',
  platforms: 'Every platform you can administer.',
  platform: 'People, roles, permissions and groups of this platform.',
  requests: 'Ask for a platform, or decide the people who asked you.',
  templates: 'Reusable smart-group rules shared with every platform.',
  audit: 'Every privileged action, newest first.',
  tokens: 'Command-line tokens that act as you.',
  applications: 'The web apps you signed into with this account.',
  sessions: 'Where you are signed in right now.',
  security: 'Password, devices and sign-out.',
  notfound: 'Nothing lives at this address.',
}
