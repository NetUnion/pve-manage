<script setup lang="ts">
import { computed, ref } from 'vue'
import { ChevronDown, ChevronRight, Cpu } from '@lucide/vue'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { formatBytes, formatPercent } from '@/lib/format'
import type { SampleState } from '@/lib/cluster-capacity'
import type { ClusterOverviewRange, NodeOverview, StorageOverview } from '@/lib/types'
import { useMediaQuery } from '@/composables/useMediaQuery'
import MiniTrend from './MiniTrend.vue'
import LocalStorageList from './LocalStorageList.vue'
import StorageTrendDetails from './StorageTrendDetails.vue'
import { barStyle, nodeStatus, storageDisplay } from './overview-utils'

const props = defineProps<{
  clusterKey: string
  nodes: NodeOverview[]
  localStorages: Map<string, StorageOverview[]>
  allNodes: NodeOverview[]
  nodesState: SampleState
  storageState: SampleState
  now: number
  range: ClusterOverviewRange
}>()

const desktop = useMediaQuery('(min-width: 1024px)')
const expanded = ref(new Set<string>())
const rows = computed(() => props.nodes.map((node) => {
  const memoryRatio = node.mem_total && node.mem_used !== null ? node.mem_used / node.mem_total : null
  const allocatedCpuRatio = node.cpus && node.allocated_cpu !== null ? node.allocated_cpu / node.cpus : null
  const allocatedMemoryRatio = node.mem_total && node.allocated_mem !== null ? node.allocated_mem / node.mem_total : null
  const localStorages = (props.localStorages.get(node.name) ?? [])
    .map((storage) => storageDisplay(storage, props.allNodes, props.nodesState, props.storageState))
  return {
    node,
    status: nodeStatus(node, props.nodesState),
    memoryRatio,
    allocatedCpuRatio,
    allocatedMemoryRatio,
    localStorages,
    trendSeries: [
      { key: 'cpu', label: 'CPU', color: 'var(--primary)', points: node.history.map((point) => ({ at: point.at, value: point.cpu_ratio })) },
      { key: 'memory', label: '内存', color: '#8b5cf6', dashed: true, points: node.history.map((point) => ({ at: point.at, value: point.mem_ratio })) },
    ],
  }
}))

function detailsId(name: string) {
  return `${props.clusterKey}-${name}-overview-details`
}

function toggle(name: string) {
  if (expanded.value.has(name)) expanded.value.delete(name)
  else expanded.value.add(name)
}
</script>

