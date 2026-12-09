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
import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'

import {
  getPendingHomePrompt,
  setPendingHomePrompt,
} from '@/features/playground/lib/storage/prompt-handoff'
import { STATUS_QUERY_KEY } from '@/lib/status-query'

import { Hero } from '../sections/hero'

function renderHomeAgent(enabled = true) {
  const queryClient = new QueryClient()
  queryClient.setQueryData(STATUS_QUERY_KEY, {
    SidebarModulesAdmin: JSON.stringify({
      chat: { enabled, playground: enabled },
    }),
  })
  queryClient.setQueryData(['pricing'], {
    success: true,
    data: [],
    vendors: [{ id: 7, name: 'Connected Vendor', icon: 'text:CV' }],
    group_ratio: {},
    usable_group: {},
    supported_endpoint: {},
    auto_groups: [],
  })
  const root = createRootRoute()
  const router = createRouter({
    history: createMemoryHistory({ initialEntries: ['/'] }),
    routeTree: root.addChildren([
      createRoute({ getParentRoute: () => root, path: '/', component: Hero }),
      createRoute({
        getParentRoute: () => root,
        path: '/playground',
        component: () => (
          <output aria-label='Playground draft'>
            {getPendingHomePrompt()}
          </output>
        ),
      }),
    ]),
  })
  render(
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
  return router
}

afterEach(() => setPendingHomePrompt(''))

describe('homepage Agent input', () => {
  it('shows connected vendors in the homepage marquee', async () => {
    renderHomeAgent()

    const marquee = await screen.findByRole('region', {
      name: 'Connected providers',
    })
    expect(within(marquee).getAllByText('Connected Vendor')).toHaveLength(2)
    expect(within(marquee).getAllByText('Connected Vendor')[0]).toBeVisible()
  })

  it('keeps blank prompts on the homepage when Enter is pressed', async () => {
    const user = userEvent.setup()
    const router = renderHomeAgent()
    const input = await screen.findByRole('textbox', { name: 'Ask anything' })

    await user.type(input, '   {Enter}')

    expect(router.state.location.pathname).toBe('/')
    expect(
      screen.getByRole('button', { name: 'Continue in Playground' })
    ).toBeDisabled()
  })

  it('opens Playground with the complete multiline draft when confirmed', async () => {
    const user = userEvent.setup()
    const router = renderHomeAgent()
    const input = await screen.findByRole('textbox', { name: 'Ask anything' })

    await user.type(input, 'Compare two APIs{Shift>}{Enter}{/Shift}Use a table')
    expect(input).toHaveValue('Compare two APIs\nUse a table')
    await user.keyboard('{Enter}')

    expect(
      await screen.findByRole('status', { name: 'Playground draft' })
    ).toHaveTextContent('Compare two APIs Use a table')
    expect(router.state.location.href).toBe('/playground')
  })

  it('disables entry when the administrator turns off Playground', async () => {
    renderHomeAgent(false)

    expect(
      await screen.findByRole('textbox', { name: 'Ask anything' })
    ).toBeDisabled()
    expect(screen.getByText('Playground is disabled')).toBeVisible()
  })
})
