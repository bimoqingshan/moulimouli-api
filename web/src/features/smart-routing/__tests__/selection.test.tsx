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
import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it, vi } from 'vitest'

import { SectionPageLayout } from '@/components/layout'
import { apiKeySchema } from '@/features/keys/types'
import { indexRouteMetrics } from '@/features/performance-metrics/lib/route-metrics'
import { api } from '@/lib/api'
import { STATUS_QUERY_KEY } from '@/lib/status-query'

import { RoutingEditor } from '../RoutingEditor'

const token = apiKeySchema.parse({
  id: 23,
  name: 'demo',
  key: '',
  group: 'default',
  status: 1,
  remain_quota: 33,
  used_quota: 0,
  unlimited_quota: false,
  expired_time: -1,
  created_time: 1,
  accessed_time: 1,
  model_limits_enabled: false,
})
const pricing = {
  models: [
    {
      id: 1,
      key: 'alpha',
      model_name: 'alpha',
      quota_type: 0,
      completion_ratio: 1,
      model_ratio: 1,
      enable_groups: ['default', 'Route-B'],
      group_ratio: { default: 1, 'Route-B': 2 },
      vendor_name: undefined,
      vendor_icon: undefined,
      vendor_description: undefined,
    },
  ],
  vendors: [],
  groupRatio: { default: 1, 'Route-B': 2 },
  usableGroup: { auto: { desc: 'Auto', ratio: 1 } },
  autoGroups: ['default'],
  modelOrder: undefined,
  endpointMap: {},
  priceRate: 1,
  usdExchangeRate: 1,
  isLoading: false,
  error: null,
  refetch: vi.fn(),
}
afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})
it('preserves model overrides without showing internal names and loads the selected key’s strategy', async () => {
  const user = userEvent.setup()
  const put = vi
    .spyOn(api, 'put')
    .mockResolvedValue({ data: { success: true, data: token } })
  const client = new QueryClient()
  const view = (current: typeof token) => (
    <QueryClientProvider client={client}>
      <RoutingEditor
        key={current.id}
        token={current}
        config={{ groups: ['default'], max_count: 3 }}
        pricing={pricing}
      />
    </QueryClientProvider>
  )
  const page = render(
    view({
      ...token,
      group: 'auto',
      routing: { strategy: 'cost', models: { alpha: ['Route-B'] } },
    })
  )
  const row = screen.getByRole('button', { name: /alpha/ })
  expect(within(row).getByText('Custom rule')).toBeVisible()
  expect(screen.queryByText(/Route-B/)).toBeNull()
  await user.click(row)
  expect(row.getAttribute('aria-expanded')).toBe('true')
  await user.click(screen.getByRole('button', { name: 'Save changes' }))
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith('/api/token/', {
      id: 23,
      cross_group_retry: false,
      routing: { strategy: 'cost', groups: [], models: { alpha: ['Route-B'] } },
    })
  )
  page.rerender(view({ ...token, id: 24 }))
  expect(
    screen.getByRole('button', { name: /alpha/ }).getAttribute('aria-expanded')
  ).toBe('false')
  expect(
    screen
      .getByRole('button', { name: 'Smart balance' })
      .getAttribute('aria-pressed')
  ).toBe('true')
  expect(screen.getByText('Automatic selection')).toBeVisible()
  expect(put).toHaveBeenCalledOnce()
  page.rerender(
    view({ ...token, id: 25, group: 'auto', routing: { strategy: 'all' } })
  )
  expect(screen.getByText(/This key uses a fixed route order/)).toBeVisible()
  expect(
    screen.queryByRole('button', { name: 'All authorized groups' })
  ).toBeNull()
  expect(screen.getByRole('button', { name: 'Save changes' })).toBeDisabled()
  await user.click(screen.getByRole('button', { name: 'Smart balance' }))
  await user.click(screen.getByRole('button', { name: 'Save changes' }))
  await waitFor(() =>
    expect(put).toHaveBeenLastCalledWith('/api/token/', {
      id: 25,
      cross_group_retry: false,
      routing: { strategy: 'balanced', groups: [], models: {} },
    })
  )
})

