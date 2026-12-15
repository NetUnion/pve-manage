<script setup lang="ts">
import { computed } from 'vue'
import { Badge } from '@/components/ui/badge'

const props = withDefaults(defineProps<{
  state: string
  kind?: 'sync' | 'power' | 'task'
}>(), { kind: 'sync' })

const presentation = computed(() => {
  const states: Record<string, { label: string; variant: 'success' | 'warning' | 'danger' | 'info' | 'secondary'; dot: string }> = {
    synced: { label: '已同步', variant: 'success', dot: 'bg-success' },
    pending: { label: '待同步', variant: 'warning', dot: 'bg-warning' },
    syncing: { label: '同步中', variant: 'info', dot: 'bg-info animate-pulse' },
    failed: { label: '失败', variant: 'danger', dot: 'bg-danger' },
    running: { label: props.kind === 'task' ? '执行中' : '运行中', variant: props.kind === 'task' ? 'info' : 'success', dot: props.kind === 'task' ? 'bg-info animate-pulse' : 'bg-success' },
    stopped: { label: '已停止', variant: 'secondary', dot: 'bg-zinc-400' },
    paused: { label: '已暂停', variant: 'warning', dot: 'bg-warning' },
    unknown: { label: '未知', variant: 'secondary', dot: 'bg-zinc-400' },
    done: { label: '已完成', variant: 'success', dot: 'bg-success' },
    canceled: { label: '已取消', variant: 'secondary', dot: 'bg-zinc-400' },
    deleting: { label: '待删除', variant: 'warning', dot: 'bg-warning' },
    unmanaged: { label: '未托管', variant: 'secondary', dot: 'bg-zinc-400' },
  }
  return states[props.state] ?? { label: props.state, variant: 'secondary' as const, dot: 'bg-zinc-400' }
})
</script>

<template>
  <Badge :variant="presentation.variant" class="gap-1.5">
    <span :class="['size-1.5 rounded-full', presentation.dot]" aria-hidden="true" />{{ presentation.label }}
  </Badge>
</template>
