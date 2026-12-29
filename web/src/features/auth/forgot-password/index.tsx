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
import { Link } from '@tanstack/react-router'
import { ArrowLeft } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { useStatus } from '@/hooks/use-status'

import { AuthLayout } from '../auth-layout'
import { ForgotPasswordForm } from './components/forgot-password-form'

export function ForgotPassword() {
  const { t } = useTranslation()
  const { status } = useStatus()
  return (
    <AuthLayout title={t('Forgot password')}>
      <p className='text-muted-foreground text-sm leading-relaxed'>
        {t(
          'Enter your registered email and we will send you a link to reset your password.'
        )}
      </p>
      <ForgotPasswordForm />
      <div className='flex flex-wrap items-center justify-between gap-x-4 gap-y-1'>
        <Link
          to='/sign-in'
          preload={false}
          className='text-muted-foreground hover:text-foreground flex min-h-9 w-fit items-center gap-2 text-sm font-medium transition-colors'
        >
          <ArrowLeft className='size-4' aria-hidden />
          {t('Back to login')}
        </Link>
        {!status?.self_use_mode_enabled &&
          status?.register_enabled !== false && (
            <Link
              to='/sign-up'
              className='text-brand-accent-ink inline-flex min-h-9 items-center font-semibold underline-offset-4 hover:underline'
            >
              {t('Sign up')}
            </Link>
          )}
      </div>
    </AuthLayout>
  )
}
