<script setup lang="ts">
import { computed, defineAsyncComponent, ref, watch } from 'vue'
import { useMutation, useQuery } from '@tanstack/vue-query'
import { ChevronDown, ChevronLeft, ChevronRight, FilterX, Search, Server, X } from '@lucide/vue'
import AdminOverview from '@/components/admin/AdminOverview.vue'
import AdminVmSkeleton from '@/components/admin/AdminVmSkeleton.vue'
import AdminVmTable from '@/components/admin/AdminVmTable.vue'
import type {
  AdminVmManagedFilter,
  AdminVmSortDir,
  AdminVmSortKey,
  AdminVmSyncFilter,
} from '@/components/admin/types'
import { adminVmPower, isAdminVmMetricKey } from '@/components/admin/types'
import StatePanel from '@/components/feedback/StatePanel.vue'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { ModalDialog } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
const VmEditorDialog = defineAsyncComponent(() => import('@/components/vm-actions/VmEditorDialog.vue'))
import { pushToast, toastError } from '@/composables/useToast'
import { listAdminVMs, patchAdminVMIP, setVMQuotaExempt } from '@/lib/api'
import { clusterLabels, displayVmName } from '@/lib/format'
import { invalidateVmQueries, queryKeys } from '@/lib/query-client'
import type { SyncState, VM } from '@/lib/types'

const { data, isPending, isError, error, refetch } = useQuery({
  queryKey: queryKeys.adminVms,
  queryFn: listAdminVMs,
  refetchInterval: 10_000,
  refetchIntervalInBackground: false,
})

const items = computed<VM[]>(() => data.value?.items ?? [])

const errorMessage = computed(() => {
  const err = error.value
  if (err instanceof Error && err.message) return err.message
  return '读取管理员资源数据失败，请稍后重试。'
})

function retryLoad() {
  void refetch()
}

const managedOptions: { value: AdminVmManagedFilter; label: string }[] = [
  { value: 'all', label: '托管：全部' },
  { value: 'managed', label: '仅已托管' },
  { value: 'unmanaged', label: '仅未托管' },
]

const syncOptions: { value: AdminVmSyncFilter; label: string }[] = [
  { value: 'all', label: '同步：全部' },
  { value: 'synced', label: '已同步' },
  { value: 'pending', label: '待同步' },
  { value: 'syncing', label: '同步中' },
  { value: 'failed', label: '同步失败' },
  { value: 'deleting', label: '待删除' },
  { value: 'unmanaged', label: '未托管' },
]

type PageSize = 15 | 20
type PaginationItem = number | 'ellipsis-start' | 'ellipsis-end'

const search = ref('')
const managedFilter = ref<AdminVmManagedFilter>('all')
const syncFilter = ref<AdminVmSyncFilter>('all')
const sortKey = ref<AdminVmSortKey>('vmid')
const sortDir = ref<AdminVmSortDir>('asc')
const pageSize = ref<PageSize>(20)
const currentPage = ref(1)

const hasActiveFilters = computed(() => search.value.trim() !== '' || managedFilter.value !== 'all' || syncFilter.value !== 'all')

const filteredVms = computed(() => {
  const query = search.value.trim().toLowerCase()
  return items.value.filter((vm) => {
    if (managedFilter.value === 'managed' && !vm.managed) return false
    if (managedFilter.value === 'unmanaged' && vm.managed) return false
    if (syncFilter.value !== 'all' && vm.sync_state !== syncFilter.value) return false
    if (!query) return true

    const cluster = clusterLabels[vm.cluster_key] ?? vm.cluster_key
    return [
      vm.vmname,
      displayVmName(vm),
      vm.owner_username,
      String(vm.vmid),
      String(vm.id),
      vm.ip,
      vm.node ?? '',
      vm.target_node ?? '',
      vm.cluster_key,
      cluster,
    ].some((field) => field.toLowerCase().includes(query))
  })
})

const syncRankMap: Record<SyncState, number> = {
  synced: 0,
  pending: 1,
  syncing: 2,
  failed: 3,
  deleting: 4,
  unmanaged: 5,
}

function syncRank(state: string): number {
  return state in syncRankMap ? syncRankMap[state as SyncState] : 6
}

const powerRankMap = { running: 0, paused: 1, stopped: 2, unknown: 3 } as const

