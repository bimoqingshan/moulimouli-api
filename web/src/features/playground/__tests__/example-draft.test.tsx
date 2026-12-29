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

import { Playground } from '..'
import { DEFAULT_CONFIG } from '../constants'
import { setPendingHomePrompt } from '../lib/storage/prompt-handoff'

const sendChat = vi.hoisted(() => vi.fn())
vi.mock('../hooks/use-chat-handler', () => ({
  useChatHandler: () => ({ sendChat, isGenerating: false }),
}))

afterEach(() => {
  cleanup()
  setPendingHomePrompt('')
  localStorage.clear()
})

it('edits a starter prompt in the existing draft and waits for an explicit submission', async () => {
  const user = userEvent.setup()
  const client = new QueryClient({
    defaultOptions: { queries: { enabled: false } },
  })
  const group = DEFAULT_CONFIG.group
  client.setQueryData(['playground-groups'], [{ value: group, label: group }])
  client.setQueryData(
    ['playground-models', group],
    [{ value: 'example', label: 'example' }]
  )
  setPendingHomePrompt('Use a table.')
  render(
    <QueryClientProvider client={client}>
      <Playground />
    </QueryClientProvider>
  )
  const input = await screen.findByRole('textbox', { name: 'Ask anything' })
  expect(input).toHaveValue('Use a table.')
  await user.click(await screen.findByRole('button', { name: 'Analyze data' }))
  expect(input).toHaveFocus()
  expect(input).toHaveValue(
    'Use a table.\n\nCalculate the median and mean response times for 80, 95, 110, 130 and 950 ms. Why do they differ?'
  )
  await user.click(screen.getByRole('button', { name: 'Code' }))
  const draft =
    'Use a table.\n\nWrite a Python function that removes duplicates from a list while preserving order. Include two tests.'
  expect(input).toHaveValue(draft)
  await user.type(input, ' Be concise.')
  expect(sendChat).not.toHaveBeenCalled()
  await user.keyboard('{Enter}')
  await waitFor(() => expect(sendChat).toHaveBeenCalledTimes(1))
  expect(sendChat.mock.calls[0][0][0].versions[0].content).toBe(
    `${draft} Be concise.`
  )
  expect(input).toHaveValue('')
})
