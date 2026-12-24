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
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { CustomerServiceImageField } from '../customer-service-image-field'

vi.mock('react-i18next', () => ({
  useTranslation: () => ({
    t: (key: string) => key,
    i18n: { language: 'en', resolvedLanguage: 'en' },
  }),
}))

function renderField(initialUrl = '') {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })
  const invalidateSpy = vi.spyOn(queryClient, 'invalidateQueries')
  const view = render(
    <QueryClientProvider client={queryClient}>
      <CustomerServiceImageField initialUrl={initialUrl} />
    </QueryClientProvider>
  )
  return { ...view, invalidateSpy }
}

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

describe('CustomerServiceImageField', () => {
  it('uploads a valid image file and updates the preview', async () => {
    const postSpy = vi.spyOn(api, 'post').mockResolvedValueOnce({
      data: {
        success: true,
        message: '',
        data: { url: '/api/customer_service/image?v=123456abcdef' },
      },
    })

    const { invalidateSpy } = renderField('')
    const input = screen.getByLabelText('Upload customer service contact image')
    const file = new File(['png-bytes'], 'support.png', { type: 'image/png' })

    fireEvent.change(input, { target: { files: [file] } })

    await waitFor(() => {
      expect(postSpy).toHaveBeenCalledWith(
        '/api/option/customer_service_image',
        expect.any(FormData)
      )
    })
    const img = await screen.findByRole('img', {
      name: 'Customer service contact image',
    })
    expect(img).toHaveAttribute(
      'src',
      '/api/customer_service/image?v=123456abcdef'
    )
    expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: ['system-options'] })
    expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: ['status'] })
  })

  it('rejects unsupported file types without calling the API', async () => {
    const postSpy = vi.spyOn(api, 'post')
    renderField('')

    const input = screen.getByLabelText('Upload customer service contact image')
    const svgFile = new File(['<svg></svg>'], 'bad.svg', {
      type: 'image/svg+xml',
    })
    fireEvent.change(input, { target: { files: [svgFile] } })

    expect(
      await screen.findByText(
        'Only PNG, JPEG, WebP, and GIF images are supported'
      )
    ).toBeInTheDocument()
    expect(postSpy).not.toHaveBeenCalled()
  })

  it('rejects oversized files without calling the API', async () => {
    const postSpy = vi.spyOn(api, 'post')
    renderField('')

    const input = screen.getByLabelText('Upload customer service contact image')
    const largeFile = new File(
      [new Uint8Array(2 * 1024 * 1024 + 1)],
      'large.png',
      { type: 'image/png' }
    )
    fireEvent.change(input, { target: { files: [largeFile] } })

    expect(
      await screen.findByText('Image file exceeds the 2 MiB limit')
    ).toBeInTheDocument()
    expect(postSpy).not.toHaveBeenCalled()
  })

  it('removes the existing image after confirmation', async () => {
    const user = userEvent.setup()
    const deleteSpy = vi.spyOn(api, 'delete').mockResolvedValueOnce({
      data: {
        success: true,
        message: '',
        data: { url: '' },
      },
    })

    const { invalidateSpy } = renderField(
      '/api/customer_service/image?v=existing123'
    )
    await user.click(screen.getByRole('button', { name: 'Remove image' }))

    const confirmButtons = await screen.findAllByRole('button', {
      name: 'Remove image',
    })
    const confirmButton = confirmButtons.at(-1)
    expect(confirmButton).toBeDefined()
    if (!confirmButton) {
      throw new Error('Expected confirm button in dialog')
    }
    await user.click(confirmButton)

    await waitFor(() => {
      expect(deleteSpy).toHaveBeenCalledWith(
        '/api/option/customer_service_image'
      )
    })
    expect(
      await screen.findByText('No image uploaded yet')
    ).toBeInTheDocument()
    expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: ['system-options'] })
    expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: ['status'] })
  })
})