it('shows the inherited strategy and preserves it when only retry changes', async () => {
  const user = userEvent.setup()
  const client = new QueryClient()
  client.setQueryData(STATUS_QUERY_KEY, { default_routing_strategy: 'speed' })
  const put = vi.spyOn(api, 'put').mockResolvedValue({
    data: { success: true, data: token },
  })
  render(
    <QueryClientProvider client={client}>
      <RoutingEditor
        token={{ ...token, group: 'auto', cross_group_retry: true }}
        pricing={pricing}
        config={{ groups: ['default', 'Route-B'], max_count: 3 }}
      />
    </QueryClientProvider>
  )
  expect(screen.getByRole('button', { name: 'Speed first' })).toHaveAttribute(
    'aria-pressed',
    'true'
  )
  expect(screen.queryByText('Unsaved changes')).toBeNull()
  await user.click(
    screen.getByRole('switch', { name: 'Retry on another route' })
  )
  await user.click(screen.getByRole('button', { name: 'Save changes' }))
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith('/api/token/', {
      id: 23,
      cross_group_retry: false,
      routing: { strategy: undefined, groups: [], models: {} },
    })
  )
})

it.each([
  ['Smart balance', 'balanced', /60%/],
  ['Price first', 'cost', /lowest reference price/],
  ['Stability first', 'stability', /highest 7-day/],
  ['Speed first', 'speed', /lowest 7-day/],
] as const)(
  'selecting %s shows its rule and saves the strategy',
  async (label, strategy, rule) => {
    const user = userEvent.setup()
    const saved = apiKeySchema.parse({
      ...token,
      group: 'auto',
      routing: { strategy },
    })
    const put = vi
      .spyOn(api, 'put')
      .mockResolvedValue({ data: { success: true, data: saved } })
    const client = new QueryClient()
    const view = (current: typeof token) => (
      <QueryClientProvider client={client}>
        <RoutingEditor
          token={current}
          config={{ groups: ['default'], max_count: 3 }}
          pricing={pricing}
        />
      </QueryClientProvider>
    )
    const page = render(view(token))
    const button = screen.getByRole('button', { name: label })
    button.focus()
    await user.keyboard('{Enter}')
    expect(button.getAttribute('aria-pressed')).toBe('true')
    expect(screen.getByText(rule)).toBeTruthy()
    expect(
      screen.queryByRole('button', { name: 'All authorized groups' })
    ).toBeNull()
    expect(screen.queryByRole('button', { name: 'Manual order' })).toBeNull()
    await user.click(screen.getByRole('button', { name: 'Save changes' }))
    await waitFor(() =>
      expect(put).toHaveBeenCalledWith('/api/token/', {
        id: 23,
        cross_group_retry: true,
        routing: { strategy, groups: [], models: {} },
      })
    )
    page.unmount()
    render(view(saved))
    expect(
      screen.getByRole('button', { name: label }).getAttribute('aria-pressed')
    ).toBe('true')
  }
)

it('keeps presets in two columns and the save button usable with a long key name', () => {
  const name = 'team-'.repeat(50)
  render(
    <QueryClientProvider client={new QueryClient()}>
      <RoutingEditor
        token={{ ...token, name }}
        pricing={pricing}
        config={{ groups: ['default'], max_count: 3 }}
      />
    </QueryClientProvider>
  )
  expect(screen.getByLabelText('Default scheduling strategy')).toHaveClass(
    'grid',
    'grid-cols-2'
  )
  expect(
    screen
      .getByText((text) => text.startsWith(name))
      .classList.contains('truncate')
  ).toBe(true)
  expect(
    screen
      .getByRole('button', { name: 'Save changes' })
      .hasAttribute('disabled')
  ).toBe(false)
})

