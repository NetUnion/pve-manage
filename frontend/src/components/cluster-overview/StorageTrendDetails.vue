<script setup lang="ts">
import { computed, ref } from 'vue'
import { HardDrive, Network } from '@lucide/vue'
import { Badge } from '@/components/ui/badge'
import { formatPercent } from '@/lib/format'
import MiniTrend from './MiniTrend.vue'
import type { StorageDisplay } from './overview-utils'
import type { ClusterOverviewRange } from '@/lib/types'

const props = defineProps<{
  item: StorageDisplay
  items?: StorageDisplay[]
  now: number
  range: ClusterOverviewRange
}>()

function storageIdentity(item: StorageDisplay) {
  return `${item.storage.key}:${item.storage.nodes.join(',')}`
}

const activeKey = ref(storageIdentity(props.item))
const choices = computed(() => props.items?.length ? props.items : [props.item])
const selectedItem = computed(() => choices.value.find((item) => storageIdentity(item) === activeKey.value) ?? choices.value[0])

function statusDot(item: StorageDisplay) {
  if (!item.storage.configured || item.availabilityState === 'unknown') return 'bg-muted-foreground'
  return item.availabilityState === 'fresh' && item.availableNodes.length ? 'bg-success' : 'bg-warning'
}
</script>

<template>
  <section
    class="min-w-0 rounded-lg border border-border bg-card p-3"
    :data-storage-trend-key="selectedItem.storage.key"
    :data-storage-trend-node="selectedItem.storage.shared ? '' : selectedItem.storage.nodes[0]"
  >
    <div v-if="choices.length > 1" role="tablist" aria-label="本地存储趋势" class="mb-2 flex max-w-full gap-1 overflow-x-auto rounded-md bg-surface-subtle p-1">
      <button
        v-for="option in choices"
        :key="storageIdentity(option)"
        type="button"
        role="tab"
        :aria-selected="storageIdentity(option) === storageIdentity(selectedItem)"
        :tabindex="storageIdentity(option) === storageIdentity(selectedItem) ? 0 : -1"
        :data-storage-tab-key="option.storage.key"
        class="flex min-w-0 flex-1 items-center justify-center gap-1.5 whitespace-nowrap rounded px-2 py-1 text-[10px] outline-none transition-colors focus-visible:ring-2 focus-visible:ring-ring/30"
        :class="storageIdentity(option) === storageIdentity(selectedItem) ? 'bg-card font-medium text-foreground shadow-xs' : 'text-muted-foreground hover:text-foreground'"
        @click="activeKey = storageIdentity(option)"
      >
        <span class="size-1.5 shrink-0 rounded-full" :class="statusDot(option)" :title="option.storage.configured ? option.availabilityBadgeLabel : '未配置'" aria-hidden="true" />
        <span class="max-w-28 truncate" :title="option.storage.name">{{ option.storage.name }}</span>
        <span class="shrink-0 tabular-nums">{{ formatPercent(option.usedRatio, 0) }}</span>
      </button>
    </div>
    <header class="mb-2 flex min-w-0 flex-wrap items-center gap-1.5">
      <Network v-if="selectedItem.storage.shared" class="size-3.5 shrink-0 text-warning" aria-hidden="true" />
      <HardDrive v-else class="size-3.5 shrink-0 text-warning" aria-hidden="true" />
      <h4 class="break-words text-xs font-semibold">{{ selectedItem.storage.name }}</h4>
      <span class="break-all font-mono text-[10px] text-muted-foreground">{{ selectedItem.storage.key }}</span>
      <Badge :variant="selectedItem.availabilityBadgeVariant" class="px-1.5 py-0 text-[9px]">{{ selectedItem.availabilityBadgeLabel }}</Badge>
    </header>
    <div :role="choices.length > 1 ? 'tabpanel' : undefined" :aria-label="choices.length > 1 ? `${selectedItem.storage.name} 趋势详情` : undefined">
      <MiniTrend :label="`${selectedItem.storage.name} 存储使用率`" :series="selectedItem.trendSeries" :now="now" :range="range" />
      <dl class="mt-2 grid grid-cols-2 gap-x-3 gap-y-1.5 border-t border-border pt-2 text-[10px] leading-4">
        <div class="min-w-0">
          <dt class="text-muted-foreground">所属节点（配置范围）</dt>
          <dd class="mt-0.5 break-words font-medium">{{ selectedItem.storage.nodes.length ? selectedItem.storage.nodes.join('、') : '无可见节点' }}</dd>
        </div>
        <div class="min-w-0">
          <dt class="text-muted-foreground">{{ selectedItem.availableNodesLabel }}</dt>
          <dd class="mt-0.5 break-words font-medium" :class="selectedItem.availableNodesClass">{{ selectedItem.availableNodesText }}</dd>
        </div>
        <div v-if="selectedItem.unavailableNodes.length" class="col-span-2 text-warning">不可用 / 离线：{{ selectedItem.unavailableNodes.join('、') }}</div>
      </dl>
      <p v-if="selectedItem.storage.configured && !selectedItem.availableNodes.length" class="mt-1 text-[10px] font-medium leading-4 text-warning">
        {{ selectedItem.availabilityState === 'fresh' ? '当前不可用于创建虚拟机' : selectedItem.availabilityState === 'stale' ? '上次采样不可用于创建，请刷新确认' : '可用状态未知，请刷新确认' }}
      </p>
    </div>
  </section>
</template>
