<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { AlertCircle, RotateCw } from '@lucide/vue'
import { ModalDialog } from '@/components/ui/dialog'
import CreateCapacityPanel from './CreateCapacityPanel.vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  adoptVM,
  createVM,
  getConfigOptions,
  listAdminSSHKeys,
  listAdminSecurityGroups,
  listAdminUsers,
  listSecurityGroups,
  listSSHKeys,
  listTemplates,
  patchVM,
} from '@/lib/api'
import { invalidateVmQueries, queryKeys } from '@/lib/query-client'
import { useClusterOverview } from '@/composables/useClusterOverview'
import { useSession } from '@/composables/useSession'
import { pushToast, toastError } from '@/composables/useToast'
import type {
  AdoptVmInput,
  ClusterOption,
  CreateVmInput,
  Me,
  NetworkOption,
  OptionItem,
  PatchVmInput,
  SecurityGroup,
  SSHKey,
  Template,
  VM,
} from '@/lib/types'

const props = withDefaults(defineProps<{
  mode: 'create' | 'edit' | 'adopt'
  vm?: VM
  adminScope?: boolean
}>(), { adminScope: false })

const emit = defineEmits<{ saved: [id?: number] }>()
const open = defineModel<boolean>('open', { required: true })

const isCreate = computed(() => props.mode === 'create')
const isEdit = computed(() => props.mode === 'edit')
const isAdopt = computed(() => props.mode === 'adopt')

const clusterKey = ref('')
const templateVmid = ref('')
const name = ref('')
const ip = ref('')
const owner = ref('')
const cpuKey = ref('')
const cpuCores = ref('1')
const memoryGb = ref('1')
const storageKey = ref('')
const diskGb = ref('20')
const bridgeKey = ref('')
const bootOrder = ref('order=scsi0;ide0')
const password = ref('')
const sharedText = ref('')
const uestc = ref(false)
const securityGroupName = ref('')
const selectedKeyIds = ref<number[]>([])
const quotaExempt = ref(false)

const hydrated = ref(false)
const hydrateKey = ref('')
const stage = ref(1)
const formError = ref('')
const formErrorEl = ref<HTMLElement | null>(null)
const dialogBody = ref<HTMLElement | null>(null)
const submitting = ref(false)
const keyAnchor = ref<string | null>(null)
let previousFocus: HTMLElement | null = null

const {
  me,
  isPending: sessionPending,
  isError: sessionIsError,
  error: sessionQueryError,
} = useSession()

const currentAdminUsername = computed(() => (me.value?.is_admin ? me.value.username : ''))
const adminDataScope = computed(() =>
  props.adminScope
  || props.mode === 'adopt'
  || (props.mode === 'edit' && Boolean(currentAdminUsername.value) && props.vm !== undefined && props.vm.owner_username !== currentAdminUsername.value),
)
const sessionSettled = computed(() => !sessionPending.value && !sessionIsError.value)
const showOwnerField = computed(() => props.mode === 'adopt' || (props.mode === 'edit' && props.adminScope))

const optionsQuery = useQuery({
  queryKey: queryKeys.options,
  queryFn: getConfigOptions,
  enabled: open,
  retry: false,
})

const overviewQuery = useClusterOverview(computed(() => open.value && isCreate.value))
const overviewPending = computed(() => overviewQuery.isPending.value)
const overviewError = computed(() => overviewQuery.error.value)

const templatesQuery = useQuery({
  queryKey: computed(() => [...queryKeys.templates, clusterKey.value] as const),
  queryFn: () => listTemplates(clusterKey.value),
  enabled: computed(() => open.value && props.mode !== 'adopt' && Boolean(clusterKey.value)),
  retry: false,
})

const groupsQuery = useQuery({
  queryKey: queryKeys.securityGroups,
  queryFn: listSecurityGroups,
  enabled: computed(() => open.value && !adminDataScope.value && sessionSettled.value),
  retry: false,
})

const sshKeysQuery = useQuery({
  queryKey: queryKeys.sshKeys,
  queryFn: listSSHKeys,
  enabled: computed(() => open.value && !adminDataScope.value && sessionSettled.value),
  retry: false,
})

const adminUsersQuery = useQuery({
  queryKey: queryKeys.adminUsers,
  queryFn: listAdminUsers,
  enabled: computed(() => open.value && adminDataScope.value),
  retry: false,
})

const adminGroupsQuery = useQuery({
  queryKey: queryKeys.adminSecurityGroups,
  queryFn: listAdminSecurityGroups,
  enabled: computed(() => open.value && adminDataScope.value),
  retry: false,
})

const adminKeysQuery = useQuery({
  queryKey: queryKeys.adminSshKeys,
  queryFn: listAdminSSHKeys,
  enabled: computed(() => open.value && adminDataScope.value),
  retry: false,
})

const clusters = computed<ClusterOption[]>(() => optionsQuery.data.value?.clusters ?? [])
const templates = computed<Template[]>(() => templatesQuery.data.value?.items ?? [])
const usersData = computed(() => adminUsersQuery.data.value?.items ?? [])
const groupsData = computed<SecurityGroup[]>(() =>
  adminDataScope.value
    ? adminGroupsQuery.data.value?.items ?? []
    : groupsQuery.data.value?.items ?? [],
)
const keysData = computed<SSHKey[]>(() =>
  adminDataScope.value
    ? adminKeysQuery.data.value?.items ?? []
    : sshKeysQuery.data.value?.items ?? [],
)

const optionsError = computed(() => optionsQuery.error.value)
const templatesError = computed(() => templatesQuery.error.value)
const templatesPending = computed(() => templatesQuery.isPending.value)
const groupsError = computed(() => (adminDataScope.value ? adminGroupsQuery.error.value : groupsQuery.error.value))
const keysError = computed(() => (adminDataScope.value ? adminKeysQuery.error.value : sshKeysQuery.error.value))
const usersError = computed(() => adminUsersQuery.error.value)
const usersPending = computed(() => adminUsersQuery.isPending.value)
const groupsPending = computed(() => (adminDataScope.value ? adminGroupsQuery.isPending.value : groupsQuery.isPending.value))
const keysPending = computed(() => (adminDataScope.value ? adminKeysQuery.isPending.value : sshKeysQuery.isPending.value))
const groupsLoaded = computed(() => (adminDataScope.value ? adminGroupsQuery.isSuccess.value : groupsQuery.isSuccess.value))
const keysLoaded = computed(() => (adminDataScope.value ? adminKeysQuery.isSuccess.value : sshKeysQuery.isSuccess.value))

const selectedCluster = computed<ClusterOption | null>(() =>
  clusters.value.find((cluster) => cluster.key === clusterKey.value) ?? null,
)
const selectedOverviewCluster = computed(() => overviewQuery.data.value?.clusters.find((cluster) => cluster.key === clusterKey.value) ?? null)
const cpuOptions = computed<OptionItem[]>(() => selectedCluster.value?.cpu ?? [])
const bridgeOptions = computed<NetworkOption[]>(() => selectedCluster.value?.network ?? [])
const currentVmNode = computed(() => props.vm?.node || props.vm?.target_node || '')

const storageOptions = computed<OptionItem[]>(() => {
  const cluster = selectedCluster.value
  if (!cluster) return []
  const selectedCpu = cpuOptions.value.find((cpu) => cpu.key === cpuKey.value)
  const eligibleNodes = isCreate.value
    ? (selectedCpu?.node ?? [])
    : (currentVmNode.value ? [currentVmNode.value] : (selectedCpu?.node ?? []))
  return cluster.storage.filter((storage) =>
    !storage.node?.length
    || !eligibleNodes.length
    || eligibleNodes.some((node) => storage.node?.includes(node)),
  )
})

