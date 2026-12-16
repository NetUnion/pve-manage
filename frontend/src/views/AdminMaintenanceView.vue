<script setup lang="ts">
import { computed, ref } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { ChevronDown, Wrench } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import AuditPageHeader from '@/components/admin-audit/AuditPageHeader.vue'
import AdminMaintenanceTable from '@/components/admin-audit/AdminMaintenanceTable.vue'
import TaskStatusBadge from '@/components/admin-audit/TaskStatusBadge.vue'
import { taskStatusLabel, taskKindLabel, isActiveTaskStatus, taskDuration } from '@/components/admin-audit/presentation'
import StatePanel from '@/components/feedback/StatePanel.vue'
import ResourceListSkeleton from '@/components/resources/ResourceListSkeleton.vue'
import ResourceToolbar from '@/components/resources/ResourceToolbar.vue'
import { pushToast, toastError } from '@/composables/useToast'
import { listMaintenanceTasks, requestInventoryScan } from '@/lib/api'
import { formatDateTime } from '@/lib/format'
import { queryKeys } from '@/lib/query-client'
import type { MaintenanceTask } from '@/lib/types'

const { data, isPending, isFetching, isError, error, refetch } = useQuery({
  queryKey: queryKeys.maintenanceTasks,
  queryFn: listMaintenanceTasks,
  refetchInterval: query => query.state.data?.items?.some(task => isActiveTaskStatus(task.status)) ? 3_000 : 30_000,
  refetchIntervalInBackground: false,
})

const tasks = computed<MaintenanceTask[]>(() => data.value?.items ?? [])
const latest = computed(() => tasks.value.find(task => task.kind === 'inventory_scan'))
const scanning = computed(() => !!latest.value && isActiveTaskStatus(latest.value.status))
const stats = computed(() => data.value?.inventory)
const successRate = computed(() => {
  const summary = stats.value
  if (!summary || !(summary.succeeded + summary.failed)) return '—'
  return new Intl.NumberFormat('zh-CN', { style: 'percent', maximumFractionDigits: 1 })
    .format(summary.succeeded / (summary.succeeded + summary.failed))
})
const stepLabels = { templates: '模板', nodes: '节点指标', vms: '虚拟机清单', metrics: '虚拟机指标' }
const steps = computed(() => {
  const result = latest.value?.payload?.steps
  return result && typeof result === 'object' ? result as Record<string, string> : null
})
const requesting = ref(false)

async function scan() {
  if (scanning.value || requesting.value) return
  requesting.value = true
  try {
    const result = await requestInventoryScan()
    pushToast(result.created ? '巡检已加入队列。' : '已有巡检任务或上次巡检刚结束，已刷新状态。', 'success')
    await refetch()
  } catch (err) {
    toastError(err, '无法提交巡检，请稍后重试。')
  } finally {
    requesting.value = false
  }
}

const search = ref('')
const statusFilter = ref('all')
const kindFilter = ref('all')

const statusOptions = computed(() => {
  const values = new Set(['pending', 'running', 'done', 'failed', 'canceled'])
  for (const task of tasks.value) {
    if (task.status) values.add(task.status)
  }
  return Array.from(values).map((value) => ({ value, label: `状态：${taskStatusLabel(value)}` }))
})

const kindOptions = computed(() => {
  const values = new Set(tasks.value.map((task) => task.kind).filter(Boolean))
  if (kindFilter.value !== 'all') values.add(kindFilter.value)
  return Array.from(values).sort((a, b) => a.localeCompare(b))
})

const filteredTasks = computed<MaintenanceTask[]>(() => {
  const query = search.value.trim().toLowerCase()
  return tasks.value.filter((task) => {
    if (statusFilter.value !== 'all' && task.status !== statusFilter.value) return false
    if (kindFilter.value !== 'all' && task.kind !== kindFilter.value) return false
    if (!query) return true
    const fields = [
      String(task.id),
      task.kind,
      taskKindLabel(task.kind),
      String(task.payload?.requested_by ?? ''),
      task.status,
      taskStatusLabel(task.status),
      task.error ?? '',
      formatDateTime(task.created_at),
      formatDateTime(task.started_at),
      formatDateTime(task.updated_at),
      formatDateTime(task.finished_at),
    ]
    return fields.some((field) => field.toLowerCase().includes(query))
  })
})

const hasActiveFilters = computed(() =>
  search.value.trim() !== '' || statusFilter.value !== 'all' || kindFilter.value !== 'all',
)

const errorMessage = computed(() =>
  error.value instanceof Error && error.value.message
    ? error.value.message
    : '暂时无法读取维护任务列表，请稍后重试。',
)

function refresh() {
  void refetch().catch(() => undefined)
}

function clearFilters() {
  search.value = ''
  statusFilter.value = 'all'
  kindFilter.value = 'all'
}
</script>

