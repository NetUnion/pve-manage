<script setup lang="ts">
import { computed } from 'vue'
import type { Quota, Usage } from '@/lib/types'

interface QuotaItem {
  key: string
  label: string
  used?: number
  limit?: number
  unit: string
}

const props = defineProps<{
  quota?: Quota
  usage?: Usage
}>()

const items = computed<QuotaItem[]>(() => [
  { key: 'number', label: 'VM 数量', used: props.usage?.count, limit: props.quota?.number, unit: '台' },
  { key: 'cpu', label: 'CPU', used: props.usage?.cpu, limit: props.quota?.cpu, unit: '核' },
  { key: 'memory', label: '内存', used: props.usage?.memory, limit: props.quota?.memory, unit: 'GB' },
  { key: 'storage', label: '存储', used: props.usage?.storage, limit: props.quota?.storage, unit: 'GB' },
  { key: 'security_group', label: '安全组', used: props.usage?.security_group, limit: props.quota?.security_group, unit: '个' },
])

function valueText(value?: number): string {
  return typeof value === 'number' && Number.isFinite(value) ? value.toLocaleString('zh-CN') : '—'
}

function isOver(item: QuotaItem): boolean {
  return typeof item.used === 'number'
    && typeof item.limit === 'number'
    && Number.isFinite(item.used)
    && Number.isFinite(item.limit)
    && item.used > item.limit
}
</script>

<template>
  <div class="min-w-[380px]" aria-label="配额与用量">
    <div class="mb-1.5 text-[10px] text-muted-foreground">用量 / 配额</div>
    <dl class="m-0 grid grid-cols-1 gap-x-4 gap-y-1.5 sm:grid-cols-2 xl:grid-cols-3">
      <div
        v-for="item in items"
        :key="item.key"
        class="flex items-baseline gap-1.5"
        :title="isOver(item) ? '用量超过配额' : undefined"
      >
        <dt class="w-[56px] shrink-0 whitespace-nowrap text-[11px] text-muted-foreground">{{ item.label }}</dt>
        <dd
          :class="[
            'm-0 whitespace-nowrap font-mono text-[11px] tabular-nums',
            isOver(item) ? 'font-semibold text-danger' : 'text-foreground',
          ]"
        >
          {{ valueText(item.used) }} / {{ valueText(item.limit) }}
          <span class="font-sans text-[10px] text-muted-foreground">{{ item.unit }}</span>
          <span v-if="isOver(item)" class="ml-1 font-sans text-[10px] text-danger">超限</span>
        </dd>
      </div>
    </dl>
  </div>
</template>
