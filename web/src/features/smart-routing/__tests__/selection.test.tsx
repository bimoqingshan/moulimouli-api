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
import { cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it, vi } from 'vitest'

import { apiKeySchema } from '@/features/keys/types'
import { api } from '@/lib/api'

import { RoutingEditor } from '../RoutingEditor'

const token = apiKeySchema.parse({
  id: 23,
  name: 'demo',
  key: '',
  group: 'default',
  status: 1,
  remain_quota: 33,
  used_quota: 0,
  unlimited_quota: false,
  expired_time: -1,
  created_time: 1,
  accessed_time: 1,
  model_limits_enabled: false,
})
const pricing = {
  models: [
    {
      id: 1,
      key: 'alpha',
      model_name: 'alpha',
      quota_type: 0,
      completion_ratio: 1,
      model_ratio: 1,
      enable_groups: ['default', 'vip'],
      group_ratio: { default: 1, vip: 2 },
      vendor_name: undefined,
      vendor_icon: undefined,
      vendor_description: undefined,
    },
  ],
  vendors: [],
  groupRatio: { default: 1, vip: 2 },
  usableGroup: { auto: { desc: 'Auto', ratio: 1 } },
  autoGroups: ['default'],
  modelOrder: undefined,
  endpointMap: {},
  priceRate: 1,
  usdExchangeRate: 1,
  isLoading: false,
  error: null,
  refetch: vi.fn(),
}
afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})
it('saves only routing fields and shows a model-specific order for the selected key', async () => {
  const user = userEvent.setup()
  const put = vi
    .spyOn(api, 'put')
    .mockResolvedValue({ data: { success: true, data: token } })
  const client = new QueryClient()
  const view = (current: typeof token) => (
    <QueryClientProvider client={client}>
      <RoutingEditor
        key={current.id}
        token={current}
        config={{ groups: ['default'], max_count: 3 }}
        pricing={pricing}
      />
    </QueryClientProvider>
  )
  const page = render(
    view({
      ...token,
      group: 'auto',
      routing: { strategy: 'cost', models: { alpha: ['vip'] } },
    })
  )
  const row = screen.getByRole('button', { name: /alpha/ })
  expect(row.textContent).toContain('vip')
  await user.click(row)
  expect(row.getAttribute('aria-expanded')).toBe('true')
  await user.click(screen.getByRole('button', { name: 'Save changes' }))
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith('/api/token/', {
      id: 23,
      cross_group_retry: false,
      routing: { strategy: 'cost', groups: [], models: { alpha: ['vip'] } },
    })
  )
  page.rerender(view({ ...token, id: 24 }))
  expect(
    screen.getByRole('button', { name: /alpha/ }).getAttribute('aria-expanded')
  ).toBe('false')
  expect(
    screen
      .getByRole('button', { name: 'All authorized groups' })
      .getAttribute('aria-pressed')
  ).toBe('true')
})

it.each([
  ['Smart balance', 'balanced', /60%/],
  ['Price first', 'cost', /current multiplier/],
  ['Stability first', 'stability', /highest 7-day/],
  ['Speed first', 'speed', /lowest 7-day/],
] as const)(
  'selecting %s shows its rule and saves the strategy',
  async (label, strategy, rule) => {
    const user = userEvent.setup()
    const saved = apiKeySchema.parse({
      ...token,
      group: 'auto',
      routing: { strategy },
    })
    const put = vi
      .spyOn(api, 'put')
      .mockResolvedValue({ data: { success: true, data: saved } })
    const client = new QueryClient()
    const view = (current: typeof token) => (
      <QueryClientProvider client={client}>
        <RoutingEditor
          token={current}
          config={{ groups: ['default'], max_count: 3 }}
          pricing={pricing}
        />
      </QueryClientProvider>
    )
    const page = render(view(token))
    const button = screen.getByRole('button', { name: label })
    button.focus()
    await user.keyboard('{Enter}')
    expect(button.getAttribute('aria-pressed')).toBe('true')
    expect(screen.getByText(rule)).toBeTruthy()
    expect(
      screen
        .getByRole('button', { name: 'All authorized groups' })
        .getAttribute('aria-pressed')
    ).toBe('false')
    await user.click(screen.getByRole('button', { name: 'Save changes' }))
    await waitFor(() =>
      expect(put).toHaveBeenCalledWith('/api/token/', {
        id: 23,
        cross_group_retry: true,
        routing: { strategy, groups: [], models: {} },
      })
    )
    page.unmount()
    render(view(saved))
    expect(
      screen.getByRole('button', { name: label }).getAttribute('aria-pressed')
    ).toBe('true')
  }
)

it('keeps the controls usable when the preset row wraps and key names are long', () => {
  const name = 'team-'.repeat(50)
  render(
    <QueryClientProvider client={new QueryClient()}>
      <RoutingEditor
        token={{ ...token, name }}
        pricing={pricing}
        config={{ groups: ['default'], max_count: 3 }}
      />
    </QueryClientProvider>
  )
  expect(
    screen
      .getByLabelText('Default scheduling strategy')
      .classList.contains('flex-wrap')
  ).toBe(true)
  expect(
    screen
      .getByText((text) => text.startsWith(name))
      .classList.contains('truncate')
  ).toBe(true)
  expect(
    screen
      .getByRole('button', { name: 'Save changes' })
      .hasAttribute('disabled')
  ).toBe(false)
})
