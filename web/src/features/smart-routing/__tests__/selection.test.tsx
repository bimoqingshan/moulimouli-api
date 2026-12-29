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
      enable_groups: ['default', 'vip'],
      group_ratio: { default: 1, vip: 2 },
      vendor_name: undefined,
      vendor_icon: undefined,
      vendor_description: undefined,
    },
  ],
  vendors: [],
  groupRatio: { default: 1, vip: 2 },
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
it('saves only routing fields and shows a model-specific order for the selected key', async () => {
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
      routing: { strategy: 'cost', models: { alpha: ['vip'] } },
    })
  )
  const row = screen.getByRole('button', { name: /alpha/ })
  expect(within(row).getByText('vip')).not.toHaveClass('sr-only')
  await user.click(row)
  expect(row.getAttribute('aria-expanded')).toBe('true')
  await user.click(screen.getByRole('button', { name: 'Save changes' }))
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith('/api/token/', {
      id: 23,
      cross_group_retry: false,
      routing: { strategy: 'cost', groups: [], models: { alpha: ['vip'] } },
    })
  )
  page.rerender(view({ ...token, id: 24 }))
  expect(
    screen.getByRole('button', { name: /alpha/ }).getAttribute('aria-expanded')
  ).toBe('false')
  expect(
    screen
      .getByRole('button', { name: 'Follow site default' })
      .getAttribute('aria-pressed')
  ).toBe('true')
  expect(screen.getByText('Automatic selection')).toBeVisible()
  expect(put).toHaveBeenCalledOnce()
  page.rerender(
    view({ ...token, id: 25, group: 'auto', routing: { strategy: 'all' } })
  )
  expect(
    screen.getByRole('button', { name: 'All authorized groups' })
  ).toHaveAttribute('aria-pressed', 'true')
  expect(screen.getByText('Fixed order')).toBeVisible()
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
      screen
        .getByRole('button', { name: 'All authorized groups' })
        .getAttribute('aria-pressed')
    ).toBe('false')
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
  expect(expand).toHaveAttribute('aria-expanded', 'false')
  await user.click(expand)
  await user.click(screen.getByRole('button', { name: 'Speed first' }))
  await user.click(expand)
  expect(expand).toHaveTextContent('Speed first')
  const save = screen.getByRole('button', { name: 'Save changes' })
  expect(save.closest('fieldset')).toBeNull()
  expect(save).toBeEnabled()
})

it('keeps the group editor open when a multi-route model is narrowed to a single route', async () => {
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
  await user.click(screen.getByRole('button', { name: 'Multiple routes' }))
  await user.click(screen.getByRole('button', { name: /alpha/ }))
  expect(screen.getByRole('region', { name: 'Candidate routes' })).toBeVisible()
  expect(screen.queryByText('vip')).toBeNull()
  await user.click(screen.getByRole('button', { name: 'Advanced Settings' }))
  await user.click(screen.getByRole('combobox', { name: 'Add Auto group' }))
  await user.click(await screen.findByRole('option', { name: /vip/ }))
  expect(screen.getByRole('combobox', { name: 'Add Auto group' })).toBeEnabled()
  await user.click(screen.getByRole('button', { name: 'Done' }))
  expect(screen.getByText('No models found')).toBeInTheDocument()
  await user.click(screen.getByRole('button', { name: /Custom/ }))
  expect(screen.getByRole('button', { name: /alpha/ })).toHaveTextContent('vip')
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

it('allows long restore labels to wrap while a manual order has no groups selected', async () => {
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
  await user.click(screen.getByRole('button', { name: 'Manual order' }))
  expect(screen.getByRole('button', { name: 'Save changes' })).toBeDisabled()
  const restore = screen.getByRole('button', { name: 'Restore global Auto' })
  expect(restore).toHaveClass('max-w-full', 'whitespace-normal')
  await user.click(restore)
  expect(screen.getByRole('button', { name: 'Save changes' })).toBeEnabled()
})