const selectedCpu = computed<OptionItem | null>(() => cpuOptions.value.find((cpu) => cpu.key === cpuKey.value) ?? null)
const selectedStorage = computed<OptionItem | null>(() => storageOptions.value.find((s) => s.key === storageKey.value) ?? null)
const cpuOption = computed<OptionItem | null>(() => selectedCpu.value ?? cpuOptions.value[0] ?? null)
const storageOption = computed<OptionItem | null>(() => selectedStorage.value ?? storageOptions.value[0] ?? null)
const currentBridgeNetwork = computed<NetworkOption | null>(() =>
  bridgeOptions.value.find((network) => network.key === bridgeKey.value) ?? bridgeOptions.value[0] ?? null,
)
const forceUestc = computed(() => currentBridgeNetwork.value?.uestc === 'force')
const effectiveUestc = computed(() => (forceUestc.value ? true : uestc.value))

const targetOwner = computed(() => {
  if (props.mode === 'create') return me.value?.username ?? ''
  if (props.mode === 'adopt') return owner.value.trim()
  return owner.value.trim() || props.vm?.owner_username || ''
})

const targetOwnerUser = computed<Me | null>(() => {
  if (adminDataScope.value) {
    const username = targetOwner.value
    if (!username) return null
    return usersData.value.find((user) => user.username === username) ?? null
  }
  return me.value ?? null
})

const availableGroups = computed<SecurityGroup[]>(() => {
  if (!adminDataScope.value) return groupsData.value
  const username = targetOwner.value
  if (!username) return []
  return groupsData.value.filter((group) => group.owner_username === username)
})

const availableKeys = computed<SSHKey[]>(() => {
  if (!adminDataScope.value) return keysData.value
  const username = targetOwner.value
  if (!username) return []
  return keysData.value.filter((key) => key.owner_username === username)
})

const quotaExemptEditable = computed(() => adminDataScope.value && props.mode !== 'create')
const quotaExemptEffective = computed(() => {
  if (props.mode === 'create') return false
  if (quotaExemptEditable.value) return quotaExempt.value
  return Boolean(props.vm?.quota_exempt)
})

const editSameOwner = computed(() => {
  if (props.mode !== 'edit' || !props.vm) return false
  if (!adminDataScope.value) return true
  return targetOwner.value === props.vm.owner_username
})

function configString(config: Record<string, unknown>, key: string, fallback = ''): string {
  const value = config[key]
  return typeof value === 'string' && value ? value : fallback
}

function configNumber(config: Record<string, unknown>, key: string, fallback = 0): number {
  const value = config[key]
  if (typeof value === 'number' && Number.isFinite(value)) return value
  if (typeof value === 'string' && value.trim() !== '') {
    const parsed = Number(value)
    if (Number.isFinite(parsed)) return parsed
  }
  return fallback
}

function vmConfigNumber(key: string, fallback = 0): number {
  if (!props.vm) return fallback
  return configNumber(props.vm.config as Record<string, unknown>, key, fallback)
}

const bonusCpu = computed(() => (editSameOwner.value ? vmConfigNumber('cpu_cores', 0) : 0))
const bonusMemory = computed(() => (editSameOwner.value ? vmConfigNumber('memory_gb', 0) : 0))
const bonusDisk = computed(() => (editSameOwner.value
  ? vmConfigNumber('disk_gb', vmConfigNumber('disk_gb_current', 0))
  : 0))
const bonusCount = computed(() => (editSameOwner.value ? 1 : 0))
const originalDiskGb = computed(() => (props.vm
  ? Math.max(20, vmConfigNumber('disk_gb', vmConfigNumber('disk_gb_current', 20)))
  : 20))

function remainingQuota(
  kind: 'number' | 'cpu' | 'memory' | 'storage',
  usageKind: 'count' | 'cpu' | 'memory' | 'storage',
): number {
  const quota = targetOwnerUser.value?.quota
  const usage = targetOwnerUser.value?.usage
  const limit = quota?.[kind]
  const used = usage?.[usageKind]
  if (typeof limit !== 'number' || typeof used !== 'number') return 0
  return Math.max(0, limit - used)
}

const quotaDataAvailable = computed(() => {
  const quota = targetOwnerUser.value?.quota
  const usage = targetOwnerUser.value?.usage
  if (!quota || !usage) return false
  return [quota.number, quota.cpu, quota.memory, quota.storage, usage.count, usage.cpu, usage.memory, usage.storage]
    .every((value) => typeof value === 'number')
})

const limits = computed(() => {
  const exempt = quotaExemptEffective.value
  const clusterCpuLimit = cpuOption.value?.limit ?? 0
  const clusterMemoryLimit = cpuOption.value?.memory_limit ?? cpuOption.value?.limit ?? 0
  const clusterDiskLimit = storageOption.value?.limit ?? 0
  const cpuRemaining = remainingQuota('cpu', 'cpu')
  const memoryRemaining = remainingQuota('memory', 'memory')
  const diskRemaining = remainingQuota('storage', 'storage')
  const countRemaining = remainingQuota('number', 'count')
  return {
    exempt,
    cpu: exempt ? null : Math.max(0, Math.min(clusterCpuLimit, cpuRemaining + bonusCpu.value)),
    memory: exempt ? null : Math.max(0, Math.min(clusterMemoryLimit, memoryRemaining + bonusMemory.value)),
    disk: exempt ? null : Math.max(0, Math.min(clusterDiskLimit, diskRemaining + bonusDisk.value)),
    count: exempt ? null : Math.max(0, countRemaining + bonusCount.value),
  }
})

const quotaOwnerLabel = computed(() => {
  if (adminDataScope.value) return targetOwner.value || (isAdopt.value ? '目标 owner' : '—')
  return me.value?.username ?? '当前用户'
})
const cpuLimitLabel = computed(() => {
  if (quotaExemptEffective.value) return '不受限'
  if (!quotaDataAvailable.value) return '—'
  return `1 - ${limits.value.cpu || '-'}`
})
const memoryLimitLabel = computed(() => {
  if (quotaExemptEffective.value) return '不受限'
  if (!quotaDataAvailable.value) return '—'
  return `1 - ${limits.value.memory || '-'}`
})
const diskLimitLabel = computed(() => {
  if (quotaExemptEffective.value) return '不受限'
  if (!quotaDataAvailable.value) return '—'
  return `20 - ${limits.value.disk || '-'}`
})
const countLimitLabel = computed(() => {
  if (quotaExemptEffective.value) return '不受限'
  if (!quotaDataAvailable.value) return '—'
  return `1 - ${limits.value.count || '-'}`
})
const nodeLabel = computed(() => (cpuOption.value?.node?.length ? cpuOption.value.node.join(', ') : '全部节点'))

const effectiveOwner = computed(() => {
  if (props.mode === 'create') return me.value?.username ?? ''
  if (props.mode === 'adopt') return owner.value.trim()
  if (props.adminScope) return owner.value.trim() || props.vm?.owner_username || ''
  return props.vm?.owner_username || ''
})

function messageOf(error: unknown, fallback = '未知错误'): string {
  if (error instanceof Error && error.message) return error.message
  return fallback
}

const adminTargetError = computed(() => {
  if (!adminDataScope.value) return ''
  if (usersPending.value) return ''
  if (usersError.value) return `无法加载管理员用户列表：${messageOf(usersError.value)}`
  if (!adminUsersQuery.isSuccess.value) return ''
  if (!targetOwner.value) return isAdopt.value ? '请填写目标所有者用户名，以加载其安全组与 SSH Key。' : ''
  if (!usersData.value.some((user) => user.username === targetOwner.value)) {
    return `未找到目标所有者「${targetOwner.value}」的用户数据，无法确认其安全组与 SSH Key，不能提交。`
  }
  return ''
})

