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
import { useSearch } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'

import { MouliBrandLogo } from '@/components/brand'
import { Skeleton } from '@/components/ui/skeleton'
import { useStatus } from '@/hooks/use-status'
import { useSystemConfig } from '@/hooks/use-system-config'

import { AuthLayout } from '../auth-layout'
import { AuthModeTabs } from '../components/auth-mode-tabs'
import { TermsFooter } from '../components/terms-footer'
import { UserAuthForm } from './components/user-auth-form'

export function SignIn() {
  const { t } = useTranslation()
  const { redirect } = useSearch({ from: '/(auth)/sign-in' })
  const { status } = useStatus()
  const { systemName, logo, loading } = useSystemConfig()
  const allowSignUp =
    !status?.self_use_mode_enabled && status?.register_enabled !== false

  return (
    <AuthLayout>
      <div className='w-full space-y-6'>
        <div className='flex flex-col items-center gap-3 text-center'>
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
            <h2 className='display-heading text-2xl font-semibold tracking-tight'>
              {t('Sign in')}
            </h2>
            <p className='text-muted-foreground text-sm'>
              {systemName || 'MouliMouli'}
            </p>
          </div>
        </div>

        <AuthModeTabs
          mode='sign-in'
          allowSignUp={allowSignUp}
          redirectTo={redirect}
        />

        <UserAuthForm redirectTo={redirect} />

        <TermsFooter
          variant='sign-in'
          status={status}
          className='pt-1 text-center'
        />
      </div>
    </AuthLayout>
  )
}
