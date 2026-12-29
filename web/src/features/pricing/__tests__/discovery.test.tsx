/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, renderHook, waitFor } from '@testing-library/react'
import { afterEach, it, expect, vi } from 'vitest'

import { api } from '@/lib/api'
import { createAppQueryClient } from '@/lib/query-client'
import { STATUS_QUERY_KEY } from '@/lib/status-query'
import { useAuthStore } from '@/stores/auth-store'

import { useCampaigns } from '../hooks/use-campaigns'
import { useCatalogMetrics, useDiscovery } from '../hooks/use-discovery'

const client = new QueryClient({
  defaultOptions: { queries: { staleTime: Infinity } },
})
function wrapper({ children }: { children: React.ReactNode }) {
  return <QueryClientProvider client={client}>{children}</QueryClientProvider>
}
afterEach(() => {
  vi.restoreAllMocks()
  client.clear()
  localStorage.clear()
  useAuthStore.setState(useAuthStore.getInitialState(), true)
})
it('persists favorites on this device and separates accounts', () => {
  const user = { id: 31, username: 'reader', role: 1 }
  useAuthStore.getState().auth.setUser(user)
  const first = renderHook(() => useDiscovery([], 'all'), { wrapper })
  act(() => first.result.current.toggle('alpha'))
  first.unmount()
  const { result } = renderHook(() => useDiscovery([], 'all'), { wrapper })
  expect(result.current.favorites).toEqual(['alpha'])
  act(() => useAuthStore.getState().auth.setUser({ ...user, id: 32 }))
  expect(result.current.favorites).toEqual([])
})
it('keeps daily and manual campaigns available in the bell after dismissal', () => {
  const campaigns = ['daily', 'manual'].map((frequency) => ({
    title: frequency,
    action: 'View',
    body: 'Details',
    target: '/pricing',
    start: '2020-01-01T00:00:00Z',
    end: '2100-01-01T00:00:00Z',
    audience: 'all',
    frequency,
  }))
  client.setQueryData(STATUS_QUERY_KEY, {
    catalog_promotion: { campaigns, references: [] },
  })
  const first = renderHook(useCampaigns, { wrapper })
  expect(first.result.current.open).toBe(true)
  expect(first.result.current.auto.map((c) => c.title)).toEqual(['daily'])
  act(() => first.result.current.close())
  first.unmount()
  const { result } = renderHook(useCampaigns, { wrapper })
  expect(result.current.open).toBe(false)
  expect(result.current.active.map((c) => c.title)).toEqual(['daily', 'manual'])
})
it('loads the 24h catalog summary when enabled and skips it when disabled', async () => {
  const get = vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      data: {
        summary: {
          avg_latency_ms: 800,
          success_rate: 99.2,
          avg_tps: 55,
        },
        models: [
          {
            model_name: 'alpha',
            avg_latency_ms: 800,
            success_rate: 99.2,
            avg_tps: 55,
            request_count: 120,
          },
        ],
        recent_success_series: {
          alpha: [{ ts: 3600, success_rate: 100 }],
          idle: [{ ts: 3600, success_rate: 90 }],
        },
      },
    },
  })
  const empty = renderHook(() => useCatalogMetrics('guest:', false), {
    wrapper,
  })
  expect(get).not.toHaveBeenCalled()
  empty.unmount()

  const { result } = renderHook(() => useCatalogMetrics('guest:', true), {
    wrapper,
  })
  await waitFor(() =>
    expect(result.current.perfByModel.get('alpha')?.success_rate).toBe(99.2)
  )
  expect(get).toHaveBeenCalledWith('/api/perf-metrics/summary', {
    params: { hours: 24, recent_model: undefined },
    paramsSerializer: { indexes: null },
  })
  expect(result.current.metrics.data?.summary?.success_rate).toBe(99.2)
  expect(
    result.current.perfByModel.get('alpha')?.recent_success_series
  ).toEqual([{ ts: 3600, success_rate: 100 }])
  expect(result.current.perfByModel.get('idle')?.recent_success_series).toEqual(
    [{ ts: 3600, success_rate: 90 }]
  )
  expect(
    Number.isNaN(result.current.perfByModel.get('idle')?.success_rate)
  ).toBe(true)
})

