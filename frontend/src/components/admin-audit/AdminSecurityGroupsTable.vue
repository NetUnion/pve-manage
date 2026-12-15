<script setup lang="ts">
import { Badge } from '@/components/ui/badge'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { normalizePolicy } from '@/components/resources/presentation'
import { formatDateTime } from '@/lib/format'
import type { SecurityGroup } from '@/lib/types'
import { formatRulePorts } from './presentation'

defineProps<{ groups: SecurityGroup[] }>()
</script>

<template>
  <div class="scrollbar-thin overflow-x-auto">
    <Table class="min-w-[1080px] text-xs">
      <TableHeader class="bg-surface-subtle/60">
        <TableRow class="hover:bg-transparent">
          <TableHead class="w-[190px] px-4 py-2.5 text-[11px]">安全组</TableHead>
          <TableHead class="w-[120px] px-4 py-2.5 text-[11px]">所有者</TableHead>
          <TableHead class="w-[84px] px-4 py-2.5 text-[11px]">入站默认</TableHead>
          <TableHead class="w-[84px] px-4 py-2.5 text-[11px]">出站默认</TableHead>
          <TableHead class="px-4 py-2.5 text-[11px]">规则</TableHead>
          <TableHead class="w-[132px] px-4 py-2.5 text-[11px]">更新时间</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        <TableRow v-for="group in groups" :key="group.id" class="align-top hover:bg-surface-hover">
          <TableCell class="px-4 py-3">
            <div class="font-medium text-foreground">{{ group.name }}</div>
            <div class="mt-0.5 font-mono text-[10px] text-muted-foreground">#{{ group.id }}</div>
          </TableCell>
          <TableCell class="px-4 py-3">
            <span class="font-mono text-[11px] text-foreground/90">{{ group.owner_username }}</span>
          </TableCell>
          <TableCell class="px-4 py-3">
            <Badge :variant="normalizePolicy(group.policy_in) === 'drop' ? 'danger' : 'success'">
              {{ normalizePolicy(group.policy_in) }}
            </Badge>
          </TableCell>
          <TableCell class="px-4 py-3">
            <Badge :variant="normalizePolicy(group.policy_out) === 'drop' ? 'danger' : 'success'">
              {{ normalizePolicy(group.policy_out) }}
            </Badge>
          </TableCell>
          <TableCell class="px-4 py-3">
            <div class="space-y-1.5">
              <div class="text-[11px] text-muted-foreground">{{ (group.rules ?? []).length }} 条规则</div>
              <ul v-if="(group.rules ?? []).length > 0" class="m-0 flex list-none flex-col gap-1 p-0">
                <li
                  v-for="(rule, index) in group.rules ?? []"
                  :key="index"
                  class="flex flex-wrap items-center gap-x-1.5 gap-y-0.5 rounded border border-border/70 bg-surface-subtle/50 px-2 py-1 font-mono text-[11px]"
                >
                  <span class="rounded bg-secondary px-1 text-[10px] text-secondary-foreground">
                    {{ rule.direction === 'in' ? '入站' : '出站' }}
                  </span>
                  <span :class="rule.action === 'drop' ? 'font-medium text-danger' : 'font-medium text-success'">
                    {{ rule.action }}
                  </span>
                  <span class="text-muted-foreground">{{ rule.ethertype }}</span>
                  <span class="text-muted-foreground">{{ rule.protocol }}</span>
                  <span class="text-foreground/90">{{ rule.cidr || '—' }}</span>
                  <span class="text-muted-foreground">{{ formatRulePorts(rule) }}</span>
                </li>
              </ul>
              <span v-else class="text-[11px] text-muted-foreground">无规则（仅应用默认策略）</span>
            </div>
          </TableCell>
          <TableCell class="px-4 py-3 text-[11px] text-muted-foreground" :title="group.updated_at">
            {{ formatDateTime(group.updated_at) }}
          </TableCell>
        </TableRow>
      </TableBody>
    </Table>
  </div>
</template>