const blockingMessages = computed<string[]>(() => {
  const messages: string[] = []
  if (!hydrated.value) return messages
  if (optionsError.value) messages.push(`无法加载集群选项：${messageOf(optionsError.value)}`)
  if (clusters.value.length === 0) messages.push('配置中没有可用的集群选项。')
  if (props.mode !== 'create' && clusterKey.value && !selectedCluster.value && clusters.value.length > 0) {
    messages.push(`虚拟机所属集群「${clusterKey.value}」不在可用配置中。`)
  }
  if (isCreate.value && templatesError.value) messages.push(`无法加载模板：${messageOf(templatesError.value)}`)
  if (groupsError.value) messages.push(`无法加载安全组：${messageOf(groupsError.value)}`)
  if (keysError.value) messages.push(`无法加载 SSH Key：${messageOf(keysError.value)}`)
  if (adminDataScope.value && adminTargetError.value) messages.push(adminTargetError.value)
  if (!adminDataScope.value) {
    if (sessionIsError.value) messages.push(`无法加载当前账号信息：${messageOf(sessionQueryError.value)}`)
    else if (!sessionPending.value && !me.value) messages.push('无法读取当前账号信息。')
  }
  if (groupsLoaded.value && !groupsPending.value && !groupsError.value && targetOwner.value) {
    if (availableGroups.value.length === 0) {
      const who = adminDataScope.value ? `目标所有者「${targetOwner.value}」` : '当前账号'
      messages.push(`${who}没有可用的安全组，无法保存。`)
    } else if (isEdit.value && !securityGroupName.value) {
      messages.push('请选择安全组。')
    }
  }
  if (!quotaExemptEffective.value && targetOwnerUser.value && !quotaDataAvailable.value) {
    messages.push('目标账户缺少配额数据，无法校验资源范围。')
  }
  return messages
})

const essentialLoading = computed(() => {
  if (!hydrated.value) return true
  if (!adminDataScope.value && sessionPending.value && !me.value) return true
  if (!groupsLoaded.value && !groupsError.value) return true
  if (!keysLoaded.value && !keysError.value) return true
  if (adminDataScope.value && !adminUsersQuery.isSuccess.value && !usersError.value) return true
  if (isCreate.value && clusterKey.value && !templatesQuery.isSuccess.value && !templatesError.value) return true
  return false
})

function stageReady(step: number): boolean {
  if (!selectedCluster.value) return false
  if (step === 1) return Boolean(clusterKey.value && selectedCluster.value)
  if (step === 2) {
    return Boolean(
      name.value.trim()
      && cpuKey.value
      && Number(cpuCores.value) > 0
      && Number(memoryGb.value) > 0
      && storageKey.value
      && Number(diskGb.value) >= 20
      && templateVmid.value,
    )
  }
  if (step === 3) return Boolean(bridgeKey.value && securityGroupName.value)
  return true
}

const canSave = computed(() => {
  if (submitting.value || !hydrated.value || essentialLoading.value || blockingMessages.value.length > 0) return false
  if (isCreate.value) return stage.value === 4 && stageReady(4)
  return true
})

function finalPVEVMName(ownerName: string, vmName: string): string {
  const trimmedOwner = ownerName.trim()
  const trimmedName = vmName.trim()
  const prefix = `${trimmedOwner}-`
  return trimmedOwner && trimmedName && !trimmedName.startsWith(prefix) ? `${prefix}${trimmedName}` : trimmedName
}

function validatePVEVMName(ownerName: string, vmName: string): void {
  if (!ownerName.trim() && (isAdopt.value || props.adminScope)) throw new Error('目标所有者用户名不能为空。')
  const finalName = finalPVEVMName(ownerName, vmName)
  const validLabel = /^[A-Za-z0-9](?:[A-Za-z0-9-]*[A-Za-z0-9])?$/
  if (!finalName || !finalName.split('.').every((label) => validLabel.test(label))) {
    throw new Error(
      `VM 名称无效：最终 PVE 名称“${finalName || vmName}”只能包含字母、数字、连字符和点，且每段必须以字母或数字开头和结尾。`,
    )
  }
}

const nameValidationError = computed(() => {
  if (!name.value.trim()) return ''
  if (!effectiveOwner.value.trim()) return ''
  try {
    validatePVEVMName(effectiveOwner.value, name.value)
    return ''
  } catch (error) {
    return messageOf(error)
  }
})

function stripOwnerPrefix(ownerName: string, vmName: string): string {
  const prefix = `${ownerName.trim()}-`
  return vmName.startsWith(prefix) ? vmName.slice(prefix.length) : vmName
}

function chooseCpuKeyForNode(cluster: ClusterOption, node?: string): string {
  const targetNode = node?.trim()
  const candidates = cluster.cpu.filter((cpu) => {
    if (!targetNode) return true
    return !cpu.node?.length || cpu.node.includes(targetNode)
  })
  const ranked = candidates.slice().sort((a, b) => {
    const aSpecific = targetNode ? Boolean(a.node?.includes(targetNode)) : false
    const bSpecific = targetNode ? Boolean(b.node?.includes(targetNode)) : false
    if (aSpecific !== bSpecific) return aSpecific ? -1 : 1
    if (b.limit !== a.limit) return b.limit - a.limit
    const aMemory = a.memory_limit ?? 0
    const bMemory = b.memory_limit ?? 0
    if (bMemory !== aMemory) return bMemory - aMemory
    return a.name.localeCompare(b.name)
  })
  return ranked[0]?.key ?? cluster.cpu[0]?.key ?? ''
}

function normalizeBootOrderValue(value: string): string {
  const normalized = value.trim().toLowerCase()
  return normalized === 'order=ide0;scsi0' || normalized === 'ide0;scsi0'
    ? 'order=ide0;scsi0'
    : 'order=scsi0;ide0'
}

function canonicalSSHKeyLine(value: string): string {
  return value.replace(/\r/g, '').trim().split(/\s+/).slice(0, 2).join(' ')
}

function shortKey(value: string): string {
  const compact = value.replace(/\s+/g, ' ').trim()
  return compact.length > 84 ? `${compact.slice(0, 84)}…` : compact
}

function parseLines(text: string): string[] {
  return text
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter(Boolean)
}

function hydrate(clustersList: ClusterOption[]): void {
  const vm = props.vm
  formError.value = ''
  password.value = ''
  selectedKeyIds.value = []
  keyAnchor.value = null
  stage.value = isCreate.value ? 1 : 4

  if (isCreate.value) {
    const currentCluster = clustersList.find((cluster) => cluster.key === clusterKey.value)
    const cluster = currentCluster ?? clustersList[0]
    clusterKey.value = cluster?.key ?? ''
    owner.value = ''
    name.value = ''
    ip.value = ''
    cpuKey.value = cluster?.cpu[0]?.key ?? ''
    cpuCores.value = '1'
    memoryGb.value = '1'
    storageKey.value = cluster?.storage[0]?.key ?? ''
    diskGb.value = '20'
    bridgeKey.value = cluster?.network[0]?.key ?? ''
    bootOrder.value = 'order=scsi0;ide0'
    templateVmid.value = ''
    sharedText.value = ''
    uestc.value = cluster?.network[0]?.uestc === 'force'
    securityGroupName.value = ''
    quotaExempt.value = false
    return
  }

  if (!vm) return
  const config = (vm.config ?? {}) as Record<string, unknown>
  clusterKey.value = vm.cluster_key
  const cluster = clustersList.find((item) => item.key === clusterKey.value)
  owner.value = isAdopt.value ? '' : vm.owner_username
  name.value = stripOwnerPrefix(vm.owner_username, vm.vmname)
  ip.value = isAdopt.value ? configString(config, 'ip', vm.ip || '') : vm.ip
  const node = vm.node || vm.target_node
  cpuKey.value = configString(config, 'cpu_key', cluster ? chooseCpuKeyForNode(cluster, node) : '')
  cpuCores.value = String(Math.max(1, configNumber(config, 'cpu_cores', 1)))
  memoryGb.value = String(Math.max(1, configNumber(config, 'memory_gb', 1)))
  storageKey.value = configString(config, 'storage_key', cluster?.storage[0]?.key ?? '')
  diskGb.value = isAdopt.value
    ? String(Math.max(20, configNumber(config, 'disk_gb_current', configNumber(config, 'disk_gb', 20))))
    : String(Math.max(20, configNumber(config, 'disk_gb', configNumber(config, 'disk_gb_current', 20))))
  bridgeKey.value = configString(config, 'bridge_key', cluster?.network[0]?.key ?? '')
  bootOrder.value = normalizeBootOrderValue(configString(config, 'boot_order', configString(config, 'boot', 'order=scsi0;ide0')))
  templateVmid.value = configNumber(config, 'template_vmid', 0) ? String(configNumber(config, 'template_vmid', 0)) : ''
  sharedText.value = vm.shared_usernames.join('\n')
  const network = cluster?.network.find((item) => item.key === bridgeKey.value) ?? cluster?.network[0]
  uestc.value = Boolean(vm.uestc_restricted) || network?.uestc === 'force'
  securityGroupName.value = isEdit.value ? vm.security_group_name : ''
  quotaExempt.value = Boolean(vm.quota_exempt)
}

