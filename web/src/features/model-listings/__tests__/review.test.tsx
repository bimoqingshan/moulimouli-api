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
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'
import { ROLE } from '@/lib/roles'
import { Route } from '@/routes/_authenticated/model-listings/index'
import { useAuthStore } from '@/stores/auth-store'
import { usePricingPreferencesStore } from '@/stores/pricing-preferences-store'
import {
  DEFAULT_CURRENCY_CONFIG,
  useSystemConfigStore,
} from '@/stores/system-config-store'

import { ModelListings } from '..'
import type { ModelListing } from '../api'

const endpoint = '/api/option/model_listings'
const pending: ModelListing = {
  channel_id: 12,
  channel_name: 'North',
  channel_enabled: true,
  model_name: 'alpha',
  status: 'pending',
  version: 'review-v1',
  priced: true,
  custom_price: false,
  shared_price: false,
  locked: false,
  cost_expr: 'tier("base", p * 1 + c * 2)',
  selling_expr: 'tier("base", p * 2 + c * 4)',
  suggested_expr: 'tier("base", p * 2 + c * 4)',
  markup_percent: 100,
  channel_markup_percent: 100,
  custom_markup: false,
}
let client: QueryClient
beforeEach(() => {
  client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })
  useAuthStore
    .getState()
    .auth.setUser({ id: 1, username: 'root', role: ROLE.SUPER_ADMIN })
})
afterEach(() => {
  cleanup()
  client.clear()
  useAuthStore.getState().auth.reset()
  usePricingPreferencesStore.setState({ currency: 'USD' })
  useSystemConfigStore
    .getState()
    .setConfig({ currency: { ...DEFAULT_CURRENCY_CONFIG } })
  localStorage.clear()
})

async function openPage(rows: ModelListing[]) {
  const get = vi
    .spyOn(api, 'get')
    .mockResolvedValue({ data: { success: true, data: rows } })
  const patch = vi
    .spyOn(api, 'patch')
    .mockResolvedValue({ data: { success: true, data: null } })
  render(
    <QueryClientProvider client={client}>
      <ModelListings />
    </QueryClientProvider>
  )
  await screen.findAllByText(rows[0].channel_name)
  return { user: userEvent.setup(), get, patch }
}

it('redirects an administrator below root before requesting channel pricing', async () => {
  vi.spyOn(window, 'scrollTo').mockImplementation(() => undefined)
  useAuthStore
    .getState()
    .auth.setUser({ id: 2, username: 'operator', role: ROLE.ADMIN })
  const get = vi.spyOn(api, 'get')
  const root = createRootRoute()
  const router = createRouter({
    history: createMemoryHistory({ initialEntries: ['/model-listings'] }),
    routeTree: root.addChildren([
      createRoute({
        getParentRoute: () => root,
        path: '/model-listings',
        beforeLoad: Route.options.beforeLoad as () => void,
        component: ModelListings,
      }),
      createRoute({
        getParentRoute: () => root,
        path: '/403',
        component: () => <div>Forbidden</div>,
      }),
    ]),
  })
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
  expect(await screen.findByText('Forbidden')).toBeVisible()
  expect(get).not.toHaveBeenCalled()
})

it('finds the exact same model on all channels from a filtered review queue', async () => {
  const { get, user } = await openPage([
    pending,
    { ...pending, channel_id: 14, channel_name: 'South', status: 'listed' },
    { ...pending, model_name: 'alpha-next', status: 'delisted' },
  ])
  expect(get).toHaveBeenCalledWith(endpoint)
  const tab = screen.getByRole('tab', { name: 'Pending models 1' })
  await user.click(tab)
  expect(tab).toHaveAttribute('aria-selected', 'true')
  await user.type(
    screen.getByRole('textbox', { name: 'Search models or channels...' }),
    'North'
  )
  expect(screen.queryByText('South')).not.toBeInTheDocument()
  await user.click(
    screen.getByRole('button', { name: 'Show all channels for alpha' })
  )
  expect(screen.getByRole('tab', { name: 'All 3' })).toHaveAttribute(
    'aria-selected',
    'true'
  )
  expect(screen.getByText('South')).toBeVisible()
  expect(screen.queryByText('alpha-next')).not.toBeInTheDocument()
  await user.click(screen.getByRole('button', { name: 'Reset' }))
  expect(screen.getByText('alpha-next')).toBeVisible()
})

