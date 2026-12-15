<script setup lang="ts">
import { computed, ref } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { Activity } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import AuditPageHeader from '@/components/admin-audit/AuditPageHeader.vue'
import AdminVmTaskTable from '@/components/admin-audit/AdminVmTaskTable.vue'
import { isActiveTaskStatus, taskKindLabel, taskStatusLabel, vmTaskKey } from '@/components/admin-audit/presentation'
import StatePanel from '@/components/feedback/StatePanel.vue'
import ResourceListSkeleton from '@/components/resources/ResourceListSkeleton.vue'
import ResourceToolbar from '@/components/resources/ResourceToolbar.vue'
import { pushToast, toastError } from '@/composables/useToast'
import { listAdminVMTasks, retryVMTask } from '@/lib/api'
import { clusterLabels, displayVmName, formatDateTime } from '@/lib/format'
import { invalidateVmQueries, queryKeys } from '@/lib/query-client'
import type { AdminVMTask, Items } from '@/lib/types'

const includeCompleted = ref(false)
const retryingKeys = ref<string[]>([])

const { data, isPending, isFetching, isError, error, refetch } = useQuery({
  queryKey: computed(() => [...queryKeys.adminVmTasks, includeCompleted.value ? '1' : '0'] as const),
  queryFn: ({ queryKey }) => listAdminVMTasks(queryKey[queryKey.length - 1] === '1'),
  refetchInterval: (query) => {
    const result = query.state.data as Items<AdminVMTask> | undefined
    const items = result?.items
    return Array.isArray(items) && items.some((task) => isActiveTaskStatus(task.status)) ? 5_000 : false
  },
  refetchIntervalInBackground: false,
})

const tasks = computed<AdminVMTask[]>(() => data.value?.items ?? [])
const search = ref('')

const filteredTasks = computed<AdminVMTask[]>(() => {
  const query = search.value.trim().toLowerCase()
  if (!query) return tasks.value
  return tasks.value.filter((task) => {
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

const hasActiveFilters = computed(() => search.value.trim() !== '')
const errorMessage = computed(() =>
  error.value instanceof Error && error.value.message
    ? error.value.message
    : '暂时无法读取 VM 任务列表，请稍后重试。',
)

function refresh() {
  void refetch().catch(() => undefined)
}

function clearFilters() {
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
      description="跨用户查看 VM 任务队列并重试失败任务。存在等待中或执行中任务时每 5 秒自动刷新，页面置于后台时暂停轮询。"
      refresh-label="刷新 VM 任务列表"
      :refreshing="isFetching"
      badge="管理员视图"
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

    <template v-else-if="tasks.length > 0 || hasActiveFilters">
      <section class="panel overflow-hidden" aria-label="VM 任务列表">
        <ResourceToolbar
          v-model:search="search"
          :result-count="filteredTasks.length"
          :total-count="tasks.length"
          unit="条"
          search-placeholder="搜索所有者、虚拟机、VMID、任务或错误"
          search-label="搜索 VM 任务"
          :has-active-filters="hasActiveFilters"
          @clear="clearFilters"
        >
          <template #filters>
            <label class="inline-flex h-9 shrink-0 items-center gap-2 rounded-md border border-input bg-card px-3 text-xs text-foreground shadow-xs">
              <input v-model="includeCompleted" type="checkbox" class="size-3.5 accent-primary" />
              显示已完成任务
            </label>
          </template>
        </ResourceToolbar>

        <AdminVmTaskTable
          v-if="filteredTasks.length > 0"
          :tasks="filteredTasks"
          :retrying-keys="retryingKeys"
          @retry="handleRetry"
        />
        <StatePanel
          v-else
          type="empty"
          compact
          title="没有匹配的 VM 任务"
          :description="`当前搜索条件下没有结果（共 ${tasks.length} 条任务）。`"
        >
          <Button variant="outline" size="sm" class="mt-5" @click="clearFilters">清除搜索</Button>
        </StatePanel>
      </section>
    </template>

    <div v-else class="panel">
      <StatePanel
        type="empty"
        :title="includeCompleted ? '暂无 VM 任务' : '暂无未完成 VM 任务'"
        :description="includeCompleted ? '当前没有可显示的 VM 任务记录。' : '当前没有等待中、执行中或失败的 VM 任务。勾选“显示已完成任务”可查看历史记录。'"
      />
    </div>
  </div>
</template>
