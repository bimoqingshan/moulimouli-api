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

import { api } from '@/lib/api'

import { SettingsPageProvider } from '../../components/settings-page-context'
import { NoticeSection } from '../notice-section'

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

it('shows a local preview and refreshes the separate notice cache only after saving', async () => {
  const user = userEvent.setup()
  const client = new QueryClient()
  client.setQueryData(['notice'], { success: true, data: 'Existing' })
  const put = vi
    .spyOn(api, 'put')
    .mockResolvedValue({ data: { success: true } })
  const actions = document.createElement('div')
  document.body.append(actions)
  try {
    render(
      <QueryClientProvider client={client}>
        <SettingsPageProvider actionsContainer={actions}>
          <NoticeSection defaultValue='Existing' />
        </SettingsPageProvider>
      </QueryClientProvider>
    )
    const save = screen.getByRole('button', { name: 'Save notice' })
    expect(save).toBeDisabled()
    const input = screen.getByRole('textbox', { name: 'Announcement content' })
    await user.clear(input)
    await user.type(input, '**Service restored**')
    expect(await screen.findByText('Service restored')).toBeVisible()
    expect(screen.getByText('Unsaved changes')).toBeVisible()
    expect(put).not.toHaveBeenCalled()
    expect(client.getQueryState(['notice'])?.isInvalidated).toBe(false)
    await user.click(save)
    await waitFor(() =>
      expect(client.getQueryState(['notice'])?.isInvalidated).toBe(true)
    )
    expect(put).toHaveBeenCalledWith('/api/option/', {
      key: 'Notice',
      value: '**Service restored**',
    })
  } finally {
    actions.remove()
  }
})
