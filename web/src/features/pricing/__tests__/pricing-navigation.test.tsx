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

import { STATUS_QUERY_KEY } from '@/lib/status-query'
import { Route } from '@/routes/pricing'

import { Pricing } from '..'

vi.mock('@visactor/react-vchart', () => ({ VChart: () => null }))

const clients: QueryClient[] = []
const chatId = 'org/test-model+large'
const videoId = 'seedance-video'
afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  for (const client of clients.splice(0)) client.clear()
})

function renderPricing(initialUrl: string, sidebar = {}, config = {}) {
  vi.spyOn(window, 'scrollTo').mockImplementation(() => {})
  const client = new QueryClient({
    defaultOptions: { queries: { enabled: false, retry: false } },
  })
  clients.push(client)
  client.setQueryData(STATUS_QUERY_KEY, {
    server_address: 'https://gateway.example/v1/',
    SidebarModulesAdmin: JSON.stringify(sidebar),
    ...config,
  })
  client.setQueryData(['route-metrics', 'guest', ''], {
    enabled: true,
    window_start: 172800,
    window_end: 777600,
    routes: [],
  })
  client.setQueryData(['pricing'], {
    success: true,
    data: [chatId, videoId].map((model_name, id) => ({
      id,
      model_name,
      quota_type: 0,
      model_ratio: 1,
      completion_ratio: 1,
      enable_groups: ['default'],
      supported_endpoint_types: [id ? 'openai-video' : 'openai'],
    })),
    supported_endpoint: {
      openai: { path: '/v1/chat/completions' },
      'openai-video': { path: '/v1/videos' },
    },
    vendors: [],
    group_ratio: { default: 1 },
  })
  const root = createRootRoute()
  const pricing = createRoute({
    path: '/pricing/',
    getParentRoute: () => root,
    component: Pricing,
    validateSearch: Route.options.validateSearch,
  })
  const router = createRouter({
    routeTree: root.addChildren([pricing]),
    history: createMemoryHistory({ initialEntries: [initialUrl] }),
  })
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
  return router
}

it('opens a shared model ID and closes to the same filtered catalog on Escape', async () => {
  const router = renderPricing(
    `/pricing?search=test&model=${encodeURIComponent(chatId)}`
  )
  const drawer = await screen.findByRole('dialog', { name: chatId })
  expect(within(drawer).getByRole('heading', { level: 1 })).toHaveClass(
    'wrap-anywhere'
  )
  expect(
    within(drawer).getByRole('link', { name: 'Get API Key' })
  ).toHaveAttribute('href', '/keys')
  expect(within(drawer).getByRole('link', { name: 'Try now' })).toHaveAttribute(
    'href',
    `/playground?model=${encodeURIComponent(chatId)}`
  )
  await userEvent.setup().keyboard('{Escape}')
  await waitFor(() =>
    expect(router.state.location.search).toEqual({ search: 'test' })
  )
  expect(screen.getByRole('searchbox', { name: 'Search models' })).toHaveValue(
    'test'
  )
  expect(screen.queryByRole('dialog')).toBeNull()
})

it('keeps the selected category through back and forward and links media to task documentation', async () => {
  const user = userEvent.setup()
  const router = renderPricing('/pricing', { console: { token: false } })
  const modalities = await screen.findByRole('group', { name: 'Modalities' })
  expect(modalities).toHaveClass('overflow-x-auto')
  const category = within(modalities).getByRole('button', { name: /Video/ })
  await user.click(category)
  expect(category).toHaveAttribute('aria-pressed', 'true')
  expect(screen.getAllByRole('article')).toHaveLength(1)
  await user.click(screen.getByRole('button', { name: 'View details' }))
  expect(await screen.findByRole('dialog', { name: videoId })).toBeVisible()
  expect(router.state.location.search).toMatchObject({ model: videoId })
  act(() => router.history.back())
  await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
  expect(category).toHaveAttribute('aria-pressed', 'true')
  act(() => router.history.forward())
  const drawer = await screen.findByRole('dialog', { name: videoId })
  expect(within(drawer).queryByRole('link', { name: 'Get API Key' })).toBeNull()
  expect(within(drawer).queryByRole('link', { name: 'Try now' })).toBeNull()
  await user.click(within(drawer).getByRole('tab', { name: 'API' }))
  expect(
    within(drawer).getByRole('link', { name: 'API Reference' })
  ).toHaveAttribute('href', '/docs?operation=openai-video')
  expect(within(drawer).getByText('/v1/videos')).toBeVisible()
  expect(within(drawer).getByText('/v1/videos/{id}')).toBeVisible()
  expect(within(drawer).getByText('/v1/videos/{id}/content')).toBeVisible()
  expect(within(drawer).queryByText('Rate limits')).toBeNull()
  expect(within(drawer).queryByText('Supported parameters')).toBeNull()
  expect(within(drawer).queryByText(/chat.completions/)).toBeNull()
  await user.click(within(drawer).getByRole('button', { name: 'Close' }))
  await waitFor(() =>
    expect(router.state.location.search).not.toHaveProperty('model')
  )
  expect(router.history.canGoBack()).toBe(false)
})

it('offers a return to browsing for a retired model without opening another model', async () => {
  const user = userEvent.setup()
  const router = renderPricing('/pricing?model=retired')
  expect(await screen.findByText('Model not found')).toBeVisible()
  expect(screen.queryByRole('dialog')).toBeNull()
  await user.click(screen.getByRole('button', { name: 'Back to Models' }))
  await waitFor(() =>
    expect(router.state.location.search).not.toHaveProperty('model')
  )
  expect(screen.getAllByRole('article')).toHaveLength(2)
})

