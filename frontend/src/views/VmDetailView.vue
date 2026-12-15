<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { useQuery } from '@tanstack/vue-query'
import {
  AlertTriangle,
  ArrowLeft,
  Check,
  Copy,
  Cpu,
  Globe,
  HardDrive,
  ListChecks,
  MemoryStick,
  Network,
  Server,
  Users,
} from '@lucide/vue'
import { Button, buttonVariants } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import StatePanel from '@/components/feedback/StatePanel.vue'
import StatusBadge from '@/components/status/StatusBadge.vue'
import MetricCard from '@/components/vm-detail/MetricCard.vue'
import ResourceTrends from '@/components/vm-detail/ResourceTrends.vue'
import TaskQueue from '@/components/vm-detail/TaskQueue.vue'
import InfoRow from '@/components/vm-detail/InfoRow.vue'
import VmDetailSkeleton from '@/components/vm-detail/VmDetailSkeleton.vue'
import { SERIES_COLORS, trendRangeMeta, type TrendRange } from '@/components/vm-detail/trend'
import { currentUser, getVM, parseDemoScenario, type DemoScenario, type VMMetricPoint } from '@/lib/mock-data'
import { clusterLabels, displayVmName, formatDateTime, formatPercent, formatRate, powerFrom } from '@/lib/format'

const route = useRoute()
const router = useRouter()

const scenario = computed<DemoScenario>(() => parseDemoScenario(route.query.scenario))
const vmId = computed(() => Number(route.params.id))
const validId = computed(() => Number.isInteger(vmId.value) && vmId.value > 0)

const { data, isPending, isError, error, refetch } = useQuery({
  queryKey: computed(() => ['vm-detail', vmId.value, scenario.value] as const),
  queryFn: () => getVM(vmId.value, scenario.value),
  enabled: validId,
  retry: false,
})

const vm = computed(() => data.value ?? null)
const errorMessage = computed(() => error.value?.message || '暂时无法读取虚拟机详情，请稍后重试。')

const displayName = computed(() => (vm.value ? displayVmName(vm.value) : ''))
const nodeName = computed(() => vm.value?.node || vm.value?.target_node || '未分配')
const clusterName = computed(() => {
  const key = vm.value?.cluster_key
  if (!key) return '—'
  return clusterLabels[key] ?? key
})

const cpuKeyLabels: Record<string, string> = {
  intel: 'Intel',
  epyc: 'AMD EPYC',
}

const range = ref<TrendRange>('6h')
const rangeMeta = computed(() => trendRangeMeta(range.value))

const metricHistory = computed<VMMetricPoint[]>(() => vm.value?.metrics_history ?? [])
const sortedHistory = computed<VMMetricPoint[]>(() =>
  [...metricHistory.value].sort((a, b) => new Date(a.time).getTime() - new Date(b.time).getTime()),
)
const visiblePoints = computed<VMMetricPoint[]>(() => sortedHistory.value.slice(-rangeMeta.value.points))
const latestPoint = computed<VMMetricPoint | null>(() => {
  const points = sortedHistory.value
  return points.length > 0 ? points[points.length - 1]! : null
})

const tasks = computed(() => vm.value?.tasks ?? [])
const taskSummary = computed(() => {
  const count = tasks.value.length
  return count > 0 ? `共 ${count} 个任务 · 最近优先` : '生命周期任务记录'
})

function peakOf(points: VMMetricPoint[], pick: (point: VMMetricPoint) => number | undefined): number | null {
  let peak: number | null = null
  for (const point of points) {
    const value = pick(point)
    if (typeof value === 'number' && Number.isFinite(value)) {
      peak = peak === null ? value : Math.max(peak, value)
    }
  }
  return peak
}

const peakMetrics = computed(() => ({
  cpu: peakOf(visiblePoints.value, (point) => point.cpu),
  network: peakOf(visiblePoints.value, (point) => point.network),
}))

function percentParts(value: number | null | undefined): { value: string; unit: string } {
  if (typeof value !== 'number' || !Number.isFinite(value)) return { value: '—', unit: '' }
  return { value: (value * 100).toFixed(1), unit: '%' }
}

function rateParts(value: number | null | undefined): { value: string; unit: string } {
  if (typeof value !== 'number' || !Number.isFinite(value)) return { value: '—', unit: '' }
  const formatted = formatRate(value)
  const separator = formatted.lastIndexOf(' ')
  if (separator === -1) return { value: formatted, unit: '' }
  return { value: formatted.slice(0, separator), unit: formatted.slice(separator + 1) }
}