<template>
  <div class="page-container flex flex-col gap-6">
    <AuditPageHeader
      :icon="Wrench"
      eyebrow="管理员 · 维护任务"
      title="系统巡检"
      refresh-label="刷新维护任务列表"
      :refreshing="isFetching"
      badge="每 10 分钟自动巡检"
      @refresh="refresh"
    >
      <template #actions>
        <Button size="sm" :disabled="requesting || scanning || !stats" @click="scan">
          {{ requesting ? '提交中…' : scanning ? '巡检已安排' : '立即巡检' }}
        </Button>
      </template>
    </AuditPageHeader>

    <div v-if="isError" class="panel">
      <StatePanel
        type="error"
        title="无法加载维护任务列表"
        :description="errorMessage"
        retry-label="重新加载"
        @retry="refresh"
      />
    </div>

    <ResourceListSkeleton v-else-if="isPending" label="正在加载维护任务列表" />

    <template v-else>
      <section class="panel overflow-hidden" aria-label="巡检概览">
        <div class="flex flex-wrap items-center gap-3 border-b border-border px-4 py-3">
          <h2 class="text-sm font-medium">PVE 资源巡检</h2>
          <TaskStatusBadge v-if="latest" :status="latest.status" />
          <span class="text-xs text-muted-foreground">同步模板、节点指标、虚拟机清单和监控数据</span>
        </div>
        <dl class="grid grid-cols-2 gap-5 p-4 text-xs text-muted-foreground lg:grid-cols-4">
          <div>
            <dt>最近开始</dt>
            <dd class="mt-1.5 text-base font-semibold tabular-nums text-foreground">{{ formatDateTime(latest?.started_at) }}</dd>
          </div>
          <div>
            <dt>执行耗时</dt>
            <dd class="mt-1.5 text-base font-semibold tabular-nums text-foreground">{{ latest ? taskDuration(latest) : '—' }}</dd>
          </div>
          <div>
            <dt>{{ latest?.status === 'failed' ? '预计重试' : '预计下次巡检' }}</dt>
            <dd class="mt-1.5 text-base font-semibold tabular-nums text-foreground">{{ scanning && latest ? taskStatusLabel(latest.status) : formatDateTime(stats?.next_at) }}</dd>
          </div>
          <div>
            <dt>24 小时成功率</dt>
            <dd class="mt-1.5 text-base font-semibold tabular-nums text-foreground">
              {{ successRate }}
              <span v-if="stats" class="text-xs font-normal" :class="stats.failed ? 'text-danger' : 'text-muted-foreground'">失败 {{ stats.failed }} 次</span>
            </dd>
          </div>
        </dl>
        <div v-if="steps" class="flex flex-wrap gap-x-6 gap-y-2 border-t border-border bg-surface-subtle/60 px-4 py-3 text-xs">
          <span v-for="(label, key) in stepLabels" :key="key" class="inline-flex items-center gap-2">
            {{ label }}
            <span :class="steps[key] === 'failed' ? 'text-danger' : steps[key] === 'done' ? 'text-success' : 'text-muted-foreground'">
              {{ steps[key] ? taskStatusLabel(steps[key]) : '未执行' }}
            </span>
          </span>
        </div>
      </section>

      <div class="flex items-center justify-between">
        <h2 class="text-sm font-medium">巡检记录</h2>
        <span class="text-xs text-muted-foreground">最近 50 条 · 保留 24 小时</span>
      </div>
      <section class="panel overflow-hidden" aria-label="维护任务列表">
        <ResourceToolbar
          v-model:search="search"
          :result-count="filteredTasks.length"
          :total-count="tasks.length"
          unit="条"
          search-placeholder="搜索任务 ID、类型、状态、错误或时间"
          search-label="搜索维护任务"
          :has-active-filters="hasActiveFilters"
          @clear="clearFilters"
        >
          <template #filters>
            <div class="relative">
              <select
                v-model="statusFilter"
                aria-label="按状态筛选维护任务"
                class="h-9 w-full appearance-none rounded-md border border-input bg-card pl-3 pr-8 text-[13px] text-foreground shadow-xs transition-colors hover:bg-surface-hover focus-visible:border-ring focus-visible:ring-2 focus-visible:ring-ring/15 focus-visible:outline-none sm:w-auto"
              >
                <option value="all">状态：全部</option>
                <option v-for="option in statusOptions" :key="option.value" :value="option.value">
                  {{ option.label }}
                </option>
              </select>
              <ChevronDown
                class="pointer-events-none absolute right-2.5 top-1/2 size-3.5 -translate-y-1/2 text-muted-foreground"
                aria-hidden="true"
              />
            </div>

            <div v-if="kindOptions.length > 1" class="relative">
              <select
                v-model="kindFilter"
                aria-label="按类型筛选维护任务"
                class="h-9 w-full appearance-none rounded-md border border-input bg-card pl-3 pr-8 text-[13px] text-foreground shadow-xs transition-colors hover:bg-surface-hover focus-visible:border-ring focus-visible:ring-2 focus-visible:ring-ring/15 focus-visible:outline-none sm:w-auto"
              >
                <option value="all">类型：全部</option>
                <option v-for="kind in kindOptions" :key="kind" :value="kind">{{ taskKindLabel(kind) }}</option>
              </select>
              <ChevronDown
                class="pointer-events-none absolute right-2.5 top-1/2 size-3.5 -translate-y-1/2 text-muted-foreground"
                aria-hidden="true"
              />
            </div>
          </template>
        </ResourceToolbar>

        <AdminMaintenanceTable v-if="filteredTasks.length > 0" :tasks="filteredTasks" />
        <StatePanel
          v-else-if="hasActiveFilters"
          type="empty"
          compact
          title="没有匹配的维护任务"
          :description="`当前筛选条件下没有结果（共 ${tasks.length} 条维护任务）。`"
        >
          <Button variant="outline" size="sm" class="mt-5" @click="clearFilters">清除筛选</Button>
        </StatePanel>
        <StatePanel v-else type="empty" title="暂无巡检记录" description="可点击立即巡检，或等待 Worker 自动同步。" />
      </section>
    </template>
  </div>
</template>
