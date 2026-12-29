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
import { cleanup, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { DEFAULT_LOGO } from '@/lib/constants'
import { STATUS_QUERY_KEY } from '@/lib/status-query'

import {
  MouliBrandLogo,
  MouliCompanion,
  MouliDynamicLogo,
  MouliLogoMark,
  MouliOrb,
} from '../index'

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

function mockReducedMotion(matches: boolean) {
  vi.spyOn(window, 'matchMedia').mockImplementation(
    (query: string) =>
      ({
        matches: matches && query === '(prefers-reduced-motion: reduce)',
        media: query,
        addEventListener: vi.fn(),
        removeEventListener: vi.fn(),
      }) as unknown as MediaQueryList
  )
}

function renderCompanion(inline = false) {
  const queryClient = new QueryClient()
  queryClient.setQueryData(STATUS_QUERY_KEY, {
    HeaderNavModules: JSON.stringify({ pricing: { enabled: true } }),
    SidebarModulesAdmin: JSON.stringify({
      chat: { enabled: true, playground: true },
    }),
  })
  const rootRoute = createRootRoute()
  const indexRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: '/',
    component: () => <MouliCompanion inline={inline} />,
  })
  const stubRoutes = ['/playground', '/pricing', '/docs', '/products'].map(
    (path) =>
      createRoute({
        getParentRoute: () => rootRoute,
        path,
        component: () => <div>{path}</div>,
      })
  )
  const router = createRouter({
    routeTree: rootRoute.addChildren([indexRoute, ...stubRoutes]),
    history: createMemoryHistory({ initialEntries: ['/'] }),
  })
  render(
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
}

describe('MouliMouli brand components', () => {
  it('renders MouliLogoMark as an accessible SVG silhouette', () => {
    render(<MouliLogoMark alt='MouliMouli Mark' />)
    expect(screen.getByRole('img', { name: 'MouliMouli Mark' })).toBeVisible()
  })

  it('uses MouliLogoMark for the default logo and img for custom logo URLs', () => {
    const { rerender } = render(<MouliBrandLogo src={DEFAULT_LOGO} />)
    expect(screen.getByRole('img', { name: 'MouliMouli' }).tagName).toBe('svg')

    rerender(
      <MouliBrandLogo src='https://example.com/custom.png' alt='Custom' />
    )
    const img = screen.getByRole('img', { name: 'Custom' })
    expect(img.tagName).toBe('IMG')
    expect(img).toHaveAttribute('src', 'https://example.com/custom.png')
  })

  it('renders MouliDynamicLogo in lockup and peeking variants and respects reduced motion', async () => {
    mockReducedMotion(true)
    const user = userEvent.setup()

    const { rerender } = render(
      <MouliDynamicLogo variant='lockup' brandName='MouliMouli' />
    )
    const lockupButton = screen.getByRole('button', { name: 'MouliMouli' })
    expect(lockupButton).toHaveAttribute('data-logo-variant', 'lockup')
    expect(screen.getByText('MouliMouli')).toBeVisible()

    await user.click(lockupButton)
    expect(lockupButton).toHaveAttribute('data-logo-phase', 'wordmark')

    rerender(<MouliDynamicLogo variant='peeking' ariaLabel='Mascot' />)
    const peekingButton = screen.getByRole('button', { name: 'Mascot' })
    expect(peekingButton).toHaveAttribute('data-logo-variant', 'peeking')
  })

  it('applies idle, work, and done states on MouliOrb', () => {
    const { rerender, container } = render(<MouliOrb size={40} state='idle' />)
    expect(container.querySelector('[data-slot="mouli-orb"]')).toHaveAttribute(
      'data-state',
      'idle'
    )

    rerender(<MouliOrb size={40} state='work' />)
    expect(container.querySelector('[data-slot="mouli-orb"]')).toHaveAttribute(
      'data-state',
      'work'
    )

    rerender(<MouliOrb size={40} state='done' />)
    expect(container.querySelector('[data-slot="mouli-orb"]')).toHaveAttribute(
      'data-state',
      'done'
    )
  })

  it('keeps the home link in the mobile toolbox and returns focus on Escape', async () => {
    const user = userEvent.setup()
    renderCompanion(true)
    const toggle = await screen.findByRole('button', { name: 'Quick Toolbox' })
    toggle.focus()
    await user.keyboard('{Enter}')
    expect(
      await screen.findByRole('link', { name: 'Go to home' })
    ).toHaveAttribute('href', '/')
    await user.keyboard('{Escape}')
    expect(toggle).toHaveFocus()
  })

  it('toggles MouliCompanion quick toolbox popover and closes on Escape', async () => {
    const user = userEvent.setup()
    renderCompanion()

    const toggle = await screen.findByRole('button', { name: 'Quick Toolbox' })
    expect(toggle).toHaveAttribute('aria-expanded', 'false')

    await user.click(toggle)
    expect(toggle).toHaveAttribute('aria-expanded', 'true')
    expect(screen.getByRole('dialog', { name: 'Quick Toolbox' })).toBeVisible()
    expect(screen.getByRole('link', { name: 'Model Square' })).toHaveAttribute(
      'href',
      '/pricing'
    )

    await user.keyboard('{Escape}')
    expect(toggle).toHaveAttribute('aria-expanded', 'false')
    expect(
      screen.queryByRole('dialog', { name: 'Quick Toolbox' })
    ).not.toBeInTheDocument()
  })
})
