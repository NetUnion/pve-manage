<script setup lang="ts">
import { computed, ref } from 'vue'
import { RouterLink, RouterView, useRoute, useRouter } from 'vue-router'
import { Activity, ChevronRight, FileStack, KeyRound, LayoutDashboard, LogOut, Menu, X, Moon, Network, Server, ShieldCheck, Sun, Users, Wrench } from '@lucide/vue'
import BrandMark from './BrandMark.vue'
import { Button } from '@/components/ui/button'
import { useSession, clearUserQueries, setLogoutInProgress } from '@/composables/useSession'
import { useTheme } from '@/composables/useTheme'
import { logout } from '@/lib/api'
import { pushToast, toastError } from '@/composables/useToast'

const route = useRoute()
const router = useRouter()
const { isDark, toggleTheme } = useTheme()
const { me, isAdmin } = useSession()
const loggingOut = ref(false)

const workspaceItems = [
  { label: '集群概览', to: '/clusters', icon: LayoutDashboard, match: '/clusters' },
  { label: '虚拟机', to: '/vms', icon: Server, match: '/vms' },
  { label: '安全组', to: '/security-groups', icon: ShieldCheck, match: '/security-groups' },
  { label: 'SSH Keys', to: '/ssh-keys', icon: KeyRound, match: '/ssh-keys' },
  { label: '模板', to: '/templates', icon: FileStack, match: '/templates' },
]
const adminItems = [
  { label: '用户与配额', to: '/admin/users', icon: Users, match: '/admin/users' },
  { label: '全部虚拟机', to: '/admin/vms', icon: Server, match: '/admin/vms' },
  { label: 'VM 任务', to: '/admin/vm-tasks', icon: Activity, match: '/admin/vm-tasks' },
  { label: '全部安全组', to: '/admin/security-groups', icon: Network, match: '/admin/security-groups' },
  { label: '全部 SSH Keys', to: '/admin/ssh-keys', icon: KeyRound, match: '/admin/ssh-keys' },
  { label: '系统巡检', to: '/admin/maintenance', icon: Wrench, match: '/admin/maintenance' },
]
const adminMenu = ref<HTMLDialogElement>()
const initials = computed(() => (me.value?.name || me.value?.username || '?').trim().slice(0, 2).toUpperCase())

function isActive(match: string) {
  return route.path === match || (match === '/vms' && route.path.startsWith('/vms/'))
}

async function signOut() {
  if (loggingOut.value) return
  loggingOut.value = true
  setLogoutInProgress(true)
  let failed = false
  try {
    await logout()
    pushToast('已退出登录。', 'success')
  } catch (error) {
    failed = true
    toastError(error, '退出请求失败，本地用户缓存已清理。')
  } finally {
    clearUserQueries()
    try {
      await router.replace({ name: 'login', query: failed ? { loggedOut: '1' } : undefined })
    } finally {
      setLogoutInProgress(false)
      loggingOut.value = false
    }
  }
}
</script>

