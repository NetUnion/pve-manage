<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { ChevronDown, FileStack, RotateCw } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import StatePanel from '@/components/feedback/StatePanel.vue'
import ResourceListSkeleton from '@/components/resources/ResourceListSkeleton.vue'
import ResourceToolbar from '@/components/resources/ResourceToolbar.vue'
import TemplateTable from '@/components/resources/TemplateTable.vue'
import { templateClusterLabel } from '@/components/resources/presentation'
import { listTemplates } from '@/lib/api'
import { formatDateTime } from '@/lib/format'
import { queryKeys } from '@/lib/query-client'
import type { Template } from '@/lib/types'

const clusterKey = ref('')
const search = ref('')
const clusterOptions = ref<string[]>([])

const { data, isPending, isFetching, isError, error, refetch } = useQuery({
  queryKey: computed(() => [...queryKeys.templates, clusterKey.value] as const),
  queryFn: () => listTemplates(clusterKey.value || undefined),
})

const templates = computed<Template[]>(() => data.value?.items ?? [])

watch([data, clusterKey], ([result, selected]) => {
  if (!result) return
  const keys = result.items.map((tpl) => tpl.cluster_key).filter(Boolean)
  if (!selected) {
    clusterOptions.value = Array.from(new Set(keys)).sort((a, b) => a.localeCompare(b))
    return
  }
  clusterOptions.value = Array.from(new Set([...clusterOptions.value, ...keys])).sort((a, b) => a.localeCompare(b))
})

const filteredTemplates = computed<Template[]>(() => {
  const query = search.value.trim().toLowerCase()
  if (!query) return templates.value
  return templates.value.filter((tpl) => {
    const fields = [
      tpl.name,
      String(tpl.template_vmid),
      tpl.description ?? '',
      tpl.os_type ?? '',
      tpl.cluster_key,
      templateClusterLabel(tpl.cluster_key),
      tpl.last_seen_at,
      formatDateTime(tpl.last_seen_at),
    ]
    return fields.some((field) => field.toLowerCase().includes(query))
  })
})

const hasActiveFilters = computed(() => search.value.trim() !== '' || clusterKey.value !== '')
const errorMessage = computed(() =>
  error.value instanceof Error && error.value.message
    ? error.value.message
    : '暂时无法读取模板列表，请稍后重试。',
)

function refresh() {
  void refetch().catch(() => undefined)
}

function clearFilters() {
  search.value = ''
  clusterKey.value = ''
}
</script>

<template>
  <div class="page-container flex flex-col gap-6">
    <header class="flex flex-wrap items-end justify-between gap-4">
      <div class="min-w-0">
        <div class="eyebrow flex items-center gap-1.5">
          <FileStack class="size-3.5" :stroke-width="1.8" aria-hidden="true" />
          我的资源
        </div>
        <h1 class="page-title mt-1.5">虚拟机模板</h1>
        <p class="page-description">按集群查找可用于创建虚拟机的系统模板。</p>
      </div>
      <Button
        variant="outline"
        size="sm"
        :disabled="isFetching"
        aria-label="刷新模板列表"
        @click="refresh"
      >
        <RotateCw :class="isFetching ? 'animate-spin' : ''" />刷新
      </Button>
    </header>

    <div v-if="isError" class="panel">
      <StatePanel
        type="error"
        title="无法加载模板列表"
        :description="errorMessage"
        retry-label="重新加载"
        @retry="refresh"
      />
    </div>

    <ResourceListSkeleton v-else-if="isPending" label="正在加载模板列表" />

    <template v-else>
      <section v-if="templates.length > 0 || hasActiveFilters" class="panel overflow-hidden" aria-label="模板列表">
        <ResourceToolbar
          v-model:search="search"
          :result-count="filteredTemplates.length"
          :total-count="templates.length"
          unit="个"
          search-placeholder="搜索名称、VMID、描述、OS 或集群"
          search-label="搜索模板"
          :has-active-filters="hasActiveFilters"
          @clear="clearFilters"
        >
          <template #filters>
            <div class="relative">
              <select
                v-model="clusterKey"
                aria-label="按集群筛选模板"
                class="h-9 w-full appearance-none rounded-md border border-input bg-card pl-3 pr-8 text-[13px] text-foreground shadow-xs transition-colors hover:bg-surface-hover focus-visible:border-ring focus-visible:ring-2 focus-visible:ring-ring/15 focus-visible:outline-none sm:w-auto"
              >
                <option value="">集群：全部</option>
                <option v-for="key in clusterOptions" :key="key" :value="key">
                  {{ templateClusterLabel(key) }}
                </option>
              </select>
              <ChevronDown
                class="pointer-events-none absolute right-2.5 top-1/2 size-3.5 -translate-y-1/2 text-muted-foreground"
                aria-hidden="true"
              />
            </div>
          </template>
        </ResourceToolbar>

        <TemplateTable v-if="filteredTemplates.length > 0" :templates="filteredTemplates" />
        <StatePanel
          v-else
          type="empty"
          compact
          title="没有匹配的模板"
          description="当前搜索或集群筛选条件下没有结果。"
        >
          <Button variant="outline" size="sm" class="mt-5" @click="clearFilters">清除筛选</Button>
        </StatePanel>
      </section>

      <div v-else class="panel">
        <StatePanel
          type="empty"
          title="还没有模板数据"
          description="等待 worker 上报可用模板后，会显示在这里。"
        />
      </div>
    </template>
  </div>
</template>
