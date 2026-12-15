<script setup lang="ts">
import { computed } from 'vue'
import { AlertTriangle } from '@lucide/vue'
import { Badge } from '@/components/ui/badge'
import StatePanel from '@/components/feedback/StatePanel.vue'
import { formatDateTime } from '@/lib/format'
import type { VMTask } from '@/lib/mock-data'

const props = defineProps<{ tasks: VMTask[] }>()

type TaskBadgeVariant = 'success' | 'warning' | 'danger' | 'info' | 'secondary'

const statusMeta: Record<VMTask['status'], { label: string; variant: TaskBadgeVariant; dotClass: string }> = {
  pending: { label: '排队中', variant: 'warning', dotClass: 'bg-warning' },
  running: { label: '执行中', variant: 'info', dotClass: 'bg-info animate-pulse' },
  done: { label: '已完成', variant: 'success', dotClass: 'bg-success' },
  failed: { label: '失败', variant: 'danger', dotClass: 'bg-danger' },
}

const kindLabels: Record<VMTask['kind'], string> = {
  provision: '初始化配置',
  apply: '应用变更',
  power: '电源操作',
  reboot: '重启实例',
  delete: '删除实例',
}

const sortedTasks = computed(() =>
  [...props.tasks].sort((a, b) => {
    const seqDiff = (b.seq ?? 0) - (a.seq ?? 0)
    if (seqDiff !== 0) return seqDiff
    return new Date(b.created_at).getTime() - new Date(a.created_at).getTime()
  }),
)

function statusOf(status: VMTask['status']) {
  return statusMeta[status] ?? statusMeta.pending
}

</script>

<template>
  <StatePanel
    v-if="sortedTasks.length === 0"
    type="empty"
    compact
    title="暂无任务记录"
    description="任务队列为空。创建、配置变更或电源等生命周期任务产生后，会在这里展示状态、执行时间与失败原因。"
  />

  <ol v-else class="relative m-0 min-w-0 list-none space-y-4 p-0">
    <li v-for="(task, index) in sortedTasks" :key="task.id" class="relative min-w-0 pl-6">
      <span
        v-if="index < sortedTasks.length - 1"
        class="absolute top-4 -bottom-4 left-[5.5px] w-px bg-border"
        aria-hidden="true"
      />
      <span class="absolute top-[5px] left-0 flex size-3 items-center justify-center rounded-full bg-card" aria-hidden="true">
        <span :class="['size-1.5 rounded-full', statusOf(task.status).dotClass]" />
      </span>

      <div class="min-w-0 rounded-lg border border-border bg-surface-subtle px-3.5 py-3 sm:px-4 sm:py-3.5">
        <div class="flex flex-wrap items-start justify-between gap-2">
          <div class="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1">
            <span class="text-[13px] font-medium text-foreground">{{ kindLabels[task.kind] }}</span>
            <span class="font-mono text-[10px] text-muted-foreground">seq {{ task.seq }} · ID {{ task.id }}</span>
          </div>
          <div class="flex shrink-0 flex-wrap items-center gap-1.5">
            <Badge v-if="(task.attempt_count ?? 1) > 1" variant="outline">尝试 {{ task.attempt_count }} 次</Badge>
            <Badge :variant="statusOf(task.status).variant">
              <span :class="['size-1.5 rounded-full', statusOf(task.status).dotClass]" aria-hidden="true" />{{ statusOf(task.status).label }}
            </Badge>
          </div>
        </div>

        <div v-if="task.status === 'failed' && task.error" class="mt-2.5 rounded-md border border-danger/15 bg-danger-surface px-3 py-2">
          <div class="flex items-center gap-1.5 text-[11px] font-medium text-danger">
            <AlertTriangle class="size-3.5 shrink-0" :stroke-width="1.8" aria-hidden="true" />错误信息
          </div>
          <p class="mt-1 text-xs leading-5 text-danger [overflow-wrap:anywhere]">{{ task.error }}</p>
        </div>

        <dl class="mt-2.5 flex flex-wrap gap-x-5 gap-y-1.5 text-[11px]">
          <div class="flex items-center gap-1.5">
            <dt class="text-muted-foreground">创建</dt>
            <dd class="metric-number text-foreground">{{ formatDateTime(task.created_at) }}</dd>
          </div>
          <div v-if="task.started_at" class="flex items-center gap-1.5">
            <dt class="text-muted-foreground">开始</dt>
            <dd class="metric-number text-foreground">{{ formatDateTime(task.started_at) }}</dd>
          </div>
          <div v-if="task.finished_at" class="flex items-center gap-1.5">
            <dt class="text-muted-foreground">结束</dt>
            <dd class="metric-number text-foreground">{{ formatDateTime(task.finished_at) }}</dd>
          </div>
          <div v-if="!task.finished_at && task.status !== 'pending' && task.updated_at" class="flex items-center gap-1.5">
            <dt class="text-muted-foreground">最近更新</dt>
            <dd class="metric-number text-foreground">{{ formatDateTime(task.updated_at) }}</dd>
          </div>
        </dl>
      </div>
    </li>
  </ol>
</template>
