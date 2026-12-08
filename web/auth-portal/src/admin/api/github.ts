import { getJSON, type LinkedIdentitiesResponse } from './client'

/** github endpoints — merged into `api` by index.ts. */
export const githubApi = {
  linkedIdentities: (userId: string) => getJSON<LinkedIdentitiesResponse>(`/users/${userId}/linked-identities`),
}
