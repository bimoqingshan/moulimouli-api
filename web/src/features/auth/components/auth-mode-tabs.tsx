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
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/utils'
import type { AuthModalMode } from '@/stores/auth-modal-store'

interface AuthModeTabsProps {
  mode: AuthModalMode
  allowSignUp: boolean
  onModeChange?: (mode: AuthModalMode) => void
  redirectTo?: string
  className?: string
}

const activeTabClassName =
  'bg-background text-foreground shadow-xs dark:bg-white/10'
const inactiveTabClassName = 'text-muted-foreground hover:text-foreground'
const baseTabClassName =
  'inline-flex h-8 items-center justify-center rounded-full px-3 text-sm font-medium transition-all focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring/50'

export function AuthModeTabs(props: AuthModeTabsProps) {
  const { t } = useTranslation()

  if (!props.allowSignUp) {
    return null
  }

  const isSignIn = props.mode === 'sign-in'
  const isSignUp = props.mode === 'sign-up'

  if (props.onModeChange) {
    const onModeChange = props.onModeChange
    return (
      <div
        role='tablist'
        aria-label={t('Sign in')}
        className={cn(
          'border-border/70 bg-muted/60 grid grid-cols-2 gap-1 rounded-full border p-1',
          props.className
        )}
      >
        <button
          type='button'
          role='tab'
          aria-selected={isSignIn}
          onClick={() => onModeChange('sign-in')}
          className={cn(
            baseTabClassName,
            isSignIn ? activeTabClassName : inactiveTabClassName
          )}
        >
          {t('Sign in')}
        </button>
        <button
          type='button'
          role='tab'
          aria-selected={isSignUp}
          onClick={() => onModeChange('sign-up')}
          className={cn(
            baseTabClassName,
            isSignUp ? activeTabClassName : inactiveTabClassName
          )}
        >
          {t('Sign up')}
        </button>
      </div>
    )
  }

  return (
    <div
      className={cn(
        'border-border/70 bg-muted/60 grid grid-cols-2 gap-1 rounded-full border p-1',
        props.className
      )}
    >
      <Link
        to='/sign-in'
        search={props.redirectTo ? { redirect: props.redirectTo } : undefined}
        aria-current={isSignIn ? 'page' : undefined}
        className={cn(
          baseTabClassName,
          isSignIn ? activeTabClassName : inactiveTabClassName
        )}
      >
        {t('Sign in')}
      </Link>
      <Link
        to='/sign-up'
        aria-current={isSignUp ? 'page' : undefined}
        className={cn(
          baseTabClassName,
          isSignUp ? activeTabClassName : inactiveTabClassName
        )}
      >
        {t('Sign up')}
      </Link>
    </div>
  )
}
