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
  Link,
  Outlet,
  RouterProvider,
} from '@tanstack/react-router'
import {
  act,
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'
import { STATUS_QUERY_KEY } from '@/lib/status-query'
import { useAuthModalStore } from '@/stores/auth-modal-store'
import { useAuthStore } from '@/stores/auth-store'

import { AuthModal } from '../components/auth-modal'
import { authModalLink, promptForSignIn } from '../lib/auth-modal-link'
import { ResetPasswordConfirm } from '../reset-password-confirm'
import { SignUp } from '../sign-up'

vi.mock('react-i18next', () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}))

function renderAuthModal(
  statusData: Record<string, unknown> = {
    register_enabled: true,
    self_use_mode_enabled: false,
    password_login_enabled: true,
  },
  initialPath = '/'
) {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { enabled: false } },
  })
  queryClient.setQueryData(STATUS_QUERY_KEY, statusData)

  const root = createRootRoute({
    component: () => (
      <>
        <Outlet />
        <AuthModal />
      </>
    ),
  })
  const authGroup = createRoute({ getParentRoute: () => root, id: '(auth)' })
  const router = createRouter({
    history: createMemoryHistory({ initialEntries: [initialPath] }),
    routeTree: root.addChildren([
      createRoute({
        getParentRoute: () => root,
        path: '/',
        component: () => (
          <>
            <Link {...authModalLink('sign-in', '/products/aigc')}>Connect</Link>
            <Link
              to='/playground'
              search={{ model: 'example' }}
              onClick={promptForSignIn}
            >
              Open playground
            </Link>
          </>
        ),
      }),
      authGroup.addChildren([
        createRoute({
          getParentRoute: () => authGroup,
          path: '/user/reset',
          component: () => (
            <ResetPasswordConfirm email='test@example.com' token='test-only' />
          ),
        }),
        createRoute({
          getParentRoute: () => authGroup,
          path: '/sign-up',
          component: SignUp,
        }),
      ]),
      createRoute({
        getParentRoute: () => root,
        path: '/playground',
        component: () => <p>Playground</p>,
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
  vi.unstubAllGlobals()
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
      await screen.findByRole('dialog', { name: 'Welcome back!' })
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

    await screen.findByRole('dialog', { name: 'Welcome back!' })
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
      await screen.findByRole('dialog', { name: 'Welcome back!' })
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
      await screen.findByRole('dialog', { name: 'Welcome back!' })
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
      await screen.findByRole('dialog', { name: 'Welcome back!' })
    ).toBeInTheDocument()
    expect(screen.queryByRole('tab', { name: 'Sign up' })).toBeNull()
  })

  it('closes on Escape key and clears modal state', async () => {
    const user = userEvent.setup()
    act(() => {
      useAuthModalStore.getState().openAuthModal('sign-in', '/dashboard')
    })

    renderAuthModal()

    await screen.findByRole('dialog', { name: 'Welcome back!' })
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

    await screen.findByRole('dialog', { name: 'Welcome back!' })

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

describe('Login entry points', () => {
  it('leaves the originating link and its return destination intact across tab changes', async () => {
    const user = userEvent.setup()
    renderAuthModal()
    const trigger = await screen.findByRole('link', { name: 'Connect' })
    expect(trigger).toHaveAttribute(
      'href',
      '/sign-in?redirect=%2Fproducts%2Faigc'
    )
    await user.click(trigger)
    await screen.findByRole('dialog', { name: 'Welcome back!' })
    const signIn = screen.getByRole('tab', { name: 'Sign in' })
    signIn.focus()
    await user.keyboard('{ArrowRight}{Enter}')
    await screen.findByRole('dialog', { name: 'Create an account' })
    expect(useAuthModalStore.getState().redirectTo).toBe('/products/aigc')
    await user.keyboard('{Escape}')
    await waitFor(() => expect(trigger).toHaveFocus())
    expect(useAuthModalStore.getState().redirectTo).toBeUndefined()
  })

  it('keeps query parameters when opening from a protected link', async () => {
    const user = userEvent.setup()
    renderAuthModal()
    await user.click(
      await screen.findByRole('link', { name: 'Open playground' })
    )
    expect(await screen.findByRole('dialog')).toBeVisible()
    expect(useAuthModalStore.getState().redirectTo).toBe(
      '/playground?model=example'
    )
  })

  it('renders a single route dialog, even if an inline dialog was open, and closes to home', async () => {
    const user = userEvent.setup()
    useAuthModalStore.getState().openAuthModal('sign-in', '/keys')
    renderAuthModal(undefined, '/sign-up')
    await screen.findByRole('dialog', { name: 'Create an account' })
    expect(screen.getAllByRole('dialog')).toHaveLength(1)
    expect(useAuthModalStore.getState().open).toBe(false)
    await user.keyboard('{Escape}')
    expect(await screen.findByRole('link', { name: 'Connect' })).toBeVisible()
    expect(screen.queryByRole('dialog')).toBeNull()
  })

  it('prompts before starting OAuth when password sign-in is off and resumes only the chosen provider', async () => {
    const user = userEvent.setup()
    const post = vi
      .spyOn(api, 'post')
      .mockResolvedValueOnce({ data: { success: true } })
      .mockResolvedValueOnce({ data: { success: true, data: 'login-state' } })
    const navigate = vi.spyOn(window, 'open').mockReturnValue(null)
    useAuthModalStore.getState().openAuthModal()
    renderAuthModal({
      password_login_enabled: false,
      github_oauth: true,
      github_client_id: 'test-client',
      wechat_login: true,
      privacy_policy_enabled: true,
    })
    const provider = await screen.findByRole('button', { name: /GitHub/ })
    expect(provider).toBeEnabled()
    expect(screen.queryByLabelText('Password')).toBeNull()
    expect(
      screen.getAllByRole('link', { name: 'Privacy Policy' })
    ).toHaveLength(1)
    await user.click(provider)
    const prompt = within(await screen.findByRole('alertdialog'))
    expect(
      prompt.getByRole('link', { name: 'Privacy Policy' })
    ).toHaveAttribute('href', '/privacy-policy')
    expect(prompt.queryByRole('link', { name: 'User Agreement' })).toBeNull()
    expect(post).not.toHaveBeenCalled()
    await user.click(prompt.getByRole('button', { name: 'Agree and continue' }))
    await waitFor(() => expect(navigate).toHaveBeenCalledOnce())
    expect(navigate).toHaveBeenCalledWith(
      expect.stringContaining(
        'github.com/login/oauth/authorize?client_id=test-client&state=login-state'
      ),
      '_self'
    )
    expect(screen.getByRole('checkbox')).toBeChecked()
  })
})

describe('Login consent', () => {
  it('keeps both actions side by side and lets translated labels wrap on narrow screens', async () => {
    const user = userEvent.setup()
    useAuthModalStore.getState().openAuthModal()
    renderAuthModal({ user_agreement_enabled: true })
    await user.click(await screen.findByRole('button', { name: 'Sign in' }))
    const dialog = await screen.findByRole('alertdialog')
    expect(dialog).toHaveClass('w-[calc(100%-2rem)]')
    const actions = dialog.querySelector('[data-slot="alert-dialog-footer"]')
    expect(actions).toHaveClass(
      'grid',
      'grid-cols-[2fr_3fr]',
      '*:whitespace-normal'
    )
    expect(
      within(dialog).getByRole('button', { name: 'Agree and continue' })
    ).toHaveClass('gateway-action')
  })

  it('asks for consent on an empty sign-in click and still validates the fields after acceptance', async () => {
    const user = userEvent.setup()
    const post = vi
      .spyOn(api, 'post')
      .mockResolvedValue({ data: { success: false } })
    useAuthModalStore.getState().openAuthModal()
    renderAuthModal({
      user_agreement_enabled: true,
      privacy_policy_enabled: true,
    })
    await user.click(await screen.findByRole('button', { name: 'Sign in' }))
    const prompt = within(
      await screen.findByRole('alertdialog', {
        name: 'Please review and accept the following terms',
      })
    )
    expect(
      prompt.getByRole('link', { name: 'User Agreement' })
    ).toHaveAttribute('href', '/user-agreement')
    expect(
      prompt.getByRole('link', { name: 'Privacy Policy' })
    ).toHaveAttribute('target', '_blank')
    await user.click(prompt.getByRole('button', { name: 'Agree and continue' }))
    expect(
      await screen.findByText('Please enter your username or email')
    ).toBeVisible()
    expect(screen.getByRole('checkbox')).toBeChecked()
    expect(post).not.toHaveBeenCalled()
  })

  it('keeps typed credentials on Escape and submits once when the next sign-in is confirmed', async () => {
    const user = userEvent.setup()
    const post = vi
      .spyOn(api, 'post')
      .mockResolvedValue({ data: { success: false } })
    useAuthModalStore.getState().openAuthModal()
    renderAuthModal({ user_agreement_enabled: true })
    await user.type(await screen.findByLabelText('Username or Email'), 'alice')
    await user.type(screen.getByLabelText('Password'), 'test-only{Enter}')
    await screen.findByRole('alertdialog')
    await user.keyboard('{Escape}')
    expect(await screen.findByRole('checkbox')).not.toBeChecked()
    expect(screen.getByLabelText('Password')).toHaveValue('test-only')
    await user.click(screen.getByRole('button', { name: 'Sign in' }))
    const agree = await screen.findByRole('button', {
      name: 'Agree and continue',
    })
    expect(post).not.toHaveBeenCalled()
    await user.click(agree)
    await waitFor(() => expect(post).toHaveBeenCalledOnce())
    expect(post).toHaveBeenCalledWith(
      '/api/user/login',
      { username: 'alice', password: 'test-only' },
      expect.anything()
    )
    expect(screen.getByRole('checkbox')).toBeChecked()
  })

  it('drops a cancelled login and skips the prompt after manual consent', async () => {
    const user = userEvent.setup()
    useAuthModalStore.getState().openAuthModal()
    renderAuthModal({ user_agreement_enabled: true, wechat_login: true })
    const wechat = await screen.findByRole('button', {
      name: /Continue with WeChat/,
    })
    const form = screen.getByRole('dialog', { name: 'Welcome back!' })
    await user.click(wechat)
    expect(form).toHaveAttribute('data-nested-dialog-open')
    await user.click(await screen.findByRole('button', { name: 'Cancel' }))
    await waitFor(() => expect(wechat).toHaveFocus())
    expect(form).not.toHaveAttribute('data-nested-dialog-open')
    expect(screen.getByRole('checkbox')).not.toBeChecked()
    await user.click(screen.getByRole('checkbox'))
    await user.click(wechat)
    expect(
      await screen.findByRole('dialog', { name: 'WeChat sign in' })
    ).toBeVisible()
    expect(screen.queryByRole('alertdialog')).toBeNull()
  })

  it('continues to WeChat from the sign-up tab after consent without submitting registration', async () => {
    const user = userEvent.setup()
    useAuthModalStore.getState().openAuthModal('sign-up')
    renderAuthModal({ user_agreement_enabled: true, wechat_login: true })
    expect(
      await screen.findByRole('button', { name: 'Create account' })
    ).toBeDisabled()
    await user.click(
      screen.getByRole('button', { name: /Continue with WeChat/ })
    )
    await user.click(
      await screen.findByRole('button', { name: 'Agree and continue' })
    )
    expect(
      await screen.findByRole('dialog', { name: 'WeChat sign in' })
    ).toBeVisible()
  })

  it('allows supported Passkeys to request consent before starting a challenge', async () => {
    const user = userEvent.setup()
    vi.stubGlobal('PublicKeyCredential', class {})
    vi.stubGlobal('navigator', { credentials: { get: vi.fn() } })
    const post = vi
      .spyOn(api, 'post')
      .mockResolvedValue({ data: { success: false } })
    useAuthModalStore.getState().openAuthModal()
    renderAuthModal({ passkey_login: true, privacy_policy_enabled: true })
    const passkey = await screen.findByRole('button', {
      name: 'Sign in with Passkey',
    })
    await waitFor(() => expect(passkey).toBeEnabled())
    await user.click(passkey)
    expect(await screen.findByRole('alertdialog')).toBeVisible()
    expect(post).not.toHaveBeenCalled()
    await user.click(screen.getByRole('button', { name: 'Agree and continue' }))
    await waitFor(() => expect(post).toHaveBeenCalledOnce())
    expect(post.mock.calls[0][0]).toBe('/api/user/passkey/login/begin')
    expect(passkey).toBeEnabled()
  })

  it('opens WeChat directly when no terms are enabled', async () => {
    const user = userEvent.setup()
    useAuthModalStore.getState().openAuthModal()
    renderAuthModal({ wechat_login: true })
    await user.click(
      await screen.findByRole('button', { name: /Continue with WeChat/ })
    )
    expect(
      await screen.findByRole('dialog', { name: 'WeChat sign in' })
    ).toBeVisible()
  })
})

it('keeps a reset result hidden until requested and only copies on explicit action', async () => {
  const user = userEvent.setup()
  const write = vi.spyOn(navigator.clipboard, 'writeText').mockResolvedValue()
  vi.spyOn(api, 'post').mockResolvedValue({
    data: { success: true, data: 'example-value' },
  })
  renderAuthModal(undefined, '/user/reset')
  await user.click(
    await screen.findByRole('button', {
      name: 'auth.resetPasswordConfirm.confirm',
    })
  )
  const field = await screen.findByLabelText('New password')
  expect(field).toHaveAttribute('type', 'password')
  expect(screen.queryByText('example-value')).toBeNull()
  expect(write).not.toHaveBeenCalled()
  await user.click(screen.getByRole('button', { name: 'Show password' }))
  expect(field).toHaveAttribute('type', 'text')
  await user.click(screen.getByRole('button', { name: 'Copy to clipboard' }))
  expect(write).toHaveBeenCalledWith('example-value')
})
