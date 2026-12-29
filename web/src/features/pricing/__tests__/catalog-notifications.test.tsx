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
import { act, render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import i18next from 'i18next'
import type { ComponentProps } from 'react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'

import {
  useNotifications,
  type AnnouncementItem,
} from '@/hooks/use-notifications'
import { useAuthStore } from '@/stores/auth-store'
import { useNotificationStore } from '@/stores/notification-store'

import type { CatalogUpdates } from '../api'
import * as pricingAPI from '../api'
import {
  AccountNotifications,
  CatalogNotifications,
} from '../components/CatalogNotifications'
import type { Campaign } from '../lib/promotion'

let client: QueryClient
const price = {
  id: 1,
  model_name: 'video-pro',
  model_ratio: 0,
  completion_ratio: 0,
  model_price: 3,
  quota_type: 1,
  enable_groups: ['default'],
}
const updates: CatalogUpdates = {
  online: 2,
  routes: 3,
  group_ratio: { default: 1 },
  changes: [
    {
      id: 'a',
      published_at: 1734000000,
      before: price,
      after: { ...price, model_price: 4 },
      price_changed: true,
    },
    {
      id: 'b',
      published_at: 1734000000,
      after: { ...price, model_name: 'image-v2' },
    },
    {
      id: 'c',
      published_at: 1734000000,
      before: { ...price, model_name: 'legacy' },
    },
  ],
}
function renderCenter(
  account: string,
  data?: CatalogUpdates,
  props?: Partial<ComponentProps<typeof AccountNotifications>>
) {
  if (data) client.setQueryData(['catalog-updates', account], data)
  client.setQueryData(['catalog-perf-summary', 24, account], {
    summary: { success_rate: 95.51 },
  })
  const routeTree = createRootRoute({
    component: () => (
      <AccountNotifications
        account={account}
        open={false}
        onOpenChange={vi.fn()}
        unreadCount={0}
        activeTab='notice'
        onTabChange={vi.fn()}
        notice=''
        announcements={[]}
        loading={false}
        {...props}
      />
    ),
  })
  const router = createRouter({
    routeTree,
    history: createMemoryHistory({ initialEntries: ['/'] }),
  })
  return render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
}
beforeEach(() => {
  vi.stubGlobal('scrollTo', vi.fn())
  client = new QueryClient()
  useNotificationStore.setState({
    lastCatalogUpdate: {},
    reminders: {},
    lastReadNotice: '',
    readAnnouncementKeys: [],
  })
})
afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
  client.clear()
  useAuthStore.getState().auth.reset()
  useNotificationStore.setState({
    lastCatalogUpdate: {},
    reminders: {},
    lastReadNotice: '',
    readAnnouncementKeys: [],
  })
})
it('shows the visible model families and routes even without recent changes', async () => {
  renderCenter(
    '1',
    { ...updates, online: 167, routes: 325, changes: [] },
    {
      open: true,
    }
  )
  const dialog = within(
    await screen.findByRole('dialog', { name: 'Platform updates' })
  )
  expect(dialog.getByText('Online models')).toBeVisible()
  expect(dialog.getByText('167')).toBeVisible()
  expect(dialog.getByText('325 routes')).toBeVisible()
})

