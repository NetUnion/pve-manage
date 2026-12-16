import { QueryClient } from '@tanstack/vue-query'

export const queryKeys = {
  session: ['session'] as const,
  vms: ['vms'] as const,
  vmDetails: ['vm-detail'] as const,
  vm: (id: number) => ['vm-detail', id] as const,
  options: ['config-options'] as const,
  clusterOverview: ['cluster-overview'] as const,
  securityGroups: ['security-groups'] as const,
  sshKeys: ['ssh-keys'] as const,
  templates: ['templates'] as const,
  adminVms: ['admin', 'vms'] as const,
  adminUsers: ['admin', 'users'] as const,
  adminVmTasks: ['admin', 'vm-tasks'] as const,
  adminSecurityGroups: ['admin', 'security-groups'] as const,
  adminSshKeys: ['admin', 'ssh-keys'] as const,
  maintenanceTasks: ['admin', 'maintenance-tasks'] as const,
}

export const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      retry: false,
      staleTime: 30_000,
      gcTime: 5 * 60_000,
      refetchOnWindowFocus: true,
      refetchOnReconnect: true,
      refetchIntervalInBackground: false,
    },
    mutations: { retry: false },
  },
})

export async function invalidateVmQueries(id?: number) {
  const invalidations = [
    queryClient.invalidateQueries({ queryKey: queryKeys.vms }),
    queryClient.invalidateQueries({ queryKey: queryKeys.adminVms }),
    queryClient.invalidateQueries({ queryKey: queryKeys.adminVmTasks }),
    queryClient.invalidateQueries({ queryKey: queryKeys.session }),
    queryClient.invalidateQueries({ queryKey: queryKeys.adminUsers }),
  ]
  if (id !== undefined) invalidations.push(queryClient.invalidateQueries({ queryKey: queryKeys.vm(id) }))
  await Promise.all(invalidations)
}
