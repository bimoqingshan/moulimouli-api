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
import userEvent from '@testing-library/user-event'
import i18n from 'i18next'
import { afterEach, describe, expect, it, vi } from 'vitest'

import type { PricingModel } from '@/features/pricing/types'
import zhTW from '@/i18n/locales/zh-TW.json'
import zhCN from '@/i18n/locales/zh.json'
import { api } from '@/lib/api'
import { STATUS_QUERY_KEY } from '@/lib/status-query'
import { useAuthStore } from '@/stores/auth-store'

import { CatalogOverview } from '../catalog-overview'

const textModel: PricingModel = {
  id: 1,
  model_name: 'example-model',
  vendor_id: 1,
  quota_type: 0,
  model_ratio: 1,
  completion_ratio: 2,
  enable_groups: ['default'],
}

const imageModel: PricingModel = {
  ...textModel,
  id: 2,
  model_name: 'test-image',
  quota_type: 1,
  model_price: 0.03,
}

async function renderCatalog(
  models = [textModel],
  status: Record<string, unknown> = {}
) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false, gcTime: 0 } },
  })
  client.setQueryData(STATUS_QUERY_KEY, {
    price: 1,
    usd_exchange_rate: 1,
    ...status,
  })
  const account = useAuthStore.getState().auth.user
  const pricingKey = account
    ? ['pricing', account.id, account.group]
    : ['pricing']
  client.setQueryData(pricingKey, {
    success: true,
    data: models,
    vendors: [{ id: 1, name: 'Example Vendor' }],
    group_ratio: { default: 1 },
    usable_group: {},
    supported_endpoint: {},
    auto_groups: [],
  })
  const router = createRouter({
    history: createMemoryHistory({ initialEntries: ['/'] }),
    routeTree: createRootRoute({
      component: () => (
        <main>
          <CatalogOverview />
        </main>
      ),
    }),
  })
  await router.load()
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
  return screen.findByRole('main')
}

