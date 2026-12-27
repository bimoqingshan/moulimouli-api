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
import { STATUS_QUERY_KEY } from '@/lib/status-query'
import { useAuthStore } from '@/stores/auth-store'

import { useCampaigns } from '../hooks/use-campaigns'
import { useDiscovery } from '../hooks/use-discovery'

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
it('loads 24h performance summary automatically when models are present and skips when empty', async () => {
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
      enable_groups: ['default'],
    },
  ]
  const { result } = renderHook(() => useDiscovery(models, 'all'), { wrapper })
  await waitFor(() =>
    expect(result.current.perfByModel.get('alpha')?.success_rate).toBe(99.2)
  )
  expect(get).toHaveBeenCalledWith('/api/perf-metrics/summary', {
    params: { hours: 24, recent_model: undefined },
    paramsSerializer: { indexes: null },
  })
  expect(result.current.perfSummary?.summary?.success_rate).toBe(99.2)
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