const unquoted: ModelListing = {
  ...pending,
  channel_id: 9,
  channel_name: 'West',
  cost_expr: undefined,
  suggested_expr: undefined,
  priced: false,
  selling_expr: undefined,
  version: 'unquoted-v1',
}

it('groups exact model names, leads with quoted routes and rejects only the expanded channel', async () => {
  const listed = {
    ...pending,
    status: 'listed',
    channel_id: 14,
    channel_name: 'South',
  } as const
  const other = { ...unquoted, model_name: 'Alpha' }
  const { get, user, patch } = await openPage([
    unquoted,
    pending,
    listed,
    other,
  ])
  await user.click(screen.getByRole('tab', { name: 'Pending models 2' }))
  expect(screen.getByText('Models 2 · Pending entries 3')).toBeVisible()
  const cards = screen.getAllByRole('article')
  expect(cards.map((card) => card.getAttribute('aria-label'))).toEqual([
    'alpha',
    'Alpha',
  ])
  const first = within(cards[0])
  expect(first.getByText('North')).toBeVisible()
  expect(first.queryByText('West')).not.toBeInTheDocument()
  expect(
    first.getByRole('button', { name: 'Show all channels for alpha' })
  ).toHaveTextContent('Listed 1')
  const expand = first.getByRole('button', {
    name: 'Review channels for alpha',
  })
  expect(expand).toHaveAttribute('aria-expanded', 'false')
  expand.focus()
  await user.keyboard('{Enter}')
  expect(expand).toHaveAttribute('aria-expanded', 'true')
  const west = within(first.getByRole('region', { name: 'West #9' }))
  expect(west.getByText('No upstream quote')).toBeVisible()
  expect(west.getByRole('button', { name: 'Approve and list' })).toBeDisabled()
  get.mockResolvedValue({
    data: {
      success: true,
      data: [pending, listed, other, { ...unquoted, status: 'delisted' }],
    },
  })
  await user.click(west.getByRole('button', { name: 'Reject' }))
  const dialog = await screen.findByRole('alertdialog')
  expect(dialog).toHaveTextContent('alpha · West #9')
  await user.click(within(dialog).getByRole('button', { name: 'Reject' }))
  expect(patch).toHaveBeenCalledExactlyOnceWith(endpoint, {
    channel_id: 9,
    model_name: 'alpha',
    version: 'unquoted-v1',
    action: 'reject',
  })
  expect(await screen.findByText('Models 2 · Pending entries 2')).toBeVisible()
  expect(screen.getByText('North')).toBeVisible()
  expect(
    screen.queryByRole('button', { name: 'Review channels for alpha' })
  ).not.toBeInTheDocument()
})

it('filters individual quotes and channel IDs before grouping and keeps the full list intact', async () => {
  const { user } = await openPage([
    pending,
    unquoted,
    { ...pending, model_name: 'beta', channel_name: 'West', channel_id: 8 },
  ])
  await user.click(screen.getByRole('tab', { name: 'Pending models 2' }))
  await user.click(screen.getByRole('button', { name: 'Upstream quote' }))
  await user.click(
    await screen.findByRole('option', { name: /No upstream quote/ })
  )
  await user.keyboard('{Escape}')
  expect(screen.getByText('Models 1 · Pending entries 1')).toBeVisible()
  expect(screen.getByText('West')).toBeVisible()
  expect(screen.queryByText('North')).not.toBeInTheDocument()
  await user.click(screen.getByRole('button', { name: 'Channel' }))
  await user.click(await screen.findByRole('option', { name: 'West #8' }))
  await user.keyboard('{Escape}')
  expect(screen.getByText('No Models Found')).toBeVisible()
  await user.click(screen.getByRole('button', { name: 'Reset' }))
  expect(screen.getAllByRole('article')).toHaveLength(2)
  await user.click(screen.getByRole('button', { name: 'Channel' }))
  await user.click(await screen.findByRole('option', { name: 'West #8' }))
  await user.keyboard('{Escape}')
  expect(screen.getByRole('article')).toHaveAccessibleName('beta')
  await user.click(screen.getByRole('tab', { name: 'All 3' }))
  expect(screen.getAllByRole('button', { name: 'Reject' })).toHaveLength(3)
})

