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
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'
import { STATUS_QUERY_KEY } from '@/lib/status-query'

import { CatalogOverview } from '../catalog-overview'

vi.mock('@/lib/lobe-icon', () => ({
  getLobeIcon: (name: string) => <span>{name}</span>,
}))

function renderCatalog() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  client.setQueryData(STATUS_QUERY_KEY, {
    price: 1,
    usd_exchange_rate: 1,
  })
  client.setQueryData(['pricing'], {
    success: true,
    data: [
      {
        id: 1,
        model_name: 'example-model',
        vendor_id: 1,
        quota_type: 0,
        model_ratio: 1,
        completion_ratio: 2,
        enable_groups: ['default'],
      },
    ],
    vendors: [{ id: 1, name: 'Example Vendor' }],
    group_ratio: {},
    usable_group: {},
    supported_endpoint: {},
    auto_groups: [],
  })
  const rootRoute = createRootRoute({ component: CatalogOverview })
  const router = createRouter({
    history: createMemoryHistory({ initialEntries: ['/'] }),
    routeTree: rootRoute,
  })
  return render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
}

describe('homepage model catalog', () => {
  afterEach(() => vi.restoreAllMocks())

  it('shows provider cards without a divider, heading or count when loaded', async () => {
    vi.spyOn(api, 'get').mockResolvedValue({
      data: { success: true, data: { models: [] } },
    })

    renderCatalog()

    const heading = await screen.findByRole('heading', {
      name: 'Models from the providers you use',
    })
    const vendor = screen.getByText('Example Vendor', {
      selector: '#catalog *',
    })
    expect(heading).toAppearBefore(vendor)
    expect(vendor).toBeVisible()
    expect(vendor.closest('#catalog')).not.toHaveClass('border-t')
    expect(screen.queryByText('Connected providers')).not.toBeInTheDocument()
    expect(screen.queryByText(/providers connected/)).not.toBeInTheDocument()
  })

  it('keeps the page background visible without a full-section overlay', async () => {
    vi.spyOn(api, 'get').mockResolvedValue({
      data: { success: true, data: { models: [] } },
    })

    renderCatalog()

    const catalog = (await screen.findByRole('tabpanel')).closest('section')
    expect(catalog).toBeInTheDocument()
    expect(
      catalog?.querySelector(':scope > [aria-hidden="true"].absolute.inset-0')
    ).toBeNull()
  })

  it('renders category tabs without the removed availability header bar', async () => {
    vi.spyOn(api, 'get').mockResolvedValue({
      data: { success: true, data: { models: [] } },
    })

    renderCatalog()

    const textTab = await screen.findByRole('tabpanel')
    expect(textTab).toBeInTheDocument()
    expect(screen.queryByText('Model availability')).not.toBeInTheDocument()
    expect(
      screen.queryByText('Recent request success · last 24 hours')
    ).not.toBeInTheDocument()
  })

  it('shows request totals, success rate, and model prices', async () => {
    vi.spyOn(api, 'get').mockImplementation(async (url) => {
      if (url === '/api/perf-metrics/summary') {
        return {
          data: {
            success: true,
            data: {
              models: [
                {
                  model_name: 'example-model',
                  avg_latency_ms: 3620,
                  success_rate: 75,
                  avg_tps: 8400,
                  request_count: 4,
                },
              ],
              recent_success_series: {
                'example-model': [{ ts: 100, success_rate: 75 }],
              },
            },
          },
        }
      }
      throw new Error(`Unexpected request: ${url}`)
    })

    renderCatalog()

    await waitFor(() => {
      expect(api.get).toHaveBeenCalledWith('/api/perf-metrics/summary', {
        params: { hours: 24, recent_model: ['example-model'] },
        paramsSerializer: { indexes: null },
      })
    })
    const textTab = await screen.findByRole('tabpanel')
    const modelRow = within(textTab)
      .getByText('example-model')
      .closest('[class*="grid-cols-[minmax"]')
    expect(modelRow).not.toBeNull()
    expect(
      within(modelRow as HTMLElement).queryByText('Requests:')
    ).not.toBeInTheDocument()
    expect(within(modelRow as HTMLElement).getByText('75%')).toBeVisible()
    expect(within(modelRow as HTMLElement).getByText('3.62s')).toBeVisible()
    expect(within(modelRow as HTMLElement).getByText('8.4Kt/s')).toBeVisible()
    expect(
      within(modelRow as HTMLElement).getByLabelText(
        'Performance metrics for the last 24 hours'
      )
    ).toBeVisible()
    expect(
      within(modelRow as HTMLElement).getByLabelText(
        'Performance metrics for the last 24 hours'
      ).parentElement
    ).toHaveClass('items-center', 'justify-end')
    const prices = within(modelRow as HTMLElement).getByLabelText(
      'Performance metrics for the last 24 hours'
    ).parentElement?.previousElementSibling
    expect(within(prices as HTMLElement).getByText('Input')).toBeVisible()
    expect(within(prices as HTMLElement).getByText('Output')).toBeVisible()
  })

  it('shows a valid success rate and omits the request count', async () => {
    vi.spyOn(api, 'get').mockImplementation(async () => ({
      data: {
        success: true,
        data: {
          models: [
            {
              model_name: 'example-model',
              avg_latency_ms: 3620,
              success_rate: 100,
              avg_tps: 8400,
              request_count: 0,
            },
          ],
          recent_success_series: {
            'example-model': [{ ts: 100, success_rate: 100 }],
          },
        },
      },
    }))

    renderCatalog()

    const textTab = await screen.findByRole('tabpanel')
    const modelRow = within(textTab)
      .getByText('example-model')
      .closest('[class*="grid-cols-[minmax"]')
    expect(modelRow).not.toBeNull()
    const status = within(modelRow as HTMLElement).getByText('Status')
    await waitFor(() => {
      expect(status.nextElementSibling).toHaveTextContent('100%')
    })
    expect(within(modelRow as HTMLElement).getAllByText('100%')).toHaveLength(1)
    expect(
      within(modelRow as HTMLElement).queryByText('Requests:')
    ).not.toBeInTheDocument()
  })
})
