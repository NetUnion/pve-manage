<script setup lang="ts">
import { RouterLink } from 'vue-router'
import { RotateCw } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import StatusBadge from '@/components/status/StatusBadge.vue'
import TaskStatusBadge from './TaskStatusBadge.vue'
import { formatDateTime, clusterLabels, displayVmName } from '@/lib/format'
import type { AdminVMTask } from '@/lib/types'
import { taskKindLabel, vmTaskKey } from './presentation'

const props = defineProps<{
  tasks: AdminVMTask[]
  retryingKeys: string[]
}>()

const emit = defineEmits<{ retry: [task: AdminVMTask] }>()

function retrying(task: AdminVMTask): boolean {
  return props.retryingKeys.includes(vmTaskKey(task))
}
</script>

<template>
  <div class="scrollbar-thin overflow-x-auto">
    <Table class="min-w-[1360px] text-xs">
      <TableHeader class="bg-surface-subtle/60">
        <TableRow class="hover:bg-transparent">
          <TableHead class="w-[190px] px-3 py-2.5 text-[11px]">VM 名称</TableHead>
          <TableHead class="w-[120px] px-3 py-2.5 text-[11px]">所有者</TableHead>
          <TableHead class="w-[124px] px-3 py-2.5 text-[11px]">集群</TableHead>
          <TableHead class="w-[88px] px-3 py-2.5 text-[11px]">节点</TableHead>
          <TableHead class="w-[64px] px-3 py-2.5 text-[11px]">VMID</TableHead>
          <TableHead class="w-[210px] px-3 py-2.5 text-[11px]">任务</TableHead>
          <TableHead class="w-[92px] px-3 py-2.5 text-[11px]">任务状态</TableHead>
          <TableHead class="w-[220px] px-3 py-2.5 text-[11px]">错误</TableHead>
          <TableHead class="w-[150px] px-3 py-2.5 text-[11px]">VM 状态</TableHead>
          <TableHead class="w-[150px] px-3 py-2.5 text-[11px]">时间</TableHead>
          <TableHead class="w-[104px] px-3 py-2.5 text-right text-[11px]">操作</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        <TableRow v-for="task in tasks" :key="`${task.vm_id}-${task.id}`" class="align-top hover:bg-surface-hover">
          <TableCell class="px-3 py-2.5">
            <RouterLink
              :to="`/vms/${task.vm_id}`"
              :title="task.vmname"
              class="block max-w-[170px] truncate font-medium text-foreground underline-offset-4 hover:text-primary hover:underline"
            >
              {{ displayVmName(task) }}
            </RouterLink>
            <div class="mt-0.5 font-mono text-[10px] text-muted-foreground">vm #{{ task.vm_id }}</div>
          </TableCell>
          <TableCell class="px-3 py-2.5">
            <span class="font-mono text-[11px] text-foreground/90">{{ task.owner_username }}</span>
          </TableCell>
          <TableCell class="px-3 py-2.5">
            <span class="text-[11px] text-foreground/90" :title="task.cluster_key">
              {{ clusterLabels[task.cluster_key] ?? task.cluster_key }}
            </span>
          </TableCell>
          <TableCell class="px-3 py-2.5">
            <span class="font-mono text-[11px] text-foreground/90">{{ task.node || '—' }}</span>
          </TableCell>
          <TableCell class="px-3 py-2.5">
            <span class="font-mono text-[11px] tabular-nums text-foreground/90">{{ task.vmid }}</span>
          </TableCell>
          <TableCell class="px-3 py-2.5">
            <div class="font-medium text-foreground">
              {{ taskKindLabel(task.kind) }}
              <span class="font-normal text-muted-foreground">#{{ task.seq }}</span>
            </div>
            <div class="mt-0.5 font-mono text-[10px] text-muted-foreground">
              kind {{ task.kind }} · task #{{ task.id }} · 执行 {{ task.attempt_count }} 次
            </div>
          </TableCell>
          <TableCell class="px-3 py-2.5">
            <TaskStatusBadge :status="task.status" />
          </TableCell>
          <TableCell class="px-3 py-2.5">
            <span
              v-if="task.error"
              class="block max-w-[220px] whitespace-pre-wrap break-words font-mono text-[11px] text-danger"
            >
              {{ task.error }}
            </span>
            <span v-else class="text-[11px] text-muted-foreground">—</span>
          </TableCell>
          <TableCell class="px-3 py-2.5">
            <div class="flex flex-wrap items-center gap-1.5">
              <StatusBadge :state="task.sync_state" kind="sync" />
              <span :class="['inline-flex items-center gap-1 text-[10px] font-medium', task.managed ? 'text-foreground' : 'text-warning']">
                <span :class="['size-1.5 rounded-full', task.managed ? 'bg-success' : 'bg-warning']" aria-hidden="true" />
                {{ task.managed ? '已托管' : '未托管' }}
              </span>
              <span v-if="task.quota_exempt" class="inline-flex items-center gap-1 text-[10px] font-medium text-info">
                <span class="size-1.5 rounded-full bg-info" aria-hidden="true" />配额豁免
              </span>
              <span v-else class="text-[10px] text-muted-foreground">不豁免</span>
            </div>
          </TableCell>
          <TableCell class="px-3 py-2.5">
            <div class="space-y-0.5 text-[10px] leading-4 text-muted-foreground">
              <div :title="task.created_at">创建 {{ formatDateTime(task.created_at) }}</div>
              <div :title="task.updated_at">更新 {{ formatDateTime(task.updated_at) }}</div>
              <div :title="task.started_at ?? undefined">开始 {{ formatDateTime(task.started_at) }}</div>
              <div :title="task.finished_at ?? undefined">结束 {{ formatDateTime(task.finished_at) }}</div>
            </div>
          </TableCell>
          <TableCell class="px-3 py-2.5">
            <div class="flex justify-end">
              <Button
                v-if="task.status === 'failed'"
                variant="outline"
                size="sm"
                class="h-7 px-2 text-[11px]"
                :disabled="retrying(task)"
                :aria-label="`重试任务 #${task.id}`"
                @click="emit('retry', task)"
              >
                <RotateCw :class="retrying(task) ? 'animate-spin' : ''" />
                {{ retrying(task) ? '重试中…' : '重试' }}
              </Button>
              <span v-else class="text-[11px] text-muted-foreground">—</span>
            </div>
          </TableCell>
        </TableRow>
      </TableBody>
    </Table>
  </div>
</template>
