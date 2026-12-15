<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Plus, Trash2 } from '@lucide/vue'
import { ModalDialog } from '@/components/ui/dialog'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { pushToast } from '@/composables/useToast'
import type {
  FirewallAction,
  FirewallDirection,
  FirewallEtherType,
  FirewallProtocol,
  SecurityGroup,
  SecurityGroupInput,
} from '@/lib/types'
import { normalizePolicy } from './presentation'

interface RuleDraft {
  direction: FirewallDirection
  action: FirewallAction
  ethertype: FirewallEtherType
  protocol: FirewallProtocol
  cidr: string
  portStart: string
  portEnd: string
}

const props = withDefaults(defineProps<{
  group?: SecurityGroup | null
  busy?: boolean
}>(), {
  group: null,
  busy: false,
})

const emit = defineEmits<{ submit: [input: SecurityGroupInput] }>()
const open = defineModel<boolean>('open', { required: true })

const name = ref('')
const policyIn = ref<FirewallAction>('accept')
const policyOut = ref<FirewallAction>('accept')
const rules = ref<RuleDraft[]>([])

const isEdit = computed(() => props.group !== null)
const dialogTitle = computed(() => (props.group ? `编辑 ${props.group.name}` : '新建安全组'))

const selectClass = 'h-9 w-full rounded-md border border-input bg-card px-3 text-sm text-foreground shadow-xs transition-colors focus-visible:border-ring focus-visible:ring-2 focus-visible:ring-ring/15 focus-visible:outline-none disabled:cursor-not-allowed disabled:opacity-50'
const ruleSelectClass = 'h-8 rounded-md border border-input bg-card px-2 text-xs text-foreground shadow-xs focus-visible:border-ring focus-visible:ring-2 focus-visible:ring-ring/15 focus-visible:outline-none disabled:cursor-not-allowed disabled:opacity-50'

function defaultRule(): RuleDraft {
  return {
    direction: 'in',
    action: 'accept',
    ethertype: 'ipv4',
    protocol: 'tcp',
    cidr: '0.0.0.0/0',
    portStart: '22',
    portEnd: '22',
  }
}

function normalizeDirection(value: string): FirewallDirection {
  return value === 'out' ? 'out' : 'in'
}

function normalizeEtherType(value: string): FirewallEtherType {
  return value === 'ipv6' ? 'ipv6' : 'ipv4'
}

function normalizeProtocol(value: string): FirewallProtocol {
  if (value === 'udp' || value === 'icmp') return value
  return 'tcp'
}

function toDraft(rule: SecurityGroup['rules'][number]): RuleDraft {
  const protocol = normalizeProtocol(rule.protocol)
  const icmp = protocol === 'icmp'
  return {
    direction: normalizeDirection(rule.direction),
    action: normalizePolicy(rule.action),
    ethertype: normalizeEtherType(rule.ethertype),
    protocol,
    cidr: rule.cidr ?? '',
    portStart: icmp || rule.port_start == null ? '' : String(rule.port_start),
    portEnd: icmp || rule.port_end == null ? '' : String(rule.port_end),
  }
}

watch([open, () => props.group], ([isOpen, group]) => {
  if (!isOpen) return
  if (group) {
    name.value = group.name
    policyIn.value = normalizePolicy(group.policy_in)
    policyOut.value = normalizePolicy(group.policy_out)
    rules.value = Array.isArray(group.rules) ? group.rules.map(toDraft) : []
    return
  }
  name.value = ''
  policyIn.value = 'accept'
  policyOut.value = 'accept'
  rules.value = []
}, { immediate: true })

function addRule() {
  rules.value.push(defaultRule())
}

function removeRule(index: number) {
  rules.value.splice(index, 1)
}

function onProtocolChange(rule: RuleDraft) {
  if (rule.protocol === 'icmp') {
    rule.portStart = ''
    rule.portEnd = ''
  }
}

function parsePort(value: string): number | null {
  const trimmed = value.trim()
  if (!trimmed) return null
  const parsed = Number(trimmed)
  if (!Number.isFinite(parsed)) return null
  return Math.trunc(parsed)
}

function submit() {
  if (props.busy) return
  const groupName = (props.group ? props.group.name : name.value).trim()
  if (!groupName) {
    pushToast('请输入安全组名称。', 'error')
    return
  }
  const payload: SecurityGroupInput = {
    name: groupName,
    policy_in: normalizePolicy(policyIn.value),
    policy_out: normalizePolicy(policyOut.value),
    rules: rules.value.map((rule) => {
      const icmp = rule.protocol === 'icmp'
      return {
        direction: rule.direction,
        action: rule.action,
        ethertype: rule.ethertype,
        protocol: rule.protocol,
        cidr: rule.cidr.trim(),
        port_start: icmp ? null : parsePort(rule.portStart),
        port_end: icmp ? null : parsePort(rule.portEnd),
      }
    }),
  }
  emit('submit', payload)
}
</script>

