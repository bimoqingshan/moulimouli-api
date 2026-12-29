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
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it, vi } from 'vitest'

import { ProfileDropdown } from '@/components/profile-dropdown'
import { useAuthStore } from '@/stores/auth-store'

import { MobileDrawer } from '../mobile-drawer'

afterEach(() => {
  useAuthStore.getState().auth.reset()
  vi.restoreAllMocks()
})

it.each(['desktop', 'mobile'])(
  'shows the signed-in identity without a routing group in the %s account menu',
  async (view) => {
    const user = userEvent.setup()
    const account = { id: 1, role: 1, username: 'alice', group: 'Route-B' }
    useAuthStore.getState().auth.setUser(account)
    vi.spyOn(window, 'scrollTo').mockImplementation(() => {})
    const client = new QueryClient({
      defaultOptions: { queries: { enabled: false } },
    })
    const router = createRouter({
      history: createMemoryHistory({ initialEntries: ['/'] }),
      routeTree: createRootRoute({
        component: () =>
          view === 'desktop' ? (
            <ProfileDropdown />
          ) : (
            <MobileDrawer
              isOpen
              onClose={vi.fn()}
              homeUrl='/'
              displayLogo={null}
              displaySiteName='MouliMouli'
              loading={false}
              logoLoaded
              mobileLinksList={[]}
              showAuthButtons
              user={account}
            />
          ),
      }),
    })
    render(
      <QueryClientProvider client={client}>
        <RouterProvider router={router} />
      </QueryClientProvider>
    )
    if (view === 'desktop') {
      await user.click(await screen.findByRole('button', { name: 'Profile' }))
    }
    expect(await screen.findByText('alice')).toBeInTheDocument()
    expect(screen.queryByText('Route-B')).not.toBeInTheDocument()
  }
)
