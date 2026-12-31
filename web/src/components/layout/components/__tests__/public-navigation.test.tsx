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
  fireEvent,
  render,
  screen,
  within,
  waitFor,
} from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, it, vi } from 'vitest'

import { STATUS_QUERY_KEY } from '@/lib/status-query'
import { useAuthModalStore } from '@/stores/auth-modal-store'

import { PublicHeader } from '../public-header'

function renderPublicHeader(inlineToolbox = false) {
  vi.spyOn(window, 'scrollTo').mockImplementation(() => {})
  const client = new QueryClient({
    defaultOptions: { queries: { enabled: false } },
  })
  client.setQueryData(STATUS_QUERY_KEY, {
    HeaderNavModules: JSON.stringify({ rankings: false }),
  })
  const root = createRootRoute({
    component: () => <PublicHeader inlineToolbox={inlineToolbox} />,
  })
  const aigc = createRoute({
    getParentRoute: () => root,
    path: '/products/aigc',
  })
  const router = createRouter({
    history: createMemoryHistory({ initialEntries: ['/'] }),
    routeTree: root.addChildren([aigc]),
  })
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
  return router
}

it('keeps the public header free of a bottom divider before and after scrolling', async () => {
  renderPublicHeader()
  const header = await screen.findByRole('banner')
  expect(header).not.toHaveClass('border-b')

  try {
    vi.stubGlobal('scrollY', 100)
    fireEvent.scroll(window)
    expect(header).toHaveClass('orbis-glass')
    expect(header).not.toHaveClass('border-b')
    expect(header).not.toHaveClass('shadow-xs')
  } finally {
    vi.unstubAllGlobals()
  }
})

it('keeps a home link next to the inline toolbox and restores keyboard focus', async () => {
  const user = userEvent.setup()
  renderPublicHeader(true)
  const toolbox = await screen.findByRole('button', { name: 'Quick Toolbox' })
  const home = screen.getByRole('banner').querySelector('a[href="/"]')
  expect(home).toBeVisible()
  expect(home).not.toContainElement(toolbox)
  await user.click(toolbox)
  expect(
    await screen.findByRole('dialog', { name: 'Quick Toolbox' })
  ).toBeVisible()
  await user.keyboard('{Escape}')
  expect(toolbox).toHaveFocus()
})

it('keeps mobile actions out of the tab order until opened and returns focus on Escape', async () => {
  const user = userEvent.setup()
  renderPublicHeader()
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

it('closes mobile navigation when a named product link opens its detail page', async () => {
  const user = userEvent.setup()
  const router = renderPublicHeader()
  const trigger = await screen.findByRole('button', {
    name: 'Toggle navigation menu',
  })
  await user.click(trigger)
  const menu = within(await screen.findByRole('dialog'))
  expect(menu.getByRole('link', { name: 'MouliMouli Agent' })).toHaveAttribute(
    'href',
    '/products/desktop'
  )
  await user.click(menu.getByRole('link', { name: 'MouliMouli AIGC' }))

  await waitFor(() =>
    expect(router.state.location.pathname).toBe('/products/aigc')
  )
  expect(trigger).toHaveAttribute('aria-expanded', 'false')
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  expect(screen.getByRole('button', { name: 'Products' })).toHaveAttribute(
    'aria-current',
    'location'
  )
})

it('opens sign-in immediately from the console link and keeps the current route', async () => {
  const user = userEvent.setup()
  const router = renderPublicHeader()
  await user.click(await screen.findByRole('link', { name: 'Console' }))
  expect(router.state.location.pathname).toBe('/')
  expect(useAuthModalStore.getState()).toMatchObject({
    open: true,
    mode: 'sign-in',
    redirectTo: '/dashboard',
  })
  useAuthModalStore.getState().closeAuthModal()
})
