import { computed, onBeforeUnmount, ref, toValue, type MaybeRefOrGetter } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { getClusterOverview } from '@/lib/api'
import { queryKeys } from '@/lib/query-client'

export function useClusterOverview(enabled: MaybeRefOrGetter<boolean> = true) {
  return useQuery({
    queryKey: queryKeys.clusterOverview,
    queryFn: getClusterOverview,
    enabled: computed(() => toValue(enabled)),
    staleTime: 15_000,
    refetchInterval: 30_000,
    refetchIntervalInBackground: false,
    retry: false,
  })
}

export function useOverviewClock() {
  const now = ref(Date.now())
  const timer = window.setInterval(() => { now.value = Date.now() }, 30_000)
  onBeforeUnmount(() => window.clearInterval(timer))
  return now
}
