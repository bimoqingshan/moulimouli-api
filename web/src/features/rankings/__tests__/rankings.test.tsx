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
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import {
  act,
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'
import { STATUS_QUERY_KEY } from '@/lib/status-query'
import { Route } from '@/routes/rankings'

import { Rankings } from '..'
import type { RankingsSnapshot } from '../types'

vi.mock('@visactor/react-vchart', () => ({ VChart: () => null }))
vi.mock('@visactor/vchart', () => ({
  ThemeManager: { setCurrentTheme: vi.fn() },
}))

const empty: RankingsSnapshot = {
  models: [],
  vendors: [],
  top_movers: [],
  top_droppers: [],
  models_history: { points: [], models: [], buckets: 0 },
  vendor_share_history: { points: [], vendors: [], buckets: 0 },
}

const model = 'org/code-helper-plus+long-model-name'
const data: RankingsSnapshot = {
  ...empty,
  models: [
    {
      rank: 1,
      previous_rank: 3,
      model_name: model,
      vendor: 'Mouli Labs',
      category: 'programming',
      total_tokens: 700,
      share: 0.7,
      growth_pct: 20,
    },
  ],
  vendors: [
    {
      rank: 1,
      vendor: 'Mouli Labs',
      total_tokens: 700,
      share: 0.7,
      growth_pct: 20,
      models_count: 1,
      top_model: model,
    },
    {
      rank: 2,
      vendor: 'Various',
      total_tokens: 300,
      share: 0.3,
      growth_pct: 0,
      models_count: 1,
      top_model: '',
    },
  ],
  top_movers: [
    {
      model_name: model,
      vendor: 'Mouli Labs',
      rank_delta: 2,
      current_rank: 1,
      growth_pct: 20,
    },
  ],
  models_history: {
    buckets: 1,
    models: [
      { name: model, vendor: 'Mouli Labs', total: 700 },
      { name: 'Others', vendor: 'Various', total: 300 },
    ],
    points: [
      {
        model,
        vendor: 'Mouli Labs',
        label: 'Mon',
        ts: '2026-04-06',
        tokens: 700,
      },
      {
        model: 'Others',
        vendor: 'Various',
        label: 'Mon',
        ts: '2026-04-06',
        tokens: 300,
      },
    ],
  },
  vendor_share_history: {
    buckets: 1,
    vendors: [
      { name: 'Mouli Labs', total: 700, share: 0.7 },
      { name: 'Various', total: 300, share: 0.3 },
    ],
    points: [
      {
        vendor: 'Mouli Labs',
        label: 'Mon',
        ts: '2026-04-06',
        share: 0.7,
        tokens: 700,
      },
      {
        vendor: 'Various',
        label: 'Mon',
        ts: '2026-04-06',
        share: 0.3,
        tokens: 300,
      },
    ],
  },
}

const clients: QueryClient[] = []
afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  for (const client of clients.splice(0)) client.clear()
})

function renderRankings(url = '/rankings', pricing = true) {
  vi.spyOn(window, 'scrollTo').mockImplementation(() => {})
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false, staleTime: Infinity } },
  })
  clients.push(client)
  client.setQueryData(['notice'], { success: true, data: '' })
  client.setQueryData(STATUS_QUERY_KEY, {
    HeaderNavModules: JSON.stringify({ pricing }),
  })
  const root = createRootRoute()
  const rankings = createRoute({
    getParentRoute: () => root,
    path: '/rankings/',
    component: Rankings,
    validateSearch: Route.options.validateSearch,
  })
  const router = createRouter({
    routeTree: root.addChildren([rankings]),
    history: createMemoryHistory({ initialEntries: [url] }),
  })
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
  return router
}

it('shows the full aggregate including other models and routes named models and providers to pricing', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({ data: { success: true, data } })
  renderRankings()
  const panel = within(await screen.findByRole('tabpanel'))
  expect(await panel.findByText('1.0K')).toBeVisible()
  expect(
    panel.getByRole('img', {
      name: 'Provider token share over the past 7 days',
    })
  ).toBeVisible()
  const links = panel.getAllByRole('link', { name: model })
  expect(links.length).toBeGreaterThan(1)
  for (const link of links) {
    expect(link).toHaveAttribute(
      'href',
      `/pricing?model=${encodeURIComponent(model)}`
    )
  }
  const vendor = panel.getAllByRole('link', { name: 'Mouli Labs' })[0]
  expect(
    new URL(
      vendor.getAttribute('href') ?? '',
      window.location.origin
    ).searchParams.get('vendor')
  ).toBe('Mouli Labs')
  expect(
    panel.getByText('Daily token usage by model over the past 7 days')
  ).toBeVisible()
})

