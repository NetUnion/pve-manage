<script setup lang="ts">
import { ref, watch } from 'vue'
import { Upload } from '@lucide/vue'
import { ModalDialog } from '@/components/ui/dialog'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { pushToast, toastError } from '@/composables/useToast'
import type { SSHKeyInput } from '@/lib/types'

const props = withDefaults(defineProps<{ busy?: boolean }>(), { busy: false })
const emit = defineEmits<{ submit: [input: SSHKeyInput] }>()
const open = defineModel<boolean>('open', { required: true })

const name = ref('')
const publicKey = ref('')
const dragging = ref(false)
const fileInput = ref<HTMLInputElement | null>(null)

watch(open, (isOpen) => {
  if (!isOpen) return
  name.value = ''
  publicKey.value = ''
  dragging.value = false
  if (fileInput.value) fileInput.value.value = ''
})

function browseFile() {
  if (props.busy) return
  fileInput.value?.click()
}

function isKeyFile(file: File): boolean {
  const lower = file.name.toLowerCase()
  return lower.endsWith('.pub') || lower.endsWith('.txt') || file.type === 'text/plain'
}

async function readFile(file: File | null | undefined) {
  if (!file || props.busy) return
  if (!isKeyFile(file)) {
    pushToast('只支持文本或 .pub 文件。', 'error')
    if (fileInput.value) fileInput.value.value = ''
    return
  }
  try {
    const content = (await file.text()).trim()
    if (!content) {
      pushToast('文件为空，未填充。', 'error')
      return
    }
    publicKey.value = content
    if (!name.value.trim()) {
      name.value = file.name.replace(/\.(pub|txt)$/i, '')
    }
    pushToast(`已读取 ${file.name}`, 'success')
  } catch (error) {
    toastError(error, '读取公钥文件失败。')
  } finally {
    if (fileInput.value) fileInput.value.value = ''
  }
}

function onFileChange(event: Event) {
  const input = event.target as HTMLInputElement
  void readFile(input.files?.[0])
}

function onDrop(event: DragEvent) {
  dragging.value = false
  void readFile(event.dataTransfer?.files?.[0])
}

function onDragLeave(event: DragEvent) {
  const current = event.currentTarget as HTMLElement | null
  const related = event.relatedTarget as Node | null
  if (!current || (related && current.contains(related))) return
  dragging.value = false
}

function submit() {
  if (props.busy) return
  const trimmedName = name.value.trim()
  const trimmedKey = publicKey.value.trim()
  if (!trimmedName) {
    pushToast('请输入 SSH Key 名称。', 'error')
    return
  }
  if (!trimmedKey) {
    pushToast('请粘贴或上传 SSH 公钥。', 'error')
    return
  }
  emit('submit', { name: trimmedName, public_key: trimmedKey })
}
</script>

<template>
  <ModalDialog
    v-model:open="open"
    title="新增 SSH Key"
    description="保存公钥后，创建或编辑虚拟机时可以直接选择它。"
    :busy="busy"
  >
    <form id="ssh-key-form" class="space-y-4" @submit.prevent="submit">
      <label class="block space-y-1.5 text-xs font-medium text-foreground">
        <span>名称</span>
        <Input
          v-model="name"
          :disabled="busy"
          placeholder="例如 laptop-ed25519"
          autocomplete="off"
          aria-label="SSH Key 名称"
        />
      </label>

      <div class="block space-y-1.5 text-xs font-medium text-foreground">
        <label for="ssh-key-public-key">公钥</label>
        <div
          :class="[
            'rounded-lg border bg-card p-2 transition-colors',
            dragging ? 'border-primary ring-2 ring-ring/20' : 'border-border',
          ]"
          @dragenter.prevent="dragging = true"
          @dragover.prevent="dragging = true"
          @dragleave="onDragLeave"
          @drop.prevent="onDrop"
        >
          <textarea
            id="ssh-key-public-key"
            v-model="publicKey"
            rows="4"
            :disabled="busy"
            spellcheck="false"
            autocomplete="off"
            placeholder="粘贴 ssh-ed25519 / ssh-rsa 公钥，或拖入 .pub 文件"
            aria-label="SSH 公钥"
            class="block min-h-[96px] w-full resize-y rounded-md border border-input bg-card px-3 py-2 font-mono text-xs text-foreground shadow-xs transition-colors placeholder:text-muted-foreground focus-visible:border-ring focus-visible:ring-2 focus-visible:ring-ring/15 focus-visible:outline-none disabled:cursor-not-allowed disabled:opacity-50"
          />
          <div class="mt-2 flex flex-wrap items-center justify-between gap-2">
            <span class="text-[11px] font-normal text-muted-foreground">支持直接粘贴、拖入或选择文本 / .pub 文件。</span>
            <Button type="button" variant="outline" size="sm" :disabled="busy" @click="browseFile">
              <Upload />选择文本 / .pub 文件
            </Button>
          </div>
          <input
            ref="fileInput"
            type="file"
            class="hidden"
            accept=".pub,.txt,text/plain"
            aria-hidden="true"
            tabindex="-1"
            @change="onFileChange"
          />
        </div>
      </div>
    </form>

    <template #footer>
      <Button type="button" variant="ghost" size="sm" :disabled="busy" @click="open = false">取消</Button>
      <Button type="submit" form="ssh-key-form" size="sm" :disabled="busy">
        {{ busy ? '保存中…' : '保存' }}
      </Button>
    </template>
  </ModalDialog>
</template>
