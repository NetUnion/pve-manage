import { createRouter, createWebHistory, type RouteLocationNormalized, type RouteRecordRaw } from 'vue-router'
import AppShell from '@/components/layout/AppShell.vue'
import LegacyRedirect from '@/components/layout/LegacyRedirect.vue'
import LoginView from '@/views/LoginView.vue'
import VmListView from '@/views/VmListView.vue'
import VmDetailView from '@/views/VmDetailView.vue'
import AdminVmView from '@/views/AdminVmView.vue'
import { currentUser } from '@/lib/mock-data'

const legacyPaths = new Map([
  '/security-groups',
  '/security groups',
  '/ssh-keys',
  '/templates',
  '/admin/users',
  '/admin/vm-tasks',
  '/admin/security-groups',
  '/admin/ssh-keys',
  '/admin/maintenance',
].map((path) => [path, path] as const))
legacyPaths.set('/admin', '/admin/users')
const legacyRoutes: RouteRecordRaw[] = [...legacyPaths, ['/legacy', '/vms'] as const].map(([path, legacyPath]) => ({
  path,
  component: LegacyRedirect,
  props: { path: legacyPath },
}))

const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/login', name: 'login', component: LoginView, meta: { title: '登录' } },
    {
      path: '/',
      component: AppShell,
      children: [
        { path: '', redirect: '/vms' },
        { path: 'vms', name: 'vms', component: VmListView, meta: { title: '虚拟机', section: '工作区' } },
        { path: 'vms/:id', name: 'vm-detail', component: VmDetailView, meta: { title: '虚拟机详情', section: '工作区' } },
        {
          path: 'admin/vms',
          name: 'admin-vms',
          component: AdminVmView,
          meta: { title: '全部虚拟机', section: '管理员', requiresAdmin: true },
          beforeEnter: () => currentUser.is_admin || '/vms',
        },
      ],
    },
    ...legacyRoutes,
    { path: '/:pathMatch(.*)*', redirect: '/vms' },
  ],
  scrollBehavior(_to: RouteLocationNormalized, _from: RouteLocationNormalized, savedPosition) {
    return savedPosition ?? { top: 0 }
  },
})

router.afterEach((to) => {
  document.title = typeof to.meta.title === 'string'
    ? `${to.meta.title} · Cloud Console`
    : 'Cloud Console · NetUnion / CNSS / NSCC'
})

export default router