it('supports keyboard period changes, back navigation and empty windows without stale rows', async () => {
  const user = userEvent.setup()
  vi.spyOn(api, 'get').mockImplementation(async (_, config) => ({
    data: {
      success: true,
      data:
        (config?.params as { period?: string } | undefined)?.period === 'month'
          ? empty
          : data,
    },
  }))
  const router = renderRankings('/rankings?period=week')
  const week = await screen.findByRole('tab', { name: '7 days' })
  const periods = screen.getByRole('tablist', { name: 'Period' })
  expect(periods).toHaveClass('grid-cols-4')
  expect(week).toHaveClass('min-h-11', 'wrap-anywhere', 'whitespace-normal')
  expect(periods).toAppearBefore(screen.getByRole('tabpanel'))
  expect(week).toHaveAttribute('aria-selected', 'true')
  await screen.findByText('1.0K')
  week.focus()
  await user.keyboard('{ArrowRight}{Enter}')
  expect(await screen.findByText('No usage in this period')).toBeVisible()
  const currentPanel = within(screen.getByRole('tabpanel'))
  expect(currentPanel.getByRole('status')).toHaveTextContent(
    'Choose another period to check for activity.'
  )
  expect(screen.queryByText(model)).toBeNull()
  expect(screen.getByRole('tab', { name: '30 days' })).toHaveAttribute(
    'aria-selected',
    'true'
  )
  expect(router.state.location.search).toMatchObject({ period: 'month' })
  act(() => router.history.back())
  await waitFor(() => expect(week).toHaveAttribute('aria-selected', 'true'))
  expect(await screen.findByText('1.0K')).toBeVisible()
})

it('retries loading the selected time window after an API error', async () => {
  const user = userEvent.setup()
  let unavailable = true
  const get = vi.spyOn(api, 'get').mockImplementation(async (path) => {
    if (path !== '/api/rankings') return { data: { success: true, data: [] } }
    if (unavailable) return { data: { success: false, message: 'Unavailable' } }
    return { data: { success: true, data } }
  })
  renderRankings('/rankings?period=year')
  expect(await screen.findByText('Unable to load rankings')).toBeVisible()
  unavailable = false
  await user.click(screen.getByRole('button', { name: 'Retry' }))
  expect(await screen.findByText('1.0K')).toBeVisible()
  expect(get).toHaveBeenCalledWith('/api/rankings', {
    params: { period: 'year' },
  })
})

it('keeps ranking text readable when pricing is disabled', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      data: { ...data, models: [{ ...data.models[0], vendor: 'Unknown' }] },
    },
  })
  renderRankings('/rankings?period=invalid', false)
  const main = within(await screen.findByRole('main'))
  expect(await main.findByText('Unknown')).toBeVisible()
  expect(main.getByRole('tab', { name: '7 days' })).toHaveAttribute(
    'aria-selected',
    'true'
  )
  expect(main.getAllByText(model)[0]).toBeVisible()
  expect(main.queryByRole('link')).toBeNull()
})

it('keeps the leaderboard and aggregate if buckets are empty and avoids links for unknown providers', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      data: {
        ...empty,
        models: [{ ...data.models[0], vendor: 'Unknown' }],
        models_history: {
          ...empty.models_history,
          models: data.models_history.models,
        },
      },
    },
  })
  renderRankings()
  const main = within(await screen.findByRole('main'))
  expect(await main.findByText('1.0K')).toBeVisible()
  expect(main.getByRole('link', { name: model })).toBeVisible()
  expect(main.getByText('Unknown')).toBeVisible()
  expect(main.queryByRole('link', { name: 'Unknown' })).toBeNull()
  expect(main.getByText('No vendor data available')).toBeVisible()
})