<template>
  <div class="min-h-screen bg-background text-foreground">
    <aside class="fixed inset-y-0 left-0 z-40 hidden w-60 flex-col border-r border-border bg-sidebar lg:flex">
      <div class="flex h-16 shrink-0 items-center px-5"><RouterLink to="/vms" aria-label="Cloud Console 首页"><BrandMark /></RouterLink></div>
      <nav class="scrollbar-thin flex-1 overflow-y-auto px-3 pb-4" aria-label="主导航">
        <div class="eyebrow mb-2 px-2.5 text-[10px]">工作区</div>
        <RouterLink v-for="item in workspaceItems" :key="item.to" :to="item.to" :class="['group mb-1 flex h-9 items-center gap-2.5 rounded-md px-2.5 text-[13px] transition-colors', isActive(item.match) ? 'bg-secondary font-medium text-foreground shadow-xs' : 'text-muted-foreground hover:bg-surface-hover hover:text-foreground']">
          <component :is="item.icon" class="size-4" :stroke-width="1.7" /><span>{{ item.label }}</span><span v-if="isActive(item.match)" class="ml-auto size-1.5 rounded-full bg-primary" />
        </RouterLink>
        <template v-if="isAdmin">
          <div class="eyebrow mb-2 mt-7 px-2.5 text-[10px]">管理员</div>
          <RouterLink v-for="item in adminItems" :key="item.to" :to="item.to" :class="['group mb-1 flex h-9 items-center gap-2.5 rounded-md px-2.5 text-[13px] transition-colors', isActive(item.match) ? 'bg-secondary font-medium text-foreground shadow-xs' : 'text-muted-foreground hover:bg-surface-hover hover:text-foreground']">
            <component :is="item.icon" class="size-4" :stroke-width="1.7" /><span>{{ item.label }}</span><span v-if="isActive(item.match)" class="ml-auto size-1.5 rounded-full bg-primary" />
          </RouterLink>
        </template>
      </nav>

      <div class="shrink-0 px-5 pb-5">
        <div class="mb-4 flex items-center gap-3 border-t border-border pt-4">
          <div class="flex size-8 shrink-0 items-center justify-center rounded-full bg-zinc-900 text-[11px] font-medium text-white dark:bg-zinc-100 dark:text-zinc-900">{{ initials }}</div>
          <div class="min-w-0 flex-1"><div class="truncate text-xs font-medium">{{ me?.name || me?.username }}</div><div class="mt-0.5 truncate text-[10px] text-muted-foreground">{{ isAdmin ? 'Administrator' : me?.username }}</div></div>
          <Button variant="ghost" size="icon-sm" aria-label="退出登录" title="退出登录" :disabled="loggingOut" @click="signOut"><LogOut /></Button>
        </div>
      </div>
    </aside>

    <div class="min-h-screen lg:pl-60">
      <header class="sticky top-0 z-30 flex h-16 items-center border-b border-border bg-background/90 px-4 backdrop-blur-xl sm:px-6 lg:px-9">
        <RouterLink to="/vms" class="mr-4 lg:hidden" aria-label="Cloud Console 首页"><BrandMark compact /></RouterLink>
        <div class="flex items-center gap-2 text-xs"><span class="hidden text-muted-foreground sm:inline">{{ route.meta.section ?? 'Cloud Console' }}</span><ChevronRight class="hidden size-3 text-muted-foreground/60 sm:block" /><span class="font-medium text-foreground">{{ route.meta.title }}</span></div>
        <div class="ml-auto flex items-center gap-2">
          <Button variant="ghost" size="icon-sm" :aria-label="isDark ? '切换浅色主题' : '切换深色主题'" @click="toggleTheme"><Sun v-if="isDark" /><Moon v-else /></Button>
          <Button variant="ghost" size="icon-sm" class="lg:hidden" aria-label="退出登录" :disabled="loggingOut" @click="signOut"><LogOut /></Button>
        </div>
      </header>
      <main><RouterView /></main>
    </div>

    <nav class="fixed inset-x-0 bottom-0 z-40 flex min-h-[calc(4rem+env(safe-area-inset-bottom))] items-stretch border-t border-border bg-background/95 px-1 pb-[env(safe-area-inset-bottom)] backdrop-blur-xl lg:hidden" aria-label="移动端主导航">
      <RouterLink v-for="item in workspaceItems" :key="item.to" :to="item.to" :class="['flex min-w-0 flex-1 flex-col items-center justify-center gap-1 rounded-lg text-[11px]', isActive(item.match) ? 'text-primary' : 'text-muted-foreground']">
        <component :is="item.icon" class="size-4" :stroke-width="isActive(item.match) ? 2.2 : 1.7" />{{ item.label }}
      </RouterLink>
      <button v-if="isAdmin" type="button" aria-haspopup="dialog" :class="['flex flex-1 flex-col items-center justify-center gap-1 text-[11px]', route.path.startsWith('/admin/') ? 'text-primary' : 'text-muted-foreground']" @click="adminMenu?.showModal()">
        <Menu class="size-4" />管理
      </button>
    </nav>

    <dialog v-if="isAdmin" ref="adminMenu" aria-label="管理员导航" class="fixed inset-0 m-auto w-[min(92vw,400px)] rounded-xl border border-border bg-card p-4 text-foreground shadow-xl backdrop:bg-black/40" @click.self="adminMenu?.close()">
      <div class="mb-2 flex items-center justify-between pl-2">
        <h2 class="font-semibold">管理员</h2>
        <Button variant="ghost" size="icon" aria-label="关闭导航" @click="adminMenu?.close()"><X /></Button>
      </div>
      <RouterLink v-for="item in adminItems" :key="item.to" :to="item.to" class="flex items-center gap-3 rounded-lg px-3 py-3 hover:bg-surface-hover" active-class="bg-accent text-accent-foreground" @click="adminMenu?.close()">
        <component :is="item.icon" class="size-4" />{{ item.label }}
      </RouterLink>
    </dialog>
  </div>
</template>
