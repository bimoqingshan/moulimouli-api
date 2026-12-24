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
import { fireEvent, render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'

import {
  getPendingHomePrompt,
  setPendingHomePrompt,
} from '@/features/playground/lib/storage/prompt-handoff'
import { STATUS_QUERY_KEY } from '@/lib/status-query'

import { Home } from '../..'
import * as homeApi from '../../api'
import { NetworkTopology } from '../network-topology'
import { Hero } from '../sections/hero'

function renderHomeAgent(enabled = true, component = Hero, pricing = true) {
  const queryClient = new QueryClient()
  queryClient.setQueryData(STATUS_QUERY_KEY, {
    HeaderNavModules: JSON.stringify({ pricing: { enabled: pricing } }),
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
      createRoute({ getParentRoute: () => root, path: '/', component }),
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

afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
  setPendingHomePrompt('')
})

describe('homepage background', () => {
  it('anchors the catalog vendor and model to routes above and below the fold', () => {
    const client = new QueryClient()
    client.setQueryData(STATUS_QUERY_KEY, { price: 1 })
    client.setQueryData(['pricing'], {
      data: [{ model_name: 'example-model', vendor_id: 7 }],
      vendors: [{ id: 7, name: 'Example Vendor' }],
    })
    vi.stubGlobal(
      'ResizeObserver',
      class {
        notify: ResizeObserverCallback
        constructor(notify: ResizeObserverCallback) {
          this.notify = notify
        }
        observe(target: Element) {
          this.notify(
            [
              {
                target,
                contentRect: new DOMRect(0, 0, 1200, 2600),
              } as ResizeObserverEntry,
            ],
            this
          )
        }
        unobserve() {}
        disconnect() {}
      }
    )
    const { container } = render(
      <QueryClientProvider client={client}>
        <NetworkTopology />
      </QueryClientProvider>
    )
    const routes = container.querySelectorAll('.home-topology__cluster')
    expect(routes.length).toBeGreaterThan(1)
    for (const route of [routes.item(0), routes.item(routes.length - 1)]) {
      expect(route).toHaveTextContent('Example Vendor')
      expect(route).toHaveTextContent('example-model')
      expect(route.querySelector('polyline')).toBeInTheDocument()
    }
  })

  it('tracks the mouse over the content and fades the highlight on exit', () => {
    render(
      <QueryClientProvider
        client={
          new QueryClient({ defaultOptions: { queries: { enabled: false } } })
        }
      >
        <main>
          <NetworkTopology />
        </main>
      </QueryClientProvider>
    )
    const main = screen.getByRole('main')
    fireEvent.mouseMove(main, { clientX: 120, clientY: 80 })
    const highlight = main.querySelector('.home-topology__cursor')
    expect(highlight).toHaveAttribute('transform', 'translate(120 80)')
    expect(highlight).toHaveClass('opacity-100')
    fireEvent.mouseLeave(main)
    expect(highlight).toHaveClass('opacity-0')
  })

  it('covers the default homepage through the final call to action', async () => {
    vi.spyOn(homeApi, 'getHomePageContent').mockResolvedValue({ success: true })
    renderHomeAgent(true, Home)

    const prompt = await screen.findByRole('textbox', { name: 'Ask anything' })
    const main = screen.getByRole('main')
    expect(main).toContainElement(prompt)
    expect(main).toContainElement(
      screen.getByRole('heading', { name: /Ready to simplify/ })
    )
    const background = main.querySelector(':scope > .home-topology__canvas')
    expect(background).toHaveAttribute('aria-hidden', 'true')
    expect(background).toHaveClass('absolute', 'inset-0', 'pointer-events-none')
  })
})

describe('homepage Agent input', () => {
  it('fills an editable draft by keyboard and keeps it on the homepage', async () => {
    const user = userEvent.setup()
    const router = renderHomeAgent()
    const example = await screen.findByRole('button', { name: 'Write code' })
    example.focus()
    await user.keyboard('{Enter}')
    const input = screen.getByRole('textbox', { name: 'Ask anything' })
    expect(input).toHaveFocus()
    expect(input).toHaveDisplayValue(/Python/)
    expect(router.state.location.pathname).toBe('/')
    expect(screen.queryByText('Translate')).not.toBeInTheDocument()
    await user.clear(input)
    expect(screen.getByRole('button', { name: 'Make a plan' })).toBeVisible()
    expect(screen.getByText('View Pricing')).toHaveAttribute('href', '/pricing')
  })

  it('shows connected vendors in the homepage marquee', async () => {
    renderHomeAgent()

    const marquee = await screen.findByRole('region', {
      name: 'Connected providers',
    })
    expect(within(marquee).getAllByText('Connected Vendor')).toHaveLength(2)
    expect(within(marquee).getAllByText('Connected Vendor')[0]).toBeVisible()
  })

  it('uses the global primary color for the API key shortcut', async () => {
    renderHomeAgent()

    const shortcut = await screen.findByText('Get API Key')
    expect(shortcut).toHaveClass('bg-primary', 'text-primary-foreground')
    expect(shortcut.className).not.toContain('[--primary:')
  })

  it('layers both API shortcuts above the prompt shadow', async () => {
    renderHomeAgent()

    const docs = await screen.findByRole('link', { name: 'Quick Integration' })
    expect(docs).toHaveAttribute('href', '/docs')
    expect(docs).toHaveClass('border', 'border-border')
    expect(docs).not.toHaveClass('border-transparent')
    const actions = docs.parentElement
    expect(actions).toContainElement(screen.getByText('Get API Key'))
    expect(actions).toHaveClass('relative', 'z-10')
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

  it('keeps symmetric horizontal padding on hero pills with leading icons', async () => {
    renderHomeAgent()

    const writeCode = await screen.findByRole('button', { name: 'Write code' })
    for (const name of ['Write code', 'Translate', 'Make a plan']) {
      const pill =
        name === 'Write code' ? writeCode : screen.getByRole('button', { name })
      expect(pill).toHaveClass('px-3.5', 'has-data-[icon=inline-start]:pl-3.5')
      expect(pill).not.toHaveClass('has-data-[icon=inline-start]:pl-1.5')
    }

    for (const name of ['Get API Key', 'View Pricing', 'Quick Integration']) {
      const action = screen.getByText(name)
      expect(action).toHaveClass('px-6', 'has-data-[icon=inline-start]:pl-6')
      expect(action).not.toHaveClass('has-data-[icon=inline-start]:pl-2')
    }
  })

  it('disables entry when the administrator turns off Playground', async () => {
    renderHomeAgent(false, Hero, false)

    expect(
      await screen.findByRole('textbox', { name: 'Ask anything' })
    ).toBeDisabled()
    expect(screen.queryByText('View Pricing')).not.toBeInTheDocument()
    expect(screen.queryByText('Write code')).not.toBeInTheDocument()
    expect(screen.getByText('Playground is disabled')).toBeVisible()
  })
})
