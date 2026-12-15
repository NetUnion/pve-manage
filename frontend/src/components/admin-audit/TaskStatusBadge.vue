<script setup lang="ts">
import { computed } from 'vue'
import { Badge } from '@/components/ui/badge'
import { taskStatusLabel } from './presentation'

type BadgeVariant = 'secondary' | 'success' | 'warning' | 'danger' | 'info' | 'outline'

const props = defineProps<{ status: string }>()

const meta: Record<string, { variant: BadgeVariant; dot: string }> = {
  pending: { variant: 'warning', dot: 'bg-warning' },
  running: { variant: 'info', dot: 'bg-info animate-pulse' },
  done: { variant: 'success', dot: 'bg-success' },
  failed: { variant: 'danger', dot: 'bg-danger' },
  canceled: { variant: 'secondary', dot: 'bg-zinc-400' },
}

const presentation = computed(() =>
  meta[props.status] ?? { variant: 'secondary' as const, dot: 'bg-zinc-400' },
)
</script>

<template>
  <Badge :variant="presentation.variant" class="gap-1.5">
    <span :class="['size-1.5 rounded-full', presentation.dot]" aria-hidden="true" />{{ taskStatusLabel(status) }}
  </Badge>
</template>
