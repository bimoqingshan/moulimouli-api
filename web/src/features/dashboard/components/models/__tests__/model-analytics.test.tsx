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
import { AreaChart } from 'lucide-react'
import { useState } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { CONSUMPTION_DISTRIBUTION_CHART_OPTIONS } from '@/features/dashboard/constants'
import type { ConsumptionDistributionChartType } from '@/features/dashboard/types'
import { api } from '@/lib/api'
import { useAuthStore } from '@/stores/auth-store'

import { AnalyticsChartPanel } from '../analytics-chart-panel'
import { LogStatCards } from '../log-stat-cards'

let client: QueryClient
beforeEach(() => {
  client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  useAuthStore.getState().auth.setUser({ id: 11, username: 'reader', role: 1 })
})
afterEach(() => {
  cleanup()
  client.clear()
  useAuthStore.setState(useAuthStore.getInitialState(), true)
})

function TestChart(props: { loading: boolean; empty: boolean }) {
  const [chart, setChart] = useState<ConsumptionDistributionChartType>('bar')
  return (
    <AnalyticsChartPanel
      title='Usage'
      icon={AreaChart}
      tone='neutral'
      total='42'
      options={CONSUMPTION_DISTRIBUTION_CHART_OPTIONS}
      value={chart}
      onChange={setChart}
      loading={props.loading}
      empty={props.empty}
    >
      <div>{chart}</div>
    </AnalyticsChartPanel>
  )
}

describe('model analytics', () => {
  it('labels chart states, hides totals until ready and supports keyboard chart selection', async () => {
    const user = userEvent.setup()
    const { rerender } = render(<TestChart loading empty />)
    expect(screen.getByRole('status')).toBeVisible()
    expect(screen.queryByText(/42/)).not.toBeInTheDocument()
    rerender(<TestChart loading={false} empty />)
    expect(screen.getByText('No data available')).toBeVisible()
    expect(screen.queryByText(/42/)).not.toBeInTheDocument()
    rerender(<TestChart loading={false} empty={false} />)
    expect(screen.getByText(/42/)).toBeVisible()
    screen.getByRole('tab', { name: 'Bar Chart' }).focus()
    await user.keyboard('{ArrowRight}{Enter}')
    expect(screen.getByRole('tab', { name: 'Area Chart' })).toHaveAttribute(
      'aria-selected',
      'true'
    )
    expect(screen.getByRole('tabpanel')).toHaveTextContent('area')
  })

  it('retries a failed response and reports real counts over the selected time range', async () => {
    const user = userEvent.setup()
    vi.spyOn(api, 'get')
      .mockResolvedValueOnce({ data: { success: false } })
      .mockResolvedValueOnce({
        data: {
          success: true,
          data: [{ created_at: 1700000100, count: 120, token_used: 600 }],
        },
      })
    const onDataUpdate = vi.fn()
    render(
      <QueryClientProvider client={client}>
        <LogStatCards
          filters={{
            start_timestamp: new Date(1700000000000),
            end_timestamp: new Date(1700003600000),
          }}
          onDataUpdate={onDataUpdate}
        />
      </QueryClientProvider>
    )
    expect(await screen.findByText('Failed to load')).toBeVisible()
    expect(screen.queryByText('0')).not.toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Retry' }))
    expect(await screen.findByText('120')).toBeVisible()
    expect(
      within(screen.getByRole('group', { name: 'Average RPM' })).getByText('2')
    ).toBeVisible()
    expect(
      within(screen.getByRole('group', { name: 'Average TPM' })).getByText('10')
    ).toBeVisible()
    expect(onDataUpdate).toHaveBeenLastCalledWith(
      [expect.objectContaining({ count: 120 })],
      false,
      false
    )
  })
})
