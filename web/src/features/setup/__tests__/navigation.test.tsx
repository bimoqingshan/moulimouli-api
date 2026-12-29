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
import {
  createMemoryHistory,
  createRootRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, it } from 'vitest'

import { SetupWizard } from '..'

it('tracks the current step and retains the selected mode when reviewing settings and going back', async () => {
  const user = userEvent.setup()
  const client = new QueryClient({
    defaultOptions: { queries: { enabled: false } },
  })
  client.setQueryData(['setup-status'], {
    success: true,
    data: { status: false, root_init: true, database_type: 'sqlite' },
  })
  const router = createRouter({
    history: createMemoryHistory({ initialEntries: ['/'] }),
    routeTree: createRootRoute({ component: SetupWizard }),
  })
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )

  await screen.findByText('SQLite')
  const steps = within(
    screen.getByRole('list', { name: 'System setup wizard' })
  )
  expect(steps.getByRole('listitem', { current: 'step' })).toHaveTextContent(
    'Database check'
  )
  expect(screen.queryByRole('button', { name: 'Back' })).toBeNull()

  await user.click(screen.getByRole('button', { name: 'Next' }))
  expect(steps.getByRole('listitem', { current: 'step' })).toHaveTextContent(
    'Administrator account'
  )
  await user.click(screen.getByRole('button', { name: 'Next' }))
  await user.click(screen.getByText('Personal use'))
  await user.click(screen.getByRole('button', { name: 'Next' }))
  expect(steps.getByRole('listitem', { current: 'step' })).toHaveTextContent(
    'Review & initialize'
  )
  expect(screen.getByText('Personal use mode')).toBeVisible()
  expect(
    screen.getByRole('button', { name: 'Initialize system' })
  ).toBeVisible()

  await user.click(screen.getByRole('button', { name: 'Back' }))
  expect(steps.getByRole('listitem', { current: 'step' })).toHaveTextContent(
    'Usage mode'
  )
  expect(screen.getByRole('radio', { name: /Personal use/ })).toBeChecked()
})
