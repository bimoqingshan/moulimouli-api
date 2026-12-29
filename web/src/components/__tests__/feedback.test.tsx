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
import { Inbox } from 'lucide-react'
import { toast } from 'sonner'
import { expect, it, vi } from 'vitest'

import { EmptyState } from '../empty-state'
import { ErrorState } from '../error-state'
import { LoadingState } from '../loading-state'
import { Alert, AlertDescription, AlertTitle } from '../ui/alert'
import { Toaster } from '../ui/sonner'

it('announces inline progress even when the caller omits a visible message', () => {
  const { rerender } = render(<LoadingState inline />)
  expect(screen.getByRole('status')).toHaveTextContent('Loading...')
  rerender(<LoadingState message='Checking channels' />)
  expect(screen.getByRole('status')).toHaveTextContent('Checking channels')
  expect(screen.queryByText('Loading...')).not.toBeInTheDocument()
})

it('keeps long empty descriptions readable and uses provided icons instead of the illustration', () => {
  const description = 'project-'.repeat(30)
  const { rerender } = render(
    <EmptyState title='No projects' description={description} />
  )
  expect(screen.getByText(description)).toHaveClass('wrap-anywhere')
  expect(screen.getByAltText('')).toBeVisible()
  expect(screen.queryByRole('img')).not.toBeInTheDocument()
  rerender(<EmptyState icon={Inbox} title='No projects' />)
  expect(screen.queryByAltText('')).not.toBeInTheDocument()
  expect(screen.getByText('No projects')).toBeVisible()
})

it('announces the error and allows retry with the keyboard', async () => {
  const user = userEvent.setup()
  const retry = vi.fn()
  render(
    <ErrorState
      title='Unavailable'
      description='Cannot load workspace'
      onRetry={retry}
    />
  )
  expect(screen.getByRole('alert')).toHaveTextContent('Cannot load workspace')
  await user.tab()
  expect(screen.getByRole('button', { name: 'Retry' })).toHaveFocus()
  await user.keyboard('{Enter}')
  expect(retry).toHaveBeenCalledOnce()
})

it('keeps a long alert readable beside its status icon', () => {
  const description = 'endpoint'.repeat(35)
  render(
    <Alert variant='destructive'>
      <Inbox aria-hidden />
      <AlertTitle>Unavailable</AlertTitle>
      <AlertDescription>{description}</AlertDescription>
    </Alert>
  )
  expect(screen.getByRole('alert')).toHaveTextContent('Unavailable')
  expect(screen.getByText(description)).toHaveClass('wrap-anywhere')
  expect(screen.queryByRole('img')).not.toBeInTheDocument()
})

it('provides a named notification region and a keyboard dismiss action without losing the message', async () => {
  const user = userEvent.setup()
  const onDismiss = vi.fn()
  render(<Toaster duration={Infinity} closeButton richColors />)
  const id = toast.success('Settings saved', {
    description: 'Changes are available now.',
    onDismiss,
  })
  expect(await screen.findByText('Settings saved')).toBeVisible()
  expect(
    screen.getByRole('region', { name: /Notifications/ })
  ).toHaveTextContent('Changes are available now.')
  const close = screen.getByRole('button', { name: 'Close' })
  close.focus()
  await user.keyboard('{Enter}')
  expect(onDismiss).toHaveBeenCalledOnce()
  toast.dismiss(id)
})
