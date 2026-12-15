<script setup lang="ts">
import { computed, ref } from 'vue'
import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import { KeyRound, Plus, RotateCw } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import StatePanel from '@/components/feedback/StatePanel.vue'
import ResourceConfirmDialog from '@/components/resources/ResourceConfirmDialog.vue'
import ResourceListSkeleton from '@/components/resources/ResourceListSkeleton.vue'
import ResourceToolbar from '@/components/resources/ResourceToolbar.vue'
import SSHKeyCreateDialog from '@/components/resources/SSHKeyCreateDialog.vue'
import SSHKeyTable from '@/components/resources/SSHKeyTable.vue'
import { pushToast, toastError } from '@/composables/useToast'
import { createSSHKey, deleteSSHKey, listSSHKeys } from '@/lib/api'
import { queryKeys } from '@/lib/query-client'
import type { SSHKey, SSHKeyInput } from '@/lib/types'

const queryClient = useQueryClient()

const { data, isPending, isFetching, isError, error, refetch } = useQuery({
  queryKey: queryKeys.sshKeys,
  queryFn: listSSHKeys,
})

const keys = computed<SSHKey[]>(() => data.value?.items ?? [])
const search = ref('')

const filteredKeys = computed<SSHKey[]>(() => {
  const query = search.value.trim().toLowerCase()
  if (!query) return keys.value
  return keys.value.filter((key) =>
    [key.name, key.public_key, String(key.id)].some((field) => field.toLowerCase().includes(query)),
  )
})

const hasActiveFilters = computed(() => search.value.trim() !== '')
const errorMessage = computed(() =>
  error.value instanceof Error && error.value.message
    ? error.value.message
    : '暂时无法读取 SSH Key 列表，请稍后重试。',
)

function refresh() {
  void refetch().catch(() => undefined)
}

function clearFilters() {
  search.value = ''
}

const createOpen = ref(false)

async function invalidateSSHKeyQueries() {
  await Promise.all([
    queryClient.invalidateQueries({ queryKey: queryKeys.sshKeys }),
    queryClient.invalidateQueries({ queryKey: queryKeys.adminSshKeys }),
  ])
}

const createMutation = useMutation({
  mutationFn: (input: SSHKeyInput) => createSSHKey(input),
  onSuccess: invalidateSSHKeyQueries,
})

let createInFlight = false
async function handleCreate(input: SSHKeyInput) {
  if (createInFlight || createMutation.isPending.value) return
  createInFlight = true
  try {
    await createMutation.mutateAsync(input)
    createOpen.value = false
    pushToast('SSH Key 已创建。', 'success')
  } catch (err) {
    toastError(err)
  } finally {
    createInFlight = false
  }
}

const deleteOpen = ref(false)
const deleteTarget = ref<SSHKey | null>(null)

function askDelete(key: SSHKey) {
  deleteTarget.value = key
  deleteOpen.value = true
}

const deleteMutation = useMutation({
  mutationFn: (id: number) => deleteSSHKey(id),
  onSuccess: invalidateSSHKeyQueries,
})

let deleteInFlight = false
async function confirmDelete() {
  const target = deleteTarget.value
  if (!target || deleteInFlight || deleteMutation.isPending.value) return
  deleteInFlight = true
  try {
    await deleteMutation.mutateAsync(target.id)
    deleteOpen.value = false
    deleteTarget.value = null
    pushToast('SSH Key 已删除。', 'success')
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
          <KeyRound class="size-3.5" :stroke-width="1.8" aria-hidden="true" />
          我的资源
        </div>
        <h1 class="page-title mt-1.5">SSH Keys</h1>
        <p class="page-description">保存常用 SSH 公钥，创建虚拟机时直接选择。</p>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <Button
          variant="outline"
          size="sm"
          :disabled="isFetching"
          aria-label="刷新 SSH Key 列表"
          @click="refresh"
        >
          <RotateCw :class="isFetching ? 'animate-spin' : ''" />刷新
        </Button>
        <Button size="sm" @click="createOpen = true">
          <Plus />新增 SSH Key
        </Button>
      </div>
    </header>

    <div v-if="isError" class="panel">
      <StatePanel
        type="error"
        title="无法加载 SSH Key 列表"
        :description="errorMessage"
        retry-label="重新加载"
        @retry="refresh"
      />
    </div>

    <ResourceListSkeleton v-else-if="isPending" label="正在加载 SSH Key 列表" />

    <template v-else-if="keys.length > 0">
      <section class="panel overflow-hidden" aria-label="SSH Key 列表">
        <ResourceToolbar
          v-model:search="search"
          :result-count="filteredKeys.length"
          :total-count="keys.length"
          unit="条"
          search-placeholder="搜索名称或公钥"
          search-label="搜索 SSH Key"
          :has-active-filters="hasActiveFilters"
          @clear="clearFilters"
        />
        <SSHKeyTable
          v-if="filteredKeys.length > 0"
          :keys="filteredKeys"
          @delete="askDelete"
        />
        <StatePanel
          v-else
          type="empty"
          compact
          title="没有匹配的 SSH Key"
          :description="`当前搜索条件下没有结果（共 ${keys.length} 条 SSH Key）。`"
        >
          <Button variant="outline" size="sm" class="mt-5" @click="clearFilters">清除搜索</Button>
        </StatePanel>
      </section>
    </template>

    <div v-else class="panel">
      <StatePanel
        type="empty"
        title="还没有 SSH Key"
        description="新增一条公钥后，即可在创建或编辑虚拟机时选择。"
      />
    </div>

    <SSHKeyCreateDialog
      v-model:open="createOpen"
      :busy="createMutation.isPending.value"
      @submit="handleCreate"
    />

    <ResourceConfirmDialog
      v-model:open="deleteOpen"
      title="删除 SSH Key"
      :description="`确定删除 SSH Key「${deleteTarget?.name ?? ''}」吗？删除后将无法恢复。`"
      :busy="deleteMutation.isPending.value"
      @confirm="confirmDelete"
    />
  </div>
</template>