it('returns focus to model search after clearing a query with no results', async () => {
  const user = userEvent.setup()
  renderPricing('/pricing')
  const search = await screen.findByRole('searchbox', { name: 'Search models' })
  await user.keyboard('{Control>}k{/Control}')
  expect(search).toHaveFocus()
  await user.type(search, 'unknown-model')
  expect(await screen.findByText('No models found')).toBeVisible()
  await user.click(screen.getByRole('button', { name: 'Clear search' }))
  expect(search).toHaveFocus()
  expect(await screen.findAllByRole('article')).toHaveLength(2)
})

it('opens a selected table model from the keyboard without navigating twice', async () => {
  const user = userEvent.setup()
  const router = renderPricing('/pricing?view=table')
  const model = await screen.findByRole('button', { name: chatId })
  model.focus()
  clients[0].setQueryData(['route-metrics', 'guest', ''], {
    enabled: true,
    window_start: 172800,
    window_end: 777600,
    routes: [
      {
        model_name: chatId,
        group: 'default',
        success_rate: 96,
        request_count: 100,
        avg_latency_ms: 800,
        avg_tps: 50,
        days: [
          { success_rate: 94, request_count: 50 },
          { success_rate: 98, request_count: 50 },
        ],
      },
    ],
  })
  await screen.findByText(/98(?:\.0+)?%/)
  expect(model).toHaveFocus()
  await user.keyboard('{Enter}')
  const drawer = await screen.findByRole('dialog', { name: chatId })
  await user.click(within(drawer).getByRole('button', { name: 'Close' }))
  await waitFor(() =>
    expect(router.state.location.search).toEqual({ view: 'table' })
  )
  expect(router.history.canGoBack()).toBe(false)
})

it('copies runnable code for the selected text model and configured gateway instead of publishing mock limits', async () => {
  const user = userEvent.setup()
  renderPricing(`/pricing?model=${encodeURIComponent(chatId)}`)
  const dialog = within(await screen.findByRole('dialog', { name: chatId }))
  await user.click(dialog.getByRole('tab', { name: 'API' }))
  expect(dialog.queryByText('Rate limits')).toBeNull()
  expect(dialog.getByRole('link', { name: 'API Reference' })).toHaveAttribute(
    'href',
    '/docs?operation=openai-chat'
  )
  await user.click(dialog.getByRole('button', { name: 'Copy code' }))
  const curl = await navigator.clipboard.readText()
  expect(curl).toContain('https://gateway.example/v1/chat/completions')
  expect(curl).toContain(chatId)
  await user.click(dialog.getByRole('tab', { name: 'Python' }))
  await user.click(dialog.getByRole('button', { name: 'Copy code' }))
  const python = await navigator.clipboard.readText()
  expect(python).toContain('base_url="https://gateway.example/v1"')
  expect(python).toContain('os.environ["NEW_API_KEY"]')
  expect(python).toContain(chatId)
})

it('respects hidden console and documentation links in the catalog and the model details', async () => {
  const user = userEvent.setup()
  renderPricing(
    '/pricing',
    {},
    { HeaderNavModules: { docs: false, console: false } }
  )
  const model = await screen.findByRole('article', { name: chatId })
  expect(screen.queryByRole('link', { name: 'Docs' })).toBeNull()
  expect(screen.queryByRole('link', { name: 'Get API Key' })).toBeNull()
  expect(screen.queryByRole('link', { name: 'Smart Routing' })).toBeNull()
  await user.click(within(model).getByRole('button', { name: 'View details' }))
  const dialog = within(await screen.findByRole('dialog', { name: chatId }))
  expect(dialog.queryByRole('link', { name: 'Get API Key' })).toBeNull()
  await user.click(dialog.getByRole('tab', { name: 'API' }))
  expect(dialog.queryByRole('link', { name: 'API Reference' })).toBeNull()
})

it('keeps the external reference URL intact in the header and the model API examples', async () => {
  const user = userEvent.setup()
  const docs = 'https://reference.example/get-started?lang=zh'
  renderPricing('/pricing', {}, { docs_link: docs })
  const main = within(await screen.findByRole('main'))
  expect(await main.findByRole('link', { name: 'Docs' })).toHaveAttribute(
    'href',
    docs
  )
  expect(screen.getByRole('link', { name: 'Get API Key' })).toHaveAttribute(
    'href',
    '/keys'
  )
  const model = screen.getByRole('article', { name: chatId })
  await user.click(within(model).getByRole('button', { name: 'View details' }))
  const dialog = within(await screen.findByRole('dialog', { name: chatId }))
  await user.click(dialog.getByRole('tab', { name: 'API' }))
  expect(dialog.getByRole('link', { name: 'API Reference' })).toHaveAttribute(
    'href',
    docs
  )
})

it('filters model families in the mobile sheet and returns to the matching cards', async () => {
  const user = userEvent.setup()
  renderPricing('/pricing')
  await user.click(await screen.findByRole('button', { name: 'Filter' }))
  const dialog = within(await screen.findByRole('dialog', { name: 'Filter' }))
  const family = dialog.getByRole('combobox', { name: 'Model families' })
  await user.click(family)
  await user.click(dialog.getByRole('option', { name: /seedance-video/ }))
  await user.click(dialog.getByRole('button', { name: /Show results · 1/ }))
  expect(screen.getAllByRole('article')).toHaveLength(1)
  expect(screen.getByRole('article', { name: videoId })).toBeVisible()
})