it.each([
  ['pending', 'Approve and list'],
  ['delisted', 'List model'],
] as const)(
  'requires a fresh channel cost for %s even when a raw quote or previous price is present',
  async (status, title) => {
    const { user, patch } = await openPage([
      {
        ...unquoted,
        status,
        upstream_quote: 'CNY · tier("base", u("video_count") * 3.8)',
      },
    ])
    expect(screen.getByText('Waiting for a new cost probe.')).toBeVisible()
    expect(
      screen.queryByRole('button', { name: 'Adjust price' })
    ).not.toBeInTheDocument()
    expect(screen.queryByText(/video_count/)).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Adjust markup' })).toBeDisabled()
    await user.click(screen.getByRole('button', { name: title }))
    expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
    expect(patch).not.toHaveBeenCalled()
  }
)

it('paginates whole models with usable quotes ahead of reference-only and missing quotes', async () => {
  const { user } = await openPage([
    ...Array.from({ length: 19 }, (_, index) => ({
      ...pending,
      model_name: `priced-${index}`,
    })),
    { ...unquoted, model_name: 'a-no-quote' },
    {
      ...unquoted,
      model_name: 'b-reference',
      upstream_quote: 'CNY · tier("base", u("reference_seconds") * 0.13)',
    },
    {
      ...pending,
      channel_id: 15,
      channel_name: 'East',
      model_name: 'b-reference',
      cost_expr: undefined,
    },
  ])
  await user.click(screen.getByRole('tab', { name: 'Pending models 21' }))
  expect(screen.getByText('Models 21 · Pending entries 22')).toBeVisible()
  const cards = screen.getAllByRole('article')
  expect(cards).toHaveLength(20)
  expect(cards[19]).toHaveAccessibleName('b-reference')
  await user.click(
    screen.getByRole('button', { name: 'Review channels for b-reference' })
  )
  expect(within(cards[19]).getByText('East')).toBeVisible()
  await user.click(screen.getByRole('button', { name: 'Go to next page' }))
  expect(screen.getByRole('article')).toHaveAccessibleName('a-no-quote')
})

it('displays the request minimum, token rates and video tier range for computed quotes', async () => {
  const { user } = await openPage([
    {
      ...pending,
      cost_expr:
        'tier("standard", max(71.428571428571, p * 0.091428571429 + c * 0.32 + cr * 0.022857142857))',
      upstream_quote: 'raw',
    },
    {
      ...pending,
      model_name: 'video',
      plugin_key: 'video',
      usage_schema: {
        count: { type: 'number', unit: 'count', unitLabel: 'video' },
        resolution: { enum: ['720p', '1080p'] },
      },
      cost_expr:
        'u("resolution") == "720p" ? tier("720p", u("count") * 0.442857142857) : tier("1080p", u("count") * 1)',
    },
  ])
  await user.click(screen.getByRole('tab', { name: 'Pending models 2' }))
  const alpha = screen.getByRole('article', { name: 'alpha' })
  expect(alpha).toHaveTextContent('Minimum charge')
  expect(alpha).toHaveTextContent('0.091429')
  expect(alpha).toHaveTextContent('0.32')
  expect(alpha).not.toHaveTextContent('raw')
  expect(screen.getByRole('article', { name: 'video' })).toHaveTextContent(
    '0.442857 – 1/video'
  )
})

it('shows loading and a retryable list error before displaying the empty result', async () => {
  const user = userEvent.setup()
  vi.spyOn(api, 'get')
    .mockResolvedValueOnce({
      data: { success: false, message: 'Listings failed to load' },
    })
    .mockResolvedValueOnce({ data: { success: true, data: [] } })
  render(
    <QueryClientProvider client={client}>
      <ModelListings />
    </QueryClientProvider>
  )
  expect(screen.getByRole('button', { name: 'Refresh' })).toHaveAttribute(
    'aria-busy',
    'true'
  )
  expect(await screen.findByRole('alert')).toHaveTextContent(
    'Listings failed to load'
  )
  await user.click(screen.getByRole('button', { name: 'Retry' }))
  expect(await screen.findByText('No Models Found')).toBeVisible()
  expect(screen.getByRole('tab', { name: 'All 0' })).toBeVisible()
})

