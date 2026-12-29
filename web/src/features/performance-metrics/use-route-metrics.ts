import { useQuery } from '@tanstack/react-query'

import { requireServerSuccess } from '@/lib/server-error-message'
import { useAuthStore } from '@/stores/auth-store'

import { getRouteMetrics } from './api'
import { indexRouteMetrics, type RouteMetricsState } from './lib/route-metrics'

export function useRouteMetrics(enabled: boolean) {
  const user = useAuthStore((s) => s.auth.user)
  const metrics = useQuery({
    queryKey: ['route-metrics', user?.id ?? 'guest', user?.group ?? ''],
    enabled,
    queryFn: async () => requireServerSuccess(await getRouteMetrics()).data,
    select: indexRouteMetrics,
    staleTime: 60_000,
    refetchInterval: 60_000,
    retry: false,
    meta: { errorToast: false, redirectOnServerError: false },
  })
  let state: RouteMetricsState = 'ready'
  if (metrics.isError) state = 'error'
  else if (metrics.isPending) state = 'loading'
  else if (!metrics.data.enabled) state = 'disabled'
  return { metrics, state }
}
