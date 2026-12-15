<script setup lang="ts">
import { computed } from 'vue'
import { Skeleton } from '@/components/ui/skeleton'
import type { VM } from '@/lib/types'
import { powerFrom } from '@/lib/format'
import { isSharedVm } from './filters'

const props = withDefaults(defineProps<{
  vms: VM[]
  loading?: boolean
  currentUsername?: string
}>(), { loading: false, currentUsername: '' })

const items = computed(() => {
  const total = props.vms.length
  const running = props.vms.filter((vm) => powerFrom(vm) === 'running').length
  const notRunning = total - running
  const pendingSync = props.vms.filter((vm) => vm.sync_state !== 'synced').length
  const shared = props.vms.filter((vm) => isSharedVm(vm, props.currentUsername)).length
  return [
    { key: 'total', label: '全部资源', value: total, hint: '当前账号可见', dot: 'bg-muted-foreground/50' },
    { key: 'running', label: '运行中', value: running, hint: `其余 ${notRunning} 台未运行`, dot: 'bg-success' },
    { key: 'sync', label: '同步待处理', value: pendingSync, hint: '待同步 / 同步中 / 失败', dot: 'bg-warning' },
    { key: 'shared', label: '共享访问', value: shared, hint: '他人共享或已共享', dot: 'bg-primary' },
  ]
})
</script>

<template>
  <section
    aria-label="资源概览"
    :aria-busy="loading || undefined"
    class="grid grid-cols-2 gap-px overflow-hidden rounded-xl border border-border bg-border sm:grid-cols-4"
  >
    <div v-for="item in items" :key="item.key" class="min-w-0 bg-card px-4 py-3.5 sm:px-5 sm:py-4">
      <div class="flex items-center gap-1.5">
        <span :class="['size-1.5 shrink-0 rounded-full', item.dot]" aria-hidden="true" />
        <span class="truncate eyebrow text-[10px]">{{ item.label }}</span>
      </div>
      <template v-if="loading">
        <Skeleton class="mt-2.5 h-7 w-12" />
        <Skeleton class="mt-2 h-3 w-24" />
      </template>
      <template v-else>
        <div class="mt-1.5 flex items-baseline gap-1">
          <span class="text-[25px] font-semibold leading-none tracking-[-0.04em] tabular-nums text-foreground">{{ item.value }}</span>
          <span class="text-[11px] text-muted-foreground">台</span>
        </div>
        <p class="mt-2 truncate text-[11px] leading-4 text-muted-foreground" :title="item.hint">{{ item.hint }}</p>
      </template>
    </div>
  </section>
</template>