it('keeps save and search outside the scrolling model results on wide screens', async () => {
  const user = userEvent.setup()
  render(
    <QueryClientProvider client={new QueryClient()}>
      <RoutingEditor
        token={token}
        pricing={pricing}
        config={{ groups: ['default'], max_count: 3 }}
      />
    </QueryClientProvider>
  )
  const results = screen.getByRole('list', { name: 'Model routes' })
  expect(results).toHaveClass('overflow-y-auto')
  expect(results).toContainElement(
    screen.getByRole('button', { name: /alpha/ })
  )
  const search = screen.getByRole('searchbox', { name: 'Search models' })
  expect(results).not.toContainElement(search)
  expect(
    screen.getByRole('button', { name: 'Save changes' }).closest('.sticky')
  ).toBeNull()
  await user.keyboard('{Control>}k{/Control}')
  expect(search).not.toHaveFocus()
})

it('on small screens toggles the strategy controls and keeps save in a separate page footer', async () => {
  const matchMedia = window.matchMedia
  vi.stubGlobal('matchMedia', (query: string) => ({
    ...matchMedia(query),
    matches: query.includes('width <') || matchMedia(query).matches,
  }))
  const user = userEvent.setup()
  render(
    <QueryClientProvider client={new QueryClient()}>
      <SectionPageLayout>
        <SectionPageLayout.Content>
          <RoutingEditor
            token={token}
            pricing={pricing}
            config={{ groups: ['default'], max_count: 3 }}
          />
        </SectionPageLayout.Content>
      </SectionPageLayout>
    </QueryClientProvider>
  )
  expect(screen.getByRole('list', { name: 'Model routes' })).not.toHaveClass(
    'overflow-y-auto'
  )
  const expand = screen.getByRole('button', {
    name: /Default scheduling strategy/,
  })
  expect(expand).toHaveAttribute('aria-expanded', 'true')
  await user.click(screen.getByRole('button', { name: 'Speed first' }))
  await user.click(expand)
  expect(expand).toHaveTextContent('Speed first')
  const save = screen.getByRole('button', { name: 'Save changes' })
  expect(save.closest('fieldset')).toBeNull()
  expect(save).toBeEnabled()
})

it('offers exactly four strategies and an automatic retry switch without editable groups', async () => {
  const user = userEvent.setup()
  const put = vi
    .spyOn(api, 'put')
    .mockResolvedValue({ data: { success: true, data: token } })
  render(
    <QueryClientProvider client={new QueryClient()}>
      <RoutingEditor
        token={{
          ...token,
          group: 'auto',
          routing: { strategy: 'balanced' },
          cross_group_retry: true,
        }}
        pricing={pricing}
        config={{ groups: ['default', 'Route-B'], max_count: 3 }}
      />
    </QueryClientProvider>
  )
  const choices = within(screen.getByLabelText('Default scheduling strategy'))
  expect(choices.getAllByRole('button')).toHaveLength(4)
  expect(
    choices.getByRole('button', { name: 'Smart balance' })
  ).toHaveAttribute('aria-pressed', 'true')
  await user.click(screen.getByRole('button', { name: 'Multiple routes' }))
  await user.click(screen.getByRole('button', { name: /alpha/ }))
  expect(screen.getByRole('region', { name: 'Candidate routes' })).toBeVisible()
  expect(screen.queryByText(/Route-B|Route-C|Cross-group retry/)).toBeNull()
  expect(screen.queryByRole('button', { name: 'Advanced Settings' })).toBeNull()
  expect(screen.queryByRole('combobox', { name: 'Add Auto group' })).toBeNull()
  await user.click(
    screen.getByRole('switch', { name: 'Retry on another route' })
  )
  await user.click(screen.getByRole('button', { name: 'Save changes' }))
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith('/api/token/', {
      id: 23,
      cross_group_retry: false,
      routing: { strategy: 'balanced', groups: [], models: {} },
    })
  )
})