function toggleKey(id: number, event: Event): void {
  const checked = (event.target as HTMLInputElement).checked
  if (checked) {
    if (!selectedKeyIds.value.includes(id)) selectedKeyIds.value = [...selectedKeyIds.value, id]
  } else {
    selectedKeyIds.value = selectedKeyIds.value.filter((value) => value !== id)
  }
}

function toggleUestc(event: Event): void {
  uestc.value = (event.target as HTMLInputElement).checked
}

async function focusFormError(): Promise<void> {
  await nextTick()
  formErrorEl.value?.focus()
}

function focusStageHeading(step: number): void {
  void nextTick(() => {
    const heading = dialogBody.value?.querySelector<HTMLElement>(`[data-stage-heading="${step}"]`)
    heading?.focus()
  })
}

function nextStage(): void {
  if (!isCreate.value || stage.value >= 4) return
  if (!stageReady(stage.value)) {
    formError.value = stage.value === 1
      ? '请先选择 Cluster。'
      : stage.value === 2
        ? '请先填写名称、CPU、内存、磁盘和模板。'
        : '请先选择 Network 和 Security Group。'
    void focusFormError()
    return
  }
  formError.value = ''
  stage.value = Math.min(4, stage.value + 1)
  focusStageHeading(stage.value)
}

function prevStage(): void {
  if (!isCreate.value) return
  formError.value = ''
  stage.value = Math.max(1, stage.value - 1)
  focusStageHeading(stage.value)
}

const FOCUSABLE_SELECTOR = [
  'a[href]',
  'button:not([disabled])',
  'input:not([disabled]):not([type="hidden"])',
  'select:not([disabled])',
  'textarea:not([disabled])',
  '[tabindex]:not([tabindex="-1"])',
].join(',')

function visibleFocusables(root: HTMLElement): HTMLElement[] {
  return Array.from(root.querySelectorAll<HTMLElement>(FOCUSABLE_SELECTOR))
    .filter((element) => element.getClientRects().length > 0)
}

function dialogRoot(): HTMLElement | null {
  return dialogBody.value?.closest<HTMLElement>('[role="dialog"]') ?? null
}

function focusFirstField(): void {
  const body = dialogBody.value
  if (!body || !open.value || !hydrated.value) return
  const root = dialogRoot()
  if (root?.contains(document.activeElement)) return
  const target = visibleFocusables(body)[0]
  ;(target ?? root ?? body).focus?.()
}

function onDocumentKeydown(event: KeyboardEvent): void {
  if (!open.value) return
  if (event.key === 'Escape') {
    if (submitting.value) return
    event.preventDefault()
    open.value = false
    return
  }
  if (event.key !== 'Tab') return
  const root = dialogRoot()
  if (!root) return
  const focusables = visibleFocusables(root)
  if (focusables.length === 0) {
    event.preventDefault()
    root.focus()
    return
  }
  const first = focusables[0]!
  const last = focusables[focusables.length - 1]!
  const active = document.activeElement as HTMLElement | null
  if (!root.contains(active)) {
    event.preventDefault()
    ;(event.shiftKey ? last : first).focus()
  } else if (event.shiftKey && active === first) {
    event.preventDefault()
    last.focus()
  } else if (!event.shiftKey && active === last) {
    event.preventDefault()
    first.focus()
  }
}

watch(open, (value) => {
  if (typeof document === 'undefined') return
  if (value) {
    previousFocus = document.activeElement instanceof HTMLElement ? document.activeElement : null
    document.addEventListener('keydown', onDocumentKeydown)
    return
  }
  document.removeEventListener('keydown', onDocumentKeydown)
  void nextTick(() => {
    if (previousFocus && previousFocus.isConnected) previousFocus.focus()
    previousFocus = null
  })
}, { immediate: true })

watch([open, hydrated], () => {
  if (open.value && hydrated.value) void nextTick(focusFirstField)
})

onBeforeUnmount(() => {
  document.removeEventListener('keydown', onDocumentKeydown)
  if (previousFocus?.isConnected) previousFocus.focus()
  previousFocus = null
})

const hydrateSource = computed(() => ({
  open: open.value,
  clusters: optionsQuery.data.value?.clusters,
  mode: props.mode,
  vmId: props.vm?.id,
  ownerUsername: props.vm?.owner_username ?? '',
}))
watch(hydrateSource, (source) => {
  if (!source.open) {
    hydrated.value = false
    hydrateKey.value = ''
    formError.value = ''
    submitting.value = false
    return
  }
  const nextKey = `${source.mode}:${source.vmId ?? 'new'}:${source.ownerUsername}`
  if (hydrated.value && hydrateKey.value === nextKey) return
  if (!source.clusters) return
  hydrate(source.clusters)
  hydrated.value = true
  hydrateKey.value = nextKey
}, { immediate: true })

watch([clusters, clusterKey, hydrated, () => props.mode], () => {
  if (!hydrated.value || !isCreate.value) return
  if (clusters.value.length && !clusters.value.some((cluster) => cluster.key === clusterKey.value)) {
    clusterKey.value = clusters.value[0]!.key
  }
})

watch([cpuOptions, cpuKey, hydrated, () => props.mode], () => {
  if (!hydrated.value || isEdit.value) return
  if (!cpuOptions.value.length) return
  if (!cpuOptions.value.some((cpu) => cpu.key === cpuKey.value)) {
    cpuKey.value = isAdopt.value && selectedCluster.value
      ? chooseCpuKeyForNode(selectedCluster.value, currentVmNode.value || undefined)
      : cpuOptions.value[0]!.key
  }
})

watch([storageOptions, storageKey, hydrated, () => props.mode], () => {
  if (!hydrated.value || isEdit.value) return
  if (!storageOptions.value.length) {
    storageKey.value = ''
    return
  }
  if (!storageOptions.value.some((storage) => storage.key === storageKey.value)) {
    storageKey.value = storageOptions.value[0]!.key
  }
})

watch([bridgeOptions, bridgeKey, hydrated, () => props.mode], () => {
  if (!hydrated.value || isEdit.value || isAdopt.value) return
  if (!bridgeOptions.value.length) {
    bridgeKey.value = ''
    return
  }
  if (!bridgeOptions.value.some((network) => network.key === bridgeKey.value)) {
    bridgeKey.value = bridgeOptions.value[0]!.key
  }
})

watch([currentBridgeNetwork, hydrated], () => {
  if (!hydrated.value) return
  if (forceUestc.value) uestc.value = true
})

watch([templates, templatesQuery.isSuccess, clusterKey, hydrated, () => props.mode], () => {
  if (!hydrated.value || !isCreate.value) return
  if (!templatesQuery.isSuccess.value) return
  const list = templates.value
  if (!list.some((template) => String(template.template_vmid) === templateVmid.value)) {
    templateVmid.value = list[0] ? String(list[0].template_vmid) : ''
  }
})

watch([availableGroups, groupsLoaded, targetOwner, hydrated, () => props.mode], () => {
  if (!hydrated.value || !groupsLoaded.value) return
  const list = availableGroups.value
  if (securityGroupName.value && list.some((group) => group.name === securityGroupName.value)) return
  if (isEdit.value && props.vm && targetOwner.value === props.vm.owner_username) {
    securityGroupName.value = ''
    return
  }
  securityGroupName.value = list[0]?.name ?? ''
})

