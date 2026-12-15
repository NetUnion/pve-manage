<script setup lang="ts">
import { computed, ref } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { ShieldCheck } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import AuditPageHeader from '@/components/admin-audit/AuditPageHeader.vue'
import AdminSecurityGroupsTable from '@/components/admin-audit/AdminSecurityGroupsTable.vue'
import { formatRulePorts } from '@/components/admin-audit/presentation'
import StatePanel from '@/components/feedback/StatePanel.vue'
import ResourceListSkeleton from '@/components/resources/ResourceListSkeleton.vue'
import ResourceToolbar from '@/components/resources/ResourceToolbar.vue'
import { normalizePolicy } from '@/components/resources/presentation'
import { listAdminSecurityGroups } from '@/lib/api'
import { queryKeys } from '@/lib/query-client'
import type { SecurityGroup } from '@/lib/types'

const { data, isPending, isFetching, isError, error, refetch } = useQuery({
  queryKey: queryKeys.adminSecurityGroups,
  queryFn: listAdminSecurityGroups,
})

const groups = computed<SecurityGroup[]>(() => data.value?.items ?? [])
const search = ref('')

const filteredGroups = computed<SecurityGroup[]>(() => {
  const query = search.value.trim().toLowerCase()
  if (!query) return groups.value
  return groups.value.filter((group) => {
    const ruleFields = (group.rules ?? []).flatMap((rule) => [
      rule.direction,
      rule.action,
      rule.ethertype,
      rule.protocol,
      rule.cidr,
      rule.port_start == null ? '' : String(rule.port_start),
      rule.port_end == null ? '' : String(rule.port_end),
      formatRulePorts(rule),
    ])
    const fields = [
      group.name,
      group.owner_username,
      String(group.id),
      normalizePolicy(group.policy_in),
      normalizePolicy(group.policy_out),
      ...ruleFields,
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
</script>

<template>
  <div class="page-container flex flex-col gap-6">
    <AuditPageHeader
      :icon="ShieldCheck"
      eyebrow="管理员 · 安全组审计"
      title="全部安全组"
      description="只读审计全量安全组的所有者、默认出入站策略与规则明细，不提供编辑或删除操作。"
      refresh-label="刷新安全组列表"
      :refreshing="isFetching"
      badge="只读审计"
      @refresh="refresh"
    />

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
      <section class="panel overflow-hidden" aria-label="全部安全组列表">
        <ResourceToolbar
          v-model:search="search"
          :result-count="filteredGroups.length"
          :total-count="groups.length"
          unit="个"
          search-placeholder="搜索名称、所有者、策略或规则"
          search-label="搜索安全组"
          :has-active-filters="hasActiveFilters"
          @clear="clearFilters"
        />
        <AdminSecurityGroupsTable v-if="filteredGroups.length > 0" :groups="filteredGroups" />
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
      <StatePanel type="empty" title="暂无安全组" description="当前环境中还没有可审计的安全组记录。" />
    </div>
  </div>
</template>