it('shows old and new prices and filters removals with the keyboard', async () => {
  const user = userEvent.setup()
  renderCenter('1', updates)
  const dialog = within(
    await screen.findByRole('dialog', { name: 'Platform updates' })
  )
  expect(dialog.getByText('95.51%')).toBeVisible()
  expect(dialog.getByText('Price increase')).toBeVisible()
  expect(dialog.getByText('+33.33%')).toBeVisible()
  expect(
    within(dialog.getByRole('article', { name: 'video-pro' })).getByText(
      /^3(?:\.0+)?$/
    )
  ).toBeVisible()
  expect(dialog.getByText(/^4(?:\.0+)?$/)).toBeVisible()
  await user.click(dialog.getByRole('tab', { name: 'Listed' }))
  expect(dialog.getByText('image-v2')).toBeVisible()
  await user.keyboard('{ArrowRight}{Enter}')
  expect(dialog.getByRole('tab', { name: 'Delisted' })).toHaveAttribute(
    'aria-selected',
    'true'
  )
  expect(dialog.getByText('legacy')).toBeVisible()
  expect(dialog.queryByText('video-pro')).toBeNull()
})
it('opens the matching changes from overview totals and keeps focus on the selected tab', async () => {
  const user = userEvent.setup()
  renderCenter('1', updates)
  const dialog = within(
    await screen.findByRole('dialog', { name: 'Platform updates' })
  )
  for (const [category, model] of [
    ['Listed', 'image-v2'],
    ['Delisted', 'legacy'],
    ['Price changes', 'video-pro'],
  ]) {
    await user.click(dialog.getByRole('button', { name: category }))
    expect(
      dialog.getByRole('tab', { name: category, selected: true })
    ).toHaveFocus()
    expect(dialog.getAllByRole('article')).toHaveLength(1)
    expect(dialog.getByRole('article', { name: model })).toBeVisible()
    await user.click(dialog.getByRole('tab', { name: 'Overview' }))
  }
})

it('remembers a dismissed release only for that account and reopens on a new release', async () => {
  const user = userEvent.setup()
  const first = renderCenter('1', updates)
  await user.click(await screen.findByRole('button', { name: 'Got it' }))
  await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
  first.unmount()
  const second = renderCenter('1', updates)
  expect(screen.queryByRole('dialog')).toBeNull()
  second.unmount()
  const other = renderCenter('2', updates)
  expect(await screen.findByRole('dialog')).toBeVisible()
  other.unmount()
  renderCenter('1', {
    ...updates,
    changes: [{ ...updates.changes[0], id: 'newer' }, ...updates.changes],
  })
  expect(await screen.findByRole('dialog')).toBeVisible()
})
it('allows manual review from the bell on an empty baseline and closes with Escape', async () => {
  const user = userEvent.setup()
  renderCenter('1', { ...updates, changes: [] })
  expect(screen.queryByRole('dialog')).toBeNull()
  const bell = await screen.findByRole('button', { name: 'Notifications' })
  await user.click(bell)
  expect(await screen.findByText('No model updates yet')).toBeVisible()
  const artwork = within(screen.getByRole('tabpanel')).getByAltText('')
  expect(artwork).toBeVisible()
  expect(bell).toHaveAttribute('aria-expanded', 'true')
  await user.click(screen.getByRole('tab', { name: 'Announcements' }))
  expect(screen.getByText('No system announcements')).toBeVisible()
  expect(artwork).not.toBeInTheDocument()
  expect(within(screen.getByRole('tabpanel')).getByAltText('')).toBeVisible()
  await user.keyboard('{Escape}')
  await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
  expect(bell).toHaveAttribute('aria-expanded', 'false')
})

it('shows configured notices again after a new login even with pricing disabled', async () => {
  const user = userEvent.setup()
  const props = {
    catalogEnabled: false,
    notice: 'Review your API usage before increasing quota.',
    announcements: [{ content: 'The API guide has been updated.' }],
    loginStartedAt: 100,
  }
  const first = renderCenter('1', undefined, props)
  const dialog = within(
    await screen.findByRole('dialog', { name: 'Platform updates' })
  )
  expect(dialog.getByText(props.notice)).toBeVisible()
  expect(dialog.getByText(props.announcements[0].content)).toBeVisible()
  expect(dialog.queryByRole('link', { name: 'View Pricing' })).toBeNull()
  await user.click(dialog.getByRole('button', { name: 'Got it' }))
  first.unmount()

  const sameLogin = renderCenter('1', undefined, props)
  await screen.findByRole('button', { name: 'Notifications' })
  expect(screen.queryByRole('dialog')).toBeNull()
  sameLogin.unmount()
  renderCenter('1', undefined, { ...props, loginStartedAt: 200 })
  expect(await screen.findByRole('dialog')).toBeVisible()
})

