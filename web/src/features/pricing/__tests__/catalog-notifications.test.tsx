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
import type { ComponentProps } from 'react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'

import { useNotificationStore } from '@/stores/notification-store'

import type { CatalogUpdates } from '../api'
import { AccountNotifications } from '../components/CatalogNotifications'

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
  client = new QueryClient()
  useNotificationStore.setState({
    lastCatalogUpdate: {},
    reminders: {},
    lastReadNotice: '',
  })
})
afterEach(() => {
  client.clear()
  useNotificationStore.setState({
    lastCatalogUpdate: {},
    reminders: {},
    lastReadNotice: '',
  })
})
it('shows old and new prices and filters removals with the keyboard', async () => {
  const user = userEvent.setup()
  renderCenter('1', updates)
  const dialog = within(
    await screen.findByRole('dialog', { name: 'Platform updates' })
  )
  expect(dialog.getByText('95.51%')).toBeVisible()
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
  expect(bell).toHaveAttribute('aria-expanded', 'true')
  await user.click(screen.getByRole('tab', { name: 'Announcements' }))
  expect(screen.getByText('No system announcements')).toBeVisible()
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