const metricCards = computed(() => {
  const model = vm.value
  if (!model) return []
  const latest = latestPoint.value
  const rangeName = rangeMeta.value.name
  const cpu = percentParts(latest?.cpu)
  const memory = percentParts(latest?.memory)
  const disk = rateParts(latest?.disk_io)
  const network = rateParts(latest?.network)
  const memoryUsed = latest && Number.isFinite(latest.memory)
    ? `${(latest.memory * model.config.memory_gb).toFixed(1)} GB / ${model.config.memory_gb} GB`
    : null

  return [
    {
      key: 'cpu',
      label: 'CPU 使用率',
      icon: Cpu,
      accent: SERIES_COLORS.cpu,
      value: cpu.value,
      unit: cpu.unit,
      empty: !latest,
      meta: latest ? `最近 ${rangeName}峰值 ${formatPercent(peakMetrics.value.cpu)}` : '等待首次采集',
    },
    {
      key: 'memory',
      label: '内存使用率',
      icon: MemoryStick,
      accent: SERIES_COLORS.memory,
      value: memory.value,
      unit: memory.unit,
      empty: !latest,
      meta: memoryUsed ? `已用约 ${memoryUsed}` : '等待首次采集',
    },
    {
      key: 'disk',
      label: '磁盘 IO',
      icon: HardDrive,
      accent: SERIES_COLORS.disk,
      value: disk.value,
      unit: disk.unit,
      empty: !latest,
      meta: latest ? `读 ${formatRate(latest.disk_read)} · 写 ${formatRate(latest.disk_write)}` : '等待首次采集',
    },
    {
      key: 'network',
      label: '网络吞吐',
      icon: Network,
      accent: SERIES_COLORS.network,
      value: network.value,
      unit: network.unit,
      empty: !latest,
      meta: latest ? `最近 ${rangeName}峰值 ${formatRate(peakMetrics.value.network)}` : '等待首次采集',
    },
  ]
})

function retryFromError() {
  if (!('scenario' in route.query)) {
    void refetch()
    return
  }
  const nextQuery = { ...route.query }
  delete nextQuery.scenario
  void router.replace({ query: nextQuery })
}

function goBackToList() {
  void router.push('/vms')
}

type CopyState = 'idle' | 'copied' | 'failed'
const copyState = ref<CopyState>('idle')
let copyTimer: ReturnType<typeof setTimeout> | undefined

const copyLabel = computed(() => (
  copyState.value === 'copied' ? '已复制' : copyState.value === 'failed' ? '复制失败' : '复制'
))

const copyAnnouncement = computed(() => {
  if (copyState.value === 'copied') return 'IP 地址已复制到剪贴板'
  if (copyState.value === 'failed') return '复制失败，请手动选择 IP 地址复制'
  return ''
})

async function writeClipboard(text: string): Promise<boolean> {
  if (navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(text)
      return true
    } catch {
      // Fall back to the legacy copy path below.
    }
  }
  const textarea = document.createElement('textarea')
  textarea.value = text
  textarea.setAttribute('readonly', '')
  textarea.style.position = 'fixed'
  textarea.style.top = '-9999px'
  textarea.style.opacity = '0'
  document.body.appendChild(textarea)
  textarea.select()
  try {
    return document.execCommand('copy')
  } catch {
    return false
  } finally {
    document.body.removeChild(textarea)
  }
}

async function copyIp() {
  const ip = vm.value?.ip
  if (!ip) return
  const ok = await writeClipboard(ip)
  copyState.value = ok ? 'copied' : 'failed'
  if (copyTimer) clearTimeout(copyTimer)
  copyTimer = setTimeout(() => {
    copyState.value = 'idle'
    copyTimer = undefined
  }, 2000)
}

watch(vmId, () => {
  copyState.value = 'idle'
  if (copyTimer) {
    clearTimeout(copyTimer)
    copyTimer = undefined
  }
})

onBeforeUnmount(() => {
  if (copyTimer) clearTimeout(copyTimer)
})
</script>

