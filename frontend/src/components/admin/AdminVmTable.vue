<script setup lang="ts">
import { RouterLink } from 'vue-router'
import type { VM } from '@/lib/types'
import { clusterLabels, displayVmName, formatPercent, formatRate } from '@/lib/format'
import StatusBadge from '@/components/status/StatusBadge.vue'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import VmLifecycleActions from '@/components/vm-actions/VmLifecycleActions.vue'
import SortableHeader from './SortableHeader.vue'
import { adminVmPower, metricWindowLabel } from './types'
import type { AdminVmMetricKey, AdminVmSortDir, AdminVmSortKey } from './types'

const props = defineProps<{
  rows: VM[]
  sortKey: AdminVmSortKey
  sortDir: AdminVmSortDir
}>()

const emit = defineEmits<{
  sort: [key: AdminVmSortKey]
  edit: [vm: VM]
  adopt: [vm: VM]
  adminIp: [vm: VM]
  quota: [vm: VM]
}>()

function ariaSort(column: AdminVmSortKey): 'ascending' | 'descending' | 'none' {
  if (props.sortKey !== column) return 'none'
  return props.sortDir === 'asc' ? 'ascending' : 'descending'
}

function metricValue(vm: VM, key: AdminVmMetricKey): number | null {
  const value = vm.metrics?.[key]
  return typeof value === 'number' && Number.isFinite(value) ? value : null
}

function percentMetric(vm: VM, key: 'cpu' | 'memory'): string {
  const value = metricValue(vm, key)
  return value === null ? '—' : formatPercent(value)
}

function rateMetric(vm: VM, key: 'disk_io' | 'network'): string {
  const value = metricValue(vm, key)
  return value === null ? '—' : formatRate(value)
}

function metricTitle(vm: VM): string {
  const metrics = vm.metrics
  if (!metrics) return '暂无指标数据'
  const samples = typeof metrics.samples === 'number' && Number.isFinite(metrics.samples)
    ? `${metrics.samples.toLocaleString('zh-CN')} 个样本`
    : '样本数缺失'
  return `${metricWindowLabel(metrics.window_seconds)}窗口平均 · ${samples}`
}
</script>

