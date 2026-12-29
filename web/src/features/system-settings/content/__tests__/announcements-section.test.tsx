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
import { render, screen, within, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { AnnouncementsSection } from '../announcements-section'

afterEach(() => vi.restoreAllMocks())

function renderAnnouncements(data: string) {
  const client = new QueryClient()
  render(
    <QueryClientProvider client={client}>
      <AnnouncementsSection enabled data={data} />
    </QueryClientProvider>
  )
  return client
}

it('previews Markdown and extra notes without publishing until Save Settings is clicked', async () => {
  const user = userEvent.setup()
  const put = vi
    .spyOn(api, 'put')
    .mockResolvedValue({ data: { success: true } })
  const client = renderAnnouncements('[]')
  client.setQueryData(['status'], { announcements: [] })
  await user.click(screen.getByRole('button', { name: 'Add Announcement' }))
  const dialog = within(await screen.findByRole('dialog'))
  await user.type(
    dialog.getByRole('textbox', { name: 'Content' }),
    '**Updated guide**'
  )
  await user.type(
    dialog.getByRole('textbox', { name: 'Extra Notes (Optional)' }),
    'More details'
  )
  const preview = within(dialog.getByRole('region', { name: 'Preview' }))
  expect(await preview.findByText('Updated guide')).toBeVisible()
  expect(preview.getByText('More details')).toBeVisible()
  expect(
    preview.getByRole('button', { name: 'Copy announcement' })
  ).toBeVisible()
  const add = dialog.getByRole('button', { name: 'Add' })
  expect(add).toHaveClass('min-h-10', 'whitespace-normal')
  await user.click(add)
  const reminder = await screen.findByText(
    'Use “Save Settings” to apply changes to the announcement list.'
  )
  expect(put).not.toHaveBeenCalled()
  const save = screen.getByRole('button', { name: 'Save Settings' })
  expect(save).toBeEnabled()
  await user.click(save)
  await waitFor(() => expect(reminder).not.toBeInTheDocument())
  expect(put).toHaveBeenCalledTimes(1)
  expect(client.getQueryState(['status'])?.isInvalidated).toBe(true)
  const request = put.mock.calls[0][1] as { key: string; value: string }
  expect(request.key).toBe('console_setting.announcements')
  expect(JSON.parse(request.value)).toEqual([
    {
      id: 1,
      content: '**Updated guide**',
      extra: 'More details',
      type: 'default',
      publishDate: expect.any(String),
    },
  ])
})

it('keeps existing announcements unchanged when a preview is cancelled', async () => {
  const user = userEvent.setup()
  renderAnnouncements(
    '[{"id":1,"content":"Original","publishDate":"2026-03-01T12:00:00Z","type":"warning"}]'
  )
  await user.click(await screen.findByRole('button', { name: 'Edit' }))
  const dialog = within(await screen.findByRole('dialog'))
  await user.type(dialog.getByRole('textbox', { name: 'Content' }), ' draft')
  const preview = within(dialog.getByRole('region', { name: 'Preview' }))
  expect(await preview.findByText('Original draft')).toBeVisible()
  expect(preview.queryByText('Latest announcement')).toBeNull()
  await user.click(dialog.getByRole('button', { name: 'Cancel' }))
  expect(await screen.findByText('Original')).toBeVisible()
  expect(screen.getByRole('button', { name: 'Save Settings' })).toBeDisabled()
})
