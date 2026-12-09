/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { render, screen, within } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'

import { QuickConnect } from '../quick-connect'

vi.mock('@/lib/lobe-icon', () => ({
  getLobeIcon: (name: string) => <span>{name}</span>,
}))

describe('QuickConnect', () => {
  it('shows popular tools in a responsive grid above the footer', () => {
    const { container } = render(<QuickConnect />)

    const list = screen.getByRole('list')
    expect(list).toHaveClass('grid-cols-2', 'sm:grid-cols-4', 'lg:grid-cols-8')
    expect(within(list).getAllByRole('listitem')).toHaveLength(16)
    expect(within(list).getByText('Claude Code')).toBeVisible()
    expect(within(list).getByText('GitHub')).toBeVisible()
    expect(container.querySelector('section')).not.toHaveClass('border-t')
  })
})
