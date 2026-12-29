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
import { act, render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it, vi } from 'vitest'

import { apiKeySchema } from '@/features/keys/types'

import { RoutingEditor } from '../RoutingEditor'

afterEach(() => {
  vi.unstubAllGlobals()
})

function renderCatalog(initialModel?: string) {
  const groupRatio = { default: 1 }
  const token = apiKeySchema.parse({
    id: 23,
    name: 'demo',
    key: '',
    group: 'auto',
    status: 1,
    remain_quota: 33,
    used_quota: 0,
    unlimited_quota: false,
    expired_time: -1,
    created_time: 1,
    accessed_time: 1,
    model_limits_enabled: false,
    routing: { strategy: 'balanced' },
  })
  const ids = [
    ...Array.from({ length: 10 }, (_, i) => `orion-v${i + 1}`),
    'atlas',
    'orion',
  ]
  const models = ids.map((name, index) => ({
    id: index + 1,
    key: name,
    model_name: name,
    route_root: name === 'orion' ? 'atlas' : undefined,
    supported_endpoint_types: name === 'orion-v8' ? ['image-generation'] : [],
    quota_type: 0,
    completion_ratio: 1,
    model_ratio: 1,
    enable_groups: ['default'],
    group_ratio: groupRatio,
    vendor_name: name.startsWith('orion-v') ? 'Acme' : 'Zenith',
    vendor_icon: undefined,
    vendor_description: undefined,
  }))
  render(
    <QueryClientProvider client={new QueryClient()}>
      <RoutingEditor
        token={token}
        initialModel={initialModel}
        config={{ groups: ['default'], max_count: 3 }}
        pricing={{
          models,
          vendors: [],
          groupRatio,
          usableGroup: { auto: { desc: 'Auto', ratio: 1 } },
          autoGroups: ['default'],
          modelOrder: undefined,
          endpointMap: {},
          priceRate: 1,
          usdExchangeRate: 1,
          isLoading: false,
          error: null,
          refetch: vi.fn(),
        }}
      />
    </QueryClientProvider>
  )
  return userEvent.setup()
}

it('paginates root models and keeps the draft strategy when changing pages', async () => {
  const user = renderCatalog()
  expect(screen.getAllByRole('button', { name: /orion-v/ })).toHaveLength(10)
  expect(screen.queryByRole('button', { name: /atlas/ })).toBeNull()
  await user.click(screen.getByRole('button', { name: 'Speed first' }))
  const list = screen.getByRole('list', { name: 'Model routes' })
  list.scrollTop = 320
  await user.click(screen.getByRole('button', { name: 'Go to next page' }))
  expect(list.scrollTop).toBe(0)
  expect(screen.queryByRole('button', { name: /orion-v/ })).toBeNull()
  expect(screen.getByRole('button', { name: /atlas/ })).toHaveTextContent(
    'Speed first'
  )
  expect(screen.getByRole('button', { name: 'Go to next page' })).toBeDisabled()
})

it('searches across pages and returns to page one when clearing the search', async () => {
  const user = renderCatalog()
  await user.click(screen.getByRole('button', { name: 'Go to next page' }))
  await user.type(
    screen.getByRole('searchbox', { name: 'Search models' }),
    'ORION-v8'
  )
  expect(screen.getByRole('button', { name: /orion-v8/ })).toBeVisible()
  await user.click(screen.getByRole('button', { name: 'Clear search' }))
  expect(
    screen.getByRole('button', { name: 'Go to previous page' })
  ).toBeDisabled()
  expect(screen.getByRole('button', { name: /orion-v2/ })).toBeVisible()
})

it('clears both vendor and query when their combination has no matches', async () => {
  const user = renderCatalog()
  const vendor = screen.getByRole('combobox', { name: 'All Vendors' })
  await user.click(vendor)
  await user.keyboard('zeni')
  await user.click(await screen.findByRole('option', { name: /Zenith/ }))
  expect(screen.getByRole('button', { name: /atlas/ })).toBeVisible()
  const search = screen.getByRole('searchbox', { name: 'Search models' })
  await user.type(search, 'v5')
  expect(screen.getByText('No models found')).toBeInTheDocument()
  await user.click(screen.getByRole('button', { name: 'Clear filters' }))
  expect(search).toHaveValue('')
  expect(vendor).toHaveValue('All Vendors')
  expect(screen.getByRole('button', { name: /orion-v5/ })).toBeVisible()
})

it('opens the exact linked alias family ahead of a full page of partial matches', () => {
  renderCatalog('orion')
  expect(screen.getByRole('button', { name: /atlas/ })).toHaveAttribute(
    'aria-expanded',
    'true'
  )
  expect(screen.getByText('orion')).toBeVisible()
  expect(screen.getAllByRole('button', { name: /orion-v/ })).toHaveLength(9)
})

it('returns to ten models per page when a larger desktop page switches to compact navigation', async () => {
  const matchMedia = window.matchMedia
  const viewport = new EventTarget()
  let narrow = false
  vi.stubGlobal('matchMedia', (query: string) => {
    if (!query.includes('width <')) return matchMedia(query)
    return {
      ...matchMedia(query),
      matches: narrow,
      addEventListener: viewport.addEventListener.bind(viewport),
      removeEventListener: viewport.removeEventListener.bind(viewport),
    }
  })
  const user = renderCatalog()
  const size = screen.getByRole('combobox', { name: 'Rows per page' })
  expect(size).toHaveTextContent('10')
  await user.click(size)
  await user.click(await screen.findByRole('option', { name: '20' }))
  expect(size).toHaveTextContent('20')
  expect(screen.getByRole('button', { name: /atlas/ })).toBeVisible()

  act(() => {
    narrow = true
    viewport.dispatchEvent(new Event('change'))
  })
  const pages = within(screen.getByRole('navigation', { name: 'Page' }))
  expect(pages.getByText('1 / 2')).toBeVisible()
  expect(screen.getAllByRole('button', { name: /orion-v/ })).toHaveLength(10)
  expect(screen.queryByRole('button', { name: /atlas/ })).toBeNull()
  await user.click(pages.getByRole('button', { name: 'Go to next page' }))
  expect(pages.getByText('2 / 2')).toBeVisible()
  expect(screen.getByRole('button', { name: /atlas/ })).toBeVisible()
})

it('filters the full catalog by model type from the last page', async () => {
  const user = renderCatalog()
  await user.click(screen.getByRole('button', { name: 'Go to next page' }))
  await user.click(screen.getByRole('combobox', { name: 'All Types' }))
  await user.click(await screen.findByRole('option', { name: /Image/ }))
  const routes = within(screen.getByRole('list', { name: 'Model routes' }))
  expect(routes.getAllByRole('listitem')).toHaveLength(1)
  expect(routes.getByRole('button', { name: /orion-v8/ })).toBeVisible()
})
