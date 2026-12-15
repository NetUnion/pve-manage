<script setup lang="ts">
defineProps<{
  label: string
  mono?: boolean
}>()
</script>

<template>
  <div class="grid grid-cols-[96px_minmax(0,1fr)] items-start gap-3 border-b border-border py-2.5 last:border-b-0 sm:grid-cols-[108px_minmax(0,1fr)]">
    <dt class="text-xs leading-5 text-muted-foreground">{{ label }}</dt>
    <dd :class="['min-w-0 text-xs leading-5 text-foreground [overflow-wrap:anywhere]', mono ? 'font-mono text-[11.5px]' : '']">
      <slot />
    </dd>
  </div>
</template>
