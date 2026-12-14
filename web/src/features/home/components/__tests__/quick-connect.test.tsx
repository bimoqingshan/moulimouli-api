/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.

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
import { render, screen, within } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'

import { Home } from '../..'
import { QuickConnect } from '../quick-connect'

vi.mock('../../api', () => ({
  getHomePageContent: async () => ({ success: true, data: '' }),
}))

vi.mock('@/lib/lobe-icon', () => ({
  getLobeIcon: (name: string) => <span>{name}</span>,
}))

describe('QuickConnect', () => {
  it('shows popular tools in a responsive grid', () => {
    const { container } = render(<QuickConnect />)

    const list = screen.getByRole('list')
    expect(list).toHaveClass('grid-cols-2', 'sm:grid-cols-4', 'lg:grid-cols-8')
    expect(within(list).getAllByRole('listitem')).toHaveLength(16)
    expect(within(list).getByText('Claude Code')).toBeVisible()
    expect(within(list).getByText('GitHub')).toBeVisible()
    expect(container.querySelector('section')).not.toHaveClass('border-t')
  })

  it('shows the tools and guest call to action without the reasoning demo', async () => {
    const client = new QueryClient({
      defaultOptions: { queries: { enabled: false } },
    })
    const router = createRouter({
      history: createMemoryHistory({ initialEntries: ['/'] }),
      routeTree: createRootRoute({ component: Home }),
    })
    render(
      <QueryClientProvider client={client}>
        <RouterProvider router={router} />
      </QueryClientProvider>
    )

    const tools = await screen.findByRole('heading', { name: /Popular tools/ })
    const cta = screen.getByRole('heading', { name: /Ready to simplify/ })
    expect(
      screen.queryByRole('heading', { name: /Built for human thinking/ })
    ).not.toBeInTheDocument()
    expect(screen.queryByText('Live reasoning')).not.toBeInTheDocument()
    expect(tools).toAppearBefore(cta)
    expect(cta.closest('section')).not.toHaveClass('pixel-grid')
  })
})
