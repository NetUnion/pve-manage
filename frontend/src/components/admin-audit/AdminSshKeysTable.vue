<script setup lang="ts">
import { Check, Copy } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { shortPublicKey } from '@/components/resources/presentation'
import { formatDateTime } from '@/lib/format'
import type { SSHKey } from '@/lib/types'

withDefaults(defineProps<{
  keys: SSHKey[]
  copiedKeyId?: number | null
}>(), {
  copiedKeyId: null,
})

const emit = defineEmits<{ copy: [key: SSHKey] }>()
</script>

<template>
  <div class="scrollbar-thin overflow-x-auto">
    <Table class="min-w-[880px] text-xs">
      <TableHeader class="bg-surface-subtle/60">
        <TableRow class="hover:bg-transparent">
          <TableHead class="w-[200px] px-4 py-2.5 text-[11px]">名称</TableHead>
          <TableHead class="w-[140px] px-4 py-2.5 text-[11px]">所有者</TableHead>
          <TableHead class="px-4 py-2.5 text-[11px]">公钥（缩略）</TableHead>
          <TableHead class="w-[132px] px-4 py-2.5 text-[11px]">更新时间</TableHead>
          <TableHead class="w-[136px] px-4 py-2.5 text-right text-[11px]">操作</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        <TableRow v-for="key in keys" :key="key.id" class="hover:bg-surface-hover">
          <TableCell class="px-4 py-3">
            <div class="font-medium text-foreground">{{ key.name }}</div>
            <div class="mt-0.5 font-mono text-[10px] text-muted-foreground">#{{ key.id }}</div>
          </TableCell>
          <TableCell class="px-4 py-3">
            <span class="font-mono text-[11px] text-foreground/90">{{ key.owner_username }}</span>
          </TableCell>
          <TableCell class="px-4 py-3">
            <span class="block max-w-[520px] break-all font-mono text-[11px] leading-4 text-muted-foreground">
              {{ shortPublicKey(key.public_key) }}
            </span>
          </TableCell>
          <TableCell class="px-4 py-3 text-[11px] text-muted-foreground" :title="key.updated_at">
            {{ formatDateTime(key.updated_at) }}
          </TableCell>
          <TableCell class="px-4 py-3">
            <div class="flex justify-end">
              <Button
                variant="outline"
                size="sm"
                class="h-7 px-2 text-[11px]"
                :aria-label="`复制 ${key.name} 的完整公钥`"
                @click="emit('copy', key)"
              >
                <Check v-if="copiedKeyId === key.id" /><Copy v-else />
                {{ copiedKeyId === key.id ? '已复制' : '复制公钥' }}
              </Button>
            </div>
          </TableCell>
        </TableRow>
      </TableBody>
    </Table>
  </div>
</template>
