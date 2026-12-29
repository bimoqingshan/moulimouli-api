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
import { act, fireEvent, render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import i18next from 'i18next'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import zh from '@/i18n/locales/zh.json'
import { api } from '@/lib/api'
import { STATUS_QUERY_KEY } from '@/lib/status-query'
import { useAuthStore } from '@/stores/auth-store'
import {
  DEFAULT_CURRENCY_CONFIG,
  useSystemConfigStore,
} from '@/stores/system-config-store'

import { Wallet } from '..'
import { CreemProductsSection } from '../components/creem-products-section'
import { PurchasingPower } from '../components/ValuePanel'

const info = {
  enable_online_topup: true,
  min_topup: 10,
  amount_options: [10, 20],
  pay_methods: [{ type: 'alipay', name: 'Alipay' }],
}

function renderWallet(fail?: string, payMethods = info.pay_methods) {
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
    if (url.startsWith('/api/user/topup/self?')) {
      const items = ['xunhupay', 'alipay'].map((method, id) => ({
        id,
        amount: 10,
        money: 9.98,
        status: 'success',
        trade_no: `order-${id}`,
        payment_method: method,
        create_time: 1,
      }))
      return { data: { success: true, data: { items, total: items.length } } }
    }
    const responses: Record<string, unknown> = {
      '/api/user/topup/info': { ...info, pay_methods: payMethods },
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
  useSystemConfigStore.setState({
    config: {
      ...useSystemConfigStore.getState().config,
      currency: { ...DEFAULT_CURRENCY_CONFIG },
    },
  })
})

describe('XunHuPay display name', () => {
  beforeEach(async () => {
    i18next.addResourceBundle('zh', 'translation', zh.translation)
    await i18next.changeLanguage('zh')
  })

  afterEach(async () => {
    await i18next.changeLanguage('en')
  })

  it('preserves a custom label matching a translation key throughout checkout and history', async () => {
    const user = userEvent.setup()
    const post = renderWallet(undefined, [{ type: 'xunhupay', name: 'Alipay' }])
    await screen.findByText('9.98')
    await user.click(screen.getByRole('button', { name: 'Alipay' }))
    const confirm = await screen.findByRole('alertdialog')
    expect(within(confirm).getByText('Alipay')).toBeVisible()
    post.mockResolvedValueOnce({
      data: {
        success: true,
        data: {
          mode: 'qr_code',
          trade_no: 'order-0',
          url: '/payment.png',
          expires_at: Math.floor(Date.now() / 1000) + 300,
        },
      },
    })
    await user.click(within(confirm).getByRole('button', { name: '确认付款' }))
    const qr = await screen.findByRole('dialog', { name: 'Alipay' })
    expect(within(qr).getByRole('img', { name: '扫码支付' })).toBeVisible()
    expect(post).toHaveBeenCalledWith(
      '/api/user/xunhupay/pay',
      { amount: 10 },
      expect.anything()
    )
    await user.keyboard('{Escape}')
    await user.click(await screen.findByRole('button', { name: '订单历史' }))
    expect(
      await screen.findByRole('article', { name: 'order-0' })
    ).toHaveTextContent('Alipay')
    expect(screen.getByRole('article', { name: 'order-1' })).toHaveTextContent(
      '支付宝'
    )
  })

  it.each(['XunHuPay', '', '  '])(
    'localizes the default name for %j',
    async (name) => {
      renderWallet(undefined, [{ type: 'xunhupay', name }])
      await screen.findByRole('spinbutton')
      expect(screen.getByRole('button', { name: '虎皮椒' })).toBeVisible()
    }
  )
})

it('estimates purchasing power for a model outside the default group without a route picker', async () => {
  const user = userEvent.setup()
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  const account = { id: 1, role: 1, username: 'alice', group: 'default' }
  useAuthStore.getState().auth.setUser(account)
  client.setQueryData(STATUS_QUERY_KEY, { price: 1, quota_per_unit: 500000 })
  client.setQueryData(['pricing', account.id, account.group], {
    data: [
      {
        model_name: 'example',
        quota_type: 1,
        model_price: 0.5,
        enable_groups: ['Route-C'],
      },
    ],
    vendors: [],
    group_ratio: { 'Route-C': 1 },
  })
  vi.spyOn(api, 'get').mockResolvedValue({
    data: { success: true, data: { quota: 0 } },
  })
  try {
    render(
      <QueryClientProvider client={client}>
        <PurchasingPower amount={10} />
      </QueryClientProvider>
    )
    await user.click(screen.getByRole('combobox', { name: 'Model' }))
    await user.click(await screen.findByText('example'))
    expect(await screen.findByText(/20 Requests/)).toBeVisible()
    expect(
      screen.queryByRole('combobox', { name: 'Group' })
    ).not.toBeInTheDocument()
    expect(screen.queryByText('Route-C')).not.toBeInTheDocument()
  } finally {
    useAuthStore.getState().auth.reset()
    client.clear()
  }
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
  expect(screen.getByRole('button', { name: 'Order History' })).toBeEnabled()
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

it('displays CNY yuan amounts directly for presets and confirmation in CNY mode', async () => {
  const user = userEvent.setup()
  useSystemConfigStore.setState({
    config: {
      ...useSystemConfigStore.getState().config,
      currency: {
        ...DEFAULT_CURRENCY_CONFIG,
        quotaDisplayType: 'CNY',
        usdExchangeRate: 7,
      },
    },
  })
  vi.spyOn(window, 'scrollTo').mockImplementation(() => {})
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  client.setQueryData(STATUS_QUERY_KEY, {
    price: 7,
    usd_exchange_rate: 7,
    quota_display_type: 'CNY',
  })
  vi.spyOn(api, 'get').mockImplementation(async (url) => {
    const responses: Record<string, unknown> = {
      '/api/user/topup/info': info,
      '/api/user/self': { quota: 500000, request_count: 0 },
      '/api/user/aff': 'invite',
      '/api/subscription/plans': [],
      '/api/subscription/self': {},
    }
    return { data: { success: true, data: responses[url] } }
  })
  vi.spyOn(api, 'post').mockResolvedValue({
    data: { success: true, data: '10.00' },
  })
  const router = createRouter({
    history: createMemoryHistory({ initialEntries: ['/'] }),
    routeTree: createRootRoute({ component: () => <Wallet /> }),
  })
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )

  const preset10 = await screen.findByRole('button', { name: /¥10/ })
  expect(preset10).toHaveTextContent('Pay ¥10')
  expect(preset10).not.toHaveTextContent('70')
  const yuan10Labels = await screen.findAllByText('¥10')
  expect(yuan10Labels.length).toBeGreaterThanOrEqual(2)

  await user.click(screen.getByRole('button', { name: 'Alipay' }))
  const dialog = await screen.findByRole('alertdialog')
  expect(dialog).toHaveTextContent('Topup Amount¥10')
  expect(dialog).toHaveTextContent('You Pay¥10')
  expect(dialog).not.toHaveTextContent('¥70')
})

it('renders product quota transfer card in CNY yuan in CNY mode', async () => {
  const user = userEvent.setup()
  useSystemConfigStore.setState({
    config: {
      ...useSystemConfigStore.getState().config,
      currency: {
        ...DEFAULT_CURRENCY_CONFIG,
        quotaDisplayType: 'CNY',
        usdExchangeRate: 7,
      },
    },
  })
  vi.spyOn(window, 'scrollTo').mockImplementation(() => {})
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  client.setQueryData(STATUS_QUERY_KEY, {
    price: 7,
    usd_exchange_rate: 7,
    quota_display_type: 'CNY',
  })
  vi.spyOn(api, 'get').mockImplementation(async (url) => {
    if (url === '/api/v1/transfers/targets') {
      return {
        data: {
          code: 0,
          data: [
            {
              id: 'moulimouli-aigc',
              name: 'MouliMouli AIGC',
              nameZh: 'MouliMouli AIGC',
              creditsPerUsd: 1,
              unitLabel: 'Credits',
              unitLabelZh: '积分',
              minUsd: 1,
              maxUsd: 1000,
            },
          ],
        },
      }
    }
    if (url === '/api/v1/transfers') {
      return {
        data: {
          code: 0,
          data: [
            {
              transfer_id: 'tr_1',
              target_product: 'moulimouli-aigc',
              quota_amount: 714286,
              usd_amount: 1.43,
              target_credits: 10,
              status: 'completed',
              created_at: 5,
            },
            {
              transfer_id: 'tr_2',
              target_product: 'moulimouli-aigc',
              quota_amount: 1428571,
              usd_amount: 2.86,
              target_credits: 20,
              status: 'completed',
              created_at: 4,
            },
            {
              transfer_id: 'tr_3',
              target_product: 'moulimouli-aigc',
              quota_amount: 2142857,
              usd_amount: 4.29,
              target_credits: 30,
              status: 'completed',
              created_at: 3,
            },
            {
              transfer_id: 'tr_4',
              target_product: 'moulimouli-aigc',
              quota_amount: 2857143,
              usd_amount: 5.71,
              target_credits: 40,
              status: 'completed',
              created_at: 2,
            },
            {
              transfer_id: 'tr_5',
              target_product: 'moulimouli-aigc',
              quota_amount: 3571429,
              usd_amount: 7.14,
              target_credits: 50,
              status: 'completed',
              created_at: 1,
            },
          ],
        },
      }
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
  vi.spyOn(api, 'post').mockResolvedValue({
    data: { success: true, data: '10.00' },
  })
  const router = createRouter({
    history: createMemoryHistory({ initialEntries: ['/'] }),
    routeTree: createRootRoute({ component: () => <Wallet /> }),
  })
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )

  expect(await screen.findByLabelText('Amount (CNY)')).toBeVisible()
  expect(screen.getByRole('combobox', { name: 'Target product' })).toBeEnabled()
  expect(
    await screen.findByText(
      'Estimated credit: 10 Credits (rate: 1 CNY = 1 Credits)'
    )
  ).toBeVisible()
  expect(await screen.findByText('¥10 → 10 Credits')).toBeVisible()
  expect(screen.getByText('¥30 → 30 Credits')).toBeVisible()
  expect(screen.queryByText('¥40 → 40 Credits')).not.toBeInTheDocument()
  expect(screen.queryByText('¥50 → 50 Credits')).not.toBeInTheDocument()

  await user.click(screen.getByRole('button', { name: 'Show all (5)' }))
  expect(await screen.findByText('¥40 → 40 Credits')).toBeVisible()
  expect(screen.getByText('¥50 → 50 Credits')).toBeVisible()

  await user.click(screen.getByRole('button', { name: 'Collapse' }))
  expect(screen.queryByText('¥40 → 40 Credits')).not.toBeInTheDocument()

  await user.click(screen.getByRole('button', { name: 'Transfer now' }))
  const dialog = await screen.findByRole('alertdialog')
  expect(dialog).toHaveTextContent('Transfer ¥10.00')
})

it('offers a direct link to the recharge form without advertising unavailable subscriptions', async () => {
  renderWallet()
  const recharge = await screen.findByRole('link', { name: 'Recharge' })
  expect(recharge).toHaveAttribute('href', '#wallet-add-funds')
  expect(screen.getByRole('region', { name: 'Recharge' })).toContainElement(
    await screen.findByRole('spinbutton')
  )
  expect(screen.queryByRole('link', { name: 'Subscription Plans' })).toBeNull()
  expect(screen.getByRole('group', { name: 'Amount' })).toHaveClass(
    'grid-cols-2'
  )
  expect(
    screen.getByRole('group', { name: 'Payment Method' })
  ).toContainElement(screen.getByRole('button', { name: 'Alipay' }))
  expect(
    screen.getByRole('textbox', { name: 'Your Referral Link' })
  ).toHaveAttribute('readonly')
})

it('opens only the chosen fixed-amount product using the keyboard', async () => {
  const user = userEvent.setup()
  const choose = vi.fn()
  const products = [
    {
      productId: 'one',
      name: 'Starter',
      price: 1.5,
      quota: 10,
      currency: 'EUR' as const,
    },
    {
      productId: 'two',
      name: 'Developer',
      price: 10,
      quota: 100,
      currency: 'USD' as const,
    },
  ]
  render(<CreemProductsSection products={products} onProductSelect={choose} />)
  await user.tab()
  expect(screen.getByRole('button', { name: /Starter/ })).toHaveFocus()
  await user.tab()
  await user.keyboard('{Enter}')
  expect(choose).toHaveBeenCalledWith(products[1])
  expect(choose).toHaveBeenCalledOnce()
})
