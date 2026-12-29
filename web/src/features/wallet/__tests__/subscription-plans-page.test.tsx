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
import { fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { SubscriptionPlansPage } from '../subscription-plans-page'

vi.mock('@/components/layout', () => ({
  SectionPageLayout: Object.assign(
    (props: { children: React.ReactNode }) => <main>{props.children}</main>,
    {
      Title: (props: { children: React.ReactNode }) => (
        <h1>{props.children}</h1>
      ),
      Content: (props: { children: React.ReactNode }) => props.children,
    }
  ),
}))

const plan = {
  id: 1,
  title: 'MouliMouli Starter',
  price_amount: 9,
  currency: 'USD',
  duration_unit: 'month',
  duration_value: 1,
  total_amount: 4500000,
  quota_reset_period: 'never',
  allow_balance_pay: true,
  upgrade_group: 'Route-C',
}

function renderPlans(
  plans: { plan: typeof plan & { max_purchase_per_user?: number } }[],
  subscriptions: { subscription: Record<string, unknown> }[] = []
) {
  vi.spyOn(api, 'get').mockImplementation(async (url) => {
    const responses: Record<string, unknown> = {
      '/api/subscription/plans': plans,
      '/api/subscription/self': {
        subscriptions,
        all_subscriptions: subscriptions,
      },
      '/api/user/self': { quota: 5000000 },
      '/api/user/topup/info': { payment_compliance_confirmed: true },
    }
    if (!(url in responses)) throw new Error(`Unexpected request: ${url}`)
    return { data: { success: true, data: responses[url] } }
  })

  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  render(
    <QueryClientProvider client={client}>
      <SubscriptionPlansPage />
    </QueryClientProvider>
  )
}

afterEach(() => {
  vi.restoreAllMocks()
})

describe('SubscriptionPlansPage', () => {
  it('opens checkout for the plan the signed-in customer selects', async () => {
    renderPlans([{ plan }])

    expect(screen.getByRole('heading', { name: 'Subscriptions' })).toBeVisible()
    expect(await screen.findByText('MouliMouli Starter')).toBeVisible()
    expect(screen.queryByText(/Route-C/)).not.toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Subscribe Now' }))

    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).getByText('MouliMouli Starter')).toBeVisible()
    expect(within(dialog).queryByText(/Route-C/)).not.toBeInTheDocument()
  })

  it('shows complete plan names and the correct checkout when comparing plans', async () => {
    const title = 'MouliMouli Advanced Team Plan With Extended Context Support'
    renderPlans([
      { plan },
      { plan: { ...plan, id: 2, title, price_amount: 39 } },
    ])
    const second = await screen.findByRole('article', { name: title })
    expect(within(second).getByRole('heading', { name: title })).toHaveClass(
      'wrap-anywhere'
    )
    expect(within(second).getByText('$39.00')).toBeVisible()
    expect(screen.queryByText('Recommended')).toBeNull()
    expect(
      screen.getByRole('combobox', { name: 'Billing preference' })
    ).toBeEnabled()
    expect(
      screen.getByRole('button', { name: 'Refresh subscriptions' })
    ).toBeEnabled()
    fireEvent.click(
      within(second).getByRole('button', { name: 'Subscribe Now' })
    )
    expect(
      within(await screen.findByRole('dialog')).getByText(title)
    ).toBeVisible()
  })

  it('keeps usage and the reached purchase limit visible without hovering', async () => {
    renderPlans(
      [{ plan: { ...plan, max_purchase_per_user: 1 } }],
      [
        {
          subscription: {
            id: 32,
            plan_id: 1,
            status: 'active',
            end_time: 4102444800,
            amount_total: 4500000,
            amount_used: 1125000,
          },
        },
      ]
    )
    expect(
      await screen.findByRole('progressbar', { name: 'Used' })
    ).toHaveAttribute('aria-valuenow', '25')
    expect(screen.getByRole('button', { name: 'Limit Reached' })).toBeDisabled()
    expect(screen.getByText('Purchase limit reached (1/1)')).toBeVisible()
    expect(screen.queryByRole('button', { name: 'Subscribe Now' })).toBeNull()
  })

  it('explains when subscriptions are unavailable', async () => {
    renderPlans([])

    expect(await screen.findByText('No plans available')).toBeVisible()
    expect(screen.queryByRole('button', { name: 'Subscribe Now' })).toBeNull()
  })
})
