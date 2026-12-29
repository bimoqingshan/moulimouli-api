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
import {
  act,
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'
import { STATUS_QUERY_KEY } from '@/lib/status-query'
import { useAuthStore } from '@/stores/auth-store'
import { useSystemConfigStore } from '@/stores/system-config-store'

import { OverviewDashboard } from '../overview-dashboard'

const storageKey = 'dashboard_overview_setup_guide_expanded'
let client: QueryClient
let keyLookupError: Error | null
let usageUnavailable: boolean

beforeEach(() => {
  window.localStorage.clear()
  useSystemConfigStore.setState(useSystemConfigStore.getInitialState(), true)
  useAuthStore.getState().auth.setUser({
    id: 1,
    username: 'dashboard-user',
    role: 1,
    quota: 1000000,
    used_quota: 1000,
    request_count: 1,
  })
  client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  keyLookupError = null
  usageUnavailable = false
  vi.spyOn(api, 'get').mockImplementation(async (url) => {
    switch (url) {
      case '/api/token/?p=1&size=10':
        if (keyLookupError) throw keyLookupError
        return {
          data: {
            success: true,
            data: {
              items: [{ id: 1, name: 'App key', key: 'masked', status: 1 }],
            },
          },
        }
      case '/api/status':
        return {
          data: {
            data: {
              api_info_enabled: false,
              announcements_enabled: false,
              faq_enabled: false,
              uptime_kuma_enabled: false,
            },
          },
        }
      case '/api/user/models':
        return { data: { success: true, data: ['gpt-4o-mini'] } }
      case '/api/data/self':
        if (usageUnavailable) return { data: { success: false } }
        return { data: { success: true, data: [] } }
      default:
        throw new Error(`Unexpected dashboard request: ${url}`)
    }
  })
})

afterEach(() => {
  cleanup()
  client.clear()
  useAuthStore.setState(useAuthStore.getInitialState(), true)
  useSystemConfigStore.setState(useSystemConfigStore.getInitialState(), true)
  window.localStorage.clear()
})

async function renderOverview() {
  const router = createRouter({
    routeTree: createRootRoute({ component: OverviewDashboard }),
    history: createMemoryHistory({ initialEntries: ['/'] }),
  })
  await router.load()
  return render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
}

describe('overview setup guide', () => {
  it('shows usage first and keeps shortcuts accessible after setup', async () => {
    await renderOverview()

    const toggle = await screen.findByRole('button', { name: 'Setup guide' })
    expect(toggle).toHaveAttribute('aria-expanded', 'false')
    expect(
      screen.getAllByRole('heading').map((heading) => heading.textContent)
    ).toEqual(['Overview', 'Usage at a glance'])
    expect(screen.queryByText('Setup guide complete')).not.toBeInTheDocument()
    expect(screen.queryByText('Setup progress: 3/3')).not.toBeInTheDocument()
    const overview = within(
      screen.getByRole('region', { name: 'Usage at a glance' })
    )
    const credit = within(
      overview.getByRole('group', { name: 'Credit remaining' })
    )
    expect(credit.getByRole('link', { name: 'Wallet' })).toHaveAttribute(
      'href',
      '/wallet'
    )
    expect(credit.getByAltText('')).toBeInTheDocument()
    expect(overview.queryByRole('img')).not.toBeInTheDocument()
    const actions = within(
      screen.getByRole('navigation', { name: 'Recommended actions' })
    )
    expect(actions.getByRole('link', { name: 'API Keys' })).toHaveAttribute(
      'href',
      '/keys'
    )
    expect(actions.getByRole('link', { name: 'Playground' })).toHaveAttribute(
      'href',
      '/playground'
    )
    expect(actions.getByRole('link', { name: 'Usage Logs' })).toHaveAttribute(
      'href',
      '/usage-logs'
    )
    expect(actions.getByRole('link', { name: 'Pricing' })).toHaveAttribute(
      'href',
      '/pricing'
    )
    expect(
      actions.queryByRole('link', { name: 'Channels' })
    ).not.toBeInTheDocument()
    const panel = document.querySelector(
      `[id="${toggle.getAttribute('aria-controls')}"]`
    )
    expect(panel).toBeInTheDocument()
    expect(panel).not.toBeVisible()
  })

  it('respects the wallet, pricing and logs visibility settings for shortcuts', async () => {
    client.setQueryData(STATUS_QUERY_KEY, {
      HeaderNavModules: JSON.stringify({ pricing: false }),
      SidebarModulesAdmin: JSON.stringify({
        personal: { topup: false },
        console: { log: false },
      }),
      api_info_enabled: false,
      announcements_enabled: false,
      faq_enabled: false,
      uptime_kuma_enabled: false,
    })
    await renderOverview()
    const actions = within(
      await screen.findByRole('navigation', { name: 'Recommended actions' })
    )
    expect(actions.getByRole('link', { name: 'API Keys' })).toBeVisible()
    expect(
      actions.queryByRole('link', { name: 'Usage Logs' })
    ).not.toBeInTheDocument()
    expect(
      actions.queryByRole('link', { name: 'Pricing' })
    ).not.toBeInTheDocument()
    expect(screen.queryByText('Wallet')).not.toBeInTheDocument()
  })

  it('retries unavailable usage without presenting it as a healthy zero-spend day', async () => {
    const user = userEvent.setup()
    usageUnavailable = true
    await renderOverview()
    const retry = await screen.findByRole('button', { name: 'Retry' })
    expect(screen.getByText('Failed to load')).toBeVisible()
    expect(screen.queryByText('No recent usage')).not.toBeInTheDocument()
    expect(screen.queryByText('Healthy')).not.toBeInTheDocument()
    expect(screen.getByText('Historical Usage')).toBeVisible()
    usageUnavailable = false
    await user.click(retry)
    expect(await screen.findByText('No recent usage')).toBeVisible()
    expect(screen.getByText('Healthy')).toBeVisible()
    expect(screen.queryByText('Failed to load')).not.toBeInTheDocument()
  })

  it('toggles the completed guide with the keyboard and restores focus after hiding it', async () => {
    const user = userEvent.setup()
    await renderOverview()
    const toggle = await screen.findByRole('button', { name: 'Setup guide' })

    await user.tab()
    expect(toggle).toHaveFocus()
    await user.keyboard('{Enter}')
    expect(toggle).toHaveAttribute('aria-expanded', 'true')
    expect(
      document.querySelector(`[id="${toggle.getAttribute('aria-controls')}"]`)
    ).toBeVisible()
    expect(
      screen.getByRole('heading', {
        name: 'Build on your API gateway in minutes',
      })
    ).toBeVisible()
    await waitFor(() =>
      expect(screen.getByRole('link', { name: /^API Keys/ })).toHaveAttribute(
        'href',
        '/keys'
      )
    )

    await user.keyboard(' ')
    expect(toggle).toHaveAttribute('aria-expanded', 'false')
    expect(toggle).toHaveFocus()
    await user.click(toggle)
    await user.click(screen.getByRole('button', { name: 'Hide setup guide' }))
    expect(toggle).toHaveAttribute('aria-expanded', 'false')
    expect(toggle).toHaveFocus()
  })

  it('restores the completed guide preference after remounting', async () => {
    const user = userEvent.setup()
    const first = await renderOverview()
    await user.click(await screen.findByRole('button', { name: 'Setup guide' }))
    first.unmount()

    const second = await renderOverview()
    expect(
      await screen.findByRole('button', { name: 'Setup guide' })
    ).toHaveAttribute('aria-expanded', 'true')
    await user.click(screen.getByRole('button', { name: 'Hide setup guide' }))
    second.unmount()

    await renderOverview()
    expect(
      await screen.findByRole('button', { name: 'Setup guide' })
    ).toHaveAttribute('aria-expanded', 'false')
    expect(screen.queryByText('Setup guide complete')).not.toBeInTheDocument()
  })

  it('keeps the compact setup toggle when an incomplete guide is collapsed', async () => {
    const user = userEvent.setup()
    useAuthStore
      .getState()
      .auth.setUser({ id: 1, username: 'new-user', role: 1 })
    await renderOverview()

    const progress = await screen.findByRole('progressbar', {
      name: 'Setup guide',
    })
    expect(progress).toHaveAttribute('aria-valuenow', '1')
    expect(progress).toHaveAttribute('aria-valuemax', '3')
    expect(screen.getByRole('link', { current: 'step' })).toHaveAttribute(
      'href',
      '/wallet'
    )
    await user.click(
      await screen.findByRole('button', { name: 'Hide setup guide' })
    )
    expect(
      screen.queryByRole('progressbar', { name: 'Setup guide' })
    ).not.toBeInTheDocument()
    expect(screen.queryByText('Setup progress: 1/3')).not.toBeInTheDocument()
    expect(
      screen.queryByRole('heading', { name: 'Setup guide' })
    ).not.toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'API Keys' })).toBeVisible()
    const toggle = screen.getByRole('button', { name: 'Setup guide' })
    expect(toggle).toHaveAttribute('aria-expanded', 'false')
    expect(toggle).toHaveAccessibleDescription('Setup progress: 1/3')
    await user.click(toggle)
    expect(
      screen.getByRole('button', { name: 'Hide setup guide' })
    ).toBeVisible()
  })

  it('clears the compact toggle progress when the remaining setup step completes', async () => {
    useAuthStore.getState().auth.setUser({
      id: 1,
      username: 'dashboard-user',
      role: 1,
      quota: 1000000,
    })
    window.localStorage.setItem(storageKey, 'collapsed')
    await renderOverview()
    const toggle = await screen.findByRole('button', { name: 'Setup guide' })
    expect(toggle).toHaveAccessibleDescription('Setup progress: 2/3')

    act(() => {
      useAuthStore.getState().auth.setUser({
        id: 1,
        username: 'dashboard-user',
        role: 1,
        quota: 1000000,
        request_count: 1,
      })
    })
    expect(
      await screen.findByRole('button', { name: 'Setup guide' })
    ).toHaveAttribute('aria-expanded', 'false')
    expect(toggle).not.toHaveAccessibleDescription()
  })

  it('does not show a completed setup entry when the key lookup fails', async () => {
    keyLookupError = new Error('Key lookup unavailable')
    await renderOverview()

    expect(
      await screen.findByRole('button', { name: 'Hide setup guide' })
    ).toBeVisible()
    expect(
      screen.getByRole('button', { name: 'Setup guide' })
    ).toHaveAccessibleDescription('Setup progress: 2/3')
    expect(
      screen.getByRole('progressbar', { name: 'Setup guide' })
    ).toHaveAttribute('aria-valuenow', '2')
  })
})
