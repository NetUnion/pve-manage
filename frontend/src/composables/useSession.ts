import { computed } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { getMe } from '@/lib/api'
import { queryClient, queryKeys } from '@/lib/query-client'
import type { Me } from '@/lib/types'

export function fetchSession() {
  return queryClient.fetchQuery({
    queryKey: queryKeys.session,
    queryFn: getMe,
    staleTime: 30_000,
    retry: false,
  })
}

export function sessionSnapshot() {
  return queryClient.getQueryData<Me>(queryKeys.session)
}

let logoutInProgress = false

export function setLogoutInProgress(value: boolean) {
  logoutInProgress = value
}

export function isLogoutInProgress() {
  return logoutInProgress
}

export function clearUserQueries() {
  void queryClient.cancelQueries()
  queryClient.clear()
}

export function useSession() {
  const query = useQuery({
    queryKey: queryKeys.session,
    queryFn: getMe,
    staleTime: 30_000,
    retry: false,
  })
  const me = computed(() => query.data.value ?? sessionSnapshot() ?? null)
  const isAdmin = computed(() => me.value?.is_admin === true)
  return { ...query, me, isAdmin }
}
