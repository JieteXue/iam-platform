import { auditApi } from './audit'
import { githubApi } from './github'
import { groupsApi } from './groups'
import { platformsApi } from './platforms'
import { tokensApi } from './tokens'
import { usersApi } from './users'

export * from './types'

/** One call surface: every console view keeps using `api.<method>`. */
export const api = {
  ...usersApi,
  ...platformsApi,
  ...groupsApi,
  ...auditApi,
  ...tokensApi,
  ...githubApi,
}
