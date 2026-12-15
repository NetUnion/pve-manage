<script setup lang="ts">
import { Badge } from '@/components/ui/badge'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { formatDateTime } from '@/lib/format'
import type { Template } from '@/lib/types'
import { templateClusterLabel } from './presentation'

defineProps<{ templates: Template[] }>()
</script>

<template>
  <div class="scrollbar-thin overflow-x-auto">
    <Table class="stacked-table min-w-[880px]">
      <TableHeader class="bg-surface-subtle/60">
        <TableRow class="hover:bg-transparent">
          <TableHead class="w-[150px] px-4 text-[11px]">集群</TableHead>
          <TableHead class="w-[76px] px-4 text-[11px]">VMID</TableHead>
          <TableHead class="w-[220px] px-4 text-[11px]">名称</TableHead>
          <TableHead class="px-4 text-[11px]">描述</TableHead>
          <TableHead class="w-[120px] px-4 text-[11px]">OS</TableHead>
          <TableHead class="w-[140px] px-4 text-[11px]">最近上报</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        <TableRow v-for="tpl in templates" :key="tpl.id" class="hover:bg-surface-hover">
          <TableCell data-label="集群" class="px-4 py-3">
            <span class="block truncate text-xs font-medium text-foreground" :title="tpl.cluster_key">
              {{ templateClusterLabel(tpl.cluster_key) }}
            </span>
            <span
              v-if="templateClusterLabel(tpl.cluster_key) !== tpl.cluster_key"
              class="mt-0.5 block truncate font-mono text-[10px] text-muted-foreground"
            >
              {{ tpl.cluster_key }}
            </span>
          </TableCell>
          <TableCell data-label="VMID" class="px-4 py-3 font-mono text-xs tabular-nums text-foreground">
            {{ tpl.template_vmid }}
          </TableCell>
          <TableCell data-label="名称" class="px-4 py-3">
            <span class="block truncate text-xs font-medium text-foreground" :title="tpl.name">{{ tpl.name }}</span>
          </TableCell>
          <TableCell data-label="描述" class="max-w-[320px] px-4 py-3">
            <span
              v-if="tpl.description"
              class="block truncate text-xs text-muted-foreground"
              :title="tpl.description"
            >
              {{ tpl.description }}
            </span>
            <span v-else class="text-xs text-muted-foreground">—</span>
          </TableCell>
          <TableCell data-label="OS" class="px-4 py-3">
            <Badge v-if="tpl.os_type" variant="outline">{{ tpl.os_type }}</Badge>
            <span v-else class="text-xs text-muted-foreground">—</span>
          </TableCell>
          <TableCell data-label="最近上报" class="px-4 py-3 text-xs text-muted-foreground" :title="tpl.last_seen_at">
            {{ formatDateTime(tpl.last_seen_at) }}
          </TableCell>
        </TableRow>
      </TableBody>
    </Table>
  </div>
</template>
