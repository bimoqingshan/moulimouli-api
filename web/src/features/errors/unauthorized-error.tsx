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
import { LogIn } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { buttonVariants } from '@/components/ui/button'
import { authModalLink } from '@/features/auth/lib/auth-modal-link'
import { cn } from '@/lib/utils'

import { ErrorPage } from './error-page'

export function UnauthorisedError() {
  const { t } = useTranslation()
  return (
    <ErrorPage
      status={401}
      title={t('Sign in required')}
      description={t('Sign in with an account that has access to this page.')}
      primaryAction={
        <Link
          {...authModalLink('sign-in')}
          replace
          className={cn(
            buttonVariants(),
            'gateway-action h-auto min-h-11 gap-2 px-5 py-2 font-semibold whitespace-normal max-sm:w-full max-sm:max-w-72'
          )}
        >
          <LogIn aria-hidden />
          {t('Sign in')}
        </Link>
      }
    />
  )
}
