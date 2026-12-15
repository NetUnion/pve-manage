<script setup lang="ts">
import { cn } from '@/lib/utils'
const props = withDefaults(defineProps<{
  variant?: 'default' | 'secondary' | 'success' | 'warning' | 'danger' | 'info' | 'outline'
  class?: string
}>(), { variant: 'default' })
const variants = {
  default: 'bg-primary/10 text-blue-700 dark:text-blue-300 border-primary/15',
  secondary: 'bg-secondary text-secondary-foreground border-border',
  success: 'bg-success-surface text-success border-success/15',
  warning: 'bg-warning-surface text-warning border-warning/15',
  danger: 'bg-danger-surface text-danger border-danger/15',
  info: 'bg-info-surface text-info border-info/15',
  outline: 'bg-card text-muted-foreground border-border',
}
</script>

<template>
  <span :class="cn('inline-flex items-center gap-1.5 rounded-full border px-2 py-0.5 text-[11px] font-medium leading-4 whitespace-nowrap', variants[props.variant], props.class)">
    <slot />
  </span>
</template>