it('mutes automatic reminders for the account until the local day changes', async () => {
  const user = userEvent.setup()
  vi.setSystemTime(new Date(2026, 11, 14, 12))
  try {
    const props = { notice: 'A pinned platform message', loginStartedAt: 100 }
    const first = renderCenter('1', updates, props)
    await user.click(
      await screen.findByRole('button', {
        name: 'Do not remind me again today',
      })
    )
    expect(screen.queryByRole('dialog')).toBeNull()
    first.unmount()

    const newer = {
      ...updates,
      changes: [{ ...updates.changes[0], id: 'newer' }],
    }
    const muted = renderCenter('1', newer, { ...props, loginStartedAt: 200 })
    const bell = await screen.findByRole('button', { name: 'Notifications' })
    expect(screen.queryByRole('dialog')).toBeNull()
    await user.click(bell)
    expect(await screen.findByRole('dialog')).toBeVisible()
    muted.unmount()

    const other = renderCenter('2', newer, props)
    expect(await screen.findByRole('dialog')).toBeVisible()
    other.unmount()
    vi.setSystemTime(new Date(2026, 11, 15, 12))
    renderCenter('1', newer, { ...props, loginStartedAt: 200 })
    expect(await screen.findByRole('dialog')).toBeVisible()
  } finally {
    vi.useRealTimers()
  }
})

it('highlights a price drop and links to the matching catalog search', async () => {
  renderCenter('1', {
    ...updates,
    changes: [{ ...updates.changes[0], after: { ...price, model_price: 1.5 } }],
  })
  const card = within(await screen.findByRole('article', { name: 'video-pro' }))
  expect(card.getByText('Price drop')).toBeVisible()
  expect(card.getByText('−50%')).toBeVisible()
  expect(card.getByText('View Pricing')).toHaveAttribute(
    'href',
    '/pricing?search=video-pro'
  )
})

it('distinguishes first pricing from an increase from a free price', async () => {
  const free = { ...price, model_price: 0 }
  const unpriced = { ...price, model_name: 'new-price' }
  renderCenter('1', {
    ...updates,
    changes: [
      { ...updates.changes[0], before: free },
      {
        ...updates.changes[0],
        id: 'new',
        before: { ...unpriced, price_unset: true },
        after: unpriced,
      },
    ],
  })
  const changed = within(
    await screen.findByRole('article', { name: 'video-pro' })
  )
  expect(changed.getByText('Price increase')).toBeVisible()
  expect(changed.queryByText(/%/)).toBeNull()
  const added = within(screen.getByRole('article', { name: 'new-price' }))
  expect(added.getByText('Pricing added')).toBeVisible()
  expect(added.queryByText('Price increase')).toBeNull()
})

it('shows the direction of each token price when input and output move apart', async () => {
  const model = { ...price, quota_type: 0, billing_mode: 'tiered_expr' }
  renderCenter('1', {
    ...updates,
    changes: [
      {
        ...updates.changes[0],
        before: { ...model, billing_expr: 'tier("base", p * 2 + c * 4)' },
        after: { ...model, billing_expr: 'tier("base", p * 3 + c * 2)' },
      },
    ],
  })
  const card = within(await screen.findByRole('article', { name: 'video-pro' }))
  expect(card.getByText('Mixed price changes')).toBeVisible()
  expect(card.getByText('Price increase').parentElement).toHaveTextContent(
    'Input'
  )
  expect(card.getByText('Price increase').parentElement).toHaveTextContent(
    '+50%'
  )
  expect(card.getByText('Price drop').parentElement).toHaveTextContent('Output')
  expect(card.getByText('Price drop').parentElement).toHaveTextContent('−50%')
})