<template>
  <div
    class="inventory overflow-auto scrollbar-thin"
    style="max-height: min(64vh, 560px)"
    role="region"
    aria-label="管理员虚拟机表格，可横向滚动"
    tabindex="0"
  >
    <Table class="min-w-[1520px] text-xs">
      <TableHeader class="[&_th]:sticky [&_th]:top-0 [&_th]:z-20 [&_th]:h-8 [&_th]:bg-surface-subtle [&_th]:px-2.5 [&_th]:py-0 [&_th]:text-[11px] [&_th]:font-medium [&_th]:text-muted-foreground [&_th]:shadow-[inset_0_-1px_0_var(--border)]">
        <TableRow class="hover:bg-transparent">
          <TableHead :aria-sort="ariaSort('name')" class="w-[230px]">
            <SortableHeader label="名称" column="name" :active-key="sortKey" :dir="sortDir" @sort="emit('sort', $event)" />
          </TableHead>
          <TableHead :aria-sort="ariaSort('owner')" class="w-[104px]">
            <SortableHeader label="所有者" column="owner" :active-key="sortKey" :dir="sortDir" @sort="emit('sort', $event)" />
          </TableHead>
          <TableHead :aria-sort="ariaSort('cluster')" class="w-[118px]">
            <SortableHeader label="集群" column="cluster" :active-key="sortKey" :dir="sortDir" @sort="emit('sort', $event)" />
          </TableHead>
          <TableHead :aria-sort="ariaSort('node')" class="w-[94px]">
            <SortableHeader label="节点" column="node" :active-key="sortKey" :dir="sortDir" @sort="emit('sort', $event)" />
          </TableHead>
          <TableHead :aria-sort="ariaSort('vmid')" class="w-[52px] text-right">
            <SortableHeader label="VMID" column="vmid" :active-key="sortKey" :dir="sortDir" align="right" @sort="emit('sort', $event)" />
          </TableHead>
          <TableHead class="w-[124px]">IP</TableHead>
          <TableHead :aria-sort="ariaSort('power')" class="w-[88px]">
            <SortableHeader label="电源" column="power" :active-key="sortKey" :dir="sortDir" @sort="emit('sort', $event)" />
          </TableHead>
          <TableHead :aria-sort="ariaSort('managed')" class="w-[72px]">
            <SortableHeader label="托管" column="managed" :active-key="sortKey" :dir="sortDir" @sort="emit('sort', $event)" />
          </TableHead>
          <TableHead :aria-sort="ariaSort('quota')" class="w-[56px]">
            <SortableHeader label="配额" column="quota" :active-key="sortKey" :dir="sortDir" @sort="emit('sort', $event)" />
          </TableHead>
          <TableHead :aria-sort="ariaSort('cpu')" class="w-[60px] text-right">
            <SortableHeader label="CPU 均值" column="cpu" :active-key="sortKey" :dir="sortDir" align="right" title="按近 30 天 CPU 平均使用率排序" @sort="emit('sort', $event)" />
          </TableHead>
          <TableHead :aria-sort="ariaSort('memory')" class="w-[64px] text-right">
            <SortableHeader label="内存均值" column="memory" :active-key="sortKey" :dir="sortDir" align="right" title="按近 30 天内存平均使用率排序" @sort="emit('sort', $event)" />
          </TableHead>
          <TableHead :aria-sort="ariaSort('disk_io')" class="w-[96px] text-right">
            <SortableHeader label="Disk I/O 均值" column="disk_io" :active-key="sortKey" :dir="sortDir" align="right" title="按近 30 天磁盘 I/O 平均速率排序" @sort="emit('sort', $event)" />
          </TableHead>
          <TableHead :aria-sort="ariaSort('network')" class="w-[92px] text-right">
            <SortableHeader label="网络均值" column="network" :active-key="sortKey" :dir="sortDir" align="right" title="按近 30 天网络平均速率排序" @sort="emit('sort', $event)" />
          </TableHead>
          <TableHead :aria-sort="ariaSort('sync')" class="w-[90px]">
            <SortableHeader label="同步" column="sync" :active-key="sortKey" :dir="sortDir" @sort="emit('sort', $event)" />
          </TableHead>
          <TableHead class="min-w-[222px]">操作</TableHead>
        </TableRow>
      </TableHeader>

      <TableBody>
        <TableRow v-for="vm in rows" :key="vm.id" class="group hover:bg-surface-hover">
          <TableCell class="w-[230px] max-w-[230px] px-2.5 py-2">
            <div class="flex max-w-[200px] min-w-0 items-center gap-1.5">
              <RouterLink
                :to="`/vms/${vm.id}`"
                :title="vm.vmname"
                class="min-w-0 truncate text-xs font-medium text-foreground underline-offset-4 hover:text-primary hover:underline"
              >
                {{ displayVmName(vm) }}
              </RouterLink>
              <span
                v-if="vm.task_queue_paused"
                class="shrink-0 rounded border border-warning/25 bg-warning-surface px-1 text-[10px] leading-4 text-warning"
                title="任务队列已暂停"
              >
                队列暂停
              </span>
            </div>
          </TableCell>

          <TableCell class="px-2.5 py-2">
            <span class="font-mono text-[11px] text-foreground/90" :title="vm.owner_username">{{ vm.owner_username }}</span>
          </TableCell>

          <TableCell class="px-2.5 py-2">
            <span class="text-[11px] text-foreground/90" :title="vm.cluster_key">{{ clusterLabels[vm.cluster_key] ?? vm.cluster_key }}</span>
          </TableCell>

          <TableCell class="px-2.5 py-2">
            <span class="font-mono text-[11px] text-foreground/90">{{ vm.node ?? vm.target_node ?? '—' }}</span>
          </TableCell>

          <TableCell class="px-2.5 py-2 text-right">
            <span class="font-mono text-[11px] text-foreground/90 tabular-nums">{{ vm.vmid }}</span>
          </TableCell>

          <TableCell class="px-2.5 py-2">
            <span class="font-mono text-[11px] text-foreground/90" :title="vm.ip">{{ vm.ip }}</span>
          </TableCell>

          <TableCell class="px-2.5 py-2">
            <StatusBadge :state="adminVmPower(vm)" kind="power" />
          </TableCell>

          <TableCell class="px-2.5 py-2">
            <span :class="['inline-flex items-center gap-1.5 text-[11px] font-medium', vm.managed ? 'text-foreground' : 'text-warning']">
              <span :class="['size-1.5 rounded-full', vm.managed ? 'bg-success' : 'bg-warning']" aria-hidden="true" />
              {{ vm.managed ? '已托管' : '未托管' }}
            </span>
          </TableCell>

          <TableCell class="px-2.5 py-2">
            <span v-if="vm.quota_exempt" class="inline-flex items-center gap-1 text-[11px] font-medium text-info" title="配额豁免">
              <span class="size-1.5 rounded-full bg-info" aria-hidden="true" />
              豁免
            </span>
            <span v-else class="text-[11px] text-muted-foreground" title="不豁免配额">—</span>
          </TableCell>

          <TableCell class="px-2.5 py-2 text-right" :title="metricTitle(vm)">
            <span v-if="metricValue(vm, 'cpu') !== null" class="font-medium text-foreground tabular-nums">{{ percentMetric(vm, 'cpu') }}</span>
            <span v-else class="text-muted-foreground">—</span>
          </TableCell>

          <TableCell class="px-2.5 py-2 text-right" :title="metricTitle(vm)">
            <span v-if="metricValue(vm, 'memory') !== null" class="font-medium text-foreground tabular-nums">{{ percentMetric(vm, 'memory') }}</span>
            <span v-else class="text-muted-foreground">—</span>
          </TableCell>

          <TableCell class="px-2.5 py-2 text-right" :title="metricTitle(vm)">
            <span v-if="metricValue(vm, 'disk_io') !== null" class="text-foreground/90 tabular-nums">{{ rateMetric(vm, 'disk_io') }}</span>
            <span v-else class="text-muted-foreground">—</span>
          </TableCell>

          <TableCell class="px-2.5 py-2 text-right" :title="metricTitle(vm)">
            <span v-if="metricValue(vm, 'network') !== null" class="text-foreground/90 tabular-nums">{{ rateMetric(vm, 'network') }}</span>
            <span v-else class="text-muted-foreground">—</span>
          </TableCell>

          <TableCell class="px-2.5 py-2">
            <span class="inline-flex" :title="vm.sync_error ?? undefined">
              <StatusBadge :state="vm.sync_state" kind="sync" />
            </span>
          </TableCell>

          <TableCell class="px-2.5 py-2">
            <VmLifecycleActions
              :vm="vm"
              admin-scope
              @edit="emit('edit', $event)"
              @adopt="emit('adopt', $event)"
              @admin-ip="emit('adminIp', $event)"
              @quota="emit('quota', $event)"
            />
          </TableCell>
        </TableRow>
      </TableBody>
    </Table>
  </div>
</template>

<style scoped>
/* Keep the VM identity and controls visible when scrolling through metrics. */
@media (min-width: 1024px) {
  .inventory { scroll-padding-inline: 230px 222px; }
  .inventory :deep(tr > :is(:first-child, :last-child)) {
    position: sticky;
    background-color: var(--card);
    box-shadow: 0 0 0 1px var(--border), 0 0 12px rgb(0 0 0 / 7%);
  }
  .inventory :deep(tr > :first-child) { left: 0; }
  .inventory :deep(tr > :last-child) { right: 0; }
  .inventory :deep(thead tr > :is(:first-child, :last-child)) {
    z-index: 21;
    background-color: var(--surface-subtle);
  }
  .inventory :deep(tbody tr:hover > :is(:first-child, :last-child)) {
    background-color: var(--surface-hover);
  }
}
</style>
