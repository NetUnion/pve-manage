<script setup lang="ts">
import { AlertCircle, Inbox, RotateCw } from '@lucide/vue'
import { Button } from '@/components/ui/button'

withDefaults(defineProps<{
  type: 'empty' | 'error'
  title: string
  description: string
  compact?: boolean
  retryLabel?: string
}>(), { compact: false, retryLabel: '重新加载' })

const emit = defineEmits<{ retry: [] }>()
</script>

<template>
  <div
    :class="['flex flex-col items-center justify-center px-6 text-center', compact ? 'min-h-52 py-8' : 'min-h-80 py-14']"
    :role="type === 'error' ? 'alert' : 'status'"
  >
    <div :class="['mb-4 flex size-11 items-center justify-center rounded-xl border', type === 'error' ? 'border-danger/15 bg-danger-surface text-danger' : 'border-border bg-surface-subtle text-muted-foreground']">
      <AlertCircle v-if="type === 'error'" class="size-5" :stroke-width="1.7" />
      <Inbox v-else class="size-5" :stroke-width="1.7" />
    </div>
    <h2 class="text-sm font-semibold tracking-[-0.01em] text-foreground">{{ title }}</h2>
    <p class="mt-1.5 max-w-md text-xs leading-5 text-muted-foreground">{{ description }}</p>
    <Button v-if="type === 'error'" variant="outline" size="sm" class="mt-5" @click="emit('retry')">
      <RotateCw />{{ retryLabel }}
    </Button>
    <slot />
  </div>
</template>
