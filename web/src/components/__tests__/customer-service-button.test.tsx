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
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { CustomerServiceButton } from '@/components/customer-service-button'
import { api } from '@/lib/api'
import { useSystemConfigStore } from '@/stores/system-config-store'

vi.mock('react-i18next', () => ({
  useTranslation: () => ({
    t: (key: string) => key,
    i18n: { language: 'en', resolvedLanguage: 'en' },
  }),
}))

function renderWithStatus(imageUrl: string) {
  window.localStorage.setItem(
    'status',
    JSON.stringify({ customer_service_image_url: imageUrl })
  )
  vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      data: {
        customer_service_image_url: imageUrl,
      },
    },
  })
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  return render(
    <QueryClientProvider client={queryClient}>
      <CustomerServiceButton />
    </QueryClientProvider>
  )
}

beforeEach(() => {
  window.localStorage.clear()
  useSystemConfigStore.setState((state) => ({
    ...state,
    config: {
      ...state.config,
      customerServiceImageUrl: '',
    },
  }))
})

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

describe('CustomerServiceButton', () => {
  it('opens a dialog displaying the configured contact image', async () => {
    const user = userEvent.setup()
    renderWithStatus('/api/customer_service/image?v=abc123def456')

    const trigger = screen.getByRole('button', { name: 'Contact support' })
    await user.click(trigger)

    const img = await screen.findByRole('img', {
      name: 'Customer service contact image',
    })
    expect(img).toHaveAttribute(
      'src',
      '/api/customer_service/image?v=abc123def456'
    )
  })

  it('shows the unconfigured empty state when no contact image is set', async () => {
    const user = userEvent.setup()
    renderWithStatus('')

    await user.click(screen.getByRole('button', { name: 'Contact support' }))

    expect(
      await screen.findByText('Contact information not configured')
    ).toBeInTheDocument()
    expect(
      screen.queryByRole('img', { name: 'Customer service contact image' })
    ).not.toBeInTheDocument()
  })

  it('switches to error fallback when the contact image fails to load', async () => {
    const user = userEvent.setup()
    renderWithStatus('/api/customer_service/image?v=broken123456')

    await user.click(screen.getByRole('button', { name: 'Contact support' }))

    const img = await screen.findByRole('img', {
      name: 'Customer service contact image',
    })
    fireEvent.error(img)

    expect(
      await screen.findByText('Failed to load contact image')
    ).toBeInTheDocument()
  })
})
