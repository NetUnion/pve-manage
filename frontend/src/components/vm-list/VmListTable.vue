<script setup lang="ts">
import { RouterLink } from 'vue-router'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { Badge } from '@/components/ui/badge'
import StatusBadge from '@/components/status/StatusBadge.vue'
import VmLifecycleActions from '@/components/vm-actions/VmLifecycleActions.vue'
import type { VM } from '@/lib/types'
import { displayVmName, powerFrom } from '@/lib/format'
import { clusterName, isSharedVm, nodeName, shareDetail } from './filters'
import VmMetricsCell from './VmMetricsCell.vue'

const props = withDefaults(defineProps<{
  vms: VM[]
  currentUsername?: string
}>(), { currentUsername: '' })

const emit = defineEmits<{ edit: [vm: VM] }>()
</script>

<template>
  <div class="panel hidden min-w-0 overflow-hidden min-[1200px]:block">
    <div class="scrollbar-thin overflow-x-auto">
      <Table class="min-w-[1080px] table-fixed">
        <TableHeader class="bg-surface-subtle/60">
          <TableRow class="hover:bg-transparent">
            <TableHead class="w-[20%] px-4 text-[11px]">虚拟机</TableHead>
            <TableHead class="w-[10%] px-4 text-[11px]">状态</TableHead>
            <TableHead class="w-[11%] px-4 text-[11px]">位置</TableHead>
            <TableHead class="w-[12%] px-4 text-[11px]">规格</TableHead>
            <TableHead class="w-[14%] px-4 text-[11px]">IP 地址</TableHead>
            <TableHead class="w-[13%] px-4 text-[11px]">资源与更新</TableHead>
            <TableHead class="w-[20%] px-4 text-[11px]">操作</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          <TableRow v-for="vm in vms" :key="vm.id" class="hover:bg-surface-hover">
            <TableCell class="px-4 py-4 align-top">
              <div class="min-w-0">
                <div class="flex min-w-0 items-center gap-1.5">
                  <RouterLink
                    :to="`/vms/${vm.id}`"
                    :title="vm.vmname"
                    class="min-w-0 truncate rounded-sm text-[13px] font-medium text-foreground underline-offset-4 transition-colors hover:text-primary hover:underline"
                  >
                    {{ displayVmName(vm) }}
                  </RouterLink>
                  <Badge
                    v-if="isSharedVm(vm, props.currentUsername)"
                    variant="outline"
                    :title="shareDetail(vm)"
                    class="shrink-0 bg-surface-subtle px-1.5 py-0 text-[10px] font-medium leading-4 text-muted-foreground"
                  >
                    共享
                  </Badge>
                </div>
                <div class="mt-1 flex min-w-0 items-center gap-1.5 text-[11px] leading-4 text-muted-foreground">
                  <span class="truncate">VMID {{ vm.vmid }}</span>
                  <span aria-hidden="true">·</span>
                  <span class="min-w-0 truncate" :title="`所有者 ${vm.owner_username}`">{{ vm.owner_username }}</span>
                </div>
              </div>
            </TableCell>

            <TableCell class="px-4 py-4 align-top">
              <div class="flex flex-col items-start gap-1.5">
                <StatusBadge kind="power" :state="powerFrom(vm)" />
                <span :title="vm.sync_state === 'failed' ? (vm.sync_error ?? '同步失败') : undefined" class="inline-flex">
                  <StatusBadge kind="sync" :state="vm.sync_state" />
                </span>
              </div>
            </TableCell>

            <TableCell class="px-4 py-4 align-top">
              <div class="min-w-0">
                <div class="truncate text-[12px] font-medium leading-4 text-foreground" :title="clusterName(vm)">{{ clusterName(vm) }}</div>
                <div class="mt-1 truncate font-mono text-[11px] leading-4 text-muted-foreground" :title="nodeName(vm)">{{ nodeName(vm) }}</div>
              </div>
            </TableCell>

            <TableCell class="px-4 py-4 align-top">
              <div class="min-w-0" :title="`${vm.config.os} · ${vm.config.cpu_cores} 核 / ${vm.config.memory_gb} GB 内存 / ${vm.config.disk_gb} GB 磁盘`">
                <div class="whitespace-nowrap text-[12px] leading-4 text-foreground">{{ vm.config.cpu_cores }} 核 · {{ vm.config.memory_gb }} GB</div>
                <div class="mt-1 whitespace-nowrap text-[11px] leading-4 text-muted-foreground">磁盘 {{ vm.config.disk_gb }} GB</div>
              </div>
            </TableCell>

            <TableCell class="px-4 py-4 align-top">
              <div class="min-w-0 truncate font-mono text-[12px] leading-4 text-foreground" :title="vm.ip">{{ vm.ip }}</div>
            </TableCell>

            <TableCell class="px-4 py-4 align-top">
              <VmMetricsCell :vm="vm" />
            </TableCell>

            <TableCell class="px-4 py-4 align-top">
              <VmLifecycleActions :vm="vm" @edit="emit('edit', $event)" />
            </TableCell>
          </TableRow>
        </TableBody>
      </Table>
    </div>
  </div>
</template>
