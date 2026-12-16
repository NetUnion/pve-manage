<script setup lang="ts">
import { computed, ref } from 'vue'
import { ChevronDown, ChevronRight, HardDrive, Network } from '@lucide/vue'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { formatBytes, formatPercent } from '@/lib/format'
import type { SampleState } from '@/lib/cluster-capacity'
import type { ClusterOverviewRange, NodeOverview, StorageOverview } from '@/lib/types'
import { useMediaQuery } from '@/composables/useMediaQuery'
import MiniTrend from './MiniTrend.vue'
import StorageTrendDetails from './StorageTrendDetails.vue'
import { barStyle, storageDisplay } from './overview-utils'

const props = defineProps<{
  clusterKey: string
  storages: StorageOverview[]
  nodes: NodeOverview[]
  nodesState: SampleState
  storageState: SampleState
  now: number
  range: ClusterOverviewRange
}>()

const desktop = useMediaQuery('(min-width: 1024px)')
const expanded = ref(new Set<string>())
const rows = computed(() => props.storages.map((storage) => storageDisplay(storage, props.nodes, props.nodesState, props.storageState)))

function rowId(item: StorageOverview, index: number) {
  return `${item.shared ? 'shared' : 'local'}:${item.key}:${item.nodes.join(',')}:${index}`
}

function detailsId(item: StorageOverview, index: number) {
  return `${props.clusterKey}-storage-${index}-overview-details`
}

function isExpanded(item: StorageOverview, index: number) {
  return expanded.value.has(rowId(item, index))
}

function toggle(item: StorageOverview, index: number) {
  const id = rowId(item, index)
  if (expanded.value.has(id)) expanded.value.delete(id)
  else expanded.value.add(id)
}
</script>

