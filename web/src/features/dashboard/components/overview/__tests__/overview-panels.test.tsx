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
import { cleanup, render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import {
  afterAll,
  afterEach,
  beforeAll,
  beforeEach,
  describe,
  expect,
  it,
  vi,
} from 'vitest'

import { api } from '@/lib/api'
import { STATUS_QUERY_KEY } from '@/lib/status-query'

import { AnnouncementsPanel } from '../announcements-panel'
import { ApiInfoItemComponent } from '../api-info-item'
import { PerformanceHealthPanel } from '../performance-health-panel'
import { UptimePanel } from '../uptime-panel'

let client: QueryClient
const missingAnimations =
  typeof HTMLElement.prototype.getAnimations !== 'function'

beforeAll(() => {
  if (missingAnimations) {
    Object.defineProperty(HTMLElement.prototype, 'getAnimations', {
      configurable: true,
      value: () => [],
    })
  }
})

afterAll(() => {
  if (missingAnimations) {
    Reflect.deleteProperty(HTMLElement.prototype, 'getAnimations')
  }
})

beforeEach(() => {
  client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
})

afterEach(() => {
  cleanup()
  client.clear()
})

describe('overview panels', () => {
  it('labels route actions and blocks repeated checks while latency testing is in progress', async () => {
    const user = userEvent.setup()
    const item = {
      route: 'Main',
      description: 'Public route',
      url: 'https://api.example.com/v1',
      color: 'green',
    }
    const onTest = vi.fn()
    const status = { testing: false, error: false, latency: null }
    const { rerender } = render(
      <ApiInfoItemComponent item={item} status={status} onTest={onTest} />
    )
    expect(screen.getByRole('button', { name: 'Copy URL' })).toBeVisible()
    expect(
      screen.getByRole('button', { name: 'External Speed Test' })
    ).toBeVisible()
    expect(
      screen.getByRole('button', { name: 'Open in New Tab' })
    ).toHaveAttribute('href', item.url)
    await user.click(screen.getByRole('button', { name: 'Test Latency' }))
    expect(onTest).toHaveBeenCalledWith(item.url)
    rerender(
      <ApiInfoItemComponent
        item={item}
        status={{ ...status, testing: true }}
        onTest={onTest}
      />
    )
    expect(screen.getByRole('button', { name: 'Test Latency' })).toBeDisabled()
    expect(screen.getByRole('status')).toHaveTextContent('Testing...')
  })

  it('distinguishes missing performance data from a failed request', async () => {
    const user = userEvent.setup()
    vi.spyOn(api, 'get')
      .mockResolvedValueOnce({ data: { success: false } })
      .mockResolvedValueOnce({ data: { success: true, data: { models: [] } } })
    render(
      <QueryClientProvider client={client}>
        <PerformanceHealthPanel />
      </QueryClientProvider>
    )
    expect(await screen.findByRole('alert')).toHaveTextContent('Failed to load')
    await user.click(screen.getByRole('button', { name: 'Refresh' }))
    expect(
      await screen.findByText('No performance data available')
    ).toBeVisible()
    expect(screen.queryByText('Failed to load')).not.toBeInTheDocument()
  })

  it('opens the announcement by keyboard and omits invalid publication dates', async () => {
    const user = userEvent.setup()
    client.setQueryData(STATUS_QUERY_KEY, {
      announcements: [
        {
          id: 1,
          content: '**Maintenance window**',
          extra: 'Routes stay available',
          publishDate: 'unknown',
        },
      ],
    })
    render(
      <QueryClientProvider client={client}>
        <AnnouncementsPanel />
      </QueryClientProvider>
    )
    const notice = screen.getByRole('button', { name: /Maintenance window/ })
    expect(notice).toHaveAttribute('aria-haspopup', 'dialog')
    expect(screen.queryByText(/Invalid Date/)).not.toBeInTheDocument()
    notice.focus()
    await user.keyboard('{Enter}')
    const dialog = await screen.findByRole('dialog')
    expect(
      await within(dialog).findByText('Routes stay available')
    ).toBeVisible()
    expect(within(dialog).queryByText(/Invalid Date/)).not.toBeInTheDocument()
    await user.keyboard('{Escape}')
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  })

  it('can refresh an empty or failed monitor panel and distinguishes missing from zero uptime', async () => {
    const user = userEvent.setup()
    vi.spyOn(api, 'get')
      .mockResolvedValueOnce({ data: { success: true, data: [] } })
      .mockResolvedValueOnce({ data: { success: false } })
      .mockResolvedValueOnce({
        data: {
          success: true,
          data: [
            {
              categoryName: 'API',
              monitors: [
                {
                  name: 'Route A',
                  group: 'Route-B',
                  status: 1,
                  uptime: 0.9999,
                },
                { name: 'Route B', status: 0, uptime: 0 },
                { name: 'Route C', status: 2 },
              ],
            },
            { categoryName: 'Backup', monitors: [] },
          ],
        },
      })
    render(
      <QueryClientProvider client={client}>
        <UptimePanel />
      </QueryClientProvider>
    )
    expect(
      await screen.findByText('No uptime monitoring configured')
    ).toBeVisible()
    await user.click(screen.getByRole('button', { name: 'Refresh' }))
    expect(await screen.findByText('Failed to load')).toBeVisible()
    expect(
      screen.queryByText('No uptime monitoring configured')
    ).not.toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Refresh' }))
    expect(await screen.findByText('99.99%')).toBeVisible()
    expect(screen.queryByText(/Route-B/)).not.toBeInTheDocument()
    expect(screen.getByText('0.00%')).toBeVisible()
    expect(screen.getByText('—')).toBeVisible()
    expect(screen.getByText('No data available')).toBeVisible()
  })
})
