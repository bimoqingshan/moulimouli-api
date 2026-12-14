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
  createRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'

import { GatewayIntro } from '../sections/gateway-intro'

async function renderGatewayIntro() {
  const queryClient = new QueryClient()
  const root = createRootRoute()
  const router = createRouter({
    history: createMemoryHistory({ initialEntries: ['/'] }),
    routeTree: root.addChildren([
      createRoute({
        getParentRoute: () => root,
        path: '/',
        component: GatewayIntro,
      }),
    ]),
  })
  render(
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
  return within(await screen.findByRole('tablist'))
}

describe('homepage multimodal conversation showcase', () => {
  it('uses themed surfaces for the mode tabs, messages and composer', async () => {
    await renderGatewayIntro()

    const tablist = screen.getByRole('tablist')
    expect(tablist).toHaveClass('bg-muted')
    expect(tablist.closest('.bg-card')).toHaveClass('text-card-foreground')
    expect(screen.getByText(/Review this launch video/)).toHaveClass(
      'bg-muted',
      'text-foreground'
    )
    expect(screen.getByText(/The video highlights/)).toHaveClass(
      'bg-muted',
      'text-foreground'
    )
    expect(
      screen.getByText('What should we build today?').closest('.bg-muted')
    ).toHaveClass('text-muted-foreground')
  })

  it('opens with a mixed media conversation', async () => {
    const tabs = await renderGatewayIntro()

    expect(tabs.getByRole('tab', { name: /Multimodal/ })).toHaveAttribute(
      'aria-selected',
      'true'
    )
    expect(
      screen.getByText(
        'Review this launch video and voice note, then compare them with the product photo.'
      )
    ).toBeVisible()
    expect(
      screen.getByText(
        'The video highlights the product design, while the voice note explains the launch timeline. Together, they present a consistent story.'
      )
    ).toBeVisible()
  })

  it('switches the conversation preview between media modes', async () => {
    const user = userEvent.setup()
    const tabs = await renderGatewayIntro()

    await user.click(tabs.getByRole('tab', { name: /Image/ }))
    expect(screen.getByText('Image input')).toBeVisible()
    expect(
      screen.getByText(
        'A street café in warm evening light, with people gathered at the outdoor tables.'
      )
    ).toBeVisible()

    await user.click(tabs.getByRole('tab', { name: /Video/ }))
    expect(screen.getByText('00:18')).toBeVisible()

    await user.click(tabs.getByRole('tab', { name: /Audio/ }))
    expect(screen.getByText('01:42')).toBeVisible()

    await user.click(tabs.getByRole('tab', { name: 'Text' }))
    expect(screen.getByText('Compare these models for coding')).toBeVisible()
  })
})
