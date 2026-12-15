<script setup lang="ts">
import { Trash2 } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { formatDateTime } from '@/lib/format'
import type { SSHKey } from '@/lib/types'
import { shortPublicKey } from './presentation'

defineProps<{ keys: SSHKey[] }>()
const emit = defineEmits<{ delete: [key: SSHKey] }>()
</script>

<template>
  <div class="scrollbar-thin overflow-x-auto">
    <Table class="stacked-table min-w-[720px]">
      <TableHeader class="bg-surface-subtle/60">
        <TableRow class="hover:bg-transparent">
          <TableHead class="w-[200px] px-4 text-[11px]">名称</TableHead>
          <TableHead class="px-4 text-[11px]">公钥</TableHead>
          <TableHead class="w-[140px] px-4 text-[11px]">更新时间</TableHead>
          <TableHead class="w-[110px] px-4 text-right text-[11px]">操作</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        <TableRow v-for="key in keys" :key="key.id" class="hover:bg-surface-hover">
          <TableCell data-label="名称" class="px-4 py-3">
            <span class="font-medium text-foreground">{{ key.name }}</span>
          </TableCell>
          <TableCell data-label="公钥" class="max-w-[520px] px-4 py-3">
            <span class="block truncate font-mono text-[11px] text-muted-foreground" :title="key.public_key">
              {{ shortPublicKey(key.public_key) }}
            </span>
          </TableCell>
          <TableCell data-label="更新时间" class="px-4 py-3 text-xs text-muted-foreground" :title="key.updated_at">
            {{ formatDateTime(key.updated_at) }}
          </TableCell>
          <TableCell data-label="操作" class="px-4 py-3">
            <div class="flex justify-end">
              <Button
                variant="ghost"
                size="sm"
                class="text-danger hover:bg-danger-surface hover:text-danger"
                @click="emit('delete', key)"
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