it('compares effective token prices, ignoring unchanged output and a change in billing unit', async () => {
  const model = { ...price, quota_type: 0, model_ratio: 2, completion_ratio: 2 }
  const switched = { ...price, model_name: 'switched' }
  renderCenter('1', {
    ...updates,
    changes: [
      {
        ...updates.changes[0],
        before: model,
        after: { ...model, model_ratio: 1, completion_ratio: 4 },
      },
      {
        ...updates.changes[0],
        id: 'switch',
        before: { ...model, model_name: 'switched' },
        after: switched,
      },
    ],
  })
  const card = within(await screen.findByRole('article', { name: 'video-pro' }))
  expect(card.getByText('Price drop').parentElement).toHaveTextContent('Input')
  expect(card.getByText('−50%')).toBeVisible()
  expect(card.queryByText('Price increase')).toBeNull()
  expect(
    within(screen.getByRole('article', { name: 'switched' })).getByText(
      'Price change'
    )
  ).toBeVisible()
})

it('shows the old and new cache costs even when base token prices stay the same', async () => {
  const model = { ...price, quota_type: 0, billing_mode: 'tiered_expr' }
  renderCenter('1', {
    ...updates,
    changes: [
      {
        ...updates.changes[0],
        before: {
          ...model,
          billing_expr: 'tier("base", p * 2 + c * 6 + cr * 0.4 + cc * 5)',
        },
        after: {
          ...model,
          billing_expr: 'tier("base", p * 2 + c * 6 + cr * 0.2 + cc * 8)',
        },
      },
    ],
  })
  const card = within(await screen.findByRole('article', { name: 'video-pro' }))
  expect(card.getByText('Price drop').parentElement).toHaveTextContent(
    'Cache Read'
  )
  expect(card.getByText('Price increase').parentElement).toHaveTextContent(
    'Cache Write'
  )
  for (const cost of ['0.4', '0.2', '5', '8']) {
    expect(card.getByText(cost)).toBeVisible()
  }
})

it('shows only unambiguous directions when time bands become one flat rate', async () => {
  const model = { ...price, quota_type: 0, billing_mode: 'tiered_expr' }
  renderCenter('1', {
    ...updates,
    changes: [
      {
        ...updates.changes[0],
        before: {
          ...model,
          billing_expr:
            'hour("UTC") < 12 ? tier("day", p * 2 + c * 8) : tier("night", p * 1 + c * 4)',
        },
        after: { ...model, billing_expr: 'tier("flat", p * 0.5 + c * 6)' },
      },
    ],
  })
  const card = within(await screen.findByRole('article', { name: 'video-pro' }))
  expect(card.getByText('Price drop').parentElement).toHaveTextContent('Input')
  expect(card.queryByText('Price increase')).toBeNull()
  expect(card.queryByText(/%/)).toBeNull()
})

it('matches plugin prices by provider and unit even if the ordinary model rate is unset', async () => {
  const plugin = {
    plugin_key: 'audio',
    plugin_name: 'Audio',
    billing_expr: 'tier("seconds", u("seconds") * 0.8)',
    billing_usage_schema: { seconds: { type: 'number', unit: 'second' } },
  } as const
  const previous = {
    ...price,
    quota_type: 0,
    price_unset: true,
    billing_plugin_variants: [plugin],
  }
  const changed = {
    ...plugin,
    billing_expr: 'tier("seconds", u("seconds") * 0.4)',
  }
  const other = { ...previous, model_name: 'other' }
  renderCenter('1', {
    ...updates,
    changes: [
      {
        ...updates.changes[0],
        before: previous,
        after: { ...previous, billing_plugin_variants: [changed] },
      },
      {
        ...updates.changes[0],
        id: 'other',
        before: other,
        after: {
          ...other,
          billing_plugin_variants: [{ ...changed, plugin_key: 'another' }],
        },
      },
    ],
  })
  const card = within(await screen.findByRole('article', { name: 'video-pro' }))
  expect(card.getByText('Price drop')).toBeVisible()
  expect(card.getByText('−50%')).toBeVisible()
  expect(
    within(screen.getByRole('article', { name: 'other' })).getByText(
      'Price change'
    )
  ).toBeVisible()
})