it('shows measured daily rates in collapsed rows without inventing data on idle days', () => {
  const metrics = indexRouteMetrics({
    enabled: true,
    window_start: 86400,
    window_end: 691200,
    routes: [
      {
        model_name: 'alpha',
        group: 'default',
        avg_latency_ms: 420,
        avg_tps: 50,
        request_count: 4,
        success_rate: 75,
        days: [
          null,
          null,
          null,
          null,
          null,
          { request_count: 1, success_rate: 0 },
          { request_count: 3, success_rate: 100 },
        ],
      },
    ],
  })
  render(
    <QueryClientProvider client={new QueryClient()}>
      <RoutingEditor
        token={token}
        pricing={pricing}
        metrics={metrics}
        config={{ groups: ['default'], max_count: 3 }}
      />
    </QueryClientProvider>
  )
  const row = within(screen.getByRole('button', { name: /alpha/ }))
  expect(row.getByText('75.00%')).toBeVisible()
  const days = within(
    row.getByRole('img', { name: 'Daily success rate, oldest to newest' })
  )
  expect(days.getAllByTitle(/No samples/)).toHaveLength(5)
  expect(days.getByTitle(/ · 0.00%/)).toBeVisible()
})

it('shows separate channel rates and counts legacy samples only once in the key’s total', async () => {
  const user = userEvent.setup()
  const sample = {
    model_name: 'alpha',
    group: 'default',
    avg_latency_ms: 420,
    avg_tps: 50,
    request_count: 1,
    success_rate: 100,
    days: [null, null, null, null, null, null, null],
  }
  const metrics = indexRouteMetrics({
    enabled: true,
    window_start: 86400,
    window_end: 691200,
    routes: [
      { ...sample, channel_id: 24 },
      { ...sample, channel_id: 25, success_rate: 0 },
      { ...sample, request_count: 2 },
      { ...sample, group: 'Route-B', channel_id: 27, request_count: 8 },
    ],
  })
  render(
    <QueryClientProvider client={new QueryClient()}>
      <RoutingEditor
        token={{
          ...token,
          group: 'auto',
          routing: { strategy: 'balanced', models: { alpha: ['default'] } },
        }}
        pricing={{
          ...pricing,
          models: [
            {
              ...pricing.models[0],
              channel_routes: [
                { group: 'default', channel_id: 24 },
                { group: 'default', channel_id: 25 },
                { group: 'default', channel_id: 26 },
                { group: 'Route-B', channel_id: 27 },
              ],
            },
          ],
        }}
        metrics={metrics}
        config={{ groups: ['default'], max_count: 3 }}
      />
    </QueryClientProvider>
  )
  const row = screen.getByRole('button', { name: /alpha/ })
  expect(row).toHaveTextContent('75.00%')
  expect(row).toHaveTextContent('3 routes')
  await user.click(row)
  const pool = within(screen.getByRole('region', { name: 'Candidate routes' }))
  const lines = pool.getAllByRole('listitem')
  expect(lines).toHaveLength(3)
  expect(screen.getByText('Root model')).toBeVisible()
  expect(pool.queryByText('Root model')).toBeNull()
  expect(lines[0]).toHaveTextContent('#24')
  expect(lines[0]).toHaveTextContent('100.00%')
  expect(lines[1]).toHaveTextContent('#25')
  expect(within(lines[1]).getByText('0.00%')).toBeVisible()
  expect(lines[2]).toHaveTextContent('#26')
  expect(lines[2]).toHaveTextContent('No samples')
  expect(pool.queryByText(/#27/)).toBeNull()
})

it('lets an old manual key switch to smart scheduling without exposing its order', async () => {
  const user = userEvent.setup()
  const put = vi
    .spyOn(api, 'put')
    .mockResolvedValue({ data: { success: true, data: token } })
  render(
    <QueryClientProvider client={new QueryClient()}>
      <RoutingEditor
        token={{ ...token, group: 'auto', auto_groups: ['Route-B'] }}
        pricing={pricing}
        config={{ groups: ['default', 'Route-B'], max_count: 3 }}
      />
    </QueryClientProvider>
  )
  expect(screen.queryByText(/Route-B/)).toBeNull()
  expect(screen.getByRole('button', { name: 'Save changes' })).toBeDisabled()
  await user.click(screen.getByRole('button', { name: 'Stability first' }))
  expect(put).not.toHaveBeenCalled()
  await user.click(screen.getByRole('button', { name: 'Save changes' }))
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith('/api/token/', {
      id: 23,
      cross_group_retry: false,
      routing: { strategy: 'stability', groups: [], models: {} },
    })
  )
})