function compareVms(a: VM, b: VM, key: AdminVmSortKey, dir: AdminVmSortDir): number {
  const direction = dir === 'asc' ? 1 : -1
  const tie = a.vmid - b.vmid || a.id - b.id

  if (isAdminVmMetricKey(key)) {
    const aRaw = a.metrics?.[key]
    const bRaw = b.metrics?.[key]
    const av = typeof aRaw === 'number' && Number.isFinite(aRaw) ? aRaw : null
    const bv = typeof bRaw === 'number' && Number.isFinite(bRaw) ? bRaw : null
    if (av === null && bv === null) return tie
    if (av === null) return 1
    if (bv === null) return -1
    return (av - bv) * direction || tie
  }

  let result = 0
  switch (key) {
    case 'name':
      result = displayVmName(a).localeCompare(displayVmName(b), 'zh-CN', { numeric: true, sensitivity: 'base' })
      if (result === 0) result = a.vmname.localeCompare(b.vmname, 'zh-CN', { numeric: true, sensitivity: 'base' })
      break
    case 'owner':
      result = a.owner_username.localeCompare(b.owner_username, 'zh-CN', { sensitivity: 'base' })
      break
    case 'cluster':
      result = (clusterLabels[a.cluster_key] ?? a.cluster_key).localeCompare(clusterLabels[b.cluster_key] ?? b.cluster_key, 'zh-CN', { numeric: true })
      break
    case 'node':
      result = (a.node ?? a.target_node ?? '').localeCompare(b.node ?? b.target_node ?? '', 'zh-CN', { numeric: true })
      break
    case 'vmid':
      result = a.vmid - b.vmid
      break
    case 'power':
      result = powerRankMap[adminVmPower(a)] - powerRankMap[adminVmPower(b)]
      break
    case 'managed':
      result = Number(a.managed) - Number(b.managed)
      break
    case 'quota':
      result = Number(a.quota_exempt) - Number(b.quota_exempt)
      break
    case 'sync':
      result = syncRank(a.sync_state) - syncRank(b.sync_state)
      break
  }
  return result * direction || tie
}

const sortedVms = computed(() => [...filteredVms.value].sort((a, b) => compareVms(a, b, sortKey.value, sortDir.value)))

const pageCount = computed(() => Math.max(1, Math.ceil(sortedVms.value.length / pageSize.value)))
const safePage = computed(() => Math.min(currentPage.value, pageCount.value))
const pagedVms = computed(() => {
  const start = (safePage.value - 1) * pageSize.value
  return sortedVms.value.slice(start, start + pageSize.value)
})
const rangeStart = computed(() => (sortedVms.value.length === 0 ? 0 : (safePage.value - 1) * pageSize.value + 1))
const rangeEnd = computed(() => (sortedVms.value.length === 0 ? 0 : rangeStart.value + pagedVms.value.length - 1))

const visiblePages = computed<PaginationItem[]>(() => {
  const total = pageCount.value
  const current = safePage.value
  if (total <= 7) return Array.from({ length: total }, (_, index) => index + 1)

  const pages: PaginationItem[] = [1]
  const start = Math.max(2, current - 1)
  const end = Math.min(total - 1, current + 1)
  if (start > 2) pages.push('ellipsis-start')
  for (let page = start; page <= end; page += 1) pages.push(page)
  if (end < total - 1) pages.push('ellipsis-end')
  pages.push(total)
  return pages
})

watch([search, managedFilter, syncFilter, pageSize, sortKey, sortDir], () => {
  currentPage.value = 1
})

watch(pageCount, (total) => {
  if (currentPage.value > total) currentPage.value = total
})

function clearFilters() {
  search.value = ''
  managedFilter.value = 'all'
  syncFilter.value = 'all'
}

function toggleSort(key: AdminVmSortKey) {
  if (sortKey.value === key) {
    sortDir.value = sortDir.value === 'asc' ? 'desc' : 'asc'
  } else {
    sortKey.value = key
    sortDir.value = isAdminVmMetricKey(key) ? 'desc' : 'asc'
  }
}

function goToPage(page: number) {
  currentPage.value = Math.min(Math.max(1, page), pageCount.value)
}

const editorOpen = ref(false)
const editorMode = ref<'edit' | 'adopt'>('edit')
const editorVm = ref<VM | null>(null)

function openEdit(vm: VM) {
  if (!vm.managed) return
  editorMode.value = 'edit'
  editorVm.value = vm
  editorOpen.value = true
}

function openAdopt(vm: VM) {
  if (vm.managed) return
  editorMode.value = 'adopt'
  editorVm.value = vm
  editorOpen.value = true
}

