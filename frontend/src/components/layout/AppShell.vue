<script setup lang="ts">
import { computed, ref } from 'vue'
import { RouterLink, RouterView, useRoute, useRouter } from 'vue-router'
import { ArrowUpRight, ChevronRight, History, Moon, Server, ShieldCheck, Sun } from '@lucide/vue'
import BrandMark from './BrandMark.vue'
import { Button } from '@/components/ui/button'
import { currentUser, demoScenarioLabels, parseDemoScenario, type DemoScenario } from '@/lib/mock-data'
import { useTheme } from '@/composables/useTheme'

const route = useRoute()
const router = useRouter()
const { isDark, toggleTheme } = useTheme()
const scenario = computed(() => parseDemoScenario(route.query.scenario))
const mobileScenarioOpen = ref(false)

const navItems = [
  { label: '虚拟机', to: '/vms', icon: Server, match: '/vms' },
  { label: '全部虚拟机', to: '/admin/vms', icon: ShieldCheck, match: '/admin/vms' },
]

function isActive(match: string) {
  return route.path === match || (match === '/vms' && route.path.startsWith('/vms/'))
}

function updateScenario(value: DemoScenario) {
  const query = { ...route.query }
  if (value === 'default') delete query.scenario
  else query.scenario = value
  void router.replace({ query })
  mobileScenarioOpen.value = false
}
</script>

