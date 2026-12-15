<script setup lang="ts">
import { computed, ref } from 'vue'
import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import { Plus, RotateCw, ShieldCheck } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import StatePanel from '@/components/feedback/StatePanel.vue'
import ResourceConfirmDialog from '@/components/resources/ResourceConfirmDialog.vue'
import ResourceListSkeleton from '@/components/resources/ResourceListSkeleton.vue'
import ResourceToolbar from '@/components/resources/ResourceToolbar.vue'
import SecurityGroupDialog from '@/components/resources/SecurityGroupDialog.vue'
import SecurityGroupTable from '@/components/resources/SecurityGroupTable.vue'
import { normalizePolicy } from '@/components/resources/presentation'
import { pushToast, toastError } from '@/composables/useToast'
import {
  createSecurityGroup,
  deleteSecurityGroup,
  listSecurityGroups,
  patchSecurityGroup,
} from '@/lib/api'
import { queryKeys } from '@/lib/query-client'
import type { SecurityGroup, SecurityGroupInput } from '@/lib/types'

const queryClient = useQueryClient()

const { data, isPending, isFetching, isError, error, refetch } = useQuery({
  queryKey: queryKeys.securityGroups,
  queryFn: listSecurityGroups,
})

const groups = computed<SecurityGroup[]>(() => data.value?.items ?? [])
const search = ref('')

const filteredGroups = computed<SecurityGroup[]>(() => {
  const query = search.value.trim().toLowerCase()
  if (!query) return groups.value
  return groups.value.filter((group) => {
    const fields = [
      group.name,
      normalizePolicy(group.policy_in),
      normalizePolicy(group.policy_out),
      ...(group.rules ?? []).flatMap((rule) => [
        rule.direction,
        rule.action,
        rule.ethertype,
        rule.protocol,
        rule.cidr,
        rule.port_start == null ? '' : String(rule.port_start),
        rule.port_end == null ? '' : String(rule.port_end),
      ]),
    ]
    return fields.some((field) => field.toLowerCase().includes(query))
  })
})

const hasActiveFilters = computed(() => search.value.trim() !== '')
const errorMessage = computed(() =>
  error.value instanceof Error && error.value.message
    ? error.value.message
    : '暂时无法读取安全组列表，请稍后重试。',
)

function refresh() {
  void refetch().catch(() => undefined)
}

function clearFilters() {
  search.value = ''
}

const dialogOpen = ref(false)
const dialogGroup = ref<SecurityGroup | null>(null)

function openCreate() {
  dialogGroup.value = null
  dialogOpen.value = true
}

function openEdit(group: SecurityGroup) {
  dialogGroup.value = group
  dialogOpen.value = true
}

async function invalidateSecurityGroupQueries() {
  await Promise.all([
    queryClient.invalidateQueries({ queryKey: queryKeys.securityGroups }),
    queryClient.invalidateQueries({ queryKey: queryKeys.vms }),
    queryClient.invalidateQueries({ queryKey: queryKeys.vmDetails }),
    queryClient.invalidateQueries({ queryKey: queryKeys.session }),
    queryClient.invalidateQueries({ queryKey: queryKeys.adminVms }),
    queryClient.invalidateQueries({ queryKey: queryKeys.adminUsers }),
    queryClient.invalidateQueries({ queryKey: queryKeys.adminSecurityGroups }),
  ])
}

const saveMutation = useMutation({
  mutationFn: (variables: { input: SecurityGroupInput; originalName: string | null }) =>
    variables.originalName
      ? patchSecurityGroup(variables.originalName, variables.input)
      : createSecurityGroup(variables.input),
  onSuccess: invalidateSecurityGroupQueries,
})

let saveInFlight = false
async function handleSave(input: SecurityGroupInput) {
  if (saveInFlight || saveMutation.isPending.value) return
  saveInFlight = true
  const editing = dialogGroup.value !== null
  try {
    await saveMutation.mutateAsync({ input, originalName: dialogGroup.value?.name ?? null })
    dialogOpen.value = false
    dialogGroup.value = null
    pushToast(editing ? '安全组已更新。' : '安全组已创建。', 'success')
  } catch (err) {
    toastError(err)
  } finally {
    saveInFlight = false
  }
}

