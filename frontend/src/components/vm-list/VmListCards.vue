<script setup lang="ts">
import { RouterLink } from 'vue-router'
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
  <div class="grid min-w-0 gap-3 sm:grid-cols-2 min-[1200px]:hidden">
    <article v-for="vm in vms" :key="vm.id" class="panel min-w-0 p-4">
      <div class="flex min-w-0 items-start gap-2">
        <RouterLink
          :to="`/vms/${vm.id}`"
          :title="vm.vmname"
          class="min-w-0 flex-1 rounded-sm text-[15px] font-medium leading-snug tracking-[-0.015em] text-foreground underline-offset-4 transition-colors [overflow-wrap:anywhere] hover:text-primary hover:underline"
        >
          {{ displayVmName(vm) }}
        </RouterLink>
        <Badge
          v-if="isSharedVm(vm, props.currentUsername)"
          variant="outline"
          :title="shareDetail(vm)"
          class="mt-0.5 shrink-0 bg-surface-subtle px-1.5 py-0 text-[10px] font-medium leading-4 text-muted-foreground"
        >
          共享
        </Badge>
      </div>

      <div class="mt-1.5 flex flex-wrap items-center gap-x-1.5 gap-y-1 text-[11px] leading-4 text-muted-foreground">
        <span>VMID {{ vm.vmid }}</span>
        <span aria-hidden="true">·</span>
        <span class="min-w-0 truncate" :title="`所有者 ${vm.owner_username}`">所有者 {{ vm.owner_username }}</span>
      </div>

      <div class="mt-3 flex flex-wrap items-center gap-1.5">
        <StatusBadge kind="power" :state="powerFrom(vm)" />
        <span :title="vm.sync_state === 'failed' ? (vm.sync_error ?? '同步失败') : undefined" class="inline-flex">
          <StatusBadge kind="sync" :state="vm.sync_state" />
        </span>
      </div>

      <dl class="mt-3.5 grid grid-cols-2 gap-x-4 gap-y-3 border-t border-border pt-3.5">
        <div class="min-w-0">
          <dt class="eyebrow text-[10px]">位置</dt>
          <dd class="mt-1 truncate text-[12px] leading-4 text-foreground" :title="clusterName(vm)">{{ clusterName(vm) }}</dd>
          <dd class="mt-0.5 truncate font-mono text-[11px] leading-4 text-muted-foreground" :title="nodeName(vm)">{{ nodeName(vm) }}</dd>
        </div>
        <div class="min-w-0">
          <dt class="eyebrow text-[10px]">IP 地址</dt>
          <dd class="mt-1 truncate font-mono text-[12px] leading-4 text-foreground" :title="vm.ip">{{ vm.ip }}</dd>
        </div>
        <div class="col-span-2 min-w-0">
          <dt class="eyebrow text-[10px]">规格</dt>
          <dd
            class="mt-1 text-[12px] leading-4 text-foreground"
            :title="`${vm.config.os} · ${vm.config.cpu_cores} 核 / ${vm.config.memory_gb} GB 内存 / ${vm.config.disk_gb} GB 磁盘`"
          >
            {{ vm.config.cpu_cores }} 核 · {{ vm.config.memory_gb }} GB 内存
            <span class="text-muted-foreground">/ 磁盘 {{ vm.config.disk_gb }} GB</span>
          </dd>
        </div>
      </dl>

      <div class="mt-3.5 border-t border-border pt-3.5">
        <VmMetricsCell :vm="vm" />
      </div>

      <div class="mt-3.5 border-t border-border pt-3.5">
        <VmLifecycleActions :vm="vm" @edit="emit('edit', $event)" />
      </div>
    </article>
  </div>
</template>
