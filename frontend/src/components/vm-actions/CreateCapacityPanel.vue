<script setup lang="ts">
import { computed } from 'vue'
import { AlertTriangle, CheckCircle2, Info, MapPin, RotateCw } from '@lucide/vue'
import { useOverviewClock } from '@/composables/useClusterOverview'
import { calculateCreateCapacity, NODE_SAMPLE_STALE_AFTER, STORAGE_SAMPLE_STALE_AFTER, sampleState } from '@/lib/cluster-capacity'
import { formatBytes } from '@/lib/format'
import type { ClusterOverviewCluster, OptionItem } from '@/lib/types'

const props = defineProps<{
  cluster: ClusterOverviewCluster | null
  cpu: OptionItem | null
  storage: OptionItem | null
  storageKey: string
  cpuCores: string
  memoryGb: string
  diskGb: string
  loading: boolean
  error?: unknown
}>()

const now = useOverviewClock()
const capacity = computed(() => calculateCreateCapacity(props.cluster, props.cpu, props.storage, props.storageKey))
const nodesState = computed(() => props.cluster ? sampleState(props.cluster.nodes_at, NODE_SAMPLE_STALE_AFTER, now.value) : 'unknown')
const storageState = computed(() => props.cluster ? sampleState(props.cluster.storage_at, STORAGE_SAMPLE_STALE_AFTER, now.value) : 'unknown')
const storageKind = computed(() => {
  const records = capacity.value.storageRecords
  if (!records.length) return '存储'
  return records.every((item) => item.shared) ? '共享存储' : '本地存储'
})
const errorMessage = computed(() => props.error instanceof Error ? props.error.message : String(props.error || ''))
const availableNodeNames = computed(() => capacity.value.nodes.map((node) => node.name))

function positiveNumber(value: string): number | null {
  const parsed = Number(value)
  return Number.isFinite(parsed) && parsed > 0 ? parsed : null
}

const requested = computed(() => ({
  cpu: positiveNumber(props.cpuCores),
  memory: positiveNumber(props.memoryGb),
  disk: positiveNumber(props.diskGb),
}))
const samplesFresh = computed(() => nodesState.value === 'fresh' && storageState.value === 'fresh')
const availabilityState = computed(() => {
  if (nodesState.value === 'unknown' || storageState.value === 'unknown') return 'unknown'
  if (nodesState.value === 'stale' || storageState.value === 'stale') return 'stale'
  return 'fresh'
})
const availabilityQualifier = computed(() => availabilityState.value === 'unknown'
  ? '（采样未知）'
  : availabilityState.value === 'stale' ? '（上次采样）' : '')
const availableNodesClass = computed(() => availabilityState.value === 'fresh'
  ? 'text-foreground'
  : availabilityState.value === 'stale' ? 'text-warning' : 'text-muted-foreground')
const noAvailableMessage = computed(() => {
  if (availabilityState.value === 'unknown') return '采样未知，已有记录中没有共同可用的在线节点，不能判断当前状态。'
  if (availabilityState.value === 'stale') return '上次采样没有共同可用的在线节点，请刷新确认当前状态。'
  return '所选 CPU 类型与存储没有共同可用的在线节点。'
})
const nodeAssessments = computed<Array<'fits' | 'short' | 'unknown' | null>>(() => {
  const { cpu, memory, disk } = requested.value
  if (!samplesFresh.value || (cpu === null && memory === null && disk === null)) {
    return capacity.value.nodes.map(() => null)
  }
  return capacity.value.nodes.map((node) => {
    const diskBytes = capacity.value.sharedStorage
      ? capacity.value.sharedStorage.storageBytes
      : node.localStorageBytes
    const checks: Array<boolean | null> = [
      cpu === null ? true : node.cpuCores === null ? null : cpu <= node.cpuCores,
      memory === null ? true : node.memoryBytes === null ? null : memory * 1024 ** 3 <= node.memoryBytes,
      memory === null ? true : node.memoryFreeBytes === null ? null : memory * 1024 ** 3 <= node.memoryFreeBytes,
      disk === null ? true : diskBytes === null ? null : disk * 1024 ** 3 <= diskBytes,
    ]
    if (checks.some((check) => check === false)) return 'short'
    if (checks.some((check) => check === null)) return 'unknown'
    return 'fits'
  })
})
const memoryShortNodes = computed(() => {
  const memory = requested.value.memory
  if (nodesState.value !== 'fresh' || memory === null) return []
  const requestedBytes = memory * 1024 ** 3
  return capacity.value.nodes
    .filter((node) => node.memoryFreeBytes !== null && requestedBytes > node.memoryFreeBytes)
    .map((node) => node.name)
})
const fittingNodes = computed(() => capacity.value.nodes
  .filter((_, index) => nodeAssessments.value[index] === 'fits')
  .map((node) => node.name))
