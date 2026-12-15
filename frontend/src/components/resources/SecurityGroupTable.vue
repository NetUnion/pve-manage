<script setup lang="ts">
import { Pencil, Trash2 } from '@lucide/vue'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { formatDateTime } from '@/lib/format'
import type { SecurityGroup } from '@/lib/types'
import { normalizePolicy } from './presentation'

defineProps<{ groups: SecurityGroup[] }>()
const emit = defineEmits<{
  edit: [group: SecurityGroup]
  delete: [group: SecurityGroup]
}>()
</script>

<template>
  <div class="scrollbar-thin overflow-x-auto">
    <Table class="stacked-table min-w-[780px]">
      <TableHeader class="bg-surface-subtle/60">
        <TableRow class="hover:bg-transparent">
          <TableHead class="px-4 text-[11px]">名称</TableHead>
          <TableHead class="px-4 text-[11px]">入站默认</TableHead>
          <TableHead class="px-4 text-[11px]">出站默认</TableHead>
          <TableHead class="px-4 text-[11px]">规则数</TableHead>
          <TableHead class="px-4 text-[11px]">更新时间</TableHead>
          <TableHead class="px-4 text-right text-[11px]">操作</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        <TableRow v-for="group in groups" :key="group.id" class="hover:bg-surface-hover">
          <TableCell data-label="名称" class="px-4 py-3">
            <span class="font-medium text-foreground">{{ group.name }}</span>
          </TableCell>
          <TableCell data-label="入站默认" class="px-4 py-3">
            <Badge :variant="normalizePolicy(group.policy_in) === 'drop' ? 'danger' : 'success'">
              {{ normalizePolicy(group.policy_in) }}
            </Badge>
          </TableCell>
          <TableCell data-label="出站默认" class="px-4 py-3">
            <Badge :variant="normalizePolicy(group.policy_out) === 'drop' ? 'danger' : 'success'">
              {{ normalizePolicy(group.policy_out) }}
            </Badge>
          </TableCell>
          <TableCell data-label="规则数" class="px-4 py-3 tabular-nums text-foreground">
            {{ group.rules?.length ?? 0 }}
          </TableCell>
          <TableCell data-label="更新时间" class="px-4 py-3 text-xs text-muted-foreground" :title="group.updated_at">
            {{ formatDateTime(group.updated_at) }}
          </TableCell>
          <TableCell data-label="操作" class="px-4 py-3">
            <div class="flex items-center justify-end gap-1">
              <Button variant="ghost" size="sm" @click="emit('edit', group)">
                <Pencil />编辑
              </Button>
              <Button
                variant="ghost"
                size="sm"
                class="text-danger hover:bg-danger-surface hover:text-danger"
                @click="emit('delete', group)"
              >
                <Trash2 />删除
              </Button>
            </div>
          </TableCell>
        </TableRow>
      </TableBody>
    </Table>
  </div>
</template>
