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
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, it } from 'vitest'

import { ProfileHeader } from '../components/profile-header'
import type { UserProfile } from '../types'

it('exposes the profile ID to the keyboard and copies just the ID', async () => {
  const user = userEvent.setup()
  const profile: UserProfile = {
    id: 245,
    username: 'alice',
    display_name: 'Alice',
    role: 1,
    group: 'Route-B',
    quota: 1000000,
    used_quota: 0,
    request_count: 0,
    status: 1,
    aff_count: 0,
    aff_quota: 0,
    aff_history_quota: 0,
    created_time: 0,
  }
  render(<ProfileHeader profile={profile} loading={false} />)
  expect(screen.getByRole('heading', { name: 'Alice' })).toBeVisible()
  expect(screen.queryByText('Route-B')).not.toBeInTheDocument()
  const copy = screen.getByRole('button', { name: /User ID 245/ })
  await user.tab()
  expect(copy).toHaveFocus()
  await user.keyboard('{Enter}')
  expect(await navigator.clipboard.readText()).toBe('245')
  expect(copy).toHaveAccessibleName('Copied')
})