it.each([
  ['pending', 'Approve and list', 'list', 'listed'],
  ['pending', 'Reject', 'reject', 'delisted'],
  ['listed', 'Delist model', 'delist', 'delisted'],
  ['delisted', 'List model', 'list', 'listed'],
] as const)(
  'confirms %s → %s for one versioned channel and refreshes its state',
  async (status, title, action, result) => {
    const { get, patch, user } = await openPage([{ ...pending, status }])
    get.mockResolvedValue({
      data: { success: true, data: [{ ...pending, status: result }] },
    })
    await user.click(screen.getByRole('button', { name: title }))
    const dialog = await screen.findByRole('alertdialog', { name: title })
    expect(dialog).toHaveTextContent('alpha · North #12')
    expect(patch).not.toHaveBeenCalled()
    await user.click(within(dialog).getByRole('button', { name: title }))
    expect(patch).toHaveBeenCalledExactlyOnceWith(endpoint, {
      channel_id: 12,
      model_name: 'alpha',
      version: 'review-v1',
      action,
    })
    await waitFor(() =>
      expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
    )
    expect(
      screen.getByRole('tab', {
        name: result === 'listed' ? 'Listed 1' : 'Delisted 1',
      })
    ).toBeVisible()
  }
)

it('preserves a rejected server response and allows cancellation without a repeat write', async () => {
  const { patch, user } = await openPage([pending])
  patch.mockResolvedValue({
    data: { success: false, message: 'Review has changed' },
  })
  await user.click(screen.getByRole('button', { name: 'Approve and list' }))
  const dialog = await screen.findByRole('alertdialog')
  await user.click(
    within(dialog).getByRole('button', { name: 'Approve and list' })
  )
  expect(await within(dialog).findByRole('alert')).toHaveTextContent(
    'Review has changed'
  )
  await user.keyboard('{Escape}')
  await waitFor(() =>
    expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
  )
  expect(patch).toHaveBeenCalledTimes(1)
})

it('blocks edits for locked, shared, disabled, and upstream-removed entries', async () => {
  await openPage([
    { ...pending, locked: true },
    { ...pending, model_name: 'beta', shared_price: true },
    { ...pending, model_name: 'removed', status: 'unavailable' },
    { ...pending, model_name: 'disabled', channel_enabled: false },
  ])
  for (const name of ['Price locked', 'Shared plugin price']) {
    expect(
      within(screen.getByRole('row', { name: new RegExp(name) })).getByRole(
        'button',
        { name: 'Adjust markup' }
      )
    ).toBeDisabled()
  }
  for (const name of ['removed', 'disabled']) {
    const row = screen.getByRole('row', { name: new RegExp(name) })
    expect(
      within(row).queryByRole('button', { name: 'Adjust markup' })
    ).not.toBeInTheDocument()
    expect(
      within(row).queryByRole('button', { name: 'Approve and list' })
    ).not.toBeInTheDocument()
  }
})