describe('homepage model catalog', () => {
  afterEach(() => {
    vi.restoreAllMocks()
    useAuthStore.setState(useAuthStore.getInitialState(), true)
  })

  it('keeps model pricing and provider visible without a metrics service', async () => {
    vi.spyOn(api, 'get').mockRejectedValue(new Error('metrics unavailable'))
    await renderCatalog()
    const catalog = screen.getByRole('region', { name: 'Explore models' })
    expect(
      catalog.querySelector(':scope > [aria-hidden="true"].absolute.inset-0')
    ).toBeNull()
    expect(within(catalog).getByText('Example Vendor')).toBeVisible()
    const card = within(catalog).getByRole('article', { name: 'example-model' })
    expect(within(card).getByText('Input')).toBeVisible()
    expect(within(card).getByText('Output')).toBeVisible()
    expect(within(card).getByText('USD / 1M tokens')).toBeVisible()
    expect(
      within(catalog).queryByText('24h success rate')
    ).not.toBeInTheDocument()
    expect(within(catalog).queryByText('Popular · 24h')).not.toBeInTheDocument()
    expect(
      within(catalog).getByRole('link', { name: 'View all models' })
    ).toHaveAttribute('href', '/pricing')
  })

  it('copies the complete ID and uses it for the price and text playground links', async () => {
    const user = userEvent.setup()
    vi.spyOn(api, 'get').mockResolvedValue({
      data: { success: true, data: { models: [] } },
    })
    const name = 'provider/model-with-a-long-version-suffix-20261229+test'
    await renderCatalog([{ ...textModel, model_name: name }])
    const card = within(screen.getByRole('article', { name }))
    expect(card.getByRole('heading', { name })).toHaveClass(
      '[overflow-wrap:anywhere]'
    )
    await user.click(card.getByRole('button', { name: 'Copy model name' }))
    expect(await navigator.clipboard.readText()).toBe(name)
    for (const [label, path] of [
      ['View Pricing', '/pricing'],
      ['Try now', '/playground'],
    ]) {
      const url = new URL(
        card.getByRole<HTMLAnchorElement>('link', { name: label }).href
      )
      expect(url.pathname).toBe(path)
      expect(url.searchParams.get('model')).toBe(name)
    }
  })

  it('switches categories with the keyboard, keeping non-text actions relevant', async () => {
    const user = userEvent.setup()
    vi.spyOn(api, 'get').mockResolvedValue({
      data: { success: true, data: { models: [] } },
    })
    await renderCatalog([textModel, imageModel])
    const tabs = screen.getByRole('tablist', { name: 'Category' })
    expect(tabs).toHaveClass('overflow-x-auto')
    const text = within(tabs).getByRole('tab', { name: 'Text', selected: true })
    await user.click(text)
    await user.keyboard('{ArrowRight}{Enter}')
    expect(
      within(tabs).getByRole('tab', { name: 'Image', selected: true })
    ).toHaveFocus()
    const panel = screen.getByRole('tabpanel', { name: 'Image' })
    expect(
      within(panel).getByRole('article', { name: 'test-image' })
    ).toBeVisible()
    expect(within(panel).getByText('Per-request')).toBeVisible()
    expect(
      within(panel).queryByRole('link', { name: 'Try now' })
    ).not.toBeInTheDocument()
    expect(
      within(panel).getByRole('link', { name: 'View Pricing' })
    ).toHaveAttribute('href', '/pricing?model=test-image')
    expect(screen.queryByText('example-model')).not.toBeInTheDocument()
  })

  it.each([
    { language: 'zhCN', resources: zhCN.translation },
    { language: 'zhTW', resources: zhTW.translation },
  ])(
    'labels the embeddings tab 向量 in $language',
    async ({ language, resources }) => {
      vi.spyOn(api, 'get').mockResolvedValue({
        data: { success: true, data: { models: [] } },
      })
      i18n.addResourceBundle(language, 'translation', resources)
      try {
        await i18n.changeLanguage(language)
        await renderCatalog([
          { ...textModel, model_name: 'doubao-embedding-vision-251215' },
        ])
        expect(
          screen.getByRole('tab', { name: '向量', selected: true })
        ).toBeVisible()
      } finally {
        await i18n.changeLanguage('en')
        i18n.removeResourceBundle(language, 'translation')
      }
    }
  )

  it('shows only the measured 24-hour window and shares the pricing page metrics request', async () => {
    vi.spyOn(api, 'get').mockImplementation(async (url) => {
      if (url === '/api/perf-metrics/summary') {
        return {
          data: {
            success: true,
            data: {
              summary: { success_rate: 75, avg_latency_ms: 3620 },
              models: [
                {
                  model_name: 'example-model',
                  avg_latency_ms: 3620,
                  success_rate: 75,
                  avg_tps: 8400,
                  request_count: 4,
                  recent_success_series: [{ ts: 100, success_rate: 75 }],
                },
              ],
            },
          },
        }
      }
      if (url === '/api/perf-metrics') {
        return {
          data: {
            success: true,
            data: { groups: [{ group: 'Route-C', avg_ttft_ms: 250 }] },
          },
        }
      }
      throw new Error(`Unexpected request: ${url}`)
    })
    await renderCatalog()
    await waitFor(() => {
      expect(api.get).toHaveBeenCalledWith('/api/perf-metrics/summary', {
        params: { hours: 24, recent_model: undefined },
        paramsSerializer: { indexes: null },
      })
    })
    const card = within(screen.getByRole('article', { name: 'example-model' }))
    expect(await card.findByText('75.00%')).toBeVisible()
    expect(card.getByText('3.62s')).toBeVisible()
    expect(card.getByText('8.4Kt/s')).toBeVisible()
    expect(
      card.getByLabelText('Performance metrics for the last 24 hours')
    ).toBeVisible()
    expect(card.getByRole('img', { name: 'Success rate' })).toBeVisible()
    expect(await card.findByText(/250ms/)).toBeVisible()
    expect(card.queryByText(/Route-C/)).not.toBeInTheDocument()
    expect(card.queryByText('Requests:')).not.toBeInTheDocument()
    expect(
      screen.getByText('Requests (24h)').nextElementSibling
    ).toHaveTextContent('4')
    expect(screen.getByText('24h success rate')).toBeVisible()
  })

  it('shows a valid success rate with no recorded request count without claiming popularity', async () => {
    vi.spyOn(api, 'get').mockResolvedValue({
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
    })
    await renderCatalog()
    expect(await screen.findByText('100.00%')).toBeVisible()
    expect(screen.getByRole('img', { name: 'Success rate' })).toBeVisible()
    expect(screen.queryByText('Popular · 24h')).not.toBeInTheDocument()
    expect(screen.queryByText('Requests (24h)')).not.toBeInTheDocument()
  })

  it('shows five distinct cards in a full desktop row and features the lowest chat cost once', async () => {
    vi.spyOn(api, 'get').mockResolvedValue({
      data: { success: true, data: { models: [] } },
    })
    await renderCatalog([
      textModel,
      { ...textModel, model_name: 'value-model', model_ratio: 0.25 },
      { ...textModel, model_name: 'other-model', model_ratio: 2 },
      { ...textModel, model_name: 'fourth-model' },
      { ...textModel, model_name: 'fifth-model' },
      { ...textModel, model_name: 'sixth-model' },
    ])
    const panel = screen.getByRole('tabpanel')
    expect(within(panel).getByRole('list')).toHaveClass(
      'grid-cols-1',
      'md:grid-cols-2',
      'lg:grid-cols-3',
      'xl:grid-cols-5'
    )
    expect(within(panel).getAllByRole('article')).toHaveLength(5)
    expect(within(panel).queryByText('sixth-model')).not.toBeInTheDocument()
    const card = within(panel).getByRole('article', { name: 'value-model' })
    expect(within(card).getByText('Lowest chat cost')).toBeVisible()
    expect(
      within(card).getByText('Per chat: 1,000 input + 500 output tokens')
    ).toBeVisible()
  })

  it('keeps a single family card and prices it with the original model rather than a route alias', async () => {
    vi.spyOn(api, 'get').mockResolvedValue({
      data: { success: true, data: { models: [] } },
    })
    await renderCatalog([
      {
        ...imageModel,
        model_name: 'test-image-premium',
        route_root: 'test-image',
        model_price: 0.08,
      },
      imageModel,
    ])
    expect(
      screen.getByRole('tab', { name: 'Image', selected: true })
    ).toBeVisible()
    expect(screen.getAllByRole('article')).toHaveLength(1)
    expect(
      screen.getByText('Online models').nextElementSibling
    ).toHaveTextContent(/^1$/)
    expect(
      screen.getByRole('article', { name: 'test-image' })
    ).toHaveTextContent('0.03')
    expect(screen.queryByText('test-image-premium')).not.toBeInTheDocument()
    expect(screen.queryByText('0.08')).not.toBeInTheDocument()
  })

  it('shows a new model label to members when the catalog reports its addition', async () => {
    useAuthStore.getState().auth.setUser({ id: 3, role: 1, username: 'reader' })
    vi.spyOn(api, 'get').mockImplementation(async (url) => {
      if (url === '/api/pricing/updates') {
        return {
          data: {
            success: true,
            data: {
              changes: [
                { id: 'launch', published_at: 1000, after: imageModel },
              ],
            },
          },
        }
      }
      if (url === '/api/perf-metrics/summary') {
        return { data: { success: true, data: { models: [] } } }
      }
      throw new Error(`Unexpected request: ${url}`)
    })
    await renderCatalog([imageModel], {
      HeaderNavModules: JSON.stringify({
        pricing: { enabled: true, requireAuth: true },
      }),
      register_enabled: true,
      signup_bonus: 500000,
    })
    expect(await screen.findByText('New models')).toBeVisible()
    expect(
      screen.queryByRole('button', { name: /Sign up/ })
    ).not.toBeInTheDocument()
  })

  it('omits the playground and registration bonus when those features are disabled', async () => {
    vi.spyOn(api, 'get').mockResolvedValue({
      data: { success: true, data: { models: [] } },
    })
    await renderCatalog([textModel], {
      SidebarModulesAdmin: JSON.stringify({ chat: { playground: false } }),
      register_enabled: true,
      self_use_mode_enabled: true,
      signup_bonus: 500000,
    })
    expect(screen.getByRole('link', { name: 'View Pricing' })).toBeVisible()
    expect(
      screen.queryByRole('link', { name: 'Try now' })
    ).not.toBeInTheDocument()
    expect(
      screen.queryByRole('button', { name: /Sign up/ })
    ).not.toBeInTheDocument()
  })

  it.each([
    { case: 'empty', models: [], pricing: true },
    { case: 'disabled', models: [textModel], pricing: false },
    {
      case: 'members only',
      models: [textModel],
      pricing: { enabled: true, requireAuth: true },
    },
  ])(
    'omits a $case catalog and skips optional requests for guests',
    async (scenario) => {
      const get = vi
        .spyOn(api, 'get')
        .mockResolvedValue({ data: { success: true, data: { models: [] } } })
      const main = await renderCatalog(scenario.models, {
        HeaderNavModules: JSON.stringify({ pricing: scenario.pricing }),
      })
      expect(main).toBeEmptyDOMElement()
      expect(get).not.toHaveBeenCalled()
    }
  )
})