<template>
  <div v-if="desktop" class="max-w-full overflow-x-auto rounded-lg border border-border bg-card">
    <Table class="min-w-[960px] table-fixed" aria-label="专用与共享存储">
      <TableHeader>
        <TableRow class="bg-surface-subtle/70 hover:bg-surface-subtle/70">
          <TableHead class="h-8 w-[28%] px-2 text-[10px]">存储名称</TableHead>
          <TableHead class="h-8 w-[27%] px-2 text-[10px]">节点可用性</TableHead>
          <TableHead class="h-8 w-[27%] px-2 text-[10px]">容量与水位</TableHead>
          <TableHead class="h-8 w-[18%] px-2 text-[10px]">趋势</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        <template v-for="(row, index) in rows" :key="rowId(row.storage, index)">
          <TableRow class="align-top hover:bg-surface-subtle/35" :data-storage-key="row.storage.key" :data-storage-shared="row.storage.shared">
            <TableCell class="px-2 py-2 align-top">
              <div class="flex min-w-0 items-start gap-1.5">
                <Button
                  variant="ghost"
                  size="icon-sm"
                  class="mt-0.5 size-6 shrink-0"
                  :aria-label="`${isExpanded(row.storage, index) ? '收起' : '展开'} ${row.storage.name} 趋势`"
                  :aria-expanded="isExpanded(row.storage, index)"
                  :aria-controls="detailsId(row.storage, index)"
                  @click="toggle(row.storage, index)"
                >
                  <ChevronDown v-if="isExpanded(row.storage, index)" /><ChevronRight v-else />
                </Button>
                <Network v-if="row.storage.shared" class="mt-1 size-3.5 shrink-0 text-warning" aria-hidden="true" />
                <HardDrive v-else class="mt-1 size-3.5 shrink-0 text-warning" aria-hidden="true" />
                <div class="min-w-0 flex-1">
                  <div class="flex min-w-0 flex-wrap items-center gap-x-1.5 gap-y-0.5">
                    <h4 class="break-words text-xs font-semibold">{{ row.storage.name }}</h4>
                    <span class="break-all font-mono text-[10px] text-muted-foreground">{{ row.storage.key }}</span>
                  </div>
                  <div class="mt-1 flex flex-wrap gap-1">
                    <Badge variant="secondary" class="px-1.5 py-0 text-[9px] uppercase">{{ row.storage.type || '未知类型' }}</Badge>
                    <Badge :variant="row.storage.shared ? 'info' : 'secondary'" class="px-1.5 py-0 text-[9px]">{{ row.storage.shared ? '共享存储' : '本地存储' }}</Badge>
                    <Badge :variant="row.storage.configured ? 'secondary' : 'warning'" class="px-1.5 py-0 text-[9px]">{{ row.storage.configured ? '平台已配置' : '未配置 · 不用于创建' }}</Badge>
                  </div>
                </div>
              </div>
            </TableCell>
            <TableCell class="px-2 py-2 align-top">
              <Badge :variant="row.availabilityBadgeVariant" class="px-1.5 py-0 text-[9px]">{{ row.availabilityBadgeLabel }}</Badge>
              <dl class="mt-1 space-y-0.5 text-[10px] leading-4">
                <div class="min-w-0"><dt class="inline text-muted-foreground">所属节点：</dt><dd class="inline break-words font-medium">{{ row.storage.nodes.length ? row.storage.nodes.join('、') : '无可见节点' }}</dd></div>
                <div class="min-w-0"><dt class="inline text-muted-foreground">{{ row.availableNodesLabel }}：</dt><dd class="inline break-words font-medium" :class="row.availableNodesClass">{{ row.availableNodesText }}</dd></div>
              </dl>
              <p v-if="row.unavailableNodes.length" class="mt-0.5 break-words text-[10px] leading-4 text-warning">不可用 / 离线：{{ row.unavailableNodes.join('、') }}</p>
              <p v-if="row.storage.configured && !row.availableNodes.length" class="mt-0.5 text-[10px] font-medium leading-4 text-warning">
                {{ row.availabilityState === 'fresh' ? '当前不可用于创建虚拟机' : row.availabilityState === 'stale' ? '上次采样不可用于创建，请刷新确认' : '可用状态未知，请刷新确认' }}
              </p>
            </TableCell>
            <TableCell class="px-2 py-2 align-top">
              <div class="flex items-center gap-2 text-[11px]"><span class="text-muted-foreground">已用</span><span class="font-semibold tabular-nums" :class="(row.usedRatio ?? 0) > 0.9 ? 'text-danger' : ''">{{ formatPercent(row.usedRatio) }}</span></div>
              <div class="mt-1 h-1 overflow-hidden rounded-full bg-muted"><div class="h-full rounded-full" :class="(row.usedRatio ?? 0) > 0.9 ? 'bg-danger' : 'bg-warning'" :style="barStyle(row.usedRatio)" /></div>
              <div class="mt-1 break-words text-[10px] leading-4 text-muted-foreground"><span class="font-medium tabular-nums text-foreground">{{ formatBytes(row.storage.used) }}</span> / {{ formatBytes(row.storage.total) }}</div>
              <div class="text-[10px] leading-4 text-muted-foreground">剩余 <span class="font-medium tabular-nums text-foreground">{{ formatBytes(row.remaining) }}</span></div>
            </TableCell>
            <TableCell class="px-2 py-2 align-top">
              <button
                type="button"
                class="block max-w-full rounded-md text-left outline-none focus-visible:ring-2 focus-visible:ring-ring/30"
                :aria-label="`${isExpanded(row.storage, index) ? '收起' : '展开'} ${row.storage.name} 趋势图`"
                :aria-expanded="isExpanded(row.storage, index)"
                :aria-controls="detailsId(row.storage, index)"
                @click="toggle(row.storage, index)"
              >
                <MiniTrend :label="`${row.storage.name} 存储使用率`" :series="row.trendSeries" :now="now" :range="range" compact />
              </button>
            </TableCell>
          </TableRow>
          <TableRow v-if="isExpanded(row.storage, index)" class="bg-surface-subtle/45 hover:bg-surface-subtle/45" :data-storage-details="row.storage.key">
            <TableCell :colspan="4" class="p-3"><div :id="detailsId(row.storage, index)" class="min-w-0"><StorageTrendDetails :item="row" :now="now" :range="range" /></div></TableCell>
          </TableRow>
        </template>
      </TableBody>
    </Table>
  </div>

  <div v-else class="space-y-2">
    <article
      v-for="(row, index) in rows"
      :key="rowId(row.storage, index)"
      class="min-w-0 rounded-lg border border-border bg-card p-2.5 shadow-xs"
      :data-storage-key="row.storage.key"
      :data-storage-shared="row.storage.shared"
    >
      <header class="flex min-w-0 items-start gap-1.5">
        <Button
          variant="ghost"
          size="icon-sm"
          class="size-6 shrink-0"
          :aria-label="`${isExpanded(row.storage, index) ? '收起' : '展开'} ${row.storage.name} 趋势`"
          :aria-expanded="isExpanded(row.storage, index)"
          :aria-controls="detailsId(row.storage, index)"
          @click="toggle(row.storage, index)"
        >
          <ChevronDown v-if="isExpanded(row.storage, index)" /><ChevronRight v-else />
        </Button>
        <Network v-if="row.storage.shared" class="mt-1 size-3.5 shrink-0 text-warning" aria-hidden="true" />
        <HardDrive v-else class="mt-1 size-3.5 shrink-0 text-warning" aria-hidden="true" />
        <div class="min-w-0 flex-1">
          <div class="flex min-w-0 flex-wrap items-center gap-x-1.5 gap-y-0.5"><h4 class="break-words text-xs font-semibold">{{ row.storage.name }}</h4><span class="break-all font-mono text-[10px] text-muted-foreground">{{ row.storage.key }}</span></div>
          <div class="mt-1 flex flex-wrap gap-1">
            <Badge variant="secondary" class="px-1.5 py-0 text-[9px] uppercase">{{ row.storage.type || '未知类型' }}</Badge>
            <Badge :variant="row.storage.shared ? 'info' : 'secondary'" class="px-1.5 py-0 text-[9px]">{{ row.storage.shared ? '共享存储' : '本地存储' }}</Badge>
            <Badge :variant="row.storage.configured ? 'secondary' : 'warning'" class="px-1.5 py-0 text-[9px]">{{ row.storage.configured ? '平台已配置' : '未配置 · 不用于创建' }}</Badge>
          </div>
        </div>
      </header>

      <section class="mt-2 rounded-md border border-border bg-surface-subtle p-2 text-[10px] leading-4" :aria-label="`${row.storage.name} 节点可用性`">
        <Badge :variant="row.availabilityBadgeVariant" class="px-1.5 py-0 text-[9px]">{{ row.availabilityBadgeLabel }}</Badge>
        <div class="mt-1 break-words"><span class="text-muted-foreground">所属节点：</span><span class="font-medium">{{ row.storage.nodes.length ? row.storage.nodes.join('、') : '无可见节点' }}</span></div>
        <div class="break-words"><span class="text-muted-foreground">{{ row.availableNodesLabel }}：</span><span class="font-medium" :class="row.availableNodesClass">{{ row.availableNodesText }}</span></div>
        <p v-if="row.unavailableNodes.length" class="break-words text-warning">不可用 / 离线：{{ row.unavailableNodes.join('、') }}</p>
        <p v-if="row.storage.configured && !row.availableNodes.length" class="font-medium text-warning">{{ row.availabilityState === 'fresh' ? '当前不可用于创建虚拟机' : row.availabilityState === 'stale' ? '上次采样不可用于创建，请刷新确认' : '可用状态未知，请刷新确认' }}</p>
      </section>

      <section class="mt-2" :aria-label="`${row.storage.name} 容量与水位`">
        <div class="flex items-center gap-2 text-[11px]"><span class="text-muted-foreground">实际已用</span><span class="font-semibold tabular-nums" :class="(row.usedRatio ?? 0) > 0.9 ? 'text-danger' : ''">{{ formatPercent(row.usedRatio) }}</span></div>
        <div class="mt-1 h-1 overflow-hidden rounded-full bg-muted"><div class="h-full rounded-full" :class="(row.usedRatio ?? 0) > 0.9 ? 'bg-danger' : 'bg-warning'" :style="barStyle(row.usedRatio)" /></div>
        <div class="mt-1 flex flex-wrap justify-between gap-x-2 text-[10px] leading-4 text-muted-foreground"><span><span class="font-medium tabular-nums text-foreground">{{ formatBytes(row.storage.used) }}</span> / {{ formatBytes(row.storage.total) }}</span><span>剩余 <span class="font-medium tabular-nums text-foreground">{{ formatBytes(row.remaining) }}</span></span></div>
      </section>
      <button
        type="button"
        class="mt-2 block w-full min-w-0 rounded-md bg-surface-subtle p-1.5 text-left outline-none focus-visible:ring-2 focus-visible:ring-ring/30"
        :aria-label="`${isExpanded(row.storage, index) ? '收起' : '展开'} ${row.storage.name} 趋势图`"
        :aria-expanded="isExpanded(row.storage, index)"
        :aria-controls="detailsId(row.storage, index)"
        @click="toggle(row.storage, index)"
      >
        <MiniTrend :label="`${row.storage.name} 存储使用率`" :series="row.trendSeries" :now="now" :range="range" compact class="!w-full" />
      </button>
      <div v-if="isExpanded(row.storage, index)" :id="detailsId(row.storage, index)" :data-storage-details="row.storage.key" class="mt-2 min-w-0 border-t border-border pt-2">
        <StorageTrendDetails :item="row" :now="now" :range="range" />
      </div>
    </article>
  </div>
</template>