<template>
  <div class="min-h-screen bg-background text-foreground">
    <aside class="fixed inset-y-0 left-0 z-40 hidden w-60 flex-col border-r border-border bg-sidebar lg:flex">
      <div class="flex h-16 items-center px-5">
        <RouterLink to="/vms" aria-label="Cloud Console 首页"><BrandMark /></RouterLink>
      </div>

      <div class="mx-4 mb-5 flex items-center justify-between rounded-lg border border-border bg-card px-3 py-2.5 shadow-xs">
        <div class="flex items-center gap-2.5">
          <div class="flex size-6 items-center justify-center rounded-md bg-accent text-[10px] font-semibold text-accent-foreground">NU</div>
          <div>
            <div class="text-xs font-medium text-foreground">基础设施工作区</div>
            <div class="mt-0.5 text-[10px] text-muted-foreground">本地原型</div>
          </div>
        </div>
        <ChevronRight class="size-3.5 text-muted-foreground" aria-hidden="true" />
      </div>

      <nav class="flex-1 px-3" aria-label="主导航">
        <div class="eyebrow mb-2 px-2.5 text-[10px]">工作区</div>
        <RouterLink
          :to="navItems[0].to"
          :class="['group mb-1 flex h-9 items-center gap-2.5 rounded-md px-2.5 text-[13px] transition-colors', isActive(navItems[0].match) ? 'bg-secondary font-medium text-foreground shadow-xs' : 'text-muted-foreground hover:bg-surface-hover hover:text-foreground']"
        >
          <Server class="size-4" :stroke-width="1.7" />
          <span>虚拟机</span>
          <span v-if="isActive(navItems[0].match)" class="ml-auto size-1.5 rounded-full bg-primary" />
        </RouterLink>

        <template v-if="currentUser.is_admin">
          <div class="eyebrow mb-2 mt-7 px-2.5 text-[10px]">管理员</div>
          <RouterLink
            :to="navItems[1].to"
            :class="['group mb-1 flex h-9 items-center gap-2.5 rounded-md px-2.5 text-[13px] transition-colors', isActive(navItems[1].match) ? 'bg-secondary font-medium text-foreground shadow-xs' : 'text-muted-foreground hover:bg-surface-hover hover:text-foreground']"
          >
            <ShieldCheck class="size-4" :stroke-width="1.7" />
            <span>全部虚拟机</span>
            <span v-if="isActive(navItems[1].match)" class="ml-auto size-1.5 rounded-full bg-primary" />
          </RouterLink>
        </template>
      </nav>

      <div class="px-5 pb-5">
        <a href="/legacy.html?path=%2Fvms" target="_blank" rel="noreferrer" class="mb-4 flex items-center gap-2 text-xs text-muted-foreground transition-colors hover:text-foreground">
          <History class="size-3.5" />旧版对照<ArrowUpRight class="ml-auto size-3" />
        </a>
        <div class="mb-4 rounded-lg border border-border bg-surface-subtle p-3">
          <div class="flex items-center gap-2 text-[11px] font-medium text-muted-foreground"><span class="size-1.5 rounded-full bg-success" />Mock environment</div>
          <p class="mt-1.5 text-[10px] leading-4 text-muted-foreground/80">数据仅用于原型展示，不连接真实 PVE。</p>
        </div>
        <div class="flex items-center gap-3 border-t border-border pt-4">
          <div class="flex size-8 items-center justify-center rounded-full bg-zinc-900 text-[11px] font-medium text-white dark:bg-zinc-100 dark:text-zinc-900">YC</div>
          <div class="min-w-0 flex-1">
            <div class="truncate text-xs font-medium">{{ currentUser.name }}</div>
            <div class="mt-0.5 truncate text-[10px] text-muted-foreground">Administrator</div>
          </div>
          <RouterLink to="/login" class="text-[10px] text-muted-foreground hover:text-foreground" title="返回原型登录页">退出</RouterLink>
        </div>
      </div>
    </aside>

    <div class="min-h-screen lg:pl-60">
      <header class="sticky top-0 z-30 flex h-16 items-center border-b border-border bg-background/90 px-4 backdrop-blur-xl sm:px-6 lg:px-9">
        <RouterLink to="/vms" class="mr-4 lg:hidden" aria-label="Cloud Console 首页"><BrandMark compact /></RouterLink>
        <div class="hidden items-center gap-2 text-xs sm:flex">
          <span class="text-muted-foreground">{{ route.meta.section ?? 'Cloud Console' }}</span>
          <ChevronRight class="size-3 text-muted-foreground/60" />
          <span class="font-medium text-foreground">{{ route.meta.title }}</span>
        </div>

        <div class="ml-auto flex items-center gap-2">
          <div class="relative hidden items-center gap-2 sm:flex">
            <span class="mr-1 hidden text-[10px] font-medium uppercase tracking-wider text-muted-foreground xl:inline">Mock state</span>
            <select
              aria-label="演示数据状态"
              class="h-8 rounded-md border border-border bg-card pl-2.5 pr-7 text-xs text-muted-foreground shadow-xs outline-none transition-colors hover:text-foreground focus:border-ring"
              :value="scenario"
              @change="updateScenario(($event.target as HTMLSelectElement).value as DemoScenario)"
            >
              <option v-for="(label, value) in demoScenarioLabels" :key="value" :value="value">{{ label }}</option>
            </select>
          </div>
          <div class="relative sm:hidden">
            <Button variant="ghost" size="icon-sm" aria-label="切换演示数据状态" @click="mobileScenarioOpen = !mobileScenarioOpen"><Server /></Button>
            <div v-if="mobileScenarioOpen" class="absolute right-0 top-10 w-40 rounded-lg border border-border bg-popover p-1.5 shadow-lg">
              <button v-for="(label, value) in demoScenarioLabels" :key="value" type="button" :class="['flex w-full items-center justify-between rounded-md px-2.5 py-2 text-left text-xs hover:bg-muted', scenario === value ? 'text-primary' : 'text-foreground']" @click="updateScenario(value as DemoScenario)">
                {{ label }}<span v-if="scenario === value">✓</span>
              </button>
            </div>
          </div>
          <Button variant="ghost" size="icon-sm" :aria-label="isDark ? '切换浅色主题' : '切换深色主题'" @click="toggleTheme">
            <Sun v-if="isDark" /><Moon v-else />
          </Button>
          <span class="mx-1 hidden h-4 w-px bg-border sm:block" />
          <div class="hidden items-center gap-2 sm:flex">
            <span class="rounded-full border border-border bg-surface-subtle px-2 py-0.5 text-[10px] font-medium text-muted-foreground">Prototype</span>
            <div class="flex size-7 items-center justify-center rounded-full bg-zinc-900 text-[10px] font-medium text-white dark:bg-zinc-100 dark:text-zinc-900 sm:hidden">YC</div>
          </div>
        </div>
      </header>

      <main>
        <RouterView />
      </main>
    </div>

    <nav class="fixed inset-x-0 bottom-0 z-40 flex h-16 items-center justify-around border-t border-border bg-background/95 px-4 pb-[env(safe-area-inset-bottom)] backdrop-blur-xl lg:hidden" aria-label="移动端主导航">
      <RouterLink v-for="item in navItems" :key="item.to" :to="item.to" :class="['flex min-w-28 flex-col items-center gap-1 rounded-lg py-1.5 text-[10px]', isActive(item.match) ? 'text-primary' : 'text-muted-foreground']">
        <component :is="item.icon" class="size-4" :stroke-width="isActive(item.match) ? 2.2 : 1.7" />{{ item.label }}
      </RouterLink>
      <a href="/legacy.html?path=%2Fvms" target="_blank" rel="noreferrer" class="flex min-w-20 flex-col items-center gap-1 py-1.5 text-[10px] text-muted-foreground"><History class="size-4" />旧版对照</a>
    </nav>
  </div>
</template>
