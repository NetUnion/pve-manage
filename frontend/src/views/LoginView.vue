<script setup lang="ts">
import { ArrowRight, ArrowUpRight, Check, Cpu, Moon, Network, ShieldCheck, Sun } from '@lucide/vue'
import { RouterLink } from 'vue-router'
import BrandMark from '@/components/layout/BrandMark.vue'
import { Button } from '@/components/ui/button'
import { useTheme } from '@/composables/useTheme'

const { isDark, toggleTheme } = useTheme()
const organizations = [
  { name: 'NetUnion', caption: '校园网络与计算服务', icon: Network },
  { name: 'CNSS', caption: '网络空间安全研究', icon: ShieldCheck },
  { name: 'NSCC', caption: '高性能计算资源', icon: Cpu },
]
</script>

<template>
  <div class="min-h-screen bg-background text-foreground">
    <header class="absolute inset-x-0 top-0 z-10 flex h-20 items-center justify-between px-5 sm:px-8 lg:px-12">
      <BrandMark />
      <div class="flex items-center gap-3">
        <span class="hidden text-[10px] font-medium tracking-[0.12em] text-muted-foreground sm:block">PROTOTYPE / 2026</span>
        <Button variant="ghost" size="icon-sm" :aria-label="isDark ? '切换浅色主题' : '切换深色主题'" @click="toggleTheme"><Sun v-if="isDark" /><Moon v-else /></Button>
      </div>
    </header>

    <main class="grid min-h-screen lg:grid-cols-[minmax(0,1.18fr)_minmax(400px,0.82fr)]">
      <section class="relative flex min-h-[600px] flex-col justify-between overflow-hidden border-b border-border px-6 pb-10 pt-28 sm:px-10 lg:border-b-0 lg:border-r lg:px-14 lg:pb-12 lg:pt-32 xl:px-20">
        <div class="dot-grid pointer-events-none absolute inset-0 opacity-55 [mask-image:linear-gradient(to_bottom,black,transparent_78%)]" />
        <div class="pointer-events-none absolute -right-28 top-20 size-96 rounded-full bg-blue-500/[0.055] blur-3xl" />

        <div class="relative max-w-2xl">
          <div class="mb-8 inline-flex items-center gap-2 rounded-full border border-border bg-card/80 px-3 py-1 text-[10px] font-medium tracking-[0.08em] text-muted-foreground shadow-xs backdrop-blur">
            <span class="size-1.5 rounded-full bg-primary" />NETUNION · CNSS · NSCC
          </div>
          <h1 class="max-w-xl text-[42px] font-[570] leading-[1.08] tracking-[-0.055em] text-foreground sm:text-[54px] xl:text-[62px]">
            云计算资源，<br /><span class="text-muted-foreground">一个控制台。</span>
          </h1>
          <p class="mt-7 max-w-md text-sm leading-7 text-muted-foreground sm:text-[15px]">
            连接身份、虚拟化与可观测性。为网络服务、安全研究和高性能计算提供一致、清晰的工作空间。
          </p>

          <div class="mt-10 flex flex-wrap gap-x-7 gap-y-3">
            <div v-for="organization in organizations" :key="organization.name" class="flex items-center gap-2.5">
              <component :is="organization.icon" class="size-4 text-muted-foreground" :stroke-width="1.6" />
              <div><div class="text-xs font-semibold tracking-[-0.01em]">{{ organization.name }}</div><div class="mt-0.5 hidden text-[10px] text-muted-foreground sm:block">{{ organization.caption }}</div></div>
            </div>
          </div>
        </div>

        <div class="relative mt-16 grid max-w-xl grid-cols-3 divide-x divide-border border-t border-border pt-6">
          <div class="pr-5"><div class="text-xl font-medium tracking-[-0.04em] text-foreground">03</div><div class="mt-1 text-[10px] text-muted-foreground">联合组织</div></div>
          <div class="px-5"><div class="text-xl font-medium tracking-[-0.04em] text-foreground">77 <span class="text-xs text-muted-foreground">VM</span></div><div class="mt-1 text-[10px] text-muted-foreground">模拟资源库存</div></div>
          <div class="pl-5"><div class="text-xl font-medium tracking-[-0.04em] text-foreground">24 <span class="text-xs text-muted-foreground">h</span></div><div class="mt-1 text-[10px] text-muted-foreground">可观测时间窗口</div></div>
        </div>
      </section>

      <section class="relative flex items-center justify-center bg-surface-subtle px-5 pb-16 pt-12 sm:px-10 lg:px-12 lg:pb-12 lg:pt-28">
        <div class="w-full max-w-[380px]">
          <div class="mb-8 lg:hidden"><span class="eyebrow">Welcome back</span></div>
          <div class="mb-7">
            <div class="mb-4 flex size-10 items-center justify-center rounded-xl border border-border bg-card text-primary shadow-xs"><ShieldCheck class="size-5" :stroke-width="1.7" /></div>
            <h2 class="text-[25px] font-semibold tracking-[-0.035em]">欢迎回来</h2>
            <p class="mt-2 text-xs leading-5 text-muted-foreground">使用组织统一身份认证，进入你的云资源工作区。</p>
          </div>

          <div class="panel p-5 shadow-sm sm:p-6">
            <div class="space-y-3">
              <label class="text-xs font-medium text-foreground">身份提供方</label>
              <div class="flex h-10 items-center justify-between rounded-md border border-border bg-surface-subtle px-3 text-xs text-muted-foreground">
                <span>NetUnion Unified Identity</span><span class="rounded border border-border bg-card px-1.5 py-0.5 font-mono text-[9px]">OIDC</span>
              </div>
            </div>
            <Button as="a" href="/auth/login" size="lg" class="mt-5 w-full">
              使用统一身份认证<ArrowRight />
            </Button>
            <p class="mt-3 text-center text-[10px] leading-4 text-muted-foreground">登录后将返回云控制台</p>
            <div class="my-5 flex items-center gap-3"><span class="h-px flex-1 bg-border" /><span class="text-[9px] uppercase tracking-wider text-muted-foreground">Local preview</span><span class="h-px flex-1 bg-border" /></div>
            <RouterLink to="/vms" class="group flex items-center justify-between rounded-lg border border-border bg-surface-subtle px-3.5 py-3 transition-colors hover:border-primary/25 hover:bg-accent">
              <div><div class="text-xs font-medium text-foreground">浏览本地原型</div><div class="mt-1 text-[10px] text-muted-foreground">使用模拟数据，无需后端服务</div></div><ArrowUpRight class="size-4 text-muted-foreground transition-transform group-hover:-translate-y-0.5 group-hover:translate-x-0.5 group-hover:text-primary" />
            </RouterLink>
          </div>

          <div class="mt-6 flex items-start gap-2.5 px-1 text-[10px] leading-5 text-muted-foreground"><Check class="mt-0.5 size-3.5 shrink-0 text-success" />当前为预览版。如需管理真实资源，请使用旧版控制台。</div>
          <a href="/legacy.html?path=%2Fvms" target="_blank" rel="noreferrer" class="mt-6 inline-flex items-center gap-1.5 px-1 text-[11px] text-muted-foreground hover:text-foreground">打开旧版控制台对照<ArrowUpRight class="size-3" /></a>
        </div>
      </section>
    </main>
  </div>
</template>
