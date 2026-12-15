<script setup lang="ts">
import { Badge } from '@/components/ui/badge'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import type { UserRow } from '@/lib/types'
import QuotaUsageList from './QuotaUsageList.vue'

defineProps<{ users: UserRow[] }>()
</script>

<template>
  <div class="scrollbar-thin overflow-x-auto">
    <Table class="stacked-table min-w-[1040px] text-xs">
      <TableHeader class="bg-surface-subtle/60">
        <TableRow class="hover:bg-transparent">
          <TableHead class="w-[280px] px-4 py-2.5 text-[11px]">用户</TableHead>
          <TableHead class="w-[210px] px-4 py-2.5 text-[11px]">邮箱</TableHead>
          <TableHead class="px-4 py-2.5 text-[11px]">配额与用量</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        <TableRow v-for="user in users" :key="user.username" class="hover:bg-surface-hover">
          <TableCell data-label="用户" class="px-4 py-3 align-top">
            <div class="flex flex-col gap-1">
              <div class="flex flex-wrap items-center gap-2">
                <span class="font-medium text-foreground">{{ user.username }}</span>
                <Badge :variant="user.is_admin ? 'default' : 'outline'">
                  {{ user.is_admin ? '管理员' : '普通用户' }}
                </Badge>
              </div>
              <span class="text-[11px] text-muted-foreground">
                <span class="sr-only">姓名：</span>{{ user.name || '—' }}
              </span>
              <div class="flex flex-wrap gap-1">
                <Badge v-for="group in user.groups ?? []" :key="group" variant="secondary">{{ group }}</Badge>
                <span v-if="(user.groups ?? []).length === 0" class="text-[11px] text-muted-foreground">无用户组</span>
              </div>
            </div>
          </TableCell>
          <TableCell data-label="邮箱" class="px-4 py-3 align-top">
            <span class="break-all text-[11px] text-foreground/90">{{ user.email || '—' }}</span>
          </TableCell>
          <TableCell data-label="配额与用量" class="px-4 py-3 align-top">
            <QuotaUsageList :quota="user.quota" :usage="user.usage" />
          </TableCell>
        </TableRow>
      </TableBody>
    </Table>
  </div>
</template>
