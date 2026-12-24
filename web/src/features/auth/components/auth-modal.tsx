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
import { useEffect } from 'react'
import { useTranslation } from 'react-i18next'

import { MouliBrandLogo } from '@/components/brand'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Skeleton } from '@/components/ui/skeleton'
import { useStatus } from '@/hooks/use-status'
import { useSystemConfig } from '@/hooks/use-system-config'
import { useAuthModalStore } from '@/stores/auth-modal-store'
import { useAuthStore } from '@/stores/auth-store'

import { SignUpForm } from '../sign-up/components/sign-up-form'
import { UserAuthForm } from '../sign-in/components/user-auth-form'
import { AuthModeTabs } from './auth-mode-tabs'
import { TermsFooter } from './terms-footer'

const AUTH_ROUTE_PATHS = new Set([
  '/sign-in',
  '/sign-up',
  '/forgot-password',
  '/otp',
  '/reset-password-confirm',
])

export function AuthModal() {
  const { t } = useTranslation()
  const open = useAuthModalStore((state) => state.open)
  const mode = useAuthModalStore((state) => state.mode)
  const redirectTo = useAuthModalStore((state) => state.redirectTo)
  const setMode = useAuthModalStore((state) => state.setMode)
  const closeAuthModal = useAuthModalStore((state) => state.closeAuthModal)

  const user = useAuthStore((state) => state.auth.user)
  const { status } = useStatus()
  const { systemName, logo, loading } = useSystemConfig()
  const pathname = useRouterState({
    select: (state) => state.location.pathname,
  })

  useEffect(() => {
    if (open && user) {
      closeAuthModal()
    }
  }, [open, user, closeAuthModal])

  useEffect(() => {
    if (open && AUTH_ROUTE_PATHS.has(pathname)) {
      closeAuthModal()
    }
  }, [open, pathname, closeAuthModal])

  const allowSignUp =
    !status?.self_use_mode_enabled && status?.register_enabled !== false
  const effectiveMode =
    mode === 'sign-up' && allowSignUp ? 'sign-up' : 'sign-in'
  const title =
    effectiveMode === 'sign-in' ? t('Sign in') : t('Create an account')

  return (
    <Dialog
      open={open}
      onOpenChange={(nextOpen) => {
        if (!nextOpen) {
          closeAuthModal()
        }
      }}
    >
      <DialogContent
        overlayClassName='bg-black/60 dark:bg-black/75 supports-backdrop-filter:backdrop-blur-md'
        className='border-border/80 bg-card/95 w-[calc(100%-2rem)] gap-0 overflow-hidden rounded-[22px] border p-6 shadow-[0_24px_80px_-16px_rgba(0,0,0,0.45)] ring-1 ring-black/5 backdrop-blur-2xl sm:max-w-[440px] sm:p-7 dark:bg-[#111114]/95 dark:shadow-[0_28px_90px_-12px_rgba(0,0,0,0.85)] dark:ring-white/10'
      >
        <div
          aria-hidden='true'
          className='pointer-events-none absolute inset-x-0 top-0 h-24 bg-[radial-gradient(ellipse_70%_100%_at_50%_0%,var(--brand-accent-wash),transparent_72%)]'
        />

        <div className='relative w-full space-y-6'>
          <DialogHeader className='items-center gap-3 text-center'>
            <div className='border-border/70 bg-background/70 flex size-10 items-center justify-center rounded-xl border p-1.5 shadow-xs'>
              {loading ? (
                <Skeleton className='size-full rounded-lg' />
              ) : (
                <MouliBrandLogo
                  src={logo}
                  alt={systemName || t('Logo')}
                  className='size-full rounded-lg object-contain'
                />
              )}
            </div>
            <div className='space-y-1'>
              <DialogTitle className='display-heading text-center text-2xl font-semibold tracking-tight'>
                {title}
              </DialogTitle>
              <DialogDescription className='text-muted-foreground text-center text-sm'>
                {systemName || 'MouliMouli'}
              </DialogDescription>
            </div>
          </DialogHeader>

          <AuthModeTabs
            mode={effectiveMode}
            allowSignUp={allowSignUp}
            onModeChange={setMode}
          />

          <div className='min-w-0'>
            {open &&
              (effectiveMode === 'sign-in' ? (
                <UserAuthForm
                  key='modal-sign-in'
                  redirectTo={redirectTo}
                  onSuccess={closeAuthModal}
                  onNavigateAway={closeAuthModal}
                />
              ) : (
                <SignUpForm
                  key='modal-sign-up'
                  onSuccess={closeAuthModal}
                  onSwitchToSignIn={() => setMode('sign-in')}
                />
              ))}
          </div>

          <TermsFooter
            variant={effectiveMode}
            status={status}
            className='pt-1 text-center'
          />
        </div>
      </DialogContent>
    </Dialog>
  )
}