<template>
  <div class="page-container">
    <div class="mx-auto flex w-full max-w-[1180px] min-w-0 flex-col gap-5">
      <div>
        <RouterLink to="/vms" :class="[buttonVariants({ variant: 'ghost', size: 'sm' }), '-ml-2']">
          <ArrowLeft />返回虚拟机列表
        </RouterLink>
      </div>

      <div v-if="!validId" class="panel">
        <StatePanel
          type="error"
          title="无法识别虚拟机 ID"
          :description="`地址中的 ID“${String(route.params.id ?? '')}”不是有效的数字标识，请从虚拟机列表重新进入。`"
          retry-label="返回列表"
          @retry="goBackToList"
        />
      </div>

      <VmDetailSkeleton v-else-if="isPending" />

      <div v-else-if="isError" class="panel">
        <StatePanel
          type="error"
          title="无法加载虚拟机详情"
          :description="errorMessage"
          retry-label="重新加载"
          @retry="retryFromError"
        >
          <p v-if="scenario === 'error'" class="mt-3 text-[11px] text-muted-foreground">重试将清除地址中的场景参数并重新加载默认数据。</p>
        </StatePanel>
      </div>

      <template v-else-if="vm">
        <header class="min-w-0 border-b border-border pb-6">
          <div class="flex flex-wrap items-center gap-2">
            <StatusBadge kind="power" :state="powerFrom(vm)" />
            <StatusBadge kind="sync" :state="vm.sync_state" />
          </div>
          <h1 class="page-title mt-3 [overflow-wrap:anywhere]">{{ displayName }}</h1>
          <div class="mt-3 flex flex-wrap items-center gap-x-5 gap-y-2 text-xs text-muted-foreground">
            <span class="inline-flex items-center gap-1.5">
              <span>VMID</span><span class="font-mono font-medium text-foreground">{{ vm.vmid }}</span>
            </span>
            <span class="inline-flex items-center gap-1.5">
              <span>节点</span><span class="font-medium text-foreground">{{ nodeName }}</span>
            </span>
            <span class="inline-flex items-center gap-1.5">
              <span>集群</span><span class="font-medium text-foreground">{{ clusterName }}</span>
            </span>
            <span class="inline-flex items-center gap-1.5">
              <span>归属</span><span class="font-medium text-foreground">{{ vm.owner_username }}</span>
            </span>
          </div>

          <div
            v-if="vm.sync_state === 'failed' && vm.sync_error"
            class="mt-5 flex items-start gap-2.5 rounded-lg border border-danger/15 bg-danger-surface px-3.5 py-3"
          >
            <AlertTriangle class="mt-0.5 size-4 shrink-0 text-danger" :stroke-width="1.8" aria-hidden="true" />
            <div class="min-w-0">
              <p class="text-xs font-medium text-danger">配置同步失败</p>
              <p class="mt-0.5 text-xs leading-5 text-danger [overflow-wrap:anywhere]">{{ vm.sync_error }}</p>
            </div>
          </div>
        </header>

        <section aria-label="最新资源指标" class="grid min-w-0 gap-3 sm:grid-cols-2 xl:grid-cols-4">
          <MetricCard
            v-for="card in metricCards"
            :key="card.key"
            :label="card.label"
            :icon="card.icon"
            :accent="card.accent"
            :value="card.value"
            :unit="card.unit"
            :meta="card.meta"
            :empty="card.empty"
          />
        </section>

        <ResourceTrends v-model:range="range" :points="visiblePoints" :has-history="sortedHistory.length > 0" />

        <div class="grid min-w-0 gap-4 sm:gap-5 md:grid-cols-2 xl:grid-cols-3">
          <section class="panel min-w-0 p-4 sm:p-5">
            <div class="mb-3 flex items-center gap-2.5">
              <span class="flex size-7 shrink-0 items-center justify-center rounded-md border border-border bg-surface-subtle text-muted-foreground">
                <Server class="size-3.5" :stroke-width="1.8" aria-hidden="true" />
              </span>
              <h2 class="text-[13px] font-semibold tracking-[-0.01em] text-foreground">实例配置</h2>
            </div>
            <dl class="m-0">
              <InfoRow label="vCPU">{{ vm.config.cpu_cores }} 核 · {{ cpuKeyLabels[vm.config.cpu_key] ?? vm.config.cpu_key }}</InfoRow>
              <InfoRow label="内存">{{ vm.config.memory_gb }} GB</InfoRow>
              <InfoRow label="系统盘">{{ vm.config.disk_gb }} GB</InfoRow>
              <InfoRow label="存储池" mono>{{ vm.config.storage_key }}</InfoRow>
              <InfoRow label="操作系统">{{ vm.config.os }}</InfoRow>
              <InfoRow label="模板 VMID" mono>{{ vm.config.template_vmid }}</InfoRow>
              <InfoRow label="启动顺序" mono>{{ vm.config.boot_order }}</InfoRow>
            </dl>
          </section>

          <section class="panel min-w-0 p-4 sm:p-5">
            <div class="mb-3 flex items-center gap-2.5">
              <span class="flex size-7 shrink-0 items-center justify-center rounded-md border border-border bg-surface-subtle text-muted-foreground">
                <Globe class="size-3.5" :stroke-width="1.8" aria-hidden="true" />
              </span>
              <h2 class="text-[13px] font-semibold tracking-[-0.01em] text-foreground">网络与安全</h2>
            </div>
            <dl class="m-0">
              <InfoRow label="IP 地址">
                <div class="flex flex-wrap items-center gap-2">
                  <code class="font-mono text-[12px] text-foreground">{{ vm.ip }}</code>
                  <Button
                    variant="outline"
                    size="sm"
                    class="h-7 px-2 text-[11px]"
                    aria-label="复制 IP 地址"
                    @click="copyIp"
                  >
                    <Check v-if="copyState === 'copied'" /><Copy v-else />{{ copyLabel }}
                  </Button>
                </div>
              </InfoRow>
              <InfoRow label="网络桥接" mono>{{ vm.config.bridge_key }}</InfoRow>
              <InfoRow label="网关" mono>{{ vm.config.gateway }}</InfoRow>
              <InfoRow label="安全组">{{ vm.security_group_name }}</InfoRow>
              <InfoRow label="网络限制">
                <span v-if="vm.uestc_restricted" class="inline-flex items-center gap-1.5 text-warning">
                  <span class="size-1.5 rounded-full bg-warning" aria-hidden="true" />受 UESTC 限制
                </span>
                <span v-else class="text-muted-foreground">无限制</span>
              </InfoRow>
            </dl>
            <span class="sr-only" aria-live="polite">{{ copyAnnouncement }}</span>
          </section>

          <section class="panel min-w-0 p-4 sm:p-5 md:col-span-2 xl:col-span-1">
            <div class="mb-3 flex items-center gap-2.5">
              <span class="flex size-7 shrink-0 items-center justify-center rounded-md border border-border bg-surface-subtle text-muted-foreground">
                <Users class="size-3.5" :stroke-width="1.8" aria-hidden="true" />
              </span>
              <h2 class="text-[13px] font-semibold tracking-[-0.01em] text-foreground">归属与同步</h2>
            </div>
            <dl class="m-0">
              <InfoRow label="所有者">
                {{ vm.owner_username }}<span v-if="vm.owner_username === currentUser.username" class="ml-1.5 text-[11px] text-muted-foreground">（当前账号）</span>
              </InfoRow>
              <InfoRow label="共享用户">
                <div v-if="vm.shared_usernames.length" class="flex flex-wrap gap-1">
                  <Badge v-for="user in vm.shared_usernames" :key="user" variant="secondary">{{ user }}</Badge>
                </div>
                <span v-else class="text-muted-foreground">未共享</span>
              </InfoRow>
              <InfoRow label="SSH 公钥">
                <div v-if="vm.sshkeys.length" class="flex flex-wrap gap-1">
                  <Badge v-for="key in vm.sshkeys" :key="key" variant="secondary" class="font-mono text-[10px]">{{ key }}</Badge>
                </div>
                <span v-else class="text-muted-foreground">未绑定</span>
              </InfoRow>
              <InfoRow label="同步状态">
                <StatusBadge kind="sync" :state="vm.sync_state" />
              </InfoRow>
              <InfoRow label="纳管状态">
                <span class="inline-flex items-center gap-1.5">
                  <span :class="['size-1.5 rounded-full', vm.managed ? 'bg-success' : 'bg-zinc-400']" aria-hidden="true" />{{ vm.managed ? '已纳管' : '未纳管' }}
                </span>
              </InfoRow>
              <InfoRow label="配额策略">{{ vm.quota_exempt ? '豁免配额' : '遵循配额' }}</InfoRow>
              <InfoRow label="配置版本" mono>v{{ vm.version }}</InfoRow>
              <InfoRow label="创建时间"><span class="metric-number">{{ formatDateTime(vm.created_at) }}</span></InfoRow>
              <InfoRow label="更新时间"><span class="metric-number">{{ formatDateTime(vm.updated_at) }}</span></InfoRow>
            </dl>
          </section>
        </div>

        <section class="panel min-w-0 overflow-hidden">
          <div class="flex flex-wrap items-center justify-between gap-2 border-b border-border px-4 py-4 sm:px-5">
            <div class="flex min-w-0 items-start gap-2.5">
              <span class="mt-0.5 flex size-7 shrink-0 items-center justify-center rounded-md border border-border bg-surface-subtle text-muted-foreground">
                <ListChecks class="size-3.5" :stroke-width="1.8" aria-hidden="true" />
              </span>
              <div class="min-w-0">
                <h2 class="text-[13px] font-semibold tracking-[-0.01em] text-foreground">任务队列</h2>
                <p class="mt-0.5 text-[11px] text-muted-foreground">{{ taskSummary }}</p>
              </div>
            </div>
            <Badge v-if="vm.task_queue_paused" variant="warning">
              <span class="size-1.5 rounded-full bg-warning" aria-hidden="true" />任务队列已暂停
            </Badge>
          </div>
          <div class="p-4 sm:p-5">
            <TaskQueue :tasks="tasks" />
          </div>
        </section>
      </template>
    </div>
  </div>
</template>
