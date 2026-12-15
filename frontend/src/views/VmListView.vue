<script setup lang="ts">
import { computed, defineAsyncComponent, ref } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { Plus, RotateCw } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import StatePanel from '@/components/feedback/StatePanel.vue'
import VmListSummary from '@/components/vm-list/VmListSummary.vue'
import VmListToolbar from '@/components/vm-list/VmListToolbar.vue'
import VmListTable from '@/components/vm-list/VmListTable.vue'
import VmListCards from '@/components/vm-list/VmListCards.vue'
import VmListSkeleton from '@/components/vm-list/VmListSkeleton.vue'
const VmEditorDialog = defineAsyncComponent(() => import('@/components/vm-actions/VmEditorDialog.vue'))
import { filterVms, type PowerFilter, type SyncFilter } from '@/components/vm-list/filters'
import { listVMs } from '@/lib/api'
import { queryKeys } from '@/lib/query-client'
import { useSession } from '@/composables/useSession'
import { toastError } from '@/composables/useToast'
import type { VM } from '@/lib/types'

const { data, isPending, isFetching, isError, error, refetch } = useQuery({
  queryKey: queryKeys.vms,
  queryFn: listVMs,
  retry: false,
  refetchInterval: 10_000,
  refetchIntervalInBackground: false,
})

const { me } = useSession()
const currentUsername = computed(() => me.value?.username ?? '')

const vms = computed(() => data.value?.items ?? [])
const search = ref('')
const powerFilter = ref<PowerFilter>('all')
const syncFilter = ref<SyncFilter>('all')

const filteredVms = computed(() => filterVms(vms.value, {
  search: search.value,
  power: powerFilter.value,
  sync: syncFilter.value,
}))

const showSummary = computed(() => !isError.value && (isPending.value || vms.value.length > 0))
const errorMessage = computed(() => error.value?.message || '暂时无法读取虚拟机列表，请稍后重试。')

const editorOpen = ref(false)
const editorMode = ref<'create' | 'edit'>('create')
const editorVm = ref<VM | null>(null)

function clearFilters() {
  search.value = ''
  powerFilter.value = 'all'
  syncFilter.value = 'all'
}

async function refresh() {
  try {
    await refetch()
  } catch (refreshError) {
    toastError(refreshError, '刷新虚拟机列表失败。')
  }
}

function openCreate() {
  editorMode.value = 'create'
  editorVm.value = null
  editorOpen.value = true
}

function openEdit(vm: VM) {
  editorMode.value = 'edit'
  editorVm.value = vm
  editorOpen.value = true
}

function onEditorSaved() {
  editorOpen.value = false
  editorVm.value = null
}
</script>

<template>
  <div class="page-container flex flex-col gap-6">
    <header class="flex flex-wrap items-end justify-between gap-4">
      <div class="min-w-0">
        <div class="eyebrow">我的资源</div>
        <h1 class="page-title mt-1.5">虚拟机</h1>
        <p class="page-description">查看实例运行状态、同步进度与资源用量。</p>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <Button size="sm" aria-label="新建虚拟机" @click="openCreate">
          <Plus />新建虚拟机
        </Button>
        <Button
          variant="outline"
          size="sm"
          :disabled="isFetching"
          aria-label="刷新虚拟机列表"
          @click="refresh"
        >
          <RotateCw :class="isFetching ? 'animate-spin' : ''" />刷新
        </Button>
      </div>
    </header>

    <VmListSummary v-if="showSummary" :vms="vms" :loading="isPending" :current-username="currentUsername" />

    <div v-if="isError" class="panel">
      <StatePanel
        type="error"
        title="无法加载虚拟机列表"
        :description="errorMessage"
        retry-label="重新加载"
        @retry="refresh"
      />
    </div>

    <VmListSkeleton v-else-if="isPending" />

    <div v-else-if="vms.length === 0" class="panel">
      <StatePanel
        type="empty"
        title="还没有虚拟机"
        description="当前账号下暂无可查看的虚拟机。当资源分配或共享给你后，会显示在这里。"
      >
        <Button variant="outline" size="sm" class="mt-5" @click="openCreate">
          <Plus />新建虚拟机
        </Button>
      </StatePanel>
    </div>

    <template v-else>
      <VmListToolbar
        v-model:search="search"
        v-model:power="powerFilter"
        v-model:sync="syncFilter"
        :result-count="filteredVms.length"
        :total-count="vms.length"
      />

      <div v-if="filteredVms.length === 0" class="panel">
        <StatePanel
          type="empty"
          compact
          title="没有匹配的虚拟机"
          :description="`当前搜索或筛选条件下没有结果（共 ${vms.length} 台虚拟机）。`"
        >
          <Button variant="outline" size="sm" class="mt-5" @click="clearFilters">清除筛选</Button>
        </StatePanel>
      </div>

      <template v-else>
        <VmListTable :vms="filteredVms" :current-username="currentUsername" @edit="openEdit" />
        <VmListCards :vms="filteredVms" :current-username="currentUsername" @edit="openEdit" />
      </template>
    </template>

    <VmEditorDialog
      v-if="editorOpen"
      v-model:open="editorOpen"
      :mode="editorMode"
      :vm="editorVm ?? undefined"
      @saved="onEditorSaved"
    />
  </div>
</template>
