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

import { pricingOptions } from '@/features/model-pricing/pricing'
import { api } from '@/lib/api'

import { channelSchema } from '../../types'
import { ChannelPricingDialog } from '../dialogs/ChannelPricingDialog'

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})
function renderPricing(failed = false, upstreamPrice = 2) {
  const channel = channelSchema.parse({
    id: 3,
    name: 'Channel',
    type: 1,
    key: '',
    models: 'model-a,missing',
    status: 1,
    created_time: 1,
    test_time: 0,
    response_time: 0,
    balance_updated_time: 0,
  })
  const entry = {
    model_name: 'model-a',
    version: 'v1',
    configured: { ModelPrice: 1 },
    effective: { ModelPrice: 1 },
  }
  vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      data: {
        entries: [entry],
        options: pricingOptions({ ModelPrice: '{"model-a":1}' }),
        empty_version: 'empty',
      },
    },
  })
  const post = vi.spyOn(api, 'post').mockResolvedValue({
    data: {
      success: true,
      data: {
        test_results: failed
          ? [{ name: 'Channel', status: 'error', error: 'HTTP 404' }]
          : [{ name: 'Channel', status: 'success' }],
        prices: {
          'model-a': {
            current: { model_price: 1 },
            upstreams: { Channel: { model_price: upstreamPrice } },
          },
        },
      },
    },
  })
  const patch = vi
    .spyOn(api, 'patch')
    .mockResolvedValue({ data: { success: true } })
  const onClose = vi.fn()
  render(
    <QueryClientProvider client={new QueryClient()}>
      <ChannelPricingDialog channel={channel} onClose={onClose} />
    </QueryClientProvider>
  )
  return { post, patch, onClose }
}
it('shows the exact change if the current and proposed prices round to the same amount', async () => {
  renderPricing(false, 1.000000123456)
  await screen.findByRole('checkbox', { name: /Select all/ })
  expect(screen.getByText(/\$1\.000000123456/)).toHaveTextContent(
    'Price after saving'
  )
})

it('automatically quotes the chosen channel and only saves checked prices after confirmation', async () => {
  const user = userEvent.setup()
  const { post, patch, onClose } = renderPricing()
  const all = await screen.findByRole('checkbox', { name: /Select all/ })
  expect(post).toHaveBeenCalledWith(
    '/api/ratio_sync/fetch',
    expect.objectContaining({ channel_ids: [3], include_unchanged: true })
  )
  await user.click(screen.getByRole('button', { name: '+20%' }))
  await user.click(all)
  expect(patch).not.toHaveBeenCalled()
  await user.click(screen.getByRole('button', { name: /Apply changes.*1/ }))
  await waitFor(() => expect(onClose).toHaveBeenCalledOnce())
  expect(patch).toHaveBeenCalledWith('/api/option/model_pricing', {
    changes: [
      expect.objectContaining({
        model_name: 'model-a',
        expected_version: 'v1',
        pricing: expect.objectContaining({ ModelPrice: 2.4 }),
      }),
    ],
  })
})
it('shows a failed probe and allows local markdowns while rejecting a 100% reduction', async () => {
  const user = userEvent.setup()
  const { patch } = renderPricing(true)
  expect(await screen.findByText('HTTP 404')).toBeTruthy()
  await user.click(screen.getByRole('button', { name: 'Current Price' }))
  await user.click(screen.getByRole('button', { name: '-10%' }))
  await user.click(await screen.findByRole('checkbox', { name: /Select all/ }))
  const input = screen.getByRole('spinbutton')
  await user.clear(input)
  await user.type(input, '-100')
  expect(input.getAttribute('aria-invalid')).toBe('true')
  await user.click(screen.getByRole('button', { name: /Apply changes/ }))
  expect(patch).not.toHaveBeenCalled()
})