<template>
  <ModalDialog
    v-model:open="open"
    :title="dialogTitle"
    description="安全组规则保存后会同步到引用它的虚拟机，同步状态可在虚拟机列表中查看。"
    wide
    :busy="busy"
  >
    <form id="security-group-form" class="space-y-4" @submit.prevent="submit">
      <label class="block space-y-1.5 text-xs font-medium text-foreground">
        <span>名称</span>
        <Input
          v-model="name"
          :disabled="isEdit || busy"
          placeholder="例如 web-tier"
          autocomplete="off"
          aria-label="安全组名称"
        />
        <span v-if="isEdit" class="block text-[11px] font-normal text-muted-foreground">安全组名称创建后不可修改。</span>
      </label>

      <div class="grid gap-3 sm:grid-cols-2">
        <label class="block space-y-1.5 text-xs font-medium text-foreground">
          <span>默认入站策略</span>
          <select v-model="policyIn" :disabled="busy" :class="selectClass" aria-label="默认入站策略">
            <option value="accept">accept</option>
            <option value="drop">drop</option>
          </select>
        </label>
        <label class="block space-y-1.5 text-xs font-medium text-foreground">
          <span>默认出站策略</span>
          <select v-model="policyOut" :disabled="busy" :class="selectClass" aria-label="默认出站策略">
            <option value="accept">accept</option>
            <option value="drop">drop</option>
          </select>
        </label>
      </div>

      <div class="space-y-2">
        <div class="flex items-center justify-between gap-3">
          <div class="min-w-0">
            <h3 class="text-xs font-semibold text-foreground">规则</h3>
            <p class="mt-0.5 text-[11px] leading-4 text-muted-foreground">未添加规则时仅应用默认策略；ICMP 规则不包含端口。</p>
          </div>
          <Button type="button" variant="outline" size="sm" :disabled="busy" @click="addRule">
            <Plus />新增规则
          </Button>
        </div>

        <div
          v-if="rules.length === 0"
          class="rounded-lg border border-dashed border-border px-3 py-5 text-center text-xs text-muted-foreground"
        >
          暂无规则
        </div>
        <div v-else class="scrollbar-thin overflow-x-auto rounded-lg border border-border">
          <div class="min-w-[820px]">
            <div class="grid grid-cols-[72px_78px_78px_78px_minmax(150px,1fr)_76px_76px_44px] items-center gap-2 border-b border-border bg-surface-subtle px-3 py-2 text-[11px] font-medium text-muted-foreground">
              <span>方向</span>
              <span>动作</span>
              <span>类型</span>
              <span>协议</span>
              <span>CIDR</span>
              <span>起始端口</span>
              <span>结束端口</span>
              <span class="sr-only">操作</span>
            </div>
            <div
              v-for="(rule, index) in rules"
              :key="index"
              class="grid grid-cols-[72px_78px_78px_78px_minmax(150px,1fr)_76px_76px_44px] items-center gap-2 border-b border-border px-3 py-2 last:border-b-0"
            >
              <select
                v-model="rule.direction"
                :disabled="busy"
                :class="ruleSelectClass"
                aria-label="规则方向"
              >
                <option value="in">in</option>
                <option value="out">out</option>
              </select>
              <select
                v-model="rule.action"
                :disabled="busy"
                :class="ruleSelectClass"
                aria-label="规则动作"
              >
                <option value="accept">accept</option>
                <option value="drop">drop</option>
              </select>
              <select
                v-model="rule.ethertype"
                :disabled="busy"
                :class="ruleSelectClass"
                aria-label="规则地址类型"
              >
                <option value="ipv4">ipv4</option>
                <option value="ipv6">ipv6</option>
              </select>
              <select
                v-model="rule.protocol"
                :disabled="busy"
                :class="ruleSelectClass"
                aria-label="规则协议"
                @change="onProtocolChange(rule)"
              >
                <option value="tcp">tcp</option>
                <option value="udp">udp</option>
                <option value="icmp">icmp</option>
              </select>
              <Input
                v-model="rule.cidr"
                :disabled="busy"
                :placeholder="rule.ethertype === 'ipv6' ? '::/0' : '0.0.0.0/0'"
                class="h-8 px-2 font-mono text-xs"
                aria-label="规则 CIDR"
              />
              <Input
                v-model="rule.portStart"
                type="number"
                min="0"
                max="65535"
                :disabled="busy || rule.protocol === 'icmp'"
                placeholder="—"
                class="h-8 px-2 text-xs tabular-nums"
                aria-label="起始端口"
              />
              <Input
                v-model="rule.portEnd"
                type="number"
                min="0"
                max="65535"
                :disabled="busy || rule.protocol === 'icmp'"
                placeholder="—"
                class="h-8 px-2 text-xs tabular-nums"
                aria-label="结束端口"
              />
              <Button
                type="button"
                variant="ghost"
                size="icon-sm"
                class="text-danger hover:bg-danger-surface hover:text-danger"
                :disabled="busy"
                aria-label="删除规则"
                @click="removeRule(index)"
              >
                <Trash2 />
              </Button>
            </div>
          </div>
        </div>
      </div>
    </form>

    <template #footer>
      <Button type="button" variant="ghost" size="sm" :disabled="busy" @click="open = false">取消</Button>
      <Button type="submit" form="security-group-form" size="sm" :disabled="busy">
        {{ busy ? '保存中…' : '保存' }}
      </Button>
    </template>
  </ModalDialog>
</template>
