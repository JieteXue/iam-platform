import { QueryClient } from '@tanstack/react-query'

// Console data is cheap to refetch but expensive to re-request on every
// navigation. Keep it warm for a while, refresh in the background, and never
// surprise the user by refetching just because the window regained focus.
export const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 30_000,
      gcTime: 10 * 60_000,
      retry: 1,
      refetchOnWindowFocus: false,
    },
  },
})
