<script setup lang="ts">
import { computed, ref } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { Activity } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import AuditPageHeader from '@/components/admin-audit/AuditPageHeader.vue'
import AdminVmTaskTable from '@/components/admin-audit/AdminVmTaskTable.vue'
import { isActiveTaskStatus, taskKindLabel, taskStatusLabel, vmAction, vmTaskKey } from '@/components/admin-audit/presentation'
import StatePanel from '@/components/feedback/StatePanel.vue'
import ResourceListSkeleton from '@/components/resources/ResourceListSkeleton.vue'
import ResourceToolbar from '@/components/resources/ResourceToolbar.vue'
import { pushToast, toastError } from '@/composables/useToast'
import { listAdminVMTasks, retryVMTask } from '@/lib/api'
import { clusterLabels, displayVmName, formatDateTime } from '@/lib/format'
import { invalidateVmQueries, queryKeys } from '@/lib/query-client'
import type { AdminVMTask, Items } from '@/lib/types'

const status = ref('all')
const filters = [
  { value: 'all', label: '全部' },
  { value: 'active', label: '排队与执行中' },
  { value: 'failed', label: '失败' },
  { value: 'done', label: '已完成' },
]

function matches(task: AdminVMTask, value: string) {
  return value === 'all' || (value === 'active' ? isActiveTaskStatus(task.status) : task.status === value)
}
const retryingKeys = ref<string[]>([])

const { data, isPending, isFetching, isError, error, refetch } = useQuery({
  queryKey: [...queryKeys.adminVmTasks, '1'],
  queryFn: () => listAdminVMTasks(true),
  refetchInterval: (query) => {
    const result = query.state.data as Items<AdminVMTask> | undefined
    const items = result?.items
    return Array.isArray(items) && items.some((task) => isActiveTaskStatus(task.status)) ? 5_000 : 30_000
  },
  refetchIntervalInBackground: false,
})

const tasks = computed<AdminVMTask[]>(() => data.value?.items ?? [])
const search = ref('')

const filteredTasks = computed<AdminVMTask[]>(() => {
  const query = search.value.trim().toLowerCase()
  return tasks.value.filter((task) => {
    if (!matches(task, status.value)) return false
    if (!query) return true
    const fields = [
      task.owner_username,
      task.vmname,
      displayVmName(task),
      String(task.vmid),
      String(task.vm_id),
      String(task.id),
      String(task.seq),
      task.kind,
      taskKindLabel(task.kind),
      vmAction(task),
      task.status,
      taskStatusLabel(task.status),
      task.node ?? '',
      task.cluster_key,
      clusterLabels[task.cluster_key] ?? task.cluster_key,
      task.error ?? '',
      formatDateTime(task.created_at),
      formatDateTime(task.updated_at),
    ]
    return fields.some((field) => field.toLowerCase().includes(query))
  })
})

const hasActiveFilters = computed(() => search.value.trim() !== '' || status.value !== 'all')
const errorMessage = computed(() =>
  error.value instanceof Error && error.value.message
    ? error.value.message
    : '暂时无法读取 VM 任务列表，请稍后重试。',
)

function refresh() {
  void refetch().catch(() => undefined)
}

function clearFilters() {
  status.value = 'all'
  search.value = ''
}

async function handleRetry(task: AdminVMTask) {
  const key = vmTaskKey(task)
  if (retryingKeys.value.includes(key)) return
  retryingKeys.value = [...retryingKeys.value, key]
  try {
    await retryVMTask(task.vm_id, task.id)
    pushToast('任务已重新入队。', 'success')
    await invalidateVmQueries(task.vm_id)
  } catch (err) {
    toastError(err, '任务重试失败。')
  } finally {
    retryingKeys.value = retryingKeys.value.filter((item) => item !== key)
  }
}
</script>

<template>
  <div class="page-container flex flex-col gap-6">
    <AuditPageHeader
      :icon="Activity"
      eyebrow="管理员 · 任务队列"
      title="VM 任务"
      refresh-label="刷新 VM 任务列表"
      :refreshing="isFetching"
      badge="结束后保留 24 小时"
      @refresh="refresh"
    />

    <div v-if="isError" class="panel">
      <StatePanel
        type="error"
        title="无法加载 VM 任务列表"
        :description="errorMessage"
        retry-label="重新加载"
        @retry="refresh"
      />
    </div>

    <ResourceListSkeleton v-else-if="isPending" label="正在加载 VM 任务列表" />

    <template v-else>
      <section class="panel overflow-hidden" aria-label="VM 任务列表">
        <div class="flex flex-wrap gap-1 border-b border-border p-2" role="group" aria-label="筛选 VM 任务状态">
          <Button
            v-for="filter in filters" :key="filter.value"
            size="sm" :variant="status === filter.value ? 'secondary' : 'ghost'"
            :aria-pressed="status === filter.value"
            @click="status = filter.value"
          >
            {{ filter.label }}
            <span class="font-mono text-xs tabular-nums" :class="filter.value === 'failed' && tasks.some(t => t.status === 'failed') ? 'text-danger' : 'text-muted-foreground'">
              {{ tasks.filter(t => matches(t, filter.value)).length }}
            </span>
          </Button>
        </div>
        <ResourceToolbar
          v-model:search="search"
          :result-count="filteredTasks.length"
          :total-count="tasks.length"
          unit="条"
          search-placeholder="搜索所有者、虚拟机、VMID、任务或错误"
          search-label="搜索 VM 任务"
          :has-active-filters="hasActiveFilters"
          @clear="clearFilters"
        />

        <AdminVmTaskTable
          v-if="filteredTasks.length > 0"
          :tasks="filteredTasks"
          :retrying-keys="retryingKeys"
          @retry="handleRetry"
        />
        <StatePanel v-else-if="hasActiveFilters" type="empty" compact title="没有匹配的 VM 任务" description="可以切换状态或清除搜索条件。">
          <Button variant="outline" size="sm" class="mt-5" @click="clearFilters">查看全部任务</Button>
        </StatePanel>
        <StatePanel v-else type="empty" title="暂无 VM 任务" description="当前没有进行中的任务，最近 24 小时也没有可显示的历史记录。" />
      </section>
    </template>
  </div>
</template>
