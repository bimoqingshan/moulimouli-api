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
import { useRouterState } from '@tanstack/react-router'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { useStatus } from '@/hooks/use-status'
import {
  useAuthModalStore,
  type AuthModalMode,
} from '@/stores/auth-modal-store'
import { useAuthStore } from '@/stores/auth-store'

import { AuthLayout } from '../auth-layout'
import { UserAuthForm } from '../sign-in/components/user-auth-form'
import { SignUpForm } from '../sign-up/components/sign-up-form'
import { AuthModeTabs } from './auth-mode-tabs'

interface AuthDialogProps {
  mode: AuthModalMode
  onModeChange: (mode: AuthModalMode) => void
  open?: boolean
  redirectTo?: string
  onDismiss?: () => void
}

function AuthDialog({
  mode,
  onModeChange,
  open = true,
  redirectTo,
  onDismiss,
}: AuthDialogProps) {
  const { t } = useTranslation()
  const { status } = useStatus()
  const allowSignUp =
    !status?.self_use_mode_enabled && status?.register_enabled !== false
  const activeMode = allowSignUp ? mode : 'sign-in'
  const form =
    activeMode === 'sign-in' ? (
      <UserAuthForm
        redirectTo={redirectTo}
        onSuccess={onDismiss}
        onNavigateAway={onDismiss}
      />
    ) : (
      <SignUpForm
        redirectTo={redirectTo}
        onSuccess={onDismiss}
        onSwitchToSignIn={() => onModeChange('sign-in')}
      />
    )

  return (
    <AuthLayout
      title={
        activeMode === 'sign-in' ? t('Welcome back!') : t('Create an account')
      }
      open={open}
      onDismiss={onDismiss}
    >
      {allowSignUp ? (
        <AuthModeTabs mode={activeMode} onModeChange={onModeChange}>
          {open && form}
        </AuthModeTabs>
      ) : (
        open && form
      )}
    </AuthLayout>
  )
}

export function AuthRouteDialog({
  initialMode,
  redirectTo,
}: {
  initialMode: AuthModalMode
  redirectTo?: string
}) {
  const [mode, setMode] = useState(initialMode)
  return (
    <AuthDialog mode={mode} onModeChange={setMode} redirectTo={redirectTo} />
  )
}

export function AuthModal() {
  const { open, mode, redirectTo, setMode, closeAuthModal } =
    useAuthModalStore()
  const signedIn = useAuthStore((state) => Boolean(state.auth.user))
  const onAuthRoute = useRouterState({
    select: (state) =>
      state.matches.some((match) => match.routeId === '/(auth)'),
  })

  useEffect(() => {
    if (open && (signedIn || onAuthRoute)) closeAuthModal()
  }, [open, signedIn, onAuthRoute, closeAuthModal])

  if (onAuthRoute || signedIn) return null

  return (
    <AuthDialog
      open={open}
      mode={mode}
      onModeChange={setMode}
      redirectTo={redirectTo}
      onDismiss={closeAuthModal}
    />
  )
}
