<script setup lang="ts">
import { computed, ref } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { ChevronDown, Wrench } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import AuditPageHeader from '@/components/admin-audit/AuditPageHeader.vue'
import AdminMaintenanceTable from '@/components/admin-audit/AdminMaintenanceTable.vue'
import { taskStatusLabel } from '@/components/admin-audit/presentation'
import StatePanel from '@/components/feedback/StatePanel.vue'
import ResourceListSkeleton from '@/components/resources/ResourceListSkeleton.vue'
import ResourceToolbar from '@/components/resources/ResourceToolbar.vue'
import { listMaintenanceTasks } from '@/lib/api'
import { formatDateTime } from '@/lib/format'
import { queryKeys } from '@/lib/query-client'
import type { MaintenanceTask } from '@/lib/types'

const { data, isPending, isFetching, isError, error, refetch } = useQuery({
  queryKey: queryKeys.maintenanceTasks,
  queryFn: listMaintenanceTasks,
})

const tasks = computed<MaintenanceTask[]>(() => data.value?.items ?? [])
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
      title="维护任务"
      description="只读查看全局维护任务的类型、状态、错误与时间，不展示可能包含敏感内容的原始任务参数。"
      refresh-label="刷新维护任务列表"
      :refreshing="isFetching"
      badge="只读审计"
      @refresh="refresh"
    />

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

    <template v-else-if="tasks.length > 0 || hasActiveFilters">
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

            <div class="relative">
              <select
                v-model="kindFilter"
                aria-label="按 Kind 筛选维护任务"
                class="h-9 w-full appearance-none rounded-md border border-input bg-card pl-3 pr-8 text-[13px] text-foreground shadow-xs transition-colors hover:bg-surface-hover focus-visible:border-ring focus-visible:ring-2 focus-visible:ring-ring/15 focus-visible:outline-none sm:w-auto"
              >
                <option value="all">Kind：全部</option>
                <option v-for="kind in kindOptions" :key="kind" :value="kind">Kind：{{ kind }}</option>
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
          v-else
          type="empty"
          compact
          title="没有匹配的维护任务"
          :description="`当前筛选条件下没有结果（共 ${tasks.length} 条维护任务）。`"
        >
          <Button variant="outline" size="sm" class="mt-5" @click="clearFilters">清除筛选</Button>
        </StatePanel>
      </section>
    </template>

    <div v-else class="panel">
      <StatePanel type="empty" title="暂无维护任务" description="当前没有可显示的全局维护任务记录。" />
    </div>
  </div>
</template>