watch(
  [availableKeys, keysLoaded, targetOwner, hydrated, () => props.mode, () => props.vm?.id],
  () => {
    if (!hydrated.value || !keysLoaded.value) return
    const anchor = `${props.mode}:${props.vm?.id ?? 0}:${targetOwner.value}:${adminDataScope.value ? 'admin' : 'self'}`
    const allowed = new Set(availableKeys.value.map((key) => key.id))
    if (keyAnchor.value !== anchor) {
      if (!isCreate.value && props.vm) {
        const wanted = new Set(props.vm.sshkeys.map(canonicalSSHKeyLine))
        selectedKeyIds.value = availableKeys.value
          .filter((key) => wanted.has(canonicalSSHKeyLine(key.public_key)))
          .map((key) => key.id)
      } else {
        selectedKeyIds.value = selectedKeyIds.value.filter((id) => allowed.has(id))
      }
      keyAnchor.value = anchor
    } else {
      selectedKeyIds.value = selectedKeyIds.value.filter((id) => allowed.has(id))
    }
  },
  { immediate: true },
)

const dialogTitle = computed(() => {
  if (props.mode === 'create') return '新建 VM'
  const suffix = props.vm ? ` #${props.vm.vmid}` : ''
  return props.mode === 'edit' ? `编辑 VM${suffix}` : `接管 VM${suffix}`
})

const dialogDescription = computed(() => {
  if (props.mode === 'create') return '填写集群、资源配置与访问方式，创建后将进入同步队列。'
  if (props.mode === 'edit') {
    return props.adminScope
      ? '修改虚拟机配置；管理员可变更所有者与配额豁免。'
      : '修改虚拟机配置；集群、存储、网络桥接与模板创建后不可修改，磁盘只能增大。'
  }
  return '把未纳管的虚拟机接入管理；安全组与 SSH Key 将按目标所有者过滤。'
})

const wizardSteps = computed(() => [
  { step: 1, title: '1. Cluster', detail: selectedCluster.value?.name ?? '先选集群' },
  { step: 2, title: '2. 资源', detail: selectedCluster.value ? 'CPU / 存储 / 模板' : '等待 Cluster' },
  { step: 3, title: '3. 网络', detail: selectedCluster.value ? 'Network / Security Group' : '等待前一步' },
  { step: 4, title: '4. 访问', detail: 'SSH Keys / 密码 / 共享' },
])

const cpuFieldOptions = computed(() => {
  const list = cpuOptions.value.map((cpu) => ({
    value: cpu.key,
    label: `${cpu.name} · ${cpu.limit} 核 / ${cpu.memory_limit ?? cpu.limit} GB · ${cpu.node?.length ? cpu.node.join(', ') : '全部节点'}`,
  }))
  if ((isEdit.value || isAdopt.value) && cpuKey.value && !list.some((item) => item.value === cpuKey.value)) {
    list.unshift({ value: cpuKey.value, label: cpuKey.value })
  }
  return list
})

const storageFieldOptions = computed(() => {
  const list = storageOptions.value.map((storage) => ({
    value: storage.key,
    label: `${storage.name} · ${storage.limit} GB`,
  }))
  if (isEdit.value && storageKey.value && !list.some((item) => item.value === storageKey.value)) {
    list.unshift({ value: storageKey.value, label: storageKey.value })
  }
  return list
})

const bridgeFieldOptions = computed(() => {
  const list = bridgeOptions.value.map((network) => ({
    value: network.key,
    label: `${network.key} · ${network.uestc}`,
  }))
  if ((isEdit.value || isAdopt.value) && bridgeKey.value && !list.some((item) => item.value === bridgeKey.value)) {
    list.unshift({ value: bridgeKey.value, label: bridgeKey.value })
  }
  return list
})

const templateFieldOptions = computed(() => {
  const list = templates.value.map((template) => ({
    value: String(template.template_vmid),
    label: `${template.name} (#${template.template_vmid})`,
  }))
  if (isEdit.value && templateVmid.value && !list.some((item) => item.value === templateVmid.value)) {
    list.unshift({ value: templateVmid.value, label: `Template #${templateVmid.value}` })
  }
  return list
})

const securityGroupFieldOptions = computed(() => availableGroups.value.map((group) => ({
  value: group.name,
  label: adminDataScope.value ? `${group.owner_username} / ${group.name}` : group.name,
})))
const securityGroupPlaceholder = computed(() => {
  if (adminDataScope.value && !targetOwner.value) return '请先填写目标所有者'
  if (groupsError.value) return '安全组加载失败'
  if (groupsPending.value && !groupsLoaded.value) return '正在加载安全组…'
  if (availableGroups.value.length === 0) return '没有可用安全组'
  return '请选择安全组'
})

const clusterSummary = computed(() => {
  const cluster = selectedCluster.value
  if (!cluster) return null
  return {
    vmidRange: `${cluster.start_vmid} - ${cluster.start_vmid + cluster.limit - 1}`,
    cpuNames: cluster.cpu.map((cpu) => cpu.name).join(' / ') || '无',
    storageNames: cluster.storage.map((storage) => storage.name).join(' / ') || '无',
    bridgeNames: cluster.network.map((network) => network.key).join(' / ') || '无',
  }
})

const selectedBridgeInfo = computed(() => {
  const network = currentBridgeNetwork.value
  if (!network) return null
  return {
    key: network.key,
    uestc: network.uestc,
    ipv4: `${network.ipv4.start_ip}/${network.ipv4.cidr}`,
  }
})

function parsePositiveInt(value: string, label: string): number {
  const parsed = Number(value)
  if (!Number.isInteger(parsed) || parsed <= 0) throw new Error(`${label}必须是正整数。`)
  return parsed
}

function validateResources(cpu: number, memory: number, disk: number): void {
  if (!selectedCluster.value) throw new Error('请选择有效的集群。')
  if (props.mode !== 'edit' && !cpuOptions.value.some((option) => option.key === cpuKey.value)) {
    throw new Error('请选择有效的 CPU 类型。')
  }
  if (props.mode !== 'edit' && !storageOptions.value.some((option) => option.key === storageKey.value)) {
    throw new Error('请选择当前节点可用的存储类型。')
  }
  if (props.mode !== 'edit' && !bridgeOptions.value.some((option) => option.key === bridgeKey.value)) {
    throw new Error('请选择有效的网络桥接。')
  }
  if (isCreate.value) {
    if (!templates.value.some((template) => String(template.template_vmid) === templateVmid.value)) {
      throw new Error('请选择当前集群可用的模板。')
    }
  }
  if (disk < 20) throw new Error('磁盘容量至少为 20 GB。')
  if (isEdit.value) {
    const oldDisk = originalDiskGb.value
    if (disk < oldDisk) throw new Error(`磁盘只能增大，当前为 ${oldDisk} GB。`)
  }
  if (!quotaExemptEffective.value) {
    if (!quotaDataAvailable.value) throw new Error('目标账户缺少配额数据，无法校验资源范围。')
    const currentLimits = limits.value
    if (currentLimits.cpu === null || cpu < 1 || cpu > currentLimits.cpu) {
      throw new Error(`CPU 核数需在 1 - ${currentLimits.cpu || '-'} 范围内。`)
    }
    if (currentLimits.memory === null || memory < 1 || memory > currentLimits.memory) {
      throw new Error(`内存需在 1 - ${currentLimits.memory || '-'} GB 范围内。`)
    }
    if (currentLimits.disk === null || disk < 20 || disk > currentLimits.disk) {
      throw new Error(`磁盘需在 20 - ${currentLimits.disk || '-'} GB 范围内。`)
    }
    if (currentLimits.count !== null && currentLimits.count < 1) {
      throw new Error('VM 数量配额不足。')
    }
  }
}

