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
import { render, screen, within, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, it } from 'vitest'

import { STATUS_QUERY_KEY } from '@/lib/status-query'

import { PublicHeader } from '../public-header'

it('keeps mobile actions out of the tab order until opened and returns focus on Escape', async () => {
  const client = new QueryClient({
    defaultOptions: { queries: { enabled: false } },
  })
  client.setQueryData(STATUS_QUERY_KEY, {
    HeaderNavModules: JSON.stringify({ rankings: false }),
  })
  const router = createRouter({
    history: createMemoryHistory({ initialEntries: ['/'] }),
    routeTree: createRootRoute({ component: PublicHeader }),
  })
  const user = userEvent.setup()
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
  const trigger = await screen.findByRole('button', {
    name: 'Toggle navigation menu',
  })
  expect(
    screen.queryByRole('link', { name: 'View all products' })
  ).not.toBeInTheDocument()
  trigger.focus()
  await user.keyboard('{Enter}')
  const menu = within(await screen.findByRole('dialog'))
  expect(trigger).toHaveAttribute('aria-expanded', 'true')
  expect(menu.getByRole('link', { name: 'View all products' })).toHaveAttribute(
    'href',
    '/products'
  )
  expect(menu.getByRole('link', { name: 'Model Square' })).toHaveAttribute(
    'href',
    '/pricing'
  )
  expect(menu.queryByRole('link', { name: 'Rankings' })).not.toBeInTheDocument()
  expect(menu.getByRole('button', { name: 'Change language' })).toBeVisible()
  await user.keyboard('{Escape}')
  await waitFor(() => expect(trigger).toHaveFocus())
  expect(trigger).toHaveAttribute('aria-expanded', 'false')
})