it('compares matching tiers separately and does not infer a direction when thresholds change', async () => {
  const base = {
    ...price,
    quota_type: 0,
    billing_mode: 'tiered_expr',
    billing_expr:
      'len < 1000 ? tier("short", p * 2 + c * 8) : tier("long", p * 4 + c * 12)',
  }
  const next = {
    ...base,
    billing_expr:
      'len < 1000 ? tier("short", p * 1 + c * 8) : tier("long", p * 5 + c * 12)',
  }
  renderCenter('1', {
    ...updates,
    changes: [
      { ...updates.changes[0], before: base, after: next },
      {
        ...updates.changes[0],
        id: 'different',
        before: { ...base, model_name: 'different' },
        after: {
          ...next,
          model_name: 'different',
          billing_expr: next.billing_expr.replace('1000', '2000'),
        },
      },
    ],
  })
  const card = within(await screen.findByRole('article', { name: 'video-pro' }))
  expect(card.getByText('Price drop').parentElement).toHaveTextContent('short')
  expect(card.getByText('Price increase').parentElement).toHaveTextContent(
    'long'
  )
  expect(
    within(screen.getByRole('article', { name: 'different' })).getByText(
      'Price change'
    )
  ).toBeVisible()
})

it('keeps price percentages localized as the interface language changes', async () => {
  renderCenter('1', updates)
  const card = within(await screen.findByRole('article', { name: 'video-pro' }))
  try {
    for (const lang of [
      'zhCN',
      'zhTW',
      'fr',
      'ja',
      'ru',
      'vi',
      'en',
      'not a language',
    ]) {
      await act(() => i18next.changeLanguage(lang))
      expect(
        card.getByText(
          ['fr', 'ru', 'vi'].includes(lang) ? '+33,33%' : '+33.33%'
        )
      ).toBeVisible()
    }
  } finally {
    await act(() => i18next.changeLanguage('en'))
  }
})

function HeaderNotifications() {
  const notifications = useNotifications()
  return (
    <CatalogNotifications
      open={notifications.popoverOpen}
      onOpenChange={notifications.setPopoverOpen}
      unreadCount={notifications.unreadCount}
      activeTab={notifications.activeTab}
      onTabChange={notifications.setActiveTab}
      notice={notifications.notice}
      announcements={notifications.announcements}
      loading={notifications.loading}
    />
  )
}

const timeline = [
  { id: 20, content: 'Latest item' },
  { id: 19, content: 'Earlier item', extra: 'Further information' },
]

function renderHeader(
  userId?: number,
  notice = '',
  announcements: AnnouncementItem[] = timeline,
  campaigns: Campaign[] = []
) {
  if (userId) {
    useAuthStore.getState().auth.setUser({
      id: userId,
      username: 'member',
      role: 1,
      status: 1,
      group: 'basic',
    })
    client.setQueryData(['catalog-updates', `${userId}:basic`], {
      ...updates,
      changes: [],
    })
    client.setQueryData(['catalog-perf-summary', 24, `${userId}:basic`], {
      summary: {},
    })
  }
  client.setQueryData(['notice'], { success: true, data: notice })
  client.setQueryData(['status'], {
    announcements_enabled: true,
    announcements,
    catalog_promotion: { campaigns, references: [] },
  })
  const router = createRouter({
    routeTree: createRootRoute({ component: HeaderNotifications }),
    history: createMemoryHistory({ initialEntries: ['/'] }),
  })
  return render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
}

