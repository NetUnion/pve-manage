<script setup lang="ts">
import { ModalDialog } from '@/components/ui/dialog'
import { Button } from '@/components/ui/button'

withDefaults(defineProps<{
  title: string
  description: string
  confirmLabel?: string
  busy?: boolean
}>(), {
  confirmLabel: '删除',
  busy: false,
})

const emit = defineEmits<{ confirm: [] }>()
const open = defineModel<boolean>('open', { required: true })
</script>

<template>
  <ModalDialog
    v-model:open="open"
    :title="title"
    :description="description"
    :busy="busy"
  >
    <div class="flex items-start gap-3 rounded-lg border border-danger/20 bg-danger-surface/60 px-3.5 py-3 text-xs leading-5 text-danger">
      <p>此操作不可撤销，请确认后再继续。</p>
    </div>
    <template #footer>
      <Button variant="ghost" size="sm" :disabled="busy" @click="open = false">取消</Button>
      <Button variant="destructive" size="sm" :disabled="busy" @click="emit('confirm')">
        {{ busy ? '处理中…' : confirmLabel }}
      </Button>
    </template>
  </ModalDialog>
</template>