it('shows today’s full success rate while filtering route health by group', async () => {
  const get = vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      data: {
        enabled: true,
        window_start: 172800,
        window_end: 777600,
        routes: [
          {
            group: 'default',
            model_name: 'alpha',
            avg_latency_ms: 800,
            success_rate: 96,
            avg_tps: 55,
            request_count: 100,
            days: [
              { request_count: 50, success_rate: 94 },
              { request_count: 50, success_rate: 98 },
            ],
          },
          {
            group: 'other',
            model_name: 'alpha',
            avg_latency_ms: 400,
            success_rate: 100,
            avg_tps: 65,
            request_count: 50,
            days: [null, { request_count: 50, success_rate: 100 }],
          },
        ],
      },
    },
  })
  const empty = renderHook(() => useDiscovery([], 'all'), { wrapper })
  expect(get).not.toHaveBeenCalled()
  empty.unmount()
  const models = [
    {
      id: 1,
      model_name: 'alpha',
      quota_type: 0,
      completion_ratio: 1,
      model_ratio: 1,
      enable_groups: ['default', 'other'],
    },
  ]
  const { result } = renderHook(() => useDiscovery(models, 'default'), {
    wrapper,
  })
  await waitFor(() =>
    expect(result.current.perfByModel.get('alpha')?.success_rate).toBe(96)
  )
  expect(get).toHaveBeenCalledWith('/api/perf-metrics/routes')
  expect(result.current.perfSummary?.summary?.success_rate).toBe(99)
})

it('keeps the catalog usable on a metrics 500 without changing ordinary error navigation', async () => {
  const redirect = vi.fn()
  const queryClient = createAppQueryClient(redirect)
  const failure = { response: { status: 500 } }
  vi.spyOn(api, 'get').mockRejectedValue(failure)
  const models = [
    {
      id: 1,
      model_name: 'alpha',
      quota_type: 0,
      completion_ratio: 1,
      model_ratio: 1,
      enable_groups: ['default'],
    },
  ]
  const { result, unmount } = renderHook(() => useDiscovery(models, 'all'), {
    wrapper: ({ children }) => (
      <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
    ),
  })
  await waitFor(() => expect(result.current.metricState).toBe('error'))
  expect(result.current.results).toEqual(models)
  expect(redirect).not.toHaveBeenCalled()
  await expect(
    queryClient.fetchQuery({
      queryKey: ['page-data'],
      queryFn: () => api.get('/api/pricing'),
      retry: false,
      meta: { errorToast: false },
    })
  ).rejects.toBe(failure)
  expect(redirect).toHaveBeenCalledOnce()
  unmount()
  queryClient.clear()
})

it('weights sibling IDs once, keeps unattributed failures separate and ranks the matching family', async () => {
  const catalog = ['root', 'alternate', 'other'].map((model_name, id) => ({
    id,
    model_name,
    route_root: id < 2 ? 'root' : undefined,
    quota_type: 0,
    completion_ratio: 1,
    model_ratio: 1,
    enable_groups: ['default'],
  }))
  const samples = [
    ['root', 'default', 1, 0, 100],
    ['alternate', 'default', 9, 100, 200],
    ['other', 'auto', 2, 0, 400],
  ] as const
  const get = vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      data: {
        enabled: true,
        window_start: 3600,
        window_end: 604800,
        routes: samples.map(
          ([
            model_name,
            group,
            request_count,
            success_rate,
            avg_latency_ms,
          ]) => ({
            model_name,
            group,
            request_count,
            success_rate,
            avg_latency_ms,
            avg_tps: 0,
            days: [
              null,
              null,
              null,
              null,
              null,
              null,
              { request_count, success_rate },
            ],
          })
        ),
      },
    },
  })
  const { result, rerender } = renderHook(
    (group: string) => useDiscovery([catalog[2], catalog[1]], group, catalog),
    { wrapper, initialProps: 'all' }
  )
  await waitFor(() => expect(result.current.metricState).toBe('ready'))
  const root = result.current.perfByModel.get('root')
  expect(root).toMatchObject({
    request_count: 10,
    success_rate: 90,
    avg_latency_ms: 190,
  })
  expect(root?.days?.at(-1)).toEqual({ request_count: 10, success_rate: 90 })
  expect(result.current.perfByModel.get('other')).toMatchObject({
    unassigned_count: 2,
    success_rate: 0,
  })
  act(() => result.current.setMode('stable'))
  expect(result.current.results.map((m) => m.model_name)).toEqual([
    'alternate',
    'other',
  ])
  rerender('default')
  expect(result.current.perfByModel.has('other')).toBe(false)
  expect(result.current.results.map((m) => m.model_name)).toEqual(['alternate'])
  expect(get).toHaveBeenCalledTimes(1)
})
