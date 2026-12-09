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
import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'

import { HeroTerminalDemo } from '../hero-terminal-demo'

function renderExamples() {
  render(<HeroTerminalDemo />)
  return within(screen.getByRole('tablist', { name: 'API example' }))
}

describe('home API examples', () => {
  it('shows the Chat request and response when the examples open', () => {
    const tabs = renderExamples()

    expect(tabs.getByRole('tab', { name: 'Chat' })).toHaveAttribute(
      'aria-selected',
      'true'
    )
    const panel = within(screen.getByRole('tabpanel', { name: 'Chat' }))
    expect(panel.getByText('/v1/chat/completions')).toBeVisible()
    expect(panel.getByText('Response')).toBeVisible()
  })

  it('shows the chosen protocol when a tab is selected by pointer', async () => {
    const user = userEvent.setup()
    const tabs = renderExamples()

    await user.click(tabs.getByRole('tab', { name: 'Gemini' }))

    expect(tabs.getByRole('tab', { name: 'Gemini' })).toHaveAttribute(
      'aria-selected',
      'true'
    )
    expect(
      within(screen.getByRole('tabpanel', { name: 'Gemini' })).getByText(
        '/v1beta/models/{model}:generateContent'
      )
    ).toBeVisible()
  })

  it('opens the next protocol when confirmed from the keyboard', async () => {
    const user = userEvent.setup()
    const tabs = renderExamples()

    await user.tab()
    expect(tabs.getByRole('tab', { name: 'Chat' })).toHaveFocus()
    await user.keyboard('{ArrowRight}{Enter}')

    expect(tabs.getByRole('tab', { name: 'Responses API' })).toHaveFocus()
    expect(
      screen.getByRole('tabpanel', { name: 'Responses API' })
    ).toBeVisible()
  })
})
