import { readonly, ref } from 'vue'

export interface ToastMessage {
  id: number
  kind: 'success' | 'error' | 'info'
  message: string
}

const messages = ref<ToastMessage[]>([])
let nextId = 1
const timers = new Map<number, number>()

export function dismissToast(id: number) {
  messages.value = messages.value.filter((message) => message.id !== id)
  const timer = timers.get(id)
  if (timer !== undefined) window.clearTimeout(timer)
  timers.delete(id)
}

export function pushToast(message: string, kind: ToastMessage['kind'] = 'info') {
  const id = nextId++
  messages.value = [...messages.value.slice(-3), { id, kind, message }]
  timers.set(id, window.setTimeout(() => dismissToast(id), kind === 'error' ? 8_000 : 4_000))
  return id
}

export function toastError(error: unknown, fallback = '操作失败，请稍后重试。') {
  return pushToast(error instanceof Error && error.message ? error.message : fallback, 'error')
}

export function useToasts() {
  return { messages: readonly(messages), dismiss: dismissToast }
}
