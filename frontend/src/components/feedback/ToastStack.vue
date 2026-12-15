<script setup lang="ts">
import { AlertCircle, CheckCircle2, Info, X } from '@lucide/vue'
import { useToasts } from '@/composables/useToast'

const { messages, dismiss } = useToasts()
</script>

<template>
  <div class="pointer-events-none fixed inset-x-4 top-4 z-[100] flex flex-col items-end gap-2 sm:left-auto sm:w-[380px]" aria-live="polite" aria-atomic="false">
    <div
      v-for="message in messages"
      :key="message.id"
      :class="['pointer-events-auto flex w-full items-start gap-3 rounded-lg border bg-popover p-3.5 text-sm text-popover-foreground shadow-lg', message.kind === 'error' ? 'border-danger/30' : message.kind === 'success' ? 'border-success/30' : 'border-border']"
      :role="message.kind === 'error' ? 'alert' : 'status'"
    >
      <AlertCircle v-if="message.kind === 'error'" class="mt-0.5 size-4 shrink-0 text-danger" />
      <CheckCircle2 v-else-if="message.kind === 'success'" class="mt-0.5 size-4 shrink-0 text-success" />
      <Info v-else class="mt-0.5 size-4 shrink-0 text-info" />
      <p class="min-w-0 flex-1 break-words text-xs leading-5">{{ message.message }}</p>
      <button type="button" class="rounded p-0.5 text-muted-foreground hover:bg-muted hover:text-foreground" aria-label="关闭提示" @click="dismiss(message.id)"><X class="size-3.5" /></button>
    </div>
  </div>
</template>