it.each(['count', 'video_count'])(
  'previews CNY video and reference rates for %s and approves only the markup',
  async (field) => {
    useSystemConfigStore.getState().setConfig({
      currency: {
        ...DEFAULT_CURRENCY_CONFIG,
        quotaDisplayType: 'CNY',
        usdExchangeRate: 7,
      },
    })
    const model: ModelListing = {
      ...pending,
      model_name: 'flash',
      plugin_key: 'video',
      usage_schema: {
        [field]: {
          type: 'number',
          unit: 'count',
          unitLabel: 'video',
          description: 'Video generation unit price',
        },
        reference_seconds: {
          type: 'number',
          unit: 'second',
          description: 'Reference video input unit price',
        },
      },
      cost_expr: `tier("base", u("reference_seconds") * 0.018571428571 + u("${field}") * 0.542857142857)`,
      selling_expr: `tier("base", u("reference_seconds") * 0.037142857142 + u("${field}") * 1.085714285714)`,
      suggested_expr: `tier("base", u("reference_seconds") * 0.037142857142 + u("${field}") * 1.085714285714)`,
    }
    const preview = {
      ...model,
      markup_percent: 60,
      custom_markup: true,
      selling_expr: `tier("base", u("reference_seconds") * 0.029714285714 + u("${field}") * 0.868571428571)`,
    }
    const post = vi
      .spyOn(api, 'post')
      .mockResolvedValue({ data: { success: true, data: preview } })
    const { user, patch } = await openPage([model])
    await user.click(screen.getByRole('tab', { name: 'Pending models 1' }))
    expect(
      screen.queryByRole('button', { name: 'Adjust price' })
    ).not.toBeInTheDocument()
    expect(screen.getByText('3.8/video')).toBeVisible()
    expect(screen.getByText('0.13/s')).toBeVisible()
    await user.click(screen.getByRole('button', { name: 'Adjust markup' }))
    const editor = within(await screen.findByRole('dialog'))
    expect(editor.queryByRole('textbox')).not.toBeInTheDocument()
    const input = editor.getByRole('spinbutton', {
      name: 'Selling price adjustment (%)',
    })
    expect(input).toHaveValue(100)
    fireEvent.change(input, { target: { value: '60' } })
    const approve = editor.getByRole('button', { name: 'Approve and list' })
    expect(approve).toBeDisabled()
    expect(await editor.findByText('0.208/s')).toBeVisible()
    expect(editor.getByText('6.08/video')).toBeVisible()
    expect(post).toHaveBeenCalledWith(`${endpoint}/preview`, {
      model_name: 'flash',
      channel_id: 12,
      version: 'review-v1',
      markup_percent: 60,
    })
    expect(patch).not.toHaveBeenCalled()
    await user.click(approve)
    const confirmation = await screen.findByRole('alertdialog')
    for (const text of [
      'Video generation unit price',
      'Reference video input unit price',
      '3.8/video',
      '0.13/s',
      '6.08/video',
      '0.208/s',
    ]) {
      expect(confirmation).toHaveTextContent(text)
    }
    expect(confirmation).not.toHaveTextContent('tier(')
    await user.click(
      within(confirmation).getByRole('button', { name: 'Approve and list' })
    )
    expect(patch).toHaveBeenCalledExactlyOnceWith(endpoint, {
      channel_id: 12,
      model_name: 'flash',
      version: 'review-v1',
      action: 'list',
      markup_percent: 60,
    })
  }
)

it('saves a fractional model markup without listing and restores the channel markup after review', async () => {
  const adjusted = {
    ...pending,
    markup_percent: -12.5,
    custom_markup: true,
    selling_expr: 'tier("base", p * 0.875 + c * 1.75)',
  }
  const post = vi
    .spyOn(api, 'post')
    .mockResolvedValueOnce({ data: { success: true, data: adjusted } })
    .mockResolvedValueOnce({
      data: { success: true, data: { ...pending, version: 'review-v2' } },
    })
  const { get, user, patch } = await openPage([pending])
  get.mockResolvedValue({
    data: {
      success: true,
      data: [
        {
          ...adjusted,
          version: 'review-v2',
          suggested_expr: adjusted.selling_expr,
        },
      ],
    },
  })
  await user.click(screen.getByRole('button', { name: 'Adjust markup' }))
  const editor = within(await screen.findByRole('dialog'))
  fireEvent.change(editor.getByRole('spinbutton'), {
    target: { value: '-12.5' },
  })
  expect(await editor.findByText('0.875')).toBeVisible()
  await user.click(editor.getByRole('button', { name: 'Save markup' }))
  const dialog = await screen.findByRole('alertdialog')
  await user.click(within(dialog).getByRole('button', { name: 'Save markup' }))
  expect(patch).toHaveBeenCalledExactlyOnceWith(endpoint, {
    channel_id: 12,
    model_name: 'alpha',
    version: 'review-v1',
    action: 'set_markup',
    markup_percent: -12.5,
  })
  await waitFor(() =>
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  )
  expect(screen.getByText('Custom markup -12.5%')).toBeVisible()
  await user.click(screen.getByRole('button', { name: 'Adjust markup' }))
  const reopened = within(await screen.findByRole('dialog'))
  await user.click(reopened.getByRole('button', { name: 'Use channel markup' }))
  expect(reopened.getByRole('spinbutton')).toHaveValue(100)
  expect(await reopened.findByText('4')).toBeVisible()
  expect(post).toHaveBeenLastCalledWith(`${endpoint}/preview`, {
    model_name: 'alpha',
    channel_id: 12,
    version: 'review-v2',
    markup_percent: 100,
  })
  await user.click(reopened.getByRole('button', { name: 'Save markup' }))
  const restore = within(await screen.findByRole('alertdialog'))
  await user.click(restore.getByRole('button', { name: 'Use channel markup' }))
  expect(patch).toHaveBeenLastCalledWith(endpoint, {
    channel_id: 12,
    model_name: 'alpha',
    version: 'review-v2',
    action: 'reset_markup',
  })
})

