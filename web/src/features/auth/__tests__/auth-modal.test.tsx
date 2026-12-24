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
  createRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { act, cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { STATUS_QUERY_KEY } from '@/lib/status-query'
import { useAuthModalStore } from '@/stores/auth-modal-store'
import { useAuthStore } from '@/stores/auth-store'

import { AuthModal } from '../components/auth-modal'

vi.mock('react-i18next', () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}))

function renderAuthModal(
  statusData: Record<string, unknown> = {
    register_enabled: true,
    self_use_mode_enabled: false,
    password_login_enabled: true,
  }
) {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { enabled: false } },
  })
  queryClient.setQueryData(STATUS_QUERY_KEY, statusData)

  const root = createRootRoute()
  const router = createRouter({
    history: createMemoryHistory({ initialEntries: ['/'] }),
    routeTree: root.addChildren([
      createRoute({
        getParentRoute: () => root,
        path: '/',
        component: AuthModal,
      }),
      createRoute({
        getParentRoute: () => root,
        path: '/forgot-password',
        component: () => <div>Forgot password page</div>,
      }),
    ]),
  })

  return render(
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
}

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  useAuthModalStore.getState().closeAuthModal()
  useAuthStore.getState().auth.reset()
})

describe('AuthModal', () => {
  it('renders sign-in fields with autofill attributes and mode tabs', async () => {
    act(() => {
      useAuthModalStore.getState().openAuthModal('sign-in', '/keys')
    })

    renderAuthModal()

    expect(
      await screen.findByRole('dialog', { name: 'Sign in' })
    ).toBeInTheDocument()

    const usernameInput = screen.getByLabelText('Username or Email')
    const passwordInput = screen.getByLabelText('Password')

    expect(usernameInput).toHaveAttribute('autocomplete', 'username')
    expect(passwordInput).toHaveAttribute('autocomplete', 'current-password')
    expect(screen.getByRole('tab', { name: 'Sign in' })).toHaveAttribute(
      'aria-selected',
      'true'
    )
    expect(screen.getByRole('tab', { name: 'Sign up' })).toHaveAttribute(
      'aria-selected',
      'false'
    )
  })

  it('switches cleanly between sign-in and sign-up tabs', async () => {
    const user = userEvent.setup()
    act(() => {
      useAuthModalStore.getState().openAuthModal('sign-in')
    })

    renderAuthModal()

    await screen.findByRole('dialog', { name: 'Sign in' })
    await user.click(screen.getByRole('tab', { name: 'Sign up' }))

    expect(
      await screen.findByRole('dialog', { name: 'Create an account' })
    ).toBeInTheDocument()
    expect(screen.getByLabelText('Username')).toHaveAttribute(
      'autocomplete',
      'username'
    )
    expect(screen.getByLabelText('Password')).toHaveAttribute(
      'autocomplete',
      'new-password'
    )

    await user.click(screen.getByRole('tab', { name: 'Sign in' }))
    expect(
      await screen.findByRole('dialog', { name: 'Sign in' })
    ).toBeInTheDocument()
  })

  it('hides sign-up tab and falls back to sign-in when registration is disabled', async () => {
    act(() => {
      useAuthModalStore.getState().openAuthModal('sign-up')
    })

    renderAuthModal({
      register_enabled: false,
      self_use_mode_enabled: false,
      password_login_enabled: true,
    })

    expect(
      await screen.findByRole('dialog', { name: 'Sign in' })
    ).toBeInTheDocument()
    expect(screen.queryByRole('tab', { name: 'Sign up' })).toBeNull()
  })

  it('hides sign-up tab when self-use mode is enabled', async () => {
    act(() => {
      useAuthModalStore.getState().openAuthModal('sign-up')
    })

    renderAuthModal({
      register_enabled: true,
      self_use_mode_enabled: true,
      password_login_enabled: true,
    })

    expect(
      await screen.findByRole('dialog', { name: 'Sign in' })
    ).toBeInTheDocument()
    expect(screen.queryByRole('tab', { name: 'Sign up' })).toBeNull()
  })

  it('closes on Escape key and clears modal state', async () => {
    const user = userEvent.setup()
    act(() => {
      useAuthModalStore.getState().openAuthModal('sign-in', '/dashboard')
    })

    renderAuthModal()

    await screen.findByRole('dialog', { name: 'Sign in' })
    await user.keyboard('{Escape}')

    await waitFor(() => {
      expect(useAuthModalStore.getState().open).toBe(false)
      expect(useAuthModalStore.getState().redirectTo).toBeUndefined()
    })
  })

  it('automatically closes when auth store becomes authenticated', async () => {
    act(() => {
      useAuthModalStore.getState().openAuthModal('sign-in')
    })

    renderAuthModal()

    await screen.findByRole('dialog', { name: 'Sign in' })

    act(() => {
      useAuthStore.getState().auth.setBundle({
        access_token: 'web-jwt',
        token_type: 'Bearer',
        access_expires_at: Math.floor(Date.now() / 1000) + 3600,
        user: { id: 1, username: 'alice', display_name: 'Alice', role: 1 },
        session: {
          sid: 's1',
          current: true,
          login_method: 'password',
          ip: '127.0.0.1',
          user_agent: 'vitest',
          created_at: 0,
          last_active_at: 0,
          expires_at: 0,
        },
      })
    })

    await waitFor(() => {
      expect(useAuthModalStore.getState().open).toBe(false)
    })
  })
})