const showShortage = computed(() => capacity.value.nodes.length > 0
  && nodeAssessments.value.every((assessment) => assessment === 'short'))
const showUnknownAssessment = computed(() => fittingNodes.value.length === 0
  && nodeAssessments.value.some((assessment) => assessment === 'unknown'))
const requestSummary = computed(() => {
  const { cpu, memory, disk } = requested.value
  const parts: string[] = []
  if (cpu !== null) parts.push(`CPU 申请 ${cpu} 核`)
  if (memory !== null) parts.push(`内存申请 ${memory} GB`)
  if (disk !== null) parts.push(`磁盘申请 ${disk} GB`)
  return parts.join('、')
})

function stateLabel(kind: string, state: 'fresh' | 'stale' | 'unknown') {
  return `${kind}${state === 'fresh' ? '采样正常' : state === 'stale' ? '采样过期' : '采样未知'}`
}
</script>

<template>
  <section class="rounded-lg border border-primary/15 bg-primary/[0.035] p-3" aria-label="创建位置参考" data-testid="create-capacity">
    <div class="flex flex-wrap items-center gap-2">
      <MapPin class="size-3.5 text-primary" />
      <h4 class="text-xs font-semibold text-foreground">创建位置参考</h4>
      <span class="text-[11px] text-muted-foreground">{{ cpu?.name || 'CPU 类型未选择' }} × {{ storage?.name || '存储未选择' }}</span>
      <div class="ml-auto flex flex-wrap gap-1.5 text-[11px]">
        <span v-if="loading && !cluster" class="inline-flex items-center gap-1 text-muted-foreground"><RotateCw class="size-3 animate-spin" />正在加载</span>
        <template v-else-if="cluster">
          <span :class="nodesState === 'fresh' ? 'text-success' : 'text-warning'">{{ stateLabel('节点', nodesState) }}</span>
          <span :class="storageState === 'fresh' ? 'text-success' : 'text-warning'">{{ stateLabel('存储', storageState) }}</span>
        </template>
      </div>
    </div>

    <div v-if="error && !cluster" class="mt-2 flex items-start gap-2 text-[11px] leading-5 text-warning" role="status">
      <AlertTriangle class="mt-0.5 size-3.5 shrink-0" />容量参考暂时不可用（{{ errorMessage }}）。仍可继续创建，由平台最终调度。
    </div>
    <div v-else-if="!cluster" class="mt-2 flex items-start gap-2 text-[11px] leading-5 text-muted-foreground" role="status">
      <RotateCw v-if="loading" class="mt-0.5 size-3.5 shrink-0 animate-spin" />{{ loading ? '正在加载容量参考，暂不做可用性判断。' : '暂无容量参考，仍可继续创建，由平台最终调度。' }}
    </div>
    <template v-else>
      <div v-if="error" class="mt-2 flex items-start gap-2 text-[11px] leading-5 text-warning" role="status">
        <AlertTriangle class="mt-0.5 size-3.5 shrink-0" />本次容量刷新失败，当前展示上次成功结果：{{ errorMessage }}
      </div>
      <div class="mt-2 flex flex-wrap items-center gap-x-3 gap-y-1 text-[11px] leading-5 text-muted-foreground">
        <span>共同可用节点 <span class="font-medium" :class="availableNodesClass">{{ availableNodeNames.length ? availableNodeNames.join('、') : '暂无' }}</span><span v-if="availabilityQualifier" :class="availableNodesClass">{{ availabilityQualifier }}</span></span>
        <span v-if="capacity.unavailableNodes.length" class="text-warning">未计入 {{ capacity.unavailableNodes.join('、') }}</span>
        <span v-if="capacity.storageRecords.length">{{ storageKind }}</span>
      </div>

      <ul v-if="capacity.nodes.length" class="mt-2 grid gap-2">
        <li v-for="(node, index) in capacity.nodes" :key="node.name" :data-capacity-node="node.name" class="rounded-md border border-border bg-card px-2.5 py-2">
          <div class="flex flex-wrap items-center justify-between gap-x-2 gap-y-1">
            <span class="text-xs font-semibold text-foreground">{{ node.name }}</span>
            <span v-if="nodeAssessments[index] === 'fits'" class="text-[11px] font-medium text-success">同节点可满足</span>
            <span v-else-if="nodeAssessments[index] === 'short'" class="text-[11px] font-medium text-warning">参考不足</span>
            <span v-else-if="nodeAssessments[index] === 'unknown'" class="text-[11px] text-muted-foreground">余量未知</span>
          </div>
          <div v-if="node.cpuModel" class="mt-0.5 text-[11px] leading-4 text-muted-foreground [overflow-wrap:anywhere]">实际 CPU {{ node.cpuModel }}</div>
          <dl class="mt-1.5 grid grid-cols-2 gap-2" :class="capacity.sharedStorage ? 'sm:grid-cols-3' : 'sm:grid-cols-4'">
            <div class="min-w-0">
              <dt class="text-[11px] leading-4 text-muted-foreground">CPU 静态余量</dt>
              <dd class="mt-0.5 text-xs font-semibold tabular-nums">{{ node.cpuCores ?? '—' }}<span v-if="node.cpuCores !== null" class="font-normal text-muted-foreground"> 核</span></dd>
            </div>
            <div class="min-w-0">
              <dt class="text-[11px] leading-4 text-muted-foreground">内存静态余量</dt>
              <dd class="mt-0.5 text-xs font-semibold tabular-nums">{{ formatBytes(node.memoryBytes) }}</dd>
            </div>
            <div class="min-w-0">
              <dt class="text-[11px] leading-4 text-muted-foreground">内存采样空闲</dt>
              <dd class="mt-0.5 text-xs font-semibold tabular-nums">{{ formatBytes(node.memoryFreeBytes) }}</dd>
            </div>
            <div v-if="!capacity.sharedStorage" class="min-w-0">
              <dt class="text-[11px] leading-4 text-muted-foreground">本地盘实余</dt>
              <dd class="mt-0.5 text-xs font-semibold tabular-nums">{{ formatBytes(node.localStorageBytes) }}</dd>
            </div>
          </dl>
        </li>
      </ul>

      <div v-if="capacity.sharedStorage" class="mt-2 flex flex-wrap items-center justify-between gap-x-3 gap-y-1 rounded-md border border-border bg-card px-2.5 py-2 text-xs">
        <span class="text-muted-foreground">共享存储 {{ capacity.sharedStorage.name }}</span>
        <span>共享盘实余 <strong class="font-semibold tabular-nums">{{ formatBytes(capacity.sharedStorage.storageBytes) }}</strong></span>
      </div>

      <div v-if="capacity.storageRecords.length && !capacity.nodes.length" class="mt-2 flex items-start gap-2 rounded-md border border-border bg-card px-2.5 py-2 text-[11px] leading-5 text-muted-foreground" role="status">
        <Info class="mt-0.5 size-3.5 shrink-0" />{{ noAvailableMessage }}符合配额等要求时仍可提交，由平台最终调度。
      </div>
      <div v-else-if="!samplesFresh && capacity.storageRecords.length" class="mt-2 flex items-start gap-2 text-[11px] leading-5 text-muted-foreground" role="status">
        <Info class="mt-0.5 size-3.5 shrink-0" />采样过期或未知，仅展示已有余量，不判断是否可满足。
      </div>
      <div v-if="memoryShortNodes.length" class="mt-2 flex items-start gap-2 rounded-md border border-warning/20 bg-warning-surface px-2.5 py-2 text-[11px] leading-5 text-warning" role="status" data-testid="memory-shortage">
        <AlertTriangle class="mt-0.5 size-3.5 shrink-0" />当前内存不足：{{ memoryShortNodes.join('、') }} 的采样空闲小于申请值。符合配额等要求时仍可提交，由平台最终调度。
      </div>
      <div v-if="fittingNodes.length" class="mt-2 flex items-start gap-2 text-[11px] leading-5 text-success" role="status">
        <CheckCircle2 class="mt-0.5 size-3.5 shrink-0" />同节点参考可满足：{{ fittingNodes.join('、') }}。符合配额等要求时仍可提交，由平台最终调度。
      </div>
      <div v-else-if="showShortage" class="mt-2 flex items-start gap-2 rounded-md border border-warning/20 bg-warning-surface px-2.5 py-2 text-[11px] leading-5 text-warning" role="status">
        <AlertTriangle class="mt-0.5 size-3.5 shrink-0" />
        <div><span class="font-semibold">参考余量不足：</span>{{ requestSummary }}，没有单个候选节点可同时满足。符合配额等要求时仍可提交，由平台最终调度。</div>
      </div>
      <div v-else-if="showUnknownAssessment" class="mt-2 flex items-start gap-2 text-[11px] leading-5 text-muted-foreground" role="status">
        <Info class="mt-0.5 size-3.5 shrink-0" />部分候选节点余量未知，无法对所有节点作出同节点可满足或不足结论。
      </div>
      <p class="mt-2 flex items-start gap-1.5 text-[11px] leading-5 text-muted-foreground">
        <Info class="mt-0.5 size-3.5 shrink-0" />余量按同一节点估算，仅供参考；采样异常时请刷新，最终以平台调度为准。
      </p>
    </template>
    <div v-if="cluster && !error" class="sr-only"><CheckCircle2 />容量参考已加载</div>
  </section>
</template>
