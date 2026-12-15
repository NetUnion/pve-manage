<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { KeyRound } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import AuditPageHeader from '@/components/admin-audit/AuditPageHeader.vue'
import AdminSshKeysTable from '@/components/admin-audit/AdminSshKeysTable.vue'
import { writeClipboard } from '@/components/admin-audit/presentation'
import StatePanel from '@/components/feedback/StatePanel.vue'
import ResourceListSkeleton from '@/components/resources/ResourceListSkeleton.vue'
import ResourceToolbar from '@/components/resources/ResourceToolbar.vue'
import { shortPublicKey } from '@/components/resources/presentation'
import { pushToast } from '@/composables/useToast'
import { listAdminSSHKeys } from '@/lib/api'
import { queryKeys } from '@/lib/query-client'
import type { SSHKey } from '@/lib/types'

const { data, isPending, isFetching, isError, error, refetch } = useQuery({
  queryKey: queryKeys.adminSshKeys,
  queryFn: listAdminSSHKeys,
})

const keys = computed<SSHKey[]>(() => data.value?.items ?? [])
const search = ref('')
const copiedKeyId = ref<number | null>(null)
let copiedTimer: number | undefined

const filteredKeys = computed<SSHKey[]>(() => {
  const query = search.value.trim().toLowerCase()
  if (!query) return keys.value
  return keys.value.filter((key) => {
    const fields = [
      key.name,
      key.owner_username,
      String(key.id),
      shortPublicKey(key.public_key),
      key.public_key,
    ]
    return fields.some((field) => field.toLowerCase().includes(query))
  })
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

async function handleCopy(key: SSHKey) {
  const ok = await writeClipboard(key.public_key)
  if (!ok) {
    pushToast('复制失败，请检查浏览器剪贴板权限后重试。', 'error')
    return
  }
  pushToast(`已复制 ${key.name} 的完整公钥。`, 'success')
  copiedKeyId.value = key.id
  if (copiedTimer !== undefined) window.clearTimeout(copiedTimer)
  copiedTimer = window.setTimeout(() => {
    if (copiedKeyId.value === key.id) copiedKeyId.value = null
  }, 2_000)
}

onBeforeUnmount(() => {
  if (copiedTimer !== undefined) window.clearTimeout(copiedTimer)
})
</script>

<template>
  <div class="page-container flex flex-col gap-6">
    <AuditPageHeader
      :icon="KeyRound"
      eyebrow="管理员 · SSH Key 审计"
      title="全部 SSH Keys"
      description="只读审计全量 SSH Key 的所有者与缩略公钥；可复制完整公钥用于排障，不提供编辑或删除操作。"
      refresh-label="刷新 SSH Key 列表"
      :refreshing="isFetching"
      badge="只读审计"
      @refresh="refresh"
    />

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
      <section class="panel overflow-hidden" aria-label="全部 SSH Key 列表">
        <ResourceToolbar
          v-model:search="search"
          :result-count="filteredKeys.length"
          :total-count="keys.length"
          unit="条"
          search-placeholder="搜索名称、所有者或公钥"
          search-label="搜索 SSH Key"
          :has-active-filters="hasActiveFilters"
          @clear="clearFilters"
        />
        <AdminSshKeysTable
          v-if="filteredKeys.length > 0"
          :keys="filteredKeys"
          :copied-key-id="copiedKeyId"
          @copy="handleCopy"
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
      <StatePanel type="empty" title="暂无 SSH Key" description="当前环境中还没有可审计的 SSH Key 记录。" />
    </div>
  </div>
</template>
