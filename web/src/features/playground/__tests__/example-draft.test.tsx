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

import { useAuthStore } from '@/stores/auth-store'

import { Playground } from '..'
import { DEFAULT_GROUP, DEFAULT_PARAMETER_ENABLED } from '../constants'
import { buildChatCompletionPayload, getInitialPlaygroundConfig } from '../lib'
import { setPendingHomePrompt } from '../lib/storage/prompt-handoff'

const sendChat = vi.hoisted(() => vi.fn())
vi.mock('../hooks/use-chat-handler', () => ({
  useChatHandler: () => ({ sendChat, isGenerating: false }),
}))

afterEach(() => {
  cleanup()
  useAuthStore.getState().auth.setUser(null)
  setPendingHomePrompt('')
  localStorage.clear()
})

it('edits a starter prompt in the existing draft and waits for an explicit submission', async () => {
  const user = userEvent.setup()
  const client = new QueryClient({
    defaultOptions: { queries: { enabled: false } },
  })
  client.setQueryData(
    ['playground-models', DEFAULT_GROUP],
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
  const example = await screen.findByRole('button', { name: 'Analyze data' })
  expect(example).toHaveAccessibleDescription(
    'Calculate the median and mean response times for 80, 95, 110, 130 and 950 ms. Why do they differ?'
  )
  example.focus()
  await user.keyboard('{Enter}')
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

it('starts on smart balance and keeps the selected strategy when switching models without exposing groups', async () => {
  useAuthStore.getState().auth.setUser({ id: 43, username: 'tester', role: 1 })
  const user = userEvent.setup()
  const client = new QueryClient({
    defaultOptions: { queries: { enabled: false } },
  })
  client.setQueryData(
    ['playground-models', DEFAULT_GROUP],
    [
      { value: 'example', label: 'example' },
      { value: 'second-model', label: 'second-model' },
    ]
  )
  render(
    <QueryClientProvider client={client}>
      <Playground requestedModel='example' />
    </QueryClientProvider>
  )
  const selectors = await screen.findAllByRole('combobox', { name: /example/ })
  expect(selectors[0]).toBeEnabled()
  await user.click(selectors[0])
  const option = await screen.findByRole('option', { name: 'second-model' })
  expect(screen.queryByText('Model Group')).toBeNull()
  expect(screen.queryByText(/Route-[BC]/)).toBeNull()
  expect(screen.getByText('Routing Strategy')).toBeVisible()
  expect(
    screen.queryByRole('button', { name: 'Follow site default' })
  ).toBeNull()
  const balanced = screen.getByRole('button', { name: 'Smart balance' })
  expect(balanced).toHaveAttribute('aria-pressed', 'true')
  expect(
    buildChatCompletionPayload(
      [],
      getInitialPlaygroundConfig(),
      DEFAULT_PARAMETER_ENABLED
    )
  ).not.toHaveProperty('routing_strategy')
  for (const label of ['Price first', 'Stability first', 'Speed first']) {
    const choice = screen.getByRole('button', { name: label })
    await user.click(choice)
    expect(choice).toHaveAttribute('aria-pressed', 'true')
    expect(balanced).toHaveAttribute('aria-pressed', 'false')
  }
  await user.click(option)
  expect(selectors[0]).toHaveAccessibleName('second-model')
  expect(
    buildChatCompletionPayload(
      [],
      getInitialPlaygroundConfig(),
      DEFAULT_PARAMETER_ENABLED
    )
  ).toMatchObject({
    model: 'second-model',
    group: 'auto',
    routing_strategy: 'speed',
  })
  await user.click(selectors[0])
  await user.click(await screen.findByRole('button', { name: 'Smart balance' }))
  expect(
    buildChatCompletionPayload(
      [],
      getInitialPlaygroundConfig(),
      DEFAULT_PARAMETER_ENABLED
    )
  ).toMatchObject({ group: 'auto', routing_strategy: 'balanced' })
  client.clear()
})