function onEditorSaved() {
  editorVm.value = null
}

const ipDialogOpen = ref(false)
const ipTarget = ref<VM | null>(null)
const ipValue = ref('')
const ipError = ref('')

const { mutate: submitIpMutation, isPending: ipPending } = useMutation({
  mutationFn: (input: { id: number; ip: string }) => patchAdminVMIP(input.id, input.ip),
  onSuccess: async (_result, input) => {
    await invalidateVmQueries(input.id)
    pushToast('IP 已更新', 'success')
    ipDialogOpen.value = false
    ipTarget.value = null
  },
  onError: (err) => {
    toastError(err, '更新 IP 失败。')
  },
})

watch(ipValue, () => {
  if (ipError.value) ipError.value = ''
})

function openIpDialog(vm: VM) {
  if (!vm.managed) return
  ipTarget.value = vm
  ipValue.value = vm.ip
  ipError.value = ''
  ipDialogOpen.value = true
}

function submitIp() {
  if (ipPending.value || !ipTarget.value) return
  const ip = ipValue.value.trim()
  if (!ip) {
    ipError.value = '请输入 IP 地址或 CIDR。'
    return
  }
  ipError.value = ''
  submitIpMutation({ id: ipTarget.value.id, ip })
}

const quotaDialogOpen = ref(false)
const quotaTarget = ref<VM | null>(null)
const quotaExemptInput = ref(false)

const { mutate: submitQuotaMutation, isPending: quotaPending } = useMutation({
  mutationFn: (input: { id: number; quotaExempt: boolean }) => setVMQuotaExempt(input.id, input.quotaExempt),
  onSuccess: async (_result, input) => {
    await invalidateVmQueries(input.id)
    pushToast('超限状态已更新', 'success')
    quotaDialogOpen.value = false
    quotaTarget.value = null
  },
  onError: (err) => {
    toastError(err, '更新超限状态失败。')
  },
})

function openQuotaDialog(vm: VM) {
  if (!vm.managed) return
  quotaTarget.value = vm
  quotaExemptInput.value = vm.quota_exempt
  quotaDialogOpen.value = true
}

function submitQuota() {
  if (quotaPending.value || !quotaTarget.value) return
  submitQuotaMutation({ id: quotaTarget.value.id, quotaExempt: quotaExemptInput.value })
}
</script>

