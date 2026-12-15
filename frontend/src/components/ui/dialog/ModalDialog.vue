<script setup lang="ts">
import { X } from '@lucide/vue'
import { Button } from '@/components/ui/button'

withDefaults(defineProps<{
  title: string
  description?: string
  wide?: boolean
  busy?: boolean
}>(), { wide: false, busy: false })
const open = defineModel<boolean>('open', { required: true })
</script>

<template>
  <Teleport to="body">
    <div v-if="open" class="fixed inset-0 z-50 flex items-center justify-center bg-black/45 p-4 backdrop-blur-[2px]" @mousedown.self="!busy && (open = false)">
      <section :class="['flex max-h-[92dvh] w-full flex-col overflow-hidden rounded-xl border border-border bg-popover text-popover-foreground shadow-2xl', wide ? 'max-w-4xl' : 'max-w-lg']" role="dialog" aria-modal="true" :aria-label="title">
        <header class="flex items-start gap-4 border-b border-border px-5 py-4">
          <div class="min-w-0 flex-1"><h2 class="text-base font-semibold tracking-[-0.02em]">{{ title }}</h2><p v-if="description" class="mt-1 text-xs leading-5 text-muted-foreground">{{ description }}</p></div>
          <Button variant="ghost" size="icon-sm" aria-label="关闭对话框" :disabled="busy" @click="open = false"><X /></Button>
        </header>
        <div class="min-h-0 overflow-y-auto overscroll-contain px-4 py-4 sm:px-5 sm:py-5"><slot /></div>
        <footer v-if="$slots.footer" class="flex flex-wrap items-center justify-end gap-2 border-t border-border px-5 py-4"><slot name="footer" /></footer>
      </section>
    </div>
  </Teleport>
</template>
