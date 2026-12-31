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
import { act, render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'

import {
  getPendingHomePrompt,
  setPendingHomePrompt,
} from '@/features/playground/lib/storage/prompt-handoff'
import { STATUS_QUERY_KEY } from '@/lib/status-query'

import { Home } from '../..'
import * as homeApi from '../../api'
import { ConnectionExamples } from '../connection-examples'
import { Hero } from '../sections/hero'

function renderHomeAgent(
  enabled = true,
  component = ConnectionExamples,
  pricing = true,
  config: Record<string, unknown> = {},
  models: { model_name: string; route_root?: string }[] = [],
  vendors = [{ id: 7, name: 'Connected Vendor', icon: 'text:CV' }]
) {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false, staleTime: Infinity } },
  })
  queryClient.setQueryData(STATUS_QUERY_KEY, {
    HeaderNavModules: JSON.stringify({ pricing: { enabled: pricing } }),
    SidebarModulesAdmin: JSON.stringify({
      chat: { enabled, playground: enabled },
    }),
    ...config,
  })
  queryClient.setQueryData(['pricing'], {
    success: true,
    data: models.map((model) => ({ ...model, enable_groups: ['default'] })),
    vendors,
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

describe('gateway overview', () => {
  it('shares the hero row equally and stacks each icon above its label on narrow screens', async () => {
    renderHomeAgent(true, Hero)
    const actions = [
      await screen.findByRole('link', { name: 'Get API Key' }),
      screen.getByRole('link', { name: 'View Pricing' }),
      screen.getByRole('link', { name: 'Quick Integration' }),
    ]
    for (const action of actions) {
      expect(action).toHaveClass('flex-1', 'min-w-0', 'max-w-40', 'h-auto')
      expect(action).toHaveClass(
        'flex-col',
        'min-h-16',
        'sm:flex-row',
        'sm:min-h-12'
      )
      expect(action).toHaveClass('whitespace-normal', 'font-semibold')
      expect(action.querySelector('svg')).toHaveAttribute(
        'data-icon',
        'inline-start'
      )
    }
    expect(actions[0]).toHaveClass('gateway-action')
    for (const action of actions.slice(1)) {
      expect(action).toHaveClass('border-input', 'bg-card')
    }
  })

  it('keeps all six endpoint keys touch-sized and announces a changed path even without docs', async () => {
    const user = userEvent.setup()
    renderHomeAgent(true, Hero, true, { HeaderNavModules: { docs: false } })
    const ports = await screen.findByRole('group', { name: 'API endpoints' })
    const keys = within(ports).getAllByRole('button')
    expect(keys).toHaveLength(6)
    for (const key of keys) expect(key).toHaveClass('min-w-11')

    const address = screen.getByRole('status')
    await user.click(within(ports).getByRole('button', { name: 'Image' }))
    expect(address).toHaveTextContent('/v1/images/generations')
    expect(within(address).queryByRole('link')).toBeNull()
    expect(within(address).getByText('/v1/images/generations')).toHaveClass(
      'wrap-anywhere'
    )
  })

  it('lets visitors choose a protocol with the keyboard and follow its reference', async () => {
    const user = userEvent.setup()
    renderHomeAgent(true, Hero)
    const ports = within(
      await screen.findByRole('group', { name: 'API endpoints' })
    )
    const chat = ports.getByRole('button', { name: 'Chat' })
    expect(chat).toHaveAttribute('aria-pressed', 'true')
    expect(
      screen.getByRole('link', { name: /chat\/completions/ })
    ).toHaveAttribute('href', '/docs?operation=openai-chat')
    const video = ports.getByRole('button', { name: 'Video' })
    video.focus()
    await user.keyboard('{Enter}')
    expect(video).toHaveAttribute('aria-pressed', 'true')
    expect(chat).toHaveAttribute('aria-pressed', 'false')
    expect(screen.getByRole('link', { name: /videos/ })).toHaveAttribute(
      'href',
      '/docs?operation=openai-video'
    )
    for (const [name, path, id] of [
      ['Image', '/v1/images/generations', 'openai-image'],
      ['Audio', '/v1/audio/generations', 'audio'],
      ['Music', '/v1/music', 'music'],
      ['Responses API', '/v1/responses', 'openai-responses'],
    ]) {
      await user.click(ports.getByRole('button', { name }))
      expect(screen.getByText(path).closest('a')).toHaveAttribute(
        'href',
        `/docs?operation=${id}`
      )
    }
  })

  it('uses the configured external docs for shortcuts and the selected endpoint', async () => {
    renderHomeAgent(true, Hero, true, {
      docs_link: 'https://docs.example.org/start',
    })
    const quickStart = await screen.findByRole('link', {
      name: 'Quick Integration',
    })
    expect(quickStart).toHaveAttribute('href', 'https://docs.example.org/start')
    expect(quickStart).toHaveAttribute('rel', 'noopener noreferrer')
    expect(
      screen.getByRole('link', { name: /chat\/completions/ })
    ).toHaveAttribute('href', 'https://docs.example.org/start')
  })

  it('keeps disabled modules and restricted provider names out of public shortcuts', async () => {
    renderHomeAgent(true, Hero, false, {
      HeaderNavModules: { pricing: { enabled: false }, docs: false },
      SidebarModulesAdmin: JSON.stringify({ console: { token: false } }),
    })
    expect(
      await screen.findByRole('region', { name: 'Supported protocols' })
    ).toBeVisible()
    expect(screen.queryByText('Connected Vendor')).not.toBeInTheDocument()
    expect(screen.queryByText('View Pricing')).not.toBeInTheDocument()
    expect(screen.queryByText('Get API Key')).not.toBeInTheDocument()
    expect(screen.queryByText('Quick Integration')).not.toBeInTheDocument()
    expect(screen.getByText('/v1/chat/completions').closest('a')).toBeNull()
  })

  it('keeps the footer in sync with the configured docs and enabled modules', async () => {
    vi.spyOn(homeApi, 'getHomePageContent').mockResolvedValue({ success: true })
    renderHomeAgent(false, Home, false, {
      HeaderNavModules: { console: false, pricing: false, rankings: false },
      docs_link: 'https://docs.example.org/start',
    })
    const footer = within(await screen.findByRole('contentinfo'))
    expect(
      footer.queryByRole('link', { name: 'Get API Key' })
    ).not.toBeInTheDocument()
    expect(
      footer.queryByRole('link', { name: 'Model Square' })
    ).not.toBeInTheDocument()
    expect(
      footer.queryByRole('link', { name: 'Playground' })
    ).not.toBeInTheDocument()
    expect(
      footer.queryByRole('link', { name: 'Wallet' })
    ).not.toBeInTheDocument()
    for (const docs of footer.getAllByRole('link', { name: 'API Reference' })) {
      expect(docs).toHaveAttribute('href', 'https://docs.example.org/start')
    }
    expect(footer.getByRole('link', { name: 'New API' })).toHaveAttribute(
      'href',
      'https://github.com/QuantumNous/new-api'
    )
  })

  it('copies the SDK URL without repeating the API version', async () => {
    const user = userEvent.setup()
    const writeText = vi.spyOn(navigator.clipboard, 'writeText')
    renderHomeAgent(true, Hero, true, {
      server_address: 'https://gateway.example.org/team/v1/',
    })
    await user.click(
      await screen.findByRole('button', { name: 'Copy base URL' })
    )
    expect(writeText).toHaveBeenCalledWith(
      'https://gateway.example.org/team/v1'
    )
    expect(screen.getByRole('button', { name: 'Copied' })).toBeVisible()
  })

  it('scrolls enabled providers on the page background without borders', async () => {
    renderHomeAgent(true, Hero, true, {}, [
      { model_name: 'chat' },
      { model_name: 'chat-alt', route_root: 'chat' },
      { model_name: 'audio' },
    ])
    const providers = await screen.findByRole('region', {
      name: 'Connected providers',
    })
    expect(within(providers).getByText('Connected Vendor')).toBeVisible()
    expect(providers.closest('[class*="bg-card"]')).toBeNull()
    expect(providers.closest('.border-y, .border-t, .border-b')).toBeNull()
    expect(providers.firstElementChild).toHaveClass('overflow-x-auto')
    expect(
      screen.getByRole('link', { name: '2 models available' })
    ).toHaveAttribute('href', '/pricing')
  })

  it.each([false, true])(
    'loops overflowing providers only when motion is allowed (reduced motion: %s)',
    async (reduced) => {
      const matchMedia = window.matchMedia
      vi.stubGlobal('matchMedia', (query: string) => ({
        ...matchMedia(query),
        matches: query.includes('prefers-reduced-motion')
          ? reduced
          : matchMedia(query).matches,
      }))
      const observers = new Map<Element, () => void>()
      vi.stubGlobal(
        'ResizeObserver',
        class {
          constructor(private callback: () => void) {}
          observe(element: Element) {
            observers.set(element, this.callback)
          }
          disconnect() {}
        }
      )
      renderHomeAgent(
        true,
        Hero,
        true,
        {},
        [],
        [
          { id: 3, name: 'First Provider', icon: 'text:FP' },
          { id: 5, name: 'Black Forest Labs', icon: 'text:BF' },
        ]
      )
      const region = await screen.findByRole('region', {
        name: 'Connected providers',
      })
      const viewport = region.firstElementChild
      if (!viewport) throw new Error('Missing provider viewport')
      const strip = within(region)
      const list = strip.getByRole('list')
      Object.defineProperty(list, 'offsetWidth', { value: 540 })
      Object.defineProperty(viewport, 'clientWidth', {
        configurable: true,
        value: 320,
      })
      act(() => observers.get(list)?.())
      expect(viewport).toHaveAttribute('tabindex', '0')
      expect(strip.getAllByRole('listitem')).toHaveLength(2)
      expect(strip.getAllByText('Black Forest Labs')).toHaveLength(
        reduced ? 1 : 2
      )

      Object.defineProperty(viewport, 'clientWidth', { value: 540 })
      act(() => observers.get(viewport)?.())
      expect(viewport).not.toHaveAttribute('tabindex')
      expect(strip.getByText('First Provider')).toBeVisible()
      expect(strip.getByText('Black Forest Labs')).toBeVisible()
    }
  )

  it('hides key shortcuts when the console is disabled independently of its sidebar', async () => {
    renderHomeAgent(true, Hero, true, { HeaderNavModules: { console: false } })
    expect(await screen.findByText('Quick Integration')).toBeVisible()
    expect(screen.queryByText('Get API Key')).not.toBeInTheDocument()
  })

  it('puts the API shortcuts before the draft and FAQ in the default layout', async () => {
    vi.spyOn(homeApi, 'getHomePageContent').mockResolvedValue({ success: true })
    renderHomeAgent(true, Home)
    const input = await screen.findByRole('textbox', { name: 'Ask anything' })
    const main = within(screen.getByRole('main'))
    const title = main.getByRole('heading', { level: 1 })
    expect(title).toHaveTextContent('One API.')
    expect(title).toHaveTextContent('Many models')
    expect(
      main.getByText('Use one key for text, images, video, audio and music.')
    ).toBeVisible()
    const shortcut = main.getByRole('link', { name: 'Get API Key' })
    expect(shortcut).toHaveAttribute('href', '/keys')
    expect(shortcut).toAppearBefore(input)
    expect(
      main.getAllByRole('link', { name: 'View Pricing' })[0]
    ).toHaveAttribute('href', '/pricing')
    expect(
      main.getByRole('link', { name: 'Quick Integration' })
    ).toHaveAttribute('href', '/docs')
    expect(input).toAppearBefore(main.getByRole('heading', { name: 'FAQ' }))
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
  })

  it('keeps drafts editable after switching to a code example and back', async () => {
    const user = userEvent.setup()
    renderHomeAgent()
    const input = await screen.findByRole('textbox', { name: 'Ask anything' })
    await user.type(input, 'A private draft')
    await user.click(screen.getByRole('tab', { name: 'Python' }))
    expect(screen.getByRole('tabpanel', { name: 'Python' })).toHaveTextContent(
      'client.models.list()'
    )
    expect(screen.queryByRole('textbox')).not.toBeInTheDocument()
    await user.click(screen.getByRole('tab', { name: 'Playground' }))
    expect(screen.getByRole('textbox', { name: 'Ask anything' })).toHaveValue(
      'A private draft'
    )
  })

  it('defaults to a usable cURL example when Playground is disabled', async () => {
    renderHomeAgent(false)
    expect(await screen.findByRole('tab', { name: 'cURL' })).toHaveAttribute(
      'aria-selected',
      'true'
    )
    expect(
      screen.queryByRole('tab', { name: 'Playground' })
    ).not.toBeInTheDocument()
    expect(screen.queryByRole('textbox')).not.toBeInTheDocument()
  })
})