<template>
  <div class="page-container">
    <header class="mb-4 flex flex-wrap items-end justify-between gap-3">
      <div class="min-w-0">
        <div class="eyebrow flex items-center gap-1.5">
          <Server class="size-3.5" :stroke-width="1.8" aria-hidden="true" />
          Admin · Resource inventory
        </div>
        <h1 class="page-title mt-1.5">虚拟机总览</h1>
        <p class="page-description">查看各集群的资源用量、托管状态和同步进度。</p>
      </div>
      <div class="flex items-center gap-2 pb-0.5 text-[11px] text-muted-foreground">
        <Badge variant="outline" class="gap-1.5">
          <span class="size-1.5 rounded-full bg-primary" aria-hidden="true" />
          管理员视图
        </Badge>
        <span class="hidden sm:inline">{{ isError ? '刷新失败 · 展示最近成功数据' : '实时数据 · 每 10 秒刷新' }}</span>
      </div>
    </header>

    <AdminVmSkeleton v-if="isPending" />

    <div v-else-if="isError && items.length === 0" class="panel">
      <StatePanel
        type="error"
        title="无法加载虚拟机清单"
        :description="errorMessage"
        retry-label="重新加载"
        @retry="retryLoad"
      />
    </div>

    <div v-else-if="items.length === 0" class="panel">
      <StatePanel
        type="empty"
        title="暂无虚拟机记录"
        description="当前环境中还没有可显示的虚拟机。"
      />
    </div>

    <div v-else class="space-y-2.5">
      <div v-if="isError" class="panel">
        <StatePanel type="error" compact title="后台刷新失败" :description="errorMessage" @retry="retryLoad" />
      </div>
      <AdminOverview :items="items" />

      <section class="panel overflow-hidden" aria-label="管理员虚拟机列表">
        <div class="flex flex-col gap-2.5 border-b border-border px-3.5 py-3 lg:flex-row lg:items-center">
          <div class="flex min-w-0 flex-1 flex-wrap items-center gap-2">
            <div class="relative w-full sm:w-[230px] md:w-[260px]">
              <Search class="pointer-events-none absolute left-2.5 top-1/2 size-3.5 -translate-y-1/2 text-muted-foreground" aria-hidden="true" />
              <Input
                v-model="search"
                type="search"
                placeholder="搜索名称、所有者、VMID、IP、节点…"
                aria-label="搜索虚拟机"
                class="h-8 pl-8 pr-8 text-xs [&::-webkit-search-cancel-button]:hidden"
              />
              <button
                v-if="search"
                type="button"
                class="absolute right-1.5 top-1/2 flex size-5 -translate-y-1/2 items-center justify-center rounded text-muted-foreground transition-colors hover:bg-surface-hover hover:text-foreground"
                aria-label="清除搜索"
                @click="search = ''"
              >
                <X class="size-3.5" :stroke-width="1.8" />
              </button>
            </div>

            <div class="relative">
              <select
                v-model="managedFilter"
                aria-label="按托管状态筛选"
                class="h-8 appearance-none rounded-md border border-input bg-card pl-2.5 pr-7 text-xs text-foreground shadow-xs transition-colors focus-visible:border-ring focus-visible:ring-2 focus-visible:ring-ring/15 focus-visible:outline-none"
              >
                <option v-for="option in managedOptions" :key="option.value" :value="option.value">{{ option.label }}</option>
              </select>
              <ChevronDown class="pointer-events-none absolute right-2 top-1/2 size-3.5 -translate-y-1/2 text-muted-foreground" aria-hidden="true" />
            </div>

            <div class="relative">
              <select
                v-model="syncFilter"
                aria-label="按同步状态筛选"
                class="h-8 appearance-none rounded-md border border-input bg-card pl-2.5 pr-7 text-xs text-foreground shadow-xs transition-colors focus-visible:border-ring focus-visible:ring-2 focus-visible:ring-ring/15 focus-visible:outline-none"
              >
                <option v-for="option in syncOptions" :key="option.value" :value="option.value">{{ option.label }}</option>
              </select>
              <ChevronDown class="pointer-events-none absolute right-2 top-1/2 size-3.5 -translate-y-1/2 text-muted-foreground" aria-hidden="true" />
            </div>

            <Button v-if="hasActiveFilters" variant="ghost" size="sm" class="h-8 px-2 text-xs" @click="clearFilters">
              <FilterX />清除筛选
            </Button>
          </div>

          <div class="flex shrink-0 items-center gap-1.5 text-[11px] text-muted-foreground lg:pl-3">
            <span>{{ hasActiveFilters ? '匹配' : '共' }}</span>
            <span class="font-semibold text-foreground tabular-nums">{{ sortedVms.length }}</span>
            <span v-if="hasActiveFilters">/ {{ items.length }}</span>
            <span>台</span>
          </div>
        </div>

        <template v-if="sortedVms.length > 0">
          <AdminVmTable
            :rows="pagedVms"
            :sort-key="sortKey"
            :sort-dir="sortDir"
            @sort="toggleSort"
            @edit="openEdit"
            @adopt="openAdopt"
            @admin-ip="openIpDialog"
            @quota="openQuotaDialog"
          />

          <div class="flex flex-col gap-2.5 border-t border-border px-3.5 py-2.5 sm:flex-row sm:items-center sm:justify-between">
            <div class="flex flex-wrap items-center gap-x-3 gap-y-1.5 text-[11px] text-muted-foreground">
              <span>
                第 <span class="text-foreground tabular-nums">{{ rangeStart }}–{{ rangeEnd }}</span> 条，共
                <span class="text-foreground tabular-nums">{{ sortedVms.length }}</span> 条
              </span>
              <label class="inline-flex items-center gap-1.5">
                <span>每页</span>
                <span class="relative inline-flex">
                  <select
                    v-model.number="pageSize"
                    aria-label="每页显示条数"
                    class="h-7 appearance-none rounded-md border border-input bg-card pl-2 pr-6 text-[11px] text-foreground shadow-xs focus-visible:border-ring focus-visible:ring-2 focus-visible:ring-ring/15 focus-visible:outline-none"
                  >
                    <option :value="15">15</option>
                    <option :value="20">20</option>
                  </select>
                  <ChevronDown class="pointer-events-none absolute right-1.5 top-1/2 size-3 -translate-y-1/2 text-muted-foreground" aria-hidden="true" />
                </span>
                <span>条</span>
              </label>
            </div>

            <nav class="flex flex-wrap items-center justify-center gap-1 sm:justify-end" aria-label="分页">
              <Button
                variant="outline"
                size="icon-sm"
                type="button"
                aria-label="上一页"
                :disabled="safePage <= 1"
                @click="goToPage(safePage - 1)"
              >
                <ChevronLeft />
              </Button>

              <template v-for="(item, index) in visiblePages" :key="`${item}-${index}`">
                <span v-if="typeof item === 'string'" class="px-1 text-[11px] text-muted-foreground" aria-hidden="true">…</span>
                <Button
                  v-else
                  :variant="item === safePage ? 'default' : 'ghost'"
                  size="icon-sm"
                  type="button"
                  :class="item === safePage ? 'text-xs tabular-nums' : 'text-xs text-muted-foreground tabular-nums'"
                  :aria-label="`第 ${item} 页`"
                  :aria-current="item === safePage ? 'page' : undefined"
                  @click="goToPage(item)"
                >
                  {{ item }}
                </Button>
              </template>

              <Button
                variant="outline"
                size="icon-sm"
                type="button"
                aria-label="下一页"
                :disabled="safePage >= pageCount"
                @click="goToPage(safePage + 1)"
              >
                <ChevronRight />
              </Button>
            </nav>
          </div>
        </template>

        <StatePanel
          v-else
          type="empty"
          compact
          title="没有符合条件的虚拟机"
          description="当前搜索或筛选条件下没有匹配的虚拟机。调整关键词，或清除筛选后查看全部。"
        >
          <Button variant="outline" size="sm" class="mt-4" @click="clearFilters">
            <FilterX />清除筛选条件
          </Button>
        </StatePanel>
      </section>
    </div>

    <VmEditorDialog
      v-if="editorOpen"
      v-model:open="editorOpen"
      :mode="editorMode"
      :vm="editorVm ?? undefined"
      admin-scope
      @saved="onEditorSaved"
    />

    <ModalDialog
      v-model:open="ipDialogOpen"
      title="修改 IPv4"
      :description="ipTarget ? `为 ${displayVmName(ipTarget)}（VMID ${ipTarget.vmid}）设置新的 IP/CIDR。` : undefined"
      :busy="ipPending"
    >
      <form id="admin-ip-form" class="space-y-3" @submit.prevent="submitIp">
        <label class="flex flex-col gap-1.5 text-xs font-medium text-foreground">
          IP/CIDR
          <Input
            v-model="ipValue"
            placeholder="10.10.80.11/18"
            aria-label="IP/CIDR"
            :disabled="ipPending"
          />
        </label>
        <p v-if="ipError" class="text-[11px] text-danger" role="alert">{{ ipError }}</p>
      </form>
      <template #footer>
        <Button variant="outline" size="sm" type="button" :disabled="ipPending" @click="ipDialogOpen = false">取消</Button>
        <Button size="sm" type="submit" form="admin-ip-form" :disabled="ipPending">
          {{ ipPending ? '保存中…' : '保存' }}
        </Button>
      </template>
    </ModalDialog>

    <ModalDialog
      v-model:open="quotaDialogOpen"
      title="设置超限"
      :description="quotaTarget ? `目标 owner：${quotaTarget.owner_username} · ${displayVmName(quotaTarget)}（VMID ${quotaTarget.vmid}）` : undefined"
      :busy="quotaPending"
    >
      <form id="admin-quota-form" class="space-y-3" @submit.prevent="submitQuota">
        <label class="flex items-start gap-2 rounded-md border border-border bg-surface-subtle px-3 py-2.5 text-xs text-foreground">
          <input
            v-model="quotaExemptInput"
            type="checkbox"
            class="mt-0.5 size-3.5 accent-primary"
            :disabled="quotaPending"
          />
          <span>
            <span class="font-medium">超限，不计入 owner 配额</span>
            <span class="mt-1 block text-[11px] leading-4 text-muted-foreground">开启后，该虚拟机可超出目标 owner 的配置配额，并且不计入其配额用量。</span>
          </span>
        </label>
      </form>
      <template #footer>
        <Button variant="outline" size="sm" type="button" :disabled="quotaPending" @click="quotaDialogOpen = false">取消</Button>
        <Button size="sm" type="submit" form="admin-quota-form" :disabled="quotaPending">
          {{ quotaPending ? '保存中…' : '保存' }}
        </Button>
      </template>
    </ModalDialog>
  </div>
</template>