const deleteOpen = ref(false)
const deleteTarget = ref<SecurityGroup | null>(null)

function askDelete(group: SecurityGroup) {
  deleteTarget.value = group
  deleteOpen.value = true
}

const deleteMutation = useMutation({
  mutationFn: (name: string) => deleteSecurityGroup(name),
  onSuccess: invalidateSecurityGroupQueries,
})

let deleteInFlight = false
async function confirmDelete() {
  const target = deleteTarget.value
  if (!target || deleteInFlight || deleteMutation.isPending.value) return
  deleteInFlight = true
  try {
    await deleteMutation.mutateAsync(target.name)
    deleteOpen.value = false
    deleteTarget.value = null
    pushToast('安全组已删除。', 'success')
  } catch (err) {
    toastError(err)
  } finally {
    deleteInFlight = false
  }
}
</script>

<template>
  <div class="page-container flex flex-col gap-6">
    <header class="flex flex-wrap items-end justify-between gap-4">
      <div class="min-w-0">
        <div class="eyebrow flex items-center gap-1.5">
          <ShieldCheck class="size-3.5" :stroke-width="1.8" aria-hidden="true" />
          我的资源
        </div>
        <h1 class="page-title mt-1.5">安全组</h1>
        <p class="page-description">管理你自己的安全组规则，变更会同步到引用该安全组的虚拟机。</p>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <Button
          variant="outline"
          size="sm"
          :disabled="isFetching"
          aria-label="刷新安全组列表"
          @click="refresh"
        >
          <RotateCw :class="isFetching ? 'animate-spin' : ''" />刷新
        </Button>
        <Button size="sm" @click="openCreate">
          <Plus />新建安全组
        </Button>
      </div>
    </header>

    <div v-if="isError" class="panel">
      <StatePanel
        type="error"
        title="无法加载安全组列表"
        :description="errorMessage"
        retry-label="重新加载"
        @retry="refresh"
      />
    </div>

    <ResourceListSkeleton v-else-if="isPending" label="正在加载安全组列表" />

    <template v-else-if="groups.length > 0">
      <section class="panel overflow-hidden" aria-label="安全组列表">
        <ResourceToolbar
          v-model:search="search"
          :result-count="filteredGroups.length"
          :total-count="groups.length"
          unit="个"
          search-placeholder="搜索名称、策略或规则"
          search-label="搜索安全组"
          :has-active-filters="hasActiveFilters"
          @clear="clearFilters"
        />
        <SecurityGroupTable
          v-if="filteredGroups.length > 0"
          :groups="filteredGroups"
          @edit="openEdit"
          @delete="askDelete"
        />
        <StatePanel
          v-else
          type="empty"
          compact
          title="没有匹配的安全组"
          :description="`当前搜索条件下没有结果（共 ${groups.length} 个安全组）。`"
        >
          <Button variant="outline" size="sm" class="mt-5" @click="clearFilters">清除搜索</Button>
        </StatePanel>
      </section>
    </template>

    <div v-else class="panel">
      <StatePanel
        type="empty"
        title="还没有安全组"
        description="新建安全组后，可以在创建或编辑虚拟机时选择它。"
      />
    </div>

    <SecurityGroupDialog
      v-model:open="dialogOpen"
      :group="dialogGroup"
      :busy="saveMutation.isPending.value"
      @submit="handleSave"
    />

    <ResourceConfirmDialog
      v-model:open="deleteOpen"
      title="删除安全组"
      :description="`确定删除安全组「${deleteTarget?.name ?? ''}」吗？若仍被任何虚拟机引用，服务端会拒绝删除。`"
      :busy="deleteMutation.isPending.value"
      @confirm="confirmDelete"
    />
  </div>
</template>
