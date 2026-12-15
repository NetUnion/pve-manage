<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { ArrowRight, Cpu, Moon, Network, ShieldCheck, Sun } from '@lucide/vue'
import BrandMark from '@/components/layout/BrandMark.vue'
import { Button } from '@/components/ui/button'
import { useTheme } from '@/composables/useTheme'

const route = useRoute()
const { isDark, toggleTheme } = useTheme()
const organizations = [
  { name: 'NetUnion', caption: '校园网络与计算服务', icon: Network },
  { name: 'CNSS', caption: '网络空间安全研究', icon: ShieldCheck },
  { name: 'NSCC', caption: '高性能计算资源', icon: Cpu },
]
function rememberRedirect() {
  const redirect = typeof route.query.redirect === 'string' && route.query.redirect.startsWith('/') && !route.query.redirect.startsWith('//')
    ? route.query.redirect
    : '/vms'
  window.sessionStorage.setItem('pve-manage-login-redirect', redirect)
}
const sessionMessage = computed(() => {
  if (route.query.reason === 'expired') return '登录会话已失效，请重新完成统一身份认证。'
  if (route.query.reason === 'unavailable') return '暂时无法恢复会话，请检查控制台服务后重试。'
  if (route.query.loggedOut === '1') return '本地用户缓存已清理；退出请求未确认，请检查网络连接。'
  return ''
})
</script>

<template>
  <div class="min-h-screen bg-background text-foreground">
    <header class="absolute inset-x-0 top-0 z-10 flex h-20 items-center justify-between px-5 sm:px-8 lg:px-12">
      <BrandMark />
      <div class="flex items-center gap-3"><Button variant="ghost" size="icon-sm" :aria-label="isDark ? '切换浅色主题' : '切换深色主题'" @click="toggleTheme"><Sun v-if="isDark" /><Moon v-else /></Button></div>
    </header>

    <main class="grid min-h-svh grid-rows-[auto_1fr] lg:grid-rows-1 lg:grid-cols-[minmax(0,1.18fr)_minmax(400px,0.82fr)]">
      <section class="relative flex lg:min-h-[600px] flex-col lg:justify-center overflow-hidden border-b border-border px-6 pb-7 pt-24 sm:px-10 lg:border-b-0 lg:border-r lg:px-14 lg:pb-12 lg:pt-32 xl:px-20">
        <div class="dot-grid pointer-events-none absolute inset-0 opacity-55 [mask-image:linear-gradient(to_bottom,black,transparent_78%)]" /><div class="pointer-events-none absolute -right-28 top-20 size-96 rounded-full bg-blue-500/[0.055] blur-3xl" />
        <div class="relative max-w-2xl">
          <div class="mb-5 lg:mb-8 inline-flex items-center gap-2 rounded-full border border-border bg-card/80 px-3 py-1 text-[10px] font-medium tracking-[0.08em] text-muted-foreground shadow-xs backdrop-blur"><span class="size-1.5 rounded-full bg-primary" />NETUNION · CNSS · NSCC</div>
          <h1 class="max-w-xl text-[38px] font-semibold leading-[1.08] tracking-[-0.055em] text-foreground sm:text-[54px] xl:text-[62px]">云计算资源，<br /><span class="text-muted-foreground">一个控制台。</span></h1>
          <p class="mt-4 lg:mt-7 max-w-md text-sm leading-7 text-muted-foreground sm:text-[15px]">创建虚拟机、配置网络访问规则，随时查看资源用量和任务进度。</p>
          <div class="mt-10 hidden lg:flex flex-wrap gap-x-7 gap-y-3"><div v-for="organization in organizations" :key="organization.name" class="flex items-center gap-2.5"><component :is="organization.icon" class="size-4 text-muted-foreground" :stroke-width="1.6" /><div><div class="text-xs font-semibold tracking-[-0.01em]">{{ organization.name }}</div><div class="mt-0.5 hidden text-[10px] text-muted-foreground sm:block">{{ organization.caption }}</div></div></div></div>
        </div>
      </section>

      <section class="relative flex items-center justify-center bg-surface-subtle px-5 pb-10 pt-7 sm:px-10 lg:px-12 lg:pb-12 lg:pt-28">
        <div class="w-full max-w-[380px]">
          <div class="mb-5 lg:mb-7"><div class="mb-4 hidden lg:flex size-10 items-center justify-center rounded-xl border border-border bg-card text-primary shadow-xs"><ShieldCheck class="size-5" :stroke-width="1.7" /></div><h2 class="text-[25px] font-semibold tracking-[-0.035em]">欢迎回来</h2><p class="mt-2 text-xs leading-5 text-muted-foreground">使用组织统一身份认证，进入你的云资源工作区。</p></div>
          <div class="panel p-5 shadow-sm sm:p-6">
            <div class="space-y-3"><label class="text-xs font-medium text-foreground">身份提供方</label><div class="flex h-10 items-center justify-between rounded-md border border-border bg-surface-subtle px-3 text-xs text-muted-foreground"><span>NetUnion Unified Identity</span><span class="rounded border border-border bg-card px-1.5 py-0.5 font-mono text-[9px]">OIDC</span></div></div>
            <p v-if="sessionMessage" class="mt-4 rounded-md border border-warning/25 bg-warning-surface px-3 py-2 text-xs leading-5 text-warning" role="status">{{ sessionMessage }}</p>
            <Button as="a" href="/auth/login" size="lg" class="mt-5 w-full" @click="rememberRedirect">使用统一身份认证<ArrowRight /></Button>
            <p class="mt-3 text-center text-xs leading-4 text-muted-foreground">认证完成后返回云控制台</p>
          </div>
        </div>
      </section>
    </main>
  </div>
</template>