it('blocks invalid and failed previews, then saves zero instead of the listed fixed price', async () => {
  const listed = { ...pending, status: 'listed', custom_price: true } as const
  const post = vi
    .spyOn(api, 'post')
    .mockResolvedValueOnce({
      data: { success: false, message: 'Preview unavailable' },
    })
    .mockResolvedValueOnce({
      data: {
        success: true,
        data: {
          ...listed,
          custom_price: false,
          markup_percent: 0,
          custom_markup: true,
          selling_expr: pending.cost_expr,
        },
      },
    })
  const { user, patch } = await openPage([listed])
  await user.click(screen.getByRole('button', { name: 'Adjust markup' }))
  const editor = within(await screen.findByRole('dialog'))
  const save = editor.getByRole('button', { name: 'Save markup' })
  const input = editor.getByRole('spinbutton')
  for (const value of ['-100', '10000.1', '']) {
    fireEvent.change(input, { target: { value } })
    expect(input).toHaveAttribute('aria-invalid', 'true')
    expect(save).toBeDisabled()
  }
  expect(post).not.toHaveBeenCalled()
  fireEvent.change(input, { target: { value: '10000' } })
  expect(await editor.findByRole('alert')).toHaveTextContent(
    'Preview unavailable'
  )
  expect(save).toBeDisabled()
  fireEvent.change(input, { target: { value: '0' } })
  await waitFor(() => expect(save).toBeEnabled())
  await user.click(save)
  const confirm = await screen.findByRole('alertdialog')
  expect(confirm).toHaveTextContent(
    'This will replace the fixed selling price.'
  )
  await user.click(within(confirm).getByRole('button', { name: 'Save markup' }))
  expect(patch).toHaveBeenCalledExactlyOnceWith(endpoint, {
    channel_id: 12,
    model_name: 'alpha',
    version: 'review-v1',
    action: 'set_markup',
    markup_percent: 0,
  })
})

it('keeps the full model ID readable on mobile and shows an empty state after a search miss', async () => {
  const matchMedia = window.matchMedia
  vi.spyOn(window, 'matchMedia').mockImplementation((query) => ({
    ...matchMedia(query),
    matches: query === '(max-width: 640px)',
  }))
  const name =
    'provider/an-extremely-long-model-name-which-must-wrap-in-a-small-mobile-review-card'
  const { user } = await openPage([
    { ...pending, model_name: name },
    { ...unquoted, model_name: name },
  ])
  expect(screen.getAllByText(name)).toHaveLength(2)
  await user.click(screen.getByRole('tab', { name: 'Pending models 1' }))
  expect(screen.getByText(name)).toHaveClass('wrap-anywhere')
  expect(screen.getByRole('button', { name: 'Approve and list' })).toBeVisible()
  const toggle = screen.getByRole('button', {
    name: /Review channels for provider.*small-mobile-review-card/,
  })
  await user.click(toggle)
  expect(screen.getByRole('region', { name: 'West #9' })).toBeVisible()
  await user.click(toggle)
  expect(toggle).toHaveAttribute('aria-expanded', 'false')
  await user.type(
    screen.getByRole('textbox', { name: 'Search models or channels...' }),
    'other'
  )
  expect(await screen.findByText('No Models Found')).toBeVisible()
})

