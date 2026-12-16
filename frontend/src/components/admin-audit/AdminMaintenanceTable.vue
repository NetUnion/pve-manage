<script setup lang="ts">
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { taskDuration, taskKindLabel } from './presentation'
import TaskStatusBadge from './TaskStatusBadge.vue'
import { formatDateTime } from '@/lib/format'
import type { MaintenanceTask } from '@/lib/types'

defineProps<{ tasks: MaintenanceTask[] }>()
</script>

<template>
  <div class="scrollbar-thin overflow-x-auto">
    <Table class="min-w-[820px] text-xs">
      <TableHeader class="bg-surface-subtle/60">
        <TableRow class="hover:bg-transparent">
          <TableHead class="w-[76px] px-4 py-2.5 text-[11px]">任务 ID</TableHead>
          <TableHead class="w-[190px] px-4 py-2.5 text-[11px]">任务</TableHead>
          <TableHead class="w-[104px] px-4 py-2.5 text-[11px]">状态</TableHead>
          <TableHead class="px-4 py-2.5 text-[11px]">错误</TableHead>
          <TableHead class="w-[132px] px-4 py-2.5 text-[11px]">创建时间</TableHead>
          <TableHead class="w-[132px] px-4 py-2.5 text-[11px]">开始时间</TableHead>
          <TableHead class="w-[132px] px-4 py-2.5 text-[11px]">耗时</TableHead>
          <TableHead class="w-[132px] px-4 py-2.5 text-[11px]">结束时间</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        <TableRow v-for="task in tasks" :key="task.id" class="align-top hover:bg-surface-hover">
          <TableCell class="px-4 py-3">
            <span class="font-mono text-[11px] tabular-nums text-muted-foreground">#{{ task.id }}</span>
          </TableCell>
          <TableCell class="px-4 py-3">
            <span class="text-xs font-medium text-foreground">{{ taskKindLabel(task.kind) }}</span>
            <div class="mt-1 text-[11px] text-muted-foreground">{{ task.payload?.requested_by ? '手动 · ' + task.payload.requested_by : '自动' }}</div>
          </TableCell>
          <TableCell class="px-4 py-3">
            <TaskStatusBadge :status="task.status" />
          </TableCell>
          <TableCell class="px-4 py-3">
            <span
              v-if="task.error"
              class="block max-w-[360px] whitespace-pre-wrap break-words font-mono text-[11px] text-danger"
            >
              {{ task.error }}
            </span>
            <span v-else class="text-[11px] text-muted-foreground">—</span>
          </TableCell>
          <TableCell class="px-4 py-3 text-[11px] text-muted-foreground" :title="task.created_at">
            {{ formatDateTime(task.created_at) }}
          </TableCell>
          <TableCell class="px-4 py-3 text-[11px] text-muted-foreground" :title="task.started_at ?? undefined">
            {{ formatDateTime(task.started_at) }}
          </TableCell>
          <TableCell class="px-4 py-3 text-[11px] text-muted-foreground" :title="task.updated_at">
            {{ taskDuration(task) }}
          </TableCell>
          <TableCell class="px-4 py-3 text-[11px] text-muted-foreground" :title="task.finished_at ?? undefined">
            {{ formatDateTime(task.finished_at) }}
          </TableCell>
        </TableRow>
      </TableBody>
    </Table>
  </div>
</template>
