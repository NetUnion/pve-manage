import { createRouter, createWebHistory, type RouteLocationNormalized } from 'vue-router'
import AppShell from '@/components/layout/AppShell.vue'
import { ApiError } from '@/lib/api'
import { fetchSession } from '@/composables/useSession'
import { pushToast } from '@/composables/useToast'

function safeRedirect(value: unknown) {
  return typeof value === 'string' && value.startsWith('/') && !value.startsWith('//') ? value : '/vms'
}

function consumePostLoginRedirect() {
  const redirect = safeRedirect(window.sessionStorage.getItem('pve-manage-login-redirect'))
  window.sessionStorage.removeItem('pve-manage-login-redirect')
  return redirect
}

const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/login', name: 'login', component: () => import('@/views/LoginView.vue'), meta: { title: '登录', public: true } },
    {
      path: '/',
      component: AppShell,
      children: [
        { path: '', redirect: () => consumePostLoginRedirect() },
        { path: 'clusters', name: 'cluster-overview', component: () => import('@/views/ClusterOverviewView.vue'), meta: { title: '集群概览', section: '工作区' } },
        { path: 'vms', name: 'vms', component: () => import('@/views/VmListView.vue'), meta: { title: '虚拟机', section: '工作区' } },
        { path: 'vms/:id', name: 'vm-detail', component: () => import('@/views/VmDetailView.vue'), meta: { title: '虚拟机详情', section: '工作区' } },
        { path: 'security-groups', name: 'security-groups', component: () => import('@/views/SecurityGroupsView.vue'), meta: { title: '安全组', section: '工作区' } },
        { path: 'security groups', redirect: '/security-groups' },
        { path: 'security%20groups', redirect: '/security-groups' },
        { path: 'ssh-keys', name: 'ssh-keys', component: () => import('@/views/SSHKeysView.vue'), meta: { title: 'SSH Keys', section: '工作区' } },
        { path: 'templates', name: 'templates', component: () => import('@/views/TemplatesView.vue'), meta: { title: '模板', section: '工作区' } },
        { path: 'admin', redirect: '/admin/users' },
        { path: 'admin/users', name: 'admin-users', component: () => import('@/views/AdminUsersView.vue'), meta: { title: '用户与配额', section: '管理员', requiresAdmin: true } },
        { path: 'admin/vms', name: 'admin-vms', component: () => import('@/views/AdminVmView.vue'), meta: { title: '全部虚拟机', section: '管理员', requiresAdmin: true } },
        { path: 'admin/vm-tasks', name: 'admin-vm-tasks', component: () => import('@/views/AdminVmTasksView.vue'), meta: { title: 'VM 任务', section: '管理员', requiresAdmin: true } },
        { path: 'admin/security-groups', name: 'admin-security-groups', component: () => import('@/views/AdminSecurityGroupsView.vue'), meta: { title: '全部安全组', section: '管理员', requiresAdmin: true } },
        { path: 'admin/ssh-keys', name: 'admin-ssh-keys', component: () => import('@/views/AdminSshKeysView.vue'), meta: { title: '全部 SSH Keys', section: '管理员', requiresAdmin: true } },
        { path: 'admin/maintenance', name: 'admin-maintenance', component: () => import('@/views/AdminMaintenanceView.vue'), meta: { title: '系统巡检', section: '管理员', requiresAdmin: true } },
      ],
    },
    { path: '/legacy', component: () => import('@/components/layout/LegacyRedirect.vue'), props: { path: '/vms' }, meta: { title: '旧版控制台' } },
    { path: '/:pathMatch(.*)*', redirect: '/vms' },
  ],
  scrollBehavior(_to: RouteLocationNormalized, _from: RouteLocationNormalized, savedPosition) {
    return savedPosition ?? { top: 0 }
  },
})

router.beforeEach(async (to) => {
  try {
    const me = await fetchSession()
    if (to.name === 'login') {
      return to.query.loggedOut === '1' ? true : safeRedirect(to.query.redirect)
    }
    if (to.meta.requiresAdmin && !me.is_admin) {
      pushToast('此页面需要管理员权限。', 'error')
      return { name: 'vms' }
    }
    return true
  } catch (error) {
    if (to.name === 'login') return true
    if (error instanceof ApiError && error.status !== 401) {
      return { name: 'login', query: { redirect: to.fullPath, reason: 'unavailable' } }
    }
    return { name: 'login', query: { redirect: to.fullPath } }
  }
})

router.afterEach((to) => {
  document.title = typeof to.meta.title === 'string'
    ? `${to.meta.title} · Cloud Console`
    : 'Cloud Console · NetUnion / CNSS / NSCC'
})

export default router