function validateSelection(ownerName: string): SecurityGroup {
  if (!securityGroupName.value) throw new Error('请选择安全组。')
  const selected = availableGroups.value.find((group) => group.name === securityGroupName.value)
  if (!selected) throw new Error('所选安全组不在当前所有者的可用列表中，请重新选择。')
  if (adminDataScope.value && selected.owner_username !== targetOwner.value) {
    throw new Error('所选安全组不属于目标所有者，无法提交。')
  }
  const allowedKeyIds = new Set(availableKeys.value.map((key) => key.id))
  if (selectedKeyIds.value.some((id) => !allowedKeyIds.has(id))) {
    throw new Error('已选 SSH Key 不属于目标所有者，请重新选择。')
  }
  if (!ownerName.trim()) throw new Error('目标所有者用户名不能为空。')
  return selected
}

function buildShared(ownerName: string): string[] {
  const shared = parseLines(sharedText.value)
  if (shared.includes(ownerName)) throw new Error('共享用户不能包含所有者本人。')
  return shared
}

function requiredPassword(): string | undefined {
  const trimmed = password.value.trim()
  return trimmed ? trimmed : undefined
}

async function submit(): Promise<void> {
  if (submitting.value || !hydrated.value) return
  if (isCreate.value && stage.value < 4) {
    formError.value = '请先完成前面的步骤，再保存。'
    return
  }
  formError.value = ''
  try {
    if (blockingMessages.value.length > 0) throw new Error(blockingMessages.value[0])
    if (essentialLoading.value) throw new Error('数据加载中，请稍候再保存。')
    const ownerName = effectiveOwner.value.trim()
    validatePVEVMName(ownerName, name.value)
    const cpu = parsePositiveInt(cpuCores.value, 'CPU 核数')
    const memory = parsePositiveInt(memoryGb.value, '内存')
    const disk = parsePositiveInt(diskGb.value, '磁盘')
    validateResources(cpu, memory, disk)
    const selectedGroup = validateSelection(ownerName)
    const shared = buildShared(ownerName)
    const passwordInput = requiredPassword()
    const boot = normalizeBootOrderValue(bootOrder.value)
    const keyIds = selectedKeyIds.value.slice()
    const uestcRestricted = effectiveUestc.value

    if (isAdopt.value && !ip.value.trim()) throw new Error('请填写 IP/CIDR。')
    if (isAdopt.value && adminDataScope.value) {
      if (!targetOwner.value) throw new Error('请填写目标所有者用户名。')
      if (!usersData.value.some((user) => user.username === targetOwner.value)) {
        throw new Error(`未找到目标所有者「${targetOwner.value}」的用户数据，不能提交。`)
      }
      if (selectedGroup.owner_username !== targetOwner.value) {
        throw new Error('所选安全组不属于目标所有者，无法接管。')
      }
    }

    submitting.value = true
    let savedId: number | undefined
    let successMessage = ''
    if (isCreate.value) {
      const payload: CreateVmInput = {
        cluster_key: clusterKey.value,
        vmname: name.value.trim(),
        cpu_key: cpuKey.value,
        cpu_cores: cpu,
        memory_gb: memory,
        storage_key: storageKey.value,
        disk_gb: disk,
        bridge_key: bridgeKey.value,
        boot_order: boot,
        template_vmid: Number(templateVmid.value),
        ssh_key_ids: keyIds,
        shared_usernames: shared,
        security_group_name: selectedGroup.name,
        uestc_restricted: uestcRestricted,
      }
      if (passwordInput) payload.password = passwordInput
      const created = await createVM(payload)
      savedId = created?.id
      successMessage = '虚拟机已创建，等待 worker 同步。'
    } else if (isEdit.value) {
      if (!props.vm) throw new Error('缺少要编辑的虚拟机信息。')
      const payload: PatchVmInput = {
        vmname: name.value.trim(),
        cpu_cores: cpu,
        memory_gb: memory,
        disk_gb: disk,
        boot_order: boot,
        ssh_key_ids: keyIds,
        shared_usernames: shared,
        security_group_name: selectedGroup.name,
        uestc_restricted: uestcRestricted,
      }
      if (passwordInput) payload.password = passwordInput
      if (props.adminScope) {
        const nextOwner = owner.value.trim()
        if (nextOwner && nextOwner !== props.vm.owner_username) payload.owner_username = nextOwner
      }
      if (quotaExemptEditable.value) payload.quota_exempt = quotaExempt.value
      await patchVM(props.vm.id, payload)
      savedId = props.vm.id
      successMessage = 'VM 已更新。'
    } else {
      if (!props.vm) throw new Error('缺少要接管的虚拟机信息。')
      const payload: AdoptVmInput = {
        owner_username: targetOwner.value,
        vmname: name.value.trim(),
        ip: ip.value.trim(),
        password: passwordInput,
        cpu_key: cpuKey.value,
        cpu_cores: cpu,
        memory_gb: memory,
        storage_key: storageKey.value,
        disk_gb: disk,
        bridge_key: bridgeKey.value,
        boot_order: boot,
        ssh_key_ids: keyIds,
        shared_usernames: shared,
        security_group_owner: selectedGroup.owner_username,
        security_group_name: selectedGroup.name,
        uestc_restricted: uestcRestricted,
      }
      if (quotaExemptEditable.value) payload.quota_exempt = quotaExempt.value
      await adoptVM(props.vm.id, payload)
      savedId = props.vm.id
      successMessage = 'VM 已接管，等待 worker 同步。'
    }

    open.value = false
    const invalidation = invalidateVmQueries(savedId).catch(() => undefined)
    pushToast(successMessage, 'success')
    emit('saved', savedId)
    await invalidation
  } catch (error) {
    const message = messageOf(error, '保存失败，请稍后重试。')
    formError.value = message
    toastError(error)
    void focusFormError()
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <ModalDialog
    v-model:open="open"
    :title="dialogTitle"
    :description="dialogDescription"
    wide
    :busy="submitting"
  >
    <div v-if="!hydrated" ref="dialogBody" class="flex min-h-40 flex-col items-center justify-center gap-3 text-center">
      <template v-if="optionsError">
        <div class="flex items-center gap-2 text-xs font-medium text-danger">
          <AlertCircle class="size-4 shrink-0" />无法加载配置选项：{{ messageOf(optionsError) }}
        </div>
        <Button variant="outline" size="sm" @click="optionsQuery.refetch()">
          <RotateCw />重试
        </Button>
      </template>
      <template v-else>
        <RotateCw class="size-4 animate-spin text-muted-foreground" />
        <span class="text-xs text-muted-foreground">正在加载配置选项…</span>
      </template>
    </div>

    <div v-else ref="dialogBody" class="flex min-w-0 flex-col gap-4">
      <div
        v-if="blockingMessages.length"
        class="flex items-start gap-2.5 rounded-lg border border-danger/15 bg-danger-surface px-3.5 py-3"
        role="alert"
      >
        <AlertCircle class="mt-0.5 size-4 shrink-0 text-danger" :stroke-width="1.8" aria-hidden="true" />
        <ul class="min-w-0 list-disc space-y-1 pl-4 text-xs leading-5 text-danger">
          <li v-for="message in blockingMessages" :key="message" class="[overflow-wrap:anywhere]">{{ message }}</li>
        </ul>
      </div>

      <div
        v-if="formError"
        ref="formErrorEl"
        tabindex="-1"
        class="flex items-start gap-2.5 rounded-lg border border-danger/15 bg-danger-surface px-3.5 py-3 outline-none focus-visible:ring-2 focus-visible:ring-danger/30"
        role="alert"
      >
        <AlertCircle class="mt-0.5 size-4 shrink-0 text-danger" :stroke-width="1.8" aria-hidden="true" />
        <p class="min-w-0 text-xs leading-5 text-danger [overflow-wrap:anywhere]">{{ formError }}</p>
      </div>

      <div v-if="isCreate" class="grid grid-cols-2 gap-2 sm:grid-cols-4">
        <div
          v-for="item in wizardSteps"
          :key="item.step"
          :class="[
            'min-w-0 rounded-lg border px-3 py-2',
            item.step < stage ? 'border-primary/20 bg-primary/5' : item.step === stage ? 'border-primary bg-primary/10' : 'border-border bg-surface-subtle',
          ]"
        >
          <div :class="['text-[11px] font-semibold', item.step <= stage ? 'text-foreground' : 'text-muted-foreground']">{{ item.title }}</div>
          <div class="mt-0.5 truncate text-[10px] text-muted-foreground" :title="item.detail">{{ item.detail }}</div>
        </div>
      </div>

      <section v-show="!isCreate || stage === 1" class="min-w-0 rounded-lg border border-border p-3.5 sm:p-4">
        <h3 data-stage-heading="1" tabindex="-1" class="text-xs font-semibold text-foreground outline-none focus-visible:ring-2 focus-visible:ring-ring/40">1. 选择 Cluster</h3>
        <div v-if="clusterSummary" class="mt-2 grid gap-1.5 text-[11px] text-muted-foreground sm:grid-cols-2 xl:grid-cols-4">
          <span>VMID 范围 <span class="font-medium text-foreground">{{ clusterSummary.vmidRange }}</span></span>
          <span>CPU 类型 <span class="font-medium text-foreground">{{ clusterSummary.cpuNames }}</span></span>
          <span>存储 <span class="font-medium text-foreground">{{ clusterSummary.storageNames }}</span></span>
          <span>网络 <span class="font-medium text-foreground">{{ clusterSummary.bridgeNames }}</span></span>
        </div>
        <label class="mt-3 block">
          <span class="text-xs font-medium text-muted-foreground">Cluster</span>
          <select v-model="clusterKey" :disabled="!isCreate" class="mt-1 h-9 w-full rounded-md border border-input bg-card px-3 text-[13px] text-foreground shadow-xs outline-none transition-colors focus-visible:border-ring focus-visible:ring-2 focus-visible:ring-ring/15 disabled:cursor-not-allowed disabled:opacity-60">
            <option value="" disabled>请选择集群</option>
            <option v-for="cluster in clusters" :key="cluster.key" :value="cluster.key">
              {{ cluster.name }} · CPU: {{ cluster.cpu.map((cpu) => cpu.name).join(' / ') || '无' }}
            </option>
          </select>
        </label>
      </section>

      <section v-show="!isCreate || stage === 2" class="min-w-0 rounded-lg border border-border p-3.5 sm:p-4">
        <h3 data-stage-heading="2" tabindex="-1" class="text-xs font-semibold text-foreground outline-none focus-visible:ring-2 focus-visible:ring-ring/40">2. 选择 CPU / 存储 / 模板</h3>

        <CreateCapacityPanel
          v-if="isCreate"
          class="mt-3"
          :cluster="selectedOverviewCluster"
          :cpu="selectedCpu"
          :storage="selectedStorage"
          :storage-key="storageKey"
          :cpu-cores="cpuCores"
          :memory-gb="memoryGb"
          :disk-gb="diskGb"
          :loading="overviewPending"
          :error="overviewError"
        />

        <div class="mt-3 grid gap-1.5 rounded-lg border border-border bg-surface-subtle p-3 text-[11px] text-muted-foreground sm:grid-cols-2 xl:grid-cols-3">
          <span>配额主体 <span class="font-medium text-foreground">{{ quotaOwnerLabel }}</span></span>
          <span>CPU 核数 <span class="font-medium text-foreground">{{ cpuLimitLabel }}</span></span>
          <span>内存 GB <span class="font-medium text-foreground">{{ memoryLimitLabel }}</span></span>
          <span>磁盘 GB <span class="font-medium text-foreground">{{ diskLimitLabel }}</span></span>
          <span>VM 数量 <span class="font-medium text-foreground">{{ countLimitLabel }}</span></span>
          <span>配置节点 <span class="font-medium text-foreground">{{ nodeLabel }}</span></span>
          <span v-if="limits.exempt" class="sm:col-span-2 xl:col-span-3 text-warning">当前 VM 已超限，不计入目标 owner 配额。</span>
        </div>

        <div class="mt-3 grid gap-3 sm:grid-cols-2">
          <label v-if="showOwnerField" class="block min-w-0">
            <span class="text-xs font-medium text-muted-foreground">Owner</span>
            <Input v-model="owner" class="mt-1 h-9 text-[13px]" placeholder="owner username" autocomplete="off" spellcheck="false" />
          </label>

          <label v-if="!isAdopt" class="block min-w-0">
            <span class="text-xs font-medium text-muted-foreground">Template</span>
            <select v-model="templateVmid" :disabled="isEdit || templatesPending" class="mt-1 h-9 w-full rounded-md border border-input bg-card px-3 text-[13px] text-foreground shadow-xs outline-none transition-colors focus-visible:border-ring focus-visible:ring-2 focus-visible:ring-ring/15 disabled:cursor-not-allowed disabled:opacity-60">
              <option value="" disabled>{{ templateFieldOptions.length ? '请选择模板' : '暂无模板' }}</option>
              <option v-for="item in templateFieldOptions" :key="item.value" :value="item.value">{{ item.label }}</option>
            </select>
          </label>

          <label class="block min-w-0">
            <span class="text-xs font-medium text-muted-foreground">名称</span>
            <Input
              v-model="name"
              class="mt-1 h-9 text-[13px]"
              placeholder="例如 mysql-test"
              title="仅允许字母、数字、连字符和点；每段必须以字母或数字开头和结尾"
              autocomplete="off"
              spellcheck="false"
            />
            <span v-if="nameValidationError" class="mt-1 block text-[11px] leading-4 text-danger [overflow-wrap:anywhere]">{{ nameValidationError }}</span>
          </label>

          <label v-if="isAdopt" class="block min-w-0">
            <span class="text-xs font-medium text-muted-foreground">IP / CIDR</span>
            <Input v-model="ip" class="mt-1 h-9 text-[13px] font-mono" placeholder="10.10.80.11/18" autocomplete="off" spellcheck="false" />
          </label>

          <label class="block min-w-0">
            <span class="text-xs font-medium text-muted-foreground">CPU Type</span>
            <select v-model="cpuKey" :disabled="isEdit || isAdopt" class="mt-1 h-9 w-full rounded-md border border-input bg-card px-3 text-[13px] text-foreground shadow-xs outline-none transition-colors focus-visible:border-ring focus-visible:ring-2 focus-visible:ring-ring/15 disabled:cursor-not-allowed disabled:opacity-60">
              <option value="" disabled>暂无 CPU 类型</option>
              <option v-for="item in cpuFieldOptions" :key="item.value" :value="item.value">{{ item.label }}</option>
            </select>
          </label>

          <label class="block min-w-0">
            <span class="text-xs font-medium text-muted-foreground">CPU 核数</span>
            <Input v-model="cpuCores" type="number" min="1" class="mt-1 h-9 text-[13px]" />
          </label>

          <label class="block min-w-0">
            <span class="text-xs font-medium text-muted-foreground">Memory GB</span>
            <Input v-model="memoryGb" type="number" min="1" class="mt-1 h-9 text-[13px]" />
          </label>

          <label class="block min-w-0">
            <span class="text-xs font-medium text-muted-foreground">Storage Type</span>
            <select v-model="storageKey" :disabled="isEdit" class="mt-1 h-9 w-full rounded-md border border-input bg-card px-3 text-[13px] text-foreground shadow-xs outline-none transition-colors focus-visible:border-ring focus-visible:ring-2 focus-visible:ring-ring/15 disabled:cursor-not-allowed disabled:opacity-60">
              <option value="" disabled>当前节点无可用存储</option>
              <option v-for="item in storageFieldOptions" :key="item.value" :value="item.value">{{ item.label }}</option>
            </select>
          </label>

          <label class="block min-w-0">
            <span class="text-xs font-medium text-muted-foreground">Disk GB</span>
            <Input
              v-model="diskGb"
              type="number"
              :min="isEdit ? originalDiskGb : 20"
              :disabled="isAdopt"
              class="mt-1 h-9 text-[13px]"
            />
          </label>

          <label class="block min-w-0">
            <span class="text-xs font-medium text-muted-foreground">Boot Order</span>
            <select v-model="bootOrder" :disabled="isAdopt" class="mt-1 h-9 w-full rounded-md border border-input bg-card px-3 text-[13px] text-foreground shadow-xs outline-none transition-colors focus-visible:border-ring focus-visible:ring-2 focus-visible:ring-ring/15 disabled:cursor-not-allowed disabled:opacity-60">
              <option value="order=scsi0;ide0">disk first</option>
              <option value="order=ide0;scsi0">cdrom first</option>
            </select>
          </label>
        </div>
      </section>

      <section v-show="!isCreate || stage === 3" class="min-w-0 rounded-lg border border-border p-3.5 sm:p-4">
        <h3 data-stage-heading="3" tabindex="-1" class="text-xs font-semibold text-foreground outline-none focus-visible:ring-2 focus-visible:ring-ring/40">3. 网络 / 安全组</h3>
        <div v-if="selectedBridgeInfo" class="mt-2 flex flex-wrap gap-x-4 gap-y-1 text-[11px] text-muted-foreground">
          <span>Network <span class="font-medium text-foreground">{{ selectedBridgeInfo.key }}</span></span>
          <span>UESTC <span class="font-medium text-foreground">{{ selectedBridgeInfo.uestc }}</span></span>
          <span>IPv4 <span class="font-medium text-foreground">{{ selectedBridgeInfo.ipv4 }}</span></span>
        </div>
        <div class="mt-3 grid gap-3 sm:grid-cols-2">
          <label class="block min-w-0">
            <span class="text-xs font-medium text-muted-foreground">Network</span>
            <select v-model="bridgeKey" :disabled="isEdit || isAdopt" class="mt-1 h-9 w-full rounded-md border border-input bg-card px-3 text-[13px] text-foreground shadow-xs outline-none transition-colors focus-visible:border-ring focus-visible:ring-2 focus-visible:ring-ring/15 disabled:cursor-not-allowed disabled:opacity-60">
              <option value="" disabled>暂无网络桥接</option>
              <option v-for="item in bridgeFieldOptions" :key="item.value" :value="item.value">{{ item.label }}</option>
            </select>
          </label>

          <label class="block min-w-0">
            <span class="text-xs font-medium text-muted-foreground">Security Group</span>
            <select v-model="securityGroupName" class="mt-1 h-9 w-full rounded-md border border-input bg-card px-3 text-[13px] text-foreground shadow-xs outline-none transition-colors focus-visible:border-ring focus-visible:ring-2 focus-visible:ring-ring/15 disabled:cursor-not-allowed disabled:opacity-60">
              <option value="" disabled>{{ securityGroupPlaceholder }}</option>
              <option v-for="item in securityGroupFieldOptions" :key="item.value" :value="item.value">{{ item.label }}</option>
            </select>
          </label>

          <label class="flex min-h-9 items-center gap-2.5 py-1 sm:col-span-2">
            <input
              type="checkbox"
              class="size-4 shrink-0 rounded border-input accent-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:ring-offset-1 focus-visible:ring-offset-popover"
              :checked="effectiveUestc"
              :disabled="forceUestc"
              @change="toggleUestc"
            />
            <span class="text-xs text-foreground">UESTC内网访问限制(建议开启)</span>
          </label>
        </div>
      </section>

      <section v-show="!isCreate || stage === 4" class="min-w-0 rounded-lg border border-border p-3.5 sm:p-4">
        <h3 data-stage-heading="4" tabindex="-1" class="text-xs font-semibold text-foreground outline-none focus-visible:ring-2 focus-visible:ring-ring/40">4. 访问与共享</h3>

        <div class="mt-3">
          <div class="text-xs font-medium text-muted-foreground">SSH Keys</div>
          <div v-if="keysPending && !keysLoaded" class="mt-2 rounded-lg border border-border bg-surface-subtle px-3 py-3 text-[11px] text-muted-foreground">
            正在加载 SSH Key…
          </div>
          <div v-else-if="keysError" class="mt-2 rounded-lg border border-danger/15 bg-danger-surface px-3 py-3 text-[11px] text-danger">
            无法加载 SSH Key：{{ messageOf(keysError) }}
          </div>
          <div v-else-if="availableKeys.length === 0" class="mt-2 rounded-lg border border-border bg-surface-subtle px-3 py-3 text-[11px] text-muted-foreground">
            {{ adminDataScope && targetOwner ? `${targetOwner} 的 ` : '' }}没有可选 SSH Key。
          </div>
          <div v-else class="scrollbar-thin mt-2 max-h-48 divide-y divide-border overflow-y-auto rounded-lg border border-border">
            <label
              v-for="key in availableKeys"
              :key="key.id"
              class="flex cursor-pointer items-start gap-2.5 px-3 py-2.5 transition-colors hover:bg-surface-hover"
            >
              <input
                type="checkbox"
                class="mt-0.5 size-4 shrink-0 rounded border-input accent-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:ring-offset-1 focus-visible:ring-offset-popover"
                :checked="selectedKeyIds.includes(key.id)"
                @change="toggleKey(key.id, $event)"
              />
              <span class="min-w-0 flex-1">
                <span class="block truncate text-xs font-medium text-foreground">{{ adminDataScope ? `${key.owner_username} / ${key.name}` : key.name }}</span>
                <span class="mt-0.5 block truncate font-mono text-[10px] text-muted-foreground" :title="key.public_key">{{ shortKey(key.public_key) }}</span>
              </span>
            </label>
          </div>
        </div>

        <div v-if="quotaExemptEditable" class="mt-3">
          <label class="flex items-start gap-2">
            <input
              v-model="quotaExempt"
              type="checkbox"
              class="mt-0.5 size-4 shrink-0 rounded border-input accent-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:ring-offset-1 focus-visible:ring-offset-popover"
            />
            <span class="min-w-0">
              <span class="block text-xs font-medium text-foreground">配额豁免（quota_exempt）</span>
              <span class="mt-0.5 block text-[11px] leading-4 text-muted-foreground">勾选后允许超过集群选项上限，且不计入目标 owner 配额；仅管理员可用。</span>
            </span>
          </label>
        </div>

        <div class="mt-3 grid gap-3 sm:grid-cols-2">
          <label class="block min-w-0">
            <span class="text-xs font-medium text-muted-foreground">Password</span>
            <Input v-model="password" type="password" class="mt-1 h-9 text-[13px]" autocomplete="new-password" placeholder="留空则随机生成或保持不变" />
          </label>
        </div>

        <label class="mt-3 block">
          <span class="text-xs font-medium text-muted-foreground">Shared Usernames</span>
          <textarea
            v-model="sharedText"
            rows="3"
            placeholder="one username per line"
            class="mt-1 w-full resize-y rounded-md border border-input bg-card px-3 py-2 text-[13px] text-foreground shadow-xs transition-colors placeholder:text-muted-foreground focus-visible:border-ring focus-visible:ring-2 focus-visible:ring-ring/15 focus-visible:outline-none"
          />
        </label>

        <p class="mt-2 text-[11px] leading-4 text-muted-foreground">
          共享用户只影响管理权，不影响资源归属；启动顺序仅在 disk first / cdrom first 两种组合里选。
        </p>
      </section>
    </div>

    <template #footer>
      <Button variant="ghost" size="sm" :disabled="submitting" @click="open = false">取消</Button>
      <template v-if="isCreate">
        <Button v-if="stage > 1" variant="ghost" size="sm" :disabled="submitting" @click="prevStage">上一步</Button>
        <Button v-if="stage < 4" size="sm" :disabled="submitting || !stageReady(stage)" @click="nextStage">下一步</Button>
      </template>
      <Button
        v-if="!isCreate || stage === 4"
        size="sm"
        :disabled="!canSave"
        @click="submit"
      >
        <RotateCw v-if="submitting" class="animate-spin" />保存
      </Button>
    </template>
  </ModalDialog>
</template>