<template>
  <div v-if="desktop" class="max-w-full overflow-x-auto rounded-lg border border-border bg-card">
    <Table class="min-w-[1080px] table-fixed" aria-label="计算节点与本地存储">
      <TableHeader>
        <TableRow class="bg-surface-subtle/70 hover:bg-surface-subtle/70">
          <TableHead class="h-8 w-[23%] px-2 text-[10px]">节点</TableHead>
          <TableHead class="h-8 w-[19%] px-2 text-[10px]">实际负载（动态采样）</TableHead>
          <TableHead class="h-8 w-[20%] px-2 text-[10px]">平台静态分配（容量口径）</TableHead>
          <TableHead class="h-8 w-[25%] px-2 text-[10px]">本地存储</TableHead>
          <TableHead class="h-8 w-[13%] px-2 text-[10px]">趋势</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        <template v-for="row in rows" :key="row.node.name">
          <TableRow :data-node-row="row.node.name" class="align-top hover:bg-surface-subtle/35">
            <TableCell class="px-2 py-2 align-top">
              <div class="flex min-w-0 items-start gap-1.5">
                <Button
                  variant="ghost"
                  size="icon-sm"
                  class="mt-0.5 size-6 shrink-0"
                  :aria-label="`${expanded.has(row.node.name) ? '收起' : '展开'} ${row.node.name} 详情`"
                  :aria-expanded="expanded.has(row.node.name)"
                  :aria-controls="detailsId(row.node.name)"
                  @click="toggle(row.node.name)"
                >
                  <ChevronDown v-if="expanded.has(row.node.name)" /><ChevronRight v-else />
                </Button>
                <div class="min-w-0 flex-1">
                  <div class="flex min-w-0 flex-wrap items-center gap-1.5">
                    <Cpu class="size-3.5 shrink-0 text-primary" aria-hidden="true" />
                    <h4 class="break-all font-mono text-xs font-semibold">{{ row.node.name }}</h4>
                    <Badge :variant="row.status.variant" class="gap-1 px-1.5 py-0 text-[9px]">
                      <span :class="['size-1 rounded-full', row.status.dot]" aria-hidden="true" />{{ row.status.label }}
                    </Badge>
                  </div>
                  <p class="mt-1 break-words text-[10px] leading-4 text-muted-foreground" :title="`${row.node.cpu_model || 'CPU 型号未知'} · ${row.node.cpus ?? '未知'} 核`">
                    {{ row.node.cpu_model || 'CPU 型号未知' }} · {{ row.node.cpus ?? '—' }} 核
                  </p>
                  <p class="mt-0.5 text-[10px] text-muted-foreground">QEMU VM <span class="font-semibold tabular-nums text-foreground">{{ row.node.vm_count ?? '—' }}</span></p>
                </div>
              </div>
            </TableCell>
            <TableCell class="px-2 py-2 align-top">
              <div class="space-y-2">
                <div class="min-w-0">
                  <div class="flex items-center gap-1.5 text-[10px] leading-4">
                    <span class="shrink-0 font-medium">CPU 实际</span>
                    <span class="shrink-0 font-semibold tabular-nums">{{ formatPercent(row.node.cpu_ratio) }}</span>
                    <span class="ml-auto whitespace-nowrap text-[9px] text-muted-foreground">{{ row.node.cpu_ratio !== null && row.node.cpus !== null ? `${(row.node.cpu_ratio * row.node.cpus).toFixed(1)} / ${row.node.cpus} 核` : '使用未知' }}</span>
                  </div>
                  <div class="mt-1 h-1 overflow-hidden rounded-full bg-muted"><div class="h-full rounded-full bg-primary" :style="barStyle(row.node.cpu_ratio)" /></div>
                </div>
                <div class="min-w-0">
                  <div class="flex items-center gap-1.5 text-[10px] leading-4">
                    <span class="shrink-0 font-medium">内存实际</span>
                    <span class="shrink-0 font-semibold tabular-nums">{{ formatPercent(row.memoryRatio) }}</span>
                    <span class="ml-auto whitespace-nowrap text-[9px] text-muted-foreground">{{ formatBytes(row.node.mem_used) }} / {{ formatBytes(row.node.mem_total) }}</span>
                  </div>
                  <div class="mt-1 h-1 overflow-hidden rounded-full bg-muted"><div class="h-full rounded-full bg-violet-500" :style="barStyle(row.memoryRatio)" /></div>
                </div>
              </div>
            </TableCell>
            <TableCell class="px-2 py-2 align-top">
              <div class="space-y-2 text-[10px] leading-4">
                <div class="min-w-0">
                  <div class="font-medium text-muted-foreground">CPU 静态分配</div>
                  <div class="mt-0.5 flex flex-wrap items-baseline gap-x-1.5">
                    <span class="font-semibold tabular-nums">{{ row.node.allocated_cpu ?? '—' }} / {{ row.node.cpus ?? '—' }} 核</span>
                    <span :class="(row.allocatedCpuRatio ?? 0) > 1 ? 'font-medium text-warning' : 'text-muted-foreground'">{{ row.allocatedCpuRatio === null ? '分配未知' : `${formatPercent(row.allocatedCpuRatio, 0)}${row.allocatedCpuRatio > 1 ? ' · 超分' : ''}` }}</span>
                  </div>
                </div>
                <div class="min-w-0">
                  <div class="font-medium text-muted-foreground">内存静态分配</div>
                  <div class="mt-0.5 flex flex-wrap items-baseline gap-x-1.5">
                    <span class="break-words font-semibold tabular-nums">{{ formatBytes(row.node.allocated_mem) }} / {{ formatBytes(row.node.mem_total) }}</span>
                    <span :class="(row.allocatedMemoryRatio ?? 0) > 1 ? 'font-medium text-warning' : 'text-muted-foreground'">{{ row.allocatedMemoryRatio === null ? '分配未知' : `${formatPercent(row.allocatedMemoryRatio, 0)}${row.allocatedMemoryRatio > 1 ? ' · 超分' : ''}` }}</span>
                  </div>
                </div>
              </div>
            </TableCell>
            <TableCell class="px-2 py-2 align-top"><LocalStorageList :items="row.localStorages" /></TableCell>
            <TableCell class="px-2 py-2 align-top">
              <button
                type="button"
                class="block max-w-full rounded-md text-left outline-none focus-visible:ring-2 focus-visible:ring-ring/30"
                :aria-label="`${expanded.has(row.node.name) ? '收起' : '展开'} ${row.node.name} 趋势`"
                :aria-expanded="expanded.has(row.node.name)"
                :aria-controls="detailsId(row.node.name)"
                @click="toggle(row.node.name)"
              >
                <MiniTrend :label="`${row.node.name} CPU 与内存`" :series="row.trendSeries" :now="now" :range="range" compact />
              </button>
            </TableCell>
          </TableRow>
          <TableRow v-if="expanded.has(row.node.name)" :data-node-details="row.node.name" class="bg-surface-subtle/45 hover:bg-surface-subtle/45">
            <TableCell :colspan="5" class="p-3">
              <div :id="detailsId(row.node.name)" class="grid min-w-0 gap-3 xl:grid-cols-[minmax(0,1.1fr)_minmax(0,1fr)]">
                <section class="min-w-0 rounded-lg border border-border bg-card p-3" :aria-label="`${row.node.name} 完整趋势`">
                  <h4 class="mb-2 text-xs font-semibold">{{ row.node.name }} · CPU 与内存完整趋势</h4>
                  <MiniTrend :label="`${row.node.name} CPU 与内存`" :series="row.trendSeries" :now="now" :range="range" />
                </section>
                <div v-if="row.localStorages.length" class="grid min-w-0 content-start gap-3">
                  <StorageTrendDetails v-for="item in row.localStorages" :key="`${item.storage.key}:${item.storage.nodes.join(',')}`" :item="item" :now="now" :range="range" />
                </div>
              </div>
            </TableCell>
          </TableRow>
        </template>
      </TableBody>
    </Table>
  </div>

  <div v-else class="space-y-2">
    <article v-for="row in rows" :key="row.node.name" class="min-w-0 rounded-lg border border-border bg-card p-2.5 shadow-xs" :data-node-row="row.node.name" :aria-label="`${row.node.name} 主机资源`">
      <header class="flex min-w-0 items-start gap-1.5">
        <Button
          variant="ghost"
          size="icon-sm"
          class="size-6 shrink-0"
          :aria-label="`${expanded.has(row.node.name) ? '收起' : '展开'} ${row.node.name} 详情`"
          :aria-expanded="expanded.has(row.node.name)"
          :aria-controls="detailsId(row.node.name)"
          @click="toggle(row.node.name)"
        >
          <ChevronDown v-if="expanded.has(row.node.name)" /><ChevronRight v-else />
        </Button>
        <div class="min-w-0 flex-1">
          <div class="flex min-w-0 flex-wrap items-center gap-1.5">
            <Cpu class="size-3.5 shrink-0 text-primary" aria-hidden="true" />
            <h4 class="break-all font-mono text-xs font-semibold">{{ row.node.name }}</h4>
            <Badge :variant="row.status.variant" class="gap-1 px-1.5 py-0 text-[9px]"><span :class="['size-1 rounded-full', row.status.dot]" aria-hidden="true" />{{ row.status.label }}</Badge>
          </div>
          <p class="mt-1 break-words text-[10px] leading-4 text-muted-foreground">{{ row.node.cpu_model || 'CPU 型号未知' }} · {{ row.node.cpus ?? '—' }} 核 · QEMU VM <span class="font-semibold text-foreground">{{ row.node.vm_count ?? '—' }}</span></p>
        </div>
      </header>

      <div class="mt-2 grid min-w-0 grid-cols-2 gap-2">
        <section class="min-w-0 rounded-md border border-primary/15 bg-primary/5 p-2" :aria-label="`${row.node.name} 实际负载`">
          <h5 class="text-[10px] font-semibold">实际负载 <span class="font-normal text-muted-foreground">动态采样</span></h5>
          <div class="mt-1.5 text-[10px]"><span>CPU 实际</span> <span class="float-right font-semibold tabular-nums">{{ formatPercent(row.node.cpu_ratio) }}</span></div>
          <div class="mt-0.5 break-words text-[9px] text-muted-foreground">{{ row.node.cpu_ratio !== null && row.node.cpus !== null ? `${(row.node.cpu_ratio * row.node.cpus).toFixed(1)} / ${row.node.cpus} 核` : '使用未知' }}</div>
          <div class="mt-1 h-1 overflow-hidden rounded-full bg-muted"><div class="h-full rounded-full bg-primary" :style="barStyle(row.node.cpu_ratio)" /></div>
          <div class="mt-2 text-[10px]"><span>内存实际</span> <span class="float-right font-semibold tabular-nums">{{ formatPercent(row.memoryRatio) }}</span></div>
          <div class="mt-0.5 break-words text-[9px] text-muted-foreground">{{ formatBytes(row.node.mem_used) }} / {{ formatBytes(row.node.mem_total) }}</div>
          <div class="mt-1 h-1 overflow-hidden rounded-full bg-muted"><div class="h-full rounded-full bg-violet-500" :style="barStyle(row.memoryRatio)" /></div>
        </section>
        <section class="min-w-0 rounded-md border border-border bg-surface-subtle p-2" :aria-label="`${row.node.name} 平台静态分配`">
          <h5 class="text-[10px] font-semibold">平台静态分配 <span class="font-normal text-muted-foreground">容量口径</span></h5>
          <div class="mt-1.5 text-[10px] text-muted-foreground">CPU 静态分配</div>
          <div class="break-words text-[10px] font-semibold tabular-nums">{{ row.node.allocated_cpu ?? '—' }} / {{ row.node.cpus ?? '—' }} 核</div>
          <div class="text-[9px]" :class="(row.allocatedCpuRatio ?? 0) > 1 ? 'text-warning' : 'text-muted-foreground'">{{ row.allocatedCpuRatio === null ? '分配未知' : `${formatPercent(row.allocatedCpuRatio, 0)}${row.allocatedCpuRatio > 1 ? ' · 超分' : ''}` }}</div>
          <div class="mt-2 text-[10px] text-muted-foreground">内存静态分配</div>
          <div class="break-words text-[10px] font-semibold tabular-nums">{{ formatBytes(row.node.allocated_mem) }} / {{ formatBytes(row.node.mem_total) }}</div>
          <div class="text-[9px]" :class="(row.allocatedMemoryRatio ?? 0) > 1 ? 'text-warning' : 'text-muted-foreground'">{{ row.allocatedMemoryRatio === null ? '分配未知' : `${formatPercent(row.allocatedMemoryRatio, 0)}${row.allocatedMemoryRatio > 1 ? ' · 超分' : ''}` }}</div>
        </section>
      </div>

      <section class="mt-2 min-w-0" :aria-label="`${row.node.name} 本地存储`">
        <h5 class="mb-1 text-[10px] font-medium text-muted-foreground">本地存储</h5>
        <LocalStorageList :items="row.localStorages" />
      </section>
      <button
        type="button"
        class="mt-2 block w-full min-w-0 rounded-md bg-surface-subtle p-1.5 text-left outline-none focus-visible:ring-2 focus-visible:ring-ring/30"
        :aria-label="`${expanded.has(row.node.name) ? '收起' : '展开'} ${row.node.name} 趋势`"
        :aria-expanded="expanded.has(row.node.name)"
        :aria-controls="detailsId(row.node.name)"
        @click="toggle(row.node.name)"
      >
        <MiniTrend :label="`${row.node.name} CPU 与内存`" :series="row.trendSeries" :now="now" :range="range" compact class="!w-full" />
      </button>

      <div v-if="expanded.has(row.node.name)" :id="detailsId(row.node.name)" :data-node-details="row.node.name" class="mt-2 grid min-w-0 gap-2 border-t border-border pt-2">
        <section class="min-w-0 rounded-lg border border-border bg-surface-subtle p-2" :aria-label="`${row.node.name} 完整趋势`">
          <h4 class="mb-2 text-xs font-semibold">{{ row.node.name }} · CPU 与内存完整趋势</h4>
          <MiniTrend :label="`${row.node.name} CPU 与内存`" :series="row.trendSeries" :now="now" :range="range" />
        </section>
        <StorageTrendDetails v-for="item in row.localStorages" :key="`${item.storage.key}:${item.storage.nodes.join(',')}`" :item="item" :now="now" :range="range" />
      </div>
    </article>
  </div>
</template>
