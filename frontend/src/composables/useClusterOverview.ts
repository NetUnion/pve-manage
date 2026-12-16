import { computed, onBeforeUnmount, ref, toValue, type MaybeRefOrGetter } from 'vue'
import { keepPreviousData, useQuery } from '@tanstack/vue-query'
import { getClusterOverview } from '@/lib/api'
import { queryKeys } from '@/lib/query-client'
import type { ClusterOverviewRange } from '@/lib/types'

export function useClusterOverview(
  enabled: MaybeRefOrGetter<boolean> = true,
  range: MaybeRefOrGetter<ClusterOverviewRange> = '24h',
) {
  return useQuery({
    queryKey: computed(() => {
      const value = toValue(range)
      return value === '24h' ? queryKeys.clusterOverview : [...queryKeys.clusterOverview, value]
    }),
    queryFn: () => getClusterOverview(toValue(range)),
    enabled: computed(() => toValue(enabled)),
    placeholderData: keepPreviousData,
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
