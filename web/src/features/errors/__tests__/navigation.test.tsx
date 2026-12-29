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
import {
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  Outlet,
  RouterProvider,
} from '@tanstack/react-router'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'

import { useAuthModalStore } from '@/stores/auth-modal-store'

import { ForbiddenError } from '../forbidden'
import { MaintenanceError } from '../maintenance-error'
import { NotFoundError } from '../not-found-error'
import { UnauthorisedError } from '../unauthorized-error'

beforeEach(() => {
  vi.stubGlobal('scrollTo', vi.fn())
})
afterEach(() => {
  useAuthModalStore.getState().closeAuthModal()
  vi.unstubAllGlobals()
})

function renderErrorRoute(initialEntries: string[]) {
  const root = createRootRoute({ component: Outlet })
  const router = createRouter({
    history: createMemoryHistory({ initialEntries }),
    routeTree: root.addChildren([
      createRoute({
        getParentRoute: () => root,
        path: '/',
        component: () => <p>Home screen</p>,
      }),
      createRoute({
        getParentRoute: () => root,
        path: '/docs',
        component: () => <p>API guide</p>,
      }),
      createRoute({
        getParentRoute: () => root,
        path: '/sign-in',
        component: () => <p>Account login</p>,
      }),
      createRoute({
        getParentRoute: () => root,
        path: '/401',
        component: UnauthorisedError,
      }),
      createRoute({
        getParentRoute: () => root,
        path: '/403',
        component: ForbiddenError,
      }),
      createRoute({
        getParentRoute: () => root,
        path: '/404',
        component: NotFoundError,
      }),
      createRoute({
        getParentRoute: () => root,
        path: '/503',
        component: MaintenanceError,
      }),
    ]),
  })
  render(<RouterProvider router={router} />)
}

test('401 provides a keyboard-accessible sign-in route without an error-page redirect', async () => {
  const user = userEvent.setup()
  renderErrorRoute(['/401'])
  const signIn = await screen.findByRole('link', { name: 'Sign in' })
  expect(screen.getByRole('region', { name: 'Sign in required' })).toHaveClass(
    'overflow-y-auto'
  )
  expect(signIn).toHaveClass('max-sm:w-full', 'whitespace-normal')
  expect(signIn).toHaveAttribute('href', '/sign-in')
  signIn.focus()
  await user.keyboard('{Enter}')
  expect(useAuthModalStore.getState()).toMatchObject({
    open: true,
    mode: 'sign-in',
    redirectTo: undefined,
  })
  expect(screen.getByRole('region', { name: 'Sign in required' })).toBeVisible()
  expect(screen.queryByText('Account login')).toBeNull()
})

test.each(['403', '404', '503'])(
  'a direct visit to %s offers a working home route and no dead history controls',
  async (code) => {
    const user = userEvent.setup()
    renderErrorRoute([`/${code}`])
    expect(await screen.findByRole('heading', { name: code })).toBeVisible()
    expect(screen.queryByRole('button', { name: 'Go Back' })).toBeNull()
    expect(screen.queryByRole('button', { name: 'Learn more' })).toBeNull()
    const home = screen.getByRole('link', { name: 'Back to Home' })
    expect(home).toHaveAttribute('href', '/')
    await user.click(home)
    expect(await screen.findByText('Home screen')).toBeVisible()
  }
)

test('Go Back restores the previous page when there is an in-app history entry', async () => {
  const user = userEvent.setup()
  renderErrorRoute(['/docs', '/404'])
  await user.click(await screen.findByRole('button', { name: 'Go Back' }))
  expect(await screen.findByText('API guide')).toBeVisible()
})
