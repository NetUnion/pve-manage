<script setup lang="ts">
import type { Component } from 'vue'
import { RotateCw } from '@lucide/vue'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'

withDefaults(defineProps<{
  icon: Component
  eyebrow?: string
  title: string
  description: string
  refreshLabel: string
  refreshing?: boolean
  badge?: string
}>(), {
  eyebrow: '管理员',
  refreshing: false,
  badge: '管理员视图',
})

const emit = defineEmits<{ refresh: [] }>()
</script>

<template>
  <header class="flex flex-wrap items-end justify-between gap-4">
    <div class="min-w-0">
      <div class="eyebrow flex items-center gap-1.5">
        <component :is="icon" class="size-3.5" :stroke-width="1.8" aria-hidden="true" />
        {{ eyebrow }}
      </div>
      <h1 class="page-title mt-1.5">{{ title }}</h1>
      <p class="page-description">{{ description }}</p>
    </div>
    <div class="flex flex-wrap items-center gap-2 pb-0.5">
      <Badge variant="outline" class="gap-1.5">
        <span class="size-1.5 rounded-full bg-primary" aria-hidden="true" />
        {{ badge }}
      </Badge>
      <slot name="actions" />
      <Button
        variant="outline"
        size="sm"
        :disabled="refreshing"
        :aria-label="refreshLabel"
        @click="emit('refresh')"
      >
        <RotateCw :class="refreshing ? 'animate-spin' : ''" />刷新
      </Button>
    </div>
  </header>
</template>
