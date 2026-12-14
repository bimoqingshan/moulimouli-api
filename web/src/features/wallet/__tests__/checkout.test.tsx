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
import { act, fireEvent, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'
import { STATUS_QUERY_KEY } from '@/lib/status-query'

import { Wallet } from '..'

const info = {
  enable_online_topup: true,
  min_topup: 10,
  amount_options: [10, 20],
  pay_methods: [{ type: 'alipay', name: 'Alipay' }],
}

function renderWallet(fail?: string) {
  vi.spyOn(window, 'scrollTo').mockImplementation(() => {})
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  client.setQueryData(STATUS_QUERY_KEY, { price: 1 })
  vi.spyOn(api, 'get').mockImplementation(async (url) => {
    if (url === fail) {
      fail = undefined
      return { data: { success: false, message: 'Temporarily unavailable' } }
    }
    const responses: Record<string, unknown> = {
      '/api/user/topup/info': info,
      '/api/user/self': { quota: 500000, request_count: 0 },
      '/api/user/aff': 'invite',
      '/api/subscription/plans': [],
      '/api/subscription/self': {},
    }
    return { data: { success: true, data: responses[url] } }
  })
  const post = vi
    .spyOn(api, 'post')
    .mockResolvedValue({ data: { success: true, data: '9.98' } })
  const router = createRouter({
    history: createMemoryHistory({ initialEntries: ['/'] }),
    routeTree: createRootRoute({ component: () => <Wallet /> }),
  })
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
  return post
}

afterEach(() => {
  vi.restoreAllMocks()
})

it('keeps the newest quote when a previous amount responds late', async () => {
  const post = renderWallet()
  const input = await screen.findByRole('spinbutton')
  await screen.findByText('9.98')
  let resolvePrevious!: (value: {
    data: { success: boolean; data: string }
  }) => void
  const previous = new Promise<{ data: { success: boolean; data: string } }>(
    (resolve) => {
      resolvePrevious = resolve
    }
  )
  post
    .mockReturnValueOnce(previous)
    .mockResolvedValueOnce({ data: { success: true, data: '37.58' } })
  fireEvent.change(input, { target: { value: '30' } })
  fireEvent.change(input, { target: { value: '40' } })
  await screen.findByText('37.58')
  await act(async () =>
    resolvePrevious({ data: { success: true, data: '29.88' } })
  )
  expect(screen.getByText('37.58')).toBeVisible()
})

it('keeps confirmation closed after a failed quote and lets the user select the method again', async () => {
  const user = userEvent.setup()
  const post = renderWallet()
  await screen.findByText('9.98')
  post.mockResolvedValueOnce({
    data: { success: false, message: 'Quote unavailable' },
  })
  const method = screen.getByRole('button', { name: 'Alipay' })
  await user.click(method)
  expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
  expect(await screen.findByText('Quote unavailable')).toBeVisible()
  await user.click(method)
  expect(await screen.findByRole('alertdialog')).toHaveTextContent('9.98')
})

it('lets the user reload the balance instead of showing zero after a failed lookup', async () => {
  const user = userEvent.setup()
  renderWallet('/api/user/self')
  await screen.findByText('9.98')
  expect(screen.queryByText('Current Balance')).not.toBeInTheDocument()
  await user.click(screen.getByRole('button', { name: 'Retry' }))
  expect(await screen.findByText('Current Balance')).toBeVisible()
})

it('keeps order history accessible when payment settings fail to load', async () => {
  const user = userEvent.setup()
  renderWallet('/api/user/topup/info')
  expect(
    await screen.findByRole('button', { name: 'Order History' })
  ).toBeVisible()
  await user.click(screen.getByRole('button', { name: 'Retry' }))
  await screen.findByText('9.98')
  expect(screen.getByRole('spinbutton')).toHaveValue(10)
})

it('marks the amount selected and blocks payment for a fractional or cleared input', async () => {
  const user = userEvent.setup()
  renderWallet()
  await screen.findByText('9.98')
  const input = screen.getByRole('spinbutton')
  const preset = screen.getByRole('button', { name: /^20 / })
  await user.click(preset)
  expect(preset).toHaveAttribute('aria-pressed', 'true')
  expect(input).toHaveValue(20)
  fireEvent.change(input, { target: { value: '20.5' } })
  expect(input).toHaveAttribute('aria-invalid', 'true')
  expect(screen.getByRole('button', { name: /^Alipay/ })).toBeDisabled()
  await user.clear(input)
  expect(screen.queryByText('9.98')).not.toBeInTheDocument()
})

it('offers a next step after redemption even when the subsequent balance refresh fails', async () => {
  const user = userEvent.setup()
  const post = renderWallet()
  await screen.findByText('9.98')
  const code = screen.getByPlaceholderText('Enter your redemption code')
  await user.type(code, 'example')
  post.mockResolvedValueOnce({ data: { success: true, data: 50000 } })
  vi.mocked(api.get).mockRejectedValueOnce(new Error('Balance unavailable'))
  await user.click(screen.getByRole('button', { name: 'Redeem' }))
  expect(await screen.findByText('Funds added')).toBeVisible()
  expect(code).toHaveValue('')
  expect(screen.getByText('Continue in Playground')).toHaveAttribute(
    'href',
    '/playground'
  )
  expect(screen.getByText('API Keys')).toHaveAttribute('href', '/keys')
  expect(await screen.findByText('Could not load your balance')).toBeVisible()
})

it('locks the amount while reviewing a method and rejects a malformed quote', async () => {
  const user = userEvent.setup()
  const post = renderWallet()
  await screen.findByText('9.98')
  let finish!: (result: { data: { success: boolean; data: string } }) => void
  post.mockReturnValueOnce(
    new Promise<{ data: { success: boolean; data: string } }>((resolve) => {
      finish = resolve
    })
  )
  await user.click(screen.getByRole('button', { name: 'Alipay' }))
  expect(screen.getByRole('spinbutton')).toBeDisabled()
  expect(screen.getByRole('button', { name: /^20 / })).toBeDisabled()
  await act(async () =>
    finish({ data: { success: true, data: '19.99invalid' } })
  )
  expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
  expect(screen.getByRole('spinbutton')).toBeEnabled()
  expect(screen.getByText('Payment request failed')).toBeVisible()
})
