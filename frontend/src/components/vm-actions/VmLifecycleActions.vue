<script setup lang="ts">
import { computed, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { RotateCw } from '@lucide/vue'
import { Button, buttonVariants } from '@/components/ui/button'
import {
  ApiError,
  deleteNowVM,
  deleteVM,
  restoreVM,
  setVMPower,
} from '@/lib/api'
import { invalidateVmQueries } from '@/lib/query-client'
import { useSession } from '@/composables/useSession'
import { pushToast, toastError } from '@/composables/useToast'
import type { PowerAction, VM } from '@/lib/types'

const props = withDefaults(defineProps<{
  vm: VM
  adminScope?: boolean
  showDetail?: boolean
}>(), { adminScope: false, showDetail: true })

const emit = defineEmits<{
  changed: []
  edit: [vm: VM]
  adopt: [vm: VM]
  adminIp: [vm: VM]
  quota: [vm: VM]
}>()

const { me } = useSession()
const isAdmin = computed(() => me.value?.is_admin === true)
const isOwner = computed(() => me.value?.username === props.vm.owner_username)
const isManaged = computed(() => props.vm.managed === true)
const canManage = computed(() => isManaged.value && (isAdmin.value || isOwner.value))
const isDeletePending = computed(() =>
  props.vm.sync_state === 'deleting' || Boolean(props.vm.delete_requested_at),
)

type ActionKey = 'power-running' | 'power-stopped' | 'power-reboot' | 'delete' | 'restore' | 'delete-now'
const busy = ref<ActionKey | null>(null)
const isBusy = computed(() => busy.value !== null)

function spinning(key: ActionKey): boolean {
  return busy.value === key
}

async function mutate(key: ActionKey, action: () => Promise<unknown>, successMessage: string) {
  if (busy.value) return
  busy.value = key
  try {
    await action()
    const invalidation = invalidateVmQueries(props.vm.id).catch(() => undefined)
    pushToast(successMessage, 'success')
    emit('changed')
    await invalidation
  } catch (error) {
    if (error instanceof ApiError && error.status === 409) {
      await invalidateVmQueries(props.vm.id).catch(() => undefined)
    }
    toastError(error)
  } finally {
    busy.value = null
  }
}

const powerMessages: Record<PowerAction, string> = {
  running: '已提交开机请求。',
  stopped: '已提交关机请求。',
  reboot: '已提交重启请求。',
}

function power(action: PowerAction) {
  const key: ActionKey = `power-${action}`
  void mutate(key, () => setVMPower(props.vm.id, action), powerMessages[action])
}

function removeVm() {
  if (!window.confirm('确认删除这台 VM 吗？它会进入 24 小时等待删除窗口。')) return
  void mutate('delete', () => deleteVM(props.vm.id), '已进入等待删除状态。')
}

function restoreVm() {
  void mutate('restore', () => restoreVM(props.vm.id), '已取消删除。')
}

function removeVmNow() {
  if (!window.confirm('立即删除将跳过 24 小时等待窗口并永久删除这台 VM，确认继续吗？')) return
  void mutate('delete-now', () => deleteNowVM(props.vm.id), '已提交立即删除。')
}

function emitEdit() {
  emit('edit', props.vm)
}

function emitAdopt() {
  emit('adopt', props.vm)
}
</script>

<template>
  <div class="flex flex-wrap items-center gap-1">
    <RouterLink
      v-if="showDetail"
      :to="`/vms/${vm.id}`"
      :class="buttonVariants({ variant: 'outline', size: 'sm' })"
      :aria-label="`查看 ${vm.vmname} 详情`"
      class="h-7 px-2 text-[11px]"
    >
      详情
    </RouterLink>

    <template v-if="!isManaged">
      <Button
        v-if="adminScope"
        size="sm"
        class="h-7 px-2 text-[11px]"
        @click="emitAdopt"
      >
        接管
      </Button>
    </template>

    <span v-else-if="vm.delete_started_at" class="text-xs font-medium text-danger" role="status">
      {{ vm.sync_state === 'failed' ? '删除失败，已不可恢复' : '正在永久删除，无法恢复' }}
    </span>
    <template v-else-if="isDeletePending">
      <template v-if="canManage">
        <Button
          variant="outline"
          size="sm"
          class="h-7 px-2 text-[11px]"
          :disabled="isBusy"
          :aria-label="`恢复删除 ${vm.vmname}`"
          @click="restoreVm"
        >
          <RotateCw v-if="spinning('restore')" class="animate-spin" />恢复删除
        </Button>
        <Button
          variant="destructive"
          size="sm"
          class="h-7 px-2 text-[11px]"
          :disabled="isBusy"
          :aria-label="`立即删除 ${vm.vmname}`"
          @click="removeVmNow"
        >
          <RotateCw v-if="spinning('delete-now')" class="animate-spin" />立即删除
        </Button>
        <Button
          v-if="adminScope"
          variant="outline"
          size="sm"
          class="h-7 px-2 text-[11px]"
          :disabled="isBusy"
          :aria-label="`设置 ${vm.vmname} 配额豁免`"
          @click="emit('quota', vm)"
        >
          超限
        </Button>
      </template>
    </template>

    <template v-else>
      <Button
        variant="outline"
        size="sm"
        class="h-7 px-2 text-[11px]"
        :disabled="isBusy"
        :aria-label="`开启 ${vm.vmname}`"
        @click="power('running')"
      >
        <RotateCw v-if="spinning('power-running')" class="animate-spin" />开机
      </Button>
      <Button
        variant="outline"
        size="sm"
        class="h-7 px-2 text-[11px]"
        :disabled="isBusy"
        :aria-label="`关闭 ${vm.vmname}`"
        @click="power('stopped')"
      >
        <RotateCw v-if="spinning('power-stopped')" class="animate-spin" />关机
      </Button>
      <Button
        variant="outline"
        size="sm"
        class="h-7 px-2 text-[11px]"
        :disabled="isBusy"
        :aria-label="`重启 ${vm.vmname}`"
        @click="power('reboot')"
      >
        <RotateCw v-if="spinning('power-reboot')" class="animate-spin" />重启
      </Button>

      <Button
        v-if="canManage"
        variant="outline"
        size="sm"
        class="h-7 px-2 text-[11px]"
        :disabled="isBusy"
        :aria-label="`编辑 ${vm.vmname}`"
        @click="emitEdit"
      >
        编辑
      </Button>
      <Button
        v-if="canManage"
        variant="destructive"
        size="sm"
        class="h-7 px-2 text-[11px]"
        :disabled="isBusy"
        :aria-label="`删除 ${vm.vmname}`"
        @click="removeVm"
      >
        <RotateCw v-if="spinning('delete')" class="animate-spin" />删除
      </Button>

      <template v-if="adminScope && isManaged">
        <Button
          variant="outline"
          size="sm"
          class="h-7 px-2 text-[11px]"
          :disabled="isBusy"
          :aria-label="`修改 ${vm.vmname} 的 IP`"
          @click="emit('adminIp', vm)"
        >
          改 IP
        </Button>
        <Button
          variant="outline"
          size="sm"
          class="h-7 px-2 text-[11px]"
          :disabled="isBusy"
          :aria-label="`设置 ${vm.vmname} 配额豁免`"
          @click="emit('quota', vm)"
        >
          超限
        </Button>
      </template>
    </template>
  </div>
</template>