const north: ModelListing = {
  ...pending,
  status: 'listed',
  custom_price: true,
  selling_expr: 'tier("legacy", p * 8 + c * 16)',
}
const south: ModelListing = {
  ...pending,
  status: 'listed',
  channel_id: 19,
  channel_name: 'South',
  version: 'south-v2',
  channel_markup_percent: 50,
  custom_markup: true,
}
const bothTargets = [
  { model_name: 'alpha', channel_id: 12, version: 'review-v1' },
  { model_name: 'alpha', channel_id: 19, version: 'south-v2' },
]

it('selects only eligible listed routes and applies the reviewed markup once for same-name models', async () => {
  const rows = [
    north,
    south,
    { ...north, model_name: 'locked', locked: true },
    { ...north, model_name: 'shared', shared_price: true },
    { ...north, model_name: 'no-cost', cost_expr: undefined },
    { ...north, model_name: 'inactive', channel_enabled: false },
  ]
  const { user, patch } = await openPage(rows)
  const post = vi.spyOn(api, 'post').mockResolvedValue({
    data: {
      success: true,
      data: [north, south].map((row) => ({
        ...row,
        custom_markup: true,
        custom_price: false,
        markup_percent: 12.5,
        selling_expr: 'tier("base", p * 1.125 + c * 2.25)',
      })),
    },
  })
  expect(
    screen.queryByRole('button', { name: 'Adjust price' })
  ).not.toBeInTheDocument()
  expect(screen.queryByRole('checkbox')).not.toBeInTheDocument()
  await user.click(screen.getByRole('tab', { name: 'Listed 6' }))
  for (const name of ['locked', 'shared', 'no-cost', 'inactive']) {
    expect(
      screen.getByRole('checkbox', { name: new RegExp(`Select ${name}`) })
    ).toHaveAttribute('aria-disabled', 'true')
  }
  await user.click(screen.getByRole('checkbox', { name: 'Select this page' }))
  expect(
    screen.getByRole('toolbar', { name: 'Bulk actions for 2 selected records' })
  ).toBeVisible()
  await user.click(screen.getByRole('button', { name: 'Batch markup' }))
  const modal = within(await screen.findByRole('alertdialog'))
  expect(
    modal.getByText('This will replace the fixed selling price.')
  ).toBeVisible()
  const confirm = modal.getByRole('button', { name: 'Apply to 2 listings' })
  const input = modal.getByRole('spinbutton')
  expect(confirm).toBeDisabled()
  fireEvent.change(input, { target: { value: '-100' } })
  expect(confirm).toBeDisabled()
  expect(post).not.toHaveBeenCalled()
  fireEvent.change(input, { target: { value: '12.5' } })
  await waitFor(() => expect(confirm).toBeEnabled())
  const body = {
    action: 'set_markup',
    markup_percent: 12.5,
    items: bothTargets,
  }
  expect(post).toHaveBeenCalledExactlyOnceWith(
    `${endpoint}/batch/preview`,
    body
  )
  expect(modal.getByText(/North #12/)).toBeVisible()
  expect(modal.getByText(/South #19/)).toBeVisible()
  expect(modal.getByText('Fixed selling price')).toBeVisible()
  expect(modal.getAllByText('Custom markup 12.5%')).toHaveLength(2)
  const cells = within(
    modal.getByRole('row', { name: /North #12/ })
  ).getAllByRole('cell')
  expect(cells[1]).toHaveTextContent('2')
  expect(cells[2]).toHaveTextContent('16')
  expect(cells[3]).toHaveTextContent('2.25')
  expect(patch).not.toHaveBeenCalled()
  await user.click(confirm)
  expect(patch).toHaveBeenCalledExactlyOnceWith(`${endpoint}/batch`, body)
  await waitFor(() =>
    expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
  )
  expect(
    screen.queryByRole('toolbar', { name: /Bulk actions/ })
  ).not.toBeInTheDocument()
})

it('restores only selected overrides to their respective channel markups, skipping followers', async () => {
  const { user, patch } = await openPage([
    north,
    south,
    { ...pending, status: 'listed', model_name: 'following' },
  ])
  const post = vi.spyOn(api, 'post').mockResolvedValue({
    data: {
      success: true,
      data: [
        { ...north, custom_price: false, selling_expr: north.suggested_expr },
        {
          ...south,
          custom_markup: false,
          markup_percent: 50,
          selling_expr: 'tier("base", p * 1.5 + c * 3)',
        },
      ],
    },
  })
  await user.click(screen.getByRole('tab', { name: 'Listed 3' }))
  await user.click(screen.getByRole('button', { name: /Select all eligible/ }))
  await user.click(screen.getByRole('button', { name: 'Use channel markup' }))
  const modal = within(await screen.findByRole('alertdialog'))
  expect(
    modal.getByText('Already following the channel markup (1 skipped)')
  ).toBeVisible()
  expect(modal.queryByRole('spinbutton')).not.toBeInTheDocument()
  expect(await modal.findByText('Channel markup 100%')).toBeVisible()
  expect(modal.getByText('Channel markup 50%')).toBeVisible()
  expect(modal.queryByText('following')).not.toBeInTheDocument()
  const body = { action: 'reset_markup', items: bothTargets }
  expect(post).toHaveBeenCalledExactlyOnceWith(
    `${endpoint}/batch/preview`,
    body
  )
  expect(patch).not.toHaveBeenCalled()
  await user.click(modal.getByRole('button', { name: 'Apply to 2 listings' }))
  expect(patch).toHaveBeenCalledExactlyOnceWith(`${endpoint}/batch`, body)
})

it('keeps selections between pages, clears them on filtering and blocks confirmation on failed previews', async () => {
  const { user, patch } = await openPage([
    north,
    ...Array.from({ length: 21 }, (_, i) => ({
      ...south,
      model_name: `south-${i}`,
    })),
  ])
  const post = vi.spyOn(api, 'post').mockResolvedValue({
    data: { success: false, message: 'Preview unavailable' },
  })
  await user.click(screen.getByRole('tab', { name: 'Listed 22' }))
  await user.click(screen.getByRole('checkbox', { name: /Select alpha/ }))
  await user.click(screen.getByRole('button', { name: 'Go to next page' }))
  await user.click(screen.getByRole('checkbox', { name: 'Select this page' }))
  expect(
    screen.getByRole('toolbar', { name: 'Bulk actions for 3 selected records' })
  ).toBeVisible()
  await user.type(
    screen.getByRole('textbox', { name: 'Search models or channels...' }),
    'South'
  )
  await waitFor(() =>
    expect(
      screen.queryByRole('toolbar', { name: /Bulk actions/ })
    ).not.toBeInTheDocument()
  )
  await user.click(
    await screen.findByRole('button', {
      name: 'Select all eligible listings (21)',
    })
  )
  await user.click(screen.getByRole('button', { name: 'Batch markup' }))
  const modal = within(await screen.findByRole('alertdialog'))
  fireEvent.change(modal.getByRole('spinbutton'), { target: { value: '0' } })
  expect(await modal.findByRole('alert')).toHaveTextContent(
    'Preview unavailable'
  )
  expect(
    modal.getByRole('button', { name: 'Apply to 21 listings' })
  ).toBeDisabled()
  const body = post.mock.calls[0][1] as { items: ModelListing[] }
  expect(body.items).toHaveLength(21)
  expect(body.items.every((item) => item.channel_id === 19)).toBe(true)
  await user.click(modal.getByRole('button', { name: 'Cancel' }))
  expect(patch).not.toHaveBeenCalled()
  await user.click(screen.getByRole('tab', { name: 'All 22' }))
  await user.click(screen.getByRole('tab', { name: 'Listed 22' }))
  expect(
    screen.queryByRole('toolbar', { name: /Bulk actions/ })
  ).not.toBeInTheDocument()
}, 15000)

it('keeps individual selection and markup actions available in mobile cards', async () => {
  const matchMedia = window.matchMedia
  vi.spyOn(window, 'matchMedia').mockImplementation((query) => ({
    ...matchMedia(query),
    matches: query === '(max-width: 640px)',
  }))
  const { user } = await openPage([north, { ...south, shared_price: true }])
  await user.click(screen.getByRole('tab', { name: 'Listed 2' }))
  expect(
    screen.getByRole('checkbox', { name: /Select alpha · South/ })
  ).toHaveAttribute('aria-disabled', 'true')
  await user.click(
    screen.getByRole('checkbox', { name: /Select alpha · North/ })
  )
  expect(screen.getByRole('button', { name: 'Batch markup' })).toBeVisible()
})
