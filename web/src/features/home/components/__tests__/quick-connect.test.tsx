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
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'

import { STATUS_QUERY_KEY } from '@/lib/status-query'

import { Home } from '../..'
import { QuickConnect } from '../quick-connect'

vi.mock('../../api', () => ({
  getHomePageContent: async () => ({ success: true, data: '' }),
}))

vi.mock('@/lib/lobe-icon', () => ({
  getLobeIcon: (name: string) => <span>{name}</span>,
}))

function renderConnect() {
  const client = new QueryClient({
    defaultOptions: { queries: { enabled: false } },
  })
  client.setQueryData(STATUS_QUERY_KEY, {
    server_address: 'https://gateway.example.net/team/',
  })
  const router = createRouter({
    history: createMemoryHistory({ initialEntries: ['/'] }),
    routeTree: createRootRoute({ component: QuickConnect }),
  })
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
}

describe('QuickConnect', () => {
  it('shows popular tools in a responsive grid', async () => {
    renderConnect()
    const list = await screen.findByRole('list')
    expect(list).toHaveClass('grid-cols-2', 'sm:grid-cols-4')
    expect(within(list).getAllByRole('listitem')).toHaveLength(16)
    expect(within(list).getByText('Claude Code')).toBeVisible()
    expect(within(list).getByText('GitHub')).toBeVisible()
  })

  it.each([
    ['cURL', 'https://gateway.example.net/team/v1/models', 'Bearer $API_KEY'],
    ['Python', 'https://gateway.example.net/team/v1', 'os.environ["API_KEY"]'],
    ['Node.js', 'https://gateway.example.net/team/v1', 'process.env.API_KEY'],
  ])(
    'copies the displayed %s example for the configured gateway',
    async (name, url, key) => {
      const user = userEvent.setup()
      const writeText = vi.spyOn(navigator.clipboard, 'writeText')
      renderConnect()
      await user.click(await screen.findByRole('tab', { name }))
      const panel = screen.getByRole('tabpanel', { name })
      expect(panel).toHaveTextContent(url)
      expect(panel).toHaveTextContent(key)
      await user.click(within(panel).getByRole('button', { name: 'Copy' }))
      expect(writeText).toHaveBeenCalledWith(
        panel.querySelector('code')?.textContent
      )
      writeText.mockRestore()
    }
  )

  it('shows the cost guidance when a visitor expands the question by keyboard', async () => {
    const user = userEvent.setup()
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
    const trigger = await screen.findByRole('button', {
      name: 'How do I check the cost before I start?',
    })
    expect(trigger).toHaveAttribute('aria-expanded', 'false')
    trigger.focus()
    await user.keyboard('{Enter}')
    expect(trigger).toHaveAttribute('aria-expanded', 'true')
    expect(screen.getByText(/separate input and output rates/)).toBeVisible()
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
    const cta = screen.getByRole('heading', {
      name: /Make your first API call/,
    })
    expect(
      screen.queryByRole('heading', { name: /Built for human thinking/ })
    ).not.toBeInTheDocument()
    expect(
      screen.queryByRole('heading', { name: /Focus on your product/ })
    ).not.toBeInTheDocument()
    expect(screen.queryByText('Live reasoning')).not.toBeInTheDocument()
    expect(tools).toAppearBefore(cta)
    expect(tools.closest('section')).not.toHaveClass('discovery-connect')
    expect(tools.closest('section')).not.toHaveClass('border-y')
    expect(cta.closest('section')).not.toHaveClass('pixel-grid')
  })
})