it('opens the guest timeline when that is the only content and returns focus to the bell', async () => {
  const user = userEvent.setup()
  renderHeader()
  const bell = await screen.findByRole('button', { name: 'Notifications' })
  expect(bell).toHaveTextContent('2')
  bell.focus()
  await user.keyboard('{Enter}')
  expect(
    await screen.findByRole('tab', { name: 'Timeline', selected: true })
  ).toBeVisible()
  expect(await screen.findByText('Earlier item')).toBeVisible()
  expect(bell).not.toHaveTextContent('2')
  await user.keyboard('{Escape}')
  await waitFor(() => expect(bell).toHaveFocus())
})

it('keeps a valid announcement readable when cached items or optional metadata are malformed', async () => {
  const user = userEvent.setup()
  renderHeader(undefined, '', [])
  const bell = await screen.findByRole('button', { name: 'Notifications' })
  client.setQueryData(['status'], {
    announcements_enabled: true,
    announcements: [
      null,
      {},
      { id: 12, content: 'Maintenance complete', extra: 42, type: [] },
    ],
  })
  await waitFor(() => expect(bell).toHaveTextContent('1'))
  await user.click(bell)
  expect(await screen.findByText('Maintenance complete')).toBeVisible()
})

it('only reads the active guest tab and keeps a replacement notice unread while browsing the timeline', async () => {
  const user = userEvent.setup()
  renderHeader(undefined, 'Platform maintenance')
  const bell = await screen.findByRole('button', { name: 'Notifications' })
  await user.click(bell)
  expect(await screen.findByText('Platform maintenance')).toBeVisible()
  expect(bell).toHaveTextContent('2')
  await user.click(screen.getByRole('tab', { name: 'Timeline' }))
  client.setQueryData(['notice'], { success: true, data: 'New notice' })
  await waitFor(() => expect(bell).toHaveTextContent('1'))
  await user.keyboard('{Escape}')
  await user.click(bell)
  expect(await screen.findByText('New notice')).toBeVisible()
  await waitFor(() => expect(bell).not.toHaveTextContent('1'))
})

it('keeps unshown announcements unread after closing the summary without repeating the reminder', async () => {
  const user = userEvent.setup()
  const first = renderHeader(1, 'Pinned message')
  await user.click(await screen.findByRole('button', { name: 'Got it' }))
  const bell = await screen.findByRole('button', { name: 'Notifications' })
  expect(bell).toHaveTextContent('1')
  first.unmount()

  renderHeader(1, 'Pinned message')
  const nextBell = await screen.findByRole('button', { name: 'Notifications' })
  expect(screen.queryByRole('dialog')).toBeNull()
  expect(nextBell).toHaveTextContent('1')
  await user.click(nextBell)
  await user.click(await screen.findByRole('tab', { name: 'Announcements' }))
  expect(screen.getByText('Earlier item')).toBeVisible()
  await user.keyboard('{Escape}')
  await waitFor(() => expect(nextBell).not.toHaveTextContent('1'))
})

it('does not carry read state into another member and detects an edited announcement with the same ID', async () => {
  const user = userEvent.setup()
  const first = renderHeader(1, '', timeline.slice(0, 1))
  await user.click(await screen.findByRole('button', { name: 'Got it' }))
  first.unmount()
  const other = renderHeader(2, '', timeline.slice(0, 1))
  await user.click(await screen.findByRole('button', { name: 'Got it' }))
  other.unmount()
  renderHeader(1, '', [{ id: 20, content: 'Edited release' }])
  expect(await screen.findByText('Edited release')).toBeVisible()
})

it('leaves announcements published on another tab unread even after visiting the timeline', async () => {
  const user = userEvent.setup()
  renderHeader(1, 'First pinned notice')
  await user.click(await screen.findByRole('tab', { name: 'Announcements' }))
  await user.click(screen.getByRole('tab', { name: 'Listed' }))
  client.setQueryData(['notice'], { success: true, data: 'Replacement notice' })
  client.setQueryData(['status'], {
    announcements_enabled: true,
    announcements: [
      { id: 21, content: 'Published while browsing models' },
      ...timeline,
    ],
  })
  await within(screen.getByRole('tab', { name: 'Announcements' })).findByText(
    '4'
  )
  await user.keyboard('{Escape}')
  const bell = await screen.findByRole('button', { name: 'Notifications' })
  expect(bell).toHaveTextContent('2')
})

