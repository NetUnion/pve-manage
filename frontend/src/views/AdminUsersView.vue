<script setup lang="ts">
import { computed, ref } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { Users } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import AuditPageHeader from '@/components/admin-audit/AuditPageHeader.vue'
import AdminUsersTable from '@/components/admin-audit/AdminUsersTable.vue'
import StatePanel from '@/components/feedback/StatePanel.vue'
import ResourceListSkeleton from '@/components/resources/ResourceListSkeleton.vue'
import ResourceToolbar from '@/components/resources/ResourceToolbar.vue'
import { listAdminUsers } from '@/lib/api'
import { queryKeys } from '@/lib/query-client'
import type { UserRow } from '@/lib/types'

const { data, isPending, isFetching, isError, error, refetch } = useQuery({
  queryKey: queryKeys.adminUsers,
  queryFn: listAdminUsers,
})

const users = computed<UserRow[]>(() => data.value?.items ?? [])
const search = ref('')

const filteredUsers = computed<UserRow[]>(() => {
  const query = search.value.trim().toLowerCase()
  if (!query) return users.value
  return users.value.filter((user) => {
    const fields = [
      user.username,
      user.name ?? '',
      user.email ?? '',
      ...(user.groups ?? []),
      user.is_admin ? '管理员 admin' : '普通用户',
    ]
    return fields.some((field) => field.toLowerCase().includes(query))
  })
})

const hasActiveFilters = computed(() => search.value.trim() !== '')
const errorMessage = computed(() =>
  error.value instanceof Error && error.value.message
    ? error.value.message
    : '暂时无法读取用户列表，请稍后重试。',
)

function refresh() {
  void refetch().catch(() => undefined)
}

function clearFilters() {
  search.value = ''
}
</script>

<template>
  <div class="page-container flex flex-col gap-6">
    <AuditPageHeader
      :icon="Users"
      eyebrow="管理员 · 用户配额"
      title="用户与配额"
      description="查看用户所属的组、资源用量和配额。"
      refresh-label="刷新用户列表"
      :refreshing="isFetching"
      badge="只读审计"
      @refresh="refresh"
    />

    <div v-if="isError" class="panel">
      <StatePanel
        type="error"
        title="无法加载用户列表"
        :description="errorMessage"
        retry-label="重新加载"
        @retry="refresh"
      />
    </div>

    <ResourceListSkeleton v-else-if="isPending" label="正在加载用户列表" />

    <template v-else-if="users.length > 0">
      <section class="panel overflow-hidden" aria-label="用户列表">
        <ResourceToolbar
          v-model:search="search"
          :result-count="filteredUsers.length"
          :total-count="users.length"
          unit="位"
          search-placeholder="搜索用户名、姓名、邮箱或用户组"
          search-label="搜索用户"
          :has-active-filters="hasActiveFilters"
          @clear="clearFilters"
        />
        <AdminUsersTable v-if="filteredUsers.length > 0" :users="filteredUsers" />
        <StatePanel
          v-else
          type="empty"
          compact
          title="没有匹配的用户"
          :description="`当前搜索条件下没有结果（共 ${users.length} 位用户）。`"
        >
          <Button variant="outline" size="sm" class="mt-5" @click="clearFilters">清除搜索</Button>
        </StatePanel>
      </section>
    </template>

    <div v-else class="panel">
      <StatePanel type="empty" title="暂无用户数据" description="当前环境中还没有可显示的用户账号。" />
    </div>
  </div>
</template>