it('lets guests copy a long notice from the scrollable campaign list and excludes expired offers', async () => {
  const user = userEvent.setup()
  const campaign: Campaign = {
    audience: 'guest',
    frequency: 'manual',
    title: 'Discover the API',
    body: 'Read the quick start guide.',
    action: 'Read guide',
    target: '/docs',
    start: '2020-01-01T00:00:00Z',
    end: '2099-01-01T00:00:00Z',
  }
  const notice = `**New endpoint**\nhttps://example.com/${'x'.repeat(310)}`
  renderHeader(
    undefined,
    notice,
    [],
    [
      campaign,
      { ...campaign, title: 'Expired news', end: '2020-02-01T00:00:00Z' },
    ]
  )
  await user.click(await screen.findByRole('button', { name: 'Notifications' }))
  const panel = await screen.findByRole('tabpanel', { name: 'Notice' })
  expect(panel).toHaveClass('overflow-y-auto', 'min-h-0')
  expect(
    within(panel).getByRole('link', { name: 'Read guide' })
  ).toHaveAttribute('href', '/docs')
  expect(within(panel).queryByText('Expired news')).toBeNull()
  await user.click(within(panel).getByRole('button', { name: 'Copy notice' }))
  expect(await navigator.clipboard.readText()).toBe(notice)
})

it('moves keyboard focus to all announcements and copies the complete entry with its extra details', async () => {
  const user = userEvent.setup()
  renderHeader(1, '', [timeline[0], { ...timeline[1], publishDate: 'invalid' }])
  const showAll = await screen.findByRole('button', {
    name: 'View all announcements',
  })
  showAll.focus()
  await user.keyboard('{Enter}')
  expect(
    screen.getByRole('tab', { name: 'Announcements', selected: true })
  ).toHaveFocus()
  const region = within(screen.getByRole('region', { name: 'Announcements' }))
  expect(region.queryByText(/Invalid Date/)).toBeNull()
  await user.click(
    region.getAllByRole('button', { name: 'Copy announcement' })[1]
  )
  expect(await navigator.clipboard.readText()).toBe(
    'Earlier item\n\nFurther information'
  )
})

it('retries a failed model feed without reporting an empty feed', async () => {
  const user = userEvent.setup()
  vi.spyOn(pricingAPI, 'getCatalogUpdates')
    .mockRejectedValueOnce(new Error('offline'))
    .mockResolvedValueOnce({ success: true, data: updates })
  renderCenter('1', undefined, { open: true })
  expect(await screen.findByText('Failed to load model updates')).toBeVisible()
  expect(screen.queryByText('No model updates yet')).toBeNull()
  await user.click(screen.getByRole('button', { name: 'Retry' }))
  expect(
    await screen.findByRole('article', { name: 'video-pro' })
  ).toBeVisible()
})

it('reveals the rest of a long model changelog and links directly to a listed model', async () => {
  const user = userEvent.setup()
  const changes = Array.from({ length: 7 }, (_, index) => ({
    id: `release-${index}`,
    published_at: 1734000000,
    after: { ...price, model_name: `model-${index}` },
  }))
  renderCenter('1', { ...updates, changes })
  const more = await screen.findByRole('button', { name: 'Load more' })
  expect(screen.queryByRole('article', { name: 'model-6' })).toBeNull()
  await user.click(more)
  expect(screen.getByRole('link', { name: 'model-6' })).toHaveAttribute(
    'href',
    '/pricing?model=model-6'
  )
  expect(screen.queryByRole('button', { name: 'Load more' })).toBeNull()
})
